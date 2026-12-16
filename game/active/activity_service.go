package active

import (
	"time"

	"gameSrv/cnfGen/cfg"
	"gameSrv/game/gameevent"
	"gameSrv/game/modules"
	"gameSrv/pkg/event"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
	"gameSrv/protoGen"
)

// invalidRemoveTime 失效多久移除活动-暂定30天
const invalidRemoveTime = 30 * 24 * 3600 * 1000

// PlayerActivityService 玩家活动服务,Java PlayerActivityService
// 同时承载Java PlayerActivityModule的活动逻辑,modules.PlayerActivityModule只保存数据,依赖方向active->modules
type PlayerActivityService struct {
	//activityFactoryMap 活动类型对应的处理类
	activityFactoryMap map[int32]IActivityFactory
}

var PlayerActivityServiceInstance = &PlayerActivityService{
	activityFactoryMap: make(map[int32]IActivityFactory),
}

// Init 初始化
func (activityService *PlayerActivityService) Init() {
	activityService.loadActivityFactory()

	//注入活动开启/结束事件的分发函数,把事件投递到玩家串行化worker
	ActivityManagerInstance.SetDispatchEventFunc(gpDispatchEvent)

	event.Dispatcher.Register(gameevent.LoginEventID, activityService.playerLogin)
	event.Dispatcher.Register(gameevent.ActivityStartEventID, activityService.activityStartCheck)
	event.Dispatcher.Register(gameevent.PlayerFinishQuestEventID, activityService.finishQuestCheck)
	event.Dispatcher.Register(gameevent.ActivityEndEventID, activityService.activityEndCheck)
	event.Dispatcher.Register(gameevent.PlayerOnlineNextDayEventID, activityService.playerOnlineNextDay)
	event.Dispatcher.Register(gameevent.PlayerUnlockFunctionEventID, activityService.playerUnlockFunction)
	event.Dispatcher.Register(gameevent.PlayerEnterSceneEventID, activityService.playerEnterScene)
	event.Dispatcher.Register(gameevent.PlayerNextDayEventID, activityService.playerNextDay)
}

// loadActivityFactory 加载活动工厂
func (activityService *PlayerActivityService) loadActivityFactory() {
	factories := []IActivityFactory{
		&CollectActivityFactory{},
		&LevelAwardActivityFactory{},
		&LoginDaysActivityFactory{},
		&ResLevelRewardActivityFactory{},
	}
	for _, factory := range factories {
		//将所有工厂实例添加到Map中
		oldFactory, exist := activityService.activityFactoryMap[factory.GetActivityType()]
		activityService.activityFactoryMap[factory.GetActivityType()] = factory
		if exist {
			log.Errorf("AbstractActivity load ActivityType repeat : ActivityType = %d, oldFactory = %v, factory = %v", factory.GetActivityType(), oldFactory, factory)
		}
	}
}

// CreateActivity 创建活动
func (activityService *PlayerActivityService) CreateActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) IActivity {
	defer func() {
		if err := recover(); err != nil {
			log.Errorf("AbstractActivity fromDbProtoData error, activityId = %d, activityType = %d, err = %v", activityData.ActivityId, activityData.ActivityType, err)
		}
	}()

	factory := activityService.activityFactoryMap[activityData.ActivityType]
	if factory == nil {
		log.Errorf("createActivity Factory is null, activityType = %d", activityData.ActivityType)
		return nil
	}

	activity := factory.CreateActivity(gp, activityData)
	if len(activityData.Data) > 0 {
		if err := activity.FromDbProtoData(activityData.Data); err != nil {
			log.Errorf("AbstractActivity fromDbProtoData error, activityId = %d, activityType = %d, err = %v", activityData.ActivityId, activityData.ActivityType, err)
			return nil
		}
	}

	return activity
}

// GetActivityFactoryByType 根据活动类型获取工厂
func (activityService *PlayerActivityService) GetActivityFactoryByType(activityType int32) IActivityFactory {
	return activityService.activityFactoryMap[activityType]
}

// getActivity 根据活动id查找活动
func (activityService *PlayerActivityService) getActivity(activityModule *modules.PlayerActivityModule, activityId int32) IActivity {
	activity, ok := activityModule.GetActivity(activityId).(IActivity)
	if !ok {
		return nil
	}
	return activity
}

// initDbData 初始化db数据
func (activityService *PlayerActivityService) initDbData(activityModule *modules.PlayerActivityModule) {
	activityModule.InitActivityMap()

	currTime := time.Now().UnixMilli()
	for activityId, dataDO := range activityModule.DataDO.ActivityMap {
		//移除失效时间超过30天的活动
		if dataDO.InvalidTime > 0 && currTime-dataDO.InvalidTime > invalidRemoveTime {
			delete(activityModule.DataDO.ActivityMap, activityId)
			activityModule.MarkDirty()
			log.Infof("Activity Invalid, playerId = %d, activityId = %d, invalidTime = %d", activityModule.Uid(), dataDO.ActivityId, dataDO.InvalidTime)
			continue
		}

		//找不到配置或活动结束时间超过30天的活动设置失效
		activityExtraConfig := ActivityManagerInstance.GetConfigByActivityId(dataDO.ActivityId)
		if activityExtraConfig == nil || currTime-activityExtraConfig.EndTime > invalidRemoveTime {
			if dataDO.InvalidTime == 0 {
				dataDO.InvalidTime = currTime
				activityModule.MarkDirty()
				reason := "endTimeExceeded"
				if activityExtraConfig == nil {
					reason = "configNotFound"
				}
				log.Warnf("Activity set invalid, playerId:%d activityId:%d reason:%s",
					activityModule.Uid(), dataDO.ActivityId, reason)
			}
			continue
		}

		activity := activityService.CreateActivity(activityModule.GamePlayer, dataDO)
		if activity == nil {
			continue
		}

		activityModule.AddActivity(dataDO.ActivityId, dataDO.ActivityType, activity)
	}
}

// checkReceiveNewActivity 检查接取新活动
func (activityService *PlayerActivityService) checkReceiveNewActivity(activityModule *modules.PlayerActivityModule, openActivity map[int32]*ActivityExtraConfig, isNotify bool) {
	currTime := time.Now().UnixMilli()
	for _, extraConfig := range openActivity {
		//判断玩家是否已接取过活动
		if activityModule.GetActivity(extraConfig.GetActivityId()) != nil {
			continue
		}

		//检测玩家是否符合活动开启条件
		activityFactory := activityService.GetActivityFactoryByType(extraConfig.GetActivityType())
		if activityFactory == nil {
			log.Errorf("createActivity Factory is null, activityType = %d", extraConfig.GetActivityType())
			continue
		}
		if !activityFactory.CheckReceive(activityModule.GamePlayer, extraConfig) {
			continue
		}

		activity := activityService.createAndInitActivity(activityModule, activityFactory, extraConfig, currTime)
		if activity != nil && isNotify {
			activity.SendPlayerActivityUpdateNtf()
		}
	}
}

// createAndInitActivity 创建并初始化活动
func (activityService *PlayerActivityService) createAndInitActivity(activityModule *modules.PlayerActivityModule, activityFactory IActivityFactory, extraConfig *ActivityExtraConfig, currTime int64) IActivity {
	//判断玩家是否已有该活动数据
	activityId := extraConfig.GetActivityId()
	if _, ok := activityModule.DataDO.ActivityMap[activityId]; ok {
		log.Errorf("ActivityDataDO exist, playerId = %d, activityId = %d, activityType = %d", activityModule.Uid(), activityId, extraConfig.GetActivityType())
		return nil
	}

	//创建活动数据
	dataDO := &modules.ActivityDataDO{
		ActivityId:   activityId,
		ActivityType: extraConfig.GetActivityType(),
		ReceiveTime:  currTime,
		Reissued:     false,
	}

	activity := activityFactory.CreateActivity(activityModule.GamePlayer, dataDO)
	if activity == nil {
		return nil
	}
	activity.Init()
	dataDO.Data = activity.ToDbProtoData()

	activityModule.DataDO.ActivityMap[activityId] = dataDO
	activityModule.AddActivity(dataDO.ActivityId, dataDO.ActivityType, activity)

	activityModule.MarkDirty()

	log.Infof("createActivityAndInit, playerId = %d, activityId = %d, activityType = %d", activityModule.Uid(), dataDO.ActivityId, dataDO.ActivityType)
	return activity
}

// onPlayerEnterScene 玩家进入场景
func (activityService *PlayerActivityService) onPlayerEnterScene(activityModule *modules.PlayerActivityModule) {
	//检查是否有新活动可接取
	activityService.checkReceiveNewActivity(activityModule, ActivityManagerInstance.GetOpenActivityMap(), false)

	//检查活动补发
	activityService.checkActivityEndHandle(activityModule, ActivityManagerInstance.getAllActivityMap())
}

// checkActivityEndHandle 检查活动结束处理
func (activityService *PlayerActivityService) checkActivityEndHandle(activityModule *modules.PlayerActivityModule, expireMap map[int32]*ActivityExtraConfig) {
	for _, extraConfig := range expireMap {
		activity := activityService.getActivity(activityModule, extraConfig.GetActivityId())
		if activity == nil {
			continue
		}

		if !ActivityManagerInstance.IsEnd(extraConfig) {
			continue
		}

		activity.HandleActivityEnd()
	}
}

// onlineNextDay 在线跨天
func (activityService *PlayerActivityService) onlineNextDay(activityModule *modules.PlayerActivityModule) {
	//执行在线跨天事件
	activityModule.ForeachActivity(func(_ int32, activity any) {
		if iActivity, ok := activity.(IActivity); ok {
			iActivity.OnlineNextDay()
		}
	})
}

// nextDay 跨天
func (activityService *PlayerActivityService) nextDay(activityModule *modules.PlayerActivityModule) {
	//执行跨天事件
	activityModule.ForeachActivity(func(_ int32, activity any) {
		if iActivity, ok := activity.(IActivity); ok {
			iActivity.NextDay()
		}
	})
}

// GetOpenActivityList 根据类型查找玩家开启中的活动
func (activityService *PlayerActivityService) GetOpenActivityList(gp scene.IGamePlayer, activityType int32) []IActivity {
	activityModule := modules.GetModule[modules.PlayerActivityModule](gp, modules.ACTIVITY_MODULE)
	if activityModule == nil {
		return nil
	}
	list := make([]IActivity, 0)
	for _, activity := range activityModule.FindActivityByType(activityType) {
		if iActivity, ok := activity.(IActivity); ok && iActivity.IsOpen() {
			list = append(list, iActivity)
		}
	}
	return list
}

// sendPlayerActivityListNtf 发送玩家活动列表通知
func (activityService *PlayerActivityService) sendPlayerActivityListNtf(activityModule *modules.PlayerActivityModule) {
	//没解锁活动功能
	if !isActivityFuncUnlock(activityModule.GamePlayer) {
		return
	}

	ntf := &protoGen.PlayerActivityListNtf{}
	activityModule.ForeachActivity(func(_ int32, activity any) {
		if iActivity, ok := activity.(IActivity); ok && iActivity.IsOpen() {
			ntf.Info = append(ntf.Info, iActivity.BuildActivityInfo())
		}
	})
	activityModule.GamePlayer.SendMsg(protoGen.MsgId_PLAYER_ACTIVITY_LIST_NTF, ntf)
}

// ActivityReceiveAward 领取活动奖励
func (activityService *PlayerActivityService) ActivityReceiveAward(gp scene.IGamePlayer, req *protoGen.PlayerActivityReceiveAwardPush) {
	if req.ActivityId <= 0 {
		log.Errorf("ActivityReceiveAward, activityId = %d, req = %v", req.ActivityId, req)
		return
	}
	activityModule := modules.GetModule[modules.PlayerActivityModule](gp, modules.ACTIVITY_MODULE)
	if activityModule == nil {
		log.Errorf("ActivityReceiveAward activityModule is null, player: %d ActivityId: %d", gp.GetUid(), req.ActivityId)
		return
	}
	activity := activityService.getActivity(activityModule, req.ActivityId)
	if activity == nil {
		log.Errorf("ActivityReceiveAward activity is null, player: %d ActivityId: %d", gp.GetUid(), req.ActivityId)
		return
	}
	activity.HandleReceiveAward(req)
}

// playerLogin 玩家登录
func (activityService *PlayerActivityService) playerLogin(ev event.Event) {
	activityModule := modules.GetModule[modules.PlayerActivityModule](ev.Player(), modules.ACTIVITY_MODULE)
	if activityModule == nil {
		return
	}
	if !activityModule.IsInited() {
		activityService.initDbData(activityModule)
	}

	//执行登录
	activityModule.ForeachActivity(func(_ int32, activity any) {
		if iActivity, ok := activity.(IActivity); ok {
			iActivity.Login()
		}
	})

	//登录后发送活动列表,Java PlayerActivityModule.onAfterLogin
	activityService.sendPlayerActivityListNtf(activityModule)
}

// activityStartCheck 活动开启检查
func (activityService *PlayerActivityService) activityStartCheck(ev event.Event) {
	activityStartEvent := ev.(*gameevent.ActivityStartEvent)
	activityModule := modules.GetModule[modules.PlayerActivityModule](ev.Player(), modules.ACTIVITY_MODULE)
	if activityModule == nil {
		return
	}
	activityService.checkReceiveNewActivity(activityModule, toExtraConfigMap(activityStartEvent.NewAvailableMap), true)
}

// finishQuestCheck 任务完成检查
func (activityService *PlayerActivityService) finishQuestCheck(ev event.Event) {
	activityModule := modules.GetModule[modules.PlayerActivityModule](ev.Player(), modules.ACTIVITY_MODULE)
	if activityModule == nil {
		return
	}
	activityService.checkReceiveNewActivity(activityModule, ActivityManagerInstance.GetOpenActivityMap(), true)
}

// activityEndCheck 活动结束检查
func (activityService *PlayerActivityService) activityEndCheck(ev event.Event) {
	activityEndEvent := ev.(*gameevent.ActivityEndEvent)
	activityModule := modules.GetModule[modules.PlayerActivityModule](ev.Player(), modules.ACTIVITY_MODULE)
	if activityModule == nil {
		return
	}
	activityService.checkActivityEndHandle(activityModule, toExtraConfigMap(activityEndEvent.ExpireMap))
}

// toExtraConfigMap 事件map转ActivityExtraConfig map
func toExtraConfigMap(evMap map[int32]interface{}) map[int32]*ActivityExtraConfig {
	result := make(map[int32]*ActivityExtraConfig, len(evMap))
	for activityId, config := range evMap {
		if extraConfig, ok := config.(*ActivityExtraConfig); ok {
			result[activityId] = extraConfig
		}
	}
	return result
}

// playerOnlineNextDay 在线跨天
func (activityService *PlayerActivityService) playerOnlineNextDay(ev event.Event) {
	activityModule := modules.GetModule[modules.PlayerActivityModule](ev.Player(), modules.ACTIVITY_MODULE)
	if activityModule == nil {
		return
	}
	activityService.onlineNextDay(activityModule)
}

// playerNextDay 跨天
func (activityService *PlayerActivityService) playerNextDay(ev event.Event) {
	activityModule := modules.GetModule[modules.PlayerActivityModule](ev.Player(), modules.ACTIVITY_MODULE)
	if activityModule == nil {
		return
	}
	activityService.nextDay(activityModule)
}

// playerUnlockFunction 解锁功能事件
func (activityService *PlayerActivityService) playerUnlockFunction(ev event.Event) {
	unlockFunctionEvent := ev.(*gameevent.PlayerUnlockFunctionEvent)
	for _, functionId := range unlockFunctionEvent.Function {
		if functionId == cfg.SysFunMenu_ACTIVITY {
			activityModule := modules.GetModule[modules.PlayerActivityModule](ev.Player(), modules.ACTIVITY_MODULE)
			if activityModule == nil {
				return
			}
			//解锁活动功能后发送活动列表,Java PlayerActivityModule.unlockFunctionHandle
			activityService.sendPlayerActivityListNtf(activityModule)
		}
	}
}

// playerEnterScene 玩家进入场景
func (activityService *PlayerActivityService) playerEnterScene(ev event.Event) {
	if ev.Player() == nil {
		log.Errorf("playerEnterScene get null player.")
		return
	}
	activityModule := modules.GetModule[modules.PlayerActivityModule](ev.Player(), modules.ACTIVITY_MODULE)
	if activityModule == nil {
		return
	}
	activityService.onPlayerEnterScene(activityModule)
}

// SendPlayerEnterSceneEvent 发送玩家进入场景事件
func SendPlayerEnterSceneEvent(gp scene.IGamePlayer, sceneId int32) {
	gpDispatchEvent(gp, gameevent.NewPlayerEnterSceneEvent(gp, sceneId))
}

// SendPlayerOnlineNextDayEvent 发送玩家在线跨天事件
func SendPlayerOnlineNextDayEvent(gp scene.IGamePlayer) {
	gpDispatchEvent(gp, gameevent.NewEvent[gameevent.GameEvent](gp, gameevent.PlayerOnlineNextDayEventID))
}

// SendPlayerNextDayEvent 发送玩家跨天事件
func SendPlayerNextDayEvent(gp scene.IGamePlayer) {
	gpDispatchEvent(gp, gameevent.NewEvent[gameevent.GameEvent](gp, gameevent.PlayerNextDayEventID))
}

// SendPlayerFinishQuestEvent 发送玩家任务完成事件
func SendPlayerFinishQuestEvent(gp scene.IGamePlayer, questId int64) {
	gpDispatchEvent(gp, gameevent.NewPlayerFinishQuestEvent(gp, questId))
}

// SendPlayerUnlockFunctionEvent 发送玩家解锁功能事件
func SendPlayerUnlockFunctionEvent(gp scene.IGamePlayer, functionIds []int32) {
	gpDispatchEvent(gp, gameevent.NewPlayerUnlockFunctionEvent(gp, functionIds))
}

// gpDispatchEvent 分发事件,投递到玩家串行化worker上执行,与消息处理/存盘同域
func gpDispatchEvent(gp scene.IGamePlayer, ev event.Event) {
	gp.PostToPlayer(func() {
		event.Dispatcher.Dispatch(ev)
	})
}
