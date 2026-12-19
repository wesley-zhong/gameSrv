package discover

import (
	"context"
	"gameSrv/pkg/log"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

var ServiceRegisterInstance *ServiceRegister

const (
	// defaultLeaseTTL 注册 lease 的默认 TTL(秒),KeepAlive 每 TTL/3 续约一次
	defaultLeaseTTL = 6
	// reRegisterDelay lease 失效后重新注册的初始间隔
	reRegisterDelay = 3 * time.Second
	// reRegisterMaxDelay 重新注册的最大退避间隔
	reRegisterMaxDelay = 30 * time.Second
)

// ServiceRegister 负责把本进程节点注册到 etcd,并维持 lease 心跳。
type ServiceRegister struct {
	cli     *clientv3.Client //etcd client
	leaseID clientv3.LeaseID //lease ID
	// lease keep-alive chan
	keepAliveChan <-chan *clientv3.LeaseKeepAliveResponse
	MySelfNode    *Node

	mu        sync.Mutex //保护 leaseID / keepAliveChan
	stopChan  chan struct{}
	stopped   chan struct{}
	closeOnce sync.Once
}

// Register 创建 etcd 客户端并以指定 TTL(秒)注册节点。
// 失败时返回 error,由调用方决定如何处理(库代码里不应直接退出进程)。
func Register(endpoints []string, node *Node, lease int64) (*ServiceRegister, error) {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   endpoints,
		DialTimeout: etcdRequestTimeout,
	})
	if err != nil {
		return nil, err
	}

	serv := &ServiceRegister{
		cli:        cli,
		MySelfNode: node,
		stopChan:   make(chan struct{}),
		stopped:    make(chan struct{}),
	}

	if err := serv.registerMeWithLease(node, lease); err != nil {
		_ = cli.Close()
		return nil, err
	}

	go serv.keepAliveLoop()
	return serv, nil
}

// registerMeWithLease grant lease 并写入节点 key,同时开启 keep-alive。
func (s *ServiceRegister) registerMeWithLease(node *Node, ttl int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), etcdRequestTimeout)
	defer cancel()

	// grant lease time
	resp, err := s.cli.Grant(ctx, ttl)
	if err != nil {
		return err
	}
	_, err = s.cli.Put(ctx, node.getKey(), node.getValue(), clientv3.WithLease(resp.ID))
	if err != nil {
		// 避免泄漏已 grant 的 lease
		s.revokeQuietly(resp.ID)
		return err
	}
	// set keep-alive logic
	leaseRespChan, err := s.cli.KeepAlive(context.Background(), resp.ID)
	if err != nil {
		s.revokeQuietly(resp.ID)
		return err
	}
	s.mu.Lock()
	s.leaseID = resp.ID
	s.keepAliveChan = leaseRespChan
	s.mu.Unlock()
	log.Infof("leaseId = %d", resp.ID)
	log.Infof("Register ServiceId:%s  ServiceName:%s  success!", node.ServiceId, node.ServiceName)
	return nil
}

// revokeQuietly 吊销 lease,仅在失败时记录日志。
func (s *ServiceRegister) revokeQuietly(id clientv3.LeaseID) {
	ctx, cancel := context.WithTimeout(context.Background(), etcdRequestTimeout)
	defer cancel()
	if _, err := s.cli.Revoke(ctx, id); err != nil {
		log.Warnf("revoke lease %d failed: %v", id, err)
	}
}

// currentKeepAliveChan 返回当前 keep-alive channel(加锁读)。
func (s *ServiceRegister) currentKeepAliveChan() <-chan *clientv3.LeaseKeepAliveResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keepAliveChan
}

// keepAliveLoop 持续读取 keep-alive 响应。channel 关闭意味着 lease 已失效
// (etcd leader 切换/网络分区/进程卡顿导致 TTL 内未续约),此时必须重新注册,
// 否则进程仍在运行却已从集群中消失。
func (s *ServiceRegister) keepAliveLoop() {
	defer close(s.stopped)
	delay := reRegisterDelay
	for {
		select {
		case <-s.stopChan:
			return
		default:
		}

		keepAliveChan := s.currentKeepAliveChan()
		if keepAliveChan == nil {
			return
		}

		// 消费 keep-alive 响应直到 channel 关闭
		for range keepAliveChan {
		}

		// channel 关闭: lease 失效,重新注册(失败则退避重试)
		log.Warnf("lease keep-alive channel closed, service %s lost its lease, re-registering", s.MySelfNode.ServiceId)
		err := s.registerMeWithLease(s.MySelfNode, defaultLeaseTTL)
		for err != nil {
			log.Errorf("re-register failed: %v, retry in %v", err, delay)
			select {
			case <-time.After(delay):
				delay = min(delay*2, reRegisterMaxDelay)
			case <-s.stopChan:
				return
			}
			err = s.registerMeWithLease(s.MySelfNode, defaultLeaseTTL)
		}
		delay = reRegisterDelay
	}
}

// ListenLeaseRespChan 兼容旧调用方;续约与重注册已由 keepAliveLoop 接管,
// 此函数只会阻塞到后台任务退出。
func (s *ServiceRegister) ListenLeaseRespChan() {
	<-s.stopped
}

// Close 停止续约、吊销 lease 并关闭客户端。
func (s *ServiceRegister) Close() error {
	s.closeOnce.Do(func() {
		close(s.stopChan)
	})
	<-s.stopped

	s.mu.Lock()
	leaseID := s.leaseID
	s.mu.Unlock()

	// revoke lease
	ctx, cancel := context.WithTimeout(context.Background(), etcdRequestTimeout)
	defer cancel()
	if _, err := s.cli.Revoke(ctx, leaseID); err != nil {
		// lease 已过期等情况 Revoke 会报错,但仍需关闭客户端避免连接泄漏
		log.Warnf("revoke lease %d failed: %v", leaseID, err)
	}
	log.Infof("close finshed")
	return s.cli.Close()
}

// RegisterMySelf 注册本进程节点到 etcd,内部自动处理 lease 续约与失效重注册。
// 出错时 ServiceRegisterInstance 保持为 nil。
func RegisterMySelf(endpoints []string, node *Node) (*ServiceRegister, error) {
	service, err := Register(endpoints, node, defaultLeaseTTL)
	if err != nil {
		return nil, err
	}
	ServiceRegisterInstance = service
	return service, nil
}
