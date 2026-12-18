package orm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"gameSrv/pkg/log"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// defaultWALDir WAL目录默认值(相对服务运行目录),可通过配置orm.wal.path覆盖
const defaultWALDir = "./log/orm_wal"

// WAL文件名,mongo/redis各一个,回放互不依赖
const (
	walMongoFile = "mongo.wal"
	walRedisFile = "redis.wal"
)

var (
	walMu     sync.Mutex
	walDir    string
	walUsable bool
	walOnce   = &sync.Once{}
)

// walReady 懒初始化WAL目录(首次使用时viper配置已加载);
// 目录不可用时禁用WAL,仅记录日志,不影响主流程
func walReady() bool {
	walOnce.Do(func() {
		dir := viper.GetString("orm.wal.path")
		if dir == "" {
			dir = defaultWALDir
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Errorf("wal dir create failed, wal disabled: dir=%s err=%v", dir, err)
			return
		}
		walDir = dir
		walUsable = true
	})
	return walUsable
}
func appendWAL(fileName string, record any) {
	if !walReady() {
		return
	}
	data, err := json.Marshal(record)
	if err != nil {
		log.Errorf("wal marshal failed: %v", err)
		return
	}
	walMu.Lock()
	defer walMu.Unlock()
	f, err := os.OpenFile(filepath.Join(walDir, fileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.Errorf("wal open failed: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		log.Errorf("wal write failed: %v", err)
	}
}

// replayWAL 回放WAL文件: 逐行交给replay尝试重放,
// 重放失败的记录保留在文件中等待下次启动;全部成功后删除文件
// replay返回nil表示该行已处理成功(或为无法恢复的损坏行,丢弃)
func replayWAL(fileName string, replay func(line []byte) error) {
	if !walReady() {
		return
	}
	path := filepath.Join(walDir, fileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Errorf("wal read failed: file=%s err=%v", fileName, err)
		}
		return
	}

	var failed bytes.Buffer
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		if err := replay(line); err != nil {
			log.Errorf("wal replay failed, keep for next startup: file=%s err=%v", fileName, err)
			failed.Write(line)
			failed.WriteByte('\n')
		}
	}

	//只保留重放失败的记录;全部成功则直接删除文件
	if failed.Len() == 0 {
		_ = os.Remove(path)
		return
	}
	if err := os.WriteFile(path, failed.Bytes(), 0o644); err != nil {
		log.Errorf("wal rewrite failed: file=%s err=%v", fileName, err)
	}
}

// ---------------------------- mongo WAL ----------------------------

// walMongoOp 单个写操作的持久化形态:
// Filter/Payload为bson.Marshal后的原始字节(json中自动base64),
// 回放时用bson.Raw直接还原,避免丢失类型信息
type walMongoOp struct {
	Op      string `json:"op"`           // insert|replace|update|delete
	Filter  []byte `json:"f,omitempty"`  // 匹配条件bson字节
	Payload []byte `json:"p,omitempty"`  // 替换文档/更新语句/插入文档bson字节
	Upsert  bool   `json:"u,omitempty"`  // replace/update的upsert标志
}

// walMongoBatch 一批失败的mongo写操作
type walMongoBatch struct {
	DB   string       `json:"db"`
	Coll string       `json:"c"`
	Ops  []walMongoOp `json:"ops"`
}

// persistMongoBatch 重试耗尽后把整批写操作落盘,等待下次启动重放
func persistMongoBatch(db, coll string, models []mongo.WriteModel) {
	if !walReady() {
		return
	}
	batch := walMongoBatch{DB: db, Coll: coll}
	for _, m := range models {
		op, err := mongoOpToWAL(m)
		if err != nil {
			//单个操作不可序列化: 跳过并记录,不影响其余操作落盘
			log.Errorf("wal op convert failed, skip: %v", err)
			continue
		}
		batch.Ops = append(batch.Ops, op)
	}
	if len(batch.Ops) == 0 {
		return
	}
	appendWAL(walMongoFile, batch)
	log.Warnf("mongo batch persisted to wal, db=%s coll=%s count=%d", db, coll, len(batch.Ops))
}

// mongoOpToWAL WriteModel转可序列化形态
func mongoOpToWAL(m mongo.WriteModel) (walMongoOp, error) {
	switch model := m.(type) {
	case *mongo.InsertOneModel:
		payload, err := bson.Marshal(model.Document)
		if err != nil {
			return walMongoOp{}, err
		}
		return walMongoOp{Op: "insert", Payload: payload}, nil
	case *mongo.ReplaceOneModel:
		filter, err := bson.Marshal(model.Filter)
		if err != nil {
			return walMongoOp{}, err
		}
		payload, err := bson.Marshal(model.Replacement)
		if err != nil {
			return walMongoOp{}, err
		}
		op := walMongoOp{Op: "replace", Filter: filter, Payload: payload}
		if model.Upsert != nil {
			op.Upsert = *model.Upsert
		}
		return op, nil
	case *mongo.UpdateOneModel:
		filter, err := bson.Marshal(model.Filter)
		if err != nil {
			return walMongoOp{}, err
		}
		payload, err := bson.Marshal(model.Update)
		if err != nil {
			return walMongoOp{}, err
		}
		op := walMongoOp{Op: "update", Filter: filter, Payload: payload}
		if model.Upsert != nil {
			op.Upsert = *model.Upsert
		}
		return op, nil
	case *mongo.DeleteOneModel:
		filter, err := bson.Marshal(model.Filter)
		if err != nil {
			return walMongoOp{}, err
		}
		return walMongoOp{Op: "delete", Filter: filter}, nil
	}
	return walMongoOp{}, fmt.Errorf("unsupported write model %T", m)
}

// walOpToModel 从持久化形态还原WriteModel(bson.Raw可直接被驱动marshal)
func walOpToModel(op walMongoOp) mongo.WriteModel {
	switch op.Op {
	case "insert":
		return mongo.NewInsertOneModel().SetDocument(bson.Raw(op.Payload))
	case "replace":
		m := mongo.NewReplaceOneModel().
			SetFilter(bson.Raw(op.Filter)).
			SetReplacement(bson.Raw(op.Payload))
		if op.Upsert {
			m.SetUpsert(true)
		}
		return m
	case "update":
		m := mongo.NewUpdateOneModel().
			SetFilter(bson.Raw(op.Filter)).
			SetUpdate(bson.Raw(op.Payload))
		if op.Upsert {
			m.SetUpsert(true)
		}
		return m
	case "delete":
		return mongo.NewDeleteOneModel().SetFilter(bson.Raw(op.Filter))
	}
	return nil
}

// walMongoColl 按库名/表名解析collection;声明为var便于单测替换
var walMongoColl = func(db, coll string) *mongo.Collection {
	if mongoClient == nil {
		return nil
	}
	return mongoClient.Database(db).Collection(coll)
}

// replayMongoWAL 启动时回放mongo WAL: 由InitMongoDB在连接建立后调用
func replayMongoWAL() {
	replayWAL(walMongoFile, func(line []byte) error {
		var batch walMongoBatch
		if err := json.Unmarshal(line, &batch); err != nil {
			//损坏行无法恢复,记录后丢弃
			log.Errorf("wal corrupt line dropped: %v", err)
			return nil
		}
		coll := walMongoColl(batch.DB, batch.Coll)
		if coll == nil {
			return fmt.Errorf("collection unavailable, db=%s coll=%s", batch.DB, batch.Coll)
		}
		models := make([]mongo.WriteModel, 0, len(batch.Ops))
		for _, op := range batch.Ops {
			if m := walOpToModel(op); m != nil {
				models = append(models, m)
			}
		}
		if len(models) == 0 {
			return nil
		}
		return bulkWriteWithRetry(coll, models)
	})
}

// ---------------------------- redis WAL ----------------------------

// walRedisBatch 一批失败的redis写操作
type walRedisBatch struct {
	KV map[string]string `json:"kv"`
}

// persistRedisBatch 重试耗尽后把整批键值对落盘,等待下次启动重放
func persistRedisBatch(kv map[string]string) {
	if !walReady() || len(kv) == 0 {
		return
	}
	appendWAL(walRedisFile, walRedisBatch{KV: kv})
	log.Warnf("redis batch persisted to wal, count=%d", len(kv))
}

// walRedisClient 回放使用的redis客户端;声明为var便于单测替换
var walRedisClient = func() *redis.Client {
	return Rdb
}

// replayRedisWAL 启动时回放redis WAL: 由InitRedis在连接建立后调用
func replayRedisWAL() {
	replayWAL(walRedisFile, func(line []byte) error {
		var batch walRedisBatch
		if err := json.Unmarshal(line, &batch); err != nil {
			log.Errorf("wal corrupt line dropped: %v", err)
			return nil
		}
		if len(batch.KV) == 0 {
			return nil
		}
		rdb := walRedisClient()
		if rdb == nil {
			return fmt.Errorf("redis client unavailable")
		}
		return redisMSetWithRetry(rdb, batch.KV)
	})
}
