//go:build ignore

package main

import (
	"encoding/json"
	"time"
)

func init() {
	SetInfo("系统信息总览", "1.0.0")
	Subscribe("", "", "SysInfo")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "SysInfo" {
			res, _ := json.Marshal(map[string]any{
				"source":  msg.UUID,
				"now":     time.Now().Format("2006-01-02 15:04:05"),
				"plugin":  "plugin-sysinfo-0006",
				"version": "1.0.0",
			})
			SendTCP("MainGui", "SysInfoResult", msg.Command4, "", string(res))
			return true
		}
		return false
	})
}
