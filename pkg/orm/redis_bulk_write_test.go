package orm

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// msetRecorder 记录doRedisMSet调用,替代真实Redis
type msetRecorder struct {
	mu        sync.Mutex
	callCnt   int
	batches   []map[string]string
	failFirst int
}

func (r *msetRecorder) record(_ *redis.Client, kv map[string]string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.callCnt++
	if r.callCnt <= r.failFirst {
		return errors.New("dial tcp: connection refused")
	}
	//拷贝一份,避免flush清空后影响断言
	snapshot := make(map[string]string, len(kv))
	for k, v := range kv {
		snapshot[k] = v
	}
	r.batches = append(r.batches, snapshot)
	return nil
}

func (r *msetRecorder) snapshot() (int, []map[string]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.callCnt, append([]map[string]string(nil), r.batches...)
}

func withMSetRecorder(t *testing.T) *msetRecorder {
	t.Helper()
	rec := &msetRecorder{}
	oldFn, oldInterval := doRedisMSet, redisRetryInterval
	doRedisMSet = rec.record
	redisRetryInterval = 10 * time.Millisecond
	t.Cleanup(func() {
		doRedisMSet = oldFn
		redisRetryInterval = oldInterval
	})
	return rec
}

// TestRedisMSet_FlushOnIdle 队列排空时自动flush,多个key攒成一次MSET
func TestRedisMSet_FlushOnIdle(t *testing.T) {
	rec := withMSetRecorder(t)
	dao := &RedisDAO[bulkTestDO]{}

	release := blockWorker(9)
	for i := 0; i < 3; i++ {
		dao.AsyncMSet(9, "key"+string(rune('a'+i)), &bulkTestDO{Id: int64(i)})
	}
	release()
	waitWorkerIdle(9)

	callCnt, batches := rec.snapshot()
	if callCnt != 1 {
		t.Fatalf("expected exactly 1 mset when idle, got %d", callCnt)
	}
	if len(batches) != 1 || len(batches[0]) != 3 {
		t.Fatalf("expected 1 batch with 3 keys, got %v", batches)
	}
	if batches[0]["keya"] != `{"Id":0,"Name":"","Ver":0}` {
		t.Fatalf("unexpected serialized value: %s", batches[0]["keya"])
	}
}

// TestRedisMSet_FlushAtMaxBatch 缓冲数达到redisMaxBatchSize时立即flush
func TestRedisMSet_FlushAtMaxBatch(t *testing.T) {
	rec := withMSetRecorder(t)
	cache := redisWorkerBulkCache(10)

	for i := 0; i < redisMaxBatchSize; i++ {
		redisBulkUpdate(cache, nil, "k"+string(rune('A'+i%26))+string(rune('a'+i/26)), "v", false)
	}

	callCnt, _ := rec.snapshot()
	if callCnt != 1 {
		t.Fatalf("expected flush at redisMaxBatchSize, got %d", callCnt)
	}
	if cache.count != 0 {
		t.Fatalf("cache should be empty after flush, got %d", cache.count)
	}
}

// TestRedisMSet_StaleFlush 时间兜底: endOfBatch长期为false时,超时缓冲被后台检查刷写
func TestRedisMSet_StaleFlush(t *testing.T) {
	rec := withMSetRecorder(t)
	cache := redisWorkerBulkCache(11)

	redisBulkUpdate(cache, nil, "stale_key", "v", false)
	if cache.count != 1 {
		t.Fatalf("expected 1 buffered op, got %d", cache.count)
	}
	//未超时不应刷写
	cache.flushIfStale()
	if callCnt, _ := rec.snapshot(); callCnt != 0 {
		t.Fatalf("expected no flush before stale, got %d", callCnt)
	}

	deadline := time.Now().Add(redisMaxFlushDelay + 3*flushCheckInterval)
	for time.Now().Before(deadline) {
		if cache.count == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if cache.count != 0 {
		t.Fatalf("expected stale cache flushed by checker, still %d buffered", cache.count)
	}
	if callCnt, _ := rec.snapshot(); callCnt != 1 {
		t.Fatalf("expected exactly 1 stale flush, got %d", callCnt)
	}
}

// TestRedisMSet_RetryOnTransientFailure 瞬时错误重试后成功
func TestRedisMSet_RetryOnTransientFailure(t *testing.T) {
	rec := withMSetRecorder(t)
	cache := redisWorkerBulkCache(12)

	rec.failFirst = 2
	redisBulkUpdate(cache, nil, "retry_key", "v", false)
	cache.flush()

	if callCnt, batches := rec.snapshot(); callCnt != 3 || len(batches) != 1 {
		t.Fatalf("expected 3 attempts with 1 success batch, got callCnt=%d batches=%v", callCnt, batches)
	}
}

// TestRedisMSet_DifferentClientsFlushSeparately 不同redis客户端混用时,旧批先flush再切换
// 对应Java侧"redisDAO not equal"的约束,Go侧以先flush代替抛异常
func TestRedisMSet_DifferentClientsFlushSeparately(t *testing.T) {
	rec := withMSetRecorder(t)
	cache := redisWorkerBulkCache(13)
	clientA, clientB := &redis.Client{}, &redis.Client{}

	redisBulkUpdate(cache, clientA, "a1", "v1", false)
	redisBulkUpdate(cache, clientA, "a2", "v2", false)
	//切换客户端: 应触发旧批flush
	redisBulkUpdate(cache, clientB, "b1", "v1", false)

	callCnt, batches := rec.snapshot()
	if callCnt != 1 {
		t.Fatalf("expected old batch flushed on client switch, got callCnt=%d", callCnt)
	}
	if len(batches) != 1 || len(batches[0]) != 2 {
		t.Fatalf("expected 2 keys of client A flushed, got %v", batches)
	}
	//新客户端的缓冲保留
	if cache.count != 1 || cache.rdb != clientB {
		t.Fatalf("expected 1 op of client B buffered, got count=%d", cache.count)
	}
}

// TestRedisMSetMap 多key批量写入
func TestRedisMSetMap(t *testing.T) {
	rec := withMSetRecorder(t)
	dao := &RedisDAO[bulkTestDO]{}

	dao.AsyncMSetMap(14, map[string]any{
		"m1": "str",
		"m2": 123,
	})
	waitWorkerIdle(14)

	_, batches := rec.snapshot()
	if len(batches) != 1 || len(batches[0]) != 2 {
		t.Fatalf("expected 1 batch with 2 keys, got %v", batches)
	}
	if batches[0]["m1"] != `"str"` || batches[0]["m2"] != "123" {
		t.Fatalf("unexpected serialized values: %v", batches[0])
	}
}
