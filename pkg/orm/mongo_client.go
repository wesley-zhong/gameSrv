package orm

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var mongoClient *mongo.Client

func InitMongoDB(addr, userName, pwd string) error {
	//db写worker池依赖viper配置,在此处(配置已读取)创建
	InitDBWorkerPool()

	mongoUrl := fmt.Sprintf("mongodb://%s", addr)

	opts := options.Client().
		ApplyURI(mongoUrl).
		SetAuth(options.Credential{
			Username: userName,
			Password: pwd,
		}).
		SetTimeout(10 * time.Second)

	client, err := mongo.Connect(opts)
	if err != nil {
		return fmt.Errorf("connect mongodb failed: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("ping mongodb failed: %w", err)
	}

	mongoClient = client

	//回放上次进程异常退出时落盘的失败写操作
	replayMongoWAL()

	return nil
}

func GetDBConnTable(dbName, tableName string) *mongo.Collection {
	if mongoClient == nil {
		return nil
	}
	return mongoClient.Database(dbName).Collection(tableName)
}

func CloseMongoDB() error {
	//关服前先flush所有worker的批量写缓冲,避免丢失内存中的操作
	FlushAllBuffers()

	if mongoClient == nil {
		return nil
	}
	return mongoClient.Disconnect(context.Background())
}
