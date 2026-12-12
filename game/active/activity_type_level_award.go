package active

import (
	"gameSrv/cnfGen/cfg"
	"gameSrv/game/modules"
	"gameSrv/pkg/scene"
	"gameSrv/protoGen"
)

// LevelAwardActivity 等级奖励活动,Java LevelAwardActivity
type LevelAwardActivity struct {
	AbstractActivity
}

func newLevelAwardActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) *LevelAwardActivity {
	activity := &LevelAwardActivity{}
	activity.AbstractActivity = newAbstractActivity(activity, gp, activityData)
	return activity
}

func (levelAward *LevelAwardActivity) GetActivityType() int32 {
	return cfg.ActivityTypeEnum_LEVELAWARD
}

func (levelAward *LevelAwardActivity) ToDbProtoData() []byte {
	return nil
}

func (levelAward *LevelAwardActivity) FromDbProtoData(data []byte) error {
	return nil
}

func (levelAward *LevelAwardActivity) ToClientData() []byte {
	return nil
}

func (levelAward *LevelAwardActivity) Init() {
}

func (levelAward *LevelAwardActivity) Login() {
}

func (levelAward *LevelAwardActivity) OnlineNextDay() {
}

func (levelAward *LevelAwardActivity) NextDay() {
}

func (levelAward *LevelAwardActivity) HandleReceiveAward(req *protoGen.PlayerActivityReceiveAwardPush) {
}

func (levelAward *LevelAwardActivity) HandleActivityEnd() {
}
