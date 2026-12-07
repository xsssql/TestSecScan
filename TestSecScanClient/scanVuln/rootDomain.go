package scanVuln

import (
	"net/url"
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// rootDomain.go 根域名标记（2026-10-21）
//
// 用户口径：有些站点整个应用部署在子目录（如 http://a.com/pass/），若把
// 「测试深度=域名扫描（single-domain）」的 POC 拼到主机根 http://a.com/ 上，
// 请求会落到错误入口。GUI「扫描URL」表格右键「标记为根域名」把该行标出来后，
// 任务配置带 HttpRootDomainMarks（IdeTraffic → 站点根路径），节点据此把
// single-domain 的目标改为 `scheme://host + RootPath`。
//
// 三条硬约束：
//  1. 只影响 single-domain：pack/single-dir 的语义不变（single-dir 本来就会逐级展开目录）。
//  2. 逐包生效：同一任务里未标记的 URL 继续按主机根拼接（不能因为有一条标记就把整个任务改成子目录）。
//  3. 转换后仍走原有 Hash 去重：同一站点多个包收敛到同一个根路径时只扫一次。

// NormalizeRootPath 把标记值规整成"以 / 开头、以 / 结尾"的站点根路径。
//
// 入参既可以是纯路径（GUI 现在发送的就是路径），也可以是完整 URL（兜底/历史数据）：
//
//	"http://a.com/pass/"       → "/pass/"
//	"https://a.com/pass/app"   → "/pass/app/"
//	"http://a.com/pass/x.php"  → "/pass/"        （最后一段像文件名 ⇒ 取其所在目录）
//	"pass"                     → "/pass/"
//	"" / "/"                   → "/"
//
// 为什么把"最后一段含点"当文件：用户标记的往往是入口页（/pass/index.php），
// 站点根仍是它所在的目录；否则会拼出 /pass/index.php/actuator/env 这种坏地址。
func NormalizeRootPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "/"
	}

	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		// 完整 URL ⇒ 只取 path（丢弃 scheme/host/query/fragment）
		if u, err := url.Parse(s); err == nil {
			if p := u.EscapedPath(); p != "" {
				s = p
			} else {
				s = "/"
			}
		}
	} else if i := strings.IndexAny(s, "?#"); i >= 0 {
		// 纯路径也可能带 query/fragment（用户从浏览器地址栏复制）
		s = s[:i]
	}

	if s == "" {
		return "/"
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	if idx := strings.LastIndex(s, "/"); idx >= 0 {
		last := s[idx+1:]
		if last != "" && strings.Contains(last, ".") {
			s = s[:idx+1]
		}
	}
	if !strings.HasSuffix(s, "/") {
		s += "/"
	}
	return s
}

// ApplyRootDomainMarks 按任务配置的根域名标记，把站点根路径落到**选中流量包**上。
//
// marks: IdeTraffic → 根路径（GUI 发送）。值兼容两种形态：
//   - 路径/URL（正常写入）：规整后使用；
//   - 其它非空值（如历史/第三方只传 "root"/"1"）：退回按该数据包自身 URL 推导根路径。
//
// packs 会被就地修改（RootPath 字段）。调用方必须在"工作量估算 / 分发"之前调用，
// 否则估算与实际目标不一致（进度会失真）。
func ApplyRootDomainMarks(marks map[string]string, packs []conf.HttpCapturedFlow) {
	if len(marks) == 0 || len(packs) == 0 {
		return
	}
	for i := range packs {
		raw, ok := marks[packs[i].IdeTraffic]
		if !ok || strings.TrimSpace(raw) == "" {
			continue // 未标记（空值只是防御脏数据）
		}
		if looksLikeRootPath(raw) {
			packs[i].RootPath = NormalizeRootPath(raw)
		} else {
			packs[i].RootPath = NormalizeRootPath(packs[i].URL)
		}
	}
}

// looksLikeRootPath 判断标记值是否已经是路径/URL（而非 "root"/"1" 这类纯标记）。
func looksLikeRootPath(raw string) bool {
	s := strings.TrimSpace(raw)
	lower := strings.ToLower(s)
	return strings.HasPrefix(s, "/") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://")
}
