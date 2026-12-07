package scanFun

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// crlfStr 返回 CRLF（用函数而不是字面量：Go 源码里不出现裸转义序列，便于工具/评审阅读）
func crlfStr() string { return "\r\n" }

// 生成「线协议样例文件」给 GUI 侧的契约测试用（TestSecScanGui/tests/bruteWire.test.ts 读它）。
//
// 生成方式：结果条目**走生产出口** `task.encodePacket`（登记基线 / 决定补丁 / 统一列表字段），
// 而不是手写近似物 —— 这样样例与引擎运行时真正发出去的东西一致。
// 每次 go test 都会重写该文件，因此**任何一侧改字段名/类型都会让契约测试变红**：
//
//	· Go 侧改名 → 生成的样例里字段变了 → GUI 侧断言读不到 → 红；
//	· GUI 侧改名 → 它读不到样例里的字段 → 红。
func TestBruteWireFixtureGenerate(t *testing.T) {
	crlf := crlfStr()
	body := func(second string) string {
		return "HTTP/1.1 200 OK" + crlf + "Server: nginx" + crlf + crlf + "row-1" + "\n" + second + "\n" + "row-3"
	}
	base := body("row-2")
	changed := body("row-X")

	req := conf.HttpBruteData{
		ID:                     "fixture-1",
		RequestTemplate:        "GET /x?id=§v1§ HTTP/1.1" + crlf + "Host: h" + crlf + crlf,
		IsHttps:                false,
		Vars:                   []conf.HttpBruteVarData{{Name: "v1", Format: "lines", Payloads: "1\n2"}},
		AttackMode:             "pitchfork",
		Threads:                4,
		RetryCount:             1,
		RetryPauseMs:           200,
		DelayMs:                0,
		FollowRedirect:         true,
		UrlEncodePayload:       true,
		RetryStatusCodes:       "500|502",
		RetryBodyKeywords:      "retry",
		Keywords:               "ok\nflag",
		KeywordUseRegex:        false,
		KeywordExcludeHeaders:  true,
		KeywordCaseInsensitive: true,
		// 每关键字一行独立选项（3.519）：与 Keywords 的有效行一一同序对齐（GUI 契约测试同钉此字段）
		KeywordItems: []conf.HttpBruteKeywordData{
			{Text: "ok", Enabled: true, ExcludeHeaders: true, CaseInsensitive: true},
			{Text: "flag", Enabled: true, UseRegex: true},
		},
		BodyCharset:    "GBK",
		TimeoutSec:     30,
		MaxPacketChars: 65536,
		MaxResults:     2000000,
	}

	task := &bruteTask{id: "fixture-1", cfg: conf.HttpBruteData{MaxPacketChars: 65536}}
	it0 := task.encodePacket(conf.HttpBruteItemData{
		Idx: 0, Vals: []int32{0}, Status: 200, Length: int32(len(base)), TimeMs: 12, Retries: 0,
		Flags: bruteFlagRedirect, Hits: []int32{0}, Full: base,
	})
	it1 := task.encodePacket(conf.HttpBruteItemData{
		Idx: 1, Vals: []int32{1}, Status: 200, Length: int32(len(changed)), TimeMs: 9, Retries: 1,
		Flags: bruteFlagRetryMatched, Hits: []int32{0, 1}, Full: changed,
	})
	it2 := task.encodePacket(conf.HttpBruteItemData{
		Idx: 2, Vals: []int32{0}, Status: 0, Length: 0, TimeMs: 3, Retries: 2,
		// 注意：Go 侧的标志位只有 重定向/截断/命中重试条件 三位，**没有"错误"位** ——
		// 失败由 Err 非空表达，GUI 收到后自行补 ROW_FLAG_ERROR（见 applyWireItems）
		Flags: 0, Err: "timeout",
	})
	if it1.Patch == "" {
		t.Fatalf("样例里第 2 条应走补丁（encodePacket 判定为整包了）")
	}
	if it2.BaseID != -1 {
		t.Fatalf("失败行必须显式标 BaseID=-1（否则 GUI 会当『与基线一致』→ 显示成第一条成功响应）")
	}

	push := conf.HttpBrutePushData{
		ID:       "fixture-1",
		Total:    3,
		Done:     3,
		Success:  2,
		Failed:   1,
		Retried:  1,
		Hits:     1,
		Finished: true,
		Stopped:  false,
		Paused:   false,
		Items:    []conf.HttpBruteItemData{it0, it1, it2},
	}

	out := map[string]any{"request": req, "push": push}

	// ── 二进制样例（3.563）────────────────────────────────────────────────────────
	// 上面那份样例的报文是纯文本，`TemplateBinary` / `TemplateBase64` /
	// `RequestTemplateBase64` 三个字段带 omitempty、零值被省略 ⇒ 样例里根本不出现，
	// 于是"两侧字段名是否一致"**没有机器核对**（本项目硬规矩：跨语言协议必须有护栏）。
	// 这里额外产出两个二进制样例（顶层单包 + 链式步骤各一），让三个字段名真实出现在
	// 样例文件里；任一侧改名 ⇒ 样例键名跟着变 ⇒ GUI 侧 bruteWire.test.ts 断言变红。
	//
	// 字节内容刻意**含非 UTF-8 字节**（PNG 魔数 0x89 + 0xFF/0xFE）与**尾部追加文本**，
	// 正是"上传文件包在文件尾部加文字"的真实形态：
	//   · 若哪天有人把 base64 通道退回 latin1 文本通道，JSON 的 UTF-8 重编码会把
	//     0x89 变成 C2 89、0xFF 变成 C3 BF ⇒ 解码后的字节数与样例不符 ⇒ 红。
	//     （断言在 GUI 侧：base64 解出来的字节必须逐字节等于这里的原始切片）
	pngMagic := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0xFF, 0xFE}
	binTemplate := make([]byte, 0, 128)
	binTemplate = append(binTemplate, []byte("POST /up HTTP/1.1"+crlf+"Host: h"+crlf+crlf+"--B"+crlf)...)
	binTemplate = append(binTemplate, pngMagic...)
	binTemplate = append(binTemplate, []byte(crlf+"--B--"+crlf+"APPENDED-TEXT")...)
	binB64 := base64.StdEncoding.EncodeToString(binTemplate)

	reqBin := conf.HttpBruteData{
		ID:                    "fixture-bin",
		RequestTemplate:       "POST /up HTTP/1.1" + crlf + "Host: h" + crlf + crlf,
		IsHttps:               false,
		Vars:                  []conf.HttpBruteVarData{{Name: "v1", Format: "lines", Payloads: "1"}},
		AttackMode:            "sniper",
		Threads:               1,
		BodyCharset:           "GBK",
		TimeoutSec:            30,
		MaxPacketChars:        65536,
		MaxResults:            2000000,
		TemplateBinary:        true,
		RequestTemplateBase64: binB64,
	}
	stepBin := conf.HttpBruteStepData{
		Template:       "POST /up HTTP/1.1" + crlf + "Host: h" + crlf + crlf,
		Judge:          true,
		TemplateBinary: true,
		TemplateBase64: binB64,
	}
	out["requestBinary"] = reqBin
	out["stepBinary"] = stepBin
	// 同时把"原始字节的 base64"单列一份，供 GUI 侧做**逐字节**比对（不依赖 base64 解码实现差异）
	out["binaryTemplateBase64"] = binB64

	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	dst := filepath.Join("..", "..", "TestSecScanGui", "tests", "fixtures", "brute_wire.json")
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		t.Fatalf("写样例文件失败（%s）：%v", dst, err)
	}

	// 回读校验：样例文件必须能被当前结构体解回来（防止写出不自洽的样例）
	back, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("回读失败: %v", err)
	}
	var parsed struct {
		Request       conf.HttpBruteData     `json:"request"`
		Push          conf.HttpBrutePushData `json:"push"`
		RequestBinary conf.HttpBruteData     `json:"requestBinary"`
		StepBinary    conf.HttpBruteStepData `json:"stepBinary"`
	}
	if err := json.Unmarshal(back, &parsed); err != nil {
		t.Fatalf("样例文件解析失败: %v", err)
	}
	// 二进制样例必须自洽：三个新字段落盘后能解回来，且 base64 往返逐字节一致
	if !parsed.RequestBinary.TemplateBinary || parsed.RequestBinary.RequestTemplateBase64 != binB64 {
		t.Fatalf("二进制单包样例未正确落盘：%+v", parsed.RequestBinary)
	}
	if !parsed.StepBinary.TemplateBinary || parsed.StepBinary.TemplateBase64 != binB64 {
		t.Fatalf("二进制步骤样例未正确落盘：%+v", parsed.StepBinary)
	}
	if dec, derr := base64.StdEncoding.DecodeString(parsed.RequestBinary.RequestTemplateBase64); derr != nil || !bytes.Equal(dec, binTemplate) {
		t.Fatalf("base64 往返不一致（原始 %d 字节）：err=%v", len(binTemplate), derr)
	}
	if parsed.Request.BodyCharset != "GBK" || len(parsed.Push.Items) != 3 {
		t.Fatalf("样例文件内容与结构体不一致：%+v", parsed)
	}
	if parsed.Push.Items[1].Patch == "" {
		t.Fatalf("样例里应包含一条补丁项")
	}
	// 列表字段必须是数组（Go 的 nil 切片会编码成 null；引擎出口已统一兜住）
	for i, it := range parsed.Push.Items {
		if it.Vals == nil || it.Hits == nil {
			t.Fatalf("第 %d 条的列表字段是 null：Vals=%v Hits=%v", i, it.Vals, it.Hits)
		}
	}
}
