package scene

import (
	"gameSrv/pkg/math"
	"gameSrv/protoGen"

	"google.golang.org/protobuf/proto"
)

// IGamePlayer 玩家接口
type IGamePlayer interface {
	GetUid() int64
	GetAvatarTeam() IEntity
	GetCurAvatarConfId() int64
	InPrivatePhasing() bool

	GetLevel() int32
	GetLifeState() int32

	GetExp() int64
	GetExceedID() int64
	GetCampType() int32

	// SaveDataOnPlayerRouting 在玩家串行化worker上保存脏数据
	SaveDataOnPlayerRouting()
	// PostToPlayer 把任务投递到玩家的串行化执行域（与消息处理、存盘同域）
	PostToPlayer(task func())
	// SetCachePosRot 位置设置
	SetCachePosRot(pos, rot *math.Vector3)

	// OnTeamAvatarDead 事件处理
	OnTeamAvatarDead(actor IEntity)

	SendMsg(msgId protoGen.MsgId, msg proto.Message)
}
