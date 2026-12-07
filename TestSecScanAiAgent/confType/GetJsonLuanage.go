package confType

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================================
// 语言包模块（2026-09-18 新增，与 TestSecScanClient/confType、TestSecController/common 同构）
// ============================================================================
// AiAgent 此前**没有任何语言包机制**：日志文案一律是内联中文字面量，`GConf.Language`
// 字段虽已定义却从未被使用。本模块补齐与控制器/扫描节点一致的三件事：
//
//	1. `LangStr(key, default)` —— 按 LangKey 取文案，缺键时写入默认值并后台刷盘（自愈）；
//	2. `InitLang` / `ReloadLang` —— 启动加载 / 运行期热切换（GUI 切语言立即生效，无需重启）；
//	3. 语言包按代码命名 `AiConfig/<code>-ai.json`（cn → cn-ai.json、en → en-ai.json）。
//
// 设计要点（与另两端保持同一取向）：
//   - sync.RWMutex 读写分离：读多写少；
//   - 新 key 先写内存、由后台 goroutine 定期批量刷盘，避免高并发频繁 IO；
//   - 切换语言时原子替换整个 map，不打断在途读操作；
//   - **语言包缺失时回落默认语言，绝不静默造空包** —— 空包会被 `GetDefaultLang()` 写入的
//     中文默认值填满并刷盘，等于把英文包污染成中文包（控制器 3.172 踩过）。
//
// 与另两端唯一的差异：AiAgent 没有历史遗留的中文包文件名，故**不需要 `zh_CN` 别名**，
// 直接用 `<code>-ai.json`（扫描节点的 `zh_CN-scan.json` 是零引用死文件，不再沿用该命名）。
// ============================================================================

const (
	langPackSuffix  = "-ai.json"
	langDefaultCode = "cn" // 默认语言（与 GUI 的 DEFAULT_LOCALE、控制器一致）
)

// langStore 语言包存储结构
type langStore struct {
	mu      sync.RWMutex           // 读写锁：读多写少
	data    map[string]interface{} // 内存缓存
	path    string                 // 语言包文件路径
	file    string                 // 语言包文件名（仅用于日志/排障展示）
	dirty   bool                   // 是否有未持久化的新 key
	dirtyMu sync.Mutex             // 保护 dirty 标记
	once    sync.Once              // 保证刷盘 goroutine 只启动一次
}

var (
	// langInited InitLang 是否已成功加载过语言包（未加载时 getLang 会惰性登记中文默认值）
	langInited atomic.Bool
	// langLazyDone 保证惰性登记只发生一次（用 CAS 而非 sync.Once：Once 不可重入，会死锁）
	langLazyDone atomic.Bool
)

var lang = &langStore{
	data: make(map[string]interface{}), // 防止 InitLang 未调用时写入 nil map 崩溃
}

// LangDefaultCode 默认语言代码（cn）。语言未知/非法/语言包缺失都回落到它。
func LangDefaultCode() string { return langDefaultCode }

// IsSafeLangCode 校验语言代码（防路径穿越）。
// 只允许字母/数字/下划线/连字符，长度 1~16：足以覆盖 cn / en / zh_TW / pt-BR，
// 同时天然排除 `.`、`/`、`\` 等可构造 `../` 的字符。
func IsSafeLangCode(code string) bool {
	c := strings.TrimSpace(code)
	if c == "" || len(c) > 16 {
		return false
	}
	for _, r := range c {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

// LangPackFile 把语言代码解析为语言包文件名（cn → cn-ai.json、en → en-ai.json）。
// 代码非法时返回空串（调用方据此回落默认语言）。
// **不做整体小写化**：带地区后缀的包按惯例保留大小写（与 GUI 的 `zh-TW.json` 一致），
// 小写化会拼出 Linux 上不存在的文件名。
func LangPackFile(code string) string {
	c := strings.TrimSpace(code)
	if !IsSafeLangCode(c) {
		return ""
	}
	return c + langPackSuffix
}

// LangPackPath 语言包完整路径（dir 为程序根目录，通常是 GetDIr()）。
func LangPackPath(dir, code string) string {
	f := LangPackFile(code)
	if f == "" {
		f = langDefaultCode + langPackSuffix
	}
	return dir + "AiConfig/" + f
}

// CurrentLangFile 当前已加载的语言包文件名（未初始化时为空串），供日志/排障展示。
func CurrentLangFile() string {
	lang.mu.RLock()
	defer lang.mu.RUnlock()
	return lang.file
}

// LoadLangByCode 按语言代码加载语言包，返回实际加载的文件名。
// 语义（"永不把日志搞成空文案，也永不污染其它语言包"）：
//  1. 代码非法或目标包文件不存在 → **回落默认语言包**（cn）；
//  2. 回落是有意为之：`InitLang` 对不存在的文件会**创建空包**，空包随后会被
//     `GetDefaultLang()` 写入全部中文默认值并刷盘 —— 等于把英文包变成中文包。
//
// 2026-09-19：解析出路径后先走 `EnsurePackFile` 做"本地文件就绪"（缺失写出内嵌包 /
// 版本落后合并回写 / 版本一致不动 / 非内置语言不碰），再把结果装进内存。见 LangPackFile.go。
// 2026-09-19 二次修正（真机场景）：**回落默认语言前要先看内嵌包**。原逻辑是"磁盘没有该语言的
// 文件 → 直接回落默认语言"，于是全新节点上用户选了 `en` 也会被中文包顶替——而程序明明内嵌了
// 英文包。现在：该语言**有内嵌包**就保留该语言（由 EnsurePackFile 把内嵌包写出来）；只有
// 既没内嵌、磁盘也没有（用户自加语言或非法代码）才回落默认语言。
func LoadLangByCode(dir, code string) (string, error) {
	if LangPackFile(code) == "" {
		code = langDefaultCode // 非法代码（含路径穿越）→ 按默认语言处理
	}
	defPath := dir + "AiConfig/" + langDefaultCode + langPackSuffix
	path := LangPackPath(dir, code)
	if path != defPath {
		if _, err := os.Stat(path); err != nil {
			if _, hasEmbedded := langPackEmbedded(code); !hasEmbedded {
				// 既无内嵌包、磁盘也没有 → 回落默认语言（否则会造空包并被中文默认值污染）
				path, code = defPath, langDefaultCode
			}
		}
	}
	return filepath.Base(path), loadLangWithEnsure(path, code)
}

// loadLangWithEnsure 就绪本地语言包文件并装入内存。
//
// 注意 `code` 传的是**请求的语言代码**：非内置语言（用户自加包）时
// `EnsurePackFile` 返回 nil → 走原逻辑读文件，程序绝不改写用户的包。
func loadLangWithEnsure(path, code string) error {
	content, action, ensureErr := EnsurePackFile(path, code)
	if ensureErr != nil {
		// 写盘失败不阻断启动（只读目录部署也要能用）：记一条警告，继续用内存合并视图
		LogWarn(LogOption{LangKey: "ai.LangPack-02"}, "语言包写盘失败（已改用内存合并视图继续）：%s err=%v",
			filepath.Base(path), ensureErr)
	}
	if content == nil {
		return InitLang(path) // 非内置语言：按原逻辑读文件
	}
	if err := initLangData(path, content); err != nil {
		return err
	}
	if action == PackActionWritten || action == PackActionMerged {
		// 只在真的动过文件时记日志：版本一致（skipped）静默，避免每次启动刷屏
		LogInfo(LogOption{LangKey: "ai.LangPack-01"}, "语言包已就绪：%s（动作=%s）",
			filepath.Base(path), action)
	}
	return nil
}

// InitLang 初始化/切换语言包，filePath 为 JSON 文件路径。
func InitLang(filePath string) error {
	// 文件不存在时自动创建空 JSON 文件（仅默认语言包会走到这里，见 LoadLangByCode）
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		if werr := os.WriteFile(filePath, []byte("{}\n"), 0644); werr != nil {
			return fmt.Errorf("lang: create %s: %w", filePath, werr)
		}
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("lang: read %s: %w", filePath, err)
	}
	return initLangData(filePath, raw)
}

// initLangData 把语言包内容装进内存（filePath 仅用于记录路径与刷盘目标）。
//
// 单独抽出来是因为内容**不一定来自该文件**：`LoadLangByCode` 传的是"内嵌 ∪ 磁盘"的
// 合并视图（见 LangPackFile.go），此时磁盘上那份可能尚未（或无法）回写。
func initLangData(filePath string, raw []byte) error {
	data := make(map[string]interface{})
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("lang: parse %s: %w", filePath, err)
	}

	lang.mu.Lock()
	lang.data = data
	lang.path = filePath
	lang.file = filepath.Base(filePath)
	lang.dirty = false
	lang.mu.Unlock()
	langInited.Store(true)

	// 后台定时刷盘（仅在有新 key 时才写磁盘）。
	// sync.Once：切换语言会再次走 InitLang，若每次都 `go flushLoop(...)` 会**每次泄漏一个
	// 常驻 ticker goroutine**（控制器/扫描节点都踩过这个坑，这里一次做对）。
	lang.once.Do(func() {
		go lang.flushLoop(30 * time.Second)
	})
	return nil
}

// ReloadLang 切换/重新加载语言包文件，线程安全。GUI 切语言时调用。
func ReloadLang(filePath string) error {
	return InitLang(filePath)
}

// LangStr 获取语言包字符串。key 支持点分路径（如 "ai.Session-01"）。
// 若 key 不存在，写入 defaultVal 到内存缓存并标记脏数据，后台定时刷盘。
func LangStr(key string, defaultVal string) string {
	v, _ := getLang(key, defaultVal)
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// getLang 内部实现，返回原始 interface{} 值
func getLang(key string, defaultVal interface{}) (interface{}, error) {
	// ---- 快路径：只读锁 ----
	lang.mu.RLock()
	val, err := walkLangMap(lang.data, strings.Split(key, "."))
	lang.mu.RUnlock()
	if err == nil {
		return val, nil
	}

	// ---- 惰性登记（2026-09-18）----
	// 语言表从未初始化时（**单测环境**不跑 `InitLanguagePack`），先登记一遍中文默认值。
	// 否则 `LangStr(key, key)` 会把**裸键**当文案返回 —— 表现为日志/事件文案显示
	// `ai.llm_failure-01`（真机不会，因为启动时已登记；但单测与"忘了初始化"的场景会）。
	//
	// ⚠️ 这里**不能用 sync.Once**：GetDefaultLang() 内部逐条调 LangStr → 重入 getLang，
	// 而 Once.Do 在同一 goroutine 重入会**死锁**（踩过：go test ./aiAgent/ 挂到 600s 超时）。
	// 用 CAS 做「仅一次」标记：抢到的 goroutine 执行登记，重入时 CAS 返回 false 直接跳过。
	if langLazyDone.CompareAndSwap(false, true) && !langInited.Load() {
		GetDefaultLang()
	}

	// ---- 慢路径：写锁，插入默认值 ----
	lang.mu.Lock()
	val, err2 := walkLangMap(lang.data, strings.Split(key, "."))
	if err2 == nil {
		lang.mu.Unlock()
		return val, nil
	}
	if lang.data == nil { // 兜底：InitLang 未调用时 data 为 nil
		lang.data = make(map[string]interface{})
	}
	setNestedLangKey(lang.data, strings.Split(key, "."), defaultVal)
	lang.mu.Unlock()

	lang.dirtyMu.Lock()
	lang.dirty = true
	lang.dirtyMu.Unlock()

	return defaultVal, nil
}

// SetLang 手动设置语言包键值，并标记脏数据等待刷盘。
func SetLang(key string, val interface{}) {
	lang.mu.Lock()
	setNestedLangKey(lang.data, strings.Split(key, "."), val)
	lang.mu.Unlock()

	lang.dirtyMu.Lock()
	lang.dirty = true
	lang.dirtyMu.Unlock()
}

// FlushLang 立即将内存语言包刷盘，程序退出时调用。
func FlushLang() error {
	return lang.flush()
}

// ---------------------- 内部工具 ----------------------

func walkLangMap(m map[string]interface{}, keys []string) (interface{}, error) {
	var cur interface{} = m
	for _, k := range keys {
		mp, ok := cur.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("not a map at key %q", k)
		}
		cur, ok = mp[k]
		if !ok {
			return nil, fmt.Errorf("key %q not found", k)
		}
	}
	return cur, nil
}

func setNestedLangKey(m map[string]interface{}, keys []string, val interface{}) {
	cur := m
	for i, k := range keys {
		if i == len(keys)-1 {
			cur[k] = val
			return
		}
		if next, ok := cur[k].(map[string]interface{}); ok {
			cur = next
		} else {
			newMap := make(map[string]interface{})
			cur[k] = newMap
			cur = newMap
		}
	}
}

// flush 将内存数据写入文件
func (s *langStore) flush() error {
	s.dirtyMu.Lock()
	if !s.dirty {
		s.dirtyMu.Unlock()
		return nil
	}
	s.dirty = false
	s.dirtyMu.Unlock()

	s.mu.RLock()
	raw, err := json.MarshalIndent(s.data, "", "  ")
	path := s.path
	s.mu.RUnlock()

	if err != nil {
		return fmt.Errorf("lang: marshal: %w", err)
	}
	if path == "" {
		return nil // 未 InitLang：无处可写，不报错
	}
	if err = os.WriteFile(path, raw, 0644); err != nil {
		s.dirtyMu.Lock()
		s.dirty = true // 写失败，重新标记脏以便下次重试
		s.dirtyMu.Unlock()
		return fmt.Errorf("lang: write %s: %w", path, err)
	}
	return nil
}

// flushLoop 后台定时刷盘 goroutine
func (s *langStore) flushLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		if err := s.flush(); err != nil {
			fmt.Printf("[lang] flush error: %v\n", err)
		}
	}
}
