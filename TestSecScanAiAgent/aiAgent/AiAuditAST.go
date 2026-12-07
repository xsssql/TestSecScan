package aiAgent

// AiAuditAST.go —— 代码审计 AST 引擎与既有审计流程的桥接（2026-09-14）
//
// 职责：
//  1) 把审计包文件交给 codeaudit/engine 做「AST + 过程间字段敏感数据流」分析，一次/项目；
//  2) 把引擎产出的污点图转换为协议类型（conf.TaintGraph）与线性步骤链（conf.TaintStep），
//     供 GUI「污点路径分析」与「高亮代码块」胶囊使用；
//  3) 提供"某个规则命中位置是否被 AST 数据流确认为污点可达"的查询，用于替换旧的
//     行级近似置信度计算（见 audit_engine.go 的 AST 分支）。
//
// 回退策略：AST 运行时未就绪 / 分析报错 → 返回 nil，调用方自动回退旧引擎，审计始终出结果。

import (
	"fmt"
	"strings"

	"github.com/AiAgent/aiAgent/codeaudit/dataflow"
	"github.com/AiAgent/aiAgent/codeaudit/engine"
	conf "github.com/AiAgent/confType"
)

// astAuditOptions 引擎选项（保守传播未知调用，避免漏报；图规模仅作内存护栏）
// MaxIter=20（2026-09-14 由 4 提高）：实测"收敛轮数 == 跨文件链深度"，原值 4 会把可解析的
// 跨文件链深度卡在 4 层（wrapper/DAO 多层转发的真漏洞一律漏报）；浅链路靠无变化即退出，成本不变。
func astAuditOptions() engine.Options {
	return engine.Options{
		UseModels:        true,
		PropagateUnknown: true,
		MaxIter:          20,
		MaxNodes:         5000,
		Concurrency:      4,
	}
}

// runAuditAST 执行 AST 分析。rt 为 nil 或 files 为空时返回 nil（调用方回退旧引擎）。
func runAuditAST(files []engine.File, ruleSet *conf.AiAuditRuleSet, taskIde string) *engine.Result {
	rt := AuditRuntime()
	if rt == nil || len(files) == 0 {
		return nil
	}
	// 解析/分析过程包一层 recover：引擎内部异常不得影响审计主流程
	var res *engine.Result
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("AST 引擎 panic: %v", r)
			}
		}()
		res, err = engine.Analyze(rt, files, ruleSet, astAuditOptions())
	}()
	if err != nil {
		conf.TaskInfo(taskIde, conf.LogOption{LangKey: "ai.AuditAst-01"}, "", err)
		return nil
	}
	conf.TaskInfo(taskIde, conf.LogOption{LangKey: "ai.AuditAst-02"}, "",
		res.Stats.Files, res.Stats.Parsed, res.Stats.ParseFailed, res.Stats.Funcs,
		res.Stats.Sources, res.Stats.Sinks, res.Stats.Sanitizers, res.Stats.Findings)
	return res
}

// astGraphToConf 把引擎污点图转为协议类型（三端镜像的 conf.TaintGraph）
func astGraphToConf(g *dataflow.Graph) *conf.TaintGraph {
	if g == nil || len(g.Nodes) == 0 {
		return nil
	}
	out := &conf.TaintGraph{
		Nodes: make([]conf.TaintNode, 0, len(g.Nodes)),
		Edges: make([]conf.TaintEdge, 0, len(g.Edges)),
	}
	for _, n := range g.Nodes {
		label := n.Symbol
		if label == "" {
			label = n.Func
		}
		out.Nodes = append(out.Nodes, conf.TaintNode{
			Id:     n.Id,
			Kind:   n.Kind,
			Label:  clipLabel(label, 60),
			Desc:   n.Desc,
			File:   n.File,
			Func:   n.Func,
			Symbol: n.Symbol,
			Line:   n.Line,
		})
	}
	for _, e := range g.Edges {
		out.Edges = append(out.Edges, conf.TaintEdge{From: e.From, To: e.To})
	}
	return out
}

// astPathFromGraph 从图中取一条最长 source→sink 线性链（旧 TaintStep，供代码块胶囊/线性展示）。
// 图本身是多路径的，这里只挑一条最能说明问题的；GUI 的思维图用完整图。
func astPathFromGraph(g *dataflow.Graph) []conf.TaintStep {
	if g == nil || len(g.Nodes) == 0 {
		return nil
	}
	adj := map[int][]int{}
	indeg := map[int]int{}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e.To)
		indeg[e.To]++
	}
	// 从入度为 0 的节点出发找最长路径
	var best []int
	var dfs func(cur int, path []int, depth int)
	dfs = func(cur int, path []int, depth int) {
		if depth > 64 {
			return
		}
		path = append(path, cur)
		if g.Nodes[cur].Kind == "sink" || len(adj[cur]) == 0 {
			if len(path) > len(best) {
				best = append([]int(nil), path...)
			}
			return
		}
		for _, to := range adj[cur] {
			dfs(to, path, depth+1)
		}
	}
	for i := range g.Nodes {
		if indeg[i] == 0 {
			dfs(i, nil, 0)
		}
	}
	if len(best) == 0 {
		for i := range g.Nodes {
			if g.Nodes[i].Kind == "source" {
				dfs(i, nil, 0)
				break
			}
		}
	}
	out := make([]conf.TaintStep, 0, len(best))
	for _, i := range best {
		n := g.Nodes[i]
		out = append(out, conf.TaintStep{
			Line: n.Line, Kind: n.Kind, Desc: n.Desc, File: n.File, Func: n.Func,
		})
	}
	return out
}

// resolveConfidenceAST 用 AST 引擎的结论替代旧的"行级近似"置信度计算：
//   - 该命中位置存在 AST 污点命中 → 保持规则置信度，附注 AST 证据 + 多路径污点图 + 线性链；
//   - 声明了 TaintSource 但无 AST 命中 → 置信度降为 1/3 并提示"未追踪到污点可达"（与旧引擎一致，交 AI 重点甄别）；
//   - 未声明 TaintSource → **不做污点降置信**，保持规则自身置信度。这类规则（硬编码凭据 21 条、
//     组件指纹 26 条、配置缺陷 14 条等）语义上不含数据流，AST 必然"查不到污点"，
//     若一并降置信会压制应报项并给出与规则语义无关的注记（旧引擎 resolveConfidenceFor
//     同样以 `TaintSource != ""` 为降置信前提，此处对齐）。
func resolveConfidenceAST(def conf.AiAuditRule, h auditHit, rel string, res *engine.Result) (int, string, []conf.TaintStep, *conf.TaintGraph) {
	base := def.Confidence
	if base <= 0 {
		base = 50
	}
	fd := res.At(rel, h.line)
	if fd == nil {
		if strings.TrimSpace(def.TaintSource) == "" {
			return base, "", nil, nil
		}
		return base / 3, "低置信：AST 数据流未追踪到污点可达，建议 AI 重点甄别", nil, nil
	}
	note := "AST 污点流命中：" + fd.Evidence
	if fd.RuleIde != "" && fd.RuleIde != def.RuleIde {
		note += "（AST 判定源: " + fd.RuleIde + "）"
	}
	for _, n := range fd.Graph.Nodes {
		if n.Kind == "source" {
			note += "；入口 " + n.Symbol
			break
		}
	}
	return base, note, astPathFromGraph(fd.Graph), astGraphToConf(fd.Graph)
}

// clipLabel 截断过长的展示标签
func clipLabel(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
