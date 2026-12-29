package scanVuln

import (
	"bytes"
	"sync"
	"sync/atomic"
)

// ============================================================================
// 误报抑制：与「随机页面基线」的相似度比对（2026-09-22 新增）
// ============================================================================
//
// 用户要求（2026-09-22）：
//   · 任务扫描时按域名**随机访问几个不存在的页面**（已有实现 `ensureNotFoundBaseline`：
//     随机 `/xxx/yyy/`、`/nonexistent-<随机数>.php`、`/xxx.do` 三条）；
//   · **所有普通（非特权）POC 结果**都要和这几个随机页面对比，相似度高即判定**不是漏洞**；
//   · 尤其是某个站点扫出的漏洞总数**超过 15 个**时，还要对**所有**结果都做这个比对。
//
// 为什么必要：站点对任意路径都返回同一个页面（单页应用 / 统一跳转 / 软 404）时，
// 每个 POC 的"命中"其实都是**同一个页面** —— 在结果面板里表现为"同一站点几十上百条漏洞"，
// 其中绝大多数是同一页面的重复计数（用户反馈的"一个任务 538 条高危、大量是误报"即此类）。
//
// 与既有实现的边界：特权漏洞检测器（目录浏览 / 应用错误 / SQL 布尔盲注等）**自己**已经做了
// 404 基线比对，且它们是**直接上报**（不走 `onVulnFound`）。本文件是给**普通 POC 结果**
// 补上同一道闸门，并在"大面积命中"时把特权结果也纳入比对范围。
const (
	// fpBaselineSimilarity 与 404 基线的相似度参考值（2026-09-25 由 0.85 统一为 0.80）。
	// ⚠ 2026-12-14 起**不再作为抑制阈值**：两道基线闸门（任务级 suppressByTaskBaselines /
	// 旧惰性 shouldSuppressByBaseline）改为"同域 + 响应体逐字节完全相等才抑制"，
	// 相似度只写进日志留痕（用户实机：S3 兄弟桶列表页相似度 0.95 被误杀）。
	// 保留该常量供日志口径与既有调用点引用。
	fpBaselineSimilarity = 0.80

	// fpMassHitThreshold 站点命中数超过该值 → 进入"全量比对"模式（连特权结果也比对）。
	// 用户明确要求的口径（15 条）。仅旧惰性基线兜底路径使用（2026-09-25 起任务级基线对全部结果比对）。
	fpMassHitThreshold = 15
)

// autoJudgeSkipVulnIdes 不参与「404 基线相似度」误报比对与自动判定的漏洞模板 ID
//（2026-11-19 用户需求，vuln-000020 Shiro rememberMe 密钥爆破首先入列）。
//
// 为什么排除：这类检测器的命中证据**不是响应页内容**——Shiro 密钥命中的判定依据是
// "响应头不再出现 rememberMe=deleteMe"，命中响应页往往就是站点普通页面（与 404 基线
// 高度相似）。若参与基线比对，真实扫出的密钥会被判成误报。
//
// ⚠ 控制器侧有两处镜像豁免（同一份口径）：
//   - TestSecController/common：AutoJudgeSkipVulnIds（任务落终态相似度兜底 MarkFalsePositiveBySimilarity
//     与「验证漏洞」未命中自动标已修复 UpdateVulnVerifyResult）；
//   - TestSecController/CtlConfig/sql/updateData-*.xml：scanVulnResultMarkFixed 的
//     ExcludeVulnIds 动态排除（任务结束 Scanned=0 自动标已修复）。
// 两端任一侧新增模板 ID 时三处同步。
var autoJudgeSkipVulnIdes = map[string]bool{
	"vuln-000020": true,
}

// autoJudgeSkipVulnId 该模板 ID 是否豁免自动误报/已修复判定
func autoJudgeSkipVulnId(vulnIde string) bool {
	return autoJudgeSkipVulnIdes[vulnIde]
}

// pageSimSkipVulnIdes 只豁免「404 基线相似度」误报比对、不豁免自动判已修复的模板 ID（2026-12-26）。
//
// HTTP 请求走私检测（vuln-smug-100x）的判定依据是"一次写入在同一连接上读回多个响应"，证据页是目标站
// 自己的普通响应——被走私请求的 404 响应与基线 404 页逐字节相同是正常现象，参与基线比对会被判误报。
// ⚠ 控制器侧镜像：TestSecController/common/VulnAutoJudgeSkip.go 的 pageSimSkipVulnIdes。
var pageSimSkipVulnIdes = map[string]bool{
	"vuln-smug-1001": true,
	"vuln-smug-1002": true,
	"vuln-smug-1003": true,
	"vuln-smug-1004": true,
}

// pageSimSkipVulnId 该模板 ID 是否豁免 404 基线相似度误报比对
func pageSimSkipVulnId(vulnIde string) bool {
	return pageSimSkipVulnIdes[vulnIde]
}

var (
	// domainVulnHits 域名 → 已上报（未被抑制）的漏洞条数。包级共享：一个域名会被多个
	// Scanner（每个流量包一个）扫描，计数必须跨 Scanner 累计，否则永远到不了阈值。
	domainVulnHits sync.Map // host(string) → *int64
	// domainMassHit 域名 → 是否已进入"全量比对"模式
	domainMassHit sync.Map // host(string) → bool
)

// FpFilterResult 误报抑制的判定结果（导出便于单测直接断言判定语义）
type FpFilterResult struct {
	Suppress    bool    // true = 判定非漏洞，不上报
	HasBaseline bool    // 是否拿到了该域名的随机页面基线
	Similarity  float64 // 与基线的相似度（无基线时为 0）
	MassHit     bool    // 该域名是否已处于"大面积命中"模式
	Hits        int64   // 该域名当前已上报条数
}

// lastResponseBody 取本次扫描**最后一个成功响应**的响应体（相似度比对的输入）。
// 取最后一个而不是第一个：POC 的多步请求里，最后一步才是"命中判定"所依据的响应。
func (s *Scanner) lastResponseBody() []byte {
	for i := len(s.lastSnapshots) - 1; i >= 0; i-- {
		if r := s.lastSnapshots[i].Response; r != nil && len(r.Body) > 0 {
			return r.Body
		}
	}
	return nil
}

// lastResponseURL 取 lastResponseBody 同一条快照的请求 URL（2026-12-14）：
// 任务级基线判定用它做"同源保护"（同主机不同端口是不同服务，样本不得跨端口比正文）。
func (s *Scanner) lastResponseURL() string {
	for i := len(s.lastSnapshots) - 1; i >= 0; i-- {
		if r := s.lastSnapshots[i].Response; r != nil && len(r.Body) > 0 {
			return s.lastSnapshots[i].RequestURL
		}
	}
	return ""
}

// shouldSuppressByBaseline 判定该结果是否因"与随机页面基线相似"而不应上报。
//
// isPrivilege=true 时**只有**在该域名已进入"大面积命中"模式后才比对：
// 特权漏洞（未授权访问、目录浏览等）的证据页面本来就可能是站点通用页，
// 常态下不该被这条规则吞掉；而一旦同站点已命中 >15 条，用户明确要求"对所有的漏洞
// 返回页面进行相似度对比"。
func (s *Scanner) shouldSuppressByBaseline(isPrivilege bool) FpFilterResult {
	res := FpFilterResult{}
	host := s.baseHost
	if _, ok := domainMassHit.Load(host); ok {
		res.MassHit = true
	}
	if v, ok := domainVulnHits.Load(host); ok {
		if p, ok := v.(*int64); ok && p != nil {
			res.Hits = *p
		}
	}
	// 普通结果始终比对；特权结果仅在"大面积命中"模式下比对
	if isPrivilege && !res.MassHit {
		return res
	}

	body := s.lastResponseBody()
	if len(body) == 0 {
		return res
	}
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return res
	}
	baseline := s.ensureNotFoundBaseline(baseReq)
	if len(baseline) == 0 {
		return res // 基线探测失败（如被扫描过滤规则拦住）→ 退化为不抑制
	}

	res.HasBaseline = true
	res.Similarity = bodySimilarity(body, baseline)
	// 2026-12-14 口径与任务级闸门（suppressByTaskBaselines）对齐：逐字节完全相等才算误报。
	// 旧口径"相似度 >= 0.80"会把同构的正常页面（S3 桶列表、统一模板页）误杀成误报。
	if bytes.Equal(body, baseline) {
		res.Suppress = true
	}
	return res
}

// noteReportedVuln 记一条"已上报"的漏洞，返回该域名累计条数与**本次是否刚跨过阈值**。
// 跨过阈值时调用方应记一条告警日志（用户需要知道某站点已进入大面积命中模式）。
func noteReportedVuln(host string) (hits int64, justEnteredMassHit bool) {
	if host == "" {
		return 0, false
	}
	actual, _ := domainVulnHits.LoadOrStore(host, new(int64))
	p, ok := actual.(*int64)
	if !ok || p == nil {
		return 0, false
	}
	// 计数本身用原子操作：同一域名的多个 Scanner 可能并发上报
	n := atomic.AddInt64(p, 1)
	if n == int64(fpMassHitThreshold)+1 {
		if _, loaded := domainMassHit.LoadOrStore(host, true); !loaded {
			return n, true
		}
	}
	return n, false
}

// 2026-11-21 口径变更（用户决策）：通用敏感词命中不再用**运行时守卫**抑制
//（此前实现过"命中关键字全是通用敏感词且响应是 HTML → 按不命中"的守卫，已删除）——
// 守卫治标不治本：后续新增的模版还是会带弱判据，然后被守卫悄悄吞掉，弱判据永远得不到修复。
// 正确口径是**修模版本身**：匹配关键字必须选"漏洞态特有"的强特征（配置键值对、
// 序列化数据、厂商专有串），并用 AND 组合（contains_all / Logic: and），
// 不允许出现登录页/404 页/普通文章页上天然存在的词（password/username/管理登录…）。
// 语料侧由 dispatch/pocLibraryIntegrity 与 builtinImportedTemplates 的弱匹配器门禁把关。


// ============================================================================
// 内置特权检测"域名+签名"任务级去重（2026-11-22 用户口径）
// ============================================================================
//
// 口径：同一任务内，同一域名的同一错误/敏感签名**只上报一条**（无论命中多少个
// 不同 URL）。此前去重是 Scanner 实例内的 `URL|签名` 粒度——每个 POC×流量包一个
// Scanner 实例，不同 POC 顺带发现的同一签名各自上报，遇到"所有请求都返回带堆栈
// 调试页"（craftcms DEBUG 环境，单任务 8994 条）或"所有探测路径返回同一 404 页"
// （metabase，敏感词命中 5022 条）的目标时产生洪流，还会挤占 DB 与 GUI 面板。
//
// 用包级 sync.Map 跨 Scanner 去重；key 带 TaskIde 隔离任务（复测新任务需要重新
// 命中上报）。域名级签名总量有限（签名表 + 域名数），增长可控，无需淘汰。
var privilegeDedupOnce sync.Map // key: taskIde|host|kind|sig → struct{}{}

// privilegeDedupMark 记录并判断"任务+域名+类别+签名"是否首次命中。
// 返回 true = 首次（允许上报）；false = 该组合已上报过（跳过）。
func privilegeDedupMark(taskIde, host, kind, sig string) bool {
	key := taskIde + "|" + host + "|" + kind + "|" + sig
	if _, loaded := privilegeDedupOnce.LoadOrStore(key, struct{}{}); loaded {
		return false
	}
	return true
}
