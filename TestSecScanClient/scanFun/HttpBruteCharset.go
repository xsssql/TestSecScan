package scanFun

import (
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

// HttpBruteCharset.go —— 爆破的报文编码支持（2026-10-05 新增）
//
// 为什么需要：爆破模板与载荷在节点侧是 **Go 字符串（UTF-8）**，
// 直接 `[]byte(text)` 发出去对非 UTF-8 目标（GBK/GB18030/Big5 等中文站点）就是乱码 ——
// 请求体里的中文参数会变字节、响应体里的中文回传后也无法做差异比对与展示。
// 因此两侧对称处理：
//   · 发送：请求体按用户选的编码**编码成目标字节**（报文头仍按 HTTP 常规走 ASCII/UTF-8）；
//   · 回传：响应体按"响应头 charset → 用户选的编码 → UTF-8"依次尝试**解码成 UTF-8** 文本，
//     这样 GUI 侧的差异压缩、点行还原、导出与关键字匹配全部在 UTF-8 文本上工作。
//
// 名称映射与界面下拉一一对应；认不出的名字一律"原样"（不转换），绝不因此让请求失败。

// bruteCharsetByName 名称 → 编码（nil = 原样，不做转换）
//
// 注意 utf-8 必须**显式**返回编码而不是 nil：响应侧的解码顺序是
// 「响应头 charset → 用户选的请求体编码 → 原样」，若把 utf-8 当"认不出"，
// 就会出现"请求体用 GBK + 响应声明 utf-8"→ 落回 GBK 解码 → **整页中文变乱码**
// （2026-10-05 在线联调实测：`cn=中文` 被解成 `cn=涓�枃`，连返回字符关键字命中都会失效）。
func bruteCharsetByName(name string) encoding.Encoding {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "utf-8", "utf8", "utf_8", "us-ascii", "ascii":
		return utf8Encoding
	case "gbk", "gb2312", "gb_2312", "gb-2312", "cp936":
		return gbkEncoding
	case "gb18030", "gb-18030":
		return gb18030Encoding
	case "big5", "big-5", "cp950":
		return big5Encoding
	case "shift_jis", "shift-jis", "sjis", "cp932":
		return shiftJISEncoding
	case "euc-jp", "eucjp":
		return eucJPEncoding
	case "euc-kr", "euckr", "cp949":
		return eucKREncoding
	case "latin1", "latin-1", "iso-8859-1", "iso8859-1", "cp1252":
		return latin1Encoding
	default:
		// 空串 / 未识别的名字：原样（不转换）
		return nil
	}
}

var (
	// UTF-8 的编解码器对合法 UTF-8 是恒等，非法字节替换为 U+FFFD —— 正是"声明了 utf-8 的响应"该有的行为
	utf8Encoding     encoding.Encoding = unicode.UTF8
	gbkEncoding      encoding.Encoding = simplifiedchinese.GBK
	gb18030Encoding  encoding.Encoding = simplifiedchinese.GB18030
	big5Encoding     encoding.Encoding = traditionalchinese.Big5
	shiftJISEncoding encoding.Encoding = japanese.ShiftJIS
	eucJPEncoding    encoding.Encoding = japanese.EUCJP
	eucKREncoding    encoding.Encoding = korean.EUCKR
	latin1Encoding   encoding.Encoding = charmap.ISO8859_1
)

// bruteEncodeBody 把请求体（UTF-8 文本）编码成目标编码的字节；charset 为空/未知/UTF-8 时原样返回
func bruteEncodeBody(body []byte, charset string) []byte {
	if len(body) == 0 {
		return body
	}
	enc := bruteCharsetByName(charset)
	if enc == nil {
		return body
	}
	out, err := enc.NewEncoder().Bytes(body)
	if err != nil {
		// 编码失败（目标编码表示不了这些字符）：原样发送，不因为编码问题让整条请求失败
		return body
	}
	return out
}

// bruteDecodeBody 把响应体解码成 UTF-8 文本（用于回传/差异比对/关键字匹配）
// 顺序：charsetHint（响应头里的 charset） → fallback（用户选的编码） → 原样
func bruteDecodeBody(body []byte, charsetHint, fallback string) string {
	if len(body) == 0 {
		return ""
	}
	for _, name := range []string{charsetHint, fallback} {
		enc := bruteCharsetByName(name)
		if enc == nil {
			continue
		}
		out, err := enc.NewDecoder().Bytes(body)
		if err == nil {
			return string(out)
		}
	}
	return string(body)
}

// bruteCharsetFromHeaders 从响应头文本里取 charset（找不到返回空串）
func bruteCharsetFromHeaders(rawHeaders string) string {
	lower := strings.ToLower(rawHeaders)
	at := strings.Index(lower, "content-type:")
	if at < 0 {
		return ""
	}
	line := rawHeaders[at:]
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = line[:i]
	}
	ci := strings.Index(strings.ToLower(line), "charset=")
	if ci < 0 {
		return ""
	}
	val := strings.TrimSpace(line[ci+len("charset="):])
	val = strings.Trim(val, `"'`)
	if i := strings.IndexAny(val, "; \t"); i >= 0 {
		val = val[:i]
	}
	return val
}
