package active

import (
	"gameSrv/cnfGen/cfg"
	"gameSrv/game/modules"
	"gameSrv/pkg/scene"

	"google.golang.org/protobuf/proto"
)

// protoMarshal proto序列化辅助
func protoMarshal(msg proto.Message) ([]byte, error) {
	return proto.Marshal(msg)
}

// protoUnmarshal proto反序列化辅助
func protoUnmarshal(data []byte, msg proto.Message) error {
	return proto.Unmarshal(data, msg)
}

// CollectActivityFactory 收集活动工厂
type CollectActivityFactory struct {
	AbstractActivityFactory
}

func (factory *CollectActivityFactory) CreateActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) IActivity {
	return newCollectActivity(gp, activityData)
}

func (factory *CollectActivityFactory) GetActivityType() int32 {
	return cfg.ActivityTypeEnum_COLLECT
}

// LevelAwardActivityFactory 等级奖励活动工厂
type LevelAwardActivityFactory struct {
	AbstractActivityFactory
}

func (factory *LevelAwardActivityFactory) CreateActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) IActivity {
	return newLevelAwardActivity(gp, activityData)
}

func (factory *LevelAwardActivityFactory) GetActivityType() int32 {
	return cfg.ActivityTypeEnum_LEVELAWARD
}

// LoginDaysActivityFactory 七日登录活动工厂
type LoginDaysActivityFactory struct {
	AbstractActivityFactory
}

func (factory *LoginDaysActivityFactory) CreateActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) IActivity {
	return newLoginDaysActivity(gp, activityData)
}

func (factory *LoginDaysActivityFactory) GetActivityType() int32 {
	return cfg.ActivityTypeEnum_LOGIN_DAYS
}

// ResLevelRewardActivityFactory 资源等级奖励活动工厂
type ResLevelRewardActivityFactory struct {
	AbstractActivityFactory
}

func (factory *ResLevelRewardActivityFactory) CreateActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) IActivity {
	return newResLevelRewardActivity(gp, activityData)
}

func (factory *ResLevelRewardActivityFactory) GetActivityType() int32 {
	return cfg.ActivityTypeEnum_RES_LEVEL_REWARD
}
