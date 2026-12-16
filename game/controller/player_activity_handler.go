package controller

import (
	"gameSrv/game/active"
	"gameSrv/game/player"
	"gameSrv/pkg/log"
	"gameSrv/protoGen"

	"google.golang.org/protobuf/proto"
)

// activityReceiveAwardHandler 领取活动奖励请求处理
func activityReceiveAwardHandler(pid int64, req proto.Message) {
	receiveAwardPush := req.(*protoGen.PlayerActivityReceiveAwardPush)
	gp := player.RoleOnlineMgr.GetPlayerById(pid)
	if gp == nil {
		log.Errorf("activityReceiveAwardHandler player not found, pid = %d", pid)
		return
	}
	active.PlayerActivityServiceInstance.ActivityReceiveAward(gp, receiveAwardPush)
}
