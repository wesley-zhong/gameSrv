package scene

// 编译期接口断言: 确保两个sight module都完整实现ISceneSightModule
var (
	_ ISceneSightModule = (*SceneGridSightModule)(nil)
	_ ISceneSightModule = (*SceneRoomSightModule)(nil)
	_ IVisitor          = (*VisitEntityVisitor)(nil)
	_ IVisitor          = (*VisitAvatarVisitor)(nil)
	_ IVisitor          = (*VisitExcludeSelfAvatarVisitor)(nil)
)
