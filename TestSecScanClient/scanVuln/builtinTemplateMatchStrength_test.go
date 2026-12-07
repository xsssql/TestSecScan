package scanVuln

// builtinTemplateMatchStrength_test.go —— 内置模版"判据强度"护栏（2026-10-15 新增）
//
// 背景（用户报障）：任务 t-fb448e81 的 40 条漏洞里大量是误报，逐条追下去发现**两类模版缺陷**，
// 它们都不是引擎 bug，而是模版判据本身不成立：
//
//	① 只要状态码就报：MatchRules 只有一条 `status == 200`（或把 status 规则用 Logic: or 串进链里），
//	   于是**任何返回 200 的页面都算命中**。实测被点名的 4 份：
//	     · imported/vuln-Tss-1471、vuln-Tss-2099（Nacos-Sync）——`/#/serviceSync` 是前端 hash 路由，
//	       真实请求打到站点首页 `/`，200 ⇒ 任意站点首页被判成"未授权访问后台"；
//	     · common/vuln-go-1108（Consul）、vuln-go-1111（RocketMQ）——`Url: /` + `contains($v, )`
//	       （**空关键字，恒为真**），首页只要能被解析出该 JSON 键就命中；
//	     · imported/vuln-cve-2026-44576-3/-4 —— 上游 nuclei 是 `matchers-condition: or` + 每组
//	       `condition: and`，导入时被压成一条**全 or** 的链，status==200 单独即可成立。
//	② 空关键字：`contains($v, )` / `Content: ''`（文本规则空串，恒真）。
//
// 本护栏把这两类钉死在**构建期**：全库 3800 份模版里，只允许"状态码 AND 响应特征"的判据形态
// （差分状态码链如 `status@1==400 AND status@0!=400` 属合法差分，不在拦截之列）。
//
// ⚠️ 与 TestBuiltinTemplateRegexRulesCompile 同源：模版文件在**本包目录之外**，Go 测试缓存不跟踪
// 它们的变化，改模版后请用 `-count=1` 强制重跑。

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

// weakMatchDebt 判据强度欠债登记表（**当前为空**：本轮把扫出来的弱判据全部改掉了）。
//
// 登记口径：确实**无法**用"状态码 + 响应特征"表达、且已知风险的模版。加一条必须写清：
// 为什么弱、什么时候能还（取证计划）。护栏宁可让人显式登记，也不允许悄悄放过。
// 键 = `<模版相对路径>:<原因分类>`。
var weakMatchDebt = map[string]string{}

// isStatusRule 是否状态码规则。
func isStatusRule(r conf.MatchRule) bool {
	return strings.EqualFold(strings.TrimSpace(r.MatchType), "status")
}

// statusRuleIs2xx 状态码规则是否在判 2xx（"任何页面都返回 200"这一类误报的判据源头）。
func statusRuleIs2xx(r conf.MatchRule) bool {
	code, err := strconv.Atoi(strings.TrimSpace(r.Content))
	if err != nil {
		return false
	}
	return code >= 200 && code < 300
}

// statusOnlySatisfiable 在"只有 status 规则可能成立（其余规则一律按不成立算）"的假设下，
// 按引擎的左折叠语义（`((r0 OP r1) OP r2) …`，第一条的 Logic 无效、其余默认 and）评估整条链。
//
// 返回 true = **仅凭状态码**就能让这份 POC 命中 —— 这正是"只要 200 就报"的判据形态，
// 也是本轮用户报障里误报的成因（任何站点首页/404 页都能满足）。
func statusOnlySatisfiable(rules []conf.MatchRule) bool {
	result := false
	for i, r := range rules {
		v := isStatusRule(r)
		if i == 0 {
			result = v
			continue
		}
		if strings.ToLower(strings.TrimSpace(r.Logic)) == "or" {
			result = result || v
		} else {
			result = result && v
		}
	}
	return result
}

// hasStatusDifferential 是否差分状态码判据（**合法**，不拦）。
//
// 两类都算差分：
//   - 取反：`Condition: not_equals`（如 GPON 的 `status@1==200 AND status@0!=200`）；
//   - 多包对照：两条及以上 status 规则指向**不同响应包**（如 Spring4Shell 的
//     `status@1==400 AND status@0!=400`；FineReport 的"两条路径各自 status+特征 AND 后取 or"）。
//
// 为什么合法：差分要求的不是"某个状态码出现"，而是"两处响应必须表现出差异"——
// 随机页面很难同时满足，故这类判据的误报率与"状态码 AND 内容特征"同级。
func hasStatusDifferential(rules []conf.MatchRule) bool {
	idxs := map[int]bool{}
	n := 0
	for _, r := range rules {
		if !isStatusRule(r) {
			continue
		}
		n++
		if c := strings.ToLower(strings.TrimSpace(r.Condition)); c != "" && c != "equals" {
			return true
		}
		idxs[r.ResponseIndex] = true
	}
	return n >= 2 && len(idxs) >= 2
}

// statusRuleSummary 把状态码规则摘要成一行，便于失败信息里一眼看出是哪一份判据。
func statusRuleSummary(rules []conf.MatchRule) string {
	var parts []string
	for i, r := range rules {
		if !isStatusRule(r) {
			continue
		}
		cond := strings.TrimSpace(r.Condition)
		if cond == "" {
			cond = "equals"
		}
		logic := strings.TrimSpace(r.Logic)
		if logic == "" {
			logic = "and"
		}
		parts = append(parts, fmt.Sprintf("rule%d:status@%d %s %q logic=%s", i+1, r.ResponseIndex, cond, r.Content, logic))
	}
	return strings.Join(parts, ", ")
}

// TestBuiltinTemplateNoStatusOnlyDetection 禁止"只凭状态码即可命中"的判据。
//
// 判否条件（任一成立即失败）：
//  1. 整个 MatchRules 只有一条 status 规则（无论 200 还是 405——"只看状态码"这一形态本身要拦住）；
//  2. 存在一条判 2xx 的 status 规则，用 `Logic: or` 与前面的结果取或（= 任何 2xx 页面都命中）；
//  3. 首条就是 2xx 的 status 规则、且后续规则全部用 `or` 串联（= 首条单独成立即命中）。
//
// 不去管的情形（**刻意**）：
//   - 差分状态码链（如 Spring4Shell 的 `status@1==400 AND status@0!=400`、GPON 的
//     `status@1==200 AND status@0!=200`）：两处响应必须"一个是一个不是"，属合法差分判据；
//   - 带 SpecialRules 的特权模版（`vuln-000007` 敏感信息、`vuln-svc-*` 协议级未授权、
//     `vuln-000016/000017` 目录扫描/文件读取等）：判据由内部控制器的专用检测器实现，
//     YAML 里的 MatchRules 只是"壳"（空 Content 是约定，不是缺陷）。
func TestBuiltinTemplateNoStatusOnlyDetection(t *testing.T) {
	checked := 0
	var failures []string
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
		rules := form.MatchRules
		if len(rules) == 0 {
			continue
		}
		// 特权模版（判据在专用检测器里）不参与本护栏
		hasSpecial := false
		for _, r := range rules {
			if len(r.SpecialRules) > 0 {
				hasSpecial = true
				break
			}
		}
		if hasSpecial {
			continue
		}
		checked++

		// 条件 1：单条 status 规则
		if len(rules) == 1 && isStatusRule(rules[0]) {
			if _, ok := weakMatchDebt[rel+":status-only"]; !ok {
				failures = append(failures, fmt.Sprintf("%s: 全部判据只有一条 status 规则（Content=%q）——"+
					"任何返回该状态码的页面都会命中，必须叠加响应特征（关键字/响应头/JSON 字段）",
					rel, rules[0].Content))
			}
			continue
		}
		// 条件 2：整链在"只有 status 规则可能成立"的假设下仍能判真 ⇒ 仅凭状态码即可命中。
		// 差分状态码链（`status@1==400 AND status@0!=400` 这类：两处响应必须"一个是一个不是"）
		// 属合法差分判据，不在此列——见 hasStatusDifferential 的说明。
		if statusOnlySatisfiable(rules) && !hasStatusDifferential(rules) {
			if _, ok := weakMatchDebt[rel+":status-only-chain"]; !ok {
				failures = append(failures, fmt.Sprintf("%s: 规则链仅凭状态码即可判真（%s）——"+
					"必须叠加响应特征（关键字/响应头/JSON 字段）", rel, statusRuleSummary(rules)))
			}
		}
	}
	if checked == 0 {
		t.Fatal("没有校验到任何非特权模版——目录结构变化后本测试会静默空跑，故显式失败")
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		t.Errorf("以下内置模版的判据可被「状态码」单独满足（误报源头，必须改成 状态码 AND 响应特征）:\n%s",
			strings.Join(failures, "\n"))
	}
	t.Logf("内置模版判据强度校验通过：%d 份非特权模版，无「仅凭状态码即可命中」的判据", checked)
}

// emptyNeedleRegex 抓出"第二个参数为空"的判据调用：contains($v, ) / hasSubstr(a, ) / match(x, ) 等。
//
// 为什么要单独拦：`contains($v, )` 的关键字是**空串**，而"任何字符串都包含空串" ⇒ **恒为真**。
// 实测（2026-10-15）common/vuln-go-1108（Consul）与 vuln-go-1111（RocketMQ）就是这么写的，
// 于是目标首页只要能被 `jsonGet` 解析出对应键（甚至返回空串）都命中 —— 用户任务里的
// "Consul API 未授权 / RocketMQ 控制台未授权"两条误报即由此而来。空 match 的正确语义是
// "该字段存在即判定"（`isNotEmpty($v)`），生成器已同步修掉（见 poc/cn/gen_yaml_poc.py 的 p2()）。
var emptyNeedleRegex = regexp.MustCompile(`(?i)\b(contains|hasSubstr|match|matchRegex|equals)\([^()]*,\s*\)`)

// TestBuiltinTemplateNoEmptyMatchKeyword 禁止空关键字判据。
//
// 覆盖两类：
//  1. text/regex/hex 规则的 Content 为空（等价于"恒为真"）——特权模版（SpecialRules）除外；
//  2. expr 规则（Content/AdditionalParams）里出现 `contains(x, )` 这类**空关键字**调用。
func TestBuiltinTemplateNoEmptyMatchKeyword(t *testing.T) {
	checked := 0
	var failures []string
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
		for i, r := range form.MatchRules {
			if len(r.SpecialRules) > 0 {
				continue // 特权模版的空 Content 是约定（判据在专用检测器里）
			}
			mt := strings.ToLower(strings.TrimSpace(r.MatchType))
			checked++
			switch mt {
			case "text", "regex", "hex":
				if strings.TrimSpace(r.Content) == "" {
					if _, ok := weakMatchDebt[rel+":empty-content"]; !ok {
						failures = append(failures, fmt.Sprintf("%s rule%d: MatchType=%s 的 Content 为空串（恒为真）",
							rel, i+1, mt))
					}
				}
			case "expr":
				blob := r.Content + "\n" + r.AdditionalParams
				if m := emptyNeedleRegex.FindString(blob); m != "" {
					if _, ok := weakMatchDebt[rel+":empty-needle"]; !ok {
						failures = append(failures, fmt.Sprintf("%s rule%d: 判据里出现空关键字调用 [%s]（恒为真）——"+
							"字段存在即判定请用 isNotEmpty()", rel, i+1, strings.TrimSpace(m)))
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("没有校验到任何匹配规则——目录结构变化后本测试会静默空跑，故显式失败")
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		t.Errorf("以下内置模版存在空关键字判据（恒为真 ⇒ 必然误报）:\n%s", strings.Join(failures, "\n"))
	}
	t.Logf("内置模版空关键字校验通过：%d 条规则", checked)
}
