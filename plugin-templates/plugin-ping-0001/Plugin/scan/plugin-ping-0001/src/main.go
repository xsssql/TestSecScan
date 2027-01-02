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

//go:wasmexport 应用_OnTcpDataReceived
func OnTcpDataReceived() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTcpDataReceived"]}` + "\n")
	var req map[string]any
	readReq(&req)
	data, _ := req["data"].(string)
	writeResp(map[string]any{"handled": false, "data": data + "_pong"})
}

func main() {}
