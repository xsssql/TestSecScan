package confType

// ============================================================
// FingerLibCache.go —— 扫描节点指纹库缓存（2026-10-24 自 scanFun 迁入）
// ============================================================
// 放在 confType 的原因：任务级 POC 过滤（scanVuln/webFingerprint.go）与独立指纹任务
// （scanFun/FingerTask.go）都要用同步下来的大库，而包依赖方向是 scanFun→scanVuln，
// 缓存放 confType 两边都能读、不引循环。confType 导入 webfingerprint 无环（共享底层包）。
//
// 库的唯一权威在控制器 finger_rule 表；节点只存缓存：
//   - 缓存文件：GetDIr()/ScanPack/Finger/lib.cache.json；
//   - TCP 连接成功后发 fingerLibCheck 上报 hash（scanFun/FingerLib.go），不一致控制器推全量库；
//   - 载荷 {Version,Hash,Vocab,Rules,Disabled[]}；Disabled 技术的规则在 ActiveRules 里被剔除。

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/TestSecTcpSec/webfingerprint"
)

// FingerLibSyncPayload 控制器下发的库载荷（与控制器 DbService.FingerLibSyncPayload 字段镜像）。
type FingerLibSyncPayload struct {
	Version  string          `json:"Version"`
	Hash     string          `json:"Hash"`
	Vocab    json.RawMessage `json:"Vocab"`
	Rules    json.RawMessage `json:"Rules"`
	Disabled []string        `json:"Disabled,omitempty"` // 禁用技术清单（据此过滤规则）
}

var errFingerLibEmpty = errors.New("指纹库载荷为空")

type fingerLibCache struct {
	mu      sync.RWMutex
	payload *FingerLibSyncPayload
	vocab   *webfingerprint.Vocab
	rules   *webfingerprint.RuleSet
	loaded  bool
}

var fingerLib fingerLibCache

// FingerLibCachePath 本地缓存文件路径（固定相对程序目录，无用户输入，无需路径净化）。
func FingerLibCachePath() string {
	return filepath.Join(GetDIr(), "ScanPack", "Finger", "lib.cache.json")
}

// fingerLibLoadFromDisk 首次访问时从磁盘加载（进程内一次）。
func fingerLibLoadFromDisk() {
	fingerLib.mu.Lock()
	defer fingerLib.mu.Unlock()
	if fingerLib.loaded {
		return
	}
	fingerLib.loaded = true
	raw, err := os.ReadFile(FingerLibCachePath())
	if err != nil {
		return // 无缓存：等 fingerLibCheck 拉取
	}
	if err := FingerLibApplyBytes(raw); err != nil {
		LogError(LogOption{LangKey: "scan.Finger-02"}, "", err)
	}
}

// FingerLibApplyBytes 解析明文库 JSON 并应用（替换内存引擎 + 落盘缓存）。
func FingerLibApplyBytes(jsonBytes []byte) error {
	var payload FingerLibSyncPayload
	if err := json.Unmarshal(jsonBytes, &payload); err != nil {
		return err
	}
	if len(payload.Vocab) == 0 || len(payload.Rules) == 0 {
		return errFingerLibEmpty
	}
	vocab, err := webfingerprint.LoadVocabFromBytes(payload.Vocab)
	if err != nil {
		return err
	}
	rules, err := webfingerprint.LoadRuleSetFromBytes(payload.Rules)
	if err != nil {
		return err
	}
	fingerLib.payload = &payload
	fingerLib.vocab = vocab
	fingerLib.rules = rules
	tmp := FingerLibCachePath() + ".tmp"
	if err := os.MkdirAll(filepath.Dir(tmp), 0755); err == nil {
		if err := os.WriteFile(tmp, jsonBytes, 0644); err == nil {
			_ = os.Rename(tmp, FingerLibCachePath())
		}
	}
	LogInfo(LogOption{LangKey: "scan.Finger-01"}, "", payload.Version, len(payload.Vocab), len(payload.Rules))
	return nil
}

// FingerLibApplyWire 处理控制器下发的 wire 载荷（gzip+AES，AES 密钥空=明文）。
func FingerLibApplyWire(enc []byte, aesKey string) error {
	jsonBytes, derr := fingerLibDecodeWire(enc, aesKey)
	if derr != nil {
		return derr
	}
	zr, err := gzip.NewReader(bytes.NewReader(jsonBytes))
	if err != nil {
		return err
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	fingerLib.mu.Lock()
	defer fingerLib.mu.Unlock()
	return FingerLibApplyBytes(plain)
}

// fingerLibDecodeWire 拆 wire 载荷：密文优先，GCM 解密失败时按"明文 gzip 帧"兜底。
// 控制器在不知道节点密钥时会退化为明文帧（pushFingerLibToNode 的 aesKey=="" 分支：
// fingerLibCheck 未带 Key、或 GUI 手动全推时节点尚未上报过密钥），此时节点带着本机
// POC 密钥走 GCM 必然认证失败——按 gzip 魔数（0x1f 0x8b）识别明文帧直接放行，否则
// 维持原解密错误。密文以 1f 8b 开头的概率仅 1/65536，即便撞上后续 gunzip 也会失败，
// 不会把坏密文误当明文库应用（2026-10-24 自愈加固）。
func fingerLibDecodeWire(enc []byte, aesKey string) ([]byte, error) {
	if aesKey != "" {
		plain, err := AesDecryptGCM(enc, []byte(aesKey))
		if err == nil {
			return plain, nil
		}
		if len(enc) >= 2 && enc[0] == 0x1f && enc[1] == 0x8b {
			return enc, nil // 明文 gzip 帧（控制器未知本节点密钥时的退化形态）
		}
		return nil, err
	}
	return enc, nil
}

// FingerLibCurrent 当前库状态：hash、词表、规则集（未同步返回空串 + nil，调用方回退内置库）。
func FingerLibCurrent() (string, *webfingerprint.Vocab, *webfingerprint.RuleSet) {
	fingerLibLoadFromDisk()
	fingerLib.mu.RLock()
	defer fingerLib.mu.RUnlock()
	if fingerLib.payload == nil {
		return "", nil, nil
	}
	return fingerLib.payload.Hash, fingerLib.vocab, fingerLib.rules
}

// FingerLibActiveRules 返回剔除 Disabled 技术后再编译的规则集（无禁用项时原样返回）。
func FingerLibActiveRules(rules *webfingerprint.RuleSet) *webfingerprint.RuleSet {
	fingerLib.mu.RLock()
	var disabled []string
	if fingerLib.payload != nil {
		disabled = fingerLib.payload.Disabled
	}
	fingerLib.mu.RUnlock()
	if len(disabled) == 0 {
		return rules
	}
	off := map[string]bool{}
	for _, id := range disabled {
		off[strings.ToLower(strings.TrimSpace(id))] = true
	}
	filtered := make([]*webfingerprint.MatchRule, 0, len(rules.Rules))
	for _, r := range rules.Rules {
		if !off[r.Tech] {
			filtered = append(filtered, r)
		}
	}
	raw, err := json.Marshal(map[string]any{"version": rules.Version, "rules": filtered})
	if err != nil {
		return rules
	}
	rs, err := webfingerprint.LoadRuleSetFromBytes(raw)
	if err != nil {
		return rules
	}
	return rs
}

// FingerLibResetForTest 清空进程内库缓存并删除磁盘缓存文件（仅供测试隔离：
// 联调用例种库后恢复，避免同包/后续测试进程拿到被污染的缓存；生产代码不得调用）。
// 磁盘缓存是可重建的派生数据，删除安全。
func FingerLibResetForTest() {
	fingerLib.mu.Lock()
	defer fingerLib.mu.Unlock()
	fingerLib.payload = nil
	fingerLib.vocab = nil
	fingerLib.rules = nil
	fingerLib.loaded = true // 阻止重读磁盘缓存
	_ = os.Remove(FingerLibCachePath())
}

// FingerLibHash 当前缓存库 hash（未加载为空）。
func FingerLibHash() string {
	h, _, _ := FingerLibCurrent()
	return h
}

// FingerLibShortVersion hash 前 8 位（日志用）。
func FingerLibShortVersion(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}
