package scanFun

import (
	"encoding/json"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestFingerLibSyncWireParse 锁定 fingerLibSync 的线上口径（2026-10-24 修复）：
// 控制器 SendTcpDataJson 把 []byte 编成 base64 JSON 字符串，节点侧必须用
// JsonCommandAndDataByte（Data []byte）二次反序列化拿回**解码后**的密文字节。
// 直接用 TcpDataType.JsonCommandAndData.Data（json.RawMessage）拿到的是
// 带引号的 base64 文本原文，当密文送 GCM 会永远 "message authentication failed"。
func TestFingerLibSyncWireParse(t *testing.T) {
	key := "wire-parse-test-key"
	plain := []byte("finger-lib-wire-bytes")
	cipher, err := conf.AesEncryptGCM(plain, []byte(key))
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}

	outer, err := json.Marshal(conf.TcpJson{Command1: "fingerLibSync", Data: cipher})
	if err != nil {
		t.Fatalf("包裹失败: %v", err)
	}

	// 正确口径（与 AddVuln 同款）：Data []byte 自动 base64 解码
	var wire conf.JsonCommandAndDataByte
	if err := json.Unmarshal(outer, &wire); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if string(wire.Data) != string(cipher) {
		t.Fatalf("JsonCommandAndDataByte 应还原原始密文（长度 %d != %d）", len(wire.Data), len(cipher))
	}

	// 反例：json.RawMessage 保留的是 JSON 字符串原文（带引号、未解码）
	var raw conf.JsonCommandAndData
	if err := json.Unmarshal(outer, &raw); err != nil {
		t.Fatalf("RawMessage 解析失败: %v", err)
	}
	if len(raw.Data) == 0 || raw.Data[0] != '"' {
		t.Fatalf("RawMessage 应以引号开头（JSON 字符串原文）")
	}
	if string(raw.Data) == string(cipher) {
		t.Fatalf("RawMessage 不应等于原始密文")
	}

	// 密文可被同款解密函数还原（与 FingerLibApplyWire 的 GCM 口径一致）
	got, err := conf.AesDecryptGCM(wire.Data, []byte(key))
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if string(got) != string(plain) {
		t.Fatalf("解密结果不一致: %q", got)
	}
}
