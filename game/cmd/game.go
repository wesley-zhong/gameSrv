package main

import (
	"fmt"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"

	"gameSrv/game/active"
	_ "gameSrv/game/constants"
	"gameSrv/game/controller"
	"gameSrv/game/dal"
	"gameSrv/game/executor"
	"gameSrv/game/gamedata"
	"gameSrv/game/gametimer"
	"gameSrv/game/network"
	"gameSrv/game/player"
	"gameSrv/game/quest"
	"gameSrv/game/unlock"
	"gameSrv/game/watcher"
	"gameSrv/pkg/client"
	"gameSrv/pkg/discover"
	"gameSrv/pkg/global"
	"gameSrv/pkg/log"
	"gameSrv/pkg/tcp"
	"gameSrv/pkg/web"

	"github.com/panjf2000/gnet/v2"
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
		}
	}()

	defer log.Sync()

	viper.AddConfigPath("./configs/")
	viper.AddConfigPath("./game/configs/") // 查找配置文件的路径

	viper.SetConfigName("config")             // 配置文件名，不需要后缀名
	viper.SetConfigType("yml")                // 配置文件格式
	viper.AddConfigPath("/etc/game/configs/") // 查找配置文件的路径

	//支持环境变量覆盖配置(如 MONGO_USER/MONGO_PASSWORD/REDIS_PASSWORD),避免凭据硬编码在配置文件
	viper.AutomaticEnv()
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	err := viper.ReadInConfig() // 查找并读取配置文件

	if err != nil { // 处理错误
		panic(fmt.Sprintf("Fatal error configs file: %v \n", err))
	}
	log.Init("./log/game.log", zapcore.InfoLevel, true)

	//内部服务器间握手密钥
	client.InnerToken = viper.GetString("inner.token")

	//for performance (pprof), bind to localhost only
	go func() {
		pprofAddr := viper.GetString("pprof.addr")
		if pprofAddr == "" {
			pprofAddr = "localhost:6060"
		}
		if err := http.ListenAndServe(pprofAddr, nil); err != nil {
			log.Errorf("pprof server error: %v", err)
		}
	}()

	//start game timer wheel (delayed save / buff timers depend on it)
	gametimer.Start()

	//init async executor
	executor.InitExecutorWithConf()
	//mongodb init
	if err := dal.InitMongoDB(viper.GetString("mongo.Addr"), viper.GetString("mongo.userName"), viper.GetString("mongo.password")); err != nil {
		panic(fmt.Sprintf("init mongodb failed: %v", err))
	}
	if err := dal.InitRedisDB(viper.GetString("redis.addr"), viper.GetString("redis.password")); err != nil {
		panic(fmt.Sprintf("init redis failed: %v", err))
	}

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
	port := viper.GetInt32("port")
	serverNetworkHandler := &network.ServerEventHandler{}
	go tcp.ServerStartWithDeCode(port, serverNetworkHandler, &tcp.DefaultCodec{})

	//init tcp client
	clientHandler := &network.ClientEventHandler{}
	if err := tcp.ClientStart(clientHandler,
		gnet.WithMulticore(true),
		gnet.WithReusePort(true),
		gnet.WithTicker(true),
		gnet.WithTCPNoDelay(gnet.TCPNoDelay)); err != nil {
		panic(fmt.Sprintf("init tcp client failed: %v", err))
	}

	// start http server
	httpServer := web.NewHttpServer()
	loginController := &controller.Login{}
	httpServer.HttpMethod.RegisterController(loginController)
	httpPort := viper.GetInt32("http.port")
	if httpPort == 0 {
		httpPort = 7788
	}
	go httpServer.WebAppStart(httpPort)

	// msg Register
	if err := discover.Init(viper.GetViper(), global.GAME); err != nil {
		panic(fmt.Sprintf("discover init failed: %v", err))
	}

	////register to etcd
	err = discover.InitDiscoverAndRegister(viper.GetViper(), watcher.OnDiscoveryServiceChange)
	if err != nil {
		panic(err)
	}

	//wait for SIGINT/SIGTERM, then shut down gracefully
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigChan
	log.Infof("received signal %v, shutting down gracefully...", sig)

	//1. stop accepting new connections / messages
	tcp.ServerStop(port)

	//2. flush all online players' dirty data
	player.SaveAllDirtyData()

	//3. stop timer wheel
	gametimer.Stop()

	//4. deregister from etcd (revoke lease so peers notice immediately)
	if discover.ServiceRegisterInstance != nil {
		if err := discover.ServiceRegisterInstance.Close(); err != nil {
			log.Errorf("deregister from etcd failed: %v", err)
		}
	}
	if discover.DiscoverService != nil {
		_ = discover.DiscoverService.Close()
	}

	tcp.ClientStop()

	log.Infof("shutdown finished")
	loopWG.Done()
}
