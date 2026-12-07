package webfingerprint

import (
	"fmt"
	"sort"
	"strings"
)

// Decide 判断一条 POC 是否适用于站点画像。
//
// 判定顺序（与设计方案一致）：
//  1. 未标注（Lang/Tech 都空）→ RunUntagged；
//  2. 显式 Lang=all 且无 Tech 约束 → Run；
//  3. Tech 按 app/server 两类分别判断（同类 OR、跨类 AND）：
//     - 已确认且命中 → 记录命中；
//     - 已确认但不命中 → Skip（保守策略）；
//     - 该类别未知 → 留给语言回退；
//  4. 语言：POC 声明语言 ∪ Tech 隐含语言；已确认且不命中 → Skip；
//  5. 其余（未知/无法判断）→ Run，避免漏扫。
func Decide(vocab *Vocab, tags Tags, p *Profile, policy Policy) Decision {
	if vocab == nil {
		vocab = MustVocab()
	}
	tags = tags.Normalize()

	if tags.IsUntagged() {
		return Decision{Verdict: VerdictRunUntagged, Reason: "untagged"}
	}
	if p == nil {
		return run("no-profile")
	}
	if tags.LangAll() && len(tags.Tech) == 0 {
		return run("universal")
	}

	appWant := vocab.TechByCategory(tags.Tech, "app")
	serverWant := vocab.TechByCategory(tags.Tech, "server")
	appConfirmed := p.ConfirmedApps()
	serverConfirmed := p.ConfirmedServers()

	appUnknown := len(appWant) > 0 && len(appConfirmed) == 0
	serverUnknown := len(serverWant) > 0 && len(serverConfirmed) == 0
	appMatched := len(appWant) > 0 && intersects(appWant, appConfirmed)
	serverMatched := len(serverWant) > 0 && intersects(serverWant, serverConfirmed)

	// 跨类别是 AND：任一类已确认但不匹配，直接跳过。
	// 例外：POC 针对的是已确认技术的子技术（如站点确认 WordPress，POC 针对 WooCommerce 插件），
	// 子技术是否安装未知，不能判为不匹配，否则会漏扫插件漏洞。
	if len(appWant) > 0 && !appUnknown && !appMatched {
		if vocab.RelatedTech(appWant, appConfirmed) {
			appUnknown = true
		} else if policy.SkipOnTechMismatch {
			return skip("tech-mismatch",
				fmt.Sprintf("app want=%v confirmed=%v", appWant, sortedKeys(appConfirmed)))
		}
	}
	if len(serverWant) > 0 && !serverUnknown && !serverMatched {
		if vocab.RelatedTech(serverWant, serverConfirmed) {
			serverUnknown = true
		} else if policy.SkipOnTechMismatch {
			return skip("tech-mismatch",
				fmt.Sprintf("server want=%v confirmed=%v", serverWant, sortedKeys(serverConfirmed)))
		}
	}

	// 应用框架命中即可确认适用（框架已隐含语言）。
	if appMatched {
		return run("tech-match:app")
	}
	// 只声明了 server 且命中，也直接适用；若同时声明了 app 但 app 未知，继续走语言回退。
	if serverMatched && len(appWant) == 0 {
		return run("tech-match:server")
	}
	// “标准”策略：框架未知时不跑框架类 POC（默认关闭，避免漏扫）。
	if policy.SkipFrameworkUnknown && appUnknown {
		return skip("tech-unknown",
			fmt.Sprintf("app want=%v 但站点未识别出应用框架", appWant))
	}

	// 语言判断（Lang=all 跳过语言约束）。
	if tags.LangAll() {
		return run("universal")
	}
	wantLang := vocab.DeclaredLangs(tags)
	if len(wantLang) == 0 {
		return run("no-lang-constraint")
	}
	confirmedLang := p.ConfirmedLangs()
	if intersects(wantLang, confirmedLang) {
		return run("lang-match")
	}
	if len(confirmedLang) > 0 {
		return skip("lang-mismatch",
			fmt.Sprintf("want=%v confirmed=%v", wantLang, sortedKeys(confirmedLang)))
	}
	// 只有显式开启激进负证据策略，才允许“没有 PHP/ASP/ASPX 证据 ⇒ 跳过”。
	if policy.Negative == NegativeAggressive && p.ExcludedCovers(wantLang) {
		return skip("lang-excluded",
			fmt.Sprintf("want=%v 完整采样未见对应语言证据", wantLang))
	}
	return run("unknown-fallback")
}

func intersects(want []string, confirmed map[string]bool) bool {
	if len(want) == 0 || len(confirmed) == 0 {
		return false
	}
	for _, w := range want {
		if confirmed[strings.ToLower(strings.TrimSpace(w))] {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
