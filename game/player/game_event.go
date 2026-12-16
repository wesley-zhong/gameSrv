package player

import (
	"gameSrv/game/gameevent"
	"gameSrv/game/modules"
	"gameSrv/pkg/event"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
)

func InitEvents() {
	event.InitEventDispatcher(1024)
	event.Dispatcher.Register(gameevent.LoginEventID, LoginEventHandler)
	event.Dispatcher.Register(gameevent.DisconnectEventID, DisconnectEventHandler)

	//注入modules包需要的回调,解决循环导入
	gameevent.SetOnlinePlayerForeach(foreachOnlinePlayer)
	gameevent.SetOnlinePlayerPostTo(func(gp scene.IGamePlayer, task func()) {
		gp.PostToPlayer(task)
	})
	modules.SetModuleGetter(func(gp scene.IGamePlayer, moduleId modules.ModuleTypeId) modules.IModule {
		gamePlayer, ok := gp.(*GamePlayer)
		if !ok {
			return nil
		}
		return gamePlayer.ModuleContainer.IModules[moduleId]
	})
}

// foreachOnlinePlayer 遍历所有在线玩家
func foreachOnlinePlayer(fn func(gp scene.IGamePlayer)) {
	RoleOnlineMgr.Range(func(pid int64, gp *GamePlayer) bool {
		fn(gp)
		return true
	})
}

// event handlers
func LoginEventHandler(event event.Event) {
	log.Infof("on login handler pid =%d eventid %d", event.Player().GetUid(), event.EventId())
}

func DisconnectEventHandler(event event.Event) {
	log.Infof("on disconnected handler pid =%d eventid %d", event.Player().GetUid(), event.EventId())
}
