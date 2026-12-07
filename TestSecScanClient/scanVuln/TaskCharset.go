package scanVuln

// TaskCharset.go —— 任务级「页面编码」在扫描引擎里的落点（2026-10-11 新增）
//
// 口径见 `TestSecTcpSec/taskcharset` 包注释。这里只做三件事：
//
//	① 出站：把渲染好的 URL / 协议头 / 请求体按站点编码转成字节再发（身份时零改动）；
//	② 入站：把响应体**解码成 UTF-8 文本**再交给各种匹配器 —— 这样 POC 关键字、
//	   特权检测、敏感信息、错误特征等**全部既有匹配逻辑一行不用改**就能对上中文；
//	③ 门禁：让「全局扫描过滤规则」按同样的口径比较。
//
// ★ 为什么是"入站解码"而不是"改 resp.Body"：
// resp.Body 是**证据原文**（漏洞详情、报文导出、被动流量回传都要它），
// 就地改写会把"服务器实际发来的字节"永久丢掉，且会让 GUI 侧按页面编码的二次解码
// 变成双重解码（乱码）。因此原始字节一律保持不动，只在"要匹配"的地方取解码视图。

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/TestSecTcpSec/taskcharset"
	T "github.com/xsssql/tools/tools"
)

// charsetOf 取任务级字符集；**未登记返回恒等实例**（永不 nil，调用方可直接用）
func charsetOf(taskIde string) *taskcharset.Set { return taskcharset.Get(taskIde) }

// charset 当前扫描任务的字符集
func (s *Scanner) charset() *taskcharset.Set { return taskcharset.Get(s.opt.TaskIde) }

var contentTypeHeaderRe = regexp.MustCompile(`(?im)^[ \t]*Content-Type[ \t]*:[ \t]*([^\r\n]+)`)

// contentTypeOf 从响应原始协议头里取 Content-Type 值（供 Auto 探测编码）
func contentTypeOf(resp *T.HttpResponse) string {
	if resp == nil {
		return ""
	}
	if m := contentTypeHeaderRe.FindStringSubmatch(resp.RawHeaders); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// respBodyText 响应体 → **UTF-8 文本**（按任务站点编码解码；Auto 时按响应头/meta 探测并固定）。
//
// 原始字节不动，只是给匹配器一个"人话视图"。
//
// ★ 短路条件必须是 `Passthrough() && !NeedsDetect()`（2026-10-11 修）：
//
//	Auto 尚未探明时 `Passthrough()` 同样为 true，只写 `Passthrough()` 会把
//	`DecodeDetect` 整个短路掉 —— **探测永远不会发生**，自动识别静默退化成 UTF-8，
//	而日志、界面一切正常，是最难查的一类失效。
//	配合 `NeedsDetect()` 后：恒等站点（含"已探明为 UTF-8"的 Auto）走零开销短路，
//	Auto 首响进一次探测，探明后再回到短路。
func (s *Scanner) respBodyText(resp *T.HttpResponse) string {
	if resp == nil || len(resp.Body) == 0 {
		return ""
	}
	cs := s.charset()
	if cs.Passthrough() && !cs.NeedsDetect() {
		// UTF-8 / 未启用 / Auto 已探明：给字节视图，零转换零加锁（绝大多数站点走这条）
		return string(resp.Body)
	}
	// 1 槽缓存放最前：同一条响应会被"多条规则 × 多个匹配部位"反复取，大响应体逐次解码很慢；
	// 且缓存必须**先于探测**判定，否则 Auto 会对同一条响应反复嗅探。
	s.respTextMu.Lock()
	if s.respTextKey == resp {
		txt := s.respTextVal
		s.respTextMu.Unlock()
		return txt
	}
	s.respTextMu.Unlock()

	txt := cs.DecodeDetect(contentTypeOf(resp), resp.Body)

	s.respTextMu.Lock()
	s.respTextKey, s.respTextVal = resp, txt
	s.respTextMu.Unlock()
	return txt
}

// hexChars 百分号编码用的大写十六进制表
const hexChars = "0123456789ABCDEF"

// encodeURLForCharset 把 URL 里**未编码的非 ASCII 字符**按站点编码做百分号编码。
//
// 为什么必须动 URL：GBK 站点的表单/链接是以 GBK 提交的，中文参数在报文里是
// `%D6%D0` 这类**GBK 字节**的百分号形式；我们若按 UTF-8 发（`%E4%B8%AD`），
// 目标按 GBK 解码就是乱码 ⇒ 参数语义丢失 ⇒ POC 失效。
//
// 三条例外（任一成立即**原样返回**，保证既有行为逐字节不变）：
//  1. 当前不做转换（UTF-8 站点 / 未启用 / Auto 未探明）—— 绝大多数站点走这条；
//  2. URL 里没有非 ASCII 字符（绝大多数请求）；
//  3. 已经是 `%XX` 的字节**原样保留** —— 那是调用方自己编码好的，重编就是二次编码。
func encodeURLForCharset(u string, cs *taskcharset.Set) string {
	if cs.Passthrough() || isASCIIOnly(u) {
		return u
	}
	var b strings.Builder
	b.Grow(len(u) + 8)
	for i := 0; i < len(u); {
		c := u[i]
		if c < 0x80 {
			b.WriteByte(c)
			i++
			continue
		}
		// 非 ASCII：按站点编码取字节，逐字节百分号编码
		r, size := utf8.DecodeRuneInString(u[i:])
		if r == utf8.RuneError && size <= 1 {
			// 非法 UTF-8 字节（URL 里不该出现，但防御性处理）：原样搬过去，不猜
			b.WriteByte(c)
			i++
			continue
		}
		for _, e := range cs.Encode(string(r)) {
			b.WriteByte('%')
			b.WriteByte(hexChars[e>>4])
			b.WriteByte(hexChars[e&0x0F])
		}
		i += size
	}
	return b.String()
}

// isASCIIOnly 是否全是 ASCII（无需要转换的字符）
func isASCIIOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
