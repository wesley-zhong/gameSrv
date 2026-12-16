package active

import (
	"gameSrv/cnfGen/cfg"
	"gameSrv/game/modules"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
)

// IActivityFactory 活动工厂接口
type IActivityFactory interface {
	//CreateActivity 创建活动
	CreateActivity(player scene.IGamePlayer, activityData *modules.ActivityDataDO) IActivity
	//GetActivityType 获取活动类型
	GetActivityType() int32
	//CheckReceive 检查活动是否可以接取
	CheckReceive(player scene.IGamePlayer, extraConfig *ActivityExtraConfig) bool
}

// AbstractActivityFactory 活动工厂基类
type AbstractActivityFactory struct {
}

// CheckReceive 检查活动是否可以接取,特殊活动可在子类重写此方法
func (abstract *AbstractActivityFactory) CheckReceive(gp scene.IGamePlayer, extraConfig *ActivityExtraConfig) bool {
	//判断活动有效期
	if !ActivityManagerInstance.IsEffective(extraConfig) {
		return false
	}

	for _, conditionBean := range extraConfig.Config.Conditions {
		switch conditionBean.CndId {
		//判断玩家等级是否符合接取条件
		case cfg.ActivityConditionEnum_PLAYER_LEVEL:
			if gp.GetLevel() < int32(conditionBean.Param) {
				return false
			}
		case cfg.ActivityConditionEnum_QUEST_FINISHED:
			questModule := modules.GetModule[modules.QuestModule](gp, modules.QUEST_MODULE)
			if questModule == nil {
				return false
			}
			quest := questModule.FindQuest(conditionBean.Param)
			if quest == nil || !quest.Finished {
				return false
			}
		default:
			log.Errorf("checkReceive unknown condition, activityId:%d cndId:%d param:%d",
				extraConfig.GetActivityId(), conditionBean.CndId, conditionBean.Param)
			return false
		}
	}
	return true
}
