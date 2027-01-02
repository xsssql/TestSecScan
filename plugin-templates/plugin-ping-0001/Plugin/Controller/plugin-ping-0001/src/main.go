//go:build ignore

package main

import (
	"encoding/json"
	"time"
)

func init() {
	SetInfo("连通性测试助手", "1.0.0")
	Subscribe("MainGui", "GetTaskList", "Ping")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		switch msg.CommandA {
		case "Ping":
			res, _ := json.Marshal(map[string]any{
				"pong":   true,
				"now":    time.Now().Format("2006-01-02 15:04:05"),
				"plugin": "plugin-ping-0001",
			})
			SendTCP("MainGui", "Pong", msg.Command4, "", string(res))
			return true
		}
		return false
	})
}
