package active

import (
	"gameSrv/cnfGen/cfg"
	"gameSrv/game/modules"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
	"gameSrv/protoGen"
)

// ResLevelRewardActivity 资源副本等级奖励活动,Java ResLevelRewardActivity
// TODO proto暂无ResLevelRewardActivityDb/ResLevelRewardActivity消息,
// 暂用LoginDaysActivityDb{Days: rewardCount}序列化存储,
// ToClientData用LoginDaysActivity{Days: rewardCount},
// 待proto补充ResLevelReward消息后替换
type ResLevelRewardActivity struct {
	AbstractActivity
	rewardCount int32
}

func newResLevelRewardActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) *ResLevelRewardActivity {
	activity := &ResLevelRewardActivity{}
	activity.AbstractActivity = newAbstractActivity(activity, gp, activityData)
	return activity
}

func (resLevelReward *ResLevelRewardActivity) GetActivityType() int32 {
	return cfg.ActivityTypeEnum_RES_LEVEL_REWARD
}

func (resLevelReward *ResLevelRewardActivity) ToDbProtoData() []byte {
	dbData := &protoGen.LoginDaysActivityDb{
		Days: resLevelReward.rewardCount,
	}
	data, err := protoMarshal(dbData)
	if err != nil {
		log.Errorf("ResLevelRewardActivity ToDbProtoData error: %v", err)
		return nil
	}
	return data
}

func (resLevelReward *ResLevelRewardActivity) FromDbProtoData(data []byte) error {
	dbData := &protoGen.LoginDaysActivityDb{}
	if err := protoUnmarshal(data, dbData); err != nil {
		return err
	}
	resLevelReward.rewardCount = dbData.Days
	return nil
}

func (resLevelReward *ResLevelRewardActivity) ToClientData() []byte {
	clientData := &protoGen.LoginDaysActivity{
		Days: resLevelReward.rewardCount,
	}
	data, err := protoMarshal(clientData)
	if err != nil {
		log.Errorf("ResLevelRewardActivity ToClientData error: %v", err)
		return nil
	}
	return data
}

// Init 初始化数据
func (resLevelReward *ResLevelRewardActivity) Init() {
}

// Login 登录
func (resLevelReward *ResLevelRewardActivity) Login() {
}

// OnlineNextDay 在线跨天
func (resLevelReward *ResLevelRewardActivity) OnlineNextDay() {
}

// NextDay 跨天
func (resLevelReward *ResLevelRewardActivity) NextDay() {
	if !ActivityManagerInstance.IsEffective(resLevelReward.GetActivityExtraConfig()) {
		return
	}

	resLevelReward.rewardCount = 0
	resLevelReward.UpdateAndSave()

	resLevelReward.SendPlayerActivityUpdateNtf()
}

func (resLevelReward *ResLevelRewardActivity) HandleReceiveAward(req *protoGen.PlayerActivityReceiveAwardPush) {
}

// HandleActivityEnd 活动结束处理
func (resLevelReward *ResLevelRewardActivity) HandleActivityEnd() {
	//活动结束后更新状态
	resLevelReward.SendPlayerActivityUpdateNtf()
}

// AddRewardCount 增加奖励次数
func (resLevelReward *ResLevelRewardActivity) AddRewardCount() {
	resLevelReward.rewardCount++
	resLevelReward.UpdateAndSave()
	resLevelReward.SendPlayerActivityUpdateNtf()
}
