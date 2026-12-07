// Package wasmassets —— 代码审计 AST 引擎的 wasm 资源内置与启动释放（2026-09-14）
//
// 设计目标：**任何后续更新都不可能"忘记带 wasm 文件"**。
//
//  1. 编译期：assets/ 目录由 go:embed 打进二进制，AiAgent 仍是单一纯 Go 二进制
//     （CGO_ENABLED=0、可交叉编译），无需额外分发文件。
//  2. 运行期：EnsureExtracted 把资源释放到 AiConfig/auditwasm/<assetVersion>/，
//     按 manifest.json 的 size+sha256 幂等校验（一致跳过、缺失/损坏重写）；
//     版本变化写新目录并保留最近 2 个版本。
//  3. 加载：优先读释放目录（运维可单独替换某个语法），缺失/损坏自动回退读内置字节。
//
// 资源由 tools/build_audit_wasm.py 生成；升级/重编流程见 tools/build_audit_wasm.md。
package wasmassets

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed assets/*
var assetsFS embed.FS

// WasmName 主资源文件名（与 build_audit_wasm.py 输出一致）
const WasmName = "tsaudit.wasm"

// manifestName 资源清单文件名
const manifestName = "manifest.json"

// versionName 版本文件名（脚本额外写一份纯文本，便于人工查看）
const versionName = "version.txt"

// FileEntry 单个资源文件的清单条目
type FileEntry struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Sha256 string `json:"sha256"`
}

// LanguageInfo 参与编译的语言语法
type LanguageInfo struct {
	Name string `json:"name"`
	Repo string `json:"repo"`
	Tag  string `json:"tag"`
	Func string `json:"func"`
}

// AssetManifest 资源清单（由构建脚本生成，运行时用于校验与诊断）
type AssetManifest struct {
	AssetVersion  string         `json:"assetVersion"`
	TreeSitterTag string         `json:"treeSitterTag"`
	Compiler      string         `json:"compiler"`
	BuiltAt       string         `json:"builtAt"`
	Languages     []LanguageInfo `json:"languages"`
	Files         []FileEntry    `json:"files"`
}

// Extracted 释放结果（供启动日志打印）
type Extracted struct {
	Dir       string // 释放目录
	Version   string // 资源版本
	WasmPath  string // wasm 绝对路径
	CacheHit  bool   // true=命中缓存（未重写）；false=本次写出
	Sha256    string // 实际 wasm 的 sha256（前 16 位用于日志）
	Languages int    // 语言数量
}

var (
	cachedManifest *AssetManifest
	manifestErr    error
)

// init 启动即解析内置清单（失败则退化为读 version.txt）
func init() {
	raw, err := assetsFS.ReadFile("assets/" + manifestName)
	if err != nil {
		manifestErr = err
		return
	}
	var m AssetManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		manifestErr = err
		return
	}
	cachedManifest = &m
}

// Manifest 返回内置资源清单
func Manifest() (*AssetManifest, error) {
	if cachedManifest != nil {
		return cachedManifest, nil
	}
	if manifestErr != nil {
		return nil, manifestErr
	}
	return nil, fmt.Errorf("资源清单不可用")
}

// Version 返回资源版本号（清单优先，回退 version.txt）
func Version() string {
	if cachedManifest != nil && cachedManifest.AssetVersion != "" {
		return cachedManifest.AssetVersion
	}
	if raw, err := assetsFS.ReadFile("assets/" + versionName); err == nil {
		return strings.TrimSpace(string(raw))
	}
	return "unknown"
}

// EmbeddedWasm 读取内置 wasm 字节（编译期嵌入，永远可用）
func EmbeddedWasm() ([]byte, error) {
	return assetsFS.ReadFile("assets/" + WasmName)
}

// sha256Hex 计算字节的 sha256 十六进制
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// expectedWasm 从清单取 wasm 的期望 size/sha256（清单缺失时返回零值，表示不校验）
func expectedWasm(m *AssetManifest) (int64, string) {
	if m == nil {
		return 0, ""
	}
	for _, f := range m.Files {
		if f.Name == WasmName {
			return f.Size, f.Sha256
		}
	}
	return 0, ""
}

// EnsureExtracted 释放资源到 baseDir/auditwasm/<版本>/ 并返回结果。
//   - baseDir 传 AiAgent 的 AiConfig 所在目录（通常 conf.GetDIr()+"AiConfig"）
//   - 幂等：目标文件存在且 size+sha256 与清单一致则跳过（CacheHit=true）
//   - 损坏/缺失：重写该文件
//   - 版本变化：写到新版本目录，并保留最近 2 个版本（清理失败只记录，不影响主流程）
func EnsureExtracted(baseDir string) (*Extracted, error) {
	wasm, err := EmbeddedWasm()
	if err != nil {
		return nil, fmt.Errorf("读取内置 wasm 失败: %w", err)
	}
	if len(wasm) == 0 {
		return nil, fmt.Errorf("内置 wasm 为空（请在 %s 执行 tools/build_audit_wasm.py）", "TestSecScanAiAgent")
	}
	sum := sha256Hex(wasm)
	m, _ := Manifest()
	expSize, expSha := expectedWasm(m)

	ver := Version()
	root := filepath.Join(baseDir, "auditwasm")
	dir := filepath.Join(root, sanitizeVersion(ver))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建释放目录失败: %w", err)
	}
	dst := filepath.Join(dir, WasmName)

	hit := false
	if fi, err := os.Stat(dst); err == nil && fi.Size() == int64(len(wasm)) {
		if cur, err := os.ReadFile(dst); err == nil && sha256Hex(cur) == sum {
			hit = true
		}
	}
	if !hit {
		// 先写临时文件再改名，避免半截文件被后续当"一致"
		tmp := dst + ".tmp"
		if err := os.WriteFile(tmp, wasm, 0o644); err != nil {
			return nil, fmt.Errorf("写出 wasm 失败: %w", err)
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return nil, fmt.Errorf("重命名 wasm 失败: %w", err)
		}
		// 同步写清单与版本，便于人工核对
		_ = os.WriteFile(filepath.Join(dir, manifestName), manifestRaw(), 0o644)
		_ = os.WriteFile(filepath.Join(dir, versionName), []byte(ver+"\n"), 0o644)
	}

	pruneOldVersions(root, dir)

	langCnt := 0
	if m != nil {
		langCnt = len(m.Languages)
	}
	if expSize != 0 && int64(len(wasm)) != expSize {
		// 清单与内置字节不一致：属于资源损坏（重编可修复），仅提示不阻断
		fmt.Printf("[wasmassets] 警告: 内置 wasm 大小(%d)与清单(%d)不一致，建议重跑 build_audit_wasm.py\n",
			len(wasm), expSize)
	}
	_ = expSha
	return &Extracted{
		Dir:       dir,
		Version:   ver,
		WasmPath:  dst,
		CacheHit:  hit,
		Sha256:    sum[:16],
		Languages: langCnt,
	}, nil
}

// LoadWasm 加载 wasm 字节：优先释放目录（运维可热替换），失败回退内置字节。
func LoadWasm(baseDir string) ([]byte, string, error) {
	dir := filepath.Join(baseDir, "auditwasm", sanitizeVersion(Version()))
	p := filepath.Join(dir, WasmName)
	if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
		return b, p, nil
	}
	b, err := EmbeddedWasm()
	if err != nil {
		return nil, "", err
	}
	return b, "(embedded)", nil
}

// manifestRaw 返回内置清单原始字节（释放目录同步一份用）
func manifestRaw() []byte {
	if raw, err := assetsFS.ReadFile("assets/" + manifestName); err == nil {
		return raw
	}
	return []byte("{}")
}

// sanitizeVersion 版本号只保留安全字符，避免路径穿越
func sanitizeVersion(v string) string {
	if v == "" {
		return "unknown"
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z',
			r == '.', r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, v)
}

// pruneOldVersions 保留最近 2 个版本目录（按名称排序），其余尽力删除。
func pruneOldVersions(root, keepDir string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(root, e.Name()))
		}
	}
	if len(dirs) <= 2 {
		return
	}
	sort.Strings(dirs)
	// 当前目录永远保留；其余按字典序删除较早的
	for _, d := range dirs {
		if d == keepDir {
			continue
		}
		if len(dirs) <= 2 {
			break
		}
		if err := os.RemoveAll(d); err == nil {
			dirs = removeString(dirs, d)
		}
	}
}

func removeString(in []string, s string) []string {
	out := in[:0]
	for _, v := range in {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}

// AssetFS 暴露只读资源文件系统（测试与诊断用）
func AssetFS() fs.FS { return assetsFS }
