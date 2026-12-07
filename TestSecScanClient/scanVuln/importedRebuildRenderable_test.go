package scanVuln

// importedRebuildRenderable_test.go 2026-11-22 联调重建模版的渲染回归测试。
//
// 背景：任务日志出现 33 条「模版片段未求值，已按字面量原样发送」，根因是语料转换把
// nuclei 的 variables 定义丢掉了（{{file_content}}、{{payload}}、{{content}} 等），
// 以及请求体里混入了文章 HTML / 匹配 DSL 残留。本批模版按语料原始报文重建，
// 用本测试锁死"整段字段都能被引擎求值、无未求值告警"的契约。
//
// 断言口径：
//  1. 逐字段（AdditionalParams/Url/Headers/PostData）渲染零诊断（不出现"模版片段未求值"）；
//  2. 变量链可求值：$payload 必须是 $phpcode 的合法 base64（锐捷）、$file_content 必须是纯数字（润乾/NC-Cloud）；
//  3. 匹配规则里的 $var 引用也能渲染（matcher.go:130 用同一引擎渲染规则文本）。

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

func loadImportedTemplate(t *testing.T, ide string) conf.VulnFormYaml {
	t.Helper()
	path := filepath.Join("..", "..", "TestSecController", "poc", "yaml", "imported", ide+".yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("语料不可达（%v），跳过", err)
	}
	var form conf.VulnFormYaml
	if err := yaml.Unmarshal(raw, &form); err != nil {
		t.Fatalf("模版 %s 解析失败: %v", ide, err)
	}
	return form
}

// renderTemplateFields 渲染一个请求步骤的四个字段（ctx 由调用方跨步骤共享，与
// 扫描器执行语义一致：前序步骤定义的 $var 在后续步骤可见），收集诊断
func renderTemplateFields(t *testing.T, te *TemplateEngine, form conf.VulnFormYaml, idx int, ctx *TemplateContext, diags *[]TemplateDiag) {
	t.Helper()
	rc := form.RequestConfigs[idx]
	if err := te.ParseAdditionalParams(rc.AdditionalParams, ctx); err != nil {
		t.Fatalf("模版 %s 第 %d 步 AdditionalParams 求值失败: %v", form.VulnIde, idx, err)
	}
	for name, field := range map[string]string{
		"Url": rc.Url, "Headers": rc.Headers, "PostData": rc.PostData,
	} {
		got, err := te.Render(field, ctx)
		if err != nil {
			t.Fatalf("模版 %s 第 %d 步 %s 渲染失败: %v", form.VulnIde, idx, name, err)
		}
		if strings.Contains(got, "{{") && strings.Contains(got, "}}") {
			// 字面量残留：要么是设计如此（SSTI 载荷），要么是未求值残留。
			// 本批重建模版的所有字段都不允许出现 {{...}} 残留。
			t.Fatalf("模版 %s 第 %d 步 %s 渲染后仍有 {{...}} 残留: %q", form.VulnIde, idx, name, got)
		}
	}
}

// TestImportedRebuildTemplatesRenderable 重建模版整段可求值契约
func TestImportedRebuildTemplatesRenderable(t *testing.T) {
	cases := []struct {
		ide   string
		steps int
	}{
		{ide: "vuln-Tss-2358", steps: 2},
		{ide: "vuln-Tss-4962", steps: 2},
		{ide: "vuln-Tss-5265", steps: 2},
		{ide: "vuln-Tss-20059", steps: 2},
		{ide: "vuln-Tss-3959", steps: 2},
		{ide: "vuln-Tss-5074", steps: 2},
		{ide: "vuln-Tss-6884", steps: 2},
		{ide: "vuln-Tss-13441", steps: 2},
	}
	for _, c := range cases {
		c := c
		t.Run(c.ide, func(t *testing.T) {
			form := loadImportedTemplate(t, c.ide)
			if !form.Enabled {
				t.Fatalf("模版 %s 应为启用状态", c.ide)
			}
			if len(form.RequestConfigs) != c.steps {
				t.Fatalf("模版 %s 应有 %d 步，实际 %d", c.ide, c.steps, len(form.RequestConfigs))
			}
			te := newTemplateEngine()
			var diags []TemplateDiag
			te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
			ctx := newTemplateContext()
			ctx.set("BaseURL", "http://target.example.com")
			ctx.set("Host", "target.example.com:8080")
			ctx.set("Scheme", "http")
			ctx.set("Hostname", "target.example.com:8080")
			for i := 0; i < len(form.RequestConfigs); i++ {
				renderTemplateFields(t, te, form, i, ctx, &diags)
			}
			if len(diags) > 0 {
				t.Fatalf("模版 %s 渲染出现未求值诊断: %+v", c.ide, diags)
			}

			// 匹配规则文本同样经引擎渲染（见 matcher.go 对 rule.Content 的 Render）
			for i := range form.MatchRules {
				if _, err := te.Render(form.MatchRules[i].Content, newTemplateContext()); err != nil {
					t.Fatalf("模版 %s 第 %d 条匹配规则渲染失败: %v", c.ide, i, err)
				}
			}
		})
	}
}

// TestRuijieRebuildPayloadChain 锐捷重建模版的变量链：
// $phpcode（含 $r1 插值）→ $payload=base64($phpcode)，两步用同一组随机值。
func TestRuijieRebuildPayloadChain(t *testing.T) {
	form := loadImportedTemplate(t, "vuln-Tss-13441")
	te := newTemplateEngine()
	var diags []TemplateDiag
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
	ctx := newTemplateContext()
	ctx.set("BaseURL", "http://target.example.com")
	rc := form.RequestConfigs[0]
	if err := te.ParseAdditionalParams(rc.AdditionalParams, ctx); err != nil {
		t.Fatalf("AdditionalParams 求值失败: %v", err)
	}
	if len(diags) > 0 {
		t.Fatalf("变量链求值出现诊断: %+v", diags)
	}
	r1, _ := ctx.get("r1")
	r2, _ := ctx.get("r2")
	payload, _ := ctx.get("payload")
	if len(r1) != 4 || len(r2) != 4 || !isLowerAlpha(r1) || !isLowerAlpha(r2) {
		t.Fatalf("r1/r2 应为 4 位小写字母: %q %q", r1, r2)
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("$payload 不是合法 base64: %v (%q)", err, payload)
	}
	if !strings.Contains(string(decoded), "<?php echo '"+r1+"'") || !strings.Contains(string(decoded), "unlink(__FILE__)") {
		t.Fatalf("解码后的 phpcode 与原义不符: %q (r1=%q)", string(decoded), r1)
	}

	// 第 1 步报文里嵌入的是解码前 payload，第 2 步 URL 用同一个 $r2
	body, err := te.Render(rc.PostData, ctx)
	if err != nil {
		t.Fatalf("PostData 渲染失败: %v", err)
	}
	if !strings.Contains(body, payload) || !strings.Contains(body, r2+".php") {
		t.Fatalf("第 1 步报文应包含 $payload 与 $r2.php: %q", body)
	}
	url2, err := te.Render(form.RequestConfigs[1].Url, ctx)
	if err != nil {
		t.Fatalf("第 2 步 URL 渲染失败: %v", err)
	}
	if url2 != "/guest_auth/"+r2+".php" {
		t.Fatalf("第 2 步 URL 应携带同一个 $r2: %q (r2=%q)", url2, r2)
	}
}

// TestNCUploadRebuildNumericMarker NC-Cloud / 润乾重建模版的 $file_content 必须是纯数字
//（沿袭 nuclei 原版 rand_text_numeric 的语义，正文标记不含换行/引号等易干扰匹配的字符）。
func TestNCUploadRebuildNumericMarker(t *testing.T) {
	for _, ide := range []string{"vuln-Tss-5265", "vuln-Tss-20059"} {
		form := loadImportedTemplate(t, ide)
		te := newTemplateEngine()
		ctx := newTemplateContext()
		if err := te.ParseAdditionalParams(form.RequestConfigs[0].AdditionalParams, ctx); err != nil {
			t.Fatalf("%s AdditionalParams 求值失败: %v", ide, err)
		}
		marker, _ := ctx.get("file_content")
		if marker == "" || !isAllDigits(marker) {
			t.Fatalf("%s 的 $file_content 应为非空纯数字: %q", ide, marker)
		}
	}
}

func isLowerAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return len(s) > 0
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

// TestTargetSideSSTISyntaxSilent 目标侧模板注入语法（联调日志实测 vuln-Tss-2719）：
// {{base64(echo(system("whoami"));)}} —— 外层 base64 已注册、但参数是目标侧代码形态
// （echo/system 嵌套 + 分号尾随），必须按字面量原样发出且**不产生未求值告警**。
// 2026-11-22 首版判定漏掉了"已注册名 + 代码形态参数"的组合（外层名已注册就放行），
// 实测任务日志仍冒出一条 scan.template-01，本测试锁死。
func TestTargetSideSSTISyntaxSilent(t *testing.T) {
	te := newTemplateEngine()
	var diags []TemplateDiag
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
	tpl := `POST /x HTTP/1.1

${{{base64(echo(system("whoami")));}}}`
	got, err := te.Render(tpl, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("目标侧 SSTI 语法不应中断渲染: %v", err)
	}
	if !strings.Contains(got, `{{base64(echo(system("whoami")));}}`) {
		t.Fatalf("SSTI 载荷必须原样保留: %q", got)
	}
	if len(diags) != 0 {
		t.Fatalf("目标侧 SSTI 语法不应报未求值诊断: %+v", diags)
	}

	// 对照组：已注册函数 + 规整模板值参数 → 正常求值（静默规则不得误伤）
	te2 := newTemplateEngine()
	var diags2 []TemplateDiag
	te2.SetDiagnoseHook(func(d TemplateDiag) { diags2 = append(diags2, d) })
	got2, err := te2.Render(`v={{base64_decode("aGVsbG8=")}}`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("正常调用式渲染失败: %v", err)
	}
	if got2 != "v=hello" {
		t.Fatalf("base64_decode 引号字面量应解码: %q", got2)
	}
	if len(diags2) != 0 {
		t.Fatalf("正常调用不应报诊断: %+v", diags2)
	}
}
