package active

import (
	"gameSrv/game/modules"
	"time"

	"gameSrv/cnfGen/cfg"
	"gameSrv/game/gamedata"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
	"gameSrv/protoGen"
)

// IActivity 活动接口,Java AbstractActivity的抽象方法部分
type IActivity interface {
	//GetActivityType 获取活动类型
	GetActivityType() int32
	//ToDbProtoData 序列化db数据
	ToDbProtoData() []byte
	//FromDbProtoData 反序列化db数据
	FromDbProtoData(data []byte) error
	//ToClientData 序列化客户端数据
	ToClientData() []byte
	//Init 初始化数据
	Init()
	//Login 登录
	Login()
	//OnlineNextDay 在线跨天
	OnlineNextDay()
	//NextDay 跨天
	NextDay()
	//HandleReceiveAward 处理领取奖励
	HandleReceiveAward(req *protoGen.PlayerActivityReceiveAwardPush)
	//HandleActivityEnd 活动结束处理
	HandleActivityEnd()

	//共用基类方法
	GetPlayer() scene.IGamePlayer
	GetActivityData() *modules.ActivityDataDO
	GetActivityExtraConfig() *ActivityExtraConfig
	GetStartTime() int64
	GetEndTime() int64
	IsOpen() bool
	UpdateAndSave()
	SetReissued()
	GetReissued() bool
	BuildActivityInfo() *protoGen.ActivityInfo
	SendPlayerActivityUpdateNtf()
}

// AbstractActivity 活动基类
type AbstractActivity struct {
	//activity 子类实现,构造时传入自身,用于虚调用
	activity IActivity
	player   scene.IGamePlayer
	//activityData 玩家活动数据
	activityData *modules.ActivityDataDO
}

func newAbstractActivity(activity IActivity, player scene.IGamePlayer, activityData *modules.ActivityDataDO) AbstractActivity {
	return AbstractActivity{
		activity:     activity,
		player:       player,
		activityData: activityData,
	}
}

// GetActivityExtraConfig 获取活动配置
func (abstract *AbstractActivity) GetActivityExtraConfig() *ActivityExtraConfig {
	return ActivityManagerInstance.GetConfigByActivityId(abstract.activityData.ActivityId)
}

// GetStartTime 获取活动开始时间,特殊活动可在子类重写此方法
func (abstract *AbstractActivity) GetStartTime() int64 {
	return abstract.GetActivityExtraConfig().StartTime
}

// GetEndTime 获取活动结束时间,特殊活动可在子类重写此方法
func (abstract *AbstractActivity) GetEndTime() int64 {
	return abstract.GetActivityExtraConfig().EndTime
}

// IsOpen 判断活动是否开启中，特殊活动可在子类重写此方法
func (abstract *AbstractActivity) IsOpen() bool {
	openActivityMap := ActivityManagerInstance.GetOpenActivityMap()
	if _, ok := openActivityMap[abstract.activityData.ActivityId]; !ok {
		return false
	}

	now := time.Now().UnixMilli()
	return now >= abstract.activity.GetStartTime() && now <= abstract.activity.GetEndTime()
}

// GetPlayer 获取玩家
func (abstract *AbstractActivity) GetPlayer() scene.IGamePlayer {
	return abstract.player
}

// GetActivityData 获取玩家活动数据
func (abstract *AbstractActivity) GetActivityData() *modules.ActivityDataDO {
	return abstract.activityData
}

// UpdateAndSave 更新并保存数据
func (abstract *AbstractActivity) UpdateAndSave() {
	abstract.activityData.Data = abstract.activity.ToDbProtoData()
	markActivityModuleDirty(abstract.player)
}

// SetReissued 设置已补发
func (abstract *AbstractActivity) SetReissued() {
	abstract.activityData.Reissued = true
	markActivityModuleDirty(abstract.player)
}

// GetReissued 获取补发状态
func (abstract *AbstractActivity) GetReissued() bool {
	return abstract.activityData.Reissued
}

// BuildActivityInfo 构建活动信息
func (abstract *AbstractActivity) BuildActivityInfo() *protoGen.ActivityInfo {
	return &protoGen.ActivityInfo{
		ActivityId:   abstract.activityData.ActivityId,
		ActivityType: abstract.activityData.ActivityType,
		StartTime:    abstract.activity.GetStartTime(),
		EndTime:      abstract.activity.GetEndTime(),
		ReceiveTime:  abstract.activityData.ReceiveTime,
		Data:         abstract.activity.ToClientData(),
	}
}

// SendPlayerActivityUpdateNtf 发送活动信息变更通知
func (abstract *AbstractActivity) SendPlayerActivityUpdateNtf() {
	//没解锁活动功能
	if !isActivityFuncUnlock(abstract.player) {
		return
	}

	ntf := &protoGen.PlayerActivityUpdateNtf{
		Info: abstract.activity.BuildActivityInfo(),
	}
	abstract.player.SendMsg(protoGen.MsgId_PLAYER_ACTIVITY_UPDATE_NTF, ntf)
}

// isActivityFuncUnlock 判断玩家是否解锁活动功能
func isActivityFuncUnlock(gp scene.IGamePlayer) bool {
	unlockModule := modules.GetModule[modules.UnlockModule](gp, modules.UNLOCK_MODULE)
	if unlockModule == nil {
		return false
	}
	return unlockModule.IsUnlock(cfg.SysFunMenu_ACTIVITY)
}

// markActivityModuleDirty 标记活动模块脏数据
func markActivityModuleDirty(gp scene.IGamePlayer) {
	activityModule := modules.GetModule[modules.PlayerActivityModule](gp, modules.ACTIVITY_MODULE)
	if activityModule != nil {
		activityModule.MarkDirty()
	}
}

// acceptParentQuest 接取主任务,模拟Java QuestService.acceptParentQuest
func acceptParentQuest(gp scene.IGamePlayer, questId int64) {
	questCnf := gamedata.Tables.TbQuest.Get(questId)
	if questCnf == nil {
		log.Errorf("acceptParentQuest can't found parent quest: %d", questId)
		return
	}
	questModule := modules.GetModule[modules.QuestModule](gp, modules.QUEUE_MODULE)
	if questModule == nil {
		return
	}
	//接取parentQuest
	questModule.AddQuest(questCnf)
	//任务状态是正常接取的话，接取第一个Step
	if len(questCnf.ChildQuestList) > 0 {
		firstStep := questCnf.ChildQuestList[0]
		questModule.AddQuestStep(firstStep)
	}
}

// getTodayResetTime 获取今日重置时间(本地时区),Java DateUtils.getResetTime
// 早于resetHour点取昨天resetHour点
func getTodayResetTime(now int64, resetHour int) int64 {
	nowTime := time.UnixMilli(now)
	resetTime := time.Date(nowTime.Year(), nowTime.Month(), nowTime.Day(), resetHour, 0, 0, 0, time.Local)
	if nowTime.Before(resetTime) {
		resetTime = resetTime.AddDate(0, 0, -1)
	}
	return resetTime.UnixMilli()
}
