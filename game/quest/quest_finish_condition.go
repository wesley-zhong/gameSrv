package quest

import (
	"gameSrv/cnfGen/cfg"
	"gameSrv/game/gamedata"
	"gameSrv/game/gameevent"
	"gameSrv/game/modules"
	"gameSrv/pkg/event"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
)

var questProcess = make(map[int]func(scene.IGamePlayer, *modules.Quest, *cfg.QuestContent, event.Event) ProRet)

type ProRet int32

const (
	NONE     ProRet = 0
	CONTINUE ProRet = 1
	FINISH   ProRet = 2
	FAILED   ProRet = 3
)

func finishContentInit() {
	questProcess[cfg.QuestContentType_ROLE_LEVEL_UP] = RoleLvlUpProcess
	questProcess[cfg.QuestContentType_QUEST_FINISHED] = MainQuestFinishProcess

	questProcess[cfg.QuestContentType_KILL_MONSTER] = KillMonsterProcess
	questProcess[cfg.QuestContentType_OBTAIN_ITEM] = ObtainItemProcess
}

func ProcessQuestContentByEvent(player scene.IGamePlayer, quest *modules.Quest, ev event.Event) ProRet {
	processRet := NONE
	questStepCnf := gamedata.Tables.TbQuestStep.Get(quest.Id)
	if questStepCnf == nil {
		log.Errorf("ProcessQuestContentByEvent quest step cnf not found, questId = %d", quest.Id)
		return processRet
	}

	for _, content := range questStepCnf.FinishCond {
		processFuc := questProcess[int(content.Type)]
		if processFuc == nil {
			log.Errorf("finish type =%d not found process function", content.Type)
			continue
		}
		processed := processFuc(player, quest, content, ev)
		if processRet == NONE {
			processRet = processed
		}
	}
	quest.Finished = checkQuestFinished(quest, questStepCnf)
	if quest.Finished {
		return FINISH
	}
	return CONTINUE
}

func findOrCreateQuestCndDataByType(quest *modules.Quest, contentType int32) *modules.ContentData {
	for _, questData := range quest.ContentData {
		if questData.ContType == contentType {
			return questData
		}
	}
	newQuestData := &modules.ContentData{
		ContType: contentType,
		CurData:  make([]int64, 1),
	}

	quest.ContentData = append(quest.ContentData, newQuestData)
	return newQuestData
}

func RoleLvlUpProcess(player scene.IGamePlayer, quest *modules.Quest, questContent *cfg.QuestContent, ev event.Event) ProRet {
	roleLvlUp := ev.(*gameevent.RoleLvlUpEvent)
	log.Infof("on role lvl up  cur lvl =%d", roleLvlUp.CurLvl)
	questDataByType := findOrCreateQuestCndDataByType(quest, questContent.Type)
	questDataByType.CurData[0] = int64(roleLvlUp.CurLvl)
	if roleLvlUp.CurLvl >= int32(questContent.Param[0]) {
		questDataByType.Finished = true
		return FINISH
	}
	return CONTINUE
}

// 完成主线任务 触发
func MainQuestFinishProcess(player scene.IGamePlayer, quest *modules.Quest, questContent *cfg.QuestContent, ev event.Event) ProRet {
	questFinish := ev.(*gameevent.MainQuestFinishEvent)
	log.Infof("MainQuestFinishProcess  main quest id=%d", questFinish.MainQuestId)
	questDataByType := findOrCreateQuestCndDataByType(quest, questContent.Type)
	if questFinish.MainQuestId != questContent.Param[0] {
		return NONE
	}
	questDataByType.CurData[0] = questFinish.MainQuestId
	questDataByType.Finished = true
	return FINISH
}

// 杀死怪物触发 (monster configId, count)
func KillMonsterProcess(player scene.IGamePlayer, quest *modules.Quest, questContent *cfg.QuestContent, ev event.Event) ProRet {
	killMonster := ev.(*gameevent.KillMonsterEvent)
	log.Infof("----- kill monster =%d", killMonster.MonsterId)
	questDataByType := findOrCreateQuestCndDataByType(quest, questContent.Type)
	//Param[0]=怪物配置id Param[1]=所需击杀数量
	if killMonster.MonsterId != questContent.Param[0] {
		return NONE
	}
	questDataByType.CurData[0]++
	if questDataByType.CurData[0] < questContent.Param[1] {
		return CONTINUE
	}
	questDataByType.Finished = true
	return FINISH
}

// 获取道具(config id, count) 触发
func ObtainItemProcess(player scene.IGamePlayer, quest *modules.Quest, questContent *cfg.QuestContent, ev event.Event) ProRet {
	obtainItem := ev.(*gameevent.ObtainItemEvent)

	dataChange := NONE
	questDataByType := findOrCreateQuestCndDataByType(quest, questContent.Type)
	// do special check
	targetItemId := questContent.Param[0]
	if targetItemId == 0 || targetItemId == int64(obtainItem.CnfId) {
		questDataByType.CurData[0]++
		dataChange = CONTINUE
		if questDataByType.CurData[0] >= questContent.Param[1] {
			questDataByType.Finished = true
			dataChange = FINISH
		}
	}
	return dataChange
}

// finish check
func checkQuestFinished(quest *modules.Quest, questStepCnf *cfg.QuestQuestStepCnf) bool {
	isAnd := questStepCnf.FinishCondComb == cfg.LogicType_AND
	anyFinished := false
	for _, cnd := range quest.ContentData {
		if isAnd {
			//AND逻辑: 任一条件未完成则整体未完成
			if !cnd.Finished {
				return false
			}
			continue
		}
		//OR逻辑: 任一条件完成则整体完成
		if cnd.Finished {
			anyFinished = true
			break
		}
	}
	if isAnd {
		return true
	}
	return anyFinished
}
