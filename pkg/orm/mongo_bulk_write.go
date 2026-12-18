package orm

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"gameSrv/pkg/gopool"
	"gameSrv/pkg/log"

	"github.com/spf13/viper"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// maxBatchSize 单次BulkWrite的最大操作数,达到即刷写(对应Java侧 MAX_BATCH)
const maxBatchSize = 512

// maxFlushDelay 缓冲中最早一条操作的最大滞留时间,超过即由定时检查强制刷写(时间兜底):
// 当生产速率与消费速率相当时队列始终非空,endOfBatch长期为false,只会靠maxBatchSize兜底;
// 定时检查保证这种持续压力下缓冲也不会长时间滞留在内存里
const maxFlushDelay = 2 * time.Second

// flushCheckInterval 定时检查各worker缓冲是否超时的间隔
const flushCheckInterval = 500 * time.Millisecond

// maxRetryCount 单批写失败后的最大重试次数,超过后放弃该批并记录错误
const maxRetryCount = 3

// retryInterval 重试之间的间隔;声明为var便于单测调短
var retryInterval = 500 * time.Millisecond

// bulkWriteOptions 对应Java侧 BULK_WRITE_OPTIONS: ordered(false),单条失败不影响批次内其他操作
var bulkWriteOptions = options.BulkWrite().SetOrdered(false)

// bulkCache db worker goroutine私有的批量写缓冲
// 对应Java侧 DBThreadLocalBulkCache(Java用ThreadLocal隔离,Go侧按worker下标隔离)
//
// 除firstAddNano外,所有字段只在owner worker goroutine上读写;
// firstAddNano为原子量,允许后台flush检查协程无锁读取以判断是否超时
type bulkCache struct {
	//按collection分组,flush时每个collection各发起一次BulkWrite
	caches map[*mongo.Collection][]mongo.WriteModel
	count  int

	//firstAddTimeNano 当前缓冲区第一条操作的入缓冲时间(纳秒),缓冲为空时为0
	firstAddNano atomic.Int64
}

func newBulkCache() *bulkCache {
	return &bulkCache{caches: make(map[*mongo.Collection][]mongo.WriteModel)}
}

func (cache *bulkCache) add(collection *mongo.Collection, model mongo.WriteModel) {
	if cache.count == 0 {
		cache.firstAddNano.Store(time.Now().UnixNano())
	}
	cache.caches[collection] = append(cache.caches[collection], model)
	cache.count++
}

// flush 将缓冲的全部操作按collection发起BulkWrite(对应Java侧 DbBulkCacheWriteService.flushDB)
// 只能在owner worker goroutine上调用
func (cache *bulkCache) flush() {
	for collection, models := range cache.caches {
		if err := bulkWriteWithRetry(collection, models); err != nil {
			//重试耗尽仍失败: 落盘到WAL等待下次启动重放,避免数据直接丢失
			log.Errorf("bulk flush give up, persist to wal, count=%d err=%v", len(models), err)
			if collection != nil {
				dbName, collName := "", collectionName(collection)
				if collection.Database() != nil {
					dbName = collection.Database().Name()
				}
				persistMongoBatch(dbName, collName, models)
			}
		}
	}
	clear(cache.caches)
	cache.count = 0
	cache.firstAddNano.Store(0)
}

// stale 缓冲区非空且最早一条操作已滞留超过maxFlushDelay
func (cache *bulkCache) stale() bool {
	n := cache.firstAddNano.Load()
	return n != 0 && time.Since(time.Unix(0, n)) >= maxFlushDelay
}

// flushIfStale 时间兜底: 超时才刷写,否则保留缓冲继续攒批
// 只能在owner worker goroutine上调用
func (cache *bulkCache) flushIfStale() {
	if cache.stale() {
		cache.flush()
	}
}

// bulkUpdate 缓存一条写操作,并在缓冲数达到上限或当前批次结束(worker队列已排空)时刷写
// 对应Java侧 DbBulkCacheWriteService.bulkUpdate
func bulkUpdate(cache *bulkCache, collection *mongo.Collection, model mongo.WriteModel, endOfBatch bool) {
	cache.add(collection, model)
	if cache.count >= maxBatchSize || endOfBatch {
		cache.flush()
	}
}

// doBulkWrite 发起一次BulkWrite;声明为变量便于单测替换底层驱动调用
var doBulkWrite = defaultDoBulkWrite

func defaultDoBulkWrite(collection *mongo.Collection, models []mongo.WriteModel) (*mongo.BulkWriteResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	return collection.BulkWrite(ctx, models, bulkWriteOptions)
}

// collectionName 安全获取collection名称(可能为nil)
func collectionName(collection *mongo.Collection) string {
	if collection == nil {
		return "<nil>"
	}
	return collection.Name()
}

// bulkWriteWithRetry 带重试的BulkWrite: 瞬时错误(网络抖动/超时)重试,其余错误立即放弃
// 本实现的所有写操作都是upsert/delete(天然幂等),重试整批不会造成数据错乱
func bulkWriteWithRetry(collection *mongo.Collection, models []mongo.WriteModel) error {
	for attempt := 0; attempt <= maxRetryCount; attempt++ {
		if attempt > 0 {
			time.Sleep(retryInterval)
		}
		result, err := doBulkWrite(collection, models)
		if err == nil {
			log.Infof("bulk write succeeded after %d retries, collection=%s count=%d",
				attempt, collectionName(collection), len(models))
			checkBulkWriteResult(collection, models, result)
			return nil
		}
		if !retryableBulkWrite(err) {
			log.Errorf("bulk write failed(non-retryable), collection=%s count=%d err=%v",
				collectionName(collection), len(models), err)
			return err
		}
		if attempt == maxRetryCount {
			log.Errorf("bulk write failed after %d retries, collection=%s count=%d err=%v",
				maxRetryCount, collectionName(collection), len(models), err)
			return err
		}
		log.Warnf("bulk write attempt %d failed, retrying: collection=%s count=%d err=%v",
			attempt+1, collectionName(collection), len(models), err)
	}

	return nil
}

// retryableBulkWrite 判断错误是否为可重试的瞬时错误(网络抖动/主从切换/超时等)
func retryableBulkWrite(err error) bool {
	if err == nil {
		return false
	}
	//命令级错误(网络中断、超时、主从切换): whole batch未生效,可安全重试
	if mongo.IsTimeout(err) || mongo.IsNetworkError(err) {
		return true
	}
	var bwe mongo.BulkWriteException
	if errors.As(err, &bwe) {
		//部分写错误: ordered(false)下成功部分已生效,重试整批会造成重复写,
		//但本实现的所有写操作都是upsert/delete(天然幂等),重复执行结果一致,可重试
		return true
	}
	return false
}

// checkBulkWriteResult 校验实际生效条数: 不等说明部分操作被版本条件(CAS)过滤或写入失败
func checkBulkWriteResult(collection *mongo.Collection, models []mongo.WriteModel, result *mongo.BulkWriteResult) {
	if result == nil {
		return
	}
	realChanged := result.MatchedCount + result.InsertedCount + result.DeletedCount + result.UpsertedCount
	if realChanged != int64(len(models)) {
		log.Errorf("bulk write mismatch, collection=%s total=%d matched=%d modified=%d deleted=%d upserted=%d",
			collectionName(collection), len(models), result.MatchedCount, result.ModifiedCount, result.DeletedCount, result.UpsertedCount)
	}
}

// workerCaches 每个db worker一个批量缓冲区,下标与workerPool中的worker一一对应;
// 由InitDBWorkerPool在配置读取后创建
var workerCaches []*bulkCache

// InitDBWorkerPool 创建db写worker池及配套的批量缓冲区(mongo+redis),并启动flush检查协程
// 必须在viper.ReadInConfig之后调用(包级变量初始化早于配置读取,直接读viper只会得到零值);
// 由InitMongoDB内部调用,业务侧无需单独调用
func InitDBWorkerPool() {
	dbWorkerCount = viperGetInt("executor.db.workCount", defaultDbWorkerCount)
	queSize := viperGetInt("executor.db.queSize", defaultDbQueSize)
	workerPool = gopool.StartNewWorkerPool(dbWorkerCount, queSize)
	workerCaches = newWorkerCaches(dbWorkerCount)
	redisWorkerCaches = newRedisWorkerCaches(dbWorkerCount)
	StartFlushChecker()
}

// viperGetInt 读取int配置,未配置(<=0)时返回默认值
func viperGetInt(key string, def int) int {
	if v := viper.GetInt(key); v > 0 {
		return v
	}
	return def
}

func newWorkerCaches(n int) []*bulkCache {
	caches := make([]*bulkCache, n)
	for i := range caches {
		caches[i] = newBulkCache()
	}
	return caches
}

// errDBWorkerPoolNotInit db worker池未初始化: 需先调用InitMongoDB(或InitDBWorkerPool)
var errDBWorkerPoolNotInit = errors.New("mongodb db worker pool not init, call InitMongoDB first")

// dbPoolReady db worker池是否已初始化
func dbPoolReady() bool {
	return workerPool != nil && len(workerCaches) == dbWorkerCount && len(redisWorkerCaches) == dbWorkerCount
}

// submitBulkTask 提交批量写任务到hashCode对应的db worker:
// 任务在该worker goroutine上串行执行,与该worker上的其他db写操作保持先后顺序;
// 缓冲区按worker隔离,flush时机见StartFlushChecker
func submitBulkTask(hashCode int64, task func(cache *bulkCache, endOfBatch bool)) error {
	if !dbPoolReady() {
		return errDBWorkerPoolNotInit
	}
	return workerPool.SubmitBatchTask(hashCode, func(endOfBatch bool) {
		task(workerBulkCache(hashCode), endOfBatch)
	})
}

// workerBulkCache 返回hashCode对应的worker批量缓冲区
// 缓冲区只在owner worker goroutine上读写,无需加锁
func workerBulkCache(hashCode int64) *bulkCache {
	return workerCaches[int(hashCode&0x7FFFFFFF)%dbWorkerCount]
}

// StartFlushChecker 启动后台flush检查协程(进程生命周期内只需调用一次):
// 每flushCheckInterval检查一遍所有worker缓冲(mongo+redis),超时的提交到owner worker上flush
// 后台协程只读取原子量firstAddNano判断是否超时,真正的flush仍投递回owner worker执行,
// 以保持与该worker上其他写操作的串行顺序
func StartFlushChecker() {
	go func() {
		ticker := time.NewTicker(flushCheckInterval)
		defer ticker.Stop()
		for range ticker.C {
			for i := 0; i < dbWorkerCount; i++ {
				workerIndex := i
				if workerCaches[i].stale() {
					mongoCache := workerCaches[i]
					_ = workerPool.SubmitBatchTask(int64(workerIndex), func(endOfBatch bool) {
						_ = endOfBatch
						mongoCache.flushIfStale()
					})
				}
				if redisWorkerCaches[i].stale() {
					redisCache := redisWorkerCaches[i]
					_ = workerPool.SubmitBatchTask(int64(workerIndex), func(endOfBatch bool) {
						_ = endOfBatch
						redisCache.flushIfStale()
					})
				}
			}
		}
	}()
}

// FlushAllBuffers 关服前调用: 等待所有worker排空队列后,flush全部剩余缓冲(mongo+redis)
// 保证优雅关服时不丢失内存中的批量写操作
// 每个worker的flush任务排在队列末尾,因此执行时该worker上先前排队的写操作都已完成入缓冲
func FlushAllBuffers() {
	if !dbPoolReady() {
		return
	}
	var wg sync.WaitGroup
	wg.Add(dbWorkerCount)
	for i := 0; i < dbWorkerCount; i++ {
		mongoCache, redisCache, workerIndex := workerCaches[i], redisWorkerCaches[i], i
		_ = workerPool.SubmitTask(int64(workerIndex), func() {
			defer wg.Done()
			mongoCache.flush()
			redisCache.flush()
		})
	}
	wg.Wait()
}
