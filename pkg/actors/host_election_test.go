package actors

import (
	"testing"

	"gameSrv/pkg/math"
	"gameSrv/pkg/scene"
	"gameSrv/protoGen"

	"google.golang.org/protobuf/proto"
)

// hostTestPlayer 测试用玩家桩,可指定uid
type hostTestPlayer struct {
	uid int64
}

func (p *hostTestPlayer) GetUid() int64                          { return p.uid }
func (p *hostTestPlayer) GetAvatarTeam() scene.IEntity          { return nil }
func (p *hostTestPlayer) GetCurAvatarConfId() int64              { return 0 }
func (p *hostTestPlayer) InPrivatePhasing() bool                 { return false }
func (p *hostTestPlayer) GetLevel() int32                        { return 0 }
func (p *hostTestPlayer) GetLifeState() int32                    { return 0 }
func (p *hostTestPlayer) GetExp() int64                          { return 0 }
func (p *hostTestPlayer) GetExceedID() int64                     { return 0 }
func (p *hostTestPlayer) GetCampType() int32                     { return 0 }
func (p *hostTestPlayer) SaveDataOnPlayerRouting()               {}
func (p *hostTestPlayer) PostToPlayer(task func())               { task() }
func (p *hostTestPlayer) SetCachePosRot(_, _ *math.Vector3)      {}
func (p *hostTestPlayer) OnTeamAvatarDead(_ scene.IEntity)       {}
func (p *hostTestPlayer) SendMsg(_ protoGen.MsgId, _ proto.Message) {}

var _ scene.IGamePlayer = (*hostTestPlayer)(nil)

// TestHostElection 实体host选举: 第一个观察者成为host,host离开时交接给下一个观察者,无观察者置nil
func TestHostElection(t *testing.T) {
	sc := scene.NewTestScene()

	playerA := &hostTestPlayer{uid: 100}
	playerB := &hostTestPlayer{uid: 200}

	sc.PlayerEnterSceneBegin(playerA)
	sc.PlayerEnterSceneBegin(playerB)

	// 使用真实Entity(host逻辑在Entity.OnEnter/OnExitPlayerView里)
	e := &Entity{}
	e.EntityID = 9
	e.Scene = sc

	// playerA先看见: 成为host
	sc.AddEntityViewerForTest(e, playerA)
	e.OnEnterPlayerView(playerA)
	if e.Host != scene.IGamePlayer(playerA) {
		t.Fatalf("first viewer should become host")
	}

	// playerB后看见: host不变
	sc.AddEntityViewerForTest(e, playerB)
	e.OnEnterPlayerView(playerB)
	if e.Host != scene.IGamePlayer(playerA) {
		t.Fatalf("host should stay with first viewer")
	}

	// playerA离开视野: host交接给playerB
	sc.RemoveEntityViewerForTest(e, playerA)
	e.OnExitPlayerView(playerA)
	if e.Host != scene.IGamePlayer(playerB) {
		t.Fatalf("host should hand off to next viewer, got %v", e.Host)
	}

	// playerB也离开: host置nil
	sc.RemoveEntityViewerForTest(e, playerB)
	e.OnExitPlayerView(playerB)
	if e.Host != nil {
		t.Fatalf("host should be nil when no viewers left, got %v", e.Host)
	}
}
