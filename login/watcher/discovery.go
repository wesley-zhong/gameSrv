package watcher

import (
	"gameSrv/pkg/discover"
	"gameSrv/pkg/log"
	"go.etcd.io/etcd/api/v3/mvccpb"
	"strconv"
	"sync"
)

var (
	gateWayInfoLock sync.RWMutex
	GateWayInfoMap  = map[string]*GateWayInfo{}
)

// BalanceGateNode 返回一个可用的网关节点(当前为随机取第一个)。
func BalanceGateNode() *GateWayInfo {
	gateWayInfoLock.RLock()
	defer gateWayInfoLock.RUnlock()
	for _, v := range GateWayInfoMap {
		return v
	}
	return nil
}

type GateWayInfo struct {
	PlayerCount int
	Node        *discover.Node
}

func OnDiscoveryServiceChange(node *discover.Node, event mvccpb.Event_EventType) {
	log.Infof("========== watch service %s", node)
	switch event {
	case mvccpb.PUT:
		onlicount, err := strconv.Atoi(node.MetaData["cu"])
		if err != nil {
			onlicount = 0
		}
		gateWayInfoLock.Lock()
		info := GateWayInfoMap[node.ServiceId]
		if info == nil {
			info = &GateWayInfo{
				Node: node,
			}
			GateWayInfoMap[node.ServiceId] = info
		}
		info.PlayerCount = onlicount
		gateWayInfoLock.Unlock()
	case mvccpb.DELETE:
		gateWayInfoLock.Lock()
		delete(GateWayInfoMap, node.ServiceId)
		gateWayInfoLock.Unlock()
	}
}
