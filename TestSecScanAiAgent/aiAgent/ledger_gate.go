package aiAgent

import (
	"regexp"
	"strings"
)

// ============================================================================
// ledger_gate —— 穷尽声明门禁（2026-12-19 新增，借鉴 ARTEX discovery_gate）
// ============================================================================
// "路由空间已穷尽 / 所有接口都试过了"这类结论最容易被随口说出，而它一旦成立就意味着
// 这个方向不再被测试。ARTEX 的做法：声称穷尽必须附 DiscoveryArtifact（发现清单），
// 缺哪项就拒绝并点名。这里同构实现——五项检查至少满足三项才允许以 exhausted 关闭假设。
// ============================================================================

// discoveryCheckCount 发现清单检查项总数
const discoveryCheckCount = 5

// minDiscoveryWordlistEntries 字典运行的最小条目数（少于它不算"跑过字典"）
const minDiscoveryWordlistEntries = 50

// discoveryArtifact 发现清单：声称"某 surface 已穷尽"时必须给出的凭据
type discoveryArtifact struct {
	Wordlist         string `json:"wordlist,omitempty"`           // 字典/来源名
	EntriesTested    int    `json:"entries_tested,omitempty"`     // 实测条目数
	Discovered       int    `json:"discovered,omitempty"`         // 命中数
	NestedPaths      int    `json:"nested_paths,omitempty"`       // 嵌套路径探查数
	ParamsTested     int    `json:"params_tested,omitempty"`      // 参数测试数
	MethodMatrix     bool   `json:"method_matrix,omitempty"`      // 是否做过方法矩阵
	StaticDocsReview bool   `json:"static_docs_review,omitempty"` // 是否审阅过 JS/静态文档/swagger
	Surface          string `json:"surface,omitempty"`
	HypothesisID     string `json:"hypothesis_id,omitempty"`
}

// MissingChecks 返回未满足的检查项名（五项里至少三项满足才算完整）
func (d *discoveryArtifact) MissingChecks() []string {
	if d == nil {
		return []string{"wordlist_run", "nested_paths", "parameters_tested", "method_matrix", "static_docs_js_reviewed"}
	}
	var miss []string
	if !(d.Wordlist != "" && d.EntriesTested >= minDiscoveryWordlistEntries) {
		miss = append(miss, "wordlist_run")
	}
	if d.NestedPaths <= 0 {
		miss = append(miss, "nested_paths")
	}
	if d.ParamsTested <= 0 {
		miss = append(miss, "parameters_tested")
	}
	if !d.MethodMatrix {
		miss = append(miss, "method_matrix")
	}
	if !d.StaticDocsReview {
		miss = append(miss, "static_docs_js_reviewed")
	}
	return miss
}

// exhaustionClaimRe 穷尽类措辞（中英）。只在台账写入路径上匹配，
// 提示词里由系统自己写的"不要声称穷尽"不经过这里，不会误伤。
var exhaustionClaimRe = regexp.MustCompile(
	`(?i)(路由空间已穷尽|没有更多(接口|路由|路径|可测)|所有?(接口|路由|路径|参数)(都|均|全部)(试|测|验证)过|` +
		`全部(接口|路径)已(测|排查)|已穷尽|route space exhausted|no more (routes|endpoints|paths)|` +
		`all (endpoints|routes|paths|parameters) (have been )?tested|nothing (left|more) to test)`)

// exhaustionClaim 文本里是否出现穷尽类声明
func exhaustionClaim(text string) bool {
	return exhaustionClaimRe.MatchString(text)
}

// gateExhaustionClaim 在台账写入（事实/覆盖）时拦截"无凭据的穷尽声明"。
// 返回空串表示放行。
func gateExhaustionClaim(text string) string {
	t := strings.TrimSpace(text)
	if t == "" || !exhaustionClaim(t) {
		return ""
	}
	return "你在表述里声称「已穷尽/全部试过」，但没有附发现清单。若确实做完了系统枚举，请先用 ledger 的 action=exhausted 登记发现清单" +
		"（wordlist 且 entries_tested≥50、nested_paths、params_tested、method_matrix、static_review，五项至少三项），再引用它；" +
		"否则请把结论改成实际观察到的事实（例如「对 id 参数试了 5 个 payload 均被过滤」），并写明没测的范围（scope.untested）。"
}

// artifactFromArgs 从工具参数解析发现清单（缺省零值）
func artifactFromArgs(args map[string]any) *discoveryArtifact {
	raw, ok := args["artifact"]
	if !ok || raw == nil {
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	return &discoveryArtifact{
		Wordlist:         strings.TrimSpace(argsGetString(m, "wordlist")),
		EntriesTested:    argsGetInt(m, "entries_tested", 0),
		Discovered:       argsGetInt(m, "discovered", 0),
		NestedPaths:      argsGetInt(m, "nested_paths", 0),
		ParamsTested:     argsGetInt(m, "params_tested", 0),
		MethodMatrix:     argsGetBool(m, "method_matrix", false),
		StaticDocsReview: argsGetBool(m, "static_review", false) || argsGetBool(m, "static_docs_reviewed", false),
	}
}
