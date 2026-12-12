package gameevent

import (
	"gameSrv/pkg/event"
	"gameSrv/pkg/scene"
)

const (
	LoginEventID           event.GameEventID = 1
	LogoutEventID          event.GameEventID = 2
	DisconnectEventID      event.GameEventID = 3
	QuestStepFinishEventID event.GameEventID = 4
	MainQuestFinishEventID event.GameEventID = 5
	GetAvatarEventID       event.GameEventID = 6
	RoleLvlUpdateEventId   event.GameEventID = 7
	ObtainItemEventID      event.GameEventID = 8
	KillMonsterEventID     event.GameEventID = 9
	QuestInitEventID       event.GameEventID = 10

	ActivityStartEventID        event.GameEventID = 11
	ActivityEndEventID          event.GameEventID = 12
	PlayerNextDayEventID        event.GameEventID = 13
	PlayerOnlineNextDayEventID  event.GameEventID = 14
	PlayerUnlockFunctionEventID event.GameEventID = 15
	PlayerEnterSceneEventID     event.GameEventID = 16
	PlayerFinishQuestEventID    event.GameEventID = 17
)

type GameEvent struct {
	eventId event.GameEventID
	player  scene.IGamePlayer
}

func (ge *GameEvent) Init(gm scene.IGamePlayer, eid event.GameEventID) {
	ge.player = gm
	ge.eventId = eid
}

func (ge *GameEvent) EventId() event.GameEventID {
	return ge.eventId
}

func (ge *GameEvent) Player() scene.IGamePlayer {
	return ge.player
}

func NewEvent[T any, PT interface {
	*T
	event.Event
}](gp scene.IGamePlayer, evId event.GameEventID) PT {
	ev := PT(new(T))  // 分配内存并转为接口类型
	ev.Init(gp, evId) // 初始化基础字段
	return ev
}

type MainQuestFinishEvent struct {
	GameEvent
	MainQuestId int64
}

type QuestStepFinishEvent struct {
	GameEvent
	StepQuestId int64
}

type GetAvatarEvent struct {
	GameEvent
	AvatarCnfId int64
}

type RoleLvlUpEvent struct {
	GameEvent
	CurLvl int32
}

type KillMonsterEvent struct {
	GameEvent
	MonsterId int64
}

type ObtainItemEvent struct {
	GameEvent
	ItemId int64
	CnfId  int32
	Num    int32
}

type ActivityStartEvent struct {
	GameEvent
	NewAvailableMap map[int32]interface{}
}

type ActivityEndEvent struct {
	GameEvent
	ExpireMap map[int32]interface{}
}

type PlayerEnterSceneEvent struct {
	GameEvent
	SceneId int32
}

type PlayerUnlockFunctionEvent struct {
	GameEvent
	Function []int32
}

type PlayerFinishQuestEvent struct {
	GameEvent
	QuestId int64
}

type PlayerNextDayEvent struct {
	GameEvent
	IsLogin    bool
	OfflineDay int32
}

type PlayerOnlineNextDayEvent struct {
	GameEvent
}

// NewActivityStartEvent 活动开启事件
func NewActivityStartEvent(gp scene.IGamePlayer, newAvailableMap map[int32]interface{}) *ActivityStartEvent {
	ev := &ActivityStartEvent{NewAvailableMap: newAvailableMap}
	ev.Init(gp, ActivityStartEventID)
	return ev
}

// NewActivityEndEvent 活动结束事件
func NewActivityEndEvent(gp scene.IGamePlayer, expireMap map[int32]interface{}) *ActivityEndEvent {
	ev := &ActivityEndEvent{ExpireMap: expireMap}
	ev.Init(gp, ActivityEndEventID)
	return ev
}

// NewPlayerEnterSceneEvent 玩家进入场景事件
func NewPlayerEnterSceneEvent(gp scene.IGamePlayer, sceneId int32) *PlayerEnterSceneEvent {
	ev := &PlayerEnterSceneEvent{SceneId: sceneId}
	ev.Init(gp, PlayerEnterSceneEventID)
	return ev
}

// NewPlayerUnlockFunctionEvent 玩家解锁功能事件
func NewPlayerUnlockFunctionEvent(gp scene.IGamePlayer, function []int32) *PlayerUnlockFunctionEvent {
	ev := &PlayerUnlockFunctionEvent{Function: function}
	ev.Init(gp, PlayerUnlockFunctionEventID)
	return ev
}

// NewPlayerFinishQuestEvent 玩家任务完成事件
func NewPlayerFinishQuestEvent(gp scene.IGamePlayer, questId int64) *PlayerFinishQuestEvent {
	ev := &PlayerFinishQuestEvent{QuestId: questId}
	ev.Init(gp, PlayerFinishQuestEventID)
	return ev
}

// NewPlayerNextDayEvent 玩家跨天事件
func NewPlayerNextDayEvent(gp scene.IGamePlayer, isLogin bool, offlineDay int32) *PlayerNextDayEvent {
	ev := &PlayerNextDayEvent{IsLogin: isLogin, OfflineDay: offlineDay}
	ev.Init(gp, PlayerNextDayEventID)
	return ev
}

// NewPlayerOnlineNextDayEvent 玩家在线跨天事件
func NewPlayerOnlineNextDayEvent(gp scene.IGamePlayer) *PlayerOnlineNextDayEvent {
	ev := &PlayerOnlineNextDayEvent{}
	ev.Init(gp, PlayerOnlineNextDayEventID)
	return ev
}
