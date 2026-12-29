package scanVuln

// builtinTemplateNoUnevaluated_test.go —— 内置模版库"零未求值占位符"护栏（2026-12-26）
//
// 背景：用户实机扫描（任务 t-f69a7bad）的任务日志里刷出 618 条
// 「模版片段未求值，已按字面量原样发送: {{username}}（原因: 未知的模版函数: username）」。
// 根因是 nuclei/第三方语料转写时没把 payloads/variables 物化——{{username}}、{{filename}}、
// {{token}} 这类**变量占位符**既不是引擎函数、也没在 AdditionalParams 里定义过。
// 运行期口径（template.go render 第三步）对这种写法是"按字面量原样发出 + 一条告警"，
// 请求不炸，但该 POC 永远打不中（发出去的就是字面量 {{username}}），且日志被刷屏。
//
// 为什么单独一条护栏：既有的 TestBuiltinCveTemplatesRenderable 只断言"渲染不报错"，
// TestBuiltinCveTemplatesUseKnownFuncs 又把这批占位符按名字登记在 knownUnknownVarNames 放行——
// 两条护栏都看不见"片段被原样发出"这件事。本用例直接挂 SetDiagnoseHook 收诊断，
// 任何一条"模版片段未求值"都算失败。
//
// 口径与运行期一致（否则会误报）：
//   - 同一模版的全部步骤**共享**一个上下文与一个引擎（Scanner.Run 每趟只建一个 ctx，
//     前面步骤 AdditionalParams 定义的变量后面步骤照用）；
//   - 匹配规则沿用步骤变量（Scanner.passVars），所以规则只挂诊断、不重新定义；
//   - Enabled: false 的模版不参与扫描，跳过；
//   - payload 走 RenderPayload（载荷里的 {{7*7}} 是数据，本就不通报）。
//
// 排障：设环境变量 TSS_DIAG_OUT=<文件路径> 可把全部诊断按「模版\t位置\t片段\t原因」落盘。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

func TestBuiltinTemplatesNoUnevaluated(t *testing.T) {
	var lines []string
	checked, skipped := 0, 0
	te := newTemplateEngine()

	for _, path := range builtinYamlPocFiles(t) {
		rel, _ := filepath.Rel(builtinYamlPocRoot, path)
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取模版 %s 失败: %v", rel, err)
		}
		var form conf.VulnFormYaml
		if err := yaml.Unmarshal(raw, &form); err != nil {
			t.Fatalf("模版 %s 解析失败: %v", rel, err)
		}
		if !form.Enabled {
			skipped++
			continue
		}

		ctx := fakeTemplateContext()
		seen := map[string]bool{}
		report := func(where string) {
			te.SetDiagnoseHook(func(d TemplateDiag) {
				key := where + "\t" + d.Tag
				if seen[key] {
					return
				}
				seen[key] = true
				lines = append(lines, fmt.Sprintf("%s\t%s\t%s\t%s", rel, where, d.Tag, d.Reason))
			})
		}

		for i := range form.RequestConfigs {
			rc := &form.RequestConfigs[i]
			where := fmt.Sprintf("step%d", i+1)
			report(where)
			if err := te.ParseAdditionalParams(rc.AdditionalParams, ctx); err != nil {
				lines = append(lines, fmt.Sprintf("%s\t%s.AdditionalParams\t-\t%s", rel, where, err.Error()))
			}
			if v := strings.TrimSpace(rc.PayloadVar); v != "" && len(rc.Payloads) > 0 {
				ctx.set(v, rc.Payloads[0])
			}
			for field, val := range map[string]string{"Url": rc.Url, "Headers": rc.Headers, "PostData": rc.PostData, "ExecuteCondition": rc.ExecuteCondition} {
				if _, err := te.Render(val, ctx); err != nil {
					lines = append(lines, fmt.Sprintf("%s\t%s.%s\t-\t%s", rel, where, field, err.Error()))
				}
			}
			for _, p := range rc.Payloads {
				if _, err := te.RenderPayload(p, ctx); err != nil {
					lines = append(lines, fmt.Sprintf("%s\t%s.Payloads\t-\t%s", rel, where, err.Error()))
				}
			}
		}
		for i := range form.MatchRules {
			mr := &form.MatchRules[i]
			where := fmt.Sprintf("rule%d", i+1)
			report(where)
			if err := te.ParseAdditionalParams(mr.AdditionalParams, ctx); err != nil {
				// 假上下文相关（解码真实响应等）的已知失败由 TestBuiltinCveTemplatesRenderable 登记在
				// knownRenderFailures，此处不重复报
				if _, known := knownRenderFailures[fmt.Sprintf("%s %s.AdditionalParams", rel, where)]; !known {
					lines = append(lines, fmt.Sprintf("%s\t%s.AdditionalParams\t-\t%s", rel, where, err.Error()))
				}
			}
			if _, err := te.Render(mr.Content, ctx); err != nil {
				lines = append(lines, fmt.Sprintf("%s\t%s.Content\t-\t%s", rel, where, err.Error()))
			}
		}
		checked++
	}

	sort.Strings(lines)
	if out := os.Getenv("TSS_DIAG_OUT"); out != "" {
		if err := os.WriteFile(out, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			t.Fatalf("写诊断文件失败: %v", err)
		}
	}
	if checked == 0 {
		t.Fatal("没有校验到任何启用的内置模版——目录结构变化后本测试会静默空跑")
	}
	if len(lines) > 0 {
		t.Errorf("以下内置模版片段未能求值（扫描时按字面量原样发出，该 POC 必然不命中，并会刷 scan.template-01 告警）共 %d 处:\n%s",
			len(lines), strings.Join(lines, "\n"))
	}
	t.Logf("内置模版未求值护栏通过：%d 条启用模版零诊断（跳过 %d 条停用模版）", checked, skipped)
}
