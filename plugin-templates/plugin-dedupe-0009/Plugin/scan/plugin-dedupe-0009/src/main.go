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

//go:wasmexport 应用_OnTaskFilterVulns
func OnTaskFilterVulns() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTaskFilterVulns"]}` + "\n")
	writeResp(map[string]any{"handled": true, "filterIds": []string{"vuln-dedupe-demo-0001"}})
}

func main() {}
