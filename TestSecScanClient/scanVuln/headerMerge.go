package scanVuln

import (
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// mergeAdditionalHeaders 以被动流量（MITM）原始协议头为基准，合并 POC 的「附加协议头」。
//
// 规则（用户口径，2026-10-21）：
//   - 附加协议头里出现的头**按名称（大小写不敏感）替换**原始值；
//   - 附加协议头里没有出现的头，**原样保留**原始协议头的值；
//   - 原始头重复出现时只保留一条（以附加值为准），避免同名头叠加；
//   - 附加头重复出现时以后一个为准，位置保持在首次出现处；
//   - 不是 `Name: Value` 形态的行不参与合并（原始文本里的畸形行原样保留）。
//
// 返回值是多行文本（`\n` 分隔），调用方再按自己的口径解析/发送。
func mergeAdditionalHeaders(base, extra string) string {
	baseLines := splitHeaderTextLines(base)
	extraEntries := parseExtraHeaderLines(extra)
	if len(extraEntries) == 0 {
		return strings.Join(baseLines, "\n")
	}

	byName := make(map[string]extraHeaderLine, len(extraEntries))
	for _, e := range extraEntries {
		byName[e.key] = e
	}
	used := make(map[string]bool, len(byName))

	out := make([]string, 0, len(baseLines)+len(extraEntries))
	for _, line := range baseLines {
		key, ok := headerLineKey(line)
		if !ok {
			out = append(out, line)
			continue
		}
		e, replace := byName[key]
		if !replace {
			out = append(out, line)
			continue
		}
		// 同名原始头只保留第一条位置；后续同名行丢弃（由附加头的单条值取代）
		if !used[key] {
			out = append(out, e.line)
			used[key] = true
		}
	}
	for _, e := range extraEntries {
		if !used[e.key] {
			out = append(out, e.line)
			used[e.key] = true
		}
	}
	return strings.Join(out, "\n")
}

type extraHeaderLine struct {
	key  string // 小写头名
	line string // 原始行（已去掉行尾 CR）
}

// splitHeaderTextLines 按行拆分协议头文本，去掉行尾 CR 与空行。
func splitHeaderTextLines(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

// parseExtraHeaderLines 解析附加协议头，保留出现顺序；同名头以后一个值为准。
func parseExtraHeaderLines(extra string) []extraHeaderLine {
	lines := splitHeaderTextLines(extra)
	out := make([]extraHeaderLine, 0, len(lines))
	for _, line := range lines {
		key, ok := headerLineKey(line)
		if !ok {
			continue
		}
		out = append(out, extraHeaderLine{key: key, line: strings.TrimSpace(line)})
	}
	return out
}

// headerLineKey 返回 `Name: Value` 行的小写头名；不是头行时 ok=false。
func headerLineKey(line string) (string, bool) {
	idx := strings.IndexByte(line, ':')
	if idx <= 0 {
		return "", false
	}
	key := strings.ToLower(strings.TrimSpace(line[:idx]))
	if key == "" {
		return "", false
	}
	return key, true
}

// applyAdditionalHeaders 把附加协议头合并进流量包（原地修改 RequestHeadersRaw）。
// 供不经过 yaml 引擎的入口使用：go/wasm 模板、测试验证、AI run_temp_poc 等。
func applyAdditionalHeaders(flow *conf.HttpCapturedFlow, extra string) {
	if flow == nil || strings.TrimSpace(extra) == "" {
		return
	}
	flow.RequestHeadersRaw = []byte(mergeAdditionalHeaders(string(flow.RequestHeadersRaw), extra))
}

// MergePocAdditionalHeaders 把 POC 模板「漏洞配置 > 请求包配置 > 附加协议头」合并进 flow。
//
// yaml 引擎在每一步执行时会按该步骤的 Headers 合并（scanner.mergeHeaders），本函数用于
// **不经过 yaml 引擎**的入口（go/wasm POC、GUI 测试验证等）。同名头以模板附加值为准，
// 模板未声明的头保留被动流量原始值（Cookie/Token 等认证态因此不会丢）。
func MergePocAdditionalHeaders(flow *conf.HttpCapturedFlow, form *conf.VulnFormYaml) {
	if flow == nil || form == nil {
		return
	}
	for i := range form.RequestConfigs {
		applyAdditionalHeaders(flow, form.RequestConfigs[i].Headers)
	}
}
