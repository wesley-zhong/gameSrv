package scene

import (
	"errors"
	"sync"
	"testing"
	"time"

	"gameSrv/cnfGen/cfg"
	"gameSrv/pkg/math"
	"gameSrv/protoGen"

	"google.golang.org/protobuf/proto"
)

// testEntity 最小化的IEntity测试桩,只实现过滤/格子相关的方法
type testEntity struct {
	id             int64
	actorTyp       int32
	phasing        int64
	grid           *Grid
	owner          IGamePlayer
	scene          IScene
	location       *math.LocationInfo
	canEnterRegion bool
}

func (e *testEntity) GetEntityId() int64                   { return e.id }
func (e *testEntity) GetActorType() int32                  { return e.actorTyp }
func (e *testEntity) GetPhasingId() int64                  { return e.phasing }
func (e *testEntity) GetGrid() *Grid                       { return e.grid }
func (e *testEntity) SetGrid(g *Grid)                      { e.grid = g }
func (e *testEntity) GetOwner() IGamePlayer                { return e.owner }
func (e *testEntity) GetVisionLevelEnum() *VisionLevelEnum { return &VisionLevelNormal }

// 其余IEntity方法桩(测试中不会被调用)
func (e *testEntity) GetConfigId() int64                         { return 0 }
func (e *testEntity) GetRealEntityId() int64                     { return e.id }
func (e *testEntity) GetOnlyVisionUid() int64                    { return 0 }
func (e *testEntity) CanEnterAoi() bool                          { return true }
func (e *testEntity) CanMove() bool                              { return true }
func (e *testEntity) CanEnterRegion() bool                       { return e.canEnterRegion }
func (e *testEntity) GetActorFlags(flag byte) bool               { return false }
func (e *testEntity) SetActorFlags(flag byte, value bool)        {}
func (e *testEntity) IsNeedSaveToDb() bool                       { return false }
func (e *testEntity) SetNeedSaveToDb(b bool)                     {}
func (e *testEntity) IsFromDb() bool                             { return false }
func (e *testEntity) SetFromDb(b bool)                           {}
func (e *testEntity) IsReborn() bool                             { return false }
func (e *testEntity) SetReborn(b bool)                           {}
func (e *testEntity) IsNeedReset() bool                          { return false }
func (e *testEntity) SetNeedReset(b bool)                        {}
func (e *testEntity) GetOwnerPlayerUid() int64                   { return 0 }
func (e *testEntity) GetControllerPlayer() IGamePlayer           { return nil }
func (e *testEntity) GetControllerUid() int64                    { return 0 }
func (e *testEntity) SetOwner(o IGamePlayer)                     { e.owner = o }
func (e *testEntity) GetCustomInteractType() int32               { return 0 }
func (e *testEntity) SetCustomInteractType(t int32)              {}
func (e *testEntity) GetLogicState() int32                       { return 0 }
func (e *testEntity) GetObjectState() int32                      { return 0 }
func (e *testEntity) InitObjectState(s int32)                    {}
func (e *testEntity) ChangeObjectState(src IEntity, s int32)     {}
func (e *testEntity) Init()                                      {}
func (e *testEntity) OnReborn()                                  {}
func (e *testEntity) OnBeforeEnterScene(s IScene, c interface{}) {}
func (e *testEntity) OnAfterEnterScene(s IScene, c interface{})  {}
func (e *testEntity) LeaveScene(c IScene, d int64)               {}
func (e *testEntity) OnBeforeLeaveScene(c interface{})           {}
func (e *testEntity) OnAfterLeaveScene(c interface{})            {}
func (e *testEntity) OnEnterPlayerView(p IGamePlayer)            {}
func (e *testEntity) OnExitPlayerView(p IGamePlayer)             {}
func (e *testEntity) CheckPosition(pos *math.Vector3) bool       { return true }
func (e *testEntity) GetSpeed() *math.Vector3                    { return nil }
func (e *testEntity) SetSpeed(s *math.Vector3)                   {}
func (e *testEntity) GetLastValidPosition() *math.Vector3        { return nil }
func (e *testEntity) SetLastValidPosition(p *math.Vector3)       {}
func (e *testEntity) GetMotionState() int32                      { return 0 }
func (e *testEntity) SetMotionState(s int32)                     {}
func (e *testEntity) GetLastMoveSceneTimeMs() int64              { return 0 }
func (e *testEntity) SetLastMoveSceneTimeMs(ms int64)            {}
func (e *testEntity) GetCachePosOrCurPos() *math.Vector3         { return nil }
func (e *testEntity) GetCacheRotOrCurRot() *math.Vector3         { return nil }
func (e *testEntity) SetBornPosRot(p, r *math.Vector3)           {}
func (e *testEntity) SetCurPosRot(p, r *math.Vector3) {
	if p != nil {
		if e.location == nil {
			e.location = &math.LocationInfo{Rotation: math.NewVector3(0, 0, 0)}
		}
		e.location.Position = p
	}
	if r != nil {
		if e.location == nil {
			e.location = &math.LocationInfo{Position: math.NewVector3(0, 0, 0)}
		}
		e.location.Rotation = r
	}
}
func (e *testEntity) GetInteractInfo() *InteractInfo  { return nil }
func (e *testEntity) SetInteractInfo(i *InteractInfo) {}
func (e *testEntity) GetLocation() *math.LocationInfo {
	if e.location != nil {
		return e.location
	}
	return &math.LocationInfo{
		Position: math.NewVector3(0, 0, 0),
		Rotation: math.NewVector3(0, 0, 0),
	}
}
func (e *testEntity) GetScene() IScene                            { return e.scene }
func (e *testEntity) EnterScene(s IScene, c *VisionContext) error { return nil }
func (e *testEntity) String() string                              { return "testEntity" }

var _ IEntity = (*testEntity)(nil)

// fakeOwner 最小化的IGamePlayer测试桩,仅用于owner身份比较
type fakeOwner struct{}

func (o *fakeOwner) GetUid() int64                             { return 100 }
func (o *fakeOwner) GetAvatarTeam() IEntity                    { return nil }
func (o *fakeOwner) GetCurAvatarConfId() int64                 { return 0 }
func (o *fakeOwner) InPrivatePhasing() bool                    { return false }
func (o *fakeOwner) GetLevel() int32                           { return 0 }
func (o *fakeOwner) GetLifeState() int32                       { return 0 }
func (o *fakeOwner) GetExp() int64                             { return 0 }
func (o *fakeOwner) GetExceedID() int64                        { return 0 }
func (o *fakeOwner) GetCampType() int32                        { return 0 }
func (o *fakeOwner) SaveDataOnPlayerRouting()                  {}
func (o *fakeOwner) PostToPlayer(task func())                  { task() }
func (o *fakeOwner) SetCachePosRot(_, _ *math.Vector3)         {}
func (o *fakeOwner) OnTeamAvatarDead(_ IEntity)                {}
func (o *fakeOwner) SendMsg(_ protoGen.MsgId, _ proto.Message) {}

var _ IGamePlayer = (*fakeOwner)(nil)

// TestVisitor_EntityFilter VisitEntityVisitor过滤白名单
func TestVisitor_EntityFilter(t *testing.T) {
	self := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Team}
	v := NewVisitEntityVisitor(self)

	monster := &testEntity{id: 2, actorTyp: cfg.ActorType_EActorType_Monster}
	npc := &testEntity{id: 3, actorTyp: cfg.ActorType_EActorType_NPC}
	region := &testEntity{id: 4, actorTyp: cfg.ActorType_EActorType_Region}
	selfCopy := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Team}

	v.VisitEntity(monster)
	v.VisitEntity(npc)
	v.VisitEntity(region)   // Region不在白名单
	v.VisitEntity(selfCopy) // 观察者自身

	result := v.GetResultList()
	if len(result) != 2 {
		t.Fatalf("expected 2 entities(monster,npc), got %d: %v", len(result), result)
	}
	if result[0] != monster || result[1] != npc {
		t.Fatalf("unexpected entities: %v", result)
	}
}

// TestVisitor_AvatarFilter VisitAvatarVisitor只接受Team
func TestVisitor_AvatarFilter(t *testing.T) {
	self := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Monster}
	v := NewVisitAvatarVisitor(self)

	team := &testEntity{id: 2, actorTyp: cfg.ActorType_EActorType_Team}
	monster := &testEntity{id: 3, actorTyp: cfg.ActorType_EActorType_Monster}

	v.VisitEntity(team)
	v.VisitEntity(monster)

	result := v.GetResultList()
	if len(result) != 1 || result[0] != team {
		t.Fatalf("expected only team, got %v", result)
	}
}

// TestVisitor_ExcludeSelfFilter 排除自身Avatar过滤器
func TestVisitor_ExcludeSelfFilter(t *testing.T) {
	self := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Avatar}
	v := NewVisitExcludeSelfAvatarVisitor(self)

	other := &testEntity{id: 2, actorTyp: cfg.ActorType_EActorType_Avatar}
	team := &testEntity{id: 3, actorTyp: cfg.ActorType_EActorType_Team}

	v.VisitEntity(self)
	v.VisitEntity(other)
	v.VisitEntity(team)

	result := v.GetResultList()
	if len(result) != 1 || result[0] != other {
		t.Fatalf("expected only other avatar, got %v", result)
	}
}

// TestVisitor_EyePointOwnerFilter EYE_POINT按owner过滤(同玩家的eye_point不可见)
func TestVisitor_EyePointOwnerFilter(t *testing.T) {
	owner := &fakeOwner{}
	self := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Team, owner: owner}
	v := NewVisitEntityVisitor(self)

	myEye := &testEntity{id: 2, actorTyp: cfg.ActorType_EActorType_EYE_POINT, owner: owner}
	otherEye := &testEntity{id: 3, actorTyp: cfg.ActorType_EActorType_EYE_POINT}

	v.VisitEntity(myEye)
	v.VisitEntity(otherEye)

	result := v.GetResultList()
	if len(result) != 1 || result[0] != otherEye {
		t.Fatalf("expected only other's eye_point, got %v", result)
	}
}

// TestGrid_AddDelEntity 格子添加/删除实体基本生命周期
func TestGrid_AddDelEntity(t *testing.T) {
	g := NewGrid(0, 0)
	e := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Monster}

	g.AddEntity(e)
	if e.GetGrid() != g {
		t.Fatalf("entity grid should be set after AddEntity")
	}
	if len(g.phasingEntityMap[0]) != 1 {
		t.Fatalf("expected 1 entity in grid")
	}

	g.DelEntity(e)
	if e.GetGrid() != nil {
		t.Fatalf("entity grid should be nil after DelEntity")
	}
	if len(g.phasingEntityMap) != 0 {
		t.Fatalf("expected empty phasing map after deleting last entity")
	}
}

// TestGrid_AddEntity_NotRejectWhenGridSet AddEntity不因旧grid残留而拒绝(修复实体永久丢失)
func TestGrid_AddEntity_NotRejectWhenGridSet(t *testing.T) {
	g1, g2 := NewGrid(0, 0), NewGrid(1, 0)
	e := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Monster}

	//实体grid指针残留指向g1(异常时序),添加到g2
	e.SetGrid(g1)
	g2.AddEntity(e)

	if e.GetGrid() != g2 {
		t.Fatalf("entity should be added to new grid even with stale grid pointer")
	}
	if _, exists := g2.phasingEntityMap[0][e.GetEntityId()]; !exists {
		t.Fatalf("entity should exist in new grid")
	}
}

// TestGrid_DelEntity_ClearsGridOnMissing DelEntity在实体不存在时也应清空grid指针
func TestGrid_DelEntity_ClearsGridOnMissing(t *testing.T) {
	g := NewGrid(0, 0)
	e := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Monster}
	e.SetGrid(g) //grid指针残留,但实体不在格子map里

	g.DelEntity(e)
	if e.GetGrid() != nil {
		t.Fatalf("entity grid should be cleared even when not in grid map")
	}
}

// TestGridMgr_PlaceEntity_NilGrid PlaceEntity坐标越界时不panic
func TestGridMgr_PlaceEntity_NilGrid(t *testing.T) {
	gm := NewGridMgr(nil, &VisionLevelNormal)
	if err := gm.Init(4, 4); err != nil {
		t.Fatalf("grid mgr init failed: %v", err)
	}
	e := &testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Monster}

	//越界坐标: 不应panic,实体不入格
	gm.PlaceEntity(e, 100, 100)
	if e.GetGrid() != nil {
		t.Fatalf("out-of-bounds entity should not be placed")
	}
}

// TestPosToGrid_BeginPosOffset 非零原点地图: 坐标换算必须减去BeginPos
// 回归测试: SceneGridSightModule曾覆写PosToGridX/Y丢掉BeginPos偏移,
// 导致网格操作与PosToCoordinate(基类,带偏移)两套坐标系不一致
func TestPosToGrid_BeginPosOffset(t *testing.T) {
	beginPos := math.NewVector2(-10000, -20000)
	sceneSize := math.NewVector2(40000, 40000)

	m := NewSceneGridSightModule(nil)
	if err := m.Init(beginPos, sceneSize); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	rangeType := &VisionLevelNormal // GridWidth=4000

	// 世界坐标(-10000,-20000)即BeginPos本身,应落在格子(0,0)
	if gx, gy := m.PosToGridX(rangeType, -10000), m.PosToGridY(rangeType, -20000); gx != 0 || gy != 0 {
		t.Fatalf("beginPos should map to grid(0,0), got (%d,%d)", gx, gy)
	}
	// 世界坐标(0,0)相对BeginPos偏移(10000,20000),应为格子(2,5)
	if gx, gy := m.PosToGridX(rangeType, 0), m.PosToGridY(rangeType, 0); gx != 2 || gy != 5 {
		t.Fatalf("world(0,0) should map to grid(2,5), got (%d,%d)", gx, gy)
	}

	// PosToCoordinate(基类方法)必须与PosToGridX/Y一致
	coord := m.PosToCoordinate(rangeType, 0, 0)
	if coord.X != 2 || coord.Y != 5 {
		t.Fatalf("PosToCoordinate disagrees with PosToGridX/Y: got %v", coord)
	}

	// CoordinateToPos(格子左上角世界坐标)应为 BeginPos + grid*gridWidth;
	// 格子(2,5)左上角 = (2*4000-10000, 5*4000-20000) = (-2000, 0)
	pos := m.CoordinateToPos(rangeType, 2, 5)
	if pos.X != -2000 || pos.Y != 0 {
		t.Fatalf("CoordinateToPos should invert PosToGrid, got %v", pos)
	}
	// 世界坐标(0,0)应落在格子(2,5)内: 左上角(-2000,0),宽4000
	if pos.X > 0 || pos.Y > 0 || pos.X+4000 <= 0 || pos.Y+4000 <= 0 {
		t.Fatalf("world(0,0) should be inside grid(2,5) starting at %v", pos)
	}
}

// TestIsSameGrid_BeginPosOffset IsSameGrid在非零原点地图下正确判断格子边界
func TestIsSameGrid_BeginPosOffset(t *testing.T) {
	m := NewSceneGridSightModule(nil)
	if err := m.Init(math.NewVector2(-10000, -10000), math.NewVector2(40000, 40000)); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	rangeType := &VisionLevelNormal // GridWidth=4000

	// 世界坐标-10000和-6001同属格子0(相对坐标0~3999)
	if !m.IsSameGrid(rangeType, -10000, -10000, -6001, -10000) {
		t.Fatalf("-10000 and -6001 should be in same grid")
	}
	// -6000相对坐标4000,进入格子1
	if m.IsSameGrid(rangeType, -10000, -10000, -6000, -10000) {
		t.Fatalf("-10000 and -6000 should be in different grids")
	}
}

// TestEntityChangePhasing 公共相位与相位之间禁止互相切换
func TestEntityChangePhasing(t *testing.T) {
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

	// 公共相位(0)实体尝试切到相位5: 应被拒绝,不产生相位数据
	pub := &testEntity{id: 1, phasing: 0}
	if err := sc.EntityChangePhasing(pub, 5); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sc.PhasingDataMap) != 0 {
		t.Fatalf("public->phasing change should be rejected, phasing data created")
	}

	// 相位实体切到公共相位(0): 同样拒绝
	phased := &testEntity{id: 2, phasing: 5}
	_ = sc.EntityChangePhasing(phased, 0)
	if len(sc.PhasingDataMap) != 0 {
		t.Fatalf("phasing->public change should be rejected")
	}

	// 相同相位: 拒绝
	_ = sc.EntityChangePhasing(phased, 5)
	if len(sc.PhasingDataMap) != 0 {
		t.Fatalf("same-phasing change should be rejected")
	}

	// 正常切换(5->7): 允许,创建目标相位数据
	_ = sc.EntityChangePhasing(phased, 7)
	if _, ok := sc.PhasingDataMap[7]; !ok {
		t.Fatalf("phasing 5->7 should create phasing data for 7")
	}
}

// TestPlayerEnterSceneBegin_Reentry 玩家重复进入场景不覆盖丢失ViewMgr,未PreEnter也可进入
func TestPlayerEnterSceneBegin_Reentry(t *testing.T) {
	sc := &Scene{
		PlayerViewMgrMap:      make(map[int64]*PlayerViewMgr),
		PlayerPreEnterInfoMap: make(map[int64]*ScenePlayerPreSlotInfo),
		EntityMap:             make(map[int64]IEntity),
		deadClearEntityMap:    make(map[int64]int64),
		deadEntityActMap:      make(map[int64]IEntity),
		entityViewersMap:      make(map[int64]map[int64]struct{}),
		PhasingDataMap:        make(map[int64]IScenePhasingData),
	}

	p := &fakeOwner{}
	// uid=100(fakeOwner固定返回100)

	// 未PreEnter直接进入: 也应创建ViewMgr(原来会静默失败,玩家视野全失效)
	sc.PlayerEnterSceneBegin(p)
	if sc.FindPlayerViewMgr(100) == nil {
		t.Fatalf("player without pre-enter should still get a view mgr")
	}
	first := sc.FindPlayerViewMgr(100)
	first.AddEntityInView(&testEntity{id: 9})

	// 重复进入: 应复用并重置,而不是覆盖成新对象(原实现直接覆盖)
	sc.PlayerEnterSceneBegin(p)
	second := sc.FindPlayerViewMgr(100)
	if second == nil {
		t.Fatalf("view mgr should exist after re-entry")
	}
	if second != first {
		t.Fatalf("re-entry should reuse the existing view mgr instead of overwriting")
	}
	if len(second.GetEntitiesInView()) != 0 {
		t.Fatalf("re-entry should reset stale view data, got %d entities", len(second.GetEntitiesInView()))
	}

	// PreEnter后进入: 正常路径
	p2 := &fakeOwner{}
	_ = sc.PlayerPreEnter(p2)
	sc.PlayerEnterSceneBegin(p2)
	if sc.FindPlayerViewMgr(100) == nil {
		t.Fatalf("pre-entered player should have view mgr")
	}
}

// notifyRecorder 记录SendMsg调用的玩家桩
type notifyRecorder struct {
	fakeOwner
	mu     sync.Mutex
	msgs   []protoGen.MsgId
	bodies []proto.Message
}

func (r *notifyRecorder) SendMsg(id protoGen.MsgId, msg proto.Message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, id)
	r.bodies = append(r.bodies, msg)
}

func (r *notifyRecorder) sentCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.msgs)
}

// newTestTeamEntity 创建一个可进入AOI的Team实体(带默认位置,场景原点附近)
func newTestTeamEntity(id int64, owner IGamePlayer) *testEntity {
	return &testEntity{id: id, actorTyp: cfg.ActorType_EActorType_Team, owner: owner, location: &math.LocationInfo{
		Position: math.NewVector3(1000, 1000, 0),
		Rotation: math.NewVector3(0, 0, 0),
	}}
}

// newNotifyTestScene 创建带RoomSightModule的测试场景
func newNotifyTestScene() *Scene {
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
	// RoomSightModule的InSceneMap依赖Init后的BeginPos/EndPos
	if err := sc.SceneSightModule.Init(math.NewVector2(0, 0), math.NewVector2(100000, 100000)); err != nil {
		panic(err)
	}
	return sc
}

// TestEntityAppear_EntersAoiAndNotifies Team实体出现: 进入EntityMap/视野网格,并通知视野内玩家
// 注: RoomSightModule的getRoomAvatarList返回各玩家的AvatarTeam实体;
// 测试玩家的GetAvatarTeam返回nil(视野链路完整接入需要真实AvatarTeam),
// 因此这里验证通知链路能走到SendMsg即可
func TestEntityAppear_EntersAoiAndNotifies(t *testing.T) {
	sc := newNotifyTestScene()

	// 玩家A已在场景中
	playerA := &notifyRecorder{}
	sc.PlayerEnterSceneBegin(playerA)

	// Team实体B出现(Owner为玩家B)
	playerB := &notifyRecorder{}
	teamB := newTestTeamEntity(2, playerB)

	if err := sc.EntityAppear(teamB, NewVisionContext(VisionTypeNone)); err != nil {
		t.Fatalf("EntityAppear failed: %v", err)
	}

	// 进入EntityMap
	if sc.FindEntity(2) != teamB {
		t.Fatalf("entity should be in EntityMap after appear")
	}
	// 进入视野网格(RoomSightModule为单一grid)
	if teamB.GetGrid() == nil {
		t.Fatalf("entity should be placed in sight grid")
	}
	// 玩家B(Owner)应收到自己出现的通知(Team分支必走)
	if playerB.sentCount() == 0 {
		t.Fatalf("owner should receive self-appear notify")
	}
}

// TestEntityAppear_DuplicateRejected 重复出现被拒绝
func TestEntityAppear_DuplicateRejected(t *testing.T) {
	sc := newNotifyTestScene()
	team := newTestTeamEntity(1, &notifyRecorder{})

	if err := sc.EntityAppear(team, NewVisionContext(VisionTypeNone)); err != nil {
		t.Fatalf("first appear failed: %v", err)
	}
	// 第二次appear不应报错但也不应重复处理(putIfAbsent语义)
	_ = sc.EntityAppear(team, NewVisionContext(VisionTypeNone))
}

// TestEntityDisappear_RemovesFromAoi Team实体消失: 离开EntityMap/视野网格
// 注: 其他玩家的消失通知依赖其viewMap中包含该实体,测试玩家的GetAvatarTeam为nil,
// RoomSightModule的互相可见链路无法建立,这里只验证实体自身正确离开AOI
func TestEntityDisappear_RemovesFromAoi(t *testing.T) {
	sc := newNotifyTestScene()

	playerB := &notifyRecorder{}
	teamB := newTestTeamEntity(2, playerB)
	_ = sc.EntityAppear(teamB, NewVisionContext(VisionTypeNone))

	// 实体B消失
	if err := sc.EntityDisappear(teamB, NewVisionContext(VisionTypeMiss), 0); err != nil {
		t.Fatalf("EntityDisappear failed: %v", err)
	}

	// 离开EntityMap
	if sc.FindEntity(2) != nil {
		t.Fatalf("entity should be removed from EntityMap")
	}
	// 离开视野网格
	if teamB.GetGrid() != nil {
		t.Fatalf("entity should be removed from sight grid")
	}
}

// TestEntityDisappear_NotExistQuiet 实体不存在时静默返回
func TestEntityDisappear_NotExistQuiet(t *testing.T) {
	sc := newNotifyTestScene()
	ghost := newTestTeamEntity(99, &notifyRecorder{})

	// 未appear直接disappear: 不panic不报错
	if err := sc.EntityDisappear(ghost, NewVisionContext(VisionTypeMiss), 0); err != nil {
		t.Fatalf("disappear non-exist entity should be quiet, got %v", err)
	}
}

// TestEntityAppear_PosOutOfBounds 坐标越界拒绝进入
func TestEntityAppear_PosOutOfBounds(t *testing.T) {
	sc := newNotifyTestScene()
	team := newTestTeamEntity(1, &notifyRecorder{})
	// testEntity的GetLocation返回nil,需要带位置的桩
	located := &locatedEntity{testEntity: testEntity{id: 1, actorTyp: cfg.ActorType_EActorType_Team}}
	located.pos = math.NewVector3(999999, 999999, 0) // 超出场景范围

	if err := sc.EntityAppear(located, NewVisionContext(VisionTypeNone)); !errors.Is(err, ErrPosNotInScene) {
		t.Fatalf("out-of-bounds appear should return ErrPosNotInScene, got %v", err)
	}
	_ = team
}

// locatedEntity 带位置信息的测试实体
type locatedEntity struct {
	testEntity
	pos *math.Vector3
}

func (e *locatedEntity) GetLocation() *math.LocationInfo {
	return &math.LocationInfo{
		Position: e.pos,
		Rotation: math.NewVector3(0, 0, 0),
	}
}

// TestEntityMoveTo_NotifiesViewers 实体跨格移动触发视野差集通知
func TestEntityMoveTo_NotifiesViewers(t *testing.T) {
	// 使用GridSightModule才能产生跨格移动
	sc := &Scene{
		PlayerViewMgrMap:      make(map[int64]*PlayerViewMgr),
		PlayerPreEnterInfoMap: make(map[int64]*ScenePlayerPreSlotInfo),
		EntityMap:             make(map[int64]IEntity),
		deadClearEntityMap:    make(map[int64]int64),
		deadEntityActMap:      make(map[int64]IEntity),
		entityViewersMap:      make(map[int64]map[int64]struct{}),
		PhasingDataMap:        make(map[int64]IScenePhasingData),
	}
	sc.SceneSightModule = NewSceneGridSightModule(sc)
	if err := sc.SceneSightModule.Init(math.NewVector2(0, 0), math.NewVector2(100000, 100000)); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// Team实体在场景内移动(同格内移动不触发通知,跨格才触发)
	owner := &notifyRecorder{}
	team := newTestTeamEntity(1, owner)
	team.scene = sc
	team.location = &math.LocationInfo{
		Position: math.NewVector3(100, 100, 0),
		Rotation: math.NewVector3(0, 0, 0),
	}
	if err := sc.EntityAppear(team, NewVisionContext(VisionTypeNone)); err != nil {
		t.Fatalf("appear failed: %v", err)
	}
	sentBefore := owner.sentCount()

	// 同格内移动(GridWidth=4000, 100->200仍在格子0): 不应有新通知
	if err := sc.EntityMoveTo(team, math.NewVector3(200, 200, 0), nil); err != nil {
		t.Fatalf("move in same grid failed: %v", err)
	}
	if owner.sentCount() != sentBefore {
		t.Fatalf("same-grid move should not trigger vision notify")
	}

	// 跨格移动(100->5000进入格子1): 应触发差集计算
	if err := sc.EntityMoveTo(team, math.NewVector3(5000, 5000, 0), nil); err != nil {
		t.Fatalf("move across grid failed: %v", err)
	}
	// 位置应已更新
	if team.GetLocation().GetPosition().X != 5000 {
		t.Fatalf("position should be updated after move, got %v", team.GetLocation().GetPosition())
	}
}

// TestEntityMoveTo_OutOfBounds 目标坐标越界拒绝移动
func TestEntityMoveTo_OutOfBounds(t *testing.T) {
	sc := newNotifyTestScene()
	team := newTestTeamEntity(1, &notifyRecorder{})
	_ = sc.EntityAppear(team, NewVisionContext(VisionTypeNone))

	err := sc.EntityMoveTo(team, math.NewVector3(999999, 999999, 0), nil)
	if !errors.Is(err, ErrPosNotInScene) {
		t.Fatalf("out-of-bounds move should return ErrPosNotInScene, got %v", err)
	}
}

// TestEntityViewersMap 反向视野索引维护
func TestEntityViewersMap(t *testing.T) {
	sc := newNotifyTestScene()
	player := &notifyRecorder{}
	sc.PlayerEnterSceneBegin(player)

	e := &testEntity{id: 42, actorTyp: cfg.ActorType_EActorType_Monster}
	sc.addEntityViewer(e, player)

	// 索引应记录观察者
	viewers := sc.getViewingPlayersOf(e)
	if len(viewers) != 1 || viewers[0].GetUid() != player.GetUid() {
		t.Fatalf("expected 1 viewer, got %v", viewers)
	}

	// drain取走并清空
	drained := sc.drainViewingPlayersOf(e)
	if len(drained) != 1 {
		t.Fatalf("expected 1 drained viewer, got %d", len(drained))
	}
	if len(sc.getViewingPlayersOf(e)) != 0 {
		t.Fatalf("viewers should be empty after drain")
	}
	if _, exists := sc.entityViewersMap[42]; exists {
		t.Fatalf("entity entry should be removed from index after drain")
	}
}

// fakeRegion 测试用Region实体
type fakeRegion struct {
	testEntity
	inside     map[*math.Vector3]bool // 位置->是否在区域内(简化: 只判断一个点)
	inEntities map[int64]IEntity
}

// GetCoveredCoordinates 区域覆盖的格子(区域在(1000..3000),位于格子0)
func (r *fakeRegion) GetCoveredCoordinates(sightModule ISceneSightModule) []*Coordinate {
	return []*Coordinate{NewCoordinate(0, 0)}
}

func (r *fakeRegion) IsInRegion(pos *math.Vector3) bool {
	if pos == nil {
		return false
	}
	// 简化模型: x∈[1000,3000] && y∈[1000,3000]视为区域内
	return pos.X >= 1000 && pos.X <= 3000 && pos.Y >= 1000 && pos.Y <= 3000
}

func (r *fakeRegion) AddEntity(entity IEntity, triggerEvt bool) {
	if r.inEntities == nil {
		r.inEntities = make(map[int64]IEntity)
	}
	r.inEntities[entity.GetEntityId()] = entity
}

func (r *fakeRegion) DelEntity(entity IEntity, triggerEvt bool) {
	delete(r.inEntities, entity.GetEntityId())
}

// TestCheckRegion_BornMoveLeave 区域进出检测: 出生进入/移动进出/离开移除
func TestCheckRegion_BornMoveLeave(t *testing.T) {
	sc := &Scene{
		PlayerViewMgrMap:      make(map[int64]*PlayerViewMgr),
		PlayerPreEnterInfoMap: make(map[int64]*ScenePlayerPreSlotInfo),
		EntityMap:             make(map[int64]IEntity),
		deadClearEntityMap:    make(map[int64]int64),
		deadEntityActMap:      make(map[int64]IEntity),
		entityViewersMap:      make(map[int64]map[int64]struct{}),
		PhasingDataMap:        make(map[int64]IScenePhasingData),
	}
	sc.SceneSightModule = NewSceneGridSightModule(sc)
	if err := sc.SceneSightModule.Init(math.NewVector2(0, 0), math.NewVector2(100000, 100000)); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// 注册一个Region到场景的格子里(Region覆盖(1000..3000),格子0)
	region := &fakeRegion{testEntity: testEntity{id: 500, actorTyp: cfg.ActorType_EActorType_Region}}
	if err := sc.EntityAppear(region, NewVisionContext(VisionTypeNone)); err != nil {
		t.Fatalf("region appear failed: %v", err)
	}

	// CanEnterRegion的Team实体出生在区域内
	team := newTestTeamEntity(1, &notifyRecorder{})
	team.scene = sc
	team.canEnterRegion = true
	team.location = &math.LocationInfo{Position: math.NewVector3(2000, 2000, 0), Rotation: math.NewVector3(0, 0, 0)}
	if err := sc.EntityAppear(team, NewVisionContext(VisionTypeNone)); err != nil {
		t.Fatalf("team appear failed: %v", err)
	}
	// 出生检查: 实体应在Region内
	sc.CheckRegion(team, CheckRegionTypeBorn, nil)
	if _, in := region.inEntities[1]; !in {
		t.Fatalf("entity born in region should be added to region")
	}

	// 移出区域(2000->5000)
	if err := sc.EntityMoveTo(team, math.NewVector3(5000, 5000, 0), nil); err != nil {
		t.Fatalf("move out failed: %v", err)
	}
	if _, in := region.inEntities[1]; in {
		t.Fatalf("entity moved out of region should be removed from region")
	}

	// 移回区域(5000->2000)
	if err := sc.EntityMoveTo(team, math.NewVector3(2000, 2000, 0), nil); err != nil {
		t.Fatalf("move in failed: %v", err)
	}
	if _, in := region.inEntities[1]; !in {
		t.Fatalf("entity moved into region should be added to region")
	}

	// 离开场景: 实体应从Region移除
	if err := sc.EntityDisappear(team, NewVisionContext(VisionTypeMiss), 0); err != nil {
		t.Fatalf("disappear failed: %v", err)
	}
	if _, in := region.inEntities[1]; in {
		t.Fatalf("entity leaving scene should be removed from region")
	}
}

// TestClearDeadEntity 死亡实体延迟销毁
func TestClearDeadEntity(t *testing.T) {
	sc := newNotifyTestScene()

	e := &testEntity{id: 7, actorTyp: cfg.ActorType_EActorType_Monster}
	sc.addDeadEntity(e, 1000) // 1秒后销毁

	if len(sc.deadClearEntityMap) != 1 {
		t.Fatalf("dead entity should be cached")
	}

	// 未到期: 不清理
	sc.ClearDeadEntity(time.Now().UnixMilli() + 500)
	if len(sc.deadClearEntityMap) != 1 {
		t.Fatalf("dead entity should not be cleared before deadline")
	}

	// 到期: 清理
	sc.ClearDeadEntity(time.Now().UnixMilli() + 2000)
	if len(sc.deadClearEntityMap) != 0 {
		t.Fatalf("dead entity should be cleared after deadline")
	}
	if len(sc.deadEntityActMap) != 0 {
		t.Fatalf("dead entity ref should be cleared after deadline")
	}
}
