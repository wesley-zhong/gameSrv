package scene

import (
	"time"
)

// deadEntityCheckInterval 死亡实体清理检查间隔(秒级,对应Java侧场景秒定时器)
const deadEntityCheckInterval = time.Second

// addDeadEntity 添加死亡实体缓存,对应Java侧 AbstractScene.addDeadEntity:
// 实体已从场景/视野移除,保留引用等待销毁时间到期后清理
func (s *Scene) addDeadEntity(act IEntity, deadClearTime int64) {
	if act == nil || deadClearTime <= 0 {
		return
	}
	s.deadClearEntityMap[act.GetEntityId()] = time.Now().UnixMilli() + deadClearTime
	s.deadEntityActMap[act.GetEntityId()] = act
}

// ClearDeadEntity 定时清理到期的死亡实体,对应Java侧 clearDeadEntity:
// 由场景驱动周期调用(秒级),清理后执行实体的最终销毁回调
func (s *Scene) ClearDeadEntity(currTime int64) {
	if len(s.deadClearEntityMap) == 0 {
		return
	}
	for entityId, deadClearTime := range s.deadClearEntityMap {
		if currTime < deadClearTime {
			continue
		}
		delete(s.deadClearEntityMap, entityId)
		// 死亡实体已在disappear时从EntityMap移除,这里做最终资源释放
		if act := s.deadEntityActMap[entityId]; act != nil {
			delete(s.deadEntityActMap, entityId)
			act.OnAfterLeaveScene(s)
		}
	}
}
