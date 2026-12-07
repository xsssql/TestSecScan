package confType

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"testing"
)

// FingerLibWireDecode_test.go —— fingerLibSync wire 载荷解码三态测试（2026-10-24）。
//
// 线上故障（cipher: message authentication failed）的两层根因都在 wire 拆包段：
//  1. fingerLibSync 曾把 JsonCommandAndData.Data（json.RawMessage，带引号 base64 原文）
//     当密文——解析口径修复见 scanFun/FingerLibWire_test.go；
//  2. 控制器在不知道节点密钥时会退化为明文 gzip 帧（pushFingerLibToNode aesKey=="" 分支），
//     节点带密钥走 GCM 也报同样的错——本测试锁定 fingerLibDecodeWire 的三态行为。
const miniLibJSON = `{"Version":"wire0001","Hash":"wirehash0001","Vocab":` +
	`{"version":2,"langs":[{"id":"php","nameCn":"PHP"}],"techs":[]},` +
	`"Rules":{"version":2,"rules":[]},"Disabled":[]}`

func miniGzip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(miniLibJSON)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// 密文帧：节点带正确密钥解密成功，库被应用。
func TestFingerLibApplyWireCiphertext(t *testing.T) {
	defer FingerLibResetForTest()
	enc, err := AesEncryptGCM(miniGzip(t), []byte("wire-test-key-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := FingerLibApplyWire(enc, "wire-test-key-1"); err != nil {
		t.Fatalf("密文帧应解密成功: %v", err)
	}
	if FingerLibHash() != "wirehash0001" {
		t.Fatalf("库未生效: hash=%q", FingerLibHash())
	}
}

// 明文帧 + 节点带密钥：GCM 失败后按 gzip 魔数兜底自愈（控制器未知节点密钥的退化形态）。
func TestFingerLibApplyWirePlaintextFallback(t *testing.T) {
	defer FingerLibResetForTest()
	if err := FingerLibApplyWire(miniGzip(t), "wire-test-key-1"); err != nil {
		t.Fatalf("明文帧应经 gzip 魔数兜底成功: %v", err)
	}
	if FingerLibHash() != "wirehash0001" {
		t.Fatalf("库未生效: hash=%q", FingerLibHash())
	}
}

// 垃圾数据（既非有效密文也非 gzip）：不得静默当明文库应用。
func TestFingerLibApplyWireGarbage(t *testing.T) {
	defer FingerLibResetForTest()
	garbage := bytes.Repeat([]byte{0x00}, 64)
	if err := FingerLibApplyWire(garbage, "wire-test-key-1"); err == nil {
		t.Fatalf("垃圾数据应报错")
	}
	if FingerLibHash() != "" {
		t.Fatalf("垃圾数据不应污染库缓存: %q", FingerLibHash())
	}
}

// 完整 wire 往返：SendTcpDataJson 形态（[]byte→base64 JSON 字符串）+ 正确拆包口径。
// 与 scanFun/FingerLibWire_test.go 呼应，在 confType 侧再锁一遍解析契约。
func TestFingerLibWireJsonRoundTrip(t *testing.T) {
	defer FingerLibResetForTest()
	enc, err := AesEncryptGCM(miniGzip(t), []byte("wire-test-key-2"))
	if err != nil {
		t.Fatal(err)
	}
	// 控制器侧 SendTcpDataJson 的包裹形态：TcpJson{CommandA, Data []byte} → base64 字符串
	wrapped, err := json.Marshal(TcpJson{Command1: "fingerLibSync", Data: enc})
	if err != nil {
		t.Fatal(err)
	}
	// 节点侧正确拆包口径（fingerLibSync 修复后）：JsonCommandAndDataByte 自动 base64 解码
	var wire JsonCommandAndDataByte
	if err := json.Unmarshal(wrapped, &wire); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wire.Data, enc) {
		t.Fatalf("拆包后密文不一致: %d vs %d 字节", len(wire.Data), len(enc))
	}
	if err := FingerLibApplyWire(wire.Data, "wire-test-key-2"); err != nil {
		t.Fatalf("wire 往返后应用失败: %v", err)
	}
	if FingerLibHash() != "wirehash0001" {
		t.Fatalf("库未生效: hash=%q", FingerLibHash())
	}
}
