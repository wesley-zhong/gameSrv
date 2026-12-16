package watcher

import (
	"gameSrv/pkg/client"
	"gameSrv/pkg/discover"
	"gameSrv/pkg/global"
	"gameSrv/pkg/log"

	"go.etcd.io/etcd/api/v3/mvccpb"
)

func OnDiscoveryServiceChange(node *discover.Node, event mvccpb.Event_EventType) {
	switch event {
	case mvccpb.Event_PUT:
		clientConnect := client.InnerClientConnect(node.Type, node.Addr, global.SelfServerType)
		node.ChannelContext = clientConnect
	case mvccpb.Event_DELETE:
		if node.ChannelContext != nil {
			if err := node.ChannelContext.Ctx.Close(); err != nil {
				log.Errorf("close inner client failed: %v", err)
			}
		}
	}
}
