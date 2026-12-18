package scene

// VisitorType 访问者类型
type VisitorType int32

const (
	VisitorTypeNoneVisitor              VisitorType = iota // 无访问者
	VisitorTypeEntityVisitor                               // 观察所有实体 用于玩家视野
	VisitorTypeAvatarVisitor                               // 只观察avatar 用于怪物身上
	VisitorTypeExcludeSelfAvatarVisitor                    // 排除自身avatar访问者
)

// IVisitor 访问者（Visitor设计模式）
type IVisitor interface {
	GetSelfEntity() IEntity
	GetType() VisitorType
	VisitEntity(actor IEntity)
	GetResultList() []IEntity
}

// Visitor 访问者基类: Go没有虚方法,子类的过滤逻辑通过filter函数字段注入
type Visitor struct {
	selfActor  IEntity   // 发起访问的实体，获取其周边相关的entity
	resultList []IEntity // 访问结果列表

	//filter 子类注入的过滤函数,决定一个实体是否计入结果(对应Java侧子类覆写的canAddEntity)
	filter func(self IEntity, actor IEntity) bool
}

// VisitorResultListInitSize 访问结果列表初始大小
const VisitorResultListInitSize = 10

// NewVisitor 创建基础访问者(接受所有实体)
func NewVisitor(selfActor IEntity) *Visitor {
	return &Visitor{
		selfActor:  selfActor,
		resultList: make([]IEntity, 0, VisitorResultListInitSize),
		filter:     acceptAllFilter,
	}
}

// NewVisitorWithFilter 创建带自定义过滤器的访问者
func NewVisitorWithFilter(selfActor IEntity, filter func(self, actor IEntity) bool) *Visitor {
	return &Visitor{
		selfActor:  selfActor,
		resultList: make([]IEntity, 0, VisitorResultListInitSize),
		filter:     filter,
	}
}

// GetSelfEntity 获取自身实体
func (v *Visitor) GetSelfEntity() IEntity {
	return v.selfActor
}

// GetType 获取访问者类型（由子类覆写;基类返回None）
func (v *Visitor) GetType() VisitorType {
	return VisitorTypeNoneVisitor
}

// VisitEntity 访问一个实体: 过滤通过的加入结果列表
func (v *Visitor) VisitEntity(actor IEntity) {
	if v.filter(v.selfActor, actor) {
		v.resultList = append(v.resultList, actor)
	}
}

// GetResultList 获取结果实体列表
func (v *Visitor) GetResultList() []IEntity {
	return v.resultList
}

// acceptAllFilter 基类默认过滤器: 接受所有实体
func acceptAllFilter(_, _ IEntity) bool {
	return true
}
