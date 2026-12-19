package main

import (
	"fmt"
	"gameSrv/pkg/discover"
	"gameSrv/pkg/global"
	"gameSrv/pkg/log"
	"gameSrv/pkg/tcp"
	_ "gameSrv/router/constants"
	_ "gameSrv/router/controller"
	"gameSrv/router/network"
	"gameSrv/router/watcher"
	"runtime/debug"
	"sync"

	"github.com/spf13/viper"
	"go.uber.org/zap/zapcore"
)

func main() {
	var loopWG sync.WaitGroup
	loopWG.Add(1)
	defer func() {
		if x := recover(); x != nil {
			s := string(debug.Stack())
			fmt.Printf("err=%v, stack=%s", x, s)
			loopWG.Add(-1)
		}
	}()

	viper.SetConfigName("config")               // 配置文件名，不需要后缀名
	viper.SetConfigType("yml")                  // 配置文件格式
	viper.AddConfigPath("/etc/router/configs/") // 查找配置文件的路径
	viper.AddConfigPath("./configs/")
	viper.AddConfigPath("./router/configs/") // 查找配置文件的路径
	err := viper.ReadInConfig()              // 查找并读取配置文件
	if err != nil {
		loopWG.Add(-1) // 处理错误
		panic(fmt.Errorf("Fatal error configs file: %w \n", err))
	}

	log.Init("./log/router.log", zapcore.InfoLevel, true)

	if err := discover.Init(viper.GetViper(), global.ROUTER); err != nil {
		loopWG.Done()
		panic(fmt.Sprintf("discover init failed: %v", err))
	}

	handler := &network.ServerEventHandler{}
	go tcp.ServerStartWithDeCode(viper.GetInt32("port"), handler, &tcp.DefaultCodec{})
	err = discover.InitDiscoverAndRegister(viper.GetViper(), watcher.OnDiscoveryServiceChange)
	if err != nil {
		loopWG.Done()
		panic(err)
	}
	loopWG.Wait()
}
