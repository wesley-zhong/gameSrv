package scene

import (
	"errors"
	"fmt"
	"gameSrv/cnfGen/cfg"
	"gameSrv/pkg/log"
	"gameSrv/pkg/math"
)

var (
	// ErrPlayerNotFound 玩家未找到错误
	ErrPlayerNotFound = errors.New("player not found")
	// ErrPosNotInScene 实体坐标不在场景内
	ErrPosNotInScene = errors.New("entity pos not in the scene")
)

// Scene represents scene class implementing IScene
type Scene struct {
	OwnerUID     int64
	SceneUID     string
	SceneCnfId   int32
	CreateTime   int64
	BeginTime    int64
	AllowOptions int32

	// Player view management maps
	PlayerViewMgrMap      map[int64]*PlayerViewMgr
	PlayerPreEnterInfoMap map[int64]*ScenePlayerPreSlotInfo

	// All entities in scene, key is entityId
	EntityMap map[int64]IEntity

	// deadClearEntityMap 死亡实体缓存: entityId -> 销毁时间戳(毫秒)
	// 对应Java侧 deadClearEntityMap,deadClearTime>0的实体消失时加入,
	// 由场景秒级定时任务ClearDeadEntity清理
	deadClearEntityMap map[int64]int64
	// deadEntityActMap 死亡实体引用: entityId -> 实体(disappear后EntityMap已删,引用保留在此)
	deadEntityActMap map[int64]IEntity

	// entityViewersMap 实体反向视野索引: entityId -> 观看着它的玩家uid集合
	// 对应Java侧 EntityAoiViewMgr.viewingPlayerMap,在实体进入/离开玩家视野时维护,
	// 实体消失时O(1)取到观察者集合,避免遍历所有玩家
	entityViewersMap map[int64]map[int64]struct{}

	// Scene phasing data, <phasingId, data>
	PhasingDataMap   map[int64]IScenePhasingData
	SceneSightModule ISceneSightModule
}

// NewScene creates a new Scene
func NewScene(sceneUID string, sceneCnfId int32, sceneSightModule ISceneSightModule, threadHashCode int64) *Scene {
	_ = threadHashCode // Reserved for future use
	return &Scene{
		SceneUID:              sceneUID,
		SceneCnfId:            sceneCnfId,
		CreateTime:            0, // CurrentTimeMillis placeholder
		PlayerViewMgrMap:      make(map[int64]*PlayerViewMgr),
		PlayerPreEnterInfoMap: make(map[int64]*ScenePlayerPreSlotInfo),
		EntityMap:             make(map[int64]IEntity),
		deadClearEntityMap:    make(map[int64]int64),
		deadEntityActMap:      make(map[int64]IEntity),
		entityViewersMap:      make(map[int64]map[int64]struct{}),
		PhasingDataMap:        make(map[int64]IScenePhasingData),
		SceneSightModule:      sceneSightModule,
	}
}

// NewTestScene 测试辅助: 创建带RoomSightModule的空场景(供其他包的测试使用,避免import cycle)
func NewTestScene() *Scene {
	sc := &Scene{
		PlayerViewMgrMap:      make(map[int64]*PlayerViewMgr),
		PlayerPreEnterInfoMap: make(map[int64]*ScenePlayerPreSlotInfo),
		EntityMap:             make(map[int64]IEntity),
		deadClearEntityMap:    make(map[int64]int64),
		deadEntityActMap:      make(map[int64]IEntity),
		entityViewersMap:      make(map[int64]map[int64]struct{}),
		PhasingDataMap:        make(map[int64]IScenePhasingData),
	}
	sc.SceneSightModule = NewSceneRoomSightModule(sc)
	if err := sc.SceneSightModule.Init(math.NewVector2(0, 0), math.NewVector2(100000, 100000)); err != nil {
		panic(err)
	}
	return sc
}

// GetSceneCnfId returns the scene configuration ID
func (s *Scene) GetSceneCnfId() int32 {
	return s.SceneCnfId
}

// GetSceneUID returns the scene UID
func (s *Scene) GetSceneUID() int64 {
	if len(s.SceneUID) > 0 {
		// Simple hash conversion
		var hash int64 = 0
		for _, c := range s.SceneUID {
			hash = hash*31 + int64(c)
		}
		return hash
	}
	return 0
}

// GetOwnerUID returns the owner UID
func (s *Scene) GetOwnerUID() int64 {
	return s.OwnerUID
}

// GetSceneType returns the scene type
func (s *Scene) GetSceneType() int32 {
	return 0 // To be implemented by subclasses
}

// GetSightModule returns the vision module
func (s *Scene) GetSightModule() ISceneSightModule {
	return s.SceneSightModule
}

// GetPhasingData gets or creates scene phasing data
func (s *Scene) GetPhasingData(phasingId int64) IScenePhasingData {
	phasingData := s.PhasingDataMap[phasingId]
	if phasingData != nil {
		return phasingData
	}
	newData := NewScenePhasingData(phasingId)
	s.PhasingDataMap[phasingId] = newData
	return newData
}

// GetOrCreatePhasingData gets or creates scene phasing data
func (s *Scene) GetOrCreatePhasingData(phasingId int64) *ScenePhasingData {
	phasingData, exists := s.PhasingDataMap[phasingId]
	if exists {
		if scenePhasingData, ok := phasingData.(*ScenePhasingData); ok {
			return scenePhasingData
		}
	}
	newData := NewScenePhasingData(phasingId)
	s.PhasingDataMap[phasingId] = newData
	return newData
}

// GetEntityMap returns the entity map
func (s *Scene) GetEntityMap() map[int64]IEntity {
	return s.EntityMap
}

// GetPlayerViewMgrMap returns the player view manager map
func (s *Scene) GetPlayerViewMgrMap() map[int64]*PlayerViewMgr {
	return s.PlayerViewMgrMap
}

// GetPlayerPreEnterInfoMap returns the player pre-enter info map
func (s *Scene) GetPlayerPreEnterInfoMap() map[int64]*ScenePlayerPreSlotInfo {
	return s.PlayerPreEnterInfoMap
}

// FindPlayerViewMgr finds a player's view manager
func (s *Scene) FindPlayerViewMgr(uid int64) *PlayerViewMgr {
	return s.PlayerViewMgrMap[uid]
}

// PlayerPreEnter handles player pre-entering scene
func (s *Scene) PlayerPreEnter(player IGamePlayer) error {
	if player == nil {
		return ErrPlayerNotFound
	}
	scenePlayerPreSlotInfo := NewScenePlayerPreSlotInfo()
	scenePlayerPreSlotInfo.UID = player.GetUid()
	s.PlayerPreEnterInfoMap[player.GetUid()] = scenePlayerPreSlotInfo
	return nil
}

// PlayerEnterSceneBegin handles player entering scene start
func (s *Scene) PlayerEnterSceneBegin(player IGamePlayer) {
	if player == nil {
		return
	}
	preEnterPlayer := s.PlayerPreEnterInfoMap[player.GetUid()]
	delete(s.PlayerPreEnterInfoMap, player.GetUid())
	if preEnterPlayer == nil {
		// 未预先PreEnter的玩家也允许进入场景(如重连),仅记录日志
		log.Infof("player enter scene without pre-enter, uid=%d scene=%s", player.GetUid(), s.String())
	}

	// 玩家重复进入(重连/切场景返回)时,旧ViewMgr直接覆盖会丢失视野清理机会;
	// 不在场景中才新建,已存在则复用(重置视野数据)
	if oldViewMgr := s.PlayerViewMgrMap[player.GetUid()]; oldViewMgr != nil {
		oldViewMgr.ResetPlayerViewMgr()
		return
	}
	s.PlayerViewMgrMap[player.GetUid()] = NewPlayerViewMgr(s, player)
}

// PlayerEnterSceneDone handles player entering scene completion
func (s *Scene) PlayerEnterSceneDone(player IGamePlayer) {
	// Complete enter process
	if player == nil {
		return
	}
}

// PlayerLeaveScene handles player leaving scene
func (s *Scene) PlayerLeaveScene(player IGamePlayer, leaveSceneType int32) error {
	_ = leaveSceneType // Reserved for future use
	if player == nil {
		return ErrPlayerNotFound
	}
	// Clear player data in scene
	delete(s.PlayerViewMgrMap, player.GetUid())
	return nil
}

// PlayerInBattleChange handles player battle state change
func (s *Scene) PlayerInBattleChange(player IGamePlayer) {
	_ = player // Reserved for future use
	// TODO: implement battle state change logic
}

// EntityAppear 实体在场景上出现,对应Java侧 Scene.entityAppear:
// 校验坐标 → 加入EntityMap/相位 → 进入视野网格 → 通知视野内玩家 → (Team)同步视野内实体给Owner
func (s *Scene) EntityAppear(act IEntity, context *VisionContext) error {
	if act == nil {
		return nil
	}
	if context == nil {
		context = NewVisionContext(VisionTypeNone)
	}
	if s.SceneSightModule == nil {
		return errors.New("sight module not initialized")
	}

	// 判断坐标是否在地图内
	pos := act.GetLocation().GetPosition()
	if !s.SceneSightModule.InSceneMap(pos.X, pos.Y) {
		return fmt.Errorf("%w: entity=%s scene=%s", ErrPosNotInScene, act.String(), s.String())
	}

	if !s.addEntity(act) {
		return nil
	}

	// 不需要通知客户端的实体无需进入格子和视野处理
	if !act.CanEnterAoi() {
		return nil
	}

	// 找出actor视野范围内所有可见的物件,并让actor进入视野网格
	meetEntities := s.SceneSightModule.PlaceEntity(act)

	// 将actor的出现广播给视野内的玩家(出生类型,对应Java侧VISION_BORN)
	appearContext := NewVisionContextFromContext(VisionTypeBorn, context)
	playersSet := s.getPlayerSetByViewEntity(meetEntities, 0)
	s.entityEnterPlayersSightRange(playersSet, act, appearContext)

	// Team实体: 将自己出现广播给Owner,并把视野内的其他物件同步给Owner
	if act.GetActorType() == cfg.ActorType_EActorType_Team {
		owner := act.GetOwner()
		if owner != nil {
			// 将出生的自己广播给Owner玩家
			s.entityEnterPlayerSightRange(owner, act, appearContext)
			// 将视野内出现的其他物件广播给Owner玩家
			meetContext := NewVisionContextFromContext(VisionTypeMeet, context)
			s.entitiesEnterPlayerSightRange(owner, meetEntities, meetContext)
		}
	}

	// 检查出生位置所在区域
	s.CheckRegion(act, CheckRegionTypeBorn, nil)
	return nil
}

// EntityDisappear 实体在场景上消失,对应Java侧 Scene.entityDisappear:
// 从EntityMap/相位移除 → 离开视野网格 → (Team)清空Owner视野 → 通知曾看到它的玩家
func (s *Scene) EntityDisappear(act IEntity, context *VisionContext, deadClearTime int64) error {
	if act == nil {
		return nil
	}
	if context == nil {
		context = NewVisionContext(VisionTypeNone)
	}
	if s.SceneSightModule == nil {
		return errors.New("sight module not initialized")
	}

	if !s.removeEntity(act) {
		return nil
	}

	// 不需要通知客户端的实体无需进入格子和视野处理
	if !act.CanEnterAoi() {
		return nil
	}

	// 从视野网格中移除
	s.SceneSightModule.RemoveEntity(act)

	// 检查离开位置所在区域(需在实体位置仍有效时进行)
	s.CheckRegion(act, CheckRegionTypeLeave, nil)

	// 死亡实体延迟销毁: 到期后由场景定时器清理
	if deadClearTime > 0 {
		s.addDeadEntity(act, deadClearTime)
	}

	// Team实体离开: 清空Owner的视野数据,并把视野内实体离开事件通知Owner
	// leaveContext把Owner加入ExcludeNotifyUid: 玩家自己的Team离场,不该收到"自己消失"的通知
	leaveContext := context
	if act.GetActorType() == cfg.ActorType_EActorType_Team {
		owner := act.GetOwner()
		if owner != nil {
			leaveContext = BuildContextOfAddUid(context, 0, owner.GetUid())
			if viewMgr := s.FindPlayerViewMgr(owner.GetUid()); viewMgr != nil {
				entitiesInView := viewMgr.GetEntitiesInView()
				// 从视野管理中清空(Drain语义),同时清理这些实体的反向索引
				for _, obj := range entitiesInView {
					if entity, ok := obj.(IEntity); ok {
						s.removeEntityViewer(entity, owner)
					}
				}
				viewMgr.ResetPlayerViewMgr()
				s.entitiesLeavePlayerSightRange(owner, entitiesInView, leaveContext)
			}
		}
	}

	// 通知曾看到该实体的玩家: 实体离开视野(用处理后的leaveContext,保证Team的排除语义生效)
	// drain语义: 取走观察者集合的同时清空该实体的反向索引
	viewingPlayers := s.drainViewingPlayersOf(act)
	viewingSnapshot := make([]IGamePlayer, len(viewingPlayers))
	copy(viewingSnapshot, viewingPlayers)
	for _, p := range viewingSnapshot {
		if p == nil {
			continue
		}
		s.entityLeavePlayerSightRange(p, act, leaveContext)
	}
	return nil
}

// EntityMoveTo 实体移动到目的位置,对应Java侧 Scene.entityMoveTo:
// 坐标校验 → 更新视野网格 → 有差集时通知两批玩家 → (Team)同步视野内实体进出给Owner
func (s *Scene) EntityMoveTo(act IEntity, pos, rot *math.Vector3) error {
	if act == nil || s.SceneSightModule == nil || pos == nil {
		return nil
	}

	// 判断坐标是否在地图内
	if !s.SceneSightModule.InSceneMap(pos.X, pos.Y) {
		return fmt.Errorf("%w: entityMoveTo pos=%v entity=%s scene=%s",
			ErrPosNotInScene, pos, act.String(), s.String())
	}

	// 没有进入AOI视野管理的实体只更新坐标
	if !act.CanEnterAoi() {
		act.SetCurPosRot(pos, rot)
		return nil
	}

	if act.GetScene() != s.SceneSightModule.GetScene() {
		return fmt.Errorf("entity is not on this scene: entity=%s", act.String())
	}
	if !act.CheckPosition(pos) {
		return fmt.Errorf("checkPosition fails: pos=%v entity=%s", pos, act.String())
	}

	prevPos := act.GetLocation().GetPosition()
	entityMoveToRet := s.SceneSightModule.EntityMoveTo(act, pos)
	act.SetCurPosRot(pos, rot)

	// 有移动变更时才需要更新视野
	if entityMoveToRet == nil {
		return nil
	}

	// 实体离开旧视野玩家 / 进入新视野玩家
	missPlayers := s.getPlayerSetByViewEntity(entityMoveToRet.MissEntities, 0)
	meetPlayers := s.getPlayerSetByViewEntity(entityMoveToRet.MeetEntities, 0)
	missContext := NewVisionContext(VisionTypeMiss)
	meetContext := NewVisionContext(VisionTypeMeet)
	s.entityLeavePlayersSightRange(missPlayers, act, missContext)
	s.entityEnterPlayersSightRange(meetPlayers, act, meetContext)

	// Team实体移动: 视野内的其他实体进出同步给自己的Owner
	if act.GetActorType() == cfg.ActorType_EActorType_Team {
		if owner := act.GetOwner(); owner != nil {
			s.entitiesLeavePlayerSightRange(owner, toIEntitySlice(entityMoveToRet.MissEntities), missContext)
			s.entitiesEnterPlayerSightRange(owner, entityMoveToRet.MeetEntities, meetContext)
		}
	}

	// 检查实体进出区域
	s.CheckRegion(act, CheckRegionTypeMove, prevPos)
	return nil
}

// EntityChangePhasing handles entity changing phasing in scene
func (s *Scene) EntityChangePhasing(act IEntity, newPhasingId int64) error {
	if act == nil {
		return nil
	}
	// 公共视野和相位之间不能互相切换(与Java侧一致)
	if newPhasingId == 0 || act.GetPhasingId() == 0 {
		return nil
	}
	if act.GetPhasingId() == newPhasingId {
		return nil
	}
	oldPhasingId := act.GetPhasingId()
	phasingData := s.GetPhasingData(newPhasingId)
	if phasingData == nil {
		return nil
	}
	phasingData.EntityChangePhasingData(act, oldPhasingId, newPhasingId)
	return nil
}

// FindMoveEntityIncludeProxy finds entity (returns proxied AvatarTeamActor)
func (s *Scene) FindMoveEntityIncludeProxy(player IGamePlayer, entityId int64) IEntity {
	_ = player // Reserved for future use
	// TODO: implement entity search logic with proxy support
	return s.FindEntity(entityId)
}

// FindRealEntityIncludeProxy finds entity (returns real actor corresponding to EntityId)
func (s *Scene) FindRealEntityIncludeProxy(player IGamePlayer, entityId int64) IEntity {
	_ = player // Reserved for future use
	// TODO: implement entity search logic with proxy support
	return s.FindEntity(entityId)
}

// FindEntity finds entity by entityId
func (s *Scene) FindEntity(entityId int64) IEntity {
	return s.EntityMap[entityId]
}

// ProcessEntityMoveInfo processes entity move info
func (s *Scene) ProcessEntityMoveInfo(player IGamePlayer, moveInfo interface{}) error {
	_ = player   // Reserved for future use
	_ = moveInfo // Reserved for future use
	// TODO: implement entity move info processing
	return nil
}

// GetMonsterLevel gets monster level
func (s *Scene) GetMonsterLevel(monster IEntity) int32 {
	if monster == nil {
		return 1
	}
	// TODO: implement monster level calculation based on scene config
	return 1
}

// GetSceneBuff gets scene buffs
func (s *Scene) GetSceneBuff() []int32 {
	// TODO: implement scene buff retrieval
	return []int32{}
}

// GetMonsterBuff gets monster buffs
func (s *Scene) GetMonsterBuff() []int32 {
	// TODO: implement monster buff retrieval
	return []int32{}
}

// GetSceneProps gets scene properties
func (s *Scene) GetSceneProps() map[int32]int32 {
	// TODO: implement scene properties retrieval
	return make(map[int32]int32)
}

// GetMonsterProps gets monster properties
func (s *Scene) GetMonsterProps() map[int32]int32 {
	// TODO: implement monster properties retrieval
	return make(map[int32]int32)
}

// IsLoadFormationData checks if formation data should be loaded
func (s *Scene) IsLoadFormationData() bool {
	// TODO: implement formation data check
	return false
}

// IsSaveToFormationData checks if should save to formation data
func (s *Scene) IsSaveToFormationData() bool {
	// TODO: implement formation data save check
	return false
}

// AllowOption checks if a scene option is allowed
func (s *Scene) AllowOption(optionType int32) bool {
	return s.AllowOptions&(1<<uint32(optionType)) != 0
}

// ForeachAllPlayer iterates over all players
func (s *Scene) ForeachAllPlayer(consumer func(IGamePlayer)) {
	for _, viewMgr := range s.PlayerViewMgrMap {
		consumer(viewMgr.GetPlayer())
	}
}

// entityLeavePlayersSightRange 单个实体离开多个玩家的视野范围
func (s *Scene) entityLeavePlayersSightRange(players []IGamePlayer, act IEntity, context *VisionContext) {
	for _, player := range players {
		s.entityLeavePlayerSightRange(player, act, context)
	}
}

// toIEntitySlice IEntity切片转interface切片(entitiesLeavePlayerSightRange的入参形态)
func toIEntitySlice(entities []IEntity) []interface{} {
	result := make([]interface{}, 0, len(entities))
	for _, e := range entities {
		if e != nil {
			result = append(result, e)
		}
	}
	return result
}

// ForeachPhasingPlayer iterates over players in specified phase
func (s *Scene) ForeachPhasingPlayer(phasingId int64, consumer func(IGamePlayer)) {
	for _, viewMgr := range s.PlayerViewMgrMap {
		player := viewMgr.GetPlayer()
		avatarTeam := player.GetAvatarTeam()
		if avatarTeam != nil && avatarTeam.GetPhasingId() == phasingId {
			consumer(player)
		}
	}
}

// String returns string representation
func (s *Scene) String() string {
	return fmt.Sprintf("scene id = %d owner id = %d", s.SceneCnfId, s.OwnerUID)
}
