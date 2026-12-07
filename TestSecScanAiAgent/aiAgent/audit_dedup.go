package aiAgent

// 代码审计发现去重 + 类型分布（2026-09-13）
//
// 任务级审计粗筛会对同一处代码产出多条同类命中：不同检测变体（`（直接调用）`/`（污点可达）`/
// `（危险上下文）`）会在同一 文件:行 各报一条，路径还可能带主机前缀（`127.0.0.1/ping.php` 与
// `ping.php`）。自动构建 POC 之前先**去重**，避免重复候选吃掉验证上限；
// 同时把「去重后规模 + 漏洞类型分布」作为上下文告知 AI，让它知道本次审计的全貌。
//
// 去重口径与 GUI「代码审计结果」面板一致（规则基准名 + 归一化路径 + 行号），便于两边对上。

import (
	"sort"
	"strconv"
	"strings"

	conf "github.com/AiAgent/confType"
)

// normAuditRuleBase 去掉规则名尾部的变体说明括号（全角/半角均可，支持多重）
func normAuditRuleBase(name string) string {
	s := strings.TrimSpace(name)
	for {
		if strings.HasSuffix(s, "）") {
			if i := strings.LastIndex(s, "（"); i >= 0 {
				s = strings.TrimSpace(s[:i])
				continue
			}
		}
		if strings.HasSuffix(s, ")") {
			if i := strings.LastIndex(s, "("); i >= 0 {
				s = strings.TrimSpace(s[:i])
				continue
			}
		}
		break
	}
	if s == "" {
		return strings.TrimSpace(name)
	}
	return s
}

// normAuditFilePath 归一化审计包内路径：统一斜杠、去空段、去形如 IP/localhost 的首段前缀
func normAuditFilePath(p string) string {
	segs := strings.FieldsFunc(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), func(r rune) bool { return r == '/' })
	if len(segs) > 1 && isHostSegment(segs[0]) {
		segs = segs[1:]
	}
	return strings.Join(segs, "/")
}

// isHostSegment 判断是否形如 IPv4 或 localhost 的主机段
func isHostSegment(s string) bool {
	l := strings.ToLower(strings.TrimSpace(s))
	if l == "localhost" {
		return true
	}
	parts := strings.Split(l, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

// auditDedupKey 去重键：规则基准名 + 归一化路径 + 行号
func auditDedupKey(f conf.AiAuditFinding) string {
	return normAuditRuleBase(f.RuleName) + "|" + normAuditFilePath(f.File) + "|" + strconv.Itoa(f.Line)
}

// auditDedupRepresentatives 返回去重后各组代表在原切片中的下标
// （组内取等级最高者；同等级取先出现的。返回按下标升序，便于稳定测试）
func auditDedupRepresentatives(in []conf.AiAuditFinding) []int {
	best := make(map[string]int, len(in))
	for i := range in {
		k := auditDedupKey(in[i])
		if j, ok := best[k]; !ok || in[i].RiskLevel > in[j].RiskLevel {
			best[k] = i
		}
	}
	out := make([]int, 0, len(best))
	for _, i := range best {
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}

// classifyAuditVuln 按规则名关键词归类（中英文双语，顺序越具体越靠前）
func classifyAuditVuln(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case hasAnySub(n, "sql", "注入", "injection", "数据库"):
		return "SQL注入"
	case hasAnySub(n, "命令", "command", "rce", "代码执行", "反序列化", "deserial", "eval"):
		return "命令执行/代码执行"
	case hasAnySub(n, "xss", "跨站", "cross site"):
		return "XSS"
	case hasAnySub(n, "上传", "upload"):
		return "文件上传"
	case hasAnySub(n, "文件包含", "包含", "lfi", "rfi"):
		return "文件包含"
	// 注意：信息泄露/敏感文件必须排在"任意文件读取/遍历"之前——后者含"下载"，
	// 否则「敏感备份/源码文件可下载」会被误归为文件读取。
	case hasAnySub(n, "备份", "源码", "敏感", "信息泄露", "泄露", "disclosure", "backup", "phpinfo"):
		return "信息泄露/敏感文件"
	case hasAnySub(n, "路径遍历", "目录遍历", "任意文件", "文件读取", "下载", "download", "path traversal", "traversal"):
		return "任意文件读取/遍历"
	case hasAnySub(n, "ssrf", "服务端请求"):
		return "SSRF"
	case hasAnySub(n, "xxe", "外部实体"):
		return "XXE"
	case hasAnySub(n, "ssti", "模板注入"):
		return "SSTI"
	case hasAnySub(n, "越权", "未授权", "idor", "认证", "auth", "弱口令", "weak password", "jwt", "登录"):
		return "越权/认证"
	default:
		return "其它"
	}
}

func hasAnySub(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// auditTypeDistribution 类型分布文本（按数量降序，同级按名称），形如 "SQL注入 12、命令执行 5"
func auditTypeDistribution(fs []conf.AiAuditFinding) string {
	counts := make(map[string]int, 8)
	for i := range fs {
		counts[classifyAuditVuln(fs[i].RuleName)]++
	}
	type kv struct {
		name string
		n    int
	}
	list := make([]kv, 0, len(counts))
	for k, v := range counts {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(a, b int) bool {
		if list[a].n != list[b].n {
			return list[a].n > list[b].n
		}
		return list[a].name < list[b].name
	})
	parts := make([]string, 0, len(list))
	for _, it := range list {
		parts = append(parts, it.name+" "+strconv.Itoa(it.n))
	}
	return strings.Join(parts, "、")
}

// auditSummaryText 组装「本次审计全貌（已去重）」摘要，供日志/进度事件/提示词共用
func auditSummaryText(raw, dedup int, deduped []conf.AiAuditFinding) string {
	return "原始命中 " + strconv.Itoa(raw) + " 条 → 去重后 " + strconv.Itoa(dedup) +
		" 条（按 规则+文件+行 合并同类变体）；类型分布：" + auditTypeDistribution(deduped)
}
