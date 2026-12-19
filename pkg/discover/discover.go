package discover

import (
	"context"
	"encoding/json"
	"gameSrv/pkg/client"
	"gameSrv/pkg/global"
	"gameSrv/pkg/log"
	"sync"
	"time"

	"go.etcd.io/etcd/api/v3/mvccpb"
	clientv3 "go.etcd.io/etcd/client/v3"
)

var DiscoverService *ServiceDiscovery

const (
	etcdRequestTimeout = 5 * time.Second
	resyncDelay        = 3 * time.Second
)

type ServiceDiscovery struct {
	cli        *clientv3.Client
	serverList map[string]*Node
	lock       sync.RWMutex
	onChanged  OnWatchServiceChanged
}

type Node struct {
	ServiceName    string
	ServiceId      string
	RegisterTime   int64
	Addr           string
	MetaData       map[string]string
	Type           global.GameServerType
	Port           int32
	ChannelContext *client.ConnInnerClientContext `json:"-"`

	// owner 指向管理该节点的 ServiceDiscovery,用于加锁读写 ChannelContext;
	// 由 ServiceDiscovery 在节点入表时设置,MySelfNode 等游离节点为 nil。
	owner *ServiceDiscovery `json:"-"`
}

func (node *Node) getKey() string {
	return node.ServiceId
}

func (node *Node) getValue() string {
	marshal, err := json.Marshal(node)
	if err != nil {
		return ""
	}
	return string(marshal)
}

func NewServiceDiscovery(endpoints []string) (*ServiceDiscovery, error) {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   endpoints,
		DialTimeout: etcdRequestTimeout,
	})
	if err != nil {
		log.Error(err)
		return nil, err
	}

	return &ServiceDiscovery{
		cli:        cli,
		serverList: make(map[string]*Node),
	}, nil
}

func (s *ServiceDiscovery) WatchService(prefixes []string) error {
	for _, prefix := range prefixes {
		ctx, cancel := context.WithTimeout(context.Background(), etcdRequestTimeout)
		resp, err := s.cli.Get(ctx, prefix, clientv3.WithPrefix())
		cancel()
		if err != nil {
			return err
		}
		log.Infof("watch service prefix: %s", prefix)

		for _, ev := range resp.Kvs {
			s.SetServiceList(string(ev.Key), string(ev.Value))
		}

		// 从快照 revision+1 开始 watch,保证快照与后续事件之间没有空窗
		go s.watcher(prefix, resp.Header.Revision+1)
	}
	return nil
}

// watcher 监听 prefix 下的变更;watch channel 关闭(revision 压缩/etcd 长时间不可用等,
// client 内部无法自动恢复的情况)时,重新拉取快照并重建 watch,而不是静默退出。
func (s *ServiceDiscovery) watcher(prefix string, rev int64) {
	log.Infof("watching prefix: %s rev=%d", prefix, rev)
	watchRev := rev
	for {
		rch := s.cli.Watch(context.Background(), prefix, clientv3.WithPrefix(), clientv3.WithRev(watchRev))

		closed := false
		for wresp := range rch {
			if err := wresp.Err(); err != nil {
				// OutOfRange/Compacted 等错误 client 不会自动恢复,需要重建 watch
				log.Errorf("watch prefix %s error: %v", prefix, err)
				closed = true
				break
			}
			for _, ev := range wresp.Events {
				switch ev.Type {
				case mvccpb.PUT:
					s.SetServiceList(string(ev.Kv.Key), string(ev.Kv.Value))
				case mvccpb.DELETE:
					s.DelServiceList(string(ev.Kv.Key))
				}
			}
		}
		if !closed {
			closed = true
			log.Warnf("watch prefix %s channel closed, re-syncing", prefix)
		}

		// 重新同步:先拉快照,再从快照 revision+1 重建 watch
		resynced := false
		for !resynced {
			ctx, cancel := context.WithTimeout(context.Background(), etcdRequestTimeout)
			resp, err := s.cli.Get(ctx, prefix, clientv3.WithPrefix())
			cancel()
			if err != nil {
				log.Errorf("re-sync prefix %s failed: %v, retry in %v", prefix, err, resyncDelay)
				time.Sleep(resyncDelay)
				continue
			}
			s.applySnapshot(prefix, resp)
			watchRev = resp.Header.Revision + 1
			resynced = true
		}
	}
}

// applySnapshot 用 etcd 当前全量数据校正本地节点列表(处理本地多出的幽灵节点)。
func (s *ServiceDiscovery) applySnapshot(prefix string, resp *clientv3.GetResponse) {
	s.lock.Lock()
	current := make(map[string]struct{}, len(resp.Kvs))
	for _, ev := range resp.Kvs {
		current[string(ev.Key)] = struct{}{}
	}
	var ghosts []string
	for key := range s.serverList {
		if _, ok := current[key]; !ok {
			ghosts = append(ghosts, key)
		}
	}
	nodes := make([]*Node, 0, len(ghosts))
	for _, key := range ghosts {
		node := s.serverList[key]
		delete(s.serverList, key)
		nodes = append(nodes, node)
	}
	s.lock.Unlock()

	for _, node := range nodes {
		s.cleanupNode(node)
	}
	for _, ev := range resp.Kvs {
		s.SetServiceList(string(ev.Key), string(ev.Value))
	}
}

// cleanupNode 关闭节点关联的内部连接并通知上层。
func (s *ServiceDiscovery) cleanupNode(node *Node) {
	if node == nil {
		return
	}
	if ctx := node.GetChannelContext(); ctx != nil && ctx.Ctx != nil {
		if err := ctx.Ctx.Close(); err != nil {
			log.Errorf("close inner client failed, serviceId=%s err=%v", node.ServiceId, err)
		}
	}
	log.Infof("delete service: id=%s", node.ServiceId)
	s.onChanged(node, mvccpb.DELETE)
}

// SetServiceList 处理 PUT 事件: 新节点直接加入;已存在节点更新元数据并复用已有连接。
// 注意: 同一 key 的 PUT 意味着对端可能已经重启,旧连接可能指向已死进程,由上层
// 通过 onChanged(PUT) 决定是否重连。
func (s *ServiceDiscovery) SetServiceList(key, val string) {
	node := &Node{}
	if err := json.Unmarshal([]byte(val), node); err != nil {
		log.Error(err)
		return
	}

	s.lock.Lock()
	existNode := s.serverList[key]
	if existNode != nil {
		// 更新已有节点信息,保留连接(连接是否仍有效由上层按需重连)
		existNode.ServiceName = node.ServiceName
		existNode.Addr = node.Addr
		existNode.MetaData = node.MetaData
		existNode.Type = node.Type
		existNode.Port = node.Port
		existNode.RegisterTime = node.RegisterTime
		node = existNode
	} else {
		node.owner = s
		s.serverList[key] = node
	}
	log.Infof("discover service: id=%s name=%s", key, node.ServiceName)
	s.lock.Unlock()

	//notify outside the lock: callbacks may block on connect/retry
	s.onChanged(node, mvccpb.PUT)
}

// DelServiceList 处理 DELETE 事件: 从列表移除节点并关闭对应连接。
func (s *ServiceDiscovery) DelServiceList(key string) {
	s.lock.Lock()

	node := s.serverList[key]
	if node == nil {
		s.lock.Unlock()
		return
	}
	delete(s.serverList, key)
	s.lock.Unlock()

	// 关闭连接与通知均在锁外进行
	s.cleanupNode(node)
}

// GetChannelContext 返回节点当前关联的内部连接(加锁读)。
func (node *Node) GetChannelContext() *client.ConnInnerClientContext {
	owner := node.owner
	if owner == nil {
		return node.ChannelContext
	}
	owner.lock.RLock()
	defer owner.lock.RUnlock()
	return node.ChannelContext
}

// SetChannelContext 为节点设置新的内部连接(加锁写),仅当节点仍在服务列表中时生效。
// 返回是否设置成功;失败说明节点已被删除(对端已下线),调用方应关闭该连接。
func (s *ServiceDiscovery) SetChannelContext(serviceId string, ctx *client.ConnInnerClientContext) bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	node := s.serverList[serviceId]
	if node == nil {
		return false
	}
	node.ChannelContext = ctx
	return true
}

func (s *ServiceDiscovery) GetServices() []*Node {
	s.lock.RLock()
	defer s.lock.RUnlock()

	result := make([]*Node, 0, len(s.serverList))
	for _, v := range s.serverList {
		result = append(result, v)
	}
	return result
}

// GetNode 返回指定 serviceId 对应的节点,不存在则返回 nil。
func (s *ServiceDiscovery) GetNode(serviceId string) *Node {
	s.lock.RLock()
	defer s.lock.RUnlock()
	return s.serverList[serviceId]
}

func (s *ServiceDiscovery) Close() error {
	if s.cli == nil {
		return nil
	}
	return s.cli.Close()
}

func (s *ServiceDiscovery) GetKvClient() *clientv3.Client {
	return s.cli
}

func InitDiscovery(endpoints []string, servicePrefixes []string, onChanged OnWatchServiceChanged) error {
	discoverService, err := NewServiceDiscovery(endpoints)
	if err != nil {
		return err
	}
	discoverService.onChanged = onChanged
	if err := discoverService.WatchService(servicePrefixes); err != nil {
		_ = discoverService.Close()
		return err
	}
	DiscoverService = discoverService
	return nil
}
