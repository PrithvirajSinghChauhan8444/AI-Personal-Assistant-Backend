package notifytools

import "assistant/src/tools"

// GetAllNotifyTools constructs all OS notification and immediate alarm tools bound to svc.
func GetAllNotifyTools(svc NotifyService) []tools.Tool {
	return []tools.Tool{
		NewSysNotifyTool(svc),
		NewSysAlarmRingTool(svc),
	}
}
