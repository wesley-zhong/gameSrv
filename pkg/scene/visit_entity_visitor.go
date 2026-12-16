package scene

// VisitEntityVisitor 实体访问者
// 查找附近的entity
// selfEntity一般是avatar，用于avatar在场景中移动（包括加入，离开场景）
type VisitEntityVisitor struct {
	*Visitor
}

// NewVisitEntityVisitor 创建新的实体访问者
func NewVisitEntityVisitor(selfActor IEntity) *VisitEntityVisitor {
	return &VisitEntityVisitor{
		Visitor: NewVisitor(selfActor),
	}
}

// GetType 获取访问者类型
func (v *VisitEntityVisitor) GetType() VisitorType {
	return VisitorTypeEntityVisitor
}
