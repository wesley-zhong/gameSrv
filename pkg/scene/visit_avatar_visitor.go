package scene

import (
	"gameSrv/cnfGen/cfg"
)

// VisitAvatarVisitor 头像访问者: 只关注玩家控制角色(Team),用于怪物等非玩家实体
type VisitAvatarVisitor struct {
	*Visitor
}

// NewVisitAvatarVisitor 创建新的头像访问者
func NewVisitAvatarVisitor(selfActor IEntity) *VisitAvatarVisitor {
	return &VisitAvatarVisitor{
		Visitor: NewVisitorWithFilter(selfActor, visitAvatarFilter),
	}
}

// GetType 获取访问者类型
func (v *VisitAvatarVisitor) GetType() VisitorType {
	return VisitorTypeAvatarVisitor
}

// visitAvatarFilter 只接受玩家控制角色
func visitAvatarFilter(_, actor IEntity) bool {
	return actor != nil && actor.GetActorType() == cfg.ActorType_EActorType_Team
}
