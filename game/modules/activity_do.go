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
