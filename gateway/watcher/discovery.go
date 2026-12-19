package watcher

import (
	"gameSrv/pkg/client"
	"gameSrv/pkg/discover"
	"gameSrv/pkg/global"
	"gameSrv/pkg/log"
	"sync"
	"time"

	"go.etcd.io/etcd/api/v3/mvccpb"
)

var connecting sync.Map // serviceId -> struct{}，防止重复发起连接

const (
	// connectRetryDelay 初次连接失败后的重试初始间隔
	connectRetryDelay = time.Second
	// connectRetryMaxDelay 连接重试的最大间隔
	connectRetryMaxDelay = 10 * time.Second
)

func OnDiscoveryServiceChange(node *discover.Node, event mvccpb.Event_EventType) {
	switch event {
	case mvccpb.PUT:
		if _, busy := connecting.LoadOrStore(node.ServiceId, struct{}{}); busy {
			return
		}
		go func() {
			defer connecting.Delete(node.ServiceId)
			clientConnect := client.InnerClientConnect(node.Type, node.Addr, global.SelfServerType)
			if clientConnect == nil {
				// 对端可能尚未启动完成,退避重试直到节点被删除
				retryConnect(node)
				return
			}
			clientConnect.ServiceId = node.ServiceId
			if !discover.DiscoverService.SetChannelContext(node.ServiceId, clientConnect) {
				// 节点已被删除,放弃这条连接
				clientConnect.Ctx.Close()
				return
			}
		}()
	case mvccpb.DELETE:
		// 连接由 discover 层统一关闭,这里只清理 InnerClientMap
		client.DelInnerClientConnect(node.Type, node.ServiceId)
	}
}

// retryConnect 按退避间隔重试连接,节点从 etcd 消失后停止重试。
func retryConnect(node *discover.Node) {
	delay := connectRetryDelay
	for {
		time.Sleep(delay)
		delay = min(delay*2, connectRetryMaxDelay)
		if discover.DiscoverService.GetNode(node.ServiceId) == nil {
			return
		}
		reconnected := client.InnerClientConnect(node.Type, node.Addr, global.SelfServerType)
		if reconnected == nil {
			log.Infof("connect service=%s addr=%s failed, retry in %v", node.ServiceId, node.Addr, delay)
			continue
		}
		reconnected.ServiceId = node.ServiceId
		if !discover.DiscoverService.SetChannelContext(node.ServiceId, reconnected) {
			reconnected.Ctx.Close()
			return
		}
		log.Infof("connected to service=%s addr=%s", node.ServiceId, node.Addr)
		return
	}
}

// OnInnerClientClosed 由内部连接触发 OnClosed 时调用：
// 清理 InnerClientMap 中的过期连接，并按 etcd 上仍在的节点信息异步重连。
func OnInnerClientClosed(closed *client.ConnInnerClientContext) {
	if closed == nil {
		return
	}

	client.RemoveInnerClient(closed)
	if closed.ServiceId == "" {
		return
	}

	if discover.DiscoverService == nil {
		return
	}
	node := discover.DiscoverService.GetNode(closed.ServiceId)
	if node == nil {
		// etcd 上节点已删除，无需重连（DELETE 事件路径会负责清理）
		return
	}

	if _, busy := connecting.LoadOrStore(node.ServiceId, struct{}{}); busy {
		return
	}
	go func() {
		defer connecting.Delete(node.ServiceId)
		reconnected := client.InnerClientConnect(node.Type, node.Addr, global.SelfServerType)
		if reconnected == nil {
			retryConnect(node)
			return
		}
		reconnected.ServiceId = node.ServiceId
		if !discover.DiscoverService.SetChannelContext(node.ServiceId, reconnected) {
			reconnected.Ctx.Close()
			return
		}
		log.Infof("reconnected to service=%s addr=%s", node.ServiceId, node.Addr)
	}()
}
