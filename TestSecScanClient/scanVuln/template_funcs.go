package scanVuln

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"html"
	"math"
	"net"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/sha3"
)

// ============================================================
// 内置函数注册
// ============================================================

// hexCleanRe 匹配 hexDecode 需要忽略的字符：空白、`0x`/`\x` 前缀、`:`/`-`/`,` 分隔符。
// 抓包工具与语料导出的 hex 形态很杂（`0x50 4B 03 04`、`50-4B-03-04`、`504b:0304`），
// 严格 hex.DecodeString 会因为一个空格就整步报错——宽松解析更实用。
var hexCleanRe = regexp.MustCompile(`(?i)(?:\\?0x|\\x)|[\s:\-,]`)

// unescapeGoString 还原 Go/nuclei 风格转义：`\xNN` `\uNNNN` `\n` `\r` `\t` `\\` `\"` `\'` `\a` `\b` `\f` `\v`。
//
// 认不出的转义**原样保留**（不报错）：请求体里的 `\d`、`\w` 这类正则片段是内容而不是转义，
// 报错会让整步请求失败（属静默失效类问题）。返回的字符串可含任意字节（Go 字符串即字节序列），
// 因此可以直接作为二进制请求体。
func unescapeGoString(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b.WriteByte(c)
			continue
		}
		n := s[i+1]
		switch n {
		case 'n':
			b.WriteByte('\n')
			i++
		case 'r':
			b.WriteByte('\r')
			i++
		case 't':
			b.WriteByte('\t')
			i++
		case 'a':
			b.WriteByte(0x07)
			i++
		case 'b':
			b.WriteByte(0x08)
			i++
		case 'f':
			b.WriteByte(0x0c)
			i++
		case 'v':
			b.WriteByte(0x0b)
			i++
		case '\\', '"', '\'':
			b.WriteByte(n)
			i++
		case 'x':
			if i+3 < len(s) {
				if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
					b.WriteByte(byte(v))
					i += 3
					continue
				}
			}
			b.WriteByte(c) // 认不出 → 原样保留
		case 'u':
			if i+5 < len(s) {
				if v, err := strconv.ParseUint(s[i+2:i+6], 16, 32); err == nil {
					b.WriteRune(rune(v))
					i += 5
					continue
				}
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c) // 认不出的转义（如正则里的 \d）→ 原样保留
		}
	}
	return b.String()
}

func init() {
	registerBuiltinFuncs()
}

// targetCodeFuncNames 目标侧代码同名函数否决表（2026-11-22 联调）。
//
// 这些名字同时是 PHP/Java/JSP 载荷正文里最常见的函数名（base64_decode($_GET['cmd'])、
// base64_encode($data)…）。注册进函数表后，{{...}} 内的调用式写法由"参数必须是模板值"
// 护栏区分真调用与目标侧代码（见 registerNucleiAliases 里 base64_decode 的注释），
// 但**裸文本**路径（evalBareCallsInTemplate）没有参数形态护栏——载荷正文里裸写的
// base64_decode($_GET['cmd']) 一旦被当成本引擎函数求值，解码失败会让整步请求挂掉
// （2026-11-19 实测踩中五份模版）。本表里的名字在裸调用路径一律不识别、原样保留。
var targetCodeFuncNames = map[string]struct{}{
	"base64_decode": {}, "base64_encode": {},
}

// registerBuiltinFuncs 注册所有内置模版函数
func registerBuiltinFuncs() {
	// -------- 随机数字 --------
	for _, n := range []int{1, 2, 3, 4, 5, 6, 8, 10, 16} {
		n := n
		name := fmt.Sprintf("randNum%d", n)
		builtinFuncs[name] = func(_ string, te *TemplateEngine, _ *TemplateContext) (string, error) {
			return te.randWithLock(func() string { return te.randDigitsLocked(n) }), nil
		}
	}
	builtinFuncs["randNum"] = func(rawArgs string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		n := 6
		if rawArgs != "" {
			if v, err := strconv.Atoi(strings.TrimSpace(rawArgs)); err == nil && v > 0 {
				n = v
			}
		}
		return te.randWithLock(func() string { return te.randDigitsLocked(n) }), nil
	}

	// -------- 随机字母 --------
	for _, n := range []int{4, 6, 8, 16} {
		n := n
		name := fmt.Sprintf("randAlpha%d", n)
		builtinFuncs[name] = func(_ string, te *TemplateEngine, _ *TemplateContext) (string, error) {
			return te.randWithLock(func() string { return te.randAlphaLocked(n) }), nil
		}
	}
	builtinFuncs["randAlpha"] = func(rawArgs string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		n := 6
		if rawArgs != "" {
			if v, err := strconv.Atoi(strings.TrimSpace(rawArgs)); err == nil && v > 0 {
				n = v
			}
		}
		return te.randWithLock(func() string { return te.randAlphaLocked(n) }), nil
	}
	// randstr：nuclei 语料的随机字符串函数（{{randstr}}）——转写模版直接可用；
	// 无参数默认 6 位随机字母（与 nuclei randstr 语义一致，等价 randAlpha）。
	builtinFuncs["randstr"] = builtinFuncs["randAlpha"]

	// -------- 随机字母+数字 --------
	for _, n := range []int{4, 6, 8, 16, 32} {
		n := n
		name := fmt.Sprintf("randAlphaNum%d", n)
		builtinFuncs[name] = func(_ string, te *TemplateEngine, _ *TemplateContext) (string, error) {
			return te.randWithLock(func() string { return te.randAlphaNumLocked(n) }), nil
		}
	}
	builtinFuncs["randAlphaNum"] = func(rawArgs string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		n := 8
		if rawArgs != "" {
			if v, err := strconv.Atoi(strings.TrimSpace(rawArgs)); err == nil && v > 0 {
				n = v
			}
		}
		return te.randWithLock(func() string { return te.randAlphaNumLocked(n) }), nil
	}

	// -------- 随机整数范围 {{randInt:min:max}} --------
	builtinFuncs["randInt"] = func(rawArgs string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		minTemplate, maxTemplate := 0, 100
		parts := splitArgsN(rawArgs, 2)
		if len(parts) >= 2 {
			if v, err := strconv.Atoi(strings.TrimSpace(parts[0])); err == nil {
				minTemplate = v
			}
			if v, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
				maxTemplate = v
			}
		}
		if maxTemplate <= minTemplate {
			maxTemplate = minTemplate + 1
		}
		return strconv.Itoa(minTemplate + te.randIntN(maxTemplate-minTemplate)), nil
	}

	// -------- 随机选择 {{randChoice:v1:v2:v3}} --------
	builtinFuncs["randChoice"] = func(rawArgs string, te *TemplateEngine, ctx *TemplateContext) (string, error) {
		if rawArgs == "" {
			return "", nil
		}
		parts := splitArgsN(rawArgs, 0)
		for i, p := range parts {
			parts[i] = resolveArg(p, ctx)
		}
		return parts[te.randIntN(len(parts))], nil
	}

	// -------- UUID --------
	builtinFuncs["uuid"] = func(_ string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		return te.randWithLock(func() string { return te.genUUIDLocked() }), nil
	}

	// -------- 时间戳 --------
	builtinFuncs["timestamp"] = func(_ string, _ *TemplateEngine, _ *TemplateContext) (string, error) {
		return strconv.FormatInt(time.Now().Unix(), 10), nil
	}
	builtinFuncs["timestampMs"] = func(_ string, _ *TemplateEngine, _ *TemplateContext) (string, error) {
		return strconv.FormatInt(time.Now().UnixMilli(), 10), nil
	}
	builtinFuncs["timestampNs"] = func(_ string, _ *TemplateEngine, _ *TemplateContext) (string, error) {
		return strconv.FormatInt(time.Now().UnixNano(), 10), nil
	}
	builtinFuncs["date"] = func(rawArgs string, _ *TemplateEngine, _ *TemplateContext) (string, error) {
		layout := "2006-01-02"
		if rawArgs != "" {
			layout = rawArgs
		}
		return time.Now().Format(layout), nil
	}

	// -------- 编解码 --------
	builtinFuncs["base64"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return base64.StdEncoding.EncodeToString([]byte(resolveArg(rawArgs, ctx))), nil
	}
	builtinFuncs["base64Decode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := resolveArg(rawArgs, ctx)
		// 2026-10-15：先去掉空白字符（换行/回车/空格/制表）。
		//
		// 为什么（用户实机报障）：POC 最常见的用法是"把响应体当 base64 解出来再找特征串"
		//（如 vuln-cve-2023-38950：`$d=base64Decode(GetRespBody(0))`，目标把文件内容 base64 后
		// 回显）。而响应体常按 MIME 折行（每 76 字符一个 CRLF），也可能带首尾空白或 JSON 引号外的
		// 空白 —— 一个换行就让 StdEncoding 报 `illegal base64 data at input byte N`，
		// 于是**判据求值失败 → 该 POC 永不命中**，而真正的目标其实是漏洞存在的。
		// Go 的 base64 解码器按 RFC 4648 不接受折行，四档编码兜底（Std/URL/RawStd/RawURL）
		// 也都解不了带空白的输入，所以必须在入口处洗掉。
		s = strings.Map(func(r rune) rune {
			switch r {
			case ' ', '\t', '\r', '\n', '\v', '\f':
				return -1
			}
			return r
		}, s)
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			b, err = base64.URLEncoding.DecodeString(s)
			if err != nil {
				b, err = base64.RawStdEncoding.DecodeString(s)
				if err != nil {
					// 2026-09-20：补 RawURLEncoding 兜底。JWT 的 header/payload 段是
					// **base64url 且无填充**（含 '-'/'_'，结尾无 '='）——上面三种解码器
					// 全都解不了，于是"解码 JWT 头部/载荷"这类模版必然报错（base64Decode 失败），
					// 整份模版在匹配阶段抛错、静默不命中。补上这一档后 JWT 类模版才真正可用。
					b, err = base64.RawURLEncoding.DecodeString(s)
					if err != nil {
						return "", fmt.Errorf("base64Decode 失败: %w", err)
					}
				}
			}
		}
		return string(b), nil
	}
	builtinFuncs["base64URL"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return base64.URLEncoding.EncodeToString([]byte(resolveArg(rawArgs, ctx))), nil
	}
	builtinFuncs["base64URLDecode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		b, err := base64.URLEncoding.DecodeString(resolveArg(rawArgs, ctx))
		if err != nil {
			return "", fmt.Errorf("base64URLDecode 失败: %w", err)
		}
		return string(b), nil
	}
	builtinFuncs["base32"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return base32.StdEncoding.EncodeToString([]byte(resolveArg(rawArgs, ctx))), nil
	}
	builtinFuncs["base32Decode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		b, err := base32.StdEncoding.DecodeString(strings.ToUpper(resolveArg(rawArgs, ctx)))
		if err != nil {
			return "", fmt.Errorf("base32Decode 失败: %w", err)
		}
		return string(b), nil
	}
	builtinFuncs["urlEncode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return url.QueryEscape(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["urlDecode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		v, err := url.QueryUnescape(resolveArg(rawArgs, ctx))
		if err != nil {
			return "", fmt.Errorf("urlDecode 失败: %w", err)
		}
		return v, nil
	}
	builtinFuncs["urlPathEncode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return url.PathEscape(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["doubleUrlEncode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return url.QueryEscape(url.QueryEscape(resolveArg(rawArgs, ctx))), nil
	}
	builtinFuncs["hexEncode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return hex.EncodeToString([]byte(resolveArg(rawArgs, ctx))), nil
	}
	// hexDecode：十六进制文本 → **原始字节**（Go 字符串是字节序列，可安全承载二进制请求体）。
	//
	// 为什么这是"二进制请求体"能力的入口（2026-09-20）：序列化 payload、压缩包（zip）、上传用的
	// 图片马等载荷在 YAML 里**没法直接写**——控制字符会让 YAML 解析失败（`control characters are
	// not allowed`），写转义又要和 YAML/Go/URL 三层转义搏斗。写成十六进制最省事：
	//
	//	PostData: '{{hexDecode:504b030414000000...}}'   或   hexDecode(504b030414...)
	//
	// 宽松解析：允许空白、`0x`/`\x` 前缀、`:`/`-` 分隔符（语料与抓包工具导出的 hex 形态五花八门，
	// 严格 hex.DecodeString 会因为一个空格就整步报错）。
	builtinFuncs["hexDecode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		raw := resolveArg(rawArgs, ctx)
		cleaned := hexCleanRe.ReplaceAllString(raw, "")
		if len(cleaned)%2 != 0 {
			return "", fmt.Errorf("hexDecode 失败: 十六进制长度为奇数（%d 个字符）", len(cleaned))
		}
		b, err := hex.DecodeString(cleaned)
		if err != nil {
			return "", fmt.Errorf("hexDecode 失败: %w", err)
		}
		return string(b), nil
	}
	// unquote：把 Go/nuclei 风格的转义序列还原成原始字节（`\x03` `\n` `\t` `\\` `\"` `\uXXXX`）。
	//
	// 为什么需要（2026-09-20）：下载的 PoC 语料里大量出现 nuclei 的
	// `{{unquote("PK\x03\x04\x14\x00...")}}` —— 用它把转义文本还原成二进制请求体。
	// 我们的引擎此前没有这个函数，这类模版要么渲染报错、要么把字面量 `\x03` 原样发出去（请求体全错）。
	// 现在两种写法都支持：`unquote(PK\x03\x04)` / `{{unquote:PK\x03\x04}}`，以及等价的
	// `hexDecode(504b0304)`（更推荐——hex 没有转义歧义）。
	builtinFuncs["unquote"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return unescapeGoString(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["htmlEncode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return html.EscapeString(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["htmlDecode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return html.UnescapeString(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["jsonEscape"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		b, err := json.Marshal(resolveArg(rawArgs, ctx))
		if err != nil {
			return "", fmt.Errorf("jsonEscape 失败: %w", err)
		}
		// 去掉首尾的引号
		s := string(b)
		return s[1 : len(s)-1], nil
	}
	builtinFuncs["unicodeEncode"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := resolveArg(rawArgs, ctx)
		var sb strings.Builder
		for _, r := range s {
			if r > 127 {
				fmt.Fprintf(&sb, "\\u%04x", r)
			} else {
				sb.WriteRune(r)
			}
		}
		return sb.String(), nil
	}

	// -------- 哈希 --------
	builtinFuncs["md5"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		h := md5.Sum([]byte(resolveArg(rawArgs, ctx)))
		return hex.EncodeToString(h[:]), nil
	}
	builtinFuncs["sha1"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		h := sha1.Sum([]byte(resolveArg(rawArgs, ctx)))
		return hex.EncodeToString(h[:]), nil
	}
	builtinFuncs["sha256"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		h := sha256.Sum256([]byte(resolveArg(rawArgs, ctx)))
		return hex.EncodeToString(h[:]), nil
	}
	builtinFuncs["sha384"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		h := sha512.Sum384([]byte(resolveArg(rawArgs, ctx)))
		return hex.EncodeToString(h[:]), nil
	}
	builtinFuncs["sha512"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		h := sha512.Sum512([]byte(resolveArg(rawArgs, ctx)))
		return hex.EncodeToString(h[:]), nil
	}
	builtinFuncs["sha3_256"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		h := sha3.Sum256([]byte(resolveArg(rawArgs, ctx)))
		return hex.EncodeToString(h[:]), nil
	}
	builtinFuncs["sha3_512"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		h := sha3.Sum512([]byte(resolveArg(rawArgs, ctx)))
		return hex.EncodeToString(h[:]), nil
	}
	// {{hmacMD5:key:data}}
	builtinFuncs["hmacMD5"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("hmacMD5 需要两个参数: key 和 data")
		}
		mac := hmac.New(md5.New, []byte(resolveArg(parts[0], ctx)))
		mac.Write([]byte(resolveArg(parts[1], ctx)))
		return hex.EncodeToString(mac.Sum(nil)), nil
	}
	builtinFuncs["hmacSHA1"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("hmacSHA1 需要两个参数: key 和 data")
		}
		mac := hmac.New(sha1.New, []byte(resolveArg(parts[0], ctx)))
		mac.Write([]byte(resolveArg(parts[1], ctx)))
		return hex.EncodeToString(mac.Sum(nil)), nil
	}
	builtinFuncs["hmacSHA256"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("hmacSHA256 需要两个参数: key 和 data")
		}
		mac := hmac.New(sha256.New, []byte(resolveArg(parts[0], ctx)))
		mac.Write([]byte(resolveArg(parts[1], ctx)))
		return hex.EncodeToString(mac.Sum(nil)), nil
	}
	builtinFuncs["hmacSHA512"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("hmacSHA512 需要两个参数: key 和 data")
		}
		mac := hmac.New(sha512.New, []byte(resolveArg(parts[0], ctx)))
		mac.Write([]byte(resolveArg(parts[1], ctx)))
		return hex.EncodeToString(mac.Sum(nil)), nil
	}
	builtinFuncs["crc32"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		v := crc32.ChecksumIEEE([]byte(resolveArg(rawArgs, ctx)))
		return strconv.FormatUint(uint64(v), 10), nil
	}
	builtinFuncs["crc32Hex"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		v := crc32.ChecksumIEEE([]byte(resolveArg(rawArgs, ctx)))
		return fmt.Sprintf("%08x", v), nil
	}

	// -------- 字符串处理 --------
	builtinFuncs["toLower"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return strings.ToLower(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["toUpper"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return strings.ToUpper(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["trim"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return strings.TrimSpace(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["trimLeft"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return strings.TrimSpace(resolveArg(rawArgs, ctx)), nil
		}
		return strings.TrimLeft(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx)), nil
	}
	builtinFuncs["trimRight"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return strings.TrimSpace(resolveArg(rawArgs, ctx)), nil
		}
		return strings.TrimRight(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx)), nil
	}
	builtinFuncs["trimPrefix"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return resolveArg(rawArgs, ctx), nil
		}
		return strings.TrimPrefix(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx)), nil
	}
	builtinFuncs["trimSuffix"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return resolveArg(rawArgs, ctx), nil
		}
		return strings.TrimSuffix(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx)), nil
	}
	builtinFuncs["len"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return strconv.Itoa(len(resolveArg(rawArgs, ctx))), nil
	}
	builtinFuncs["runeLen"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return strconv.Itoa(utf8.RuneCountInString(resolveArg(rawArgs, ctx))), nil
	}
	builtinFuncs["repeat"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("repeat 需要两个参数: str 和 次数")
		}
		n, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		if n < 0 {
			n = 0
		}
		return strings.Repeat(resolveArg(parts[0], ctx), n), nil
	}
	builtinFuncs["replace"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 3 {
			return "", fmt.Errorf("replace 需要三个参数: str, old, new")
		}
		return strings.ReplaceAll(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx), resolveArg(parts[2], ctx)), nil
	}
	// {{substr:str:start:end}} end=-1 表示到末尾
	builtinFuncs["substr"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 2 {
			return "", fmt.Errorf("substr 需要至少两个参数: str 和 start")
		}
		s := resolveArg(parts[0], ctx)
		start, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		end := len(s)
		if len(parts) >= 3 {
			if e, err := strconv.Atoi(strings.TrimSpace(parts[2])); err == nil && e >= 0 {
				end = e
			}
		}
		if start < 0 {
			start = 0
		}
		if end > len(s) {
			end = len(s)
		}
		if start >= end {
			return "", nil
		}
		return s[start:end], nil
	}
	builtinFuncs["indexOf"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "-1", nil
		}
		return strconv.Itoa(strings.Index(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx))), nil
	}
	builtinFuncs["lastIndexOf"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "-1", nil
		}
		return strconv.Itoa(strings.LastIndex(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx))), nil
	}
	builtinFuncs["countOf"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "0", nil
		}
		return strconv.Itoa(strings.Count(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx))), nil
	}
	builtinFuncs["reverse"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := resolveArg(rawArgs, ctx)
		runes := []rune(s)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes), nil
	}
	// {{padLeft:str:width:char}} char 默认空格
	builtinFuncs["padLeft"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 2 {
			return resolveArg(rawArgs, ctx), nil
		}
		s := resolveArg(parts[0], ctx)
		width, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		padChar := " "
		if len(parts) >= 3 && parts[2] != "" {
			padChar = resolveArg(parts[2], ctx)
		}
		for len(s) < width {
			s = padChar + s
		}
		return s, nil
	}
	builtinFuncs["padRight"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 2 {
			return resolveArg(rawArgs, ctx), nil
		}
		s := resolveArg(parts[0], ctx)
		width, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		padChar := " "
		if len(parts) >= 3 && parts[2] != "" {
			padChar = resolveArg(parts[2], ctx)
		}
		for len(s) < width {
			s = s + padChar
		}
		return s, nil
	}
	builtinFuncs["lineCount"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := resolveArg(rawArgs, ctx)
		if s == "" {
			return "0", nil
		}
		return strconv.Itoa(strings.Count(s, "\n") + 1), nil
	}
	builtinFuncs["wordCount"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return strconv.Itoa(len(strings.Fields(resolveArg(rawArgs, ctx)))), nil
	}
	// {{splitIndex:str:sep:n}} 分割后取第 n 项（0-indexed）
	builtinFuncs["splitIndex"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 3 {
			return "", fmt.Errorf("splitIndex 需要三个参数: str, sep, n")
		}
		items := strings.Split(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx))
		n, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
		if n < 0 || n >= len(items) {
			return "", nil
		}
		return items[n], nil
	}
	// {{htmlStrip:html}} 去除 HTML 标签
	builtinFuncs["htmlStrip"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		re := regexp.MustCompile(`<[^>]+>`)
		return re.ReplaceAllString(resolveArg(rawArgs, ctx), ""), nil
	}

	// -------- 正则提取 --------
	// {{regexExtract:source:pattern:groupN}}  groupN=0 表示整个匹配，默认0
	builtinFuncs["regexExtract"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 2 {
			return "", fmt.Errorf("regexExtract 需要至少两个参数: source 和 pattern")
		}
		src := resolveArg(parts[0], ctx)
		pattern := parts[1] // 正则不做 resolveArg，保留原始表达式
		groupIdx := 0
		if len(parts) >= 3 {
			if n, err := strconv.Atoi(strings.TrimSpace(parts[2])); err == nil {
				groupIdx = n
			}
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return "", fmt.Errorf("regexExtract 正则编译失败: %w", err)
		}
		matches := re.FindStringSubmatch(src)
		if len(matches) == 0 {
			return "", nil
		}
		if groupIdx >= len(matches) {
			return "", nil
		}
		return matches[groupIdx], nil
	}
	// {{regexExtractAll:source:pattern:sep}}  提取所有匹配，用 sep 连接（默认逗号）
	builtinFuncs["regexExtractAll"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 2 {
			return "", fmt.Errorf("regexExtractAll 需要至少两个参数: source 和 pattern")
		}
		src := resolveArg(parts[0], ctx)
		pattern := parts[1]
		sep := ","
		if len(parts) >= 3 && parts[2] != "" {
			sep = resolveArg(parts[2], ctx)
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return "", fmt.Errorf("regexExtractAll 正则编译失败: %w", err)
		}
		allMatches := re.FindAllString(src, -1)
		return strings.Join(allMatches, sep), nil
	}
	// {{regexReplace:source:pattern:replacement}}
	builtinFuncs["regexReplace"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 3 {
			return "", fmt.Errorf("regexReplace 需要三个参数: source, pattern, replacement")
		}
		re, err := regexp.Compile(parts[1])
		if err != nil {
			return "", fmt.Errorf("regexReplace 正则编译失败: %w", err)
		}
		return re.ReplaceAllString(resolveArg(parts[0], ctx), resolveArg(parts[2], ctx)), nil
	}
	// {{matchRegex:text:pattern}} 返回 "true"/"false"
	builtinFuncs["matchRegex"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "false", nil
		}
		re, err := regexp.Compile(parts[1])
		if err != nil {
			return "false", nil
		}
		if re.MatchString(resolveArg(parts[0], ctx)) {
			return "true", nil
		}
		return "false", nil
	}

	// -------- IP / 网络验证 --------
	// {{isIP:str}} 返回 "true"/"false"
	builtinFuncs["isIP"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		ip := net.ParseIP(strings.TrimSpace(resolveArg(rawArgs, ctx)))
		return boolStr(ip != nil), nil
	}
	builtinFuncs["isIPv4"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		ip := net.ParseIP(strings.TrimSpace(resolveArg(rawArgs, ctx)))
		return boolStr(ip != nil && ip.To4() != nil), nil
	}
	builtinFuncs["isIPv6"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		ip := net.ParseIP(strings.TrimSpace(resolveArg(rawArgs, ctx)))
		return boolStr(ip != nil && ip.To4() == nil), nil
	}
	builtinFuncs["isPrivateIP"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return boolStr(isPrivateIPAddr(strings.TrimSpace(resolveArg(rawArgs, ctx)))), nil
	}
	builtinFuncs["isLoopbackIP"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		ip := net.ParseIP(strings.TrimSpace(resolveArg(rawArgs, ctx)))
		return boolStr(ip != nil && ip.IsLoopback()), nil
	}
	builtinFuncs["ipVersion"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		ip := net.ParseIP(strings.TrimSpace(resolveArg(rawArgs, ctx)))
		if ip == nil {
			return "", nil
		}
		if ip.To4() != nil {
			return "4", nil
		}
		return "6", nil
	}
	// {{cidrContains:cidr:ip}} 判断 ip 是否在 cidr 内
	builtinFuncs["cidrContains"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "false", nil
		}
		_, cidrNet, err := net.ParseCIDR(strings.TrimSpace(resolveArg(parts[0], ctx)))
		if err != nil {
			return "false", nil
		}
		ip := net.ParseIP(strings.TrimSpace(resolveArg(parts[1], ctx)))
		if ip == nil {
			return "false", nil
		}
		return boolStr(cidrNet.Contains(ip)), nil
	}
	// {{extractIP:text}} 从文本中提取第一个 IP 地址
	builtinFuncs["extractIP"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		re := regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\b`)
		return re.FindString(resolveArg(rawArgs, ctx)), nil
	}
	// {{extractAllIPs:text}} 提取全部 IP，逗号连接
	builtinFuncs["extractAllIPs"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		re := regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\b`)
		return strings.Join(re.FindAllString(resolveArg(rawArgs, ctx), -1), ","), nil
	}

	// -------- 域名 / URL / 邮箱验证 --------
	builtinFuncs["isDomain"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := strings.TrimSpace(resolveArg(rawArgs, ctx))
		re := regexp.MustCompile(`^(?:[a-zA-Z0-9](?:[a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$`)
		return boolStr(re.MatchString(s)), nil
	}
	builtinFuncs["isURL"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := strings.TrimSpace(resolveArg(rawArgs, ctx))
		u, err := url.Parse(s)
		return boolStr(err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""), nil
	}
	builtinFuncs["isEmail"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		re := regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
		return boolStr(re.MatchString(strings.TrimSpace(resolveArg(rawArgs, ctx)))), nil
	}
	builtinFuncs["isPort"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		n, err := strconv.Atoi(strings.TrimSpace(resolveArg(rawArgs, ctx)))
		return boolStr(err == nil && n >= 1 && n <= 65535), nil
	}

	// -------- 内容类型验证 --------
	builtinFuncs["isJSON"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		var js json.RawMessage
		return boolStr(json.Unmarshal([]byte(resolveArg(rawArgs, ctx)), &js) == nil), nil
	}
	builtinFuncs["isBase64"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := strings.TrimSpace(resolveArg(rawArgs, ctx))
		_, err1 := base64.StdEncoding.DecodeString(s)
		_, err2 := base64.URLEncoding.DecodeString(s)
		return boolStr(err1 == nil || err2 == nil), nil
	}
	builtinFuncs["isHex"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		_, err := hex.DecodeString(strings.TrimSpace(resolveArg(rawArgs, ctx)))
		return boolStr(err == nil), nil
	}
	builtinFuncs["isNumeric"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		_, err := strconv.ParseFloat(strings.TrimSpace(resolveArg(rawArgs, ctx)), 64)
		return boolStr(err == nil), nil
	}
	builtinFuncs["isEmpty"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return boolStr(strings.TrimSpace(resolveArg(rawArgs, ctx)) == ""), nil
	}
	builtinFuncs["isNotEmpty"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return boolStr(strings.TrimSpace(resolveArg(rawArgs, ctx)) != ""), nil
	}
	builtinFuncs["hasSubstr"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "false", nil
		}
		return boolStr(strings.Contains(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx))), nil
	}

	// -------- OS / 系统命令输出识别 --------
	// {{isLinuxUname:str}} 判断是否像 "uname -a" 的 Linux 输出
	// 典型格式: "Linux hostname 5.15.0-76-generic #83-Ubuntu ... x86_64 GNU/Linux"
	builtinFuncs["isLinuxUname"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := resolveArg(rawArgs, ctx)
		re := regexp.MustCompile(`(?i)^Linux\s+\S+\s+[\d.\-]+`)
		return boolStr(re.MatchString(strings.TrimSpace(s))), nil
	}
	// {{isWindowsVer:str}} 判断是否像 Windows 版本字符串
	// 典型格式: "Microsoft Windows [Version 10.0.19045.3693]"
	builtinFuncs["isWindowsVer"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := resolveArg(rawArgs, ctx)
		re := regexp.MustCompile(`(?i)(Microsoft\s+Windows|Windows\s+\[Version\s+[\d.]+)`)
		return boolStr(re.MatchString(s)), nil
	}
	// {{extractUnameOS:str}} 从 uname -a 输出中提取操作系统名称（第1字段）
	builtinFuncs["extractUnameOS"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		fields := strings.Fields(resolveArg(rawArgs, ctx))
		if len(fields) == 0 {
			return "", nil
		}
		return fields[0], nil
	}
	// {{extractUnameKernel:str}} 提取内核版本（第3字段）
	builtinFuncs["extractUnameKernel"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		fields := strings.Fields(resolveArg(rawArgs, ctx))
		if len(fields) < 3 {
			return "", nil
		}
		return fields[2], nil
	}
	// {{extractUnameArch:str}} 提取 CPU 架构（倒数第2字段，GNU/Linux 前）
	builtinFuncs["extractUnameArch"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		fields := strings.Fields(resolveArg(rawArgs, ctx))
		if len(fields) < 2 {
			return "", nil
		}
		// 常见架构关键词
		archRe := regexp.MustCompile(`(?i)^(x86_64|i[3-6]86|aarch64|arm|mips|ppc|s390|riscv)`)
		for i := len(fields) - 1; i >= 0; i-- {
			if archRe.MatchString(fields[i]) {
				return fields[i], nil
			}
		}
		return "", nil
	}

	// -------- 数学运算 --------
	builtinFuncs["toInt"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		n, err := strconv.ParseFloat(strings.TrimSpace(resolveArg(rawArgs, ctx)), 64)
		if err != nil {
			return "0", nil
		}
		return strconv.FormatInt(int64(n), 10), nil
	}
	builtinFuncs["toFloat"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		_, err := strconv.ParseFloat(strings.TrimSpace(resolveArg(rawArgs, ctx)), 64)
		if err != nil {
			return "0", nil
		}
		return resolveArg(rawArgs, ctx), nil
	}
	builtinFuncs["add"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return numericOp(rawArgs, ctx, func(a, b float64) float64 { return a + b })
	}
	builtinFuncs["sub"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return numericOp(rawArgs, ctx, func(a, b float64) float64 { return a - b })
	}
	builtinFuncs["mul"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return numericOp(rawArgs, ctx, func(a, b float64) float64 { return a * b })
	}
	builtinFuncs["div"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "0", nil
		}
		a, _ := strconv.ParseFloat(strings.TrimSpace(resolveArg(parts[0], ctx)), 64)
		b, _ := strconv.ParseFloat(strings.TrimSpace(resolveArg(parts[1], ctx)), 64)
		if b == 0 {
			return "0", fmt.Errorf("除数不能为零")
		}
		return formatNum(a / b), nil
	}
	builtinFuncs["mod"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "0", nil
		}
		a, _ := strconv.ParseInt(strings.TrimSpace(resolveArg(parts[0], ctx)), 10, 64)
		b, _ := strconv.ParseInt(strings.TrimSpace(resolveArg(parts[1], ctx)), 10, 64)
		if b == 0 {
			return "0", fmt.Errorf("除数不能为零")
		}
		return strconv.FormatInt(a%b, 10), nil
	}
	builtinFuncs["abs"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		n, _ := strconv.ParseFloat(strings.TrimSpace(resolveArg(rawArgs, ctx)), 64)
		return formatNum(math.Abs(n)), nil
	}
	builtinFuncs["minNum"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return numericOp(rawArgs, ctx, func(a, b float64) float64 {
			if a < b {
				return a
			}
			return b
		})
	}
	builtinFuncs["maxNum"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return numericOp(rawArgs, ctx, func(a, b float64) float64 {
			if a > b {
				return a
			}
			return b
		})
	}

	// -------- 比较函数（返回 "true"/"false"，配合 expr 匹配类型使用）--------
	builtinFuncs["gt"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		a, b, err := parseTwoNums(rawArgs, ctx)
		if err != nil {
			return "false", nil
		}
		return boolStr(a > b), nil
	}
	builtinFuncs["lt"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		a, b, err := parseTwoNums(rawArgs, ctx)
		if err != nil {
			return "false", nil
		}
		return boolStr(a < b), nil
	}
	builtinFuncs["gte"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		a, b, err := parseTwoNums(rawArgs, ctx)
		if err != nil {
			return "false", nil
		}
		return boolStr(a >= b), nil
	}
	builtinFuncs["lte"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		a, b, err := parseTwoNums(rawArgs, ctx)
		if err != nil {
			return "false", nil
		}
		return boolStr(a <= b), nil
	}
	builtinFuncs["eq"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "false", nil
		}
		return boolStr(resolveArg(parts[0], ctx) == resolveArg(parts[1], ctx)), nil
	}
	builtinFuncs["neq"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "true", nil
		}
		return boolStr(resolveArg(parts[0], ctx) != resolveArg(parts[1], ctx)), nil
	}

	// -------- 版本号比较（语义化，2026-09-20 新增）--------
	//
	// 为什么不能复用 gt/lt：那两个走 ParseFloat，只能比单个数字；CVE 模版要判的是
	// "目标版本是否落在受影响区间"，而版本号是**多段数字**（1.2.3 / 12.2.1.4.0）。
	// 按字符串比会得出相反结论（"1.10.0" < "1.9.0"），按浮点比则 "1.2.3" 直接解析失败。
	//
	// 典型写法（配合 MatchType: expr；$v 由 regexExtract 从响应里取）：
	//
	//	Content: '{{versionLt:$v:2.4.1}} == true'               # $v < 2.4.1
	//	Content: '{{versionInRange:$v:1.0.0:2.4.1}} == true'   # 1.0.0 ≤ $v < 2.4.1
	//
	// 安全取向：**任一侧解析不出数字段（空串/纯文本）一律判 false**——
	// 版本没取到时绝不能"默认命中"，否则每次探测都会变成误报。
	// 段缺失按 0 补齐（2.4 == 2.4.0），符合版本号直觉。
	builtinFuncs["versionCompare"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		c, ok := versionCmpArgs(rawArgs, ctx)
		if !ok {
			return "", nil
		}
		return strconv.Itoa(c), nil
	}
	builtinFuncs["versionLt"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		c, ok := versionCmpArgs(rawArgs, ctx)
		return boolStr(ok && c < 0), nil
	}
	builtinFuncs["versionLte"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		c, ok := versionCmpArgs(rawArgs, ctx)
		return boolStr(ok && c <= 0), nil
	}
	builtinFuncs["versionGt"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		c, ok := versionCmpArgs(rawArgs, ctx)
		return boolStr(ok && c > 0), nil
	}
	builtinFuncs["versionGte"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		c, ok := versionCmpArgs(rawArgs, ctx)
		return boolStr(ok && c >= 0), nil
	}
	builtinFuncs["versionEq"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		c, ok := versionCmpArgs(rawArgs, ctx)
		return boolStr(ok && c == 0), nil
	}
	// {{versionInRange:ver:min:max}} 判断 min ≤ ver < max（左闭右开）：厂商通告通常写
	// "< 2.4.1 受影响"，即修复版本本身不再受影响，故上界取开区间。
	builtinFuncs["versionInRange"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 3 {
			return "false", nil
		}
		ver, vok := parseVersionParts(resolveArg(parts[0], ctx))
		min, mok := parseVersionParts(resolveArg(parts[1], ctx))
		max, xok := parseVersionParts(resolveArg(parts[2], ctx))
		if !vok || !mok || !xok {
			return "false", nil
		}
		return boolStr(compareVersionParts(ver, min) >= 0 && compareVersionParts(ver, max) < 0), nil
	}

	// -------- 条件/默认值 --------
	// {{ifEmpty:val:default}} val 为空则返回 default
	builtinFuncs["ifEmpty"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return resolveArg(rawArgs, ctx), nil
		}
		v := resolveArg(parts[0], ctx)
		if strings.TrimSpace(v) == "" {
			return resolveArg(parts[1], ctx), nil
		}
		return v, nil
	}
	// {{coalesce:v1:v2:v3}} 返回第一个非空值
	builtinFuncs["coalesce"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		for _, part := range splitArgsN(rawArgs, 0) {
			v := resolveArg(part, ctx)
			if strings.TrimSpace(v) != "" {
				return v, nil
			}
		}
		return "", nil
	}
	// {{ternary:cond:trueVal:falseVal}} cond 为 "true"/"1" 时返回 trueVal
	builtinFuncs["ternary"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 3 {
			return "", fmt.Errorf("ternary 需要三个参数: cond, trueVal, falseVal")
		}
		cond := strings.ToLower(strings.TrimSpace(resolveArg(parts[0], ctx)))
		if cond == "true" || cond == "1" {
			return resolveArg(parts[1], ctx), nil
		}
		return resolveArg(parts[2], ctx), nil
	}

	// -------- 路径 / URL 处理 --------
	builtinFuncs["pathBase"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return path.Base(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["pathExt"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return path.Ext(resolveArg(rawArgs, ctx)), nil
	}
	builtinFuncs["pathDir"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return path.Dir(resolveArg(rawArgs, ctx)), nil
	}
	// {{pathJoin:p1:p2:p3}}
	builtinFuncs["pathJoin"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 0)
		resolved := make([]string, len(parts))
		for i, p := range parts {
			resolved[i] = resolveArg(p, ctx)
		}
		return path.Join(resolved...), nil
	}
	builtinFuncs["urlPath"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		u, err := url.Parse(resolveArg(rawArgs, ctx))
		if err != nil {
			return "", nil
		}
		return u.Path, nil
	}
	builtinFuncs["urlHost"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		u, err := url.Parse(resolveArg(rawArgs, ctx))
		if err != nil {
			return "", nil
		}
		return u.Hostname(), nil
	}
	builtinFuncs["urlPort"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		u, err := url.Parse(resolveArg(rawArgs, ctx))
		if err != nil {
			return "", nil
		}
		return u.Port(), nil
	}
	builtinFuncs["urlScheme"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		u, err := url.Parse(resolveArg(rawArgs, ctx))
		if err != nil {
			return "", nil
		}
		return u.Scheme, nil
	}
	// {{urlQuery:url:paramName}}
	builtinFuncs["urlQuery"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "", nil
		}
		u, err := url.Parse(resolveArg(parts[0], ctx))
		if err != nil {
			return "", nil
		}
		return u.Query().Get(resolveArg(parts[1], ctx)), nil
	}
	// {{extractDomain:url_or_text}} 从 URL 或文本中提取域名
	builtinFuncs["extractDomain"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		s := resolveArg(rawArgs, ctx)
		u, err := url.Parse(s)
		if err == nil && u.Host != "" {
			return u.Hostname(), nil
		}
		re := regexp.MustCompile(`(?i)(?:https?://)?([a-zA-Z0-9\-]+(?:\.[a-zA-Z0-9\-]+)+)`)
		m := re.FindStringSubmatch(s)
		if len(m) > 1 {
			return m[1], nil
		}
		return "", nil
	}
	// {{extractURL:text}} 从文本中提取第一个 HTTP/HTTPS URL
	builtinFuncs["extractURL"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		re := regexp.MustCompile(`https?://[^\s"'<>]+`)
		return re.FindString(resolveArg(rawArgs, ctx)), nil
	}

	// -------- JSON 提取 --------
	// {{jsonGet:json:key}} 从 JSON 对象中提取顶层 key 的值（字符串形式）
	builtinFuncs["jsonGet"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("jsonGet 需要两个参数: json 和 key")
		}
		jsonStr := resolveArg(parts[0], ctx)
		key := resolveArg(parts[1], ctx)
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(jsonStr), &m); err != nil {
			return "", nil
		}
		v, ok := m[key]
		if !ok {
			return "", nil
		}
		switch val := v.(type) {
		case string:
			return val, nil
		default:
			b, _ := json.Marshal(v)
			return string(b), nil
		}
	}
	// {{jsonKeys:json}} 返回 JSON 对象的所有键（逗号分隔）
	builtinFuncs["jsonKeys"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(resolveArg(rawArgs, ctx)), &m); err != nil {
			return "", nil
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		return strings.Join(keys, ","), nil
	}

	// -------- 响应包访问 --------
	// {{resp:N:field}}          N=数字或"last"，field=body/status/headers/cookie/raw
	// {{resp:N:header:HeaderName}} 取特定响应头
	// {{req:N:url}}              取第 N 个请求的 URL
	builtinFuncs["resp"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		if ctx == nil {
			return "", nil
		}
		parts := splitArgsN(rawArgs, 3)
		if len(parts) < 2 {
			return "", nil
		}
		idx := strings.TrimSpace(parts[0])
		field := strings.ToLower(strings.TrimSpace(parts[1]))

		if field == "header" && len(parts) >= 3 {
			// 查找特定响应头
			headerName := strings.TrimSpace(parts[2])
			rawHeaders, _ := ctx.get(fmt.Sprintf("_resp_%s_headers", idx))
			headers := parseRawHeaders(rawHeaders)
			for k, v := range headers {
				if strings.EqualFold(k, headerName) {
					return v, nil
				}
			}
			return "", nil
		}

		key := fmt.Sprintf("_resp_%s_%s", idx, field)
		v, _ := ctx.get(key)
		return v, nil
	}
	builtinFuncs["req"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		if ctx == nil {
			return "", nil
		}
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "", nil
		}
		key := fmt.Sprintf("_req_%s_%s", strings.TrimSpace(parts[0]), strings.ToLower(strings.TrimSpace(parts[1])))
		v, _ := ctx.get(key)
		return v, nil
	}

	// -------- 随机常用 Payload --------
	builtinFuncs["randUserAgent"] = func(_ string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		agents := []string{
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15",
			"Mozilla/5.0 (X11; Linux x86_64; rv:124.0) Gecko/20100101 Firefox/124.0",
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:124.0) Gecko/20100101 Firefox/124.0",
			"Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1",
		}
		return agents[te.randIntN(len(agents))], nil
	}

	// -------- 反连检测（OOB / OAST）--------
	// 2026-09-20：接入仓库自建反连平台（原先是返回 oob.example.com 的占位符）。
	// 取值口径：$oobToken / $oobDomain / $oobURL 由 scanner 在每次 Run() 时注入
	// （见 oobTemplate.go），这里只做"函数式读取"，让 {{oobDomain}} 与 $oobDomain 等价可用。
	// 平台未配置时返回空串——此时模板应配合 ExecuteCondition 跳过该步骤，
	// 或让 MatchType=oob 判否、由 MatchType=time 的延时规则兜底（内网盲注场景）。
	builtinFuncs["oobToken"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return tplOobVar(ctx, "oobToken"), nil
	}
	builtinFuncs["oobDomain"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return tplOobVar(ctx, "oobDomain"), nil
	}
	builtinFuncs["oobURL"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return tplOobVar(ctx, "oobURL"), nil
	}
	// {{interactsh}} 兼容旧写法：历史上是占位符，现在等价于真实反连域名。
	// 保留函数名是为了不破坏用户/AI 已写好的模板（写 {{interactsh}} 的模板现在能真的收到回连）。
	builtinFuncs["interactsh"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return tplOobVar(ctx, "oobDomain"), nil
	}

	// -------- 上下文变量快捷访问 --------
	// {{BaseURL}} {{Host}} {{Scheme}} 由 scanner 注入到 ctx，通过以下快捷函数读取
	builtinFuncs["BaseURL"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		if ctx == nil {
			return "", nil
		}
		v, _ := ctx.get("BaseURL")
		return v, nil
	}
	builtinFuncs["Host"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		if ctx == nil {
			return "", nil
		}
		v, _ := ctx.get("Host")
		return v, nil
	}
	builtinFuncs["Scheme"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		if ctx == nil {
			return "", nil
		}
		v, _ := ctx.get("Scheme")
		return v, nil
	}

	// cond 风格取值/检测函数（与 execCondition.go 对齐，供 附加参数/执行条件/对比值 三个字段统一使用）
	registerCondStyleFuncs()

	// nuclei 语料兼容别名（见 registerNucleiAliases）
	registerNucleiAliases()
	// XSS payload 专用函数族（见 template_xss.go）
	registerXSSFuncs()
}

// registerNucleiAliases 注册 nuclei 风格的兼容别名（2026-11-19，消除"模版片段未求值"告警的主力）。
//
// 背景：全量模版库里大量模版由 nuclei/第三方语料转写而来，用的是 nuclei 的函数名与变量
// 占位符（{{Hostname}}、{{rand_text_alpha_lower(...)}}、{{interactsh-url}}…），本引擎
// 不认识 → 片段按字面量原样发出 + 一条 scan.template-01 告警（实测选全量模版时日志被刷屏）。
// 对**语义能精确对应**的写法注册别名后，这些片段被真正求值——模版可用性提高，而不只是消日志。
//
// 两条纪律：
//  1. 别名只收"参数顺序与语义都能精确对上"的写法（rand_text_alpha 在 nuclei 里就是小写字母，
//     与本引擎 randAlpha 的字符表完全一致）；对不上的（如 nuclei dsl 的 join/split 参数序不同）
//     宁可不收，留着告警提醒改模版。
//  2. 与既有先例一致：randstr / interactsh 就是这么注册的。
//
// 模版作者自定义的变量占位符（{{path}}、{{token}}…）不在这里——它们由 render 3b 的
// lookupCtxVar 按上下文变量解析（PayloadVar / $var= 附加参数定义过才有值）。
func registerNucleiAliases() {
	// 直接复用同义处理器的别名：参数序与语义均已逐一核对（replace_regex 是
	// (source, pattern, replacement)，regexReplace 同序；rand_int(min,max) 走
	// 调用式/冒号式都由 randInt 的 splitArgsN 兼容 \x01 与冒号两种切分）。
	aliasSame := map[string]string{
		// nuclei {{RootURL}} = 目标基址（scheme://host[:port]），与本引擎 {{BaseURL}} 同义
		//（2026-11-19 收录：imported 语料 5 份模版在用，语义精确对应）。
		"RootURL":                "BaseURL",
		"rand_text_alpha":        "randAlpha",
		"rand_text_alpha_lower":  "randAlpha",
		"rand_text_alphanumeric": "randAlphaNum",
		"rand_int":               "randInt",
		"url_encode":             "urlEncode",
		"url_decode":             "urlDecode",
		"html_encode":            "htmlEncode",
		"html_decode":            "htmlDecode",
		"hex_encode":             "hexEncode",
		"hex_decode":             "hexDecode",
		"to_lower":               "toLower",
		"to_upper":               "toUpper",
		"replace_regex":          "regexReplace",
		// nuclei 反连变量：{{interactsh-url}}（编号形态 1~3 一并收——本引擎每次 Run 只有一个
		// token，多个编号别名都落到同一个反连 URL，按 token 反查命中不受影响）。
		"interactsh-url":  "oobURL",
		"interactsh-url1": "oobURL",
		"interactsh-url2": "oobURL",
		"interactsh-url3": "oobURL",
		// ★刻意不收 base64_encode / base64_decode（2026-11-19 实测回归）：它们同时是 PHP 载荷
		// 正文里最常见的函数名（base64_decode($_GET['cmd']) 这类**目标侧代码**出现在 Url/PostData
		// 字段），注册别名后裸调用扫描器会把它们当成本引擎的调用去求值 → 解码失败 → 整步请求失败
		//（vuln-Tss-2244/2516/3164/8683 与 vuln-conv2-awp-tongda-getdata-rce 五份模版实测踩中）。
		// 改名前它们是"未知名字"→ 裸调用路径直接跳过、原样发送（正确行为）。属"作者文本不可求值"，
		// 与 JSP/PHP 代码块保护（evalBareCallsInTemplate 的 codeBlockEnd）同一纪律。
	}
	for alias, canonical := range aliasSame {
		if h, ok := builtinFuncs[canonical]; ok {
			builtinFuncs[alias] = h
		}
	}

	// base64_decode / base64_encode（2026-11-22 联调恢复注册，此前 2026-11-19 刻意不收）：
	// 复活的原因——实测扫描日志里 {{base64_decode("Qk22...")}} 这类**引号字面量参数**的
	// 片段被按字面量原样发出（反序列化上传类 POC 的载荷因此全错），而当时不注册的理由是
	// 裸文本 PHP 代码 base64_decode($_GET['cmd']) 会被求值失败导致整步请求挂掉。
	// 现在两件事分开处理：
	//  1. {{...}} 内的调用式写法走 evalCallInBraces 的"参数必须是模板值"护栏：
	//     引号字面量（{{base64_decode("UEsDB...")}}）→ 真解码；PHP 代码形态参数
	//     （{{base64_decode($_GET['cmd'])}}）→ 解码失败按片段字面量保留 + 告警，不再整步失败；
	//  2. **裸文本**（不在 {{}} 里、也不在 <?php ?> 代码块里的 base64_decode(...)）
	//     由 targetCodeFuncNames 否决（见 evalBareCallsInTemplate），一律当正文原样保留——
	//     保留 2026-11-19 的原结论（vuln-Tss-2244/2516/3164/8683 等五份模版的正确行为）。
	builtinFuncs["base64_decode"] = builtinFuncs["base64Decode"]
	builtinFuncs["base64_encode"] = builtinFuncs["base64"]

	// 语料函数名补齐（2026-11-22 联调，实测"模版片段未求值"清单）：
	//   rand_text_numeric(n)：nuclei 数字串函数 → 本引擎 randNum（纯数字）。
	//   randomLowercase(n)：xray/yaml 语料的小写随机串 → 本引擎 randAlpha（小写字母表一致）。
	if h, ok := builtinFuncs["randNum"]; ok {
		builtinFuncs["rand_text_numeric"] = h
	}
	if h, ok := builtinFuncs["randAlpha"]; ok {
		builtinFuncs["randomLowercase"] = h
	}

	// Hostname / hostname：nuclei 的 {{Hostname}} = 目标主机名[:非默认端口]，与 scanner
	// 注入 ctx 的 "Host" 完全同义（{{Host}} 本来就是给 {{Hostname}} 转写准备的）。
	// 这是语料里占比最高的一条（本地语料 72 份 POC 里 62 份在用）。
	if h, ok := builtinFuncs["Host"]; ok {
		builtinFuncs["Hostname"] = h
		builtinFuncs["hostname"] = h
	}

	// rand_text_alpha_upper：nuclei 语义是大写字母，本引擎随机字母表只有小写，
	// 复用 randAlpha 会"悄悄变小写"，语义不精确 → 单独注册大写处理器。
	builtinFuncs["rand_text_alpha_upper"] = func(rawArgs string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		n := 6
		if rawArgs != "" {
			if v, err := strconv.Atoi(strings.TrimSpace(rawArgs)); err == nil && v > 0 {
				n = v
			}
		}
		upper := strings.ToUpper(charAlpha)
		return te.randWithLock(func() string { return te.randStringLocked(upper, n) }), nil
	}

	// rand_char：nuclei 的单个随机小写字母。
	builtinFuncs["rand_char"] = func(_ string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		return te.randWithLock(func() string { return te.randAlphaLocked(1) }), nil
	}

	// ---------- 2026-11-21 补充：实测扫描日志里仍未求值的 nuclei/第三方语料写法 ----------

	// rand_base(n[, chars])：nuclei 的随机字符串函数，缺省字符集为字母+数字。
	// 语料常见用法：{{rand_base(10)}}、{{to_lower(rand_base(5))}}（上传文件名/边界串）。
	builtinFuncs["rand_base"] = func(rawArgs string, te *TemplateEngine, _ *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		n := 6
		if len(parts) >= 1 {
			if v, err := strconv.Atoi(strings.TrimSpace(parts[0])); err == nil && v > 0 {
				n = v
			}
		}
		charset := charAlphaNum
		if len(parts) >= 2 {
			if cs := strings.TrimSpace(parts[1]); cs != "" {
				charset = cs
			}
		}
		return te.randWithLock(func() string { return te.randStringLocked(charset, n) }), nil
	}

	// unix_time / unix_time_millis / unix_time_micros / unix_time_nanos：nuclei 时间函数
	//（分别对应本引擎已有的 timestamp 家族；调用式 {{unix_time()}} 与冒号式均可）。
	builtinFuncs["unix_time"] = builtinFuncs["timestamp"]
	builtinFuncs["unix_time_millis"] = builtinFuncs["timestampMs"]
	if h, ok := builtinFuncs["timestampNs"]; ok {
		builtinFuncs["unix_time_nanos"] = h
	}
	builtinFuncs["unix_time_micros"] = func(_ string, _ *TemplateEngine, _ *TemplateContext) (string, error) {
		return strconv.FormatInt(time.Now().UnixMicro(), 10), nil
	}

	// timestrp：第三方语料的时间戳占位符（实测用于 /upload/task/{{timestrp}} 这类
	// 唯一路径段）。中文扫描器语料里 timestrp 通常是毫秒时间戳，取 UnixMilli。
	builtinFuncs["timestrp"] = builtinFuncs["timestampMs"]

	// date_time(fmt)：strftime 风格的日期格式化（实测语料 {{date_time("%Y%M")}} 用作
	// 上传目录的日期路径段）。支持 %Y/%y/%m/%d/%H/%M/%S/%f（毫秒），未知指示符原样保留。
	builtinFuncs["date_time"] = func(rawArgs string, _ *TemplateEngine, _ *TemplateContext) (string, error) {
		fmtStr := strings.TrimSpace(rawArgs)
		// 调用式路径下引号字面量已由参数解析去壳；冒号式可能带引号，再去一次。
		if inner, ok := unquoteArg(fmtStr); ok {
			fmtStr = inner
		}
		if fmtStr == "" {
			return time.Now().Format("2006-01-02"), nil
		}
		now := time.Now()
		var b strings.Builder
		for i := 0; i < len(fmtStr); i++ {
			if fmtStr[i] == '%' && i+1 < len(fmtStr) {
				switch fmtStr[i+1] {
				case 'Y':
					b.WriteString(now.Format("2006"))
					i++
					continue
				case 'y':
					b.WriteString(now.Format("06"))
					i++
					continue
				case 'm':
					b.WriteString(now.Format("01"))
					i++
					continue
				case 'd':
					b.WriteString(now.Format("02"))
					i++
					continue
				case 'H':
					b.WriteString(now.Format("15"))
					i++
					continue
				case 'M':
					b.WriteString(now.Format("04"))
					i++
					continue
				case 'S':
					b.WriteString(now.Format("05"))
					i++
					continue
				case 'f':
					b.WriteString(now.Format(".000"))
					i++
					continue
				case '%':
					b.WriteByte('%')
					i++
					continue
				}
			}
			b.WriteByte(fmtStr[i])
		}
		return b.String(), nil
	}

	// baseDNS / BaseDNS / oast：第三方语料的反连平台基域名/协作服务器占位符。
	// 实测语料：`http://{{wordlist}}.{{BaseDNS}}`（DNS 反连探测）、
	// `xlink:href="https://{{oast}}"`（OOB 探测）。与本引擎的 oobDomain 完全同义——
	// 别名到同一处理器，命中判定继续按 oobToken 反查。
	if h, ok := builtinFuncs["oobDomain"]; ok {
		builtinFuncs["baseDNS"] = h
		builtinFuncs["BaseDNS"] = h
		builtinFuncs["oast"] = h
	}
}

// registerCondStyleFuncs 注册 cond 风格函数（读取 TemplateContext.flow / snapshots）
// 与 execCondition.go 的 condFuncs 同名同义，使模板引擎（URL/Headers/Body/Content/AdditionalParams）
// 也能使用 GetBody / GetJson / GetRespStatus / isJson 等函数，实现统一编程语言风格语法。
func registerCondStyleFuncs() {
	// ========== 请求取值 ==========
	builtinFuncs["GetBody"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "", nil
		}
		return string(f.RequestBody), nil
	}
	builtinFuncs["GetMethod"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "", nil
		}
		return f.Method, nil
	}
	builtinFuncs["GetUrl"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "", nil
		}
		return f.URL, nil
	}
	builtinFuncs["GetHost"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		if ctx != nil {
			if v, ok := ctx.get("Host"); ok {
				return v, nil
			}
		}
		f := ctx.flowRef()
		if f == nil {
			return "", nil
		}
		if u, err := url.Parse(f.URL); err == nil {
			return u.Hostname(), nil
		}
		return "", nil
	}
	builtinFuncs["GetScheme"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		if ctx != nil {
			if v, ok := ctx.get("Scheme"); ok {
				return v, nil
			}
		}
		f := ctx.flowRef()
		if f == nil {
			return "", nil
		}
		if u, err := url.Parse(f.URL); err == nil {
			return u.Scheme, nil
		}
		return "", nil
	}
	builtinFuncs["GetHeader"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 1)
		return tplFlowHeader(ctx, parts[0]), nil
	}
	builtinFuncs["GetCookie"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "", nil
		}
		raw := tplFlowHeader(ctx, "Cookie")
		name := strings.TrimSpace(splitArgsN(rawArgs, 1)[0])
		for _, part := range strings.Split(raw, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && strings.TrimSpace(kv[0]) == name {
				return strings.TrimSpace(kv[1]), nil
			}
		}
		return "", nil
	}
	builtinFuncs["GetJson"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "", nil
		}
		var data interface{}
		if json.Unmarshal(f.RequestBody, &data) != nil {
			return "", nil
		}
		key := strings.TrimSpace(splitArgsN(rawArgs, 1)[0])
		if key == "" {
			return "", nil
		}
		cur := data
		for _, p := range strings.Split(key, ".") {
			m, ok := cur.(map[string]interface{})
			if !ok {
				return "", nil
			}
			cur, ok = m[p]
			if !ok {
				return "", nil
			}
		}
		return jsonValueToStr(cur), nil
	}

	// ========== 响应引用（请求步骤快照）==========
	builtinFuncs["GetRespStatus"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		snaps := ctx.snapshotsRef()
		idx, err := strconv.Atoi(strings.TrimSpace(splitArgsN(rawArgs, 1)[0]))
		if err != nil || idx < 0 || idx >= len(snaps) || snaps[idx].Response == nil {
			return "0", nil
		}
		return strconv.Itoa(snaps[idx].Response.StatusCode), nil
	}
	builtinFuncs["GetRespBody"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		snaps := ctx.snapshotsRef()
		idx, err := strconv.Atoi(strings.TrimSpace(splitArgsN(rawArgs, 1)[0]))
		if err != nil || idx < 0 || idx >= len(snaps) || snaps[idx].Response == nil {
			return "", nil
		}
		return string(snaps[idx].Response.Body), nil
	}
	builtinFuncs["GetRespHeader"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		snaps := ctx.snapshotsRef()
		parts := splitArgsN(rawArgs, 2)
		idx, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || idx < 0 || idx >= len(snaps) || snaps[idx].Response == nil {
			return "", nil
		}
		name := ""
		if len(parts) > 1 {
			name = strings.TrimSpace(parts[1])
		}
		return responseHeader(snaps[idx].Response, name), nil
	}
	builtinFuncs["GetRespTime"] = func(_ string, _ *TemplateEngine, _ *TemplateContext) (string, error) {
		// 快照没有单独记录耗时，这里返回 0 占位（保留函数便于扩展）
		return "0", nil
	}

	// ========== 请求内容检测 ==========
	builtinFuncs["isJson"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "false", nil
		}
		return boolStr(json.Valid(f.RequestBody)), nil
	}
	builtinFuncs["isXml"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "false", nil
		}
		ct := strings.ToLower(tplFlowHeader(ctx, "Content-Type"))
		body := strings.TrimSpace(string(f.RequestBody))
		return boolStr(strings.Contains(ct, "xml") || strings.HasPrefix(body, "<")), nil
	}
	builtinFuncs["isForm"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "false", nil
		}
		ct := strings.ToLower(tplFlowHeader(ctx, "Content-Type"))
		body := string(f.RequestBody)
		return boolStr(strings.Contains(ct, "x-www-form-urlencoded") ||
			(strings.Contains(body, "=") && !strings.Contains(body, " "))), nil
	}
	builtinFuncs["isUpload"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		ct := strings.ToLower(tplFlowHeader(ctx, "Content-Type"))
		return boolStr(strings.Contains(ct, "multipart/form-data")), nil
	}
	builtinFuncs["hasParams"] = func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "false", nil
		}
		hasQuery := false
		if u, err := url.Parse(f.URL); err == nil && u.RawQuery != "" {
			hasQuery = true
		}
		body := string(f.RequestBody)
		hasBody := strings.Contains(body, "=") || strings.TrimSpace(body) != ""
		return boolStr(hasQuery || hasBody), nil
	}

	// ========== 方法检测 ==========
	builtinFuncs["isPost"] = tplCondMethod("POST")
	builtinFuncs["isGet"] = tplCondMethod("GET")
	builtinFuncs["isPut"] = tplCondMethod("PUT")
	builtinFuncs["isDelete"] = tplCondMethod("DELETE")

	// ========== 站点类型（URL 后缀）==========
	builtinFuncs["isPhp"] = tplCondExt(".php")
	builtinFuncs["isJsp"] = tplCondExt(".jsp")
	builtinFuncs["isAsp"] = tplCondExt(".asp")
	builtinFuncs["isAspx"] = tplCondExt(".aspx")
	builtinFuncs["isHtml"] = tplCondExt(".html")

	// ========== 字符串工具（补充已有函数）==========
	builtinFuncs["contains"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "false", nil
		}
		return boolStr(strings.Contains(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx))), nil
	}
	builtinFuncs["startsWith"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "false", nil
		}
		return boolStr(strings.HasPrefix(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx))), nil
	}
	builtinFuncs["endsWith"] = func(rawArgs string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		parts := splitArgsN(rawArgs, 2)
		if len(parts) < 2 {
			return "false", nil
		}
		return boolStr(strings.HasSuffix(resolveArg(parts[0], ctx), resolveArg(parts[1], ctx))), nil
	}
}

// tplFlowHeader 从模板上下文被动流量请求头中取值（大小写不敏感）
func tplFlowHeader(ctx *TemplateContext, name string) string {
	f := ctx.flowRef()
	if f == nil {
		return ""
	}
	for _, line := range strings.Split(string(f.RequestHeadersRaw), "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			if strings.EqualFold(strings.TrimSpace(line[:idx]), name) {
				return strings.TrimSpace(line[idx+1:])
			}
		}
	}
	return ""
}

// tplCondMethod 模板侧请求方法检测函数
func tplCondMethod(m string) TemplateFuncHandler {
	return func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "false", nil
		}
		return boolStr(strings.EqualFold(f.Method, m)), nil
	}
}

// tplCondExt 模板侧 URL 后缀检测函数
func tplCondExt(ext string) TemplateFuncHandler {
	return func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		f := ctx.flowRef()
		if f == nil {
			return "false", nil
		}
		u, err := url.Parse(f.URL)
		if err != nil {
			return "false", nil
		}
		return boolStr(strings.HasSuffix(strings.ToLower(u.Path), ext)), nil
	}
}

// ============================================================
// 内部辅助函数
// ============================================================

// boolStr 将 bool 转换为 "true"/"false" 字符串
func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// formatNum 将浮点数格式化为整数或保留必要小数位的字符串
func formatNum(f float64) string {
	if f == math.Trunc(f) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// numericOp 解析两个数字参数并执行运算
func numericOp(rawArgs string, ctx *TemplateContext, op func(a, b float64) float64) (string, error) {
	parts := splitArgsN(rawArgs, 2)
	if len(parts) < 2 {
		return "0", nil
	}
	a, _ := strconv.ParseFloat(strings.TrimSpace(resolveArg(parts[0], ctx)), 64)
	b, _ := strconv.ParseFloat(strings.TrimSpace(resolveArg(parts[1], ctx)), 64)
	return formatNum(op(a, b)), nil
}

// parseTwoNums 解析两个数字参数
func parseTwoNums(rawArgs string, ctx *TemplateContext) (float64, float64, error) {
	parts := splitArgsN(rawArgs, 2)
	if len(parts) < 2 {
		return 0, 0, fmt.Errorf("需要两个数字参数")
	}
	a, err := strconv.ParseFloat(strings.TrimSpace(resolveArg(parts[0], ctx)), 64)
	if err != nil {
		return 0, 0, err
	}
	b, err := strconv.ParseFloat(strings.TrimSpace(resolveArg(parts[1], ctx)), 64)
	if err != nil {
		return 0, 0, err
	}
	return a, b, nil
}

// ============================================================
// 版本号解析/比较（版本区间类 CVE 模版的基础设施）
// ============================================================

// versionNoiseWindow 解析版本号时最多向后看的字节数。
// 为什么要有上限：这个函数也会被喂进"整段响应体"（模板里 $v 取错时），
// 无上限地扫描长文本会把无关数字当成版本号；真实版本号总是出现在很靠前的位置
// （"Stable tag: 1.2.3" / "nginx/1.21.6" / "Version: 12.2.1.4.0"）。
const versionNoiseWindow = 64

// parseVersionParts 从任意文本里解析出版本号数字段。
//
// 允许前后带噪声：Apache/2.4.49、nginx/1.21.6、v2.4.49 (Unix)、12.2.1.4.0、
// "Stable tag: 5.7.2"。取第一段形如 1 / 1.2 / 1.2.3 的连续"数字.数字"串。
// 段内含字母时只取该段的前导数字（"1.2b" → [1,2]）；完全解析不出返回 ok=false。
func parseVersionParts(s string) ([]int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}

	limit := len(s)
	if limit > versionNoiseWindow {
		limit = versionNoiseWindow
	}
	start := -1
	for i := 0; i < limit; i++ {
		if s[i] >= '0' && s[i] <= '9' {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, false
	}

	end := start
	for end < len(s) && (s[end] == '.' || (s[end] >= '0' && s[end] <= '9')) {
		end++
	}

	raw := strings.Trim(s[start:end], ".")
	if raw == "" {
		return nil, false
	}

	out := make([]int, 0, 4)
	for _, seg := range strings.Split(raw, ".") {
		if seg == "" {
			continue
		}
		n, err := strconv.Atoi(seg)
		if err != nil {
			digits := 0
			for digits < len(seg) && seg[digits] >= '0' && seg[digits] <= '9' {
				digits++
			}
			if digits == 0 {
				continue
			}
			n, err = strconv.Atoi(seg[:digits])
			if err != nil {
				continue
			}
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// compareVersionParts 逐段比较版本号：a<b 返回 -1，a==b 返回 0，a>b 返回 1。
// 缺段按 0 补齐（2.4 == 2.4.0），比较是纯数字的（1.10 > 1.9）。
func compareVersionParts(a, b []int) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

// versionCmpArgs 解析两个版本参数并比较，任一侧解析失败返回 ok=false
func versionCmpArgs(rawArgs string, ctx *TemplateContext) (int, bool) {
	parts := splitArgsN(rawArgs, 2)
	if len(parts) < 2 {
		return 0, false
	}
	a, aok := parseVersionParts(resolveArg(parts[0], ctx))
	b, bok := parseVersionParts(resolveArg(parts[1], ctx))
	if !aok || !bok {
		return 0, false
	}
	return compareVersionParts(a, b), true
}

// isPrivateIPAddr 判断 IP 字符串是否属于私有地址范围
func isPrivateIPAddr(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	privateRanges := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"::1/128",
		"fc00::/7",
		"fe80::/10",
	}
	for _, cidr := range privateRanges {
		_, network, err := net.ParseCIDR(cidr)
		if err == nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

// tplOobVar 读取 scanner 注入的反连变量（$oobToken / $oobDomain / $oobURL）。
// 单独抽出来是为了让 {{oobDomain}} 这类函数式写法和 $oobDomain 变量写法**取到同一个值**：
// 两者都从上下文读，避免"函数自己造一个域名、变量又是另一个"导致命中对不上。
func tplOobVar(ctx *TemplateContext, key string) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.get(key)
	return v
}
