package scene

// VisitAvatarVisitor 头像访问者
type VisitAvatarVisitor struct {
	*Visitor
}

// NewVisitAvatarVisitor 创建新的头像访问者
func NewVisitAvatarVisitor(selfActor IEntity) *VisitAvatarVisitor {
	return &VisitAvatarVisitor{
		Visitor: NewVisitor(selfActor),
	}
}

// GetType 获取访问者类型
func (v *VisitAvatarVisitor) GetType() VisitorType {
	return VisitorTypeAvatarVisitor
}
