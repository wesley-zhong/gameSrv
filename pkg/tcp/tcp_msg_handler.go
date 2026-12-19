package tcp

import (
	"gameSrv/pkg/log"
	"math"
	"runtime/debug"
	"sync"

	"google.golang.org/protobuf/proto"
)

type MsgIdFuc[T1 any, T2 any] func(T1, T2)

// 方法注册表: 启动期注册(单线程),运行期由gnet多个event-loop并发查询/分发。
// 注册发生在启动阶段完成后不应再调用;若确需运行期注册,regMu保证注册与分发互斥。
var (
	regMu           sync.RWMutex
	msgIdContextMap = make(map[int16]*protoMethod[Channel])
	msgPlayerIdMap  = make(map[int16]*protoMethod[int64])
)

type protoMethod[T any] struct {
	methodFuc MsgIdFuc[T, proto.Message]
	param     proto.Message
}

func (m *protoMethod[T]) execute(ctx T, body []byte) {
	param := m.param.ProtoReflect().New().Interface()
	if body == nil {
		m.methodFuc(ctx, param)
		return
	}
	if err := proto.Unmarshal(body, param); err != nil {
		log.Errorf("protobuf unmarshal error: %v", err)
		return
	}
	m.methodFuc(ctx, param)
}

func (m *protoMethod[T]) Execute(ctx T, param proto.Message) {
	m.methodFuc(ctx, param)
}

func (m *protoMethod[T]) Parse(body []byte) (proto.Message, error) {
	if body == nil {
		return nil, nil
	}
	param := m.param.ProtoReflect().New().Interface()
	if err := proto.Unmarshal(body, param); err != nil {
		log.Errorf("protobuf unmarshal error: %v", err)
		return nil, err
	}
	return param, nil
}

func RegisterMethod(msgId int16, param proto.Message, fuc MsgIdFuc[Channel, proto.Message]) {
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := msgIdContextMap[msgId]; dup {
		log.Errorf("RegisterMethod: duplicate msgId=%d", msgId)
		return
	}
	if _, dup := msgPlayerIdMap[msgId]; dup {
		log.Errorf("RegisterMethod: msgId=%d conflicts with player-id method registry", msgId)
		return
	}
	msgIdContextMap[msgId] = &protoMethod[Channel]{
		methodFuc: fuc,
		param:     param,
	}
}

func RegisterCallPlayerMethod(msgId int32, param proto.Message, fuc MsgIdFuc[int64, proto.Message]) {
	if msgId > math.MaxInt16 || msgId < math.MinInt16 {
		log.Errorf("RegisterCallPlayerMethod: msgId=%d out of int16 range", msgId)
		return
	}
	id := int16(msgId)
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := msgPlayerIdMap[id]; dup {
		log.Errorf("RegisterCallPlayerMethod: duplicate msgId=%d", id)
		return
	}
	if _, dup := msgIdContextMap[id]; dup {
		log.Errorf("RegisterCallPlayerMethod: msgId=%d conflicts with channel method registry", id)
		return
	}
	msgPlayerIdMap[id] = &protoMethod[int64]{
		methodFuc: fuc,
		param:     param,
	}
}

func CallMethodWithPlayerId(msgId int16, pid int64, body []byte) bool {
	defer func() {
		if r := recover(); r != nil {
			log.Errorf("panic in CallMethodWithPlayerId: err=%v, stack=%s", r, string(debug.Stack()))
		}
	}()

	regMu.RLock()
	method := msgPlayerIdMap[msgId]
	regMu.RUnlock()
	if method == nil {
		log.Infof("CallMethodWithPlayerId msgId=%d not found", msgId)
		return false
	}
	method.execute(pid, body)
	return true
}

func CallMethodWithChannelContext(msgId int16, context Channel, body []byte) bool {
	defer func() {
		if r := recover(); r != nil {
			log.Errorf("panic in CallMethodWithChannelContext: err=%v, stack=%s", r, string(debug.Stack()))
		}
	}()

	regMu.RLock()
	method := msgIdContextMap[msgId]
	regMu.RUnlock()
	if method == nil {
		return false
	}
	method.execute(context, body)
	return true
}

func GetCallMethodWithId(msgId int16) *protoMethod[int64] {
	regMu.RLock()
	defer regMu.RUnlock()
	return msgPlayerIdMap[msgId]
}

func GetMethodWithChannel(msgId int16) *protoMethod[Channel] {
	regMu.RLock()
	defer regMu.RUnlock()
	return msgIdContextMap[msgId]
}

func HasMethod(msgId int16) bool {
	regMu.RLock()
	defer regMu.RUnlock()
	return msgPlayerIdMap[msgId] != nil || msgIdContextMap[msgId] != nil
}
