package scanVuln

// yamlBinaryBody_test.go —— yaml 模版的**二进制请求体**能力护栏（2026-09-20 新增）
//
// 背景：下载的 PoC 语料里有大量"二进制请求体"载荷——序列化字节流（Java 反序列化）、
// 压缩包（zip slip 上传）、图片马、PHP/JSP 的 `\x00` 截断串等。这些载荷在 YAML 里**写不了**：
// 控制字符会让 YAML 解析直接失败（`control characters are not allowed`，C0 与 C1 区都禁）。
//
// 修法：用 `hexDecode(<hex>)`（推荐）或 `unquote(<go转义串>)` 在**渲染阶段**把文本还原成原始字节。
// Go 字符串本身就是字节序列，所以还原结果可以直接作为请求体发出，不需要改协议层。
//
// 本文件把三件事钉死：
//  1. 渲染出的二进制体**逐字节**等于原始载荷（含 0x00、0xFF 这些"看起来像文本结束"的字节）；
//  2. 二进制体经过模板渲染链路（bare call → $变量 → {{...}}）不会被哨兵/转义破坏；
//  3. `unquote` 与 `hexDecode` 两条路径产出一致，且认不出的转义原样保留（不报错）。

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestHexDecodeAndUnquoteEquivalence 两条路径（hexDecode / unquote）产出一致，且认不出的转义保留
func TestHexDecodeAndUnquoteEquivalence(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	cases := []struct {
		expr string
		want string
	}{
		// ZIP 头 + 少量字节（PK\x03\x04\x14\x00\x00\x00\x08\x00）
		{`hexDecode(504b0304140000000800)`, "PK\x03\x04\x14\x00\x00\x00\x08\x00"},
		// 带分隔符/前缀的宽松写法
		{`hexDecode(0x50 4B 03 04)`, "PK\x03\x04"},
		{`hexDecode(50-4B-03-04)`, "PK\x03\x04"},
		{`hexDecode(50:4b:03:04)`, "PK\x03\x04"},
		// unquote：Go 风格转义
		{`unquote(PK\x03\x04\x14\x00)`, "PK\x03\x04\x14\x00"},
		{`unquote(a\tb\nc\\d\"e)`, "a\tb\nc\\d\"e"},
		// 认不出的转义原样保留（正则片段是内容，不是转义）
		{`unquote(\d+\w)`, `\d+\w`},
		// {{...}} 冒号语法同样可用
		{`{{hexDecode:504b0304}}`, "PK\x03\x04"},
		{`{{unquote:PK\x03\x04}}`, "PK\x03\x04"},
		// 2026-11-07 哨兵转义重设计回归：二进制里天然含 0x01/0x02（gzip 输出必含）时必须逐字节
		// 无损——旧"裸哨兵"方案会在渲染结束时把这两字节改写成 '{'/'}'（真实事故：Barracuda ESG
		// CVE-2026-116606 模版的 tar 报文被改坏且不报错，见 barracudaChain_test.go）
		{`hexDecode(0102ff7b7d0102030405)`, "\x01\x02\xff{}\x01\x02\x03\x04\x05"},
		{`hexDecode(7b7b7d7d017b02)`, "{{}}\x01{\x02"},
	}

	for _, c := range cases {
		got, err := te.Render(c.expr, ctx)
		if err != nil {
			t.Fatalf("%s 渲染失败: %v", c.expr, err)
		}
		if got != c.want {
			t.Fatalf("%s 渲染结果不符\n  got:  %q\n  want: %q", c.expr, got, c.want)
		}
	}
}

// TestHexDecodeRejectsOddLength 奇数长度要**明确报错**（而不是静默发半个字节出去）
func TestHexDecodeRejectsOddLength(t *testing.T) {
	te := newTemplateEngine()
	if _, err := te.Render(`hexDecode(504b030)`, newTemplateContext()); err == nil {
		t.Fatal("奇数长度 hex 应报错（静默发出半个字节会让请求体全错且难排查）")
	}
}

// TestYamlBinaryBodySentByteExact 二进制请求体必须**逐字节**到达服务端
func TestYamlBinaryBodySentByteExact(t *testing.T) {
	// 一份"看起来像 zip、且含 NUL 与高位字节"的载荷（不追求是合法 zip，只验证字节保真）
	payload := []byte{'P', 'K', 0x03, 0x04, 0x14, 0x00, 0x00, 0x00, 0x08, 0x00,
		0x00, 0x00, 0x00, 0x00, 0xff, 0xfe, 0x00, 0x7f, 0x80, 0xc3, 0x28}

	var got []byte
	var gotLen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		gotLen = r.Header.Get("Content-Length")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "二进制请求体",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:  "POST",
				Url:     "/upload",
				Headers: "Content-Type: application/octet-stream",
				// 模板文本是纯 ASCII 的 hex —— YAML 能安全承载，渲染时还原成原始字节
				PostData: "{{hexDecode:" + hexOf(payload) + "}}",
				Remark:   "上传二进制载荷（hex 编码写入模版，渲染时还原）",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "status", ResponseIndex: -1, Condition: "equals", Content: "200"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	if _, _, err := sc.Run(); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("服务端收到的请求体与原始载荷不一致\n  got:  %q\n  want: %q", got, payload)
	}
	// Content-Length 必须按**字节数**算（二进制体里 NUL/高位字节很容易被按字符数算错）
	if gotLen != itoa(len(payload)) {
		t.Fatalf("Content-Length 应为 %d（字节数），实际 %q", len(payload), gotLen)
	}
}

// TestYamlUnquoteBinaryBody 同一载荷走 unquote（nuclei 语料的写法）也要字节保真
func TestYamlUnquoteBinaryBody(t *testing.T) {
	payload := "PK\x03\x04\x14\x00\xff\x00"
	var got []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "unquote 二进制体",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method: "POST", Url: "/upload",
				Headers: "Content-Type: application/octet-stream",
				// 注意：`\x03` 在 YAML 单引号/块标量里就是字面反斜杠+x+0+3，不会被 YAML 解释
				PostData: "unquote(PK\\x03\\x04\\x14\\x00\\xff\\x00)",
				Remark:   "上传二进制载荷（Go 转义写法）",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "status", ResponseIndex: -1, Condition: "equals", Content: "200"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	if _, _, err := sc.Run(); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if string(got) != payload {
		t.Fatalf("服务端收到的请求体不一致\n  got:  %q\n  want: %q", got, payload)
	}
}

// hexOf 把字节切片转成 hex 文本（测试用）
func hexOf(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&0x0f])
	}
	return string(out)
}

// itoa 十进制的极简实现（避免为测试再引 strconv）
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
