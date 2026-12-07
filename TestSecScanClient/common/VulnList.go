package common

import (
	conf "github.com/TestSecScanClient/confType"
	"strings"
)

// SearchVulnText 搜索漏洞关键字拼接
func SearchVulnText(v conf.VulnFormYaml) string {
	var sb strings.Builder
	fields := []string{
		v.VulnIde,
		v.Name,
		v.CVEId,
		v.Level,
		v.Verification,
		v.Author,
		v.CweId,
		v.CvssScore,
		v.Fingerprint,
		v.CvssVector,
		v.AffectedProducts,
		v.Description,
		v.Solution,
		v.References,
		v.Hash,
		v.TestDepth,
		strings.Join(v.Lang, " "),
		strings.Join(v.Tech, " "),
		strings.Join(v.Tags, " "),
		v.TagStatus,
	}

	sb.WriteString(strings.Join(fields, " "))

	// Languages 多语言文本块全量拼接（键按语言码排序保证确定性，2026-09-27 单文件多语言）
	for _, code := range v.SortedLangCodes() {
		lt := v.Languages[code]
		sb.WriteString(" ")
		sb.WriteString(code)
		sb.WriteString(" ")
		sb.WriteString(lt.Name)
		sb.WriteString(" ")
		sb.WriteString(lt.Description)
		sb.WriteString(" ")
		sb.WriteString(lt.Solution)
		sb.WriteString(" ")
		sb.WriteString(lt.AffectedProducts)
	}

	// RequestConfigs
	for _, r := range v.RequestConfigs {
		sb.WriteString(" ")
		sb.WriteString(r.Method)
		sb.WriteString(" ")
		sb.WriteString(r.Url)
		sb.WriteString(" ")
		sb.WriteString(r.Headers)
		sb.WriteString(" ")
		sb.WriteString(r.PostData)
		sb.WriteString(" ")
		sb.WriteString(r.Remark)
	}

	// MatchRules
	for _, m := range v.MatchRules {
		sb.WriteString(" ")
		sb.WriteString(m.MatchType)
		sb.WriteString(" ")
		sb.WriteString(m.Target)
		sb.WriteString(" ")
		sb.WriteString(m.Condition)
		sb.WriteString(" ")
		sb.WriteString(m.Content)
	}

	return strings.ToLower(sb.String())
}
