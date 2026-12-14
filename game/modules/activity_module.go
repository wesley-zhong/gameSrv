package modules

// PlayerActivityDO 玩家活动数据
type PlayerActivityDO struct {
	Id          int64                     `bson:"_id"`
	ActivityMap map[int32]*ActivityDataDO `bson:"activityMap"`
}

// Init 初始化
func (playerActivityDO *PlayerActivityDO) Init(uid int64) {
	playerActivityDO.Id = uid
}

// ActivityDataDO 单个活动数据
type ActivityDataDO struct {
	ActivityId   int32 `bson:"aid"`
	ActivityType int32 `bson:"type"`
	Reissued     bool  `bson:"reissued"`
	//ReceiveTime 活动接取时间
	ReceiveTime int64 `bson:"rt"`
	//InvalidTime 活动失效时间,失效30天后的活动,从列表移除
	InvalidTime int64 `bson:"it"`
	//Data 不同活动类型的详细数据,proto序列化格式
	Data []byte `bson:"data"`
}

// PlayerActivityModule 玩家活动模块,只负责存储玩家活动数据,
// 活动逻辑统一由active.PlayerActivityService实现,避免modules->active循环导入
type PlayerActivityModule struct {
	GameModule[PlayerActivityDO]
	//activityMap 活动列表<activityId, active.IActivity>
	activityMap map[int32]any
	//activityTypeMap 活动列表<activityType, []active.IActivity>
	activityTypeMap map[int32][]any
	//inited 是否已初始化db数据
	inited bool
}

func (activityModule *PlayerActivityModule) ModuleId() ModuleTypeId {
	return ACTIVITY_MODULE
}

func (activityModule *PlayerActivityModule) OnDataLoaded() error {
	return nil
}

// OnLogin 登录,只创建数据对象,活动登录逻辑在active.PlayerActivityService.playerLogin
func (activityModule *PlayerActivityModule) OnLogin() {
	activityModule.InitData()
}

// InitData 初始化数据对象
func (activityModule *PlayerActivityModule) InitData() {
	if activityModule.DataDO == nil {
		activityModule.DataDO = &PlayerActivityDO{
			ActivityMap: make(map[int32]*ActivityDataDO),
		}
		activityModule.DataDO.Init(activityModule.Uid())
	}
}

// InitActivityMap 初始化运行时活动map,并标记db数据已初始化
func (activityModule *PlayerActivityModule) InitActivityMap() {
	activityModule.activityMap = make(map[int32]any)
	activityModule.activityTypeMap = make(map[int32][]any)
	activityModule.inited = true
}

// IsInited 是否已初始化db数据
func (activityModule *PlayerActivityModule) IsInited() bool {
	return activityModule.inited
}

// AddActivity 添加活动
func (activityModule *PlayerActivityModule) AddActivity(activityId int32, activityType int32, activity any) {
	activityModule.activityMap[activityId] = activity
	activityModule.activityTypeMap[activityType] = append(activityModule.activityTypeMap[activityType], activity)
}

// GetActivity 根据活动id查找活动
func (activityModule *PlayerActivityModule) GetActivity(activityId int32) any {
	return activityModule.activityMap[activityId]
}

// FindActivityByType 根据活动类型查找活动
func (activityModule *PlayerActivityModule) FindActivityByType(activityType int32) []any {
	return activityModule.activityTypeMap[activityType]
}

// ForeachActivity 遍历所有活动
func (activityModule *PlayerActivityModule) ForeachActivity(fn func(activityId int32, activity any)) {
	for activityId, activity := range activityModule.activityMap {
		fn(activityId, activity)
	}
}
