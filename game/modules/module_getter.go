package modules

import "gameSrv/pkg/scene"

// moduleGetter 由player包注入的模块获取函数,解决modules->player循环导入
var moduleGetter func(gp scene.IGamePlayer, moduleId ModuleTypeId) any

// SetModuleGetter 注入模块获取函数
func SetModuleGetter(getter func(gp scene.IGamePlayer, moduleId ModuleTypeId) any) {
	moduleGetter = getter
}

// GetModule 从玩家获取指定模块,player.GetModule的包外版本,供active等包使用
func GetModule[T any](gp scene.IGamePlayer, moduleId ModuleTypeId) *T {
	if moduleGetter == nil {
		return nil
	}
	module := moduleGetter(gp, moduleId)
	if module == nil {
		return nil
	}
	if target, ok := module.(*T); ok {
		return target
	}
	return nil
}
