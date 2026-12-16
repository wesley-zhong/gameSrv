package orm

import (
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/spf13/viper"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// TestMain 单测不经过InitMongoDB,需手动初始化db worker池
func TestMain(m *testing.M) {
	viper.Set("executor.db.workCount", defaultDbWorkerCount)
	viper.Set("executor.db.queSize", defaultDbQueSize)
	InitDBWorkerPool()
	m.Run()
}

type bulkTestDO struct {
	Id   int64  `bson:"_id"`
	Name string `bson:"name"`
	Ver  int64  `bson:"ver"`
}

// flushRecorder 记录flushCollection调用,替代真实MongoDB
type flushRecorder struct {
	mu      sync.Mutex
	callCnt int
	models  []mongo.WriteModel
	//failFirst 前N次调用返回错误(模拟瞬时故障),之后成功
	failFirst int
}

func (r *flushRecorder) record(_ *mongo.Collection, models []mongo.WriteModel) (*mongo.BulkWriteResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.callCnt++
	if r.callCnt <= r.failFirst {
		return nil, mongo.CommandError{Message: "mock transient failure", Labels: []string{"NetworkError"}}
	}
	r.models = append(r.models, models...)
	return &mongo.BulkWriteResult{MatchedCount: int64(len(models))}, nil
}

func (r *flushRecorder) snapshot() (int, []mongo.WriteModel) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.callCnt, append([]mongo.WriteModel(nil), r.models...)
}

func withRecorder(t *testing.T) *flushRecorder {
	t.Helper()
	rec := &flushRecorder{}
	oldBulkWrite, oldRetryDelay := doBulkWrite, retryInterval
	doBulkWrite = rec.record
	retryInterval = 10 * time.Millisecond
	t.Cleanup(func() {
		doBulkWrite = oldBulkWrite
		retryInterval = oldRetryDelay
	})
	return rec
}

// blockWorker 先占住worker: 提交一个阻塞任务并等它开始执行,
// 使其后提交的任务全部积压在队列里,从而确定性地验证"攒批"行为
func blockWorker(hashCode int64) (release func()) {
	entered := make(chan struct{})
	gate := make(chan struct{})
	workerPool.SubmitTask(hashCode, func() {
		close(entered)
		<-gate
	})
	<-entered
	return func() { close(gate) }
}

// waitWorkerIdle 轮询等待worker队列清空(taskCount归零)
// 刻意不投递任何标记任务: 若投递带flush的批量任务,会掩盖endOfBatch本身是否生效
func waitWorkerIdle(hashCode int64) {
	w := workerPool.HashWorker(hashCode)
	deadline := time.Now().Add(2 * time.Second)
	for w.TaskCount() != 0 {
		if time.Now().After(deadline) {
			panic("waitWorkerIdle timeout")
		}
		runtime.Gosched()
	}
}

// TestSubmitWithoutInit 未初始化db worker池时,异步接口返回明确错误而非panic
func TestSubmitWithoutInit(t *testing.T) {
	savedPool, savedCaches, savedCount := workerPool, workerCaches, dbWorkerCount
	workerPool, workerCaches, dbWorkerCount = nil, nil, 0
	t.Cleanup(func() {
		workerPool, workerCaches, dbWorkerCount = savedPool, savedCaches, savedCount
	})

	dao := &MongodbDAO[bulkTestDO]{}
	obj := &bulkTestDO{Id: 1}

	if err := dao.AsyncSave(1, obj); !errors.Is(err, errDBWorkerPoolNotInit) {
		t.Fatalf("AsyncSave: expected errDBWorkerPoolNotInit, got %v", err)
	}
	if err := dao.AsyncBulkUpsert(1, 1, obj); !errors.Is(err, errDBWorkerPoolNotInit) {
		t.Fatalf("AsyncBulkUpsert: expected errDBWorkerPoolNotInit, got %v", err)
	}
	if err := dao.AsyncDelete(1, 1); !errors.Is(err, errDBWorkerPoolNotInit) {
		t.Fatalf("AsyncDelete: expected errDBWorkerPoolNotInit, got %v", err)
	}
	//FlushAllBuffers应静默返回,不panic
	FlushAllBuffers()
}

// TestBulkUpsert_FlushOnIdle 队列排空时最后一条任务触发flush,且前面的操作被攒成一批
// DO未实现IVerDO,filter仅按_id匹配
func TestBulkUpsert_FlushOnIdle(t *testing.T) {
	rec := withRecorder(t)
	dao := &MongodbDAO[bulkTestDO]{}
	obj := &bulkTestDO{Id: 1, Name: "a"}

	release := blockWorker(1)
	for i := 0; i < 3; i++ {
		dao.AsyncBulkUpsert(1, 1, obj)
	}
	release()
	waitWorkerIdle(1)

	callCnt, models := rec.snapshot()
	if callCnt != 1 {
		t.Fatalf("expected exactly 1 flush when idle, got %d", callCnt)
	}
	if len(models) != 3 {
		t.Fatalf("expected 3 models in one batch, got %d", len(models))
	}
	for _, m := range models {
		rom, ok := m.(*mongo.ReplaceOneModel)
		if !ok {
			t.Fatalf("expected ReplaceOneModel, got %T", m)
		}
		f, _ := rom.Filter.(bson.D)
		if len(f) != 1 || f[0].Key != "_id" || f[0].Value.(int64) != 1 {
			t.Fatalf("expected filter [{_id 1}], got %v", f)
		}
	}
}

type bulkVerDO struct {
	Id  int64 `bson:"_id"`
	Ver int64 `bson:"ver"`
}

func (d *bulkVerDO) GetVer() int64 { return d.Ver }

// TestBulkUpsert_CasFilter DO实现IVerDO时,filter自动带上 ver<=obj.ver-1
func TestBulkUpsert_CasFilter(t *testing.T) {
	rec := withRecorder(t)
	dao := &MongodbDAO[bulkVerDO]{}

	dao.AsyncBulkUpsert(5, 7, &bulkVerDO{Id: 7, Ver: 3})
	waitWorkerIdle(5)

	_, models := rec.snapshot()
	if len(models) != 1 {
		t.Fatalf("expected 1 model, got %d", len(models))
	}
	f, _ := models[0].(*mongo.ReplaceOneModel).Filter.(bson.D)
	if len(f) != 2 || f[0].Value.(int64) != 7 || f[1].Key != "ver" {
		t.Fatalf("expected {_id:7, ver:{$lte:2}}, got %v", f)
	}
	if lte, _ := f[1].Value.(bson.D); len(lte) != 1 || lte[0].Key != "$lte" || lte[0].Value.(int64) != 2 {
		t.Fatalf("expected $lte 2, got %v", f)
	}
}

// TestBulkUpsert_FlushAtMaxBatch 缓冲数达到maxBatchSize时应立即flush
func TestBulkUpsert_FlushAtMaxBatch(t *testing.T) {
	rec := withRecorder(t)
	cache := workerBulkCache(2)

	for i := 0; i < maxBatchSize; i++ {
		bulkUpdate(cache, nil, mongo.NewReplaceOneModel().SetReplacement(&bulkTestDO{Id: 2}), false)
	}

	callCnt, _ := rec.snapshot()
	if callCnt != 1 {
		t.Fatalf("expected flush at maxBatchSize, got %d", callCnt)
	}
	if cache.count != 0 {
		t.Fatalf("cache should be empty after flush, got %d", cache.count)
	}
}

// TestBulkCache_StaleFlush 时间兜底: endOfBatch长期为false时,超时的缓冲也会被刷写
func TestBulkCache_StaleFlush(t *testing.T) {
	rec := withRecorder(t)
	cache := workerBulkCache(6)

	//模拟持续压力: 只有add没有flush
	bulkUpdate(cache, nil, mongo.NewReplaceOneModel().SetReplacement(&bulkTestDO{Id: 6}), false)
	if cache.count != 1 {
		t.Fatalf("expected 1 buffered op, got %d", cache.count)
	}
	//未超时不应刷写
	cache.flushIfStale()
	if callCnt, _ := rec.snapshot(); callCnt != 0 {
		t.Fatalf("expected no flush before stale, got %d", callCnt)
	}

	//等待超过maxFlushDelay后由检查协程刷写
	deadline := time.Now().Add(maxFlushDelay + 3*flushCheckInterval)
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

// TestBulkWrite_RetryOnTransientFailure 瞬时错误重试后成功,数据不丢
func TestBulkWrite_RetryOnTransientFailure(t *testing.T) {
	rec := withRecorder(t)
	cache := workerBulkCache(7)

	rec.failFirst = 2 //前两次失败,第三次成功
	bulkUpdate(cache, nil, mongo.NewReplaceOneModel().SetReplacement(&bulkTestDO{Id: 7}), false)
	cache.flush()

	if rec.snapshotCallCnt() != 3 {
		t.Fatalf("expected 3 attempts(2 failures + 1 success), got %d", rec.snapshotCallCnt())
	}
	_, models := rec.snapshot()
	if len(models) != 1 {
		t.Fatalf("expected 1 model written after retry, got %d", len(models))
	}
	if cache.count != 0 {
		t.Fatalf("cache should be empty after successful flush, got %d", cache.count)
	}
}

// TestBulkWrite_GiveUpAfterMaxRetry 重试耗尽后放弃,缓冲被清空
func TestBulkWrite_GiveUpAfterMaxRetry(t *testing.T) {
	rec := withRecorder(t)
	cache := workerBulkCache(8)

	rec.failFirst = maxRetryCount + 100 //永远失败
	bulkUpdate(cache, nil, mongo.NewReplaceOneModel().SetReplacement(&bulkTestDO{Id: 8}), false)
	cache.flush()

	//1次初始 + maxRetryCount次重试
	if expect := maxRetryCount + 1; rec.snapshotCallCnt() != expect {
		t.Fatalf("expected %d attempts before give up, got %d", expect, rec.snapshotCallCnt())
	}
	if _, models := rec.snapshot(); len(models) != 0 {
		t.Fatalf("expected no model written, got %d", len(models))
	}
	//放弃后缓冲被清空,不会无限堆积
	if cache.count != 0 {
		t.Fatalf("cache should be cleared after give up, got %d", cache.count)
	}
}

// TestFlushAllBuffers 关服flush: 所有worker的缓冲都被刷写
func TestFlushAllBuffers(t *testing.T) {
	rec := withRecorder(t)

	//在多个worker上各留一条未flush的缓冲
	for i := 0; i < 4; i++ {
		cache := workerBulkCache(int64(i))
		bulkUpdate(cache, nil, mongo.NewReplaceOneModel().SetReplacement(&bulkTestDO{Id: int64(100 + i)}), false)
	}

	FlushAllBuffers()

	if _, models := rec.snapshot(); len(models) != 4 {
		t.Fatalf("expected 4 models flushed by FlushAllBuffers, got %d", len(models))
	}
	for i := 0; i < dbWorkerCount; i++ {
		if workerCaches[i].count != 0 {
			t.Fatalf("worker %d cache should be empty, got %d", i, workerCaches[i].count)
		}
	}
}

func (r *flushRecorder) snapshotCallCnt() int {
	cnt, _ := r.snapshot()
	return cnt
}

// TestUpsertFields_CasFilter 带版本条件的字段更新
func TestUpsertFields_CasFilter(t *testing.T) {
	rec := withRecorder(t)
	dao := &MongodbDAO[bulkTestDO]{}

	dao.AsyncUpsertFields(3, 100, 5, map[string]any{"name": "x"})
	waitWorkerIdle(3)

	_, models := rec.snapshot()
	if len(models) != 1 {
		t.Fatalf("expected 1 model, got %d", len(models))
	}
	uom, ok := models[0].(*mongo.UpdateOneModel)
	if !ok {
		t.Fatalf("expected UpdateOneModel, got %T", models[0])
	}
	//filter应为 {_id:100, ver:{$lte:5}}
	f, _ := uom.Filter.(bson.D)
	if len(f) != 2 || f[1].Key != "ver" {
		t.Fatalf("expected ver CAS condition, got %v", f)
	}
	//$set应包含ver=lastVer+1及传入字段
	setDoc, _ := uom.Update.(bson.M)["$set"].(bson.M)
	if setDoc["ver"] != int64(6) || setDoc["name"] != "x" {
		t.Fatalf("expected $set ver=6 name=x, got %v", setDoc)
	}
}

// TestUpsertFields_NoCasFilter lastVer>=maxVer时不附加ver条件
func TestUpsertFields_NoCasFilter(t *testing.T) {
	rec := withRecorder(t)
	dao := &MongodbDAO[bulkTestDO]{}

	dao.AsyncUpsertFields(4, 100, maxVer, map[string]any{"name": "y"})
	waitWorkerIdle(4)

	_, models := rec.snapshot()
	if len(models) != 1 {
		t.Fatalf("expected 1 model, got %d", len(models))
	}
	uom := models[0].(*mongo.UpdateOneModel)
	f, _ := uom.Filter.(bson.D)
	if len(f) != 1 || f[0].Key != "_id" {
		t.Fatalf("expected no ver condition, got %v", f)
	}
}
