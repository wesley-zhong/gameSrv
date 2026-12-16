package scene

// VisitExcludeSelfAvatarVisitor 排除自身头像访问者
type VisitExcludeSelfAvatarVisitor struct {
	*Visitor
}

// NewVisitExcludeSelfAvatarVisitor 创建新的排除自身头像访问者
func NewVisitExcludeSelfAvatarVisitor(selfActor IEntity) *VisitExcludeSelfAvatarVisitor {
	return &VisitExcludeSelfAvatarVisitor{
		Visitor: NewVisitor(selfActor),
	}
}

// GetType 获取访问者类型
func (v *VisitExcludeSelfAvatarVisitor) GetType() VisitorType {
	return VisitorTypeExcludeSelfAvatarVisitor
}
