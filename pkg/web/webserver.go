package web

import (
	"fmt"
	"gameSrv/pkg/log"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	jsoniter "github.com/json-iterator/go"
)

var json = jsoniter.ConfigCompatibleWithStandardLibrary

type Webapp struct {
	HttpMethod *HttpMethodWrap
}

func NewHttpServer() *Webapp {
	httpMethodController := &HttpMethodWrap{}
	httpMethodController.HttpInit()
	return &Webapp{HttpMethod: httpMethodController}
}

func (webApp *Webapp) WebAppStart(port int32) {
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()
	if err := r.SetTrustedProxies([]string{"127.0.0.1"}); err != nil {
		log.Errorf("SetTrustedProxies failed: %v", err)
	}
	r.POST("/", func(c *gin.Context) {
		//inner rpc
		var rpcReq RpcReq
		if err := c.ShouldBind(&rpcReq); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		serviceName := strings.ToLower(rpcReq.ServiceName)
		methodName := strings.ToLower(rpcReq.MethodName)
		aresMethod := webApp.HttpMethod.GetCallFun(serviceName, methodName)
		if aresMethod == nil {
			c.JSON(403, "server or method not found")
			return
		}

		param := reflect.New(aresMethod.ParamsType)
		realParam := param.Interface()
		if err := json.UnmarshalFromString(rpcReq.PayLoad, &realParam); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ret := aresMethod.Invoke(realParam)
		c.JSON(200, ret[0].Elem().Interface())
	})

	r.POST("/:serviceName/:methodName", func(c *gin.Context) {
		//inner restful or single server restful
		serviceName := strings.ToLower(c.Params.ByName("serviceName"))
		methodName := strings.ToLower(c.Params.ByName("methodName"))
		aresMethod := webApp.HttpMethod.GetCallFun(serviceName, methodName)
		if aresMethod == nil {
			c.JSON(403, "server or method not found")
			return
		}
		param := reflect.New(aresMethod.ParamsType)
		realParam := param.Interface()
		if err := c.ShouldBind(&realParam); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ret := aresMethod.Invoke(realParam)
		c.JSON(200, ret[0].Elem().Interface())
	})

	r.POST("/game/:serviceName/:methodName", func(c *gin.Context) {
		//by proxy such as nginx

		serviceName := c.Params.ByName("serviceName")
		methodName := c.Params.ByName("methodName")
		aresMethod := webApp.HttpMethod.GetCallFun(serviceName, methodName)
		if aresMethod == nil {
			c.JSON(403, "server or method not found")
			return
		}
		param := reflect.New(aresMethod.ParamsType)
		realParam := param.Interface()
		if err := c.ShouldBind(&realParam); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ret := aresMethod.Invoke(realParam)
		c.JSON(200, ret[0].Elem().Interface())
	})
	addr := fmt.Sprintf("0.0.0.0:%d", port)
	log.Infof(" ####  start http server on %d", port)
	if err := r.Run(addr); err != nil {
		log.Errorf("http server exited with error: %v", err)
	}
}
