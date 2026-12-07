package aiAgent

// ============================================================================
// ca_direct_poc_test.go —— 「AI构建POC」直接构建模式的 Agent 侧契约（2026-09-16 新增）
// ============================================================================
// 覆盖两件事：
//   1. 系统提示词取值：任务携带的（用户配置）优先，为空回退兜底常量；
//   2. 直接模式的分支形态：跳过源码判定、真实进入 POC 构建链路（源码级守卫）。
// ============================================================================

import (
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestPocSysPromptOfPrefersTaskPrompt 任务携带的提示词优先于兜底常量。
//
// 这是"用户在提示词组配置里改了提示词能真正生效"的唯一保证点：
// 控制器把正文塞进 CaVerifyTask.PocPrompt，AiAgent 必须用它。
func TestPocSysPromptOfPrefersTaskPrompt(t *testing.T) {
	custom := "自定义提示词：只做只读验证"
	if got := pocSysPromptOf(conf.CaVerifyTask{PocPrompt: custom}); got != custom {
		t.Errorf("应优先使用任务下发的提示词，实际 %q", got)
	}
	// 两侧空白应被 trim，但内容保留
	if got := pocSysPromptOf(conf.CaVerifyTask{PocPrompt: "  " + custom + "\n"}); got != custom {
		t.Errorf("应 trim 后使用，实际 %q", got)
	}
}

// TestPocSysPromptOfFallsBack 未下发（旧控制器）时回退兜底常量，且兜底必须带关键约束。
//
// 兜底不是"随便一句话"：它要在旧控制器/灰度场景下仍然保住只读、平台适配与白名单约束，
// 否则这些环境下 AI 会失去防护。
func TestPocSysPromptOfFallsBack(t *testing.T) {
	for _, vt := range []conf.CaVerifyTask{{}, {PocPrompt: ""}, {PocPrompt: "   \n\t "}} {
		got := pocSysPromptOf(vt)
		if strings.TrimSpace(got) == "" {
			t.Fatal("未下发提示词时不应返回空串（会让 AI 完全失去约束）")
		}
		if got != pocSysPromptFallback {
			t.Errorf("应回退到 pocSysPromptFallback，实际 %q", got)
		}
	}
	for _, kw := range []string{"只读", "白名单", "平台"} {
		if !strings.Contains(pocSysPromptFallback, kw) {
			t.Errorf("兜底提示词缺少关键约束 %q", kw)
		}
	}
}

// TestPocSysPromptUsedByVerifyFindingWithPoc 生产路径必须走 pocSysPromptOf。
//
// 若哪天有人把它换回硬编码字符串，用户配置就直接失效了（无报错、只是配置不生效）。
func TestPocSysPromptUsedByVerifyFindingWithPoc(t *testing.T) {
	src := string(readSource(t, "caVerifyPoc.go"))
	if !strings.Contains(src, "{Role: \"system\", Content: pocSysPromptOf(vt)}") {
		t.Error("构造 POC 的 system 提示词应经 pocSysPromptOf(vt) 取用（硬编码会让用户配置失效）")
	}
}

// TestDirectPocSkipsSourceVerdict 直接构建模式必须跳过源码级判定并真调用 POC 链路。
//
// 判据是源码形态：DirectPoc 分支里既要有 verifyFindingWithPoc 调用（确实去构建），
// 又不能出现 buildVerifySourcePrompt（否则等于没跳过，用户白等一次 LLM 判定）。
func TestDirectPocSkipsSourceVerdict(t *testing.T) {
	src := string(readSource(t, "caVerify.go"))
	i := strings.Index(src, "if vt.DirectPoc {")
	if i < 0 {
		t.Fatal("runCaVerify 缺少 DirectPoc 分支——右键「AI构建POC」将退化成普通验证")
	}
	// 分支体取到下一个 "continue" 之后（该分支以 continue 收尾）
	body := src[i:]
	if end := strings.Index(body, "\n\t\t\tcontinue\n\t\t}"); end > 0 {
		body = body[:end]
	} else {
		body = body[:min(len(body), 2000)]
	}
	if !strings.Contains(body, "verifyFindingWithPoc(") {
		t.Error("DirectPoc 分支必须直接调用 verifyFindingWithPoc（构建并发送 POC）")
	}
	if strings.Contains(body, "buildVerifySourcePrompt(") {
		t.Error("DirectPoc 分支不应调用源码级判定（用户要的是直接构建 POC，跳过这步省一次 LLM 调用）")
	}
}

// TestDirectPocDoesNotPreConsumeBudget 直接模式不得预扣一次额度。
//
// 普通路径那次 take() 对应"源码判定"这次真实调用；直接模式跳过了它，
// 预扣等于白烧一次（默认预算 3 次，扣掉后 POC 只剩 1 轮）。
func TestDirectPocDoesNotPreConsumeBudget(t *testing.T) {
	src := string(readSource(t, "caVerify.go"))
	i := strings.Index(src, "if vt.DirectPoc {")
	if i < 0 {
		t.Fatal("找不到 DirectPoc 分支")
	}
	body := src[i:]
	if end := strings.Index(body, "\n\t\t\tcontinue\n\t\t}"); end > 0 {
		body = body[:end]
	}
	if strings.Contains(body, "budget.take()") {
		t.Error("DirectPoc 分支不应预扣 LLM 额度（跳过源码判定就没消耗，预扣会让 POC 少一轮）")
	}
}

// TestDirectPocSuccessBecomesConfirmed POC 验证成功须落成 confirmed，
// 否则控制器不会把该发现推入扫描结果（链路末端静默失败）。
func TestDirectPocSuccessBecomesConfirmed(t *testing.T) {
	src := string(readSource(t, "caVerify.go"))
	i := strings.Index(src, "if vt.DirectPoc {")
	if i < 0 {
		t.Fatal("runCaVerify 缺少 DirectPoc 分支（右键「AI构建POC」会退化成普通验证）")
	}
	body := src[i:]
	if end := strings.Index(body, "\n\t\t\tcontinue\n\t\t}"); end > 0 {
		body = body[:end]
	}
	if !strings.Contains(body, "verdict.PocVerified") || !strings.Contains(body, `verdict.Status = "confirmed"`) {
		t.Error("DirectPoc 模式下 POC 验证成功应置 Status=confirmed（否则不会被推送扫描结果）")
	}
}

// readSource 读取 aiAgent 包内源文件（源码级守卫用）
func readSource(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", name, err)
	}
	return b
}
