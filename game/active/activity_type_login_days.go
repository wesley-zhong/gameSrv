package active

import (
	"gameSrv/game/modules"
	"time"

	"gameSrv/cnfGen/cfg"
	"gameSrv/game/gamedata"
	"gameSrv/pkg/log"
	"gameSrv/pkg/scene"
	"gameSrv/protoGen"
)

// resetHour 登录天数活动重置小时
const loginDaysResetHour = 5

// LoginDaysActivity 七日登录活动,Java LoginDaysActivity
type LoginDaysActivity struct {
	AbstractActivity
	days          int32
	lastResetTime int64
	receivedDays  []int64
}

func newLoginDaysActivity(gp scene.IGamePlayer, activityData *modules.ActivityDataDO) *LoginDaysActivity {
	activity := &LoginDaysActivity{
		receivedDays: make([]int64, 0),
	}
	activity.AbstractActivity = newAbstractActivity(activity, gp, activityData)
	return activity
}

func (loginDays *LoginDaysActivity) GetActivityType() int32 {
	return cfg.ActivityTypeEnum_LOGIN_DAYS
}

func (loginDays *LoginDaysActivity) ToDbProtoData() []byte {
	dbData := &protoGen.LoginDaysActivityDb{
		Days:          loginDays.days,
		LastResetTime: loginDays.lastResetTime,
		ReceivedDays:  loginDays.receivedDays,
	}
	data, err := protoMarshal(dbData)
	if err != nil {
		log.Errorf("LoginDaysActivity ToDbProtoData error: %v", err)
		return nil
	}
	return data
}

func (loginDays *LoginDaysActivity) FromDbProtoData(data []byte) error {
	dbData := &protoGen.LoginDaysActivityDb{}
	if err := protoUnmarshal(data, dbData); err != nil {
		return err
	}
	loginDays.days = dbData.Days
	loginDays.lastResetTime = dbData.LastResetTime
	loginDays.receivedDays = dbData.ReceivedDays
	return nil
}

func (loginDays *LoginDaysActivity) ToClientData() []byte {
	clientData := &protoGen.LoginDaysActivity{
		Days:         loginDays.days,
		ReceivedDays: loginDays.receivedDays,
	}
	data, err := protoMarshal(clientData)
	if err != nil {
		log.Errorf("LoginDaysActivity ToClientData error: %v", err)
		return nil
	}
	return data
}

// Init 初始化数据
func (loginDays *LoginDaysActivity) Init() {
	loginDays.updateDays()
}

// Login 登录
func (loginDays *LoginDaysActivity) Login() {
	if !ActivityManagerInstance.IsEffective(loginDays.GetActivityExtraConfig()) {
		return
	}
	loginDays.updateDays()
	loginDays.UpdateAndSave()
}

// OnlineNextDay 在线跨天
func (loginDays *LoginDaysActivity) OnlineNextDay() {
	if !ActivityManagerInstance.IsEffective(loginDays.GetActivityExtraConfig()) {
		return
	}
	loginDays.updateDays()
	loginDays.UpdateAndSave()

	loginDays.SendPlayerActivityUpdateNtf()
}

// NextDay 跨天
func (loginDays *LoginDaysActivity) NextDay() {
}

// HandleReceiveAward 处理领取奖励
func (loginDays *LoginDaysActivity) HandleReceiveAward(req *protoGen.PlayerActivityReceiveAwardPush) {
	uid := loginDays.player.GetUid()
	activityId := req.ActivityId

	//参数校验
	if !isActivityFuncUnlock(loginDays.player) {
		log.Errorf("handleReceiveAward uid:%d, Activity not unlock", uid)
		return
	}
	if !ActivityManagerInstance.IsEffective(loginDays.GetActivityExtraConfig()) {
		log.Errorf("handleReceiveAward uid:%d, ACTIVITY_IS_INVALID_VALUE, activityId:%d", uid, activityId)
		return
	}
	if len(req.Params) <= 0 {
		log.Errorf("handleReceiveAward uid:%d, INVALID_PARAM_VALUE, activityId:%d", uid, activityId)
		return
	}

	awardId := req.Params[0]
	for _, receivedDay := range loginDays.receivedDays {
		if receivedDay == awardId {
			log.Errorf("handleReceiveAward uid:%d, ACTIVITY_REWARD_ALREADY_VALUE, activityId:%d, awardId:%d", uid, activityId, awardId)
			return
		}
	}

	loginDaysCfg := gamedata.Tables.TbActivityLoginDays.Get(awardId)
	if loginDaysCfg == nil {
		log.Errorf("handleReceiveAward uid:%d, CONFIG_NOT_FOUND_VALUE, activityId:%d, awardId:%d", uid, activityId, awardId)
		return
	}
	if activityId != loginDaysCfg.ActivityId {
		log.Errorf("handleReceiveAward uid:%d, ACTIVITY_IS_INVALID_VALUE, reqActivityId:%d, cfgActivityId:%d", uid, activityId, loginDaysCfg.ActivityId)
		return
	}
	if loginDaysCfg.SignInDays > loginDays.days {
		log.Errorf("handleReceiveAward uid:%d, signInDays not reached, activityId:%d, signInDays:%d, days:%d", uid, activityId, loginDaysCfg.SignInDays, loginDays.days)
		return
	}

	//TODO DropService 发放奖励,当前服务缺DropService,日志占位
	log.Infof("loginDaysActivity handleReceiveAward drop, uid:%d dropId:%d", uid, loginDaysCfg.DropId)

	loginDays.receivedDays = append(loginDays.receivedDays, awardId)
	loginDays.UpdateAndSave()

	log.Infof("loginDaysActivity handleReceiveAward success uid:%d awardId:%d", uid, awardId)

	loginDays.receiveAwardNtf()
	loginDays.SendPlayerActivityUpdateNtf()

	//TODO EventLogService 埋点,当前服务缺EventLogService
}

// HandleActivityEnd 活动结束处理
func (loginDays *LoginDaysActivity) HandleActivityEnd() {
	//活动结束后更新状态
	loginDays.SendPlayerActivityUpdateNtf()

	//活动结束后处理补发

	//没解锁活动功能，不补发
	if !isActivityFuncUnlock(loginDays.player) {
		return
	}

	//已补发过
	if loginDays.GetReissued() {
		return
	}

	dropList := make([]int32, 0)
	for _, loginDaysCfg := range gamedata.Tables.TbActivityLoginDays.GetDataList() {
		if loginDaysCfg.ActivityId != loginDays.activityData.ActivityId {
			continue
		}

		if loginDaysCfg.SignInDays > loginDays.days {
			continue
		}

		received := false
		for _, receivedDay := range loginDays.receivedDays {
			if receivedDay == loginDaysCfg.Id {
				received = true
				break
			}
		}
		if received {
			continue
		}

		dropList = append(dropList, loginDaysCfg.DropId)
	}

	//TODO MailService 补发邮件,当前服务缺MailService,日志占位
	if len(dropList) > 0 {
		log.Infof("loginDaysActivity handleActivityEnd reissue mail, uid:%d endMail:%d dropList:%v",
			loginDays.player.GetUid(), loginDays.GetActivityExtraConfig().Config.EndMail, dropList)
	}
	loginDays.SetReissued()
	loginDays.UpdateAndSave()

	log.Infof("loginDaysActivity handleActivityEnd success uid:%d dropList:%v", loginDays.player.GetUid(), dropList)
}

// receiveAwardNtf 领取奖励返回通知
func (loginDays *LoginDaysActivity) receiveAwardNtf() {
	//TODO DropService 未接入,暂无奖励列表
	ntf := &protoGen.PlayerActivityReceiveAwardNtf{
		ActivityId: loginDays.activityData.ActivityId,
	}
	loginDays.player.SendMsg(protoGen.MsgId_PLAYER_ACTIVITY_RECEIVE_AWARD_NTF, ntf)
}

// updateDays 更新登录天数
func (loginDays *LoginDaysActivity) updateDays() {
	now := time.Now().UnixMilli()
	todayResetTime := getTodayResetTime(now, loginDaysResetHour)
	if loginDays.lastResetTime < todayResetTime {
		loginDays.days++
		loginDays.lastResetTime = todayResetTime
		log.Infof("loginDaysActivity updateDays uid:%d days:%d", loginDays.player.GetUid(), loginDays.days)
	}
}
