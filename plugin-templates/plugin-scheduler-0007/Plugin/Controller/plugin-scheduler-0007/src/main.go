//go:build ignore

package main

func init() {
	SetInfo("定时任务助手", "1.0.0")
	Subscribe("", "", "Sched")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "Sched" {
			res := Command("GetTaskList", `{"isDelete":false}`)
			SendTCP("MainGui", "SchedResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}
