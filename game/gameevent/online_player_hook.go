package gameevent

import "gameSrv/pkg/scene"

// onlinePlayerForeach 由player包注入的在线玩家遍历函数,解决modules->player循环导入
var onlinePlayerForeach func(fn func(gp scene.IGamePlayer))

// SetOnlinePlayerForeach 注入在线玩家遍历函数
func SetOnlinePlayerForeach(fn func(fn2 func(gp scene.IGamePlayer))) {
	onlinePlayerForeach = fn
}

// ForeachOnlinePlayer 遍历所有在线玩家
func ForeachOnlinePlayer(fn func(gp scene.IGamePlayer)) {
	if onlinePlayerForeach == nil {
		return
	}
	onlinePlayerForeach(fn)
}
