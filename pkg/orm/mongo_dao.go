package orm

import (
	"context"
	"errors"
	"math"
	"time"

	"gameSrv/pkg/gopool"
	"gameSrv/pkg/log"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type MongodbDAO[T any] struct {
	Collection *mongo.Collection
}

var upsertOptions = options.Replace().SetUpsert(true)

// defaultDbWorkerCount/defaultDbQueSize 配置缺失时的默认值
const (
	defaultDbWorkerCount = 16
	defaultDbQueSize     = 256
)

var (
	// dbWorkerCount db写worker数量;所有mongodb写操作按hash路由到固定worker串行执行
	dbWorkerCount int
	// workerPool db写worker池;由InitDBWorkerPool在配置读取后创建
	workerPool *gopool.WorkerPool
)

const defaultTimeout = 5 * time.Second

// maxVer lastVer的"无效值": 大于等于该值时不附加ver CAS条件(即不校验版本)
// 调用方无需版本校验时传 math.MaxInt64
const maxVer = math.MaxInt64

// IVerDO DO可选实现的乐观锁接口,对应Java侧BaseDO.ver
// 实现后 AsyncBulkUpsert 会自动带上 ver<=obj.ver-1 的CAS条件;
// 未实现则退化为仅按 _id 匹配
type IVerDO interface {
	GetVer() int64
}

// lastVerOf 从DO推导CAS版本号: 对应Java侧 curVer = obj.getVer() - 1;
// DO未实现IVerDO时返回maxVer(即不校验版本)
func lastVerOf[T any](obj *T) int64 {
	if v, ok := any(obj).(IVerDO); ok {
		return v.GetVer() - 1
	}
	return maxVer
}

// casFilter 构造 _id + ver<=lastVer 的filter;lastVer>=maxVer时ver条件省略
func casFilter(id int64, lastVer int64) bson.D {
	filter := bson.D{{Key: "_id", Value: id}}
	if lastVer >= maxVer {
		return filter
	}
	return append(filter, bson.E{Key: "ver", Value: bson.D{{Key: "$lte", Value: lastVer}}})
}

func (dao *MongodbDAO[T]) FindOneById(id int64) (*T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	filter := bson.D{{Key: "_id", Value: id}}
	singleResult := dao.Collection.FindOne(ctx, filter)

	if err := singleResult.Err(); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		log.Error(err)
		return nil, err
	}

	obj := new(T)
	if err := singleResult.Decode(obj); err != nil {
		log.Error(err)
		return nil, err
	}
	return obj, nil
}

func (dao *MongodbDAO[T]) FindOne(filter any) (*T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	singleResult := dao.Collection.FindOne(ctx, filter)
	if err := singleResult.Err(); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		log.Error(err)
		return nil, err
	}

	obj := new(T)
	if err := singleResult.Decode(obj); err != nil {
		log.Error(err)
		return nil, err
	}
	return obj, nil
}

func (dao *MongodbDAO[T]) Insert(obj *T) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	_, err := dao.Collection.InsertOne(ctx, obj)
	return err
}

// Save 以id为主键整文档替换保存(upsert)
// 传入的id应与obj的主键一致
func (dao *MongodbDAO[T]) Save(id int64, obj *T) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	filter := bson.D{{Key: "_id", Value: id}}
	result, err := dao.Collection.ReplaceOne(ctx, filter, obj, upsertOptions)
	if err != nil {
		return err
	}
	//upsert场景: 新插入文档时ModifiedCount为0但UpsertedCount为1
	//文档内容完全相同时两者皆为0,也视为成功
	if result.MatchedCount > 0 || result.UpsertedCount > 0 {
		return nil
	}
	return errors.New("no document matched")
}

// AsyncSave 异步保存,任务投递到id hash对应的db worker上串行执行
// 执行前先刷写该worker上已缓冲的批量写,保证与AsyncBulkUpsert等批量操作之间的先后顺序
func (dao *MongodbDAO[T]) AsyncSave(id int64, obj *T) error {
	if !dbPoolReady() {
		return errDBWorkerPoolNotInit
	}
	return workerPool.SubmitTask(id, func() {
		workerBulkCache(id).flush()
		if err := dao.Save(id, obj); err != nil {
			log.Errorf("AsyncSave failed, id=%d err=%v", id, err)
		}
	})
}

// AsyncBulkUpsert 异步批量upsert整文档,对应Java侧 asyBulkUpInsert
// 与AsyncSave的区别: 写操作先进入worker私有的批量缓冲区,攒批后一次BulkWrite,
// 仅在worker队列排空(endOfBatch)或缓冲数达到上限时才真正落库,减少网络往返;
// 同一hashCode的操作在同一个worker上按提交顺序串行执行
// CAS版本号自动从DO获取: DO实现IVerDO时带上 ver<=obj.ver-1 条件(调用前obj应已ver+1),
// 防止旧数据覆盖新数据;未实现IVerDO则仅按_id匹配
func (dao *MongodbDAO[T]) AsyncBulkUpsert(hashCode int64, id int64, obj *T) error {
	return submitBulkTask(hashCode, func(cache *bulkCache, endOfBatch bool) {
		model := mongo.NewReplaceOneModel().
			SetFilter(casFilter(id, lastVerOf(obj))).
			SetReplacement(obj).
			SetUpsert(true)
		bulkUpdate(cache, dao.Collection, model, endOfBatch)
	})
}

// AsyncUpsertFields 异步批量更新部分字段,对应Java侧 asyUpsertFields
// fields为 field name -> value,只$set指定字段;
// lastVer为CAS版本号: 仅当库中ver<=lastVer才写入,并将ver置为lastVer+1;
// 不需要版本校验时传 maxVer(=math.MaxInt64),此时不修改ver字段
func (dao *MongodbDAO[T]) AsyncUpsertFields(hashCode int64, id int64, lastVer int64, fields map[string]any) error {
	return submitBulkTask(hashCode, func(cache *bulkCache, endOfBatch bool) {
		setFields := make(bson.M, len(fields)+1)
		for name, value := range fields {
			setFields[name] = value
		}
		//$set更新不会影响_id;upsert插入新文档时MongoDB会从filter中提取_id
		if lastVer < maxVer {
			setFields["ver"] = lastVer + 1
		}
		model := mongo.NewUpdateOneModel().
			SetFilter(casFilter(id, lastVer)).
			SetUpdate(bson.M{"$set": setFields}).
			SetUpsert(true)
		bulkUpdate(cache, dao.Collection, model, endOfBatch)
	})
}

// AsyncDelete 异步批量删除,对应Java侧 asyDeleteFromDB
func (dao *MongodbDAO[T]) AsyncDelete(hashCode int64, id int64) error {
	return submitBulkTask(hashCode, func(cache *bulkCache, endOfBatch bool) {
		model := mongo.NewDeleteOneModel().SetFilter(bson.D{{Key: "_id", Value: id}})
		bulkUpdate(cache, dao.Collection, model, endOfBatch)
	})
}

// AsyncInsertIntoField 异步批量向数组字段push元素,对应Java侧 asyInsertIntoField
func (dao *MongodbDAO[T]) AsyncInsertIntoField(hashCode int64, id int64, fieldName string, objs []any) error {
	return submitBulkTask(hashCode, func(cache *bulkCache, endOfBatch bool) {
		model := mongo.NewUpdateOneModel().
			SetFilter(bson.D{{Key: "_id", Value: id}}).
			SetUpdate(bson.M{"$push": bson.M{fieldName: bson.M{"$each": objs}}}).
			SetUpsert(true)
		bulkUpdate(cache, dao.Collection, model, endOfBatch)
	})
}

// AsyncRemoveFromField 异步批量从数组字段pull元素,对应Java侧 asyRemoveFromField
// subFieldName为数组元素内用于匹配的子字段名,如 "_id"
func (dao *MongodbDAO[T]) AsyncRemoveFromField(hashCode int64, id int64, fieldName, subFieldName string, objs []any) error {
	return submitBulkTask(hashCode, func(cache *bulkCache, endOfBatch bool) {
		model := mongo.NewUpdateOneModel().
			SetFilter(bson.D{{Key: "_id", Value: id}}).
			SetUpdate(bson.M{"$pull": bson.M{fieldName: bson.M{subFieldName: bson.M{"$in": objs}}}}).
			SetUpsert(true)
		bulkUpdate(cache, dao.Collection, model, endOfBatch)
	})
}

// AsyncExecuteEvent 对应Java侧 asyExeEvent: 先刷写该worker上已排队的批量缓冲,再执行task
// 用于保证task执行前,同一worker上先前的写操作已全部落库
func (dao *MongodbDAO[T]) AsyncExecuteEvent(hashCode int64, task func()) error {
	return submitBulkTask(hashCode, func(cache *bulkCache, _ bool) {
		cache.flush()
		task()
	})
}
