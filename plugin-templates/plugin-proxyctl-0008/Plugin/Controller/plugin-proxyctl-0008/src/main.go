//go:build ignore

package main

import (
	"encoding/json"
)

func init() {
	SetInfo("代理控制台", "1.0.0")
	Subscribe("", "", "ProxyCtl")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "ProxyCtl" {
			var req struct {
				Action string `json:"action"`
			}
			_ = json.Unmarshal([]byte(msg.Data), &req)
			Log("ProxyCtl 收到指令: " + req.Action + "（示例插件仅记录日志，不真正启停代理）")
			res, _ := json.Marshal(map[string]any{"ok": true, "demo": true, "action": req.Action})
			SendTCP("MainGui", "ProxyCtlResult", msg.Command4, "", string(res))
			return true
		}
		return false
	})
}
