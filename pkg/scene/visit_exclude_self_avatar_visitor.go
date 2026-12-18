package scene

import (
	"gameSrv/cnfGen/cfg"
)

// VisitExcludeSelfAvatarVisitor 排除自身头像访问者
type VisitExcludeSelfAvatarVisitor struct {
	*Visitor
}

// NewVisitExcludeSelfAvatarVisitor 创建新的排除自身头像访问者
func NewVisitExcludeSelfAvatarVisitor(selfActor IEntity) *VisitExcludeSelfAvatarVisitor {
	return &VisitExcludeSelfAvatarVisitor{
		Visitor: NewVisitorWithFilter(selfActor, visitExcludeSelfAvatarFilter),
	}
}

// GetType 获取访问者类型
func (v *VisitExcludeSelfAvatarVisitor) GetType() VisitorType {
	return VisitorTypeExcludeSelfAvatarVisitor
}

// visitExcludeSelfAvatarFilter 只接受Avatar且排除观察者自身
func visitExcludeSelfAvatarFilter(self, actor IEntity) bool {
	return actor != nil &&
		actor.GetActorType() == cfg.ActorType_EActorType_Avatar &&
		self != nil &&
		!sameEntity(self, actor)
}
