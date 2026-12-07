package scanFun

import (
	"strings"
	"testing"
)

// 报文编码（GBK 等）单元的测试 —— 与 GUI「请求体编码」下拉一一对应
func TestBruteCharsetEncodeDecode(t *testing.T) {
	src := []byte("user=中文&pwd=测试123")
	encoded := bruteEncodeBody(src, "gbk")
	if len(encoded) == len(src) {
		t.Fatalf("GBK 编码后长度应与 UTF-8 不同：%d vs %d", len(encoded), len(src))
	}
	if string(encoded) == string(src) {
		t.Fatalf("GBK 编码未生效")
	}
	// 解回来应逐字节一致
	back := bruteDecodeBody(encoded, "gbk", "")
	if back != string(src) {
		t.Fatalf("GBK 往返失败: %q", back)
	}

	// 未指定 / 未识别 → 原样，绝不因为编码问题失败
	if string(bruteEncodeBody(src, "")) != string(src) {
		t.Fatalf("空 charset 应原样")
	}
	if string(bruteEncodeBody(src, "utf-8")) != string(src) {
		t.Fatalf("utf-8 应原样")
	}
	if string(bruteEncodeBody(src, "no-such-charset")) != string(src) {
		t.Fatalf("未识别 charset 应原样")
	}
	if bruteDecodeBody(src, "", "") != string(src) {
		t.Fatalf("无 charset 时解码应原样")
	}
}

func TestBruteCharsetAliases(t *testing.T) {
	for _, name := range []string{"gbk", "GBK", " gb2312 ", "cp936", "GB-2312"} {
		if bruteCharsetByName(name) == nil {
			t.Fatalf("%q 应解析为 GBK 系列", name)
		}
	}
	// utf-8 由"视作原样（nil）"改为**显式识别**：nil 在响应解码顺序里等于"认不出"，
	// 会滑到"用户选的请求体编码"兜底 → "请求体 GBK + 响应声明 utf-8"整页乱码
	//（2026-10-05 在线联调实证）。恒等性由 TestBruteCharsetUtf8HintBeatsFallback 用真实字节钉住。
	for _, name := range []string{"utf-8", "UTF8", "utf_8"} {
		if bruteCharsetByName(name) == nil {
			t.Fatalf("%q 应是显式可识别编码（返回 nil 会滑到 fallback）", name)
		}
	}
	for _, name := range []string{"", "unknown", "   "} {
		if bruteCharsetByName(name) != nil {
			t.Fatalf("%q 才是「原样」（nil）", name)
		}
	}
	if bruteCharsetByName("big5") == nil || bruteCharsetByName("shift_jis") == nil || bruteCharsetByName("latin1") == nil {
		t.Fatalf("big5 / shift_jis / latin1 都应可解析")
	}
}

func TestBruteCharsetFromHeaders(t *testing.T) {
	cases := map[string]string{
		"Content-Type: text/html; charset=gbk\r\nServer: nginx\r\n": "gbk",
		"content-type: application/json;charset=UTF-8\r\n":          "UTF-8",
		"Content-Type: text/html; charset=\"GB2312\"\r\n":           "GB2312",
		"Server: nginx\r\n": "",
		"":                  "",
	}
	for in, want := range cases {
		if got := bruteCharsetFromHeaders(in); !strings.EqualFold(got, want) {
			t.Fatalf("charset 解析 %q = %q，期望 %q", in, got, want)
		}
	}
}

// 响应头声明 charset=utf-8 时**必须按 UTF-8 解码**，不得落回"用户选的请求体编码"。
//
// 由来（2026-10-05 在线联调实证的真 bug）：请求体编码设成 GBK 去打一个 UTF-8 站点，
// 响应里的 `cn=中文` 被解成 `cn=涓�枃`（UTF-8 字节按 GBK 解），于是
// 报文面板整片乱码、返回字符关键字（中文）也匹配不上。根因是字符集表把 utf-8
// 当"认不出"（返回 nil）→ 解码顺序里直接滑到 fallback。
func TestBruteCharsetUtf8HintBeatsFallback(t *testing.T) {
	utf8Body := []byte("cn=中文")
	if got := bruteDecodeBody(utf8Body, "utf-8", "gbk"); got != "cn=中文" {
		t.Fatalf("响应声明 utf-8 时必须按 UTF-8 解码（现在落回了请求体编码）：%q", got)
	}
	// 同样内容用 GBK 发：响应头声明 utf-8 时也应正确解出（不能按 GBK 解）
	gbkBody := bruteEncodeBody(utf8Body, "gbk")
	if string(gbkBody) == string(utf8Body) {
		t.Fatalf("GBK 编码未生效，用例无效")
	}
	if got := bruteDecodeBody(gbkBody, "utf-8", "gbk"); got == "cn=中文" {
		t.Fatalf("GBK 字节不该因为声明 utf-8 就解对（说明压根没按 utf-8 解）：%q", got)
	}
	// 对照：响应头**没有**声明 charset 时，才轮到用户选的编码兜底
	if got := bruteDecodeBody(gbkBody, "", "gbk"); got != "cn=中文" {
		t.Fatalf("响应无 charset 时应按请求体编码兜底解码：%q", got)
	}
	// 别名与大小写
	for _, name := range []string{"UTF-8", "utf8", "ASCII", "us-ascii"} {
		if bruteCharsetByName(name) == nil {
			t.Fatalf("%s 应被识别为 UTF-8 编码（返回 nil 会滑到 fallback）", name)
		}
	}
}
