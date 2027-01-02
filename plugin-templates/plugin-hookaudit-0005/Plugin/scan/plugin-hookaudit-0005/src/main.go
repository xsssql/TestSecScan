package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) {
	b, _ := json.Marshal(resp)
	os.Stdout.WriteString("[RESP] " + string(b) + "\n")
}

//go:wasmexport 应用_OnMitmHttpRequest
func OnMitmHttpRequest() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnMitmHttpRequest"]}` + "\n")
	var req map[string]any
	readReq(&req)
	urlStr, _ := req["url"].(string)
	writeResp(map[string]any{
		"handled": false,
		"request": map[string]any{"url": urlStr, "headers": map[string]string{"X-Tss-Audit": "hook-audit"}},
	})
}

func main() {}
