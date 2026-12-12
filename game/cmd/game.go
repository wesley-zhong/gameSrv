package main

import (
	"fmt"
	"gameSrv/game/active"
	_ "gameSrv/game/constants"
	"gameSrv/game/controller"
	"gameSrv/game/dal"
	"gameSrv/game/executor"
	"gameSrv/game/gamedata"
	"gameSrv/game/network"
	"gameSrv/game/player"
	"gameSrv/game/quest"
	"gameSrv/game/unlock"
	"gameSrv/game/watcher"
	"gameSrv/pkg/discover"
	"gameSrv/pkg/global"
	"gameSrv/pkg/log"
	"gameSrv/pkg/tcp"
	"gameSrv/pkg/web"
	"runtime/debug"
	"sync"

	"github.com/panjf2000/gnet/v2"
	"github.com/spf13/viper"
	"go.uber.org/zap/zapcore"

	"net/http"
	_ "net/http/pprof"
)

func main() {
	var loopWG sync.WaitGroup
	loopWG.Add(1)
	defer func() {
		if x := recover(); x != nil {
			s := string(debug.Stack())
			fmt.Printf("err=%v, stack=%s", x, s)
		}
	}()

	defer log.Sync()
	//for performance
	go func() {
		http.ListenAndServe(":6060", nil)
	}()

	viper.AddConfigPath("./configs/")
	viper.AddConfigPath("./game/configs/") // 查找配置文件的路径

	viper.SetConfigName("config")             // 配置文件名，不需要后缀名
	viper.SetConfigType("yml")                // 配置文件格式
	viper.AddConfigPath("/etc/game/configs/") // 查找配置文件的路径

	err := viper.ReadInConfig() // 查找并读取配置文件

	if err != nil { // 处理错误
		panic(fmt.Sprintf("Fatal error configs file: %w \n", err))
	}
	log.Init("./log/game.log", zapcore.InfoLevel, true)

	//init async executor
	executor.InitExecutorWithConf()
	//mongodb init
	dal.InitMongoDB(viper.GetString("mongo.Addr"), viper.GetString("mongo.userName"), viper.GetString("mongo.password"))
	dal.InitRedisDB(viper.GetString("redis.addr"), viper.GetString("redis.password"))

	//game data init
	gamedata.LoadGameData()

	//event dispather
	player.InitEvents()
	// init modules
	quest.Init()
	unlock.InitEvents()

	//init activity
	active.PlayerActivityServiceInstance.Init()
	active.ActivityManagerInstance.StartLoadActivityConfig()

	//start server
	serverNetworkHandler := &network.ServerEventHandler{}
	go tcp.ServerStartWithDeCode(viper.GetInt32("port"), serverNetworkHandler, &tcp.DefaultCodec{})

	//init tcp client
	clientHandler := &network.ClientEventHandler{}
	tcp.ClientStart(clientHandler,
		gnet.WithMulticore(true),
		gnet.WithReusePort(true),
		gnet.WithTicker(true),
		gnet.WithTCPNoDelay(gnet.TCPNoDelay))

	// start http server
	httpServer := web.NewHttpServer()
	loginController := &controller.Login{}
	httpServer.HttpMethod.RegisterController(loginController)
	go httpServer.WebAppStart(7788)

	// msg Register
	discover.Init(viper.GetViper(), global.GAME)

	////register to etcd
	err = discover.InitDiscoverAndRegister(viper.GetViper(), watcher.OnDiscoveryServiceChange)
	if err != nil {
		panic(err)
		return
	}

	loopWG.Wait()
}
