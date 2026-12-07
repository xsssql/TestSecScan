package aiAgent

// ============================================================================
// tool_builtin_test.go —— 扫描节点内置检测工具的契约（2026-09-17）
// ============================================================================
// 用户诉求：AI 遇到注入/XSS/DNSLog/目录扫描类漏洞时**优先调扫描节点的内置检测器**，
// 并在调用前被告知"内置了哪些 payload"，由 AI 决定是否追加 payload 再扫。
//
// 本文件盯住三件静默失效：
//  1. 工具没注册 / 描述没讲清三步流程 → 模型不知道有这条更快的路（功能等于没做）；
//  2. 被技能白名单裁掉 → 模型在工具表里根本看不到（本项目已踩过 report_vuln/crawl_site 的坑）；
//  3. 参数校验放过必填项 → 生成一个必然失败的请求，白烧一轮额度。
// ============================================================================

import (
	"context"
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestBuiltinToolsRegistered 两个工具必须注册且描述把流程讲全
func TestBuiltinToolsRegistered(t *testing.T) {
	names := map[string]*Tool{}
	for _, tl := range buildToolRegistry() {
		names[tl.Name] = tl
	}
	for _, want := range []string{"builtin_payloads", "builtin_detect"} {
		tl, ok := names[want]
		if !ok {
			t.Fatalf("工具 %s 未注册 —— 模型看不到扫描节点的内置检测能力", want)
		}
		if tl.Execute == nil || strings.TrimSpace(tl.Description) == "" {
			t.Errorf("%s 缺少 Execute/Description", want)
		}
		if tl.Perm != PermSafe {
			t.Errorf("%s 应为 PermSafe（只读探测），实际 %v", want, tl.Perm)
		}
	}
	// 顺序：清单在前、检测在后（模型按工具顺序理解流程）
	order := []string{}
	for _, tl := range buildToolRegistry() {
		order = append(order, tl.Name)
	}
	idxList, idxDetect := indexOfStr(order, "builtin_payloads"), indexOfStr(order, "builtin_detect")
	if idxList < 0 || idxDetect < 0 || idxList > idxDetect {
		t.Errorf("工具顺序应为 builtin_payloads 在 builtin_detect 之前：%d / %d", idxList, idxDetect)
	}

	// 描述必须覆盖"三步流程 + 未命中的解释 + 追加 payload"，否则模型只会用一次就丢
	detect := names["builtin_detect"].Description
	for _, kw := range []string{"builtin_payloads", "extra_payloads", "raw_request", "found=false", "scan_seed", "http_request", "report_vuln"} {
		if !strings.Contains(detect, kw) {
			t.Errorf("builtin_detect 描述缺少关键词 %q —— 模型不会知道该怎么做", kw)
		}
	}
	list := names["builtin_payloads"].Description
	for _, kw := range []string{"dynamic_note", "局限", "extra_payloads"} {
		if !strings.Contains(list, kw) {
			t.Errorf("builtin_payloads 描述缺少关键词 %q", kw)
		}
	}
	// 类型 key 必须在描述里列全（模型据此选类型）
	// dir_scan = 目录扫描探测（vuln-000016）；file_read = 任意文件读取（vuln-000017）：路径清单在模板专项规则里，AI 可临时增删
	for _, key := range []string{"sqli_error", "sqli_bool", "sqli_union", "sqli_time", "xss_reflected", "xss_stored", "xss_dom", "dnslog", "dir_browse", "dir_scan", "file_read"} {
		if !strings.Contains(detect, key) {
			t.Errorf("builtin_detect 描述未列出类型 %s", key)
		}
	}
}

// TestBuiltinToolsSurviveWhitelist 白名单不含这两个工具时也必须保留
//
// 与 report_vuln / crawl_site 同理：内置技能库早于本工具存在、不含其名称，
// 不强制保留就会被 `filterToolsByWhitelist` 裁掉（现象是"功能实现了但模型用不上"）。
func TestBuiltinToolsSurviveWhitelist(t *testing.T) {
	all := buildToolRegistry()
	// 用一个"很窄"的白名单模拟老技能（只绑了 http_request）
	filtered := filterToolsByWhitelist(all, []string{"http_request"})
	got := map[string]bool{}
	for _, tl := range filtered {
		got[tl.Name] = true
	}
	for _, want := range []string{"builtin_payloads", "builtin_detect", "finish", "report_vuln"} {
		if !got[want] {
			t.Errorf("白名单过滤后丢失 %s —— 模型看不到该工具（强制保留清单漏了它）", want)
		}
	}
}

// TestBuiltinDetectArgValidation 必填项在**发出请求前**就被拦下（不白烧一轮额度）
func TestBuiltinDetectArgValidation(t *testing.T) {
	s := &Session{}
	// ① 缺 vuln_type
	res := executeBuiltinDetect(context.Background(), map[string]any{"url": "http://t/"}, s)
	if res.Success || !strings.Contains(res.Output, "vuln_type") {
		t.Errorf("缺 vuln_type 应立即失败并指名参数，实际：%+v", res)
	}
	// ② 缺目标（raw_request 与 url 都没给）
	res = executeBuiltinDetect(context.Background(), map[string]any{"vuln_type": "sqli_error"}, s)
	if res.Success || !strings.Contains(res.Output, "raw_request") {
		t.Errorf("缺目标应立即失败并说明用哪个参数，实际：%+v", res)
	}
	// ③ 参数齐全但 TCP 通道未初始化 → 失败信息必须可读（不能 panic）
	res = executeBuiltinDetect(context.Background(), map[string]any{
		"vuln_type": "sqli_error", "url": "http://t/",
	}, s)
	if res.Success {
		t.Error("未初始化 TCP 通道时不应报成功")
	}
	if !strings.Contains(res.Output, "内置检测失败") {
		t.Errorf("失败文案应说明是「内置检测失败」：%+v", res)
	}
}

// TestBuiltinWaitSecCapped 等待秒数必须被收敛到上限（防模型填一个天文数字把会话挂死）
func TestBuiltinWaitSecCapped(t *testing.T) {
	src := readAgentSource(t, "tool_builtin.go")
	if !strings.Contains(src, "if waitSec > builtinMaxWaitSec {") {
		t.Error("wait_seconds 没有上限收敛 —— 模型可以传 99999 把会话挂死")
	}
	if builtinMaxWaitSec != 300 || builtinDefaultWaitSec != 90 {
		t.Errorf("等待口径应与控制器一致（默认 90 / 上限 300），实际 %d / %d", builtinDefaultWaitSec, builtinMaxWaitSec)
	}
	// AI 侧等待必须比控制器等待更长（否则模型先超时，丢掉控制器给出的可读原因）
	if !strings.Contains(src, "time.Duration(waitSec+20)*time.Second") {
		t.Error("AI 侧等待未在控制器等待之上留出余量（会先超时、丢掉控制器说明）")
	}
}

// TestBuiltinToolHasNoProxyParam 工具 schema 不能有 proxy 参数
//
// 用户硬性要求：代理只能来自任务的「安全测试代理设置」。schema 里一旦有 proxy，
// 模型就会尝试用它（改错代理 = 请求打不到目标，甚至绕过代理直连）。
func TestBuiltinToolHasNoProxyParam(t *testing.T) {
	src := readAgentSource(t, "tool_builtin.go")
	if strings.Contains(src, `"proxy"`) {
		t.Error("工具参数里出现了 proxy —— 代理必须由任务配置决定，不允许模型指定")
	}
	// 描述里要明确告知"自动走任务代理"，避免模型自己想办法配代理
	if !strings.Contains(src, "安全测试代理") {
		t.Error("工具描述未说明请求会走任务的安全测试代理设置")
	}
}

// TestRenderBuiltinDetect 结果渲染：命中/未命中的下一步指引必须不同
func TestRenderBuiltinDetect(t *testing.T) {
	hit := renderBuiltinDetect(map[string]any{
		"VulnType": "sqli_error", "Name": "SQL 注入（报错型）",
		"Found": true, "Rank": "high", "HttpCount": float64(12),
		"ParamHosts":   []any{"query", "json"},
		"PayloadsUsed": []any{"'", "\""},
		"Evidence":     "命中请求：GET /a?id=' ...",
		"proxyUsed":    true,
	})
	for _, kw := range []string{"命中", "high", "12", "http_request", "report_vuln"} {
		if !strings.Contains(hit, kw) {
			t.Errorf("命中渲染缺少 %q：\n%s", kw, hit)
		}
	}
	miss := renderBuiltinDetect(map[string]any{
		"VulnType": "sqli_error", "Name": "SQL 注入（报错型）", "Found": false, "proxyUsed": false,
	})
	for _, kw := range []string{"未命中", "不等于", "局限", "scan_seed", "未配置安全测试代理"} {
		if !strings.Contains(miss, kw) {
			t.Errorf("未命中渲染缺少 %q：\n%s", kw, miss)
		}
	}
	// 部分失败（有 Error 但未命中）要如实说没跑完，而不是"未命中"
	partial := renderBuiltinDetect(map[string]any{"Found": false, "Error": "扫描执行出错: timeout"})
	if !strings.Contains(partial, "未完成") {
		t.Errorf("有错误且未命中时说成「未完成」更准确：\n%s", partial)
	}
}

// TestRenderBuiltinPayloads 清单渲染：类型/位置/payload/动态说明/局限都要出现
func TestRenderBuiltinPayloads(t *testing.T) {
	out := renderBuiltinPayloads(map[string]any{
		"Types": []any{
			map[string]any{
				"Key": "sqli_error", "Name": "SQL 注入（报错型）", "VulnIde": "vuln-000009",
				"ParamHosts":  []any{"query", "form", "json", "formjson"},
				"Payloads":    []any{"'", "\"", "' OR '1'='1"},
				"DynamicNote": "无（全部为固定 payload 清单）",
				"Description": "报错特征匹配判定。局限：不报错的目标不命中。",
			},
		},
	})
	for _, kw := range []string{"sqli_error", "vuln-000009", "query/form/json/formjson", "' OR '1'='1", "局限", "extra_payloads"} {
		if !strings.Contains(out, kw) {
			t.Errorf("清单渲染缺少 %q：\n%s", kw, out)
		}
	}
	// 空清单要给出可读说明（不是空白，否则模型以为工具没返回）
	if !strings.Contains(renderBuiltinPayloads(map[string]any{}), "为空") {
		t.Error("空清单应有明确说明")
	}
}

// TestBuiltinQueryConstantsMirror 查询类型常量两端一致
func TestBuiltinQueryConstantsMirror(t *testing.T) {
	if conf.AiSysQryBuiltinPayloads != "builtin_payloads" || conf.AiSysQryBuiltinDetect != "builtin_detect" {
		t.Fatalf("AiAgent 侧常量取值变了：%q / %q", conf.AiSysQryBuiltinPayloads, conf.AiSysQryBuiltinDetect)
	}
	b, err := os.ReadFile("../../TestSecController/config/AiAgent.go")
	if err != nil {
		t.Skipf("控制器源码不可读，跳过：%v", err)
	}
	// 逐行找常量声明所在行并比对取值（gofmt 会在 = 前补空格，故用"行内含名称与取值"判定）
	for _, c := range []struct{ name, val string }{
		{"AiSysQryBuiltinPayloads", "builtin_payloads"},
		{"AiSysQryBuiltinDetect", "builtin_detect"},
	} {
		if !constDeclaresVal(string(b), c.name, c.val) {
			t.Errorf("控制器缺常量 %s = %q —— 查询类型对不上，AI 调用会被拒", c.name, c.val)
		}
	}
}

// constDeclaresVal 源码里是否有一行同时含常量名与其取值
func constDeclaresVal(src, name, val string) bool {
	for _, line := range strings.Split(src, "\n") {
		if strings.Contains(line, name) && strings.Contains(line, `"`+val+`"`) {
			return true
		}
	}
	return false
}

// TestSystemSendQueryTimeoutWired 长等待入口必须真的被用上（默认 30s 会先超时）
func TestSystemSendQueryTimeoutWired(t *testing.T) {
	sys := readAgentSource(t, "SystemClient.go")
	if !strings.Contains(sys, "func systemSendQueryTimeout(") {
		t.Fatal("缺少可指定等待时长的 systemSendQueryTimeout")
	}
	if !strings.Contains(sys, "oobSendRequestTimeout(") {
		t.Error("systemSendQueryTimeout 未走可指定超时的发送入口")
	}
	// 旧的 systemSendQuery 必须委托给它（两条路径行为一致）
	if !strings.Contains(sys, "return systemSendQueryTimeout(queryType, params, 0)") {
		t.Error("systemSendQuery 未委托给新入口，两条路径会分叉")
	}
	tool := readAgentSource(t, "tool_builtin.go")
	if !strings.Contains(tool, "systemSendQueryLong(") {
		t.Error("内置检测工具未使用长等待入口 —— 默认 30s 会让模型误判检测失败")
	}
}

// ── 本文件内小助手 ─────────────────────────────────────────────────────────

func readAgentSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("读取 %s: %v", name, err)
	}
	return string(b)
}

func indexOfStr(list []string, want string) int {
	for i, s := range list {
		if s == want {
			return i
		}
	}
	return -1
}
