package scanFun

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// 二进制步骤（TemplateBinary / TemplateBase64）单元的测试 —— 与 GUI
// bruteTemplate.ts 的 binaryTemplateBytes / reconstructPacketBytes 成对
//（2026-10-09 用户需求：「上传文件的数据包在文件尾部加入文字后图片仍能正常显示」）。
//
// 不变量：
//  1. 二进制模板取自 base64 解出的**原始字节**（JSON 会把 0x80-0xFF 按 UTF-8 改写，base64 是唯一无损载体）；
//  2. 二进制模板**不做 toCRLF**（整包归一化会改写请求体里的 0x0A/0x0D，上传的文件就废了）；
//  3. §变量§ 界符在字节层是 UTF-8 双字节 C2 A7（GUI 侧的 binaryTemplateBytes 只把 token 界符补成双字节，
//     真实的单字节 0xA7 数据不动）—— 节点用 Go 字符串 "§"+name+"§" 做字节替换正好命中。

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func TestTemplateTextForBinary(t *testing.T) {
	raw := []byte("POST /u HTTP/1.1\r\nHost: a\r\n\r\n\x89PNG\r\n\x1a\n\x00\xff\xa7")
	if got := templateTextFor("IGNORED", b64(raw), true); got != string(raw) {
		t.Fatalf("二进制步骤应取 base64 原始字节: %q", got)
	}
	// 文本步骤：base64 字段被忽略
	if got := templateTextFor("PLAIN", b64(raw), false); got != "PLAIN" {
		t.Fatalf("文本步骤应直接用 Template: %q", got)
	}
	// 二进制但 base64 缺失/非法 → 回退 Template（不报错、不 panic）
	if got := templateTextFor("FALLBACK", "", true); got != "FALLBACK" {
		t.Fatalf("缺 base64 应回退 Template: %q", got)
	}
	if got := templateTextFor("FALLBACK", "!!!not-base64!!!", true); got != "FALLBACK" {
		t.Fatalf("非法 base64 应回退 Template: %q", got)
	}
}

func TestRenderChainStepBinaryKeepsBytes(t *testing.T) {
	task := &bruteTask{
		names:    []string{"f"},
		payloads: [][]string{{"shell.php"}},
		runVars:  map[string]string{},
	}
	// 模板字节：multipart 体（CRLF 边界 + PNG 签名里的孤立 \n + 单字节 0xA7 数据）
	//          + 一个 §f§ token（界符 = UTF-8 双字节 C2 A7）
	tpl := "POST /upload.php HTTP/1.1\r\n" +
		"Host: t.example.com\r\n" +
		"Content-Type: multipart/form-data; boundary=----X\r\n\r\n" +
		"------X\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"§f§\"\r\n\r\n" +
		"\x89PNG\r\n\x1a\n\xa7\x00\xff\r\n" +
		"------X--\r\n"
	task.cfg = conf.HttpBruteData{
		TemplateBinary:        true,
		RequestTemplate:       "IGNORED-BY-BINARY",
		RequestTemplateBase64: b64([]byte(tpl)),
	}
	got := task.renderChainStep(&conf.HttpBruteStepData{
		TemplateBinary: true,
		TemplateBase64: b64([]byte(tpl)),
	}, []int32{0}, nil)

	if !strings.Contains(got, "filename=\"shell.php\"") {
		t.Fatalf("载荷未替换: %q", got)
	}
	// CRLF 逐字节保留（multipart 边界必须仍是 CRLF，否则服务端解析不出图片）
	if !strings.Contains(got, "\r\n------X--\r\n") {
		t.Fatalf("multipart 边界被改写: %q", got)
	}
	if strings.Contains(got, "\n------X--\n") {
		t.Fatalf("出现 LF-only 边界（说明做了 CRLF 归一化）: %q", got)
	}
	// PNG 签名里的孤立 \n 没被改成 \r\n；单字节 0xA7 数据也没被改写
	if !strings.Contains(got, "\x89PNG\r\n\x1a\n") {
		t.Fatalf("PNG 签名字节被改写: %q", got)
	}
	if !strings.Contains(got, "\xa7\x00\xff") {
		t.Fatalf("二进制体里的 0xA7/0x00/0xFF 被改写: %q", got)
	}
	// 除 token 替换外，长度只差 "§f§" → "shell.php" 的部分。
	// ★ 注意 § 在 Go 源码里是 UTF-8 双字节 C2 A7，`len("§f§") == 5` 而不是 3；
	//   写死 +8 会算错（本轮实测踩过：got 203 want 207）。
	if want := len(tpl) - len("§f§") + len("shell.php"); len(got) != want {
		t.Fatalf("长度应只差载荷替换部分: got %d want %d", len(got), want)
	}
}

func TestRenderSingleBinaryKeepsBytes(t *testing.T) {
	tpl := "POST /a HTTP/1.1\r\nHost: x\r\n\r\n" + "\x00\x01\r\n\x0a\xff" + "§v§"
	task := &bruteTask{
		names:    []string{"v"},
		payloads: [][]string{{"END"}},
		runVars:  map[string]string{},
		cfg: conf.HttpBruteData{
			TemplateBinary:        true,
			RequestTemplateBase64: b64([]byte(tpl)),
			RequestTemplate:       "IGNORED",
		},
	}
	got := task.render([]int32{0})
	if !strings.HasSuffix(got, "END") {
		t.Fatalf("载荷未替换: %q", got)
	}
	if strings.Contains(strings.TrimSuffix(got, "END"), "\r\r\n") {
		t.Fatalf("换行被重复改写: %q", got)
	}
	if !strings.Contains(got, "\x00\x01\r\n\x0a\xff") {
		t.Fatalf("二进制体被改写: %q", got)
	}
	// 文本模式仍然 CRLF 归一（既有行为不回退）
	task.cfg.TemplateBinary = false
	task.cfg.RequestTemplate = "GET / HTTP/1.1\nHost: x\n\nbody§v§"
	got2 := task.render([]int32{0})
	if !strings.Contains(got2, "GET / HTTP/1.1\r\nHost: x\r\n\r\nbodyEND") {
		t.Fatalf("文本模板应统一 CRLF: %q", got2)
	}
}

func TestBruteVarInAnyTemplateBinary(t *testing.T) {
	bin := []byte("POST / HTTP/1.1\r\nHost: x\r\n\r\n" + "§tok§" + "\x00\xff")
	req := &conf.HttpBruteData{
		TemplateBinary:        true,
		RequestTemplateBase64: b64(bin),
	}
	if !bruteVarInAnyTemplate(req, "tok") {
		t.Fatalf("二进制模板里的 §tok§ 应被识别")
	}
	if bruteVarInAnyTemplate(req, "nope") {
		t.Fatalf("不存在的变量不该被识别")
	}
	// 链式：变量只出现在某一步的二进制模板里
	req2 := &conf.HttpBruteData{
		RequestTemplate: "GET / HTTP/1.1\r\nHost: x\r\n\r\n",
		Steps: []conf.HttpBruteStepData{{
			TemplateBinary: true,
			TemplateBase64: b64([]byte("POST / HTTP/1.1\r\nHost: x\r\n\r\n§step2§")),
		}},
	}
	if !bruteVarInAnyTemplate(req2, "step2") {
		t.Fatalf("链式二进制步骤里的变量应被识别")
	}
}

// 二进制步骤的请求体**不做字符集编码**（sendStep 的 rawBinary 分支）：charset 被强制清空，
// 报文已是原始字节，再套一层 GBK/UTF-8 只会破坏文件。这里钉住"清空 = 原样"这一条前提
// （sendStep 本身要发真请求，不在这里跑；清空动作由 TestBinaryBytesSourceGuards 用源码断言锁住）。
func TestBruteEncodeBodyEmptyIsIdentity(t *testing.T) {
	raw := []byte("------X\r\n\x89PNG\xa7\x00\xff\r\n------X--\r\n")
	if got := bruteEncodeBody(raw, ""); string(got) != string(raw) {
		t.Fatalf("空 charset 应原样返回: %q", got)
	}
	// 对照：charset 一旦非空就**真的会转码** —— 所以二进制步骤必须把它清空。
	// ★ 对照样本要用**合法 UTF-8 中文**：本轮实测发现用"含 0x89/0xA7 的非法 UTF-8 字节"当对照
	//   会踩空 —— x/text 的编码器对非法 UTF-8 直接报错，而 bruteEncodeBody 的设计就是
	//   "编码失败 → 原样发送"，于是输出**恰好等于**输入 ⇒ 断言"应不同"必然假红
	//   （对照本身失效，不是被测代码有问题）。中文样本 UTF-8 是 6 字节、GBK 是 4 字节，必然不同。
	cn := []byte("name=中文&x=1")
	if got := bruteEncodeBody(cn, "gbk"); string(got) == string(cn) {
		t.Fatalf("对照失效：GBK 对合法 UTF-8 中文必须改变字节（说明转码确实生效）")
	}
	if got := bruteEncodeBody(cn, "utf-8"); string(got) != string(cn) {
		t.Fatalf("UTF-8 对合法 UTF-8 文本应是恒等: %q", got)
	}
}

// 源码断言（跨语言契约的一部分）：sendStep 必须在 rawBinary 时清空 charset。
// 语义断言写不出来（要发真请求），但这几行恰好是"上传文件不被二次编码 / 不被 CRLF 归一化"的
// 唯一开关，被顺手删掉不会有任何测试变红 —— 所以用源码级护栏钉住。
//
// ★ 一律先把空白压平再比对：`gofmt` 会重排 `=` 两侧的空格与缩进，
//
//	写死空格的断言会在"只是格式化了"之后凭空变红（工作区已有同类教训）。
func TestBinaryBytesSourceGuards(t *testing.T) {
	src := readScanFunSource(t, "HttpBrute.go")
	flat := strings.Join(strings.Fields(src), " ")
	for _, c := range []struct{ why, needle string }{
		{"sendStep 的 rawBinary 分支必须清空 charset（否则二进制请求体会被 GBK/UTF-8 二次编码）",
			`if rawBinary { charset = "" }`},
		{"renderChainStep 的二进制分支必须跳过 toCRLF（整包归一化会改写请求体里的 0x0A/0x0D）",
			`if s.TemplateBinary { return text }`},
		{"render 的二进制分支必须跳过 toCRLF",
			`if t.cfg.TemplateBinary { return text }`},
		{"二进制步骤不得跟随重定向（重建报文会重排换行、破坏文件字节）",
			`if !rawBinary && t.cfg.FollowRedirect`},
		{"二进制模板必须优先取 base64 解码结果（JSON 会把 0x80-0xFF 按 UTF-8 改写）",
			`if binary && b64 != "" {`},
	} {
		if !strings.Contains(flat, c.needle) {
			t.Fatalf("%s\n  期望源码中出现（已压平空白）：%s", c.why, c.needle)
		}
	}
}

/** 读 scanFun 目录下的源文件（测试以包目录为 cwd 运行） */
func readScanFunSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", name, err)
	}
	return string(b)
}
