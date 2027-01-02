//go:build ignore

package main

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
)

func init() {
	SetInfo("编码工具箱", "1.0.0")
	Subscribe("", "", "Encode")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA != "Encode" {
			return false
		}
		var req struct {
			Action string `json:"action"`
			Text   string `json:"text"`
		}
		_ = json.Unmarshal([]byte(msg.Data), &req)
		var out string
		switch req.Action {
		case "base64":
			out = base64.StdEncoding.EncodeToString([]byte(req.Text))
		case "url":
			out = url.QueryEscape(req.Text)
		case "md5":
			sum := md5.Sum([]byte(req.Text))
			out = hex.EncodeToString(sum[:])
		}
		res, _ := json.Marshal(map[string]any{"action": req.Action, "result": out})
		SendTCP("MainGui", "EncodeResult", msg.Command4, "", string(res))
		return true
	})
}
