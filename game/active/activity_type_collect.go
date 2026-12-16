package active

import (
	"gameSrv/cnfGen/cfg"
	"gameSrv/game/gamedata"
	"gameSrv/game/modules"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
	"gameSrv/protoGen"
)

// CollectActivity 收集活动,Java CollectActivity
type CollectActivity struct {
	AbstractActivity
}

func newCollectActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) *CollectActivity {
	activity := &CollectActivity{}
	activity.AbstractActivity = newAbstractActivity(activity, gp, activityData)
	return activity
}

func (collect *CollectActivity) GetActivityType() int32 {
	return cfg.ActivityTypeEnum_COLLECT
}

func (collect *CollectActivity) ToDbProtoData() []byte {
	return []byte{}
}

func (collect *CollectActivity) FromDbProtoData(data []byte) error {
	return nil
}

func (collect *CollectActivity) ToClientData() []byte {
	return nil
}

// Init 初始化数据,接任务
func (collect *CollectActivity) Init() {
	for _, cfgData := range gamedata.Tables.TbActivityCollect.GetDataList() {
		if cfgData.ActivityId != collect.activityData.ActivityId {
			continue
		}
		acceptParentQuest(collect.player, cfgData.QuestId)
	}
}

func (collect *CollectActivity) Login() {
}

func (collect *CollectActivity) OnlineNextDay() {
}

func (collect *CollectActivity) NextDay() {
}

func (collect *CollectActivity) HandleReceiveAward(req *protoGen.PlayerActivityReceiveAwardPush) {
}

// HandleActivityEnd 活动结束处理
func (collect *CollectActivity) HandleActivityEnd() {
	//活动结束后更新状态
	collect.SendPlayerActivityUpdateNtf()

	//活动结束后处理补发

	//没解锁活动功能，不补发
	if !isActivityFuncUnlock(collect.player) {
		return
	}

	//已补发过
	if collect.GetReissued() {
		return
	}

	dropList := make([]int32, 0)
	for _, collectCfg := range gamedata.Tables.TbActivityCollect.GetDataList() {
		if collectCfg.ActivityId != collect.activityData.ActivityId {
			continue
		}

		questModule := modules.GetModule[modules.QuestModule](collect.player, modules.QUEST_MODULE)
		if questModule == nil {
			continue
		}

		quest := questModule.FindQuest(collectCfg.QuestId)
		if quest == nil {
			continue
		}

		//任务未完成(Java QuestState.CAN_RECEIVE,可领奖励状态)
		if quest.Finished {
			continue
		}

		questCnf := gamedata.Tables.TbQuest.Get(collectCfg.QuestId)
		if questCnf == nil || questCnf.RewardIdList <= 0 {
			continue
		}

		dropList = append(dropList, questCnf.RewardIdList)
	}

	//TODO MailService 补发邮件,当前服务缺MailService,日志占位
	if len(dropList) > 0 {
		log.Infof("CollectActivity handleActivityEnd reissue mail, uid:%d endMail:%d dropList:%v",
			collect.player.GetUid(), collect.GetActivityExtraConfig().Config.EndMail, dropList)
	}

	collect.SetReissued()
	collect.UpdateAndSave()

	//取消删除所有任务
	questModule := modules.GetModule[modules.QuestModule](collect.player, modules.QUEST_MODULE)
	if questModule != nil {
		for _, collectCfg := range gamedata.Tables.TbActivityCollect.GetDataList() {
			if collectCfg.ActivityId != collect.activityData.ActivityId {
				continue
			}
			questModule.RemoveQuest(collectCfg.QuestId)
		}
		questModule.MarkDirty()
	}

	log.Infof("CollectActivity handleActivityEnd success uid:%d dropList:%v", collect.player.GetUid(), dropList)
}
