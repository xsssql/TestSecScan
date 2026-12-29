// mcp_tools.go —— MCP 工具清单与实现：每个工具对应启动器的一项现有能力（REST 控制面）。
// 工具函数统一返回 (文本, error)；error 非空时按 MCP 规范置 isError=true，文本一并返回。
package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type mcpToolFunc func(args map[string]interface{}) (string, error)

type mcpToolDef struct {
	mcpTool
	Fn mcpToolFunc
}

var mcpTools []mcpTool

func init() {
	for _, t := range mcpToolDefs() {
		mcpTools = append(mcpTools, t.mcpTool)
	}
}

func lookupMCPTool(name string) *mcpToolDef {
	defs := mcpToolDefs()
	for i := range defs {
		if defs[i].Name == name {
			return &defs[i]
		}
	}
	return nil
}

var (
	argID        = mcpProperty{"string", "运行配置 id（config_get 可查）", nil}
	argPath      = mcpProperty{"string", "目录路径；留空 = 列出本机全部盘符", nil}
	argTimeoutMs = mcpProperty{"integer", "整条命令最长等待毫秒数（默认 20000，上限 120000）", nil}
	argQuietMs   = mcpProperty{"integer", "输出静默多久算命令结束（默认 500，上限 10000）；慢命令可调大", nil}
)

func mcpToolDefs() []mcpToolDef {
	return []mcpToolDef{
		{
			mcpTool{"launcher_info",
				"确认启动器连通性：返回版本构建时间、配置文件路径和监听地址。任何操作前先调它。",
				newSchema(nil)},
			func(map[string]interface{}) (string, error) { return toolInfo() },
		},
		{
			mcpTool{"status",
				"获取全部运行配置的进程状态（stopped/running/exited/crashed/failed、pid、退出信息、自动重启次数）。可选 id 只看一个。",
				newSchema(map[string]mcpProperty{"id": argID})},
			toolStatus,
		},
		{
			mcpTool{"start", "启动一个运行配置（按配置的 exe/args/工作目录拉起进程树）。",
				newSchema(map[string]mcpProperty{"id": argID}, "id")},
			func(a map[string]interface{}) (string, error) { return simplePost(a, "/api/start") },
		},
		{
			mcpTool{"stop", "停止一个运行配置（结束整个进程树；手动停止不触发自动重启）。",
				newSchema(map[string]mcpProperty{"id": argID}, "id")},
			func(a map[string]interface{}) (string, error) { return simplePost(a, "/api/stop") },
		},
		{
			mcpTool{"restart", "重启一个运行配置（先停进程树、等退出，再启动）。",
				newSchema(map[string]mcpProperty{"id": argID}, "id")},
			func(a map[string]interface{}) (string, error) { return simplePost(a, "/api/restart") },
		},
		{
			mcpTool{"start_all", "启动全部已启用（enabled=true）的运行配置。", newSchema(nil)},
			func(map[string]interface{}) (string, error) { return simplePost(nil, "/api/startall") },
		},
		{
			mcpTool{"stop_all", "停止全部运行中的配置。", newSchema(nil)},
			func(map[string]interface{}) (string, error) { return simplePost(nil, "/api/stopall") },
		},
		{
			mcpTool{"log_tail",
				"读取运行配置的实时运行输出（增量）：只返回序号大于 after_seq 的日志行，返回里带 next_seq，" +
					"下次传 after_seq=next_seq 即可续读不重复。wait_ms>0 且没有新日志时会挂起等待（长轮询，上限 25000）；" +
					"follow_ms>0 时持续跟随输出直到该时长用完或攒够 max_lines 行。进程没在跑时返回的是上一次运行的积压日志。",
				newSchema(map[string]mcpProperty{
					"id":        argID,
					"after_seq": mcpProperty{"integer", "已读到的日志序号；首次读传 0", nil},
					"wait_ms":   mcpProperty{"integer", "无新日志时最多等待毫秒数（默认 0 立即返回）", nil},
					"follow_ms": mcpProperty{"integer", "持续跟随的总时长毫秒数（默认 0 不跟随）", nil},
					"max_lines": mcpProperty{"integer", "本次最多返回的行数（默认 400，超出保留最新的行）", nil},
				}, "id")},
			toolLogTail,
		},
		{
			mcpTool{"terminal_run",
				"在某个运行配置的内嵌终端里执行一条命令并返回输出（工作目录 = 该配置的项目目录，环境变量 = 该配置的环境）。" +
					"会话是常驻 shell（cmd/powershell，由配置的 shell 决定），cd 等状态会保留到下次调用，且与网页终端是同一个会话。" +
					"输出按「静默 quiet_ms」判定命令结束；常驻程序会被 timeout_ms 截断并标记 timedOut=true（此时用 terminal_write 发送 Ctrl+C 结束它）。",
				newSchema(map[string]mcpProperty{
					"id":         argID,
					"command":    mcpProperty{"string", "要执行的命令（可多行，逐行执行）", nil},
					"timeout_ms": argTimeoutMs,
					"quiet_ms":   argQuietMs,
				}, "id", "command")},
			toolTerminalRun,
		},
		{
			mcpTool{"terminal_read",
				"读取某个运行配置内嵌终端的当前屏幕内容（积压输出的末尾部分，已去除 ANSI 转义；不含会话则新建）。",
				newSchema(map[string]mcpProperty{
					"id":        argID,
					"max_chars": mcpProperty{"integer", "最多返回的字符数（默认 8000，保留末尾）", nil},
				}, "id")},
			toolTerminalRead,
		},
		{
			mcpTool{"terminal_write",
				"向某个运行配置的内嵌终端写入原始击键。data 里的转义符会生效：\"\\r\" = 回车执行、\"\\u0003\" = Ctrl+C（结束终端里正在跑的程序）。" +
					"适合给常驻程序发送输入或中断，不返回命令输出——要输出请用 terminal_read。",
				newSchema(map[string]mcpProperty{
					"id":   argID,
					"data": mcpProperty{"string", "击键内容，例如 \"echo hi\\r\" 或 \"\\u0003\"", nil},
				}, "id", "data")},
			func(a map[string]interface{}) (string, error) { return simplePost(a, "/api/term/write") },
		},
		{
			mcpTool{"terminal_stop", "关闭某个运行配置的内嵌终端会话（连同终端里正在跑的程序）。重启终端 = 先 stop 再 run/read。",
				newSchema(map[string]mcpProperty{"id": argID}, "id")},
			func(a map[string]interface{}) (string, error) { return simplePost(a, "/api/term/stop") },
		},
		{
			mcpTool{"terminal_open",
				"在独立的桌面窗口里打开某个运行配置的终端（工作目录 = 配置的项目目录）。需要本机有桌面会话。",
				newSchema(map[string]mcpProperty{"id": argID}, "id")},
			func(a map[string]interface{}) (string, error) { return simplePost(a, "/api/openterminal") },
		},
		{
			mcpTool{"config_get", "读取全部运行配置（launcher.json 全文）：id、名称、分组、运行方式、exe/args、工作目录、环境变量、是否启用、是否自动重启。",
				newSchema(nil)},
			func(map[string]interface{}) (string, error) { return toolConfigGet() },
		},
		{
			mcpTool{"config_upsert",
				"新增或修改一条运行配置（按 id 匹配：存在则原位替换，否则新增）。id 留空由启动器分配，返回的配置里有最终 id。" +
					"component 字段：id / name(必填) / group / enabled / exe(必填，如 cmd、go、python) / args(如 \"/c go run ./cmd\") / workDir / " +
					"env(KEY=VALUE 数组，\"KEY=\" 表示删除该变量) / autoRestart / shell(cmd|powershell|pwsh，内嵌终端用) / " +
					"kind+target+script+extraArgs(编辑弹窗的结构化视图，可省略)。修改不影响正在运行的进程，下次启动才生效。",
				newSchema(map[string]mcpProperty{
					"component": mcpProperty{"object", "运行配置对象（字段见工具描述）", nil},
				}, "component")},
			toolConfigUpsert,
		},
		{
			mcpTool{"config_remove", "删除一条运行配置（若在运行会先停掉）。",
				newSchema(map[string]mcpProperty{"id": argID}, "id")},
			toolConfigRemove,
		},
		{
			mcpTool{"config_save",
				"整体替换全部运行配置（覆盖保存）。删除/改单条请优先用 config_upsert / config_remove，避免覆盖掉别处的改动。",
				newSchema(map[string]mcpProperty{
					"components": mcpProperty{"array", "运行配置对象数组（字段同 config_upsert 的 component）", nil},
				}, "components")},
			toolConfigSave,
		},
		{
			mcpTool{"fs_list_dirs", "浏览目录：列出 path 下的子目录（选「项目目录」用）；path 留空列出本机全部盘符。",
				newSchema(map[string]mcpProperty{"path": argPath})},
			func(a map[string]interface{}) (string, error) {
				return listFS("/api/fs/dirs", argStr(a, "path"), "")
			},
		},
		{
			mcpTool{"fs_list_entries",
				"浏览目录与文件：列出 path 下的子目录 + 指定扩展名的文件（选 .go 文件等用）；path 留空列出本机全部盘符。",
				newSchema(map[string]mcpProperty{
					"path": argPath,
					"ext":  mcpProperty{"string", "文件扩展名过滤，如 .go；留空只列目录", nil},
				})},
			func(a map[string]interface{}) (string, error) {
				return listFS("/api/fs/entries", argStr(a, "path"), argStr(a, "ext"))
			},
		},
	}
}

// ============================================================ 参数工具

func argStr(args map[string]interface{}, key string) string {
	if args == nil {
		return ""
	}
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func argInt(args map[string]interface{}, key string) int {
	if args == nil {
		return 0
	}
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	}
	return 0
}

func clampInt(n, lo, hi int) int {
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}

func requireID(args map[string]interface{}) (string, error) {
	id := argStr(args, "id")
	if id == "" {
		return "", fmt.Errorf("缺少参数 id")
	}
	return id, nil
}

func prettyJSON(v interface{}) string {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(data)
}

// ============================================================ 工具实现

var mcpClient *launcherClient

func simplePost(args map[string]interface{}, path string) (string, error) {
	body := map[string]interface{}{}
	if args != nil {
		for _, k := range []string{"id", "data"} {
			if v, ok := args[k]; ok {
				body[k] = v
			}
		}
	}
	var out map[string]string
	if err := mcpClient.post(path, body, &out); err != nil {
		return "", err
	}
	return out["message"], nil
}

func toolInfo() (string, error) {
	// build-info 里 build 是字符串、port 是数字，按通用 map 解（按 map[string]string 解会因类型不符整段失败）
	var info map[string]interface{}
	if err := mcpClient.get("/api/build-info", &info); err != nil {
		return "", err
	}
	var path map[string]string
	if err := mcpClient.get("/api/config-path", &path); err != nil {
		return "", err
	}
	return fmt.Sprintf("启动器在线: %s\n构建时间: %v\n监听端口: %v\n配置文件: %s\n运行配置数量: 见 config_get",
		mcpClient.base, info["build"], info["port"], path["path"]), nil
}

func toolStatus(args map[string]interface{}) (string, error) {
	var rows []StatusRow
	if err := mcpClient.get("/api/status", &rows); err != nil {
		return "", err
	}
	if id := argStr(args, "id"); id != "" {
		for _, r := range rows {
			if r.ID == id {
				return prettyJSON(r), nil
			}
		}
		return "", fmt.Errorf("配置 %q 不存在", id)
	}
	var sb strings.Builder
	sb.WriteString("状态                      pid  重启  配置\n")
	for _, r := range rows {
		sb.WriteString(fmt.Sprintf("%-24s %5d %5d  %s (%s)\n", r.Status, r.PID, r.Restarts, r.ID, r.Name))
		if r.ExitInfo != "" {
			sb.WriteString("    " + r.ExitInfo + "\n")
		}
	}
	return sb.String(), nil
}

func toolLogTail(args map[string]interface{}) (string, error) {
	id, err := requireID(args)
	if err != nil {
		return "", err
	}
	after := int64(argInt(args, "after_seq"))
	waitMs := clampInt(argInt(args, "wait_ms"), 0, 25000)
	followMs := clampInt(argInt(args, "follow_ms"), 0, 120000)
	maxLines := argInt(args, "max_lines")
	if maxLines <= 0 {
		maxLines = 400
	}
	if maxLines > 5000 {
		maxLines = 5000
	}

	var lines []LogLine
	deadline := time.Now().Add(time.Duration(followMs) * time.Millisecond)
	for {
		w := waitMs
		if followMs > 0 {
			// 跟随模式：每轮最多等到总时长用完
			remain := time.Until(deadline).Milliseconds()
			if remain <= 0 {
				break
			}
			w = int(clampInt(int(remain), 1, 25000))
		}
		var chunk []LogLine
		q := url.Values{"id": {id}, "after": {strconv.FormatInt(after, 10)}, "waitMs": {strconv.Itoa(w)}}
		if err := mcpClient.get("/api/logbacklog?"+q.Encode(), &chunk); err != nil {
			return "", err
		}
		lines = append(lines, chunk...)
		if n := len(chunk); n > 0 {
			after = chunk[n-1].Seq
		}
		if followMs == 0 || len(lines) >= maxLines {
			break
		}
	}

	next := after
	sb := strings.Builder{}
	if len(lines) == 0 {
		return fmt.Sprintf("无新日志（next_seq=%d）", next), nil
	}
	dropped := 0
	if len(lines) > maxLines {
		dropped = len(lines) - maxLines
		lines = lines[len(lines)-maxLines:]
	}
	if dropped > 0 {
		sb.WriteString(fmt.Sprintf("…（省略最早的 %d 行）\n", dropped))
	}
	for _, l := range lines {
		sb.WriteString(l.Ts + " " + l.Text + "\n")
	}
	sb.WriteString(fmt.Sprintf("--- %d 行，next_seq=%d（续读传 after_seq=%d）", len(lines), next, next))
	return sb.String(), nil
}

func toolTerminalRun(args map[string]interface{}) (string, error) {
	id, err := requireID(args)
	if err != nil {
		return "", err
	}
	command := strings.TrimSpace(argStr(args, "command"))
	if command == "" {
		return "", fmt.Errorf("缺少参数 command")
	}
	req := map[string]interface{}{"id": id, "command": command}
	// 工具参数对外用 snake_case；启动器接口的字段是 camelCase（termRunRequest 的 json 标签）。
	// ★两边名字曾不一致（timeout_ms ≠ timeoutMs），参数被服务端静默忽略、一直按默认 20 秒超时。
	for k, api := range map[string]string{"timeout_ms": "timeoutMs", "quiet_ms": "quietMs"} {
		if v := argInt(args, k); v > 0 {
			req[api] = v
		}
	}
	var res termRunResult
	if err := mcpClient.post("/api/term/run", req, &res); err != nil {
		return "", err
	}
	out := strings.TrimRight(res.Output, "\n")
	var notes []string
	if res.TimedOut {
		notes = append(notes, "已到 timeout_ms 上限被截断（命令可能仍在运行）")
	}
	if res.ShellExited {
		notes = append(notes, "shell 在执行期间退出")
	}
	if res.Truncated {
		notes = append(notes, "输出超过长度上限被截断")
	}
	if res.Overflow {
		notes = append(notes, "输出缓冲溢出，内容可能不完整")
	}
	if len(notes) > 0 {
		if out != "" {
			out += "\n"
		}
		out += "⚠ " + strings.Join(notes, "；")
	}
	if out == "" {
		out = "（命令无输出）"
	}
	return out, nil
}

func toolTerminalRead(args map[string]interface{}) (string, error) {
	id, err := requireID(args)
	if err != nil {
		return "", err
	}
	maxChars := argInt(args, "max_chars")
	if maxChars <= 0 {
		maxChars = 8000
	}
	if maxChars > 200000 {
		maxChars = 200000
	}
	var out struct {
		Backlog string `json:"backlog"`
	}
	if err := mcpClient.post("/api/term/ensure", map[string]string{"id": id}, &out); err != nil {
		return "", err
	}
	text := strings.TrimRight(stripANSI(out.Backlog), "\n")
	if rs := []rune(text); len(rs) > maxChars {
		text = "…（前面省略）\n" + string(rs[len(rs)-maxChars:])
	}
	if text == "" {
		text = "（终端暂无输出）"
	}
	return text, nil
}

func listFS(path, p, ext string) (string, error) {
	q := url.Values{"path": {p}}
	if ext != "" {
		q.Set("ext", ext)
	}
	var res fsResult
	if err := mcpClient.get(path+"?"+q.Encode(), &res); err != nil {
		return "", err
	}
	var sb strings.Builder
	if res.Path != "" {
		sb.WriteString("当前: " + res.Path + "\n")
		if res.Parent != "" {
			sb.WriteString("上级: " + res.Parent + "\n")
		}
	}
	for _, d := range res.Dirs {
		switch {
		case d.Drive:
			sb.WriteString("[盘符] " + d.Path + "\n")
		case d.File:
			sb.WriteString("[文件] " + d.Path + "\n")
		default:
			sb.WriteString("[目录] " + d.Path + "\n")
		}
	}
	if len(res.Dirs) == 0 {
		sb.WriteString("（空）")
	}
	return sb.String(), nil
}

// ============================================================ 配置增删改

func toolConfigGet() (string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	return prettyJSON(cfg.Components), nil
}

func loadConfig() (*Config, error) {
	var cfg Config
	if err := mcpClient.get("/api/config", &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func toolConfigUpsert(args map[string]interface{}) (string, error) {
	raw, ok := args["component"]
	if !ok {
		return "", fmt.Errorf("缺少参数 component")
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return "", err
	}
	var comp Component
	if err := json.Unmarshal(data, &comp); err != nil {
		return "", fmt.Errorf("component 不是合法的运行配置对象: %v", err)
	}
	comp.ID = strings.TrimSpace(comp.ID)
	rawKeys := map[string]interface{}{}
	if m, ok := raw.(map[string]interface{}); ok {
		rawKeys = m // 入参里实际出现了哪些键（区分"没传"和"传了 false"）
	}
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	// 读-改-写：与网页端「保存」同一落盘接口，老配置没有的结构化字段原样保留
	replaced := false
	for i, c := range cfg.Components {
		if c.ID != comp.ID {
			continue
		}
		mergeComp(c, &comp, rawKeys)
		cfg.Components[i] = c
		replaced = true
		break
	}
	if !replaced { // 新增才要求必填项；修改是局部更新，没带的字段保持原值
		if strings.TrimSpace(comp.Name) == "" {
			return "", fmt.Errorf("component.name 不能为空")
		}
		if strings.TrimSpace(comp.Exe) == "" {
			return "", fmt.Errorf("component.exe 不能为空（真正执行的程序，如 cmd / go / python）")
		}
		if comp.ID == "" {
			comp.ID = "comp-" + strconv.FormatInt(time.Now().UnixNano(), 10)
		}
		cfg.Components = append(cfg.Components, &comp)
	}
	if err := mcpClient.post("/api/save", map[string]interface{}{"components": cfg.Components}, nil); err != nil {
		return "", err
	}
	saved, err := loadConfig()
	if err != nil {
		return "", err
	}
	for _, c := range saved.Components {
		if c.ID == comp.ID {
			action := "已新增"
			if replaced {
				action = "已修改"
			}
			return action + "运行配置 " + c.ID + "：\n" + prettyJSON(c), nil
		}
	}
	return "已保存（未回读到 " + comp.ID + "，请用 config_get 确认）", nil
}

// mergeComp 用入参覆盖已有配置里"入参显式带了"的字段。修改是局部更新：整对象替换会把
// 入参里没带的字段清空（比如只改名字却把 env / autoRestart 抹掉），所以逐字段合并：
//   - 字符串：非空才覆盖（空串视为"没传"；清空某字段请用 config_save 整表保存）；
//   - 布尔 enabled / autoRestart、env：只有入参 JSON 里出现了这个键才覆盖——
//     布尔值解到结构体后"没传"和"传了 false"都是 false，不看原始键就无法区分，
//     否则只改个名字会把一条已启用的配置悄悄变成未启用。
func mergeComp(dst, src *Component, rawKeys map[string]interface{}) {
	if src.Name != "" {
		dst.Name = src.Name
	}
	if src.Group != "" {
		dst.Group = src.Group
	}
	if src.Shell != "" {
		dst.Shell = src.Shell
	}
	for _, p := range []struct {
		dst *string
		src string
	}{
		{&dst.Kind, src.Kind}, {&dst.RunKind, src.RunKind}, {&dst.Target, src.Target},
		{&dst.Script, src.Script}, {&dst.ExtraArgs, src.ExtraArgs},
		{&dst.Exe, src.Exe}, {&dst.Args, src.Args}, {&dst.WorkDir, src.WorkDir},
	} {
		if p.src != "" {
			*p.dst = p.src
		}
	}
	if _, ok := rawKeys["enabled"]; ok {
		dst.Enabled = src.Enabled
	}
	if _, ok := rawKeys["autoRestart"]; ok {
		dst.AutoRestart = src.AutoRestart
	}
	if _, ok := rawKeys["env"]; ok && src.Env != nil {
		dst.Env = src.Env
	}
}

func toolConfigRemove(args map[string]interface{}) (string, error) {
	id, err := requireID(args)
	if err != nil {
		return "", err
	}
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	kept := make([]*Component, 0, len(cfg.Components))
	found := false
	for _, c := range cfg.Components {
		if c.ID == id {
			found = true
			continue
		}
		kept = append(kept, c)
	}
	if !found {
		return "", fmt.Errorf("配置 %q 不存在", id)
	}
	if len(kept) == 0 {
		return "", fmt.Errorf("不能删除最后一条运行配置（启动器要求至少保留一条）")
	}
	if err := mcpClient.post("/api/save", map[string]interface{}{"components": kept}, nil); err != nil {
		return "", err
	}
	return "已删除运行配置 " + id + "（若在运行已先停止）", nil
}

func toolConfigSave(args map[string]interface{}) (string, error) {
	raw, ok := args["components"]
	if !ok {
		return "", fmt.Errorf("缺少参数 components")
	}
	var out map[string]string
	if err := mcpClient.post("/api/save", map[string]interface{}{"components": raw}, &out); err != nil {
		return "", err
	}
	return out["message"], nil
}
