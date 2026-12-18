package scene

import (
	"gameSrv/cnfGen/cfg"
)

// VisitEntityVisitor 实体访问者
// 查找附近的entity
// selfEntity一般是avatar，用于avatar在场景中移动（包括加入，离开场景）
type VisitEntityVisitor struct {
	*Visitor
}

// NewVisitEntityVisitor 创建新的实体访问者
func NewVisitEntityVisitor(selfActor IEntity) *VisitEntityVisitor {
	return &VisitEntityVisitor{
		Visitor: NewVisitorWithFilter(selfActor, visitEntityFilter),
	}
}

// GetType 获取访问者类型
func (v *VisitEntityVisitor) GetType() VisitorType {
	return VisitorTypeEntityVisitor
}

// visitEntityFilter 玩家视野实体过滤,与Java侧 VisitEntityVisitor.canAddEntity 白名单一致:
// 可见类型直接通过;Team/EYE_POINT需要排除观察者自身或同属一个玩家的实体
func visitEntityFilter(self, actor IEntity) bool {
	if actor == nil {
		return false
	}
	switch actor.GetActorType() {
	case cfg.ActorType_EActorType_Monster,
		cfg.ActorType_EActorType_NPC,
		cfg.ActorType_EActorType_MonsterSpawner,
		cfg.ActorType_EActorType_RestPoint,
		cfg.ActorType_EActorType_AIVolume,
		cfg.ActorType_EActorType_QuestVolume,
		cfg.ActorType_EActorType_Landmark,
		cfg.ActorType_EActorType_Door,
		cfg.ActorType_EActorType_Chest,
		cfg.ActorType_EActorType_Gadget,
		cfg.ActorType_EActorType_Weather,
		cfg.ActorType_EActorType_Pickup,
		cfg.ActorType_EActorType_Lift,
		cfg.ActorType_EActorType_BuffVolume,
		cfg.ActorType_EActorType_CommonSwitch,
		cfg.ActorType_EActorType_ChestDestruction,
		cfg.ActorType_EActorType_MovingPlatform,
		cfg.ActorType_EActorType_Ladder,
		cfg.ActorType_EActorType_InvisibleWall,
		cfg.ActorType_EActorType_Narrative,
		cfg.ActorType_EActorType_Collection,
		cfg.ActorType_EActorType_FanQi,
		cfg.ActorType_EActorType_ObjectVolume,
		cfg.ActorType_EActorType_Projectile,
		cfg.ActorType_EActorType_KillZVolume,
		cfg.ActorType_EActorType_Teleporter,
		cfg.ActorType_EActorType_InteractiveActor,
		cfg.ActorType_EActorType_TeleporterScene,
		cfg.ActorType_EActorType_ArtVolume,
		cfg.ActorType_EActorType_ArtMachine,
		cfg.ActorType_EActorType_SummonMachine,
		cfg.ActorType_EActorType_Wharf,
		cfg.ActorType_EActorType_DropableDestruction,
		cfg.ActorType_EActorType_LevelDeviceVolume,
		cfg.ActorType_EActorType_Summon,
		cfg.ActorType_EActorType_InformationBoard,
		cfg.ActorType_EActorType_Utility,
		cfg.ActorType_EActorType_InlayTrap,
		cfg.ActorType_EActorType_RandomIsland:
		return true
	case cfg.ActorType_EActorType_Team:
		//观察team时要过滤掉观察者自身
		return self == nil || !sameEntity(self, actor)
	case cfg.ActorType_EActorType_EYE_POINT:
		//观察者Team在观察eye_point时,要过滤掉属于观察者的eye_point
		if self != nil && self.GetActorType() == cfg.ActorType_EActorType_Team {
			return actor.GetOwner() == nil || self.GetOwner() == nil || actor.GetOwner() != self.GetOwner()
		}
		//观察eye_point时要过滤掉观察者自身
		return self == nil || !sameEntity(self, actor)
	default:
		return false
	}
}

// sameEntity 判断两个实体是否为同一个(按entityId比较)
func sameEntity(a, b IEntity) bool {
	return a.GetEntityId() == b.GetEntityId()
}
