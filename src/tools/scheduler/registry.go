package schedulertools

import "assistant/src/tools"

// GetAllSchedulerTools constructs all scheduling, alarm, and smart routine tools bound to svc.
func GetAllSchedulerTools(svc ScheduleService) []tools.Tool {
	return []tools.Tool{
		NewScheduleCreateTool(svc),
		NewScheduleListTool(svc),
		NewScheduleUpdateTool(svc),
		NewScheduleDeleteTool(svc),
		NewScheduleTriggerNowTool(svc),
		NewScheduleSnoozeTool(svc),
		NewScheduleDismissTool(svc),
		NewScheduleHistoryTool(svc),
		NewSchedulePresetsTool(svc),
	}
}
