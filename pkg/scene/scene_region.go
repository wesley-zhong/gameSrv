package scene

import (
	"gameSrv/cnfGen/cfg"
	"gameSrv/pkg/math"
)

// CheckRegionType 区域检查类型,对应Java侧 Scene.CheckRegionType
type CheckRegionType int32

const (
	CheckRegionTypeNone  CheckRegionType = 0
	CheckRegionTypeMove  CheckRegionType = 1 // 移动时检查(需计算进出)
	CheckRegionTypeBorn  CheckRegionType = 2 // 出生时检查(仅进入)
	CheckRegionTypeLeave CheckRegionType = 3 // 离开时检查(仅离开)
)

// iRegionEntity Region实体需要实现的额外能力(通过类型断言获取,不侵入IEntity接口)
type iRegionEntity interface {
	IsInRegion(pos *math.Vector3) bool
	AddEntity(entity IEntity, triggerEvt bool)
	DelEntity(entity IEntity, triggerEvt bool)
}

// regionIntersectType 实体移动前后与区域的相交变化,对应Java侧 Region.IntersectType
type regionIntersectType int32

const (
	regionIntersectNone    regionIntersectType = 0 // 无变化
	regionIntersectInward  regionIntersectType = 1 // 进入区域
	regionIntersectOutward regionIntersectType = 2 // 离开区域
	regionIntersectCross   regionIntersectType = 3 // 穿越区域(进出都触发)
)

// regionIntersect 计算实体从prevPos移动到curPos与区域的相交变化
func regionIntersect(region iRegionEntity, prevPos, curPos *math.Vector3) regionIntersectType {
	curInside := region.IsInRegion(curPos)
	prevInside := prevPos != nil && region.IsInRegion(prevPos)

	switch {
	case curInside && prevInside:
		return regionIntersectNone
	case curInside && !prevInside:
		return regionIntersectInward
	case !curInside && prevInside:
		return regionIntersectOutward
	default:
		// 两点均在区域外: Java侧注明穿越检查暂时用不到,不检查
		return regionIntersectNone
	}
}

// asRegionEntity 实体转Region能力接口;非Region实体返回nil
func asRegionEntity(act IEntity) iRegionEntity {
	if act == nil || act.GetActorType() != cfg.ActorType_EActorType_Region {
		return nil
	}
	if region, ok := act.(iRegionEntity); ok {
		return region
	}
	return nil
}

// CheckRegion 检查实体与区域的进出关系,对应Java侧 AbstractScene.checkRegion:
// CanEnterRegion的实体在出生/离开/移动时,检查其所在Region并维护Region内的实体表
// triggerEvt: 是否触发区域的进入/离开事件(对应Java侧isTriggerEnterLeaveEvtByVisionType,当前恒为true)
func (s *Scene) CheckRegion(act IEntity, checkType CheckRegionType, prevPos *math.Vector3) {
	if act == nil || s.SceneSightModule == nil || !act.CanEnterRegion() {
		return
	}
	curPos := act.GetLocation().GetPosition()
	const triggerEvt = true

	// 找到当前位置关联的区域集合
	regionSet := s.SceneSightModule.FindPossibleRegionSet(curPos)

	switch checkType {
	case CheckRegionTypeMove:
		// 格子变动时,把之前位置关联的区域也合并进来检查
		if prevPos != nil && !s.SceneSightModule.IsSameGrid(
			s.visionLevelOf(act), prevPos.X, prevPos.Y, curPos.X, curPos.Y) {
			regionSet = append(regionSet, s.SceneSightModule.FindPossibleRegionSet(prevPos)...)
		}
		// 去重后逐个检查进出
		seen := make(map[IEntity]struct{}, len(regionSet))
		for _, regionEntity := range regionSet {
			if _, dup := seen[regionEntity]; dup {
				continue
			}
			seen[regionEntity] = struct{}{}
			region := asRegionEntity(regionEntity)
			if region == nil {
				continue
			}
			switch regionIntersect(region, prevPos, curPos) {
			case regionIntersectInward, regionIntersectCross:
				region.AddEntity(act, triggerEvt)
			case regionIntersectOutward:
				region.DelEntity(act, triggerEvt)
			}
		}

	case CheckRegionTypeBorn:
		for _, regionEntity := range regionSet {
			region := asRegionEntity(regionEntity)
			if region != nil && region.IsInRegion(curPos) {
				region.AddEntity(act, triggerEvt)
			}
		}

	case CheckRegionTypeLeave:
		for _, regionEntity := range regionSet {
			region := asRegionEntity(regionEntity)
			if region != nil && region.IsInRegion(curPos) {
				region.DelEntity(act, triggerEvt)
			}
		}
	}
}

// visionLevelOf 获取实体的视野等级(IsSameGrid需要)
func (s *Scene) visionLevelOf(act IEntity) *VisionLevelEnum {
	v := act.GetVisionLevelEnum()
	if v == nil {
		return &VisionLevelNormal
	}
	return v
}
