package domain

// Channel is a way a reminder reaches the user.
type Channel struct {
	ID   string
	Name string
	// Level is how much the channel interrupts when it is used.
	Level Level
	// Note says what the channel does, for the editor.
	Note string
}

// Channels is the catalog of every way a reminder can reach the user.
// Not all of them are built yet: the app asks the platform which ones it
// has, and offers only those.
var Channels = []Channel{
	{ID: "system_notification", Name: "系统通知", Level: LevelNotice, Note: "系统级的弹出通知，关掉应用也能提醒"},
	{ID: "notification_actions", Name: "通知操作按钮", Level: LevelNotice, Note: "通知里直接带上推迟与完成"},
	{ID: "app_toast", Name: "应用内提示", Level: LevelNotice, Note: "应用窗口内的轻提示"},
	{ID: "desktop_card", Name: "桌面悬浮卡片", Level: LevelInterrupt, Note: "桌面上的圆角卡片，自动淡出"},
	{ID: "desktop_pet", Name: "桌面小宠物", Level: LevelInterrupt, Note: "桌面角色的气泡，不挡鼠标"},
	{ID: "hud", Name: "置顶横幅", Level: LevelInterrupt, Note: "屏幕顶部的通栏横幅，跨工作区置顶"},
	{ID: "multi_display", Name: "多屏覆盖", Level: LevelInterrupt, Note: "所有显示器同时呈现"},
	{ID: "fullscreen", Name: "全屏接管", Level: LevelForce, Note: "整屏倒计时，要求明确动作"},
	{ID: "tts", Name: "语音朗读", Level: LevelForce, Note: "读出提醒正文"},
	{ID: "sound", Name: "提示音", Level: LevelNotice, Note: "播放提示音"},
	{ID: "edge_glow", Name: "边缘光晕", Level: LevelNotice, Note: "屏幕边缘的柔和描边"},
	{ID: "badge", Name: "任务栏角标", Level: LevelSilent, Note: "任务栏图标上的未读计数"},
	{ID: "task_progress", Name: "任务栏进度", Level: LevelSilent, Note: "任务栏图标上的进度条"},
	{ID: "clipboard", Name: "剪贴板写入", Level: LevelSilent, Note: "把提醒正文放进剪贴板"},
	{ID: "vibration", Name: "震动", Level: LevelNotice, Note: "短震动或长震动"},
	{ID: "terminal", Name: "终端通知", Level: LevelNotice, Note: "在终端里弹窗"},
	{ID: "webhook", Name: "外发 Webhook", Level: LevelEscape, Note: "发到企业微信、钉钉或自建接口"},
	{ID: "script", Name: "执行本地脚本", Level: LevelEscape, Note: "触发一条可配置的命令"},
}

// ChannelByID is the channel with the given id.
func ChannelByID(id string) (Channel, bool) {
	for _, c := range Channels {
		if c.ID == id {
			return c, true
		}
	}
	return Channel{}, false
}

// ChannelName is the name of the channel with the given id, or the id
// itself when the catalog does not know it.
func ChannelName(id string) string {
	if c, ok := ChannelByID(id); ok {
		return c.Name
	}
	return id
}
