package player

import (
	"gameSrv/game/gameevent"
	"gameSrv/pkg/client"
	"gameSrv/pkg/log"
	"gameSrv/protoGen"
)

// this may be run  on io thread
func OnPlayerLogin(pid int64, sid int64) *GamePlayer {
	existPlayer := RoleOnlineMgr.GetPlayerById(pid)
	if existPlayer != nil && existPlayer.Sid == sid {
		return existPlayer
	}

	//another session is online with a different sid: flush its dirty data before replacing it
	if existPlayer != nil {
		existPlayer.ModuleContainer.AsynSaveDirtyDataToDB()
	}

	newPlayer := NewGamePlayer(pid, sid)
	err := newPlayer.LoadDataFromDB()
	if err != nil {
		log.Infof("pid = %d, sid = %d login failed", pid, sid)
		return nil
	}
	RoleOnlineMgr.AddPlayer(newPlayer)
	OnPlayerLoginLogic(newPlayer)
	log.Infof("pid = %d, sid = %d login success  now count =%d", pid, sid, RoleOnlineMgr.Size())
	return newPlayer
}

// this may be run logic thread
func OnPlayerLoginLogic(player *GamePlayer) {
	player.OnLogin()
	player.DispatchEvent(gameevent.NewEvent[gameevent.GameEvent](player, gameevent.LoginEventID))
	player.SaveDataOnPlayerRouting()
}

// SaveAllDirtyData 同步保存所有在线玩家的脏数据(停机时调用)
func SaveAllDirtyData() {
	saved := 0
	RoleOnlineMgr.Range(func(pid int64, gp *GamePlayer) bool {
		if gp.ModuleContainer.HasDirtyData() {
			gp.ModuleContainer.AsynSaveDirtyDataToDB()
			saved++
		}
		return true
	})
	log.Infof("SaveAllDirtyData finished, online=%d saved=%d", RoleOnlineMgr.Size(), saved)
}

func OnPlayerDisconnected(pid int64, sid int64) {
	existPlayer := RoleOnlineMgr.GetPlayerById(pid)

	if existPlayer == nil {
		log.Infof(" pid = %d, sid = %d not found", pid, sid)
		return
	}

	//stale disconnect from a previous session must not kick the new session
	if existPlayer.Sid != sid {
		log.Infof(" pid = %d, now sid = %d disconnected sid =%d  do not process", pid, existPlayer.Sid, sid)
		return
	}

	if RoleOnlineMgr.RemoveIfSame(pid, sid) == nil {
		//another session replaced this player between the checks
		log.Infof(" pid = %d, sid = %d already replaced, do not process", pid, sid)
		return
	}

	//flush dirty data before the player leaves memory
	existPlayer.ModuleContainer.AsynSaveDirtyDataToDB()

	existPlayer.DispatchEvent(gameevent.NewEvent[gameevent.GameEvent](existPlayer, gameevent.DisconnectEventID))
	existPlayer.OnDisconnect()
	playerDisconnectRequest := &protoGen.InnerPlayerDisconnectRequest{
		Sid:    sid,
		RoleId: pid,
	}
	log.Infof("pid = %d, sid = %d disconnected now count =%d", pid, sid, RoleOnlineMgr.Size())
	client.SendMsgToRouterServer(pid, protoGen.InnerProtoCode_INNER_PLAYER_DISCONNECT_REQ, playerDisconnectRequest)
}
