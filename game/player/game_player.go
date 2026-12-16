package player

import (
	"gameSrv/game/dal"
	"gameSrv/game/executor"
	"gameSrv/game/modules"
	"gameSrv/pkg/client"
	"gameSrv/pkg/event"
	"gameSrv/pkg/log"
	"gameSrv/pkg/math"
	"gameSrv/pkg/orm"
	"gameSrv/pkg/scene"
	"gameSrv/protoGen"

	"google.golang.org/protobuf/proto"
)

type GamePlayer struct {
	Id              int64
	Sid             int64
	ModuleContainer *modules.ModuleContainer
}

func NewGamePlayer(pid int64, sid int64) *GamePlayer {
	player := &GamePlayer{
		Id:              pid,
		Sid:             sid,
		ModuleContainer: modules.NewModuleContainer(pid),
	}
	registerPlayerModules(&modules.RoleModule{}, player, dal.RoleDAO)
	registerPlayerModules(&modules.ItemModule{}, player, dal.ItemDAO)
	registerPlayerModules(&modules.QuestModule{}, player, dal.QuestDAO)
	registerPlayerModules(&modules.WorldModule{}, player, dal.WorldDAO)
	registerPlayerModules(&modules.UnlockModule{}, player, dal.UnlockDAO)
	registerPlayerModules(&modules.PlayerActivityModule{}, player, dal.ActivityDAO)
	return player
}

func registerPlayerModules[DOType any](aresModule modules.IGameModule[DOType], gamePlayer *GamePlayer, dao *orm.MongodbDAO[DOType]) {
	modules.RegisterNewModule(aresModule, gamePlayer, dao, func(module modules.IModule) {
		gamePlayer.ModuleContainer.IModules[module.ModuleId()] = module
	})
}

func (gp *GamePlayer) LoadDataFromDB() error {
	return gp.ModuleContainer.InitModules()
}

// PostToPlayer 满足scene.IGamePlayer接口，外部（活动ticker等）通过它把任务投递到玩家串行化worker
func (gp *GamePlayer) PostToPlayer(task func()) {
	gp.SubmitToPlayerExecutor(task)
}

// SubmitToPlayerExecutor 把任务投递到该玩家所属的串行化worker（与网络消息同一executor），
// 保证同一玩家的所有逻辑与存盘在同一goroutine上串行执行
func (gp *GamePlayer) SubmitToPlayerExecutor(task func()) {
	if executor.AsyncNetMsgExecutor == nil {
		task()
		return
	}
	if err := executor.AsyncNetMsgExecutor.SubmitTask(playerExecutorHash(gp.Id), task); err != nil {
		log.Errorf("submit to player executor failed: pid=%d err=%v", gp.Id, err)
	}
}

// playerExecutorHash 与network层callPlayerMsgHashCode保持一致，确保同玩家路由到同一worker
func playerExecutorHash(pid int64) int64 {
	return pid
}

// SaveDataOnPlayerRouting 在玩家串行化worker上保存脏数据
func (gp *GamePlayer) SaveDataOnPlayerRouting() {
	gp.SubmitToPlayerExecutor(func() {
		gp.ModuleContainer.AsynSaveDirtyDataToDB()
	})
}

func (gp *GamePlayer) OnLogin() {
	for _, module := range gp.ModuleContainer.IModules {
		module.OnLogin()
	}
}

func (gp *GamePlayer) OnDisconnect() {
	for _, module := range gp.ModuleContainer.IModules {
		module.OnDisconnect()
	}
}

func (gp *GamePlayer) DispatchEvent(ev event.Event) {
	event.Dispatcher.Dispatch(ev)
}
func GetModule[T any](gp scene.IGamePlayer, moduleId modules.ModuleTypeId) *T {
	gamePlayer := gp.(*GamePlayer)
	module := gamePlayer.ModuleContainer.IModules[moduleId]
	if module == nil {
		return nil
	}

	if target, ok := any(module).(*T); ok {
		return target
	}

	return nil
}

func (gp *GamePlayer) SendMsg(msgId protoGen.MsgId, msg proto.Message) {
	client.SendToGateway(gp.Id, msgId, msg)
}
func (gp *GamePlayer) GetUid() int64 {
	return gp.Id
}

func (gp *GamePlayer) GetAvatarTeam() scene.IEntity {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) GetCurAvatarConfId() int64 {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) InPrivatePhasing() bool {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) GetLevel() int32 {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) GetLifeState() int32 {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) GetExp() int64 {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) GetExceedID() int64 {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) GetCampType() int32 {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) SetCachePosRot(pos, rot *math.Vector3) {
	//TODO implement me
	panic("implement me")
}

func (gp *GamePlayer) OnTeamAvatarDead(actor scene.IEntity) {
	//TODO implement me
	panic("implement me")
}
