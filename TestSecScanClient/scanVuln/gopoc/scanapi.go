package gopoc

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"math/big"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// scan 内置 API 符号构建
// ============================================================
// 所有纯函数在宿主侧实现（Go 编译），POC 通过 `import "scan"` 直接调用，
// 比让 POC 自己 import 标准库更稳定、更方便、更安全（沙箱白名单）。

// scanSymbols 构建注入给 Go 热加载 POC 的 "scan" 包全部符号
func scanSymbols(env *pocEnv) map[string]reflect.Value {
	return map[string]reflect.Value{
		// ===== 数据 =====
		"Flow":   reflect.ValueOf(env.flow),
		"Config": reflect.ValueOf(env.config),

		// ===== 主机扫描目标（2026-10-31）=====
		// 主机扫描链路执行 Go POC 时注入（Web 流量模式下恒为空串/0）。
		// 主机 POC 用标准库 net 对 TargetHost:TargetPort 自行做原始 TCP 协议探测
		//（yaegi 已注入全量 Go 标准库：net/encoding/binary/... 均可直接 import）。
		"TargetHost": reflect.ValueOf(func() string { return env.hostTarget }),
		"TargetPort": reflect.ValueOf(func() int { return env.portTarget }),

		// ===== 类型 =====
		"VulnFinding":  reflect.ValueOf((*conf.GoVulnFinding)(nil)),
		"HTTPResponse": reflect.ValueOf((*conf.GoHTTPResponse)(nil)),

		// ===== 核心 =====
		"Log":    reflect.ValueOf(env.log),
		"Report": reflect.ValueOf(env.report),
		"HTTP":   reflect.ValueOf(env.http),

		// ===== 便捷 HTTP（自动带 Cookie 会话）=====
		"HTTPGet":  reflect.ValueOf(func(rawurl string) conf.GoHTTPResponse { return env.http("GET", rawurl, nil, "") }),
		"HTTPPost": reflect.ValueOf(func(rawurl, body string) conf.GoHTTPResponse { return env.http("POST", rawurl, nil, body) }),
		"HTTPJSONPost": reflect.ValueOf(func(rawurl, jsonBody string) conf.GoHTTPResponse {
			return env.http("POST", rawurl, map[string]string{"Content-Type": "application/json"}, jsonBody)
		}),
		"HTTPHeader": reflect.ValueOf(env.http),

		// ===== 字符串 =====
		"ToLower":   reflect.ValueOf(strings.ToLower),
		"ToUpper":   reflect.ValueOf(strings.ToUpper),
		"Trim":      reflect.ValueOf(strings.TrimSpace),
		"TrimCut":   reflect.ValueOf(strings.Trim),
		"Replace":   reflect.ValueOf(strings.ReplaceAll),
		"Split":     reflect.ValueOf(strings.Split),
		"Join":      reflect.ValueOf(strings.Join),
		"Contains":  reflect.ValueOf(strings.Contains),
		"HasPrefix": reflect.ValueOf(strings.HasPrefix),
		"HasSuffix": reflect.ValueOf(strings.HasSuffix),
		"Index":     reflect.ValueOf(strings.Index),
		"Substr":    reflect.ValueOf(substrFn),
		"Len":       reflect.ValueOf(func(s string) int { return len(s) }),
		"Repeat":    reflect.ValueOf(strings.Repeat),

		// ===== 编解码 / 哈希 =====
		"Base64Encode": reflect.ValueOf(func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }),
		"Base64Decode": reflect.ValueOf(func(s string) string {
			b, err := base64.StdEncoding.DecodeString(s)
			if err != nil {
				return ""
			}
			return string(b)
		}),
		"URLEncode": reflect.ValueOf(url.QueryEscape),
		"URLDecode": reflect.ValueOf(func(s string) string {
			v, err := url.QueryUnescape(s)
			if err != nil {
				return ""
			}
			return v
		}),
		"HexEncode": reflect.ValueOf(func(s string) string { return hex.EncodeToString([]byte(s)) }),
		"HexDecode": reflect.ValueOf(func(s string) string {
			b, err := hex.DecodeString(s)
			if err != nil {
				return ""
			}
			return string(b)
		}),
		"MD5":    reflect.ValueOf(hashHex(md5.New)),
		"SHA1":   reflect.ValueOf(hashHex(sha1.New)),
		"SHA256": reflect.ValueOf(hashHex(sha256.New)),

		// ===== 正则 =====
		"RegexMatch": reflect.ValueOf(func(s, pattern string) bool {
			ok, _ := regexp.MatchString(pattern, s)
			return ok
		}),
		"RegexExtract": reflect.ValueOf(regexExtractFn),
		"RegexExtractAll": reflect.ValueOf(func(s, pattern, sep string) string {
			re, err := regexp.Compile(pattern)
			if err != nil {
				return ""
			}
			return strings.Join(re.FindAllString(s, -1), sep)
		}),

		// ===== JSON =====
		"JSONGet":   reflect.ValueOf(jsonGetFn),
		"JSONValid": reflect.ValueOf(func(s string) bool { return json.Valid([]byte(s)) }),
		"JSONDump": reflect.ValueOf(func(v interface{}) string {
			b, err := json.Marshal(v)
			if err != nil {
				return ""
			}
			return string(b)
		}),

		// ===== 随机 / 时间 =====
		"RandInt":     reflect.ValueOf(randIntFn),
		"RandString":  reflect.ValueOf(randStringFn),
		"RandAlpha":   reflect.ValueOf(func(n int) string { return randFromCharset("abcdefghijklmnopqrstuvwxyz", n) }),
		"RandNum":     reflect.ValueOf(func(n int) string { return randFromCharset("0123456789", n) }),
		"UUID":        reflect.ValueOf(uuidFn),
		"Timestamp":   reflect.ValueOf(func() int64 { return time.Now().Unix() }),
		"TimestampMs": reflect.ValueOf(func() int64 { return time.Now().UnixMilli() }),
		"Sleep":       reflect.ValueOf(func(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }),

		// ===== URL 解析 =====
		"URLHost": reflect.ValueOf(func(rawurl string) string {
			u, err := url.Parse(rawurl)
			if err != nil {
				return ""
			}
			return u.Hostname()
		}),
		"URLPath": reflect.ValueOf(func(rawurl string) string {
			u, err := url.Parse(rawurl)
			if err != nil {
				return ""
			}
			return u.Path
		}),
		"URLQuery": reflect.ValueOf(func(rawurl string) string {
			u, err := url.Parse(rawurl)
			if err != nil {
				return ""
			}
			return u.RawQuery
		}),
		"URLScheme": reflect.ValueOf(func(rawurl string) string {
			u, err := url.Parse(rawurl)
			if err != nil {
				return ""
			}
			return u.Scheme
		}),
	}
}

// substrFn 截取子串 s[start:end]，越界自动裁剪
func substrFn(s string, start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > len(s) {
		end = len(s)
	}
	if start >= end {
		return ""
	}
	return s[start:end]
}

// hashHex 生成通用哈希函数（注入 MD5/SHA1/SHA256）
func hashHex(newHash func() hash.Hash) func(string) string {
	return func(s string) string {
		h := newHash()
		_, _ = h.Write([]byte(s))
		return fmt.Sprintf("%x", h.Sum(nil))
	}
}

// regexExtractFn 正则提取首个匹配；pattern 含捕获组时返回第 1 组，否则返回整个匹配
func regexExtractFn(s, pattern string) string {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	m := re.FindStringSubmatch(s)
	if len(m) == 0 {
		return ""
	}
	if len(m) > 1 && m[1] != "" {
		return m[1]
	}
	return m[0]
}

// jsonGetFn 从 JSON 字符串按点路径取值（支持 a.b.c 与 items.0.name），返回字符串
func jsonGetFn(jsonStr, path string) string {
	var data interface{}
	if err := json.Unmarshal([]byte(jsonStr), &data); err != nil {
		return ""
	}
	cur := data
	for _, key := range strings.Split(strings.Trim(path, "."), ".") {
		if m, ok := cur.(map[string]interface{}); ok {
			cur, ok = m[key]
			if !ok {
				return ""
			}
		} else if arr, ok := cur.([]interface{}); ok {
			idx, err := strconv.Atoi(key)
			if err != nil || idx < 0 || idx >= len(arr) {
				return ""
			}
			cur = arr[idx]
		} else {
			return ""
		}
	}
	switch v := cur.(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// randIntFn 生成 [min, max) 随机整数
func randIntFn(min, max int) int {
	if max <= min {
		max = min + 1
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(int64(max-min)))
	return min + int(n.Int64())
}

// randStringFn 生成 n 位随机字符串（字母+数字）
func randStringFn(n int) string {
	return randFromCharset("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", n)
}

// randFromCharset 从字符集生成随机串
func randFromCharset(charset string, n int) string {
	if n <= 0 {
		n = 8
	}
	b := make([]byte, n)
	for i := range b {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		b[i] = charset[idx.Int64()]
	}
	return string(b)
}

// uuidFn 生成 UUID v4
func uuidFn() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
