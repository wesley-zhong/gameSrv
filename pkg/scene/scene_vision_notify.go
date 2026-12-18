package scene

import (
	"gameSrv/cnfGen/cfg"
	"gameSrv/pkg/log"
	"gameSrv/protoGen"
)

// entityAppearNotifyBatchSize 单次出现通知的最大实体数,超过分包发送(对应Java侧 ENTITY_APPEAR_NOTIFY_BATCH_SIZE)
const entityAppearNotifyBatchSize = 100

// ---------------------------- 实体/相位数据维护 ----------------------------

// addEntity 实体加入EntityMap和相位数据(putIfAbsent语义,重复加入返回false)
func (s *Scene) addEntity(act IEntity) bool {
	if _, exists := s.EntityMap[act.GetEntityId()]; exists {
		log.Errorf("add actor already exist, entityId=%d type=%d scene=%s",
			act.GetEntityId(), act.GetActorType(), s.String())
		return false
	}
	s.EntityMap[act.GetEntityId()] = act
	// 实体进入相位
	s.GetOrCreatePhasingData(act.GetPhasingId()).EntityEnterPhasing(act)
	return true
}

// removeEntity 实体从EntityMap和相位数据移除(不存在返回false)
func (s *Scene) removeEntity(act IEntity) bool {
	if _, exists := s.EntityMap[act.GetEntityId()]; !exists {
		if act.GetActorType() == cfg.ActorType_EActorType_Team {
			// TeamActor移除时玩家可能尚未EnterSceneDone,属正常情况
			log.Infof("remove TeamActor not exist, may be player not enter scene done, actor=%s", act.String())
		} else {
			log.Errorf("remove actor not exist, actor=%s", act.String())
		}
		return false
	}
	delete(s.EntityMap, act.GetEntityId())
	// 实体离开相位
	s.GetOrCreatePhasingData(act.GetPhasingId()).EntityLeavePhasing(act)
	return true
}

// ---------------------------- 反向视野索引 ----------------------------
// 对应Java侧 EntityAoiViewMgr.viewingPlayerMap:
// 实体进入/离开玩家视野时维护,实体消失时O(1)取到全部观察者

// addEntityViewer 记录"玩家正在观看该实体"
func (s *Scene) addEntityViewer(act IEntity, player IGamePlayer) {
	if act == nil || player == nil {
		return
	}
	viewers, exists := s.entityViewersMap[act.GetEntityId()]
	if !exists {
		viewers = make(map[int64]struct{}, 2)
		s.entityViewersMap[act.GetEntityId()] = viewers
	}
	viewers[player.GetUid()] = struct{}{}
}

// removeEntityViewer 移除"玩家正在观看该实体"记录
func (s *Scene) removeEntityViewer(act IEntity, player IGamePlayer) {
	if act == nil || player == nil {
		return
	}
	viewers, exists := s.entityViewersMap[act.GetEntityId()]
	if !exists {
		return
	}
	delete(viewers, player.GetUid())
	if len(viewers) == 0 {
		delete(s.entityViewersMap, act.GetEntityId())
	}
}

// drainViewingPlayersOf 取走该实体的全部观察者并清空索引(Drain语义,实体完整消失时用)
func (s *Scene) drainViewingPlayersOf(act IEntity) []IGamePlayer {
	if act == nil {
		return nil
	}
	viewers := s.entityViewersMap[act.GetEntityId()]
	if len(viewers) == 0 {
		return nil
	}
	result := make([]IGamePlayer, 0, len(viewers))
	for uid := range viewers {
		if viewMgr := s.PlayerViewMgrMap[uid]; viewMgr != nil {
			result = append(result, viewMgr.GetPlayer())
		}
	}
	delete(s.entityViewersMap, act.GetEntityId())
	return result
}

// ---------------------------- 视野通知链(对应Java侧 AbstractScene) ----------------------------

// getPlayerSetByViewEntity 从视野内的实体集合中提取玩家(Team实体的Owner)
func (s *Scene) getPlayerSetByViewEntity(entities []IEntity, excludeUid int64) []IGamePlayer {
	result := make([]IGamePlayer, 0, len(entities))
	for _, entity := range entities {
		if entity == nil || entity.GetActorType() != cfg.ActorType_EActorType_Team {
			continue
		}
		player := entity.GetOwner()
		if player == nil || player.GetUid() == excludeUid {
			continue
		}
		result = append(result, player)
	}
	return result
}

// GetViewingPlayersOf 导出版: 实体host交接时查询当前观察者(不排除任何玩家)
// 注意: entity.OnExitPlayerView的host交接会调用此方法,此时离开的玩家仍在索引中,
// 调用方需自行排除
func (s *Scene) GetViewingPlayersOf(act IEntity) []IGamePlayer {
	return s.getViewingPlayersOf(act)
}

// AddEntityViewerForTest / RemoveEntityViewerForTest 测试导出版:
// 供其他包的测试直接操作反向视野索引(正常流程由视野通知链内部维护)
func (s *Scene) AddEntityViewerForTest(act IEntity, player IGamePlayer) {
	s.addEntityViewer(act, player)
}

func (s *Scene) RemoveEntityViewerForTest(act IEntity, player IGamePlayer) {
	s.removeEntityViewer(act, player)
}

// getViewingPlayersOf 获取曾经看到过该实体的玩家集合(只读,不清空索引)
func (s *Scene) getViewingPlayersOf(act IEntity) []IGamePlayer {
	if act == nil {
		return nil
	}
	viewers := s.entityViewersMap[act.GetEntityId()]
	result := make([]IGamePlayer, 0, len(viewers))
	for uid := range viewers {
		if viewMgr := s.PlayerViewMgrMap[uid]; viewMgr != nil {
			result = append(result, viewMgr.GetPlayer())
		}
	}
	return result
}

// entityEnterPlayersSightRange 单个实体进入多个玩家的视野范围
func (s *Scene) entityEnterPlayersSightRange(players []IGamePlayer, act IEntity, context *VisionContext) {
	for _, player := range players {
		s.entityEnterPlayerSightRange(player, act, context)
	}
}

// entitiesEnterPlayerSightRange 多个实体进入单个玩家的视野范围
func (s *Scene) entitiesEnterPlayerSightRange(player IGamePlayer, entities []IEntity, context *VisionContext) {
	if len(entities) == 0 || player == nil {
		return
	}
	viewMgr := s.FindPlayerViewMgr(player.GetUid())
	if viewMgr == nil {
		log.Errorf("entitiesEnterPlayerSightRange viewMgr is null, uid=%d", player.GetUid())
		return
	}

	realEnterList := make([]IEntity, 0, len(entities))
	for _, act := range entities {
		if act == nil {
			continue
		}
		// 判断是否需要进入视野管理
		if s.canEnterAoiEntity(player, act, context) {
			// 加入玩家视野管理
			viewMgr.AddEntityInView(act)
			// 维护反向视野索引
			s.addEntityViewer(act, player)
			// actor进入玩家视野
			act.OnEnterPlayerView(player)
			if s.canNotifyEntity(player, act, context) {
				realEnterList = append(realEnterList, act)
			}
		}
	}
	s.sendNotifyEntityAppear(player, realEnterList, context)
}

// entityEnterPlayerSightRange 单个实体进入单个玩家的视野范围
func (s *Scene) entityEnterPlayerSightRange(player IGamePlayer, act IEntity, context *VisionContext) {
	if player == nil || act == nil {
		return
	}
	viewMgr := s.FindPlayerViewMgr(player.GetUid())
	if viewMgr == nil {
		log.Errorf("entityEnterPlayerSightRange viewMgr is null, uid=%d", player.GetUid())
		return
	}

	// 判断是否需要进入视野管理
	if s.canEnterAoiEntity(player, act, context) {
		// 加入玩家视野管理
		viewMgr.AddEntityInView(act)
		// 维护反向视野索引
		s.addEntityViewer(act, player)
		// actor进入玩家视野
		act.OnEnterPlayerView(player)
		if s.canNotifyEntity(player, act, context) {
			s.sendNotifyEntityAppear(player, []IEntity{act}, context)
		}
	}
}

// entityLeavePlayerSightRange 单个实体离开单个玩家的视野范围
func (s *Scene) entityLeavePlayerSightRange(player IGamePlayer, act IEntity, context *VisionContext) {
	if player == nil || act == nil {
		return
	}
	viewMgr := s.FindPlayerViewMgr(player.GetUid())
	if viewMgr == nil {
		return
	}

	// 判断是否需要离开视野管理
	if s.canEnterAoiEntity(player, act, context) {
		// 从玩家视野管理中移除
		viewMgr.DelEntityInView(act)
		// 维护反向视野索引
		s.removeEntityViewer(act, player)
		// actor离开玩家视野
		act.OnExitPlayerView(player)
		if s.canNotifyEntity(player, act, context) {
			s.sendNotifyEntityDisappear(player, []IEntity{act}, context)
		}
	}
}

// entitiesLeavePlayerSightRange 多个实体离开单个玩家的视野范围
func (s *Scene) entitiesLeavePlayerSightRange(player IGamePlayer, entities []interface{}, context *VisionContext) {
	if len(entities) == 0 || player == nil {
		return
	}
	viewMgr := s.FindPlayerViewMgr(player.GetUid())
	if viewMgr == nil {
		return
	}

	realLeaveList := make([]IEntity, 0, len(entities))
	for _, obj := range entities {
		act, ok := obj.(IEntity)
		if !ok || act == nil {
			continue
		}
		// 判断是否需要离开视野管理
		if s.canEnterAoiEntity(player, act, context) {
			// 从玩家视野管理中移除
			viewMgr.DelEntityInView(act)
			// 维护反向视野索引
			s.removeEntityViewer(act, player)
			// actor离开玩家视野
			act.OnExitPlayerView(player)
			if s.canNotifyEntity(player, act, context) {
				realLeaveList = append(realLeaveList, act)
			}
		}
	}
	s.sendNotifyEntityDisappear(player, realLeaveList, context)
}

// canEnterAoiEntity 根据实体状态和vision上下文判断actor是否要进入/离开玩家视野管理
func (s *Scene) canEnterAoiEntity(player IGamePlayer, act IEntity, context *VisionContext) bool {
	if !act.CanEnterAoi() {
		log.Errorf("canEnterAoiEntity error, actorType=%d", act.GetActorType())
		return false
	}
	// 仅对指定玩家可见的实体
	onlyVisionUid := act.GetOnlyVisionUid()
	if onlyVisionUid != 0 && onlyVisionUid != player.GetUid() {
		return false
	}
	// 排除此次AOI视野更新的玩家
	if context != nil {
		if _, excluded := context.ExcludeEnterAoiUid[player.GetUid()]; excluded {
			return false
		}
	}
	return true
}

// canNotifyEntity 判断是否需要向玩家发送此次视野通知
func (s *Scene) canNotifyEntity(player IGamePlayer, act IEntity, context *VisionContext) bool {
	_ = act
	if context == nil {
		return true
	}
	_, excluded := context.ExcludeNotifyUid[player.GetUid()]
	return !excluded
}

// ---------------------------- 客户端通知 ----------------------------

// buildSceneEntity 构建实体的客户端基础信息(通用部分,子类扩展数据待接入)
func buildSceneEntity(act IEntity) *protoGen.SceneEntityInfo {
	base := &protoGen.SceneEntityBase{
		EntityId:    act.GetEntityId(),
		CnfId:       act.GetConfigId(),
		OwnerId:     act.GetOwnerPlayerUid(),
		HostId:      act.GetControllerUid(),
		ObjectState: act.GetObjectState(),
		EntityType:  act.GetActorType(),
	}
	pos := act.GetCachePosOrCurPos()
	if pos != nil {
		base.Pos = &protoGen.Vector3Int{X: pos.X, Y: pos.Y, Z: pos.Z}
	}
	rot := act.GetCacheRotOrCurRot()
	if rot != nil {
		base.Rot = &protoGen.Vector3Int{X: rot.X, Y: rot.Y, Z: rot.Z}
	}
	if act.GetInteractInfo() != nil {
		base.LogicState = act.GetLogicState()
	}
	return &protoGen.SceneEntityInfo{BaseData: base}
}

// visionTypeToProto 场景内部VisionType转proto枚举
// 内部枚举与proto枚举数值不同(内部为独立定义),必须按语义映射
func visionTypeToProto(t VisionType) protoGen.VisionType {
	switch t {
	case VisionTypeMeet:
		return protoGen.VisionType_VISION_MEET
	case VisionTypeReborn:
		return protoGen.VisionType_VISION_REBORN
	case VisionTypeMiss:
		return protoGen.VisionType_VISION_MISS
	case VisionTypeDie:
		return protoGen.VisionType_VISION_DIE
	case VisionTypeReplace:
		return protoGen.VisionType_VISION_REPLACE
	case VisionTypeReplaceServer:
		return protoGen.VisionType_VISION_REPLACE_SERVER
	case VisionTypePickup:
		return protoGen.VisionType_VISION_PICKUP
	case VisionTypeBorn:
		return protoGen.VisionType_VISION_BORN
	default:
		return protoGen.VisionType_VISION_NONE
	}
}

// sendNotifyEntityAppear 发送实体出现通知(按批次分包)
func (s *Scene) sendNotifyEntityAppear(player IGamePlayer, entities []IEntity, context *VisionContext) {
	if len(entities) == 0 || player == nil {
		return
	}
	appearType := protoGen.VisionType_VISION_NONE
	param := int64(0)
	if context != nil {
		appearType = visionTypeToProto(context.Type)
		param = context.Param
	}

	ntf := &protoGen.SceneEntityAppearNtf{}
	for _, act := range entities {
		if act == nil {
			continue
		}
		ntf.EntityList = append(ntf.EntityList, buildSceneEntity(act))
		// 分包发送
		if len(ntf.EntityList) >= entityAppearNotifyBatchSize {
			ntf.AppearType = appearType
			ntf.Param = param
			player.SendMsg(protoGen.MsgId_SCENE_ENTITY_APPEAR_NTF, ntf)
			ntf = &protoGen.SceneEntityAppearNtf{}
		}
	}
	if len(ntf.EntityList) > 0 {
		ntf.AppearType = appearType
		ntf.Param = param
		player.SendMsg(protoGen.MsgId_SCENE_ENTITY_APPEAR_NTF, ntf)
	}
}

// sendNotifyEntityDisappear 发送实体消失通知
func (s *Scene) sendNotifyEntityDisappear(player IGamePlayer, entities []IEntity, context *VisionContext) {
	if len(entities) == 0 || player == nil {
		return
	}
	disappearType := protoGen.VisionType_VISION_NONE
	if context != nil {
		disappearType = visionTypeToProto(context.Type)
	}

	ntf := &protoGen.SceneEntityDisappearNtf{
		DisappearType: disappearType,
	}
	for _, act := range entities {
		if act == nil {
			continue
		}
		ntf.EntityList = append(ntf.EntityList, act.GetEntityId())
	}
	if len(ntf.EntityList) > 0 {
		player.SendMsg(protoGen.MsgId_SCENE_ENTITY_DISAPPEAR_NTF, ntf)
	}
}
