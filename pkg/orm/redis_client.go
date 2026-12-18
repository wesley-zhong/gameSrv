package orm

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

var Rdb *redis.Client

func InitRedis(addr, password string) error {
	Rdb = redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           0,
		PoolSize:     100,
		MinIdleConns: 10,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := Rdb.Ping(ctx).Result(); err != nil {
		return err
	}

	//回放上次进程异常退出时落盘的失败写操作
	replayRedisWAL()
	return nil
}

func CloseRedis() error {
	//关服前先flush所有worker的批量写缓冲(mongo+redis),避免丢失内存中的操作
	FlushAllBuffers()

	if Rdb == nil {
		return nil
	}
	return Rdb.Close()
}

func GetRedisClient() *redis.Client {
	return Rdb
}
