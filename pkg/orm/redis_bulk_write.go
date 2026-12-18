package orm

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"gameSrv/pkg/log"

	"github.com/redis/go-redis/v9"
)

// redisMaxBatchSize 单次MSET的最大键值对数,达到即刷写(对应Java侧 RedisCacheWriteService.MAX_BATCH)
const redisMaxBatchSize = 512

// redisMaxFlushDelay redis缓冲中最早一条操作的最大滞留时间(时间兜底,语义同mongo)
const redisMaxFlushDelay = 2 * time.Second

// redisMaxRetryCount 单批MSET失败后的最大重试次数
const redisMaxRetryCount = 3

// redisRetryInterval 重试之间的间隔;声明为var便于单测调短
var redisRetryInterval = 500 * time.Millisecond

// redisBulkCache db worker goroutine私有的redis批量写缓冲,对应Java侧 RedisThreadLocalBulkCache:
// Java用ThreadLocal隔离,Go侧按worker下标隔离;只在owner worker goroutine上读写,无需加锁
//
// 与Java实现一致的约束: 同一批缓冲只接受同一个redis客户端(Java侧不同DAO混用会抛异常,
// Go侧对应为提交时校验,不一致则先flush再切换,避免整批丢失)
type redisBulkCache struct {
	//kvCache key -> 已序列化的json字符串
	kvCache map[string]string
	count   int

	//rdb 本批缓冲所属的redis客户端
	rdb *redis.Client

	//firstAddNano 当前缓冲区第一条操作的入缓冲时间(纳秒),缓冲为空时为0;
	//原子量,允许后台flush检查协程无锁读取以判断是否超时
	firstAddNano atomic.Int64
}

func newRedisBulkCache() *redisBulkCache {
	return &redisBulkCache{kvCache: make(map[string]string)}
}

// add 缓存一条key/value;rdb与当前批不一致时先flush旧批(保持与Java侧"不可混用"等价的语义)
func (cache *redisBulkCache) add(rdb *redis.Client, key, value string) {
	if cache.rdb == nil {
		cache.rdb = rdb
	} else if cache.rdb != rdb {
		//不同客户端混用: 先把旧批刷出去,避免mset到错误的连接上
		cache.flush()
		cache.rdb = rdb
	}
	if cache.count == 0 {
		cache.firstAddNano.Store(time.Now().UnixNano())
	}
	cache.kvCache[key] = value
	cache.count++
}

// flush 将缓冲的全部键值对一次MSET写入;只能在owner worker goroutine上调用
func (cache *redisBulkCache) flush() {
	if cache.count == 0 {
		return
	}
	if err := redisMSetWithRetry(cache.rdb, cache.kvCache); err != nil {
		//重试耗尽仍失败: 落盘到WAL等待下次启动重放,避免数据直接丢失
		log.Errorf("redis bulk flush give up, persist to wal, count=%d err=%v", cache.count, err)
		persistRedisBatch(cache.kvCache)
	}
	cache.clear()
}

func (cache *redisBulkCache) clear() {
	clear(cache.kvCache)
	cache.count = 0
	cache.rdb = nil
	cache.firstAddNano.Store(0)
}

// stale 缓冲区非空且最早一条操作已滞留超过redisMaxFlushDelay
func (cache *redisBulkCache) stale() bool {
	n := cache.firstAddNano.Load()
	return n != 0 && time.Since(time.Unix(0, n)) >= redisMaxFlushDelay
}

// flushIfStale 时间兜底: 超时才刷写;只能在owner worker goroutine上调用
func (cache *redisBulkCache) flushIfStale() {
	if cache.stale() {
		cache.flush()
	}
}

// redisBulkUpdate 缓存一条写操作,并在缓冲数达到上限或当前批次结束(worker队列已排空)时刷写
// 对应Java侧 RedisCacheWriteService.bulkUpdate
func redisBulkUpdate(cache *redisBulkCache, rdb *redis.Client, key, value string, endOfBatch bool) {
	cache.add(rdb, key, value)
	if cache.count >= redisMaxBatchSize || endOfBatch {
		cache.flush()
	}
}

// doRedisMSet 发起一次MSET;声明为变量便于单测替换底层驱动调用
var doRedisMSet = defaultDoRedisMSet

func defaultDoRedisMSet(rdb *redis.Client, kv map[string]string) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	args := make([]interface{}, 0, len(kv)*2)
	for k, v := range kv {
		args = append(args, k, v)
	}
	return rdb.MSet(ctx, args...).Err()
}

// redisMSetWithRetry 带重试的MSET: 瞬时错误(网络抖动/超时)重试,其余错误立即放弃
// MSET整体成功或整体失败,且按key覆盖写(幂等),重试不会造成数据错乱
func redisMSetWithRetry(rdb *redis.Client, kv map[string]string) error {
	for attempt := 0; attempt <= redisMaxRetryCount; attempt++ {
		if attempt > 0 {
			time.Sleep(redisRetryInterval)
		}
		err := doRedisMSet(rdb, kv)
		if err == nil {
			return nil
		}
		if !retryableRedisErr(err) {
			log.Errorf("redis mset failed(non-retryable), count=%d err=%v", len(kv), err)
			return err
		}
		if attempt == redisMaxRetryCount {
			log.Errorf("redis mset failed after %d retries, count=%d err=%v",
				redisMaxRetryCount, len(kv), err)
			return err
		}
		log.Warnf("redis mset attempt %d failed, retrying: count=%d err=%v",
			attempt+1, len(kv), err)
	}
	return nil
}

// retryableRedisErr 判断错误是否为可重试的瞬时错误
func retryableRedisErr(err error) bool {
	if err == nil {
		return false
	}
	//redis.Nil是"key不存在"的正常语义,不可重试
	if errors.Is(err, redis.Nil) {
		return false
	}
	//超时类错误可重试
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && (netErr.Timeout() || netErr.Temporary()) {
		return true
	}
	//其余按错误信息启发式判断网络类故障(连接断开/EOF等);
	//协议/权限类错误(ERR wrong number of arguments/NOAUTH等)不匹配这些关键词,自然不会重试
	return containsAny(err.Error(), "connection", "timeout", "EOF", "broken pipe", "reset by peer")
}

// containsAny s是否包含任一子串
func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// jsonMarshal 序列化为json字符串
func jsonMarshal(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// redisWorkerCaches 每个db worker一个redis批量缓冲区,下标与workerPool中的worker一一对应;
// 由InitDBWorkerPool在配置读取后创建
var redisWorkerCaches []*redisBulkCache

func newRedisWorkerCaches(n int) []*redisBulkCache {
	caches := make([]*redisBulkCache, n)
	for i := range caches {
		caches[i] = newRedisBulkCache()
	}
	return caches
}

// redisWorkerBulkCache 返回hashCode对应的worker redis批量缓冲区
func redisWorkerBulkCache(hashCode int64) *redisBulkCache {
	return redisWorkerCaches[int(hashCode&0x7FFFFFFF)%dbWorkerCount]
}

// AsyncMSet 异步批量写入: 与Java侧 AsyncRedisWriteDAO.bulkUpdate(hashCode, key, value)对应
// 写操作先进入worker私有的批量缓冲区,攒批后一次MSET,减少网络往返;
// 同一hashCode的操作在同一个worker上按提交顺序串行执行
func (dao *RedisDAO[T]) AsyncMSet(hashCode int64, key string, value any) error {
	if !dbPoolReady() {
		return errDBWorkerPoolNotInit
	}
	//提交前序列化: 避免在worker上读取调用方可能已修改的对象
	valueStr, err := jsonMarshal(value)
	if err != nil {
		return err
	}
	return workerPool.SubmitBatchTask(hashCode, func(endOfBatch bool) {
		redisBulkUpdate(redisWorkerBulkCache(hashCode), dao.Rdb, key, valueStr, endOfBatch)
	})
}

// AsyncMSetMap 异步批量写入多个key: 与Java侧 bulkUpdate(hashCode, Map<String,Object>)对应
// 每个value单独序列化为json字符串
func (dao *RedisDAO[T]) AsyncMSetMap(hashCode int64, kv map[string]any) error {
	if !dbPoolReady() {
		return errDBWorkerPoolNotInit
	}
	//提交前序列化,失败直接返回错误
	valueMap := make(map[string]string, len(kv))
	for k, v := range kv {
		s, err := jsonMarshal(v)
		if err != nil {
			return err
		}
		valueMap[k] = s
	}
	return workerPool.SubmitBatchTask(hashCode, func(endOfBatch bool) {
		cache := redisWorkerBulkCache(hashCode)
		for k, v := range valueMap {
			cache.add(dao.Rdb, k, v)
		}
		if cache.count >= redisMaxBatchSize || endOfBatch {
			cache.flush()
		}
	})
}
