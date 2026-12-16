package controller

import (
	"gameSrv/pkg/client"
	"gameSrv/pkg/discover"
	"gameSrv/pkg/global"
	"gameSrv/pkg/log"
	"gameSrv/pkg/tcp"
	"gameSrv/protoGen"

	"google.golang.org/protobuf/proto"
)

func handShakeReq(ctx tcp.Channel, request proto.Message) {
	handShake := request.(*protoGen.InnerServerHandShakeReq)

	//内部握手鉴权:token不匹配直接断开,防止未授权的内部消息注入
	//if !client.ValidateInnerToken(handShake.GetToken()) {
	//	log.Errorf("handshake rejected, bad token from addr=%s fromServerSid=%s", ctx.RemoteAddr(), handShake.FromServerSid)
	//	_ = ctx.Close()
	//	return
	//}

	validInnerClient := ctx.Context().(*client.ConnInnerClientContext)
	validInnerClient.ServerId = handShake.FromServerId
	fromServerType := handShake.FromServerType
	client.AddInnerClientConnect(global.GameServerType(fromServerType), validInnerClient)
	log.Infof("client id =%d from serverId=%d  serverId= %s addr =%s handshake finished",
		validInnerClient.Sid, validInnerClient.ServerId, handShake.FromServerSid, validInnerClient.Ctx.RemoteAddr())

	res := &protoGen.InnerServerHandShakeRes{
		FromServerId:   0,
		FromServerSid:  discover.MySelfNode.ServiceId,
		FromServerType: int32(discover.MySelfNode.Type),
	}
	validInnerClient.SendInnerMsg(protoGen.InnerProtoCode_INNER_SERVER_HAND_SHAKE_RES, 0, res)
}

func handShakeResp(ctx tcp.Channel, request proto.Message) {
	handShake := request.(*protoGen.InnerServerHandShakeRes)
	validInnerClient := ctx.Context().(*client.ConnInnerClientContext)
	log.Infof("handShake response finished from serverId=%s  addr =%s handshake finished  ",
		handShake.FromServerSid, validInnerClient.Ctx.RemoteAddr())
}

func heartBeatResponse(ctx tcp.Channel, request proto.Message) {
	log.Infof(" inner  heartBeatResponse context= %s ", ctx.RemoteAddr())
}
