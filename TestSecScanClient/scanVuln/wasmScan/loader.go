package wasmScan

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ============================================================
// WASM POC 签名状态
// ============================================================

const (
	SignVerified = "verified"      // 签名验证通过（可加载执行）
	SignFailed   = "verify_failed" // 签名验证不通过（禁止加载）
	SignUnsigned = "unsigned"      // 无签名（禁止加载）
)

// WasmMeta 与控制器一致的元数据
type WasmMeta struct {
	VulnIde        string `yaml:"VulnIde"`
	Name           string `yaml:"Name"`
	Level          string `yaml:"Level"`
	PocType        string `yaml:"-"`
	SourceLanguage string `yaml:"SourceLanguage"`
}

// WasmSigInfo 与控制器一致的签名信息
type WasmSigInfo struct {
	UserPubkey    string `json:"userPubkey"`
	UserSignature string `json:"userSignature"`
	SignStatus    string `json:"signStatus"`
}

// WasmPoc 一个已加载的 WASM POC
type WasmPoc struct {
	VulnIde    string
	Name       string
	Level      string
	SourceLang string
	WasmPath   string
	MetaPath   string
	SignStatus string
}

// LoadWasmPocDir 加载 scan-poc/<lang>/wasm/ 下的全部 WASM POC。
// 安全策略：仅返回签名验证通过（SignVerified）的 POC，其余跳过。
// 返回 (已加载列表, 跳过列表)。
func LoadWasmPocDir(baseDir string) (verified []*WasmPoc, skipped []string) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return nil, nil
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		poc, err := LoadOneWasmPoc(filepath.Join(baseDir, e.Name()))
		if err != nil {
			skipped = append(skipped, e.Name()+"(读取失败)")
			continue
		}
		if poc.SignStatus == SignVerified {
			verified = append(verified, poc)
		} else {
			skipped = append(skipped, poc.VulnIde+"("+poc.SignStatus+")")
		}
	}
	return verified, skipped
}

// LoadOneWasmPoc 加载单个 wasm POC 目录并校验签名。
func LoadOneWasmPoc(dir string) (*WasmPoc, error) {
	ide := filepath.Base(dir)
	meta := &WasmMeta{}
	if data, err := os.ReadFile(filepath.Join(dir, "meta.yaml")); err == nil {
		_ = yaml.Unmarshal(data, meta)
	}
	if meta.VulnIde == "" {
		meta.VulnIde = ide
	}
	poc := &WasmPoc{
		VulnIde:    meta.VulnIde,
		Name:       meta.Name,
		Level:      meta.Level,
		SourceLang: meta.SourceLanguage,
		WasmPath:   filepath.Join(dir, "output.wasm"),
		MetaPath:   filepath.Join(dir, "meta.yaml"),
	}
	// 签名校验
	wasmBytes, err := os.ReadFile(poc.WasmPath)
	if err != nil {
		poc.SignStatus = SignUnsigned
		return poc, nil
	}
	var sig WasmSigInfo
	sigData, serr := os.ReadFile(filepath.Join(dir, "sig.json"))
	if serr != nil {
		poc.SignStatus = SignUnsigned
		return poc, nil
	}
	if jerr := json.Unmarshal(sigData, &sig); jerr != nil {
		poc.SignStatus = SignUnsigned
		return poc, nil
	}
	poc.SignStatus = verifyWasm(wasmBytes, &sig)
	return poc, nil
}

// verifyWasm 校验 wasm 签名（用 sig.json 自带的 userPubkey）
func verifyWasm(wasmBytes []byte, sig *WasmSigInfo) string {
	if sig == nil || sig.UserSignature == "" {
		return SignUnsigned
	}
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sig.UserPubkey))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return SignFailed
	}
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sig.UserSignature))
	if err != nil {
		return SignFailed
	}
	if ed25519.Verify(ed25519.PublicKey(pub), wasmBytes, s) {
		return SignVerified
	}
	return SignFailed
}

// WasmHash 计算 wasm 的 SHA256（十六进制）
func WasmHash(wasmBytes []byte) string {
	sum := sha256.Sum256(wasmBytes)
	return hex.EncodeToString(sum[:])
}
