//go:build ignore

package main

import (
	"encoding/json"
	"time"
)

func init() {
	SetInfo("健康检查", "1.0.0")
	Subscribe("", "", "Health")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "Health" {
			res, _ := json.Marshal(map[string]any{
				"ok":    true,
				"now":   time.Now().Format("2006-01-02 15:04:05"),
				"alive": true,
			})
			SendTCP("MainGui", "HealthResult", msg.Command4, "", string(res))
			return true
		}
		return false
	})
}
