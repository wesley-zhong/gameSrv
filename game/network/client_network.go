package network

import (
	"gameSrv/game/watcher"
	"gameSrv/pkg/client"
	"gameSrv/pkg/log"
	"gameSrv/pkg/tcp"
	"gameSrv/protoGen"
	"time"

	"google.golang.org/protobuf/proto"
)

type ClientEventHandler struct {
}

func (clientNetwork *ClientEventHandler) OnOpened(c tcp.Channel) (out []byte, action int) {
	//context := client.NewClientContext(c)
	log.Infof("----------  client opened  addr=%s", c.RemoteAddr())
	clientContext := client.NewInnerClientContext(c)
	c.SetContext(clientContext)
	return nil, 0
}

// OnClosed fires when a connection has been closed.
// The parameter err is the last known connection error.
func (clientNetwork *ClientEventHandler) OnClosed(c tcp.Channel, err error) (action int) {
	log.Infof("client closed addr=%s err=%v", c.RemoteAddr(), err)
	if innerCtx, ok := c.Context().(*client.ConnInnerClientContext); ok {
		// 清理 InnerClientMap 中的过期条目，并按 etcd 节点信息异步重连
		watcher.OnInnerClientClosed(innerCtx)
	}
	return 1
}

// PreWrite fires just before a packet is written to the peer socket, this event function is usually where
// you put some code of logging/counting/reporting or any fore operations before writing data to the peer.
func (clientNetwork *ClientEventHandler) PreWrite(c tcp.Channel) {
}

// AfterWrite fires right after a packet is written to the peer socket, this event function is usually where
// you put the []byte returned from React() back to your memory pool.
func (clientNetwork *ClientEventHandler) AfterWrite(c tcp.Channel, b []byte) {

}

// React fires when a socket receives data from the peer.
// Call c.Read() or c.ReadN(n) of Conn c to read incoming data from the peer.
// The parameter out is the return value which is going to be sent back to the peer.
//
// Note that the parameter packet returned from React() is not allowed to be passed to a new goroutine,
// as this []byte will be reused within event-loop after React() returns.
// If you have to use packet in a new goroutine, then you need to make a copy of buf and pass this copy
// to that new goroutine.
func (clientNetwork *ClientEventHandler) React(packet []byte, ctx tcp.Channel) (action int) {
	// Packet format: [4 bytes len] [2 bytes msgId] [2 bytes headerLen] [header] [payload]
	parsed, err := tcp.ParsePacket(packet)
	if err != nil {
		log.Errorf("parse packet failed: err=%v addr=%s", err, ctx.RemoteAddr())
		return 0
	}
	msgId := parsed.MsgId

	// Direct unhandled messages to gateway
	if !tcp.HasMethod(msgId) {
		// packet 底层是 gnet 入站 ring buffer 的别名切片,AsyncWrite 是异步投递,
		// React 返回后该缓冲会被复用,必须拷贝出独立副本再转发(与 gateway 侧一致)
		client.SendPckToGateway(append([]byte(nil), packet...))
		return 0
	}

	// Unmarshal inner header directly from packet (zero-copy)
	innerMsg := &protoGen.InnerHead{}
	if err := proto.Unmarshal(parsed.Header, innerMsg); err != nil {
		log.Errorf("unmarshal header failed: msgId=%d addr=%s err=%v", msgId, ctx.RemoteAddr(), err)
		return 0
	}

	// Dispatch message to handlers
	if !dispatchClientMessage(msgId, innerMsg.Id, ctx, parsed.Payload) {
		log.Infof("message not handled (forwarded by gateway): msgId=%d playerId=%d", msgId, innerMsg.Id)
	}
	return 0
}

// dispatchClientMessage routes the message to the appropriate handler
func dispatchClientMessage(msgId int16, playerId int64, ctx tcp.Channel, payload []byte) bool {
	if tcp.CallMethodWithChannelContext(msgId, ctx, payload) {
		return true
	}
	return tcp.CallMethodWithPlayerId(msgId, playerId, payload)
}

// Tick fires immediately after the server starts and will fire again
// following the duration specified by the delay return value.
func (clientNetwork *ClientEventHandler) Tick() (delay time.Duration, action int) {
	heartBeat := &protoGen.InnerHeartBeatRequest{}
	client.SendMsgToRouterServer(0, protoGen.InnerProtoCode_INNER_HEART_BEAT_REQ, heartBeat)
	return 5000 * time.Millisecond, 0
}
