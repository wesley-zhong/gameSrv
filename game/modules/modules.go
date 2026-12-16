package modules

import (
	"gameSrv/game/gametimer"
	"gameSrv/pkg/log"
	"gameSrv/pkg/orm"
	"gameSrv/pkg/scene"
)

type ModuleTypeId int32

const (
	ROLE_MODULE     ModuleTypeId = 0
	ITEM_MODULE     ModuleTypeId = 1
	QUEST_MODULE    ModuleTypeId = 2
	WORLD_MODULE    ModuleTypeId = 3
	UNLOCK_MODULE   ModuleTypeId = 4
	ACTIVITY_MODULE ModuleTypeId = 5
	MAX_MODULE      ModuleTypeId = 6
)

type IModule interface {
	ModuleId() ModuleTypeId
	InitFromDB() error
	Destroy()
	IsDirty() bool
	AsyncSaveToDB() error
	OnDataLoaded() error
	OnLogin()
	OnDisconnect()
}

type IGameModule[DOType any] interface {
	IModule
	SetDAO(dao *orm.MongodbDAO[DOType])
	Uid() int64
	SetGamePlayer(gp scene.IGamePlayer)
}

// IModuleDAO 模块数据访问接口,由orm.MongodbDAO实现;抽象为接口便于单元测试替换
type IModuleDAO[DOType any] interface {
	FindOneById(id int64) (*DOType, error)
	Save(id int64, obj *DOType) error
	// ---- 批量写接口: 攒批后一次BulkWrite,详见orm.MongodbDAO ----
	AsyncBulkUpsert(hashCode int64, id int64, obj *DOType) error
	AsyncUpsertFields(hashCode int64, id int64, lastVer int64, fields map[string]any) error
	AsyncDelete(hashCode int64, id int64) error
	AsyncInsertIntoField(hashCode int64, id int64, fieldName string, objs []any) error
	AsyncRemoveFromField(hashCode int64, id int64, fieldName, subFieldName string, objs []any) error
	AsyncExecuteEvent(hashCode int64, task func()) error
}

// GameModule =================================  GameModule implement===========================
type GameModule[DOType any] struct {
	GamePlayer scene.IGamePlayer
	Dao        IModuleDAO[DOType]
	DataDO     *DOType
	isDirty    bool
}

func (gm *GameModule[DOType]) InitFromDB() error {
	moduleDO, err := gm.Dao.FindOneById(gm.GetPid())
	if err != nil {
		return err
	}
	gm.DataDO = moduleDO
	return nil
}

func (gm *GameModule[DOType]) SetDAO(dao *orm.MongodbDAO[DOType]) {
	gm.Dao = dao
}

func (gm *GameModule[DOType]) ToDO() *DOType {
	return gm.DataDO
}

func (gm *GameModule[DOType]) MarkDirty() {
	gm.isDirty = true
	gametimer.AddTask(1, 180000, func() {
		gm.GamePlayer.SaveDataOnPlayerRouting()
	})
}

func (gm *GameModule[DOType]) IsDirty() bool {
	return gm.isDirty
}

func (gm *GameModule[DOType]) Destroy() {
}

func (gm *GameModule[DOType]) AsyncSaveToDB() error {
	err := gm.Dao.AsyncBulkUpsert(gm.GetPid(), gm.GetPid(), gm.ToDO())
	if err != nil {
		log.Errorf("SaveToDB failed, pid=%d err=%v", gm.GetPid(), err)
		return err
	}
	//只在保存成功后清除脏标记,保存失败时保留以便下次重试
	gm.isDirty = false
	return nil
}
func (gm *GameModule[DOType]) GetPid() int64 {
	return gm.GamePlayer.GetUid()
}

func (gm *GameModule[DOType]) OnLogin() {
	log.Infof("game module %d login", gm.GetPid())
}
func (gm *GameModule[DOType]) OnDisconnect() {
	log.Infof("game module %d disconnect", gm.GetPid())
}

func (gm *GameModule[DOType]) SetGamePlayer(gp scene.IGamePlayer) {
	gm.GamePlayer = gp
}

func (gm *GameModule[DOType]) Uid() int64 {
	return gm.GamePlayer.GetUid()
}

// ModuleContainer ==========================
type ModuleContainer struct {
	Pid      int64
	IModules []IModule
}

func NewModuleContainer(pid int64) *ModuleContainer {
	moduleContainer := &ModuleContainer{
		Pid:      pid,
		IModules: make([]IModule, MAX_MODULE),
	}
	return moduleContainer
}

func RegisterNewModule[DOType any](aresModule IGameModule[DOType], gamePlayer scene.IGamePlayer, dao *orm.MongodbDAO[DOType], onCreated func(module IModule)) {
	// 必须先转为 any，再断言为接口
	if am, ok := any(aresModule).(IGameModule[DOType]); ok {
		am.SetDAO(dao)
		am.SetGamePlayer(gamePlayer)
		onCreated(am)
	}
}

func (mc *ModuleContainer) InitModules() error {
	for _, module := range mc.IModules {
		if module == nil {
			continue
		}
		if err := module.InitFromDB(); err != nil {
			return err
		}
	}
	// only for just now it maybe called on another thread
	for _, module := range mc.IModules {
		if module == nil {
			continue
		}
		if err := module.OnDataLoaded(); err != nil {
			return err
		}
	}
	return nil
}

func (mc *ModuleContainer) Destroy() {
	for _, module := range mc.IModules {
		if module != nil {
			module.Destroy()
		}
	}
}

func (mc *ModuleContainer) AsynSaveDirtyDataToDB() {
	for _, module := range mc.IModules {
		if module != nil && module.IsDirty() {
			if err := module.AsyncSaveToDB(); err != nil {
				log.Errorf("SaveDirtyDataToDB failed, pid=%d err=%v", mc.Pid, err)
			}
		}
	}
}

// HasDirtyData 是否有未落库的脏数据
func (mc *ModuleContainer) HasDirtyData() bool {
	for _, module := range mc.IModules {
		if module != nil && module.IsDirty() {
			return true
		}
	}
	return false
}
