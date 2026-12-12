package active

import (
	"math"
	"sync"
	"time"

	"gameSrv/cnfGen/cfg"
	"gameSrv/game/gamedata"
	"gameSrv/game/gameevent"
	"gameSrv/pkg/event"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
)

// dateTimeFormat Java DateUtils.DATE_FORMAT_1
const dateTimeFormat = "2006/01/02 15:04:05"

// ActivityExtraConfig 活动附加配置,Java ActivityExtraConfig
type ActivityExtraConfig struct {
	Config    *cfg.ActivityActivityConfig
	StartTime int64
	EndTime   int64
}

func newActivityExtraConfig(activityConfig *cfg.ActivityActivityConfig) *ActivityExtraConfig {
	extraConfig := &ActivityExtraConfig{Config: activityConfig}
	if activityConfig.IsTimeLimit {
		//解析开始时间和结束时间
		startTime, err := time.ParseInLocation(dateTimeFormat, activityConfig.StartTime, time.Local)
		if err != nil {
			log.Errorf("ActivityExtraConfig parse startTime error, activityId = %d, startTime = %s", activityConfig.ActivityId, activityConfig.StartTime)
		} else {
			extraConfig.StartTime = startTime.UnixMilli()
		}
		endTime, err := time.ParseInLocation(dateTimeFormat, activityConfig.EndTime, time.Local)
		if err != nil {
			log.Errorf("ActivityExtraConfig parse endTime error, activityId = %d, endTime = %s", activityConfig.ActivityId, activityConfig.EndTime)
		} else {
			extraConfig.EndTime = endTime.UnixMilli()
		}
	} else {
		//非限时活动不解析
		extraConfig.StartTime = 0
		extraConfig.EndTime = math.MaxInt64
	}
	return extraConfig
}

func (extraConfig *ActivityExtraConfig) GetActivityId() int32 {
	return extraConfig.Config.ActivityId
}

func (extraConfig *ActivityExtraConfig) GetActivityType() int32 {
	return extraConfig.Config.ActivityType
}

// ActivityManager 活动管理器
type ActivityManager struct {
	//rwLock 保护两个map
	rwLock sync.RWMutex
	//allActivityMap 所有活动配置列表,从配置表删除的活动,未重启时会一直存在map中,防止一些运行时问题
	allActivityMap map[int32]*ActivityExtraConfig
	//openActivityMap 开启中的活动
	openActivityMap map[int32]*ActivityExtraConfig
	//dispatchEvent 向在线玩家分发事件,由player包注入避免循环导入
	dispatchEvent func(gp scene.IGamePlayer, ev event.Event)
}

var ActivityManagerInstance = &ActivityManager{
	allActivityMap:  make(map[int32]*ActivityExtraConfig),
	openActivityMap: make(map[int32]*ActivityExtraConfig),
}

// SetDispatchEventFunc 注入事件分发函数,解决modules->player循环导入
func (activityManager *ActivityManager) SetDispatchEventFunc(dispatchEvent func(gp scene.IGamePlayer, ev event.Event)) {
	activityManager.rwLock.Lock()
	activityManager.dispatchEvent = dispatchEvent
	activityManager.rwLock.Unlock()
}

// StartLoadActivityConfig 加载活动配置并启动60s定时检查
func (activityManager *ActivityManager) StartLoadActivityConfig() {
	for _, activityConfig := range gamedata.Tables.TbActivityConfig.GetDataList() {
		activityManager.rwLock.Lock()
		activityManager.allActivityMap[activityConfig.ActivityId] = newActivityExtraConfig(activityConfig)
		activityManager.rwLock.Unlock()
	}

	//开启定时检查,60s一次
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			activityManager.timerCheckActivity()
		}
	}()
}

// timerCheckActivity 定时检查活动
func (activityManager *ActivityManager) timerCheckActivity() {
	defer func() {
		if err := recover(); err != nil {
			log.Errorf("timerCheckActivity panic: %v", err)
		}
	}()

	//检查活动结束
	activityManager.checkActivityEnd()
	//检查活动开启
	activityManager.checkActivityStart()
}

// checkActivityStart 检查是否有新的活动开启
func (activityManager *ActivityManager) checkActivityStart() {
	newAvailableMap := make(map[int32]*ActivityExtraConfig)

	activityManager.rwLock.RLock()
	for _, config := range activityManager.allActivityMap {
		if activityManager.IsEffective(config) {
			if _, ok := activityManager.openActivityMap[config.GetActivityId()]; !ok {
				newAvailableMap[config.GetActivityId()] = config
			}
		}
	}
	activityManager.rwLock.RUnlock()

	//添加开启的活动
	if len(newAvailableMap) > 0 {
		activityManager.rwLock.Lock()
		for activityId, config := range newAvailableMap {
			activityManager.openActivityMap[activityId] = config
		}
		activityManager.rwLock.Unlock()

		for _, config := range newAvailableMap {
			log.Infof("[活动]-活动生效, activityId = %d", config.GetActivityId())
		}

		//发送活动开启事件
		activityManager.dispatchEventToOnlinePlayers(newAvailableMap)
	}
}

// dispatchEventToOnlinePlayers 向所有在线玩家发送事件
func (activityManager *ActivityManager) dispatchEventToOnlinePlayers(newAvailableMap map[int32]*ActivityExtraConfig) {
	activityManager.rwLock.RLock()
	dispatchEvent := activityManager.dispatchEvent
	activityManager.rwLock.RUnlock()

	if dispatchEvent == nil {
		log.Errorf("ActivityManager dispatchEvent is nil, forget SetDispatchEventFunc?")
		return
	}

	availableEventMap := make(map[int32]interface{}, len(newAvailableMap))
	for activityId, config := range newAvailableMap {
		availableEventMap[activityId] = config
	}
	gameevent.ForeachOnlinePlayer(func(gp scene.IGamePlayer) {
		dispatchEvent(gp, gameevent.NewActivityStartEvent(gp, availableEventMap))
	})
}

// checkActivityEnd 检查是否有活动过期
func (activityManager *ActivityManager) checkActivityEnd() {
	expireMap := make(map[int32]*ActivityExtraConfig)

	activityManager.rwLock.RLock()
	for _, config := range activityManager.openActivityMap {
		//结束的活动
		if activityManager.IsEnd(config) {
			expireMap[config.GetActivityId()] = config
		}
	}
	activityManager.rwLock.RUnlock()

	//移除过期任务
	if len(expireMap) > 0 {
		activityManager.rwLock.Lock()
		for activityId := range expireMap {
			delete(activityManager.openActivityMap, activityId)
		}
		activityManager.rwLock.Unlock()

		for _, config := range expireMap {
			log.Infof("[活动]-活动过期, activityId = %d", config.GetActivityId())
		}

		//发送活动关闭事件
		activityManager.dispatchExpireEventToOnlinePlayers(expireMap)
	}
}

// dispatchExpireEventToOnlinePlayers 向所有在线玩家发送活动结束事件
func (activityManager *ActivityManager) dispatchExpireEventToOnlinePlayers(expireMap map[int32]*ActivityExtraConfig) {
	activityManager.rwLock.RLock()
	dispatchEvent := activityManager.dispatchEvent
	activityManager.rwLock.RUnlock()

	if dispatchEvent == nil {
		log.Errorf("ActivityManager dispatchEvent is nil, forget SetDispatchEventFunc?")
		return
	}

	expireEventMap := make(map[int32]interface{}, len(expireMap))
	for activityId, config := range expireMap {
		expireEventMap[activityId] = config
	}
	gameevent.ForeachOnlinePlayer(func(gp scene.IGamePlayer) {
		dispatchEvent(gp, gameevent.NewActivityEndEvent(gp, expireEventMap))
	})
}

// IsEffective 判断活动是否生效期间
func (activityManager *ActivityManager) IsEffective(config *ActivityExtraConfig) bool {
	currTime := time.Now().UnixMilli()
	return config.StartTime <= currTime && currTime <= config.EndTime
}

// IsEnd 判断活动是否已经结束
func (activityManager *ActivityManager) IsEnd(config *ActivityExtraConfig) bool {
	currTime := time.Now().UnixMilli()
	return currTime > config.EndTime
}

// GetConfigByActivityId 根据活动id查询某个活动的gm配表
func (activityManager *ActivityManager) GetConfigByActivityId(activityId int32) *ActivityExtraConfig {
	activityManager.rwLock.RLock()
	defer activityManager.rwLock.RUnlock()
	return activityManager.allActivityMap[activityId]
}

// GetOpenActivityMap 获取开启中的活动map副本
func (activityManager *ActivityManager) GetOpenActivityMap() map[int32]*ActivityExtraConfig {
	activityManager.rwLock.RLock()
	defer activityManager.rwLock.RUnlock()
	result := make(map[int32]*ActivityExtraConfig, len(activityManager.openActivityMap))
	for activityId, config := range activityManager.openActivityMap {
		result[activityId] = config
	}
	return result
}

// getAllActivityMap 获取所有活动配置map副本
func (activityManager *ActivityManager) getAllActivityMap() map[int32]*ActivityExtraConfig {
	activityManager.rwLock.RLock()
	defer activityManager.rwLock.RUnlock()
	result := make(map[int32]*ActivityExtraConfig, len(activityManager.allActivityMap))
	for activityId, config := range activityManager.allActivityMap {
		result[activityId] = config
	}
	return result
}
