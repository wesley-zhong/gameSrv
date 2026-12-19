package main

import (
	"fmt"
	"gameSrv/login/controller"
	"gameSrv/login/dal"
	"gameSrv/login/watcher"
	"gameSrv/pkg/discover"
	"gameSrv/pkg/global"
	"gameSrv/pkg/log"
	"gameSrv/pkg/utils"
	"gameSrv/pkg/web"
	"net/http"
	_ "net/http/pprof"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/spf13/viper"
	"go.uber.org/zap/zapcore"
)

func main() {
	var loopWG sync.WaitGroup
	loopWG.Add(1)
	log.Init("./log/login.log", zapcore.InfoLevel, true)

	defer func() {
		if x := recover(); x != nil {
			s := string(debug.Stack())
			fmt.Printf("err=%v, stack=%s", x, s)
		}
	}()
	//for performance
	go func() {
		http.ListenAndServe("localhost:6061", nil)
	}()
	utils.IdGenInit(11, 22)

	viper.SetConfigName("config")              // 配置文件名，不需要后缀名
	viper.SetConfigType("yml")                 // 配置文件格式
	viper.AddConfigPath("/etc/login/configs/") // 查找配置文件的路径
	viper.AddConfigPath("./configs/")
	viper.AddConfigPath("./login/configs/") // 查找配置文件的路径
	//支持环境变量覆盖配置(如 MONGO_USER/MONGO_PASSWORD)
	viper.AutomaticEnv()
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	err := viper.ReadInConfig() // 查找并读取配置文件
	if err != nil {             // 处理错误
		panic(fmt.Errorf("Fatal error configs file: %w \n", err))
	}

	//mongodb init
	dal.InitMongoDB(viper.GetString("mongo.Addr"), viper.GetString("mongo.userName"), viper.GetString("mongo.password"))
	//	dal.InitRedisDB(viper.GetString("redis.addr"), viper.GetString("redis.password"))

	//init discover
	if err := discover.Init(viper.GetViper(), global.LOGIN); err != nil {
		panic(fmt.Sprintf("discover init failed: %v", err))
	}

	//start server
	server := web.NewHttpServer()
	controller.Init(server.HttpMethod)
	////register to etcd

	//go
	err = discover.InitDiscoverAndRegister(viper.GetViper(), watcher.OnDiscoveryServiceChange)

	if err != nil {
		panic(err)
	}
	server.WebAppStart(viper.GetInt32("port"))
	loopWG.Wait()
}
