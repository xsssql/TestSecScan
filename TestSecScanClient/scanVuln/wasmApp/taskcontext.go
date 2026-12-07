package wasmApp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/tetratelabs/wazero/api"
)

// ============================================================
// 任务级环境事实（2026-09-26 插件化改造新增，通用能力、非外部工具专属）
//
// app_task_env(taskIde) 给 wasm 插件返回「当前任务」的运行环境事实：
//   - 目标清单：去重域名 / 去重 URL（宿主落盘为两个清单文件，供外部工具 -l/-iL 引用；
//     大列表不进 wasm 线性内存，避免超大任务的内存压力）；
//   - 结果输出目录：本任务专属目录（位于**插件沙箱内** data/ext-results/<taskIde>/，
//     外部工具以绝对路径写结果、插件用 app_read_file/app_list_dir 以相对路径收集）；
//   - 路径锚点：插件根目录 / 工具目录（命令模板占位符展开需要绝对路径，wasm 自己拿不到）；
//   - 运行时环境：python / java 可执行文件（「设置→高级设置→外部工具环境」下发的
//     路径优先，找不到时回退 PATH 裸名——与 app_exec_tool/app_spawn_tool 同口径）；
//   - 节点与任务标识：nodeUuid/nodeName/taskName（多节点/多任务区分输出用）。
//
// 安全边界：输出目录与目标清单全部落在插件沙箱内（safeJoin 校验）；任务名/节点名
// 只是展示性事实，不含凭据。目录清理：每次调用顺手清理 48h 前的旧任务结果目录，
// 防止长期运行把磁盘占满。
// ============================================================

const (
	taskEnvTargetsStale = 48 * time.Hour // 旧任务结果目录清理阈值
)

// taskEnvResult app_task_env 返回（JSON）
type taskEnvResult struct {
	TaskIde   string `json:"taskIde"`
	TaskName  string `json:"taskName"`
	NodeUuid  string `json:"nodeUuid"`
	NodeName  string `json:"nodeName"`
	Domain    string `json:"domain"`    // 主目标域名（第一个去重域名）
	TargetURL string `json:"targetUrl"` // 第一个去重 URL（含协议，无则 http:// 前缀补齐）

	DomainsFile  string `json:"domainsFile"`  // 去重域名清单文件绝对路径（每行一个）
	URLsFile     string `json:"urlsFile"`     // 去重 URL 清单文件绝对路径（每行一个）
	OutputDir    string `json:"outputDir"`    // 本任务结果输出目录绝对路径（宿主已创建）
	OutputDirRel string `json:"outputDirRel"` // 同上，相对插件目录（app_read_file/app_list_dir 用）

	PluginDir string `json:"pluginDir"` // 插件根目录绝对路径
	ToolsDir  string `json:"toolsDir"`  // 插件工具目录绝对路径（pluginDir/tools）

	Python string `json:"python"` // python 可执行文件（外部工具环境→PATH）
	Java   string `json:"java"`   // java 可执行文件（外部工具环境→PATH）

	// SecTestProxy 本任务「安全测试代理设置」地址（http/https/socks5://host:port，未配置为空）。
	// 2026-09-27 新增：外部工具插件需要「与任务扫描走同一个上游代理」时用（占位符 {sec_proxy}），
	// 与任务自身 POC/爬虫扫描取的是同一个字段（节点本地任务配置缓存）。
	SecTestProxy string `json:"secTestProxy"`
}

// taskTargets 本任务的去重目标（URL / 域名）
type taskTargets struct {
	Domains []string
	URLs    []string
}

// collectTaskTargets 从内存被动流量表取本任务数据包，去重出域名与 URL 清单
// （与原内置引擎同口径：URL 缺协议时按 http://+域名 补齐）
func collectTaskTargets(taskIde string) taskTargets {
	out := taskTargets{Domains: []string{}, URLs: []string{}}
	conf.L.Lock()
	capMap := conf.GConf.PassiveTraffic[taskIde]
	packs := make([]*conf.HttpCapturedFlow, 0, len(capMap.AllHttpCap))
	packs = append(packs, capMap.AllHttpCap...)
	conf.L.Unlock()

	dset := make(map[string]bool, 16)
	uset := make(map[string]bool, 256)
	for _, f := range packs {
		if f == nil {
			continue
		}
		u := strings.TrimSpace(f.URL)
		if u != "" && !strings.HasPrefix(strings.ToLower(u), "http://") && !strings.HasPrefix(strings.ToLower(u), "https://") {
			u = "http://" + strings.TrimSpace(f.Domain) + u
		}
		if u != "" && !uset[u] {
			uset[u] = true
			out.URLs = append(out.URLs, u)
		}
		d := strings.TrimSpace(f.Domain)
		if d != "" && !dset[d] {
			dset[d] = true
			out.Domains = append(out.Domains, d)
		}
	}
	sort.Strings(out.Domains)
	sort.Strings(out.URLs)
	return out
}

// cleanupStaleTaskDirs 清理 data/ext-results/ 下长期未活动的旧任务目录（防磁盘占满）
func cleanupStaleTaskDirs(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-taskEnvTargetsStale)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		full := filepath.Join(root, e.Name())
		var latest int64
		_ = filepath.Walk(full, func(_ string, info os.FileInfo, err error) error {
			if err == nil && info != nil && info.ModTime().Unix() > latest {
				latest = info.ModTime().Unix()
			}
			return nil
		})
		if latest > 0 && time.Unix(latest, 0).Before(cutoff) {
			_ = os.RemoveAll(full)
		}
	}
}

// taskEnvInfo 组装任务环境事实：建结果目录、写目标清单、解析运行时路径。
// 任务数据缺失（taskIde 无流量）也返回其余字段——清单文件为空文件。
func (m *PluginManager) taskEnvInfo(p *Plugin, taskIde string) taskEnvResult {
	out := taskEnvResult{
		TaskIde:   taskIde,
		NodeUuid:  conf.GConf.UUID,
		NodeName:  conf.GetYamlStr("scan.NodeName", ""),
		PluginDir: p.Dir,
		ToolsDir:  filepath.Join(p.Dir, "tools"),
	}
	// 生效值（显式配置 ∪ 自动探测，2026-10-19）：用户没手填路径时也给出可用的绝对路径，
	// 插件拿到的 app_task_env.python/java 从"裸名"变成真实路径，不必依赖节点进程的 PATH。
	env := m.EffectiveToolEnv()
	out.Python = resolveRuntimePath(&env, "python", []string{"python.exe", "python3.exe", "python.bat", "python", "python3"})
	out.Java = resolveRuntimePath(&env, "java", []string{"java.exe", "java"})

	// 任务名与「安全测试代理设置」（运行中任务表里有配置；取不到留空）
	conf.LTask.Lock()
	if info, ok := conf.GConf.TaskRun[taskIde]; ok {
		out.TaskName = info.Config.TaskName
		out.SecTestProxy = strings.TrimSpace(info.Config.SecTestProxyAddress)
	}
	conf.LTask.Unlock()

	// 目标清单与结果目录（都在插件沙箱内；目录名确定为 <taskIde>，幂等——
	// 任务内多次调用返回同一目录，收集阶段才能拿到启动时写的结果文件）
	relDir := filepath.Join("data", "ext-results", sanitizePathSeg(taskIde))
	outDir := filepath.Join(p.Dir, relDir)
	out.OutputDirRel = filepath.ToSlash(relDir)
	if err := os.MkdirAll(outDir, 0o755); err == nil {
		out.OutputDir = outDir
		targets := collectTaskTargets(taskIde)
		if len(targets.Domains) > 0 {
			out.Domain = targets.Domains[0]
		}
		if len(targets.URLs) > 0 {
			out.TargetURL = targets.URLs[0]
		}
		out.DomainsFile = filepath.Join(outDir, "targets-domains.txt")
		out.URLsFile = filepath.Join(outDir, "targets-urls.txt")
		_ = os.WriteFile(out.DomainsFile, []byte(strings.Join(targets.Domains, "\n")), 0o644)
		_ = os.WriteFile(out.URLsFile, []byte(strings.Join(targets.URLs, "\n")), 0o644)
		// 顺手清理旧任务结果目录（幂等目录名下同任务重跑文件会累积，靠任务侧 mtime 过滤去重）
		go cleanupStaleTaskDirs(filepath.Dir(outDir))
	}
	return out
}

// sanitizePathSeg 任务 Ide 充当目录名前的净化（防路径分隔符/穿越）
func sanitizePathSeg(seg string) string {
	seg = strings.TrimSpace(seg)
	replaced := strings.Map(func(r rune) rune {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|', ' ':
			return '_'
		}
		return r
	}, seg)
	if replaced == "" || replaced == "." || replaced == ".." {
		return "task"
	}
	return replaced
}

// resolveRuntimePath 在外部工具环境目录里找可执行文件；找不到回退裸名（走 PATH）
func resolveRuntimePath(env *ToolEnv, runtimeName string, candidates []string) string {
	if env != nil {
		dir := ""
		switch runtimeName {
		case "python":
			dir = strings.TrimSpace(env.PythonPath)
		case "java":
			dir = strings.TrimSpace(env.JavaPath)
		}
		if dir != "" {
			for _, name := range candidates {
				cand := filepath.Join(dir, name)
				if st, err := os.Stat(cand); err == nil && !st.IsDir() {
					return cand
				}
			}
		}
	}
	return runtimeName
}

// hostTaskEnv app_task_env(taskIde) → taskEnvResult JSON
func hostTaskEnv(env *hostEnv) func(ctx context.Context, m api.Module, tp, tl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, tp, tl, op, oc uint32) uint32 {
		taskIde := readWasmString(m, tp, tl)
		out, _ := json.Marshal(env.manager.taskEnvInfo(env.plugin, taskIde))
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}
