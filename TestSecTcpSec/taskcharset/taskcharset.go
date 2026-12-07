// Package taskcharset —— 任务级「页面编码」的统一实现（三端共享子包，2026-10-11 新增）
//
// 背景：GUI「新建 Web 任务 > 高级设置 > 页面编码」此前是**空壳** —— 字段存在、能落库、能随任务
// 下发给扫描节点，但从控制器到扫描节点、AiAgent 的**任何扫描逻辑都没有读过它**：POC 请求体一律
// 以 UTF-8 字节直发（`T.ToHttpRequest(..., []byte(renderedBody), ...)`），响应匹配一律
// `strings.Contains(string(resp.Body), pattern)` 做**字节级**比较。于是对 GBK 站点：
//
//   - POC 里的中文 payload 以 UTF-8 字节发出 ⇒ 目标按 GBK 解码后是乱码 ⇒ 注入/POC 失效；
//   - 响应是 GBK 字节（非法 UTF-8 序列），与 UTF-8 的中文期望串**永远匹配不上** ⇒ 命中判定失效；
//   - 「全局扫描过滤规则」里的中文关键字同理失效（`scanfilter.matchOne` 是字节级
//     `strings.ToLower` + `Contains`）。
//
// 本包把这件事收敛成**一个口径**：内部一律 UTF-8，只在**边界**按目标站点编码转换。
//
//	请求边界：Encode(utf8 文本) → 站点字节（send 前）
//	响应边界：Decode(站点字节)  → utf8 文本（匹配前）
//
// 三端共用（控制器 / 扫描节点 / AiAgent 均已 `replace github.com/xsssql/TestSecScan/TestSecTcpSec
// => ../TestSecTcpSec`，故新增本子包**无需改任何消费端 go.mod**）。
//
// 口径（2026-10-11 与用户确认）：
//  1. `Auto`（含空值）= 自动识别：按响应头 `Content-Type` charset → HTML `<meta charset>` 探测，
//     **站点首次确定后本任务内固定**（避免同一站点逐包抖动，否则同一条 POC 会时而命中时而漏报）；
//     探测不确定时**兜底 UTF-8**，且**不固定**（给后续响应留出探测机会）。
//  2. 显式编码（GBK / GB18030 / Big5 / Shift_JIS …）= 固定用该编码做提交与匹配。
//  3. `UTF-8` / `ASCII` / 无法识别的编码名 = **恒等**（不经过任何 transform，逐字节零改动）——
//     保证「UTF-8 站点行为与历史完全一致」这条底线。
//
// ★ 恒等路径必须零开销且零语义变化：`Encode` 直接返回 `[]byte(str)`、`Decode` 直接
// `string(b)`，不做 transform、不做错误兜底分支。任何"顺手统一走 transform"的改动
// 都会让绝大多数站点（UTF-8）平白多一次失败点。
//
// ★ 为什么是"任务级单值"而不是"按 host 分别记录"：一个任务可能勾选多个域名，但
// 「站点首次确定后本任务内固定」是定稿口径 —— 多值会让同一份 POC 在不同 host 间
// 用不同编码，出问题极难定位。单值 + 明确的日志（ResolvedName）更好排查。
package taskcharset

import (
	"bytes"
	"mime"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/transform"
)

// Mode 编码模式
type Mode int

const (
	// ModeIdentity UTF-8 恒等：不做任何转换（历史行为，零开销）
	ModeIdentity Mode = iota
	// ModeFixed 固定编码：按指定编码编码 / 解码
	ModeFixed
	// ModeAuto 自动识别：按响应探测，探测到后任务内固定；探不到按 UTF-8
	ModeAuto
)

// AutoName 自动识别（GUI 下拉里的 `Auto`；大小写不敏感，空值等价）
const AutoName = "auto"

// OnUnsupported 遇到无法识别的编码名时的回调（可选）。
//
// 语义是"**降级为 UTF-8 恒等**"，不是失败 —— 但降级必须留下痕迹，否则
// 「用户选了某个编码却仍按 UTF-8 跑」这种静默退化没人能发现（本项目红线：
// `catch {}` 式静默是刻意降噪，代价是"完全无声"）。
//
// 只对每个 Set 触发一次；宿主（节点 / AiAgent）各自设置自己的打日志实现。
var OnUnsupported func(spec string)

// Set 一个任务的字符集设置（并发安全；扫描引擎是多 goroutine 的）
type Set struct {
	mu    sync.RWMutex
	spec  string            // 原始设置值（仅日志与展示用）
	mode  Mode              //
	enc   encoding.Encoding // ModeFixed 时有效
	got   string            // ModeAuto：已探测并固定的编码名（"" = 尚未确定）
	unsup bool              // 设置值无法识别（已回调过一次）
}

// identity 全进程共享的恒等实例（Get 找不到任务时返回它，保证调用方永远不用判 nil）
var identity = &Set{spec: "utf-8", mode: ModeIdentity}

// Identity 返回恒等实例（UTF-8，不做任何转换）
func Identity() *Set { return identity }

// New 由任务级设置值构造 Set。永不返回 nil。
//
// spec 取值来自任务 `PageEncoding` 字段，例如 "" / "auto" / "Auto" / "UTF-8" /
// "GBK" / "GB18030" / "Big5" / "Shift_JIS" / "ISO-8859-1(Raw)"（GUI 下拉带括号后缀）。
func New(spec string) *Set {
	s := &Set{spec: strings.TrimSpace(spec), mode: ModeIdentity}
	name := cleanName(s.spec)

	switch {
	case name == "" || strings.EqualFold(name, AutoName):
		s.mode = ModeAuto
	case isUTF8Name(name):
		// 恒等：不做任何 transform（含 ASCII —— ASCII 是 UTF-8 的子集，逐字节一致）
		s.mode = ModeIdentity
	default:
		if enc := lookupEncoding(name); enc != nil {
			s.mode = ModeFixed
			s.enc = enc
		} else {
			// 不认识的编码名 ⇒ 降级 UTF-8 恒等，并回调一次让宿主打日志
			s.mode = ModeIdentity
			s.unsup = true
			if OnUnsupported != nil {
				OnUnsupported(s.spec)
			}
		}
	}
	return s
}

// Mode 返回当前模式
func (s *Set) Mode() Mode {
	if s == nil {
		return ModeIdentity
	}
	return s.mode
}

// Spec 返回原始设置值
func (s *Set) Spec() string {
	if s == nil {
		return ""
	}
	return s.spec
}

// Unsupported 该设置值是否无法识别（已降级为恒等）
func (s *Set) Unsupported() bool { return s != nil && s.unsup }

// IsIdentity 是否**静态恒等**（UTF-8 / ASCII / 未识别）。
//
// ★ 不要拿它当"字节安全"的判据：`Auto` 在尚未探测到声明时也不动字节，但模式不是恒等
// —— 一旦探测到 charset 就会开始转换。要判"这次会不会改写字节"，看实际返回值即可。
func (s *Set) IsIdentity() bool {
	return s == nil || s.mode == ModeIdentity
}

// Encode 把内部 UTF-8 文本转成**目标站点字节**（用于发送）。
//
// 恒等模式（UTF-8 站点 / 未识别）→ 直接 `[]byte(str)`，零转换。
// Auto 模式尚未探明站点编码时按 UTF-8 处理（发现之前的请求只能如此）。
//
// ★ 只对「文本」转码：**非法 UTF-8 的 Go 字符串不是文本，而是已经被还原成原始字节的载荷**
// —— 典型来源是 POC 模板里的 `hexDecode(...)` / `unquote(PK\x03\x04…)`（二进制上传、
// 图片马、`\x00` 截断串，见 `scanVuln/yamlBinaryBody_test.go`），以及 AI 用
// `body_hex` / `body_b64` 传进来的二进制体。这类内容**原样发送**：
// 再按站点编码转一次就是二次编码，会把载荷打坏（GBK 编码器会把非法序列换成 `?`/U+FFFD）。
//
// 判据与 `Decode` 的兜底**对称**：看不懂就别动 —— 两者都不允许让内容变得更糟。
// 纯 ASCII 天然是合法 UTF-8，且所有 ASCII 兼容编码对 ASCII 都是恒等，无副作用。
func (s *Set) Encode(str string) []byte {
	if s == nil || str == "" {
		return []byte(str)
	}
	enc, passthrough := s.effective()
	if passthrough {
		return []byte(str)
	}
	if !utf8.ValidString(str) {
		return []byte(str)
	}
	out, _, err := transform.Bytes(enc.NewEncoder(), []byte(str))
	if err != nil {
		// 目标编码表示不了某些字符（例如 GBK 装不下的 emoji）：**原样发 UTF-8**，
		// 而不是发一个被替换成 '?' 的残缺体 —— 后者会让 payload 语义悄悄改变。
		return []byte(str)
	}
	return out
}

// Decode 把**站点字节**转成内部 UTF-8 文本（用于匹配 / 提取 / 落上下文）。
//
// 只按**已确定**的编码解码，不做探测（探测走 DecodeDetect，避免"每次匹配都重新嗅探"）。
//
// ★ 只接受**可逆**的解码结果：解出来的文本必须能编回**同一串字节**，否则退回原始字节视图。
//
// 为什么必须这样判（而不是"看有没有替换符"或"看有没有报错"）：真机实测，
// `GBK` 解码器对二进制体**既不报错、也不产生 U+FFFD** ——
// PNG 头 `89 50 4E 47 0D 0A 1A 0A` 被静默解成 `塒NG\r\n\x1a\n`（`89 50` 被当成一个汉字）。
// 于是"响应是图片/压缩包"这件事在上下文里被永久改写成一段看起来很正常的中文，
// 而 `{{resp:N:body}}` 取出来再发出去就是另一回事了 —— 静默、且极难查。
//
// 可逆性判据把结论收敛成两种，都不坏：
//   - 可逆 ⇒ 该文本无论如何被再次编码，出来的都是**原字节**（`Encode(Decode(x)) == x` 恒成立）；
//   - 不可逆 ⇒ 这不是该编码的文本，原样保留字节（绝不返回空串，至少 ASCII 部分仍可匹配）。
func (s *Set) Decode(b []byte) string {
	if s == nil || len(b) == 0 {
		return string(b)
	}
	enc, passthrough := s.effective()
	if passthrough {
		return string(b)
	}
	out, _, err := transform.Bytes(enc.NewDecoder(), b)
	if err != nil {
		// 解码失败（截断的多字节序列等）：退回原始字节的字符串视图 ——
		// 至少保留 ASCII 部分可匹配，绝不返回空串。
		return string(b)
	}
	if back, _, berr := transform.Bytes(enc.NewEncoder(), out); berr != nil || !bytes.Equal(back, b) {
		return string(b)
	}
	return string(out)
}

// DecodeDetect 解码；在自动识别模式下先用 (contentType, body) 探测站点编码并**固定**。
//
// contentType 传响应头里的 `Content-Type` 值（可为空，此时只看 HTML `<meta charset>` / BOM）。
// 探测确定（响应头 / meta / BOM 任一明确声明）⇒ 固定并本次即按它解码；
// 探测不确定 ⇒ 按 UTF-8（原样返回字节）**且不固定**。
func (s *Set) DecodeDetect(contentType string, b []byte) string {
	if s == nil || len(b) == 0 {
		return string(b)
	}
	if s.mode == ModeAuto {
		s.detect(contentType, b)
	}
	return s.Decode(b)
}

// detect 自动识别：**只在探测确定时**固定，随后整任务复用。
//
// 稳定的关键：一旦固定，后续**不再重新探测** —— 否则同一站点不同页面
// （有的带 meta、有的不带）会让编码逐包抖动，同一份 POC 时而命中时而漏报。
func (s *Set) detect(contentType string, b []byte) {
	s.mu.RLock()
	fixed := s.got != ""
	s.mu.RUnlock()
	if fixed {
		return
	}
	name, ok := Sniff(contentType, b)
	if !ok || name == "" {
		return // 没有明确声明 ⇒ 不固定，留待后续响应
	}
	if !isUTF8Name(name) && lookupEncoding(name) == nil {
		// 声明了一个我们不认识的编码：固定它没有意义（effective 仍会 passthrough），
		// 而且会挡住后续可能出现的、能识别的声明。不固定。
		return
	}
	s.mu.Lock()
	if s.got == "" {
		s.got = name
	}
	s.mu.Unlock()
}

// Sniff 探测站点编码 —— **只认"明确声明"**，不做任何猜测。
//
// 顺序（与浏览器一致）：① 响应头 `Content-Type` 的 charset 参数 → ② BOM →
// ③ 页面前 1024 字节里的 `<meta charset=…>` / `<meta http-equiv=Content-Type content="…charset=…">`。
//
// ★ 为什么不用 `x/net/html/charset.DetermineEncoding` 的 `certain` 返回值：
// 它对 **meta 探测返回 certain=false**（只有 BOM 与响应头才是 true），
// 而 meta 恰恰是中文老站最常见的声明方式。照 `certain` 判断会把它们全部漏掉，
// 表现为"Auto 对 GBK 站点毫无作用"——一个非常难查的静默失效。
//
// ★ 为什么不做"猜"（例如按 UTF-8 有效性 / windows-1252 兜底）：
// 猜错会**无差别改写**所有未声明编码站点的字节，比不转换更糟。
// 探不到就交给调用方兜底 UTF-8，并且**不固定**（给后续响应留机会）。
func Sniff(contentType string, body []byte) (name string, ok bool) {
	if cs := charsetFromContentType(contentType); cs != "" {
		return cs, true
	}
	head := body
	if len(head) > sniffWindow {
		head = head[:sniffWindow]
	}
	switch {
	case bytes.HasPrefix(head, bomUTF8):
		return "utf-8", true
	case bytes.HasPrefix(head, bomUTF16LE):
		return "utf-16le", true
	case bytes.HasPrefix(head, bomUTF16BE):
		return "utf-16be", true
	}
	if m := metaCharsetRe.FindSubmatch(head); len(m) > 1 {
		return string(m[1]), true
	}
	return "", false
}

// sniffWindow HTML5 规定编码声明只在前 1024 字节内有效
const sniffWindow = 1024

var (
	bomUTF8    = []byte{0xEF, 0xBB, 0xBF}
	bomUTF16LE = []byte{0xFF, 0xFE}
	bomUTF16BE = []byte{0xFE, 0xFF}

	// 同时覆盖 `<meta charset="gbk">` 与 `<meta http-equiv="Content-Type" content="text/html; charset=gbk">`
	metaCharsetRe = regexp.MustCompile(`(?is)<meta[^>]{0,512}?charset\s*=\s*["']?\s*([a-z0-9_][a-z0-9_\-.:]{0,40})`)

	// Content-Type 解析失败时的兜底（真实世界的头经常带多余内容）
	contentTypeCharsetRe = regexp.MustCompile(`(?i)\bcharset\s*=\s*"?\s*([a-z0-9_][a-z0-9_\-.:]{0,40})`)
)

// charsetFromContentType 从响应头 Content-Type 里取 charset 参数
func charsetFromContentType(contentType string) string {
	ct := strings.TrimSpace(contentType)
	if ct == "" {
		return ""
	}
	if _, params, err := mime.ParseMediaType(ct); err == nil {
		if cs, ok := params["charset"]; ok {
			if cs = strings.TrimSpace(cs); cs != "" {
				return cs
			}
		}
		return ""
	}
	// ParseMediaType 失败：正则兜底（宁可多认一个头，也别整体失效）
	if m := contentTypeCharsetRe.FindStringSubmatch(ct); len(m) > 1 {
		return m[1]
	}
	return ""
}

// Passthrough 当前是否**不做任何转换**（Encode/Decode 会原样返回）。
//
// 这是调用方要的判据：需要"先问一句再决定要不要动这些字节"的地方（如 URL 的百分号
// 编码）用它来判断，而不是用 `IsIdentity()`（后者只看模式，Auto 未探明时也为 false）。
//
// ★★ 但**不要**拿它决定"要不要解码"（2026-10-11 实测踩到）：
//
//	Auto 尚未探明时 `Passthrough()` **也是 true**，于是
//	`if cs.Passthrough() { return string(resp.Body) }` 会把 `DecodeDetect` 整个短路掉
//	—— **探测永远不会发生**，自动识别静默退化成 UTF-8，而日志、界面全部正常。
//	入站（解码）一律直接调 `DecodeDetect`，或至少把短路条件写成
//	`cs.Passthrough() && !cs.NeedsDetect()`。
//	出站（编码）用 `Passthrough()` 判断是**对的**：还没探明站点编码时只能按 UTF-8 发。
func (s *Set) Passthrough() bool {
	if s == nil {
		return true
	}
	_, pt := s.effective()
	return pt
}

// NeedsDetect 是否**还需要为自动识别探测一次**（仅 Auto 且尚未探明时为 true）。
//
// 与 `Passthrough()` 配对使用，专治上面那段注释里的坑：
//
//	cs.Passthrough() && !cs.NeedsDetect()  ⇒ 可以安全短路（恒等/固定编码/已探明的 Auto）
//	cs.Passthrough() &&  cs.NeedsDetect()  ⇒ 必须进去探一次（Auto 首响）
//
// 恒等（UTF-8/ASCII/未识别）与固定编码（GBK 等）永远返回 false —— 它们没有"待探测"这回事。
func (s *Set) NeedsDetect() bool {
	if s == nil || s.mode != ModeAuto {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.got == ""
}

// effective 返回"当前实际生效的编码"；passthrough=true 表示不做转换
func (s *Set) effective() (enc encoding.Encoding, passthrough bool) {
	switch s.mode {
	case ModeFixed:
		return s.enc, false
	case ModeAuto:
		s.mu.RLock()
		name := s.got
		s.mu.RUnlock()
		if isUTF8Name(name) {
			return nil, true
		}
		if e := lookupEncoding(name); e != nil {
			return e, false
		}
	}
	return nil, true // 恒等：Auto 未探明 / UTF-8 / ASCII / 无法识别
}

// Fixed 自动识别模式下是否**已探测并固定**（固定编码模式恒为 true）。
//
// 为什么需要它：`ResolvedName()` 在"尚未探明"与"探明为 utf-8"时都返回 "utf-8"，
// 两者语义完全不同（后者不该再被后续响应改写）。护栏必须能区分，否则
// "探测不确定时不得固定"这条断言会写成假绿。
func (s *Set) Fixed() bool {
	if s == nil {
		return false
	}
	switch s.mode {
	case ModeFixed:
		return true
	case ModeAuto:
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.got != ""
	}
	return false
}

// ResolvedName 当前"实际用于转换的编码名"（供日志与护栏读取）
func (s *Set) ResolvedName() string {
	if s == nil {
		return "utf-8"
	}
	switch s.mode {
	case ModeFixed:
		return cleanName(s.spec)
	case ModeAuto:
		s.mu.RLock()
		got := s.got
		s.mu.RUnlock()
		if got == "" {
			return "utf-8" // 尚未探明 ⇒ 实际按 UTF-8
		}
		return got
	default:
		return "utf-8"
	}
}

// ─────────────────────────────────────────────────────────────────
// 编码名规范化与查表
// ─────────────────────────────────────────────────────────────────

// cleanName 去掉 GUI 下拉里的括号后缀并压缩空白：
//
//	"ISO-8859-1(Raw)" → "ISO-8859-1"
//	"  GBK  "         → "GBK"
func cleanName(spec string) string {
	spec = strings.TrimSpace(spec)
	if i := strings.IndexByte(spec, '('); i >= 0 {
		spec = spec[:i]
	}
	return strings.TrimSpace(spec)
}

// isUTF8Name 是否是 UTF-8 家族（含空、含 ASCII —— ASCII 是 UTF-8 子集）
func isUTF8Name(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "utf-8", "utf8", "ascii", "us-ascii", "none":
		return true
	}
	return false
}

// encodingAliases 常见别名 → IANA 名。
//
// 只为补齐 ianaindex 不认的写法；**不要**在这里做"近似映射"（把 GB2312 映射到 GBK
// 是安全的超集，但把 Big5 映射到 GBK 就是错的）。
var encodingAliases = map[string]string{
	"latin1":      "ISO-8859-1",
	"utf8":        "UTF-8",
	"utf16":       "UTF-16",
	"utf16le":     "UTF-16LE",
	"utf16be":     "UTF-16BE",
	"utf32":       "UTF-32",
	"utf32le":     "UTF-32LE",
	"utf32be":     "UTF-32BE",
	"gb2312":      "GBK", // GB2312 是 GBK 的子集，用 GBK 解码/编码是安全超集
	"windows1252": "windows-1252",
	"shiftjis":    "Shift_JIS",
	"eucjp":       "EUC-JP",
	"euckr":       "EUC-KR",
	"big5hkscs":   "Big5-HKSCS",
}

// lookupEncoding 按 IANA / MIME 名查编码器；查不到返回 nil（调用方降级为恒等）
func lookupEncoding(name string) encoding.Encoding {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	key := strings.ToLower(strings.NewReplacer("-", "", "_", "", " ", "").Replace(name))
	if alias, ok := encodingAliases[key]; ok {
		name = alias
	}
	if enc, err := ianaindex.IANA.Encoding(name); err == nil && enc != nil {
		return enc
	}
	if enc, err := ianaindex.MIME.Encoding(name); err == nil && enc != nil {
		return enc
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────
// 任务级注册表
// ─────────────────────────────────────────────────────────────────
//
// 为什么用注册表而不是"把 Set 挂在任务结构体上"：
//   · 门禁 `gateAllowRequest(taskIde, ...)` 与若干匹配点只拿得到 taskIde，
//     拿不到任务结构体（热路径上加锁取任务会拖吞吐，见 confType/ScanFilter.go 的说明）；
//   · 扫描节点与 AiAgent 是**两个进程**，各自内存一份即可 —— 无需跨端传输，
//     因为两端都从同一份任务配置里 `New()` 出同样的 Set。
//
// 生命周期：任务开始时 Register，任务结束 / 复位时 Unregister。
// 未注册一律返回恒等实例 ⇒ "没启用该功能"与"老版本下发报文"都退回历史行为。

var registry sync.Map // map[string]*Set

// Register 登记某任务的字符集设置（覆盖旧值）
func Register(taskIde string, s *Set) {
	if taskIde == "" || s == nil {
		return
	}
	registry.Store(taskIde, s)
}

// RegisterSpec 按设置值登记（便捷入口），返回登记后的 Set
func RegisterSpec(taskIde, spec string) *Set {
	s := New(spec)
	Register(taskIde, s)
	return s
}

// RegisterSpecIfAbsent 仅当该任务**尚未登记**时按设置值登记；已登记则原样返回既有 Set。
//
// 为什么需要它（2026-10-11）：「AI 构建 POC」是控制器**独立派发**的验证链路
// （GUI 右键 → `CaVerifyTask`），AiAgent 侧`RunCaVerify` 手里没有会话，但它带着
// `PageEncoding`。而此时**会话可能已经登记过**同一个 taskIde，且那份 Set 可能已经
// 探测并固定了站点编码 —— 直接覆盖会把探测结果丢掉，让后续请求回到"重新探测"。
// 调用方语义："有就用现成的，没有就按我这个值建一个"。
func RegisterSpecIfAbsent(taskIde, spec string) *Set {
	if taskIde == "" {
		return identity
	}
	if v, ok := registry.Load(taskIde); ok {
		if s, ok2 := v.(*Set); ok2 && s != nil {
			return s
		}
	}
	return RegisterSpec(taskIde, spec)
}

// Get 取某任务的字符集设置；**未登记返回恒等实例**（调用方无需判 nil）
func Get(taskIde string) *Set {
	if taskIde == "" {
		return identity
	}
	if v, ok := registry.Load(taskIde); ok {
		if s, ok2 := v.(*Set); ok2 && s != nil {
			return s
		}
	}
	return identity
}

// Unregister 任务结束时清理
func Unregister(taskIde string) {
	if taskIde == "" {
		return
	}
	registry.Delete(taskIde)
}
