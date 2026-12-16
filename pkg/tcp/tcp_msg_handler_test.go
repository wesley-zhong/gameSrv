package tcp

import (
	"testing"

	"gameSrv/protoGen"

	"google.golang.org/protobuf/proto"
)

// 测试channel方法注册与分发(使用测试专用msgId,避免与正式注册冲突)
func TestRegisterAndCallChannelMethod(t *testing.T) {
	const testMsgId int16 = 31000
	called := make(chan int16, 1)
	RegisterMethod(testMsgId, &protoGen.EchoReq{}, func(ctx Channel, msg proto.Message) {
		called <- testMsgId
	})
	defer delete(msgIdContextMap, testMsgId)

	if !HasMethod(testMsgId) {
		t.Fatalf("HasMethod should return true after RegisterMethod")
	}
	if !CallMethodWithChannelContext(testMsgId, nil, nil) {
		t.Fatalf("CallMethodWithChannelContext should return true for registered method")
	}
	select {
	case id := <-called:
		if id != testMsgId {
			t.Fatalf("unexpected msgId %d", id)
		}
	default:
		t.Fatalf("handler was not invoked")
	}
}

// 测试玩家方法注册与分发
func TestRegisterAndCallPlayerMethod(t *testing.T) {
	const testMsgId int32 = 31001
	gotPid := make(chan int64, 1)
	RegisterCallPlayerMethod(testMsgId, &protoGen.EchoReq{}, func(pid int64, msg proto.Message) {
		gotPid <- pid
	})
	defer delete(msgPlayerIdMap, int16(testMsgId))

	if !CallMethodWithPlayerId(int16(testMsgId), 42, nil) {
		t.Fatalf("CallMethodWithPlayerId should return true for registered method")
	}
	select {
	case pid := <-gotPid:
		if pid != 42 {
			t.Fatalf("unexpected pid %d", pid)
		}
	default:
		t.Fatalf("handler was not invoked")
	}
}

// 测试重复msgId注册被拒绝
func TestDuplicateRegisterRejected(t *testing.T) {
	const testMsgId int16 = 31002
	RegisterMethod(testMsgId, &protoGen.EchoReq{}, func(ctx Channel, msg proto.Message) {})
	defer delete(msgIdContextMap, testMsgId)

	//第二次注册同一msgId应被忽略
	RegisterMethod(testMsgId, &protoGen.EchoReq{}, func(ctx Channel, msg proto.Message) {
		t.Errorf("duplicate registration should not overwrite the first handler")
	})
	if !HasMethod(testMsgId) {
		t.Fatalf("original registration should remain")
	}
}

// 测试handler panic被recover,不向上传播
func TestHandlerPanicRecovered(t *testing.T) {
	const testMsgId int16 = 31003
	RegisterMethod(testMsgId, &protoGen.EchoReq{}, func(ctx Channel, msg proto.Message) {
		panic("boom")
	})
	defer delete(msgIdContextMap, testMsgId)

	//不应panic出去
	CallMethodWithChannelContext(testMsgId, nil, nil)
}

// 测试未注册msgId返回false
func TestUnregisteredMsgId(t *testing.T) {
	if CallMethodWithPlayerId(31999, 1, nil) {
		t.Fatalf("unregistered msgId should return false")
	}
	if CallMethodWithChannelContext(31999, nil, nil) {
		t.Fatalf("unregistered msgId should return false")
	}
}
