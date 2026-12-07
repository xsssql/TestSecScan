package aiAgent

// AiTaskCharset.go —— 任务级「页面编码」在 AiAgent 侧的落点（2026-10-11 新增）
//
// 与扫描节点**同一套口径**（见 `TestSecTcpSec/taskcharset` 包注释）：
// 内部一律 UTF-8，只在**边界**按目标站点编码转换。
//
//	出站：LLM 给的 body（UTF-8）→ 站点字节，再发给目标
//	入站：目标的响应字节 → UTF-8 文本，再交给匹配/观察输出
//
// 为什么 AI 也必须遵守：
//   - AI 会发出**含中文的 POC / 验证请求**（尤其"代码审计 → 自动验证 POC"链路），
//     对 GBK 站点按 UTF-8 发就是乱码 ⇒ 验证必失败；
//   - AI 的匹配（batch_request 关键字、正则提取）与**全局扫描过滤规则**都基于 UTF-8 文本，
//     不把 GBK 响应解码过来就永远匹配不上 ⇒ 判定与门禁双双静默失效。
//
// ★ 入站解码还顺手消掉了一个既有隐患：`tool_batch.matchBatchResponse` 的头注释记录了
// "`strings.ToLower` 遇非法 UTF-8（GBK 响应体）会变长 → 用其下标切原串会切片越界 panic"。
// 解码之后响应文本是**合法 UTF-8**，这条 panic 路径从源头消失。

import (
	"strings"

	"github.com/TestSecTcpSec/taskcharset"
	T "github.com/xsssql/tools/tools"
)

// taskCharset 本任务的字符集；**未登记返回恒等实例**（永不 nil，调用方可直接用）
func (s *Session) taskCharset() *taskcharset.Set {
	if s == nil {
		return taskcharset.Identity()
	}
	return taskcharset.Get(s.Task.TaskIde)
}

// registerTaskCharset 任务开始时登记本任务的页面编码，返回登记后的 Set。
//
// 只登记、不注销：AiAgent 的会话以 TaskIde 为键，**同一 TaskIde 的新任务会覆盖旧值**，
// 因此不存在"新任务继承旧任务的编码"这一危险（那正是扫描节点必须注销的原因）。
// 残留条目只占一个空 Set 的内存，不构成正确性问题。
func (s *Session) registerTaskCharset() *taskcharset.Set {
	if s == nil {
		return taskcharset.Identity()
	}
	return taskcharset.RegisterSpec(s.Task.TaskIde, s.Task.PageEncoding)
}

// encodeRequestBody 内部 UTF-8 文本 → 目标站点字节（恒等时**逐字节原样返回**）。
func (s *Session) encodeRequestBody(str string) []byte { return s.taskCharset().Encode(str) }

// decodedBody 响应体 → UTF-8 文本（Auto 时按响应头/meta 探测并**固定**到本任务）。
//
// ★ 短路条件必须是 `Passthrough() && !NeedsDetect()`（2026-10-11 修）：
//
//	Auto 尚未探明时 `Passthrough()` 同样为 true，只写 `Passthrough()` 会把
//	`DecodeDetect` 整个短路掉 ⇒ **探测永远不会发生**，自动识别静默退化成 UTF-8。
//	配合 `NeedsDetect()` 后：恒等（含"已探明为 UTF-8"的 Auto）走零开销短路，
//	Auto 首响进一次探测，探明后再回到短路。
func (s *Session) decodedBody(resp *T.HttpResponse) string {
	if resp == nil || len(resp.Body) == 0 {
		return ""
	}
	cs := s.taskCharset()
	if cs.Passthrough() && !cs.NeedsDetect() {
		return string(resp.Body) // UTF-8 / 未启用 / Auto 已探明：绝大多数字节零改动
	}
	return cs.DecodeDetect(respContentType(resp), resp.Body)
}

// respContentType 从响应里取 Content-Type（优先 Headers，退回原始协议头文本）
func respContentType(resp *T.HttpResponse) string {
	if resp == nil {
		return ""
	}
	for k, vs := range resp.Headers {
		if strings.EqualFold(k, "Content-Type") && len(vs) > 0 {
			return vs[0]
		}
	}
	if resp.RawHeaders != "" {
		for _, line := range strings.Split(resp.RawHeaders, "\n") {
			line = strings.TrimRight(line, "\r")
			if i := strings.IndexByte(line, ':'); i > 0 && strings.EqualFold(strings.TrimSpace(line[:i]), "Content-Type") {
				return strings.TrimSpace(line[i+1:])
			}
		}
	}
	return ""
}
