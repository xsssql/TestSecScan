//go:build ignore

package main

func init() {
	SetInfo("任务统计面板", "1.0.0")
	Subscribe("", "", "TaskStats")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "TaskStats" {
			res := Command("GetTaskList", `{"isDelete":false}`)
			SendTCP("MainGui", "TaskStatsResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}
