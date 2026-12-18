package orm

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// withTempWAL 把WAL目录指向临时目录并重置懒初始化状态
func withTempWAL(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	viper.Set("orm.wal.path", dir)

	savedDir, savedUsable, savedOnce := walDir, walUsable, walOnce
	walDir, walUsable, walOnce = "", false, &sync.Once{} //重置懒初始化,使新目录生效
	t.Cleanup(func() {
		viper.Set("orm.wal.path", "")
		walDir, walUsable, walOnce = savedDir, savedUsable, savedOnce
	})
	return dir
}

// TestWALMongoPersistAndReplay mongo批次落盘后可完整回放
func TestWALMongoPersistAndReplay(t *testing.T) {
	walDir := withTempWAL(t)

	coll := &mongo.Collection{}
	models := []mongo.WriteModel{
		mongo.NewReplaceOneModel().
			SetFilter(bson.D{{Key: "_id", Value: int64(1)}}).
			SetReplacement(bson.D{{Key: "_id", Value: int64(1)}, {Key: "name", Value: "a"}}).
			SetUpsert(true),
		mongo.NewDeleteOneModel().SetFilter(bson.D{{Key: "_id", Value: int64(2)}}),
	}
	persistMongoBatch("game", "role", models)

	//文件应已写入
	path := filepath.Join(walDir, walMongoFile)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("wal file should exist: %v", err)
	}

	//替换回放目标,验证还原出的WriteModel
	var replayed []mongo.WriteModel
	oldColl := walMongoColl
	walMongoColl = func(db, collName string) *mongo.Collection {
		if db != "game" || collName != "role" {
			t.Fatalf("unexpected db/coll: %s/%s", db, collName)
		}
		return coll
	}
	oldBulkWrite := doBulkWrite
	doBulkWrite = func(_ *mongo.Collection, ms []mongo.WriteModel) (*mongo.BulkWriteResult, error) {
		replayed = append(replayed, ms...)
		return &mongo.BulkWriteResult{MatchedCount: int64(len(ms))}, nil
	}
	t.Cleanup(func() {
		walMongoColl = oldColl
		doBulkWrite = oldBulkWrite
	})

	replayMongoWAL()

	if len(replayed) != 2 {
		t.Fatalf("expected 2 replayed models, got %d", len(replayed))
	}
	rom, ok := replayed[0].(*mongo.ReplaceOneModel)
	if !ok {
		t.Fatalf("expected ReplaceOneModel, got %T", replayed[0])
	}
	f, _ := rom.Filter.(bson.Raw)
	if len(f) == 0 {
		t.Fatalf("filter should survive roundtrip")
	}
	dom, ok := replayed[1].(*mongo.DeleteOneModel)
	if !ok || dom.Filter == nil {
		t.Fatalf("expected DeleteOneModel with filter, got %T", replayed[1])
	}

	//全部回放成功后文件应被删除
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("wal file should be removed after successful replay")
	}
}

// TestWALRedisPersistAndReplay redis批次落盘后可完整回放
func TestWALRedisPersistAndReplay(t *testing.T) {
	walDir := withTempWAL(t)

	persistRedisBatch(map[string]string{"k1": "v1", "k2": "v2"})

	path := filepath.Join(walDir, walRedisFile)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("wal file should exist: %v", err)
	}

	var replayed map[string]string
	oldMSet := doRedisMSet
	doRedisMSet = func(_ *redis.Client, kv map[string]string) error {
		replayed = kv
		return nil
	}
	oldClient := walRedisClient
	walRedisClient = func() *redis.Client { return &redis.Client{} }
	t.Cleanup(func() {
		doRedisMSet = oldMSet
		walRedisClient = oldClient
	})

	replayRedisWAL()

	if len(replayed) != 2 || replayed["k1"] != "v1" || replayed["k2"] != "v2" {
		t.Fatalf("expected replayed kv map, got %v", replayed)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("wal file should be removed after successful replay")
	}
}

// TestWALReplayKeepsFailedRecords 回放失败的记录保留在文件中,等待下次启动
func TestWALReplayKeepsFailedRecords(t *testing.T) {
	walDir := withTempWAL(t)

	persistRedisBatch(map[string]string{"keep": "me"})

	oldMSet := doRedisMSet
	doRedisMSet = func(_ *redis.Client, _ map[string]string) error {
		return errors.New("still down")
	}
	t.Cleanup(func() { doRedisMSet = oldMSet })

	replayRedisWAL()

	//失败记录应保留
	path := filepath.Join(walDir, walRedisFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("wal file should be kept on replay failure: %v", err)
	}
	if !bytes.Contains(data, []byte("keep")) {
		t.Fatalf("wal should contain failed record, got %s", data)
	}
}

// TestWALCorruptLineDropped 损坏行被丢弃,不影响其余记录回放
func TestWALCorruptLineDropped(t *testing.T) {
	walDir := withTempWAL(t)
	walReady()

	//手写WAL: 一行损坏 + 一行正常
	path := filepath.Join(walDir, walRedisFile)
	content := "{corrupt-json}\n" + `{"kv":{"good":"one"}}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write wal failed: %v", err)
	}

	var replayed map[string]string
	oldMSet := doRedisMSet
	doRedisMSet = func(_ *redis.Client, kv map[string]string) error {
		replayed = kv
		return nil
	}
	oldClient := walRedisClient
	walRedisClient = func() *redis.Client { return &redis.Client{} }
	t.Cleanup(func() {
		doRedisMSet = oldMSet
		walRedisClient = oldClient
	})

	replayRedisWAL()

	if replayed == nil || replayed["good"] != "one" {
		t.Fatalf("good record should be replayed, got %v", replayed)
	}
	//损坏行丢弃+好记录回放成功 → 文件删除
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("wal file should be removed", )
	}
}
