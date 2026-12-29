package scanVuln

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/gopoc"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	"github.com/TestSecScanClient/scanVuln/wasmScan"
	T "github.com/xsssql/tools/tools"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

// TaskManager 全局任务管理器（单例）
// 核心改动：TasksCancel 改为 map[TaskIde][]CancelFunc
// 一个 TaskIde 对应该任务启动的所有 goroutine 的 cancel
type TaskManager struct {
	// TasksCancel: key1 是 TaskIde, key2 是 goroutine 的唯一自增 ID (uint64)
	TasksCancel map[string]map[uint64]context.CancelFunc
	// 自增 ID 计数器，防止冲突
	idCounter uint64
	mu        sync.RWMutex
}

var GlobalTaskManager = &TaskManager{
	TasksCancel: make(map[string]map[uint64]context.CancelFunc),
}

// Register 注册一个 goroutine 的 cancel，绑定到 TaskIde，并返回一个唯一的 uint64 ID
func (m *TaskManager) Register(taskIde string, cancel context.CancelFunc) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 如果该任务的二级 map 还不存在，先初始化
	if _, exists := m.TasksCancel[taskIde]; !exists {
		m.TasksCancel[taskIde] = make(map[uint64]context.CancelFunc)
	}

	m.idCounter++
	id := m.idCounter

	m.TasksCancel[taskIde][id] = cancel
	return id
}

// Unregister goroutine 正常结束后，通过唯一的 uint64 ID 精准移除自己
// 【替代了旧的 Unregister(taskIde string, idx int)】
func (m *TaskManager) Unregister(taskIde string, id uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	subMap, exists := m.TasksCancel[taskIde]
	if !exists {
		return
	}

	// 精准删除 map 中的键值对，再也没有并发索引漂移和数组越界风险
	delete(subMap, id)

	// 如果该任务下所有的 goroutine 都结束了，把一级的 map key 也清理掉，防止内存泄漏
	if len(subMap) == 0 {
		delete(m.TasksCancel, taskIde)
	}
}

// Cancel 取消某个任务下的所有 goroutine
func (m *TaskManager) Cancel(taskIde string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if subMap, exists := m.TasksCancel[taskIde]; exists {
		for _, cancel := range subMap {
			if cancel != nil {
				cancel()
			}
		}
		// 广播取消后，直接整包移除该任务
		delete(m.TasksCancel, taskIde)
	}
}

// CancelAll 取消所有任务的所有协程
func (m *TaskManager) CancelAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for taskIde, subMap := range m.TasksCancel {
		for _, cancel := range subMap {
			if cancel != nil {
				cancel()
			}
		}
		delete(m.TasksCancel, taskIde)
	}
}

// taskStatusApplyWaitTimeout 节点等待「任务执行真正退出」的上限。
// 需小于控制器侧 pendingActionTimeout（60s），保证正常路径下回执先于控制器超时到达。
const taskStatusApplyWaitTimeout = 45 * time.Second

// ModifyTaskType 修改扫描任务状态
//
// 2026-10-21 起：收到 0=已停止 / 3=暂停扫描 后，不再固定 sleep 5 秒删 TaskRun，
// 而是异步等待本次任务执行函数（QueueTaskInit）彻底退出，再回 TaskStatusApplyReport。
// 控制器只有收到回执才把任务状态落成 3/0 —— GUI「暂停/停止指令下发中」与日志流由此对齐。
func ModifyTaskType(conn net.Conn, tcpData conf.TcpDataType) {
	var newTask conf.ModifyTaskStatusScanNode
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &newTask)
	if err != nil {
		//修改任务状态解析Json数据[%s]错误: %v
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.ModifyTaskType-01"}, "", T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}
	//任务状态 0=已停止 1=等待调度 2=正在扫描 3=暂停扫描 4=扫描完成 5=正在排队 6=扫描异常 7=已取消
	conf.LTask.Lock()
	task := conf.GConf.TaskRun[newTask.TaskIde]
	taskUpdated := task.Config.TaskIde != ""
	if taskUpdated {
		// 修正：此前无条件写 0，暂停（3）也被节点记成已停止，任务日志结果判定跟着错。
		task.Config.TaskStatus = newTask.TaskStatus
		conf.GConf.TaskRun[newTask.TaskIde] = task
	}

	conf.LTask.Unlock()

	if taskUpdated {
		//用户申请扫描节点修改任务[%s]状态为[%s]
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.ModifyTaskType-02"}, "", newTask.TaskIde, common.TaskStatusText(task.Config.TaskStatus))
	}

	switch newTask.TaskStatus {
	case 0: //任务状态修改为 已停止
		if task.Config.TaskIde != "" {
			//取消正在运行的任务
			GlobalTaskManager.Cancel(newTask.TaskIde)
		}
		//2026-09-20：同时置"已停止"标记，供 QueueTaskInit 阶段的自动化爬虫提前退出
		//（此刻扫描还没开始，GlobalTaskManager 里没有取消函数可取消）
		MarkTaskStopped(newTask.TaskIde)
		//用户申请扫描节点任务[%s]状态为停止,已发送停止信号
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.ModifyTaskType-03"}, "", newTask.TaskIde)
		go waitTaskExecutionAndReport(newTask, tcpData.Command4Str)
	case 3: //任务状态修改为 暂停扫描
		if task.Config.TaskIde != "" {
			//取消正在运行的任务
			GlobalTaskManager.Cancel(newTask.TaskIde)
		}
		//2026-09-20：同"已停止"，暂停也要能打断自动化爬虫
		MarkTaskStopped(newTask.TaskIde)
		//用户申请扫描节点任务[%s]状态为暂停,已发送暂停信号
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.ModifyTaskType-04"}, "", newTask.TaskIde)
		go waitTaskExecutionAndReport(newTask, tcpData.Command4Str)
	}
}

// waitTaskExecutionAndReport 等任务执行彻底退出后回执控制器，并清理本节点 TaskRun 条目。
//
// 等待范围覆盖 QueueTaskInit 全程（预清理、爬虫、扫描协程、收尾钩子、任务日志上报），
// 因此回执到达时节点**不可能再产生该任务的新日志** —— 控制器收到才落 3/0。
func waitTaskExecutionAndReport(req conf.ModifyTaskStatusScanNode, replyTo string) {
	applied := WaitTaskExecution(req.TaskIde, taskStatusApplyWaitTimeout)
	if !applied {
		//任务[%s]等待扫描执行退出超时(%s)，仍回报状态变更结果
		conf.LogWarn(conf.LogOption{TargetUUID: replyTo, LangKey: "scan.ModifyTaskType-05"}, "", req.TaskIde, taskStatusApplyWaitTimeout)
	}

	// 清理运行态配置。只删"仍是本次目标状态"的条目：若期间控制器又下发了新一轮
	// QueueTask（Config.TaskStatus 被改成 2/5），说明任务已重新开始，不能误删。
	conf.LTask.Lock()
	if run, ok := conf.GConf.TaskRun[req.TaskIde]; ok && run.Config.TaskStatus == req.TaskStatus {
		delete(conf.GConf.TaskRun, req.TaskIde)
	}
	conf.LTask.Unlock()

	rep := conf.TaskStatusApplyReport{
		TaskIde:    req.TaskIde,
		RequestId:  req.RequestId,
		NodeUUID:   conf.GConf.UUID,
		TaskStatus: req.TaskStatus,
		Applied:    applied,
		Timeout:    !applied,
	}
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	// 控制器通道：一级 scan，二级 TaskStatusApplyReport（与其它节点上报一致）
	if err := conf.Call.SendTcpDataJson(nil, "scan", "TaskStatusApplyReport", replyTo, "", "TaskStatusApplyReport", rep); err != nil {
		//上报任务[%s]状态变更结果失败: %v
		conf.LogError(conf.LogOption{TargetUUID: replyTo, LangKey: "scan.ModifyTaskType-06"}, "", req.TaskIde, err)
	}
}

// DirScanLevels 目录扫描（TestDepth=single-dir）要逐级探测的**目录清单**：域名根 + 选中 URL 的各段目录，自顶向下。
//
// 口径与 ConvertPackByDepth 的 single-dir 分支**完全一致**（那个函数就是照这份清单裂变流量包，
// 引擎侧 Scanner 也照这份清单逐级发请求 —— 两处必须同源，否则"派发裂变"与"引擎展开"会不一致）：
//
//	/app/index.php  → ["/", "/app/"]
//	/a/b/c.jsp      → ["/", "/a/", "/a/b/"]
//	/api/users      → ["/", "/api/", "/api/users/"]   （无扩展名的最后一段也当目录，沿用旧口径）
//	/ 、空          → ["/"]
//
// 尾部不会出现空串；URL 解析失败退回 ["/"]（等价于"不做目录前缀、只打主机根"）。
func DirScanLevels(rawURL string) []string {
	levels := []string{"/"}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return levels
	}
	p := u.EscapedPath()
	if p == "" || p == "/" {
		return levels
	}
	cur := ""
	for _, part := range strings.Split(strings.Trim(p, "/"), "/") {
		// 含点的一段视为文件名（index.php / a.jsp）：不再往下当目录
		if part == "" || strings.Contains(part, ".") {
			break
		}
		cur += "/" + part
		levels = append(levels, cur+"/")
	}
	return levels
}

// packAbsoluteURL 把流量包还原成完整地址 `scheme://host/path[?query]`。
//
// ★为什么需要（2026-12-26 用户报障，任务 t-3c8ad846）：被动抓包（mitmProxyClient）落库的包固定是
// **URL=纯路径（`/ping.php?host=1`）、Domain=`scheme://host`** 两个分开的字段。此前 ConvertPackByDepth
// 遇到"URL 没有 scheme/host"直接原样返回 ⇒ 域名扫描（single-domain）的包**从未收敛成 `scheme://host/`**，
// 同一主机的每个 URL 各算一个 Hash（`GET|/ping.php|query:host` vs `GET|/111111/style.css`），
// 分发去重全部落空：每个 single-domain POC 被投递 N 次（N=同主机选中 URL 数），而 yaml 引擎
// 实际每次都打主机根 —— 用户在 Burp 里看到同一 POC 的同一地址被请求了两遍。
//
// 口径：
//   - URL 已是完整地址（GUI 手填 `http://host/`）⇒ 原样返回；
//   - URL 是纯路径 ⇒ 用 Domain 补主机；Domain 不带 scheme（历史/第三方数据）时按 TLS 标记补 http/https。
//   - 定位不到主机 ⇒ 返回空串（调用方原样返回原包）。
func packAbsoluteURL(pack conf.HttpCapturedFlow) string {
	rawURL := strings.TrimSpace(pack.URL)
	if rawURL == "" {
		rawURL = "/"
	}
	if u, err := url.Parse(rawURL); err == nil && u.Scheme != "" && u.Host != "" {
		return rawURL
	}
	domain := common.NormalizeWSScheme(strings.TrimSpace(pack.Domain))
	if domain == "" {
		return ""
	}
	if !strings.Contains(domain, "://") {
		scheme := "http"
		switch strings.ToLower(strings.TrimSpace(pack.TLS)) {
		case "https", "tls":
			scheme = "https"
		}
		domain = scheme + "://" + strings.TrimRight(domain, "/")
	}
	if !strings.HasPrefix(rawURL, "/") {
		rawURL = "/" + rawURL
	}
	return strings.TrimRight(domain, "/") + rawURL
}

// dispatchDedupKey 分发去重键（ForTaskStart 的 localProcessedHistory 用）。
//
// 常规：裁剪后包的结构 Hash（方法 | 路径 | 参数名，**不含请求头与参数值**——同 URL 同参数名、值不同视为同一目标）。
// yaml + single-dir 例外：这类模版在派发侧**不裂变**（目录层级由 yaml 引擎按 URL 逐级展开），
// 包里仍带着原始路径，若按路径算 Hash，`/ping.php` 与 `/aaa/bbb.php` 这种"裂出来层级完全相同
// （都只有域名根）"的包会各投一次、域名根被引擎重复探测 ⇒ 改按「主机 + 逐级目录清单」去重。
func dispatchDedupKey(targetPack conf.HttpCapturedFlow, poc conf.VulnFormYaml) string {
	if strings.TrimSpace(poc.TestDepth) == "single-dir" && !isNonYamlPoc(poc.PocType) && poc.PrivilegeVuln != 1 {
		u, err := url.Parse(packAbsoluteURL(targetPack))
		if err != nil || u.Scheme == "" || u.Host == "" {
			// 主机定位不到：退回原包 Hash（按 Domain 区分，2026-12-16 口径）
			return T.CalcRequestPackHash(targetPack.Method, targetPack.Domain+targetPack.URL,
				common.ParseHeaders(T.ToStr(targetPack.RequestHeadersRaw)), targetPack.RequestBody)
		}
		return "dirlevels:" + u.Scheme + "://" + u.Host + "|" + strings.Join(DirScanLevels(u.EscapedPath()), ",")
	}
	// Hash 输入纳入 Domain：URL 是纯路径时只看 URL 会让两个不同主机的包算出同一个 Hash（2026-12-16）。
	targetHashURL := targetPack.URL
	if !strings.Contains(targetHashURL, "://") && strings.TrimSpace(targetPack.Domain) != "" {
		targetHashURL = strings.TrimRight(strings.TrimSpace(targetPack.Domain), "/") + targetHashURL
	}
	return T.CalcRequestPackHash(
		targetPack.Method,
		targetHashURL,
		common.ParseHeaders(T.ToStr(targetPack.RequestHeadersRaw)),
		targetPack.RequestBody,
	)
}

// ConvertPackByDepth 根据漏洞要求 扫描深度 TestDepth 转换并生成新的流量包
// 注意：该函数会返回一个切片，因为 single-dir 模式下，一个 URL 会裂变为多个目录层级的包
//
// 各深度的产出：
//   - single-domain：1 个域名根包 `scheme://host/`（Body 清空）；若该包被 GUI 标记为「根域名」
//     （RootPath 非空，如 `/pass/`），则产出 `scheme://host/pass/`（见 rootDomain.go）
//   - single-dir   ：照 DirScanLevels 的清单裂变（域名根 + 各级目录，如 `/`、`/abc/`、`/abc/aaa/`）
//   - pack / 默认  ：1 个原包（不做任何转换）
//
// ⚠️ yaml 模版的 single-dir **不走这里**：派发侧用 ConvertPackByDepthForPoc，目录层级由 yaml 引擎
// 自己逐级展开（见 scanner.go）。本函数仍供 go/wasm 模版与工作量估算使用。
func ConvertPackByDepth(origPack conf.HttpCapturedFlow, depth string) []conf.HttpCapturedFlow {
	parsedURL, err := url.Parse(packAbsoluteURL(origPack))
	if err != nil {
		// 解析失败退回原包
		return []conf.HttpCapturedFlow{origPack}
	}
	// 主机定位不到（URL 是纯路径且 Domain 为空）⇒ 拼不出 `scheme://host/path`，原样返回，
	// 由引擎按 Flow 兜底判定目标。
	if parsedURL.Scheme == "" || parsedURL.Host == "" {
		return []conf.HttpCapturedFlow{origPack}
	}

	switch depth {
	case "single-domain":
		// 1. 转换为域名根格式：默认 `scheme://host/`；被 GUI 标记为「根域名」的行，
		//    根路径改为标记值（如 `http://a.com/pass/`，见 rootDomain.go）。
		//    未标记的包 RootPath 为空 ⇒ NormalizeRootPath 返回 "/"，行为与历史完全一致。
		rootPath := NormalizeRootPath(origPack.RootPath)
		domainURL := parsedURL.Scheme + "://" + parsedURL.Host + rootPath
		newPack := origPack
		newPack.URL = domainURL
		newPack.RootPath = rootPath
		newPack.RequestBody = []byte("") // 纯域名扫描一般清空 Body 和 Query
		return []conf.HttpCapturedFlow{newPack}

	case "single-dir":
		// 2. 目录级格式：域名根 + 各级目录（见 DirScanLevels 的口径）
		//
		// ★为什么把**根目录**也放进结果（2026-10-15）：目录扫描的请求地址 = ⟨目录⟩ + ⟨模版里的探测路径⟩。
		// 只列"选中 URL 的各级目录"时，选中 http://host/app/index.php 就只会探 /app/…，而"组件部署在
		// 主机根"（http://host/actuator/env 就能打到）恰恰是最常见的情况 ⇒ 白白漏检。加上根目录后语义是
		// "域名根 + 各级目录全都探一遍"，相对旧行为是**纯增量**（旧实现的 baseURL 丢掉 path，实际只探根）。
		//
		// 根包的 Body 保持原样（与旧实现"本来就是根目录"分支逐字一致），只有裂变出来的**目录包**清空 Body。
		dirPacks := make([]conf.HttpCapturedFlow, 0, 4)
		for _, dir := range DirScanLevels(origPack.URL) {
			newPack := origPack
			newPack.URL = parsedURL.Scheme + "://" + parsedURL.Host + dir
			if dir != "/" {
				newPack.RequestBody = []byte("") // 目录扫描清空 Body
			}
			dirPacks = append(dirPacks, newPack)
		}
		return dirPacks

	case "pack":
		fallthrough
	default:
		// 3. 完整包模式，不做任何转换
		return []conf.HttpCapturedFlow{origPack}
	}
}

// ConvertPackByDepthForPoc 按 **POC 类型** 决定派发侧是否做目录裂变（2026-10-15）。
//
//   - yaml 引擎模版（PocType 为 "yaml"/空 **且 PrivilegeVuln==0**）⇒ **不裂变**：目录层级由 yaml 引擎
//     自己逐级展开（scanner.go 的 dirScanPassLevels / buildPayloadPasses），派发侧再裂变会让同一层级被扫两遍。
//     ★顺带好处：GUI「测试验证」、AI `run_temp_poc`、VerifyVuln 这些**不走派发链**的入口
//     也拿到同样的目录覆盖（此前只有任务链路的裂变覆盖了层级）。
//   - go / wasm ⇒ 仍裂变：这两类模版不走 yaml 引擎（直接拿流量包跑），层级只能由派发侧给出。
//   - 特权模版（PrivilegeVuln==1）⇒ 仍裂变：特权检测器自成一派（privilegeVuln.go），
//     它**直接读流量包的 URL 路径**（flow.URL + flow.Domain 拼目标），不经过 yaml 引擎的趟模型。
//
// 注意：工作量估算 progressEstimate.distinctTargetsByDepth 固定用 ConvertPackByDepth ——
// 无论"引擎逐级展开"还是"派发侧裂变"，实际 HTTP 请求数都是 层级 × 步骤，两条路口径必须一致。
func ConvertPackByDepthForPoc(origPack conf.HttpCapturedFlow, poc conf.VulnFormYaml) []conf.HttpCapturedFlow {
	if strings.TrimSpace(poc.TestDepth) == "single-dir" &&
		!isNonYamlPoc(poc.PocType) && poc.PrivilegeVuln != 1 {
		return []conf.HttpCapturedFlow{origPack}
	}
	return ConvertPackByDepth(origPack, poc.TestDepth)
}

// isNonYamlPoc 非 yaml 引擎的模版类型（go 热加载 / wasm 插件），口径与 executeSinglePocScan 的分发一致
func isNonYamlPoc(pocType string) bool {
	t := strings.ToLower(strings.TrimSpace(pocType))
	return t == "go" || t == "wasm"
}

// StartScanPoc 启动Poc扫描入口
// StartScanPoc Web POC 扫描主入口。
// reportTaskEnd 收尾参数（2026-10-25，混合任务配套，见 CLAUDE.md 3.813）：
//
//	true  = 纯 Web 任务（现状）：扫描完成后本函数内 TaskScanEnd 上报收尾；
//	false = 混合任务（ScanCategory=web 且带 HostScanConf）：跳过收尾，由随后的
//	        RunHostScan（finishHostScan→TaskScanEnd）统一上报一次，避免双重收尾
//	        （控制器会把第二次完成上报当异常、任务级 AI 也会重复触发）。
func StartScanPoc(newTaskWebConf conf.NewWebScanTaskConfig, reportTaskEnd bool) {
	// 2026-10-21：收到暂停/停止后绝不进入扫描（覆盖"准备阶段就点停止"的窗口）。
	if IsTaskStopped(newTaskWebConf.TaskIde) {
		//任务[%s]已收到停止/暂停信号，跳过POC扫描
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.StartScanPoc-03"}, "",
			newTaskWebConf.TaskName, newTaskWebConf.TaskIde)
		return
	}
	newTaskWebConf.ScanStartTime = time.Now()
	newTaskWebConf.ScanProgress = "0"
	newTaskWebConf.Critical = 0
	newTaskWebConf.High = 0
	newTaskWebConf.Medium = 0
	newTaskWebConf.Low = 0
	newTaskWebConf.HttpRequest = 0

	//启动Web任务准备开始扫描 %s
	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.StartScanPoc-01"}, "", newTaskWebConf.TaskName, newTaskWebConf.TaskIde)

	DelHookScanTaskPack(newTaskWebConf.TaskIde)

	// ── 工具型检测插件（2026-09-26 插件化改造）──────────────────────────
	// sqlmap 检测已从内置引擎（sqlmapApp）改为**纯 wasm 应用插件**实现：
	// 插件在 应用_OnTaskStart 钩子里用 app_spawn_tool 拉起自带的 sqlmapapi.py，
	// 配置从插件自身 plugin.config.json（app_config）读取。任务启动侧无平台代码。

	conf.LTask.Lock()
	taskInfo := conf.GConf.TaskRun[newTaskWebConf.TaskIde]
	if taskInfo.ScanCompletedHash == nil {
		taskInfo.ScanCompletedHash = make(map[string]string)
	}

	taskInfo.Config = newTaskWebConf
	conf.GConf.TaskRun[newTaskWebConf.TaskIde] = taskInfo
	conf.LTask.Unlock()

	//2026-09-25：任务启动先按域名采样 404 基线（域名级 2 探测 + 数据包级 3 包×3 随机URL×带/去认证），
	//供全部漏洞上报路径做相似度误报闸门；必须在 ForTaskStart 分发扫描之前完成
	CollectTaskNotFoundBaselines(newTaskWebConf)

	// 基线采样期间没有可取消的扫描 ctx，期间收到的暂停/停止只能靠标记拦截。
	if IsTaskStopped(newTaskWebConf.TaskIde) {
		//任务[%s]在404基线采样后收到停止/暂停信号，跳过POC扫描
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.StartScanPoc-04"}, "",
			newTaskWebConf.TaskName, newTaskWebConf.TaskIde)
		return
	}

	//ForTaskStart 循环所有被动流量数据包启动单个数据包POC扫描功能
	ForTaskStart(newTaskWebConf)

	// 耗时对比命中：先不急着上报。任务扫描结束、扫描负载停下后，等满 30 秒再原样复验一次，
	// 仍命中才上报（2026-10-22，见 timeReconfirm.go）。
	if !IsTaskStopped(newTaskWebConf.TaskIde) {
		ReconfirmTimeBasedCandidates(newTaskWebConf.TaskIde, newTaskWebConf)
	}

	// 2026-10-21：被用户暂停/停止打断的任务**不得**再上报 TaskScanCompleted —
	// 控制器已把它移出扫描队列，收到完成上报只会打一条"队列里没有该任务"的错误日志，
	// 并可能把用户主动暂停误判成正常完成。进度已经由周期上报落库，无需这里补报。
	// 2026-10-25 混合任务（reportTaskEnd=false）：Web 阶段不上报——主机阶段结束后由
	// finishHostScan 统一收尾一次（此处仅跳过上报，DNSlog 离线复验照常执行）。
	if !IsTaskStopped(newTaskWebConf.TaskIde) {
		if reportTaskEnd {
			//任务扫描结束
			newTaskWebConf = TaskScanEnd(newTaskWebConf)
		}

		// 离线 DNSlog 仅延时命中候选：任务结束后再确认一遍（仍命中才上报，置信度 30）
		dnsLogCheckOracleBatch()
		ReconfirmOfflineDnsLogCandidates(newTaskWebConf.TaskIde)
	} else {
		// 用户在复验等待/执行期间停止/暂停：丢弃尚未复验的耗时对比候选
		CancelTimeReconfirm(newTaskWebConf.TaskIde)
	}

	newTaskWebConf.ScanStartEndTime = time.Now()

	// 注意：这里必须**重新读取** TaskRun 再写回。StartScanPoc 开头拷贝的 taskInfo 是局部副本，
	// 扫描期间 ModifyTaskType 可能已把 TaskStatus 改成 3/0；直接用旧副本整体覆盖会把暂停/停止
	// 状态抹回 2，导致 TaskRunFinish 把"用户停止"误判成正常完成，节点回执的删除守护也失效。
	// （CurrentConcurrency 的扣减已移到 QueueTaskInit 的 defer —— 本函数有多处提前 return。）
	conf.LTask.Lock()
	if cur, ok := conf.GConf.TaskRun[newTaskWebConf.TaskIde]; ok && cur.Config.TaskIde != "" {
		cur.Config.ScanStartEndTime = newTaskWebConf.ScanStartEndTime
		if !IsTaskStopped(newTaskWebConf.TaskIde) {
			cur.Config.ScanProgress = "100"
		}
		conf.GConf.TaskRun[newTaskWebConf.TaskIde] = cur
	}
	conf.LTask.Unlock()

	//Web扫描任务运行完成,扫描线程结束 [%s-%s]
	if IsTaskStopped(newTaskWebConf.TaskIde) {
		//任务[%s-%s]已按用户请求停止/暂停，扫描线程结束
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.StartScanPoc-05"}, "", newTaskWebConf.TaskName, newTaskWebConf.TaskIde)
	} else {
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.StartScanPoc-02"}, "", newTaskWebConf.TaskName, newTaskWebConf.TaskIde)
	}

}

// TaskScanEnd 本地扫描完成了，向后端申请终结校验,已添加LTask锁
func TaskScanEnd(newTaskWebConf conf.NewWebScanTaskConfig) conf.NewWebScanTaskConfig {
	// 任务维度日志 → 任务日志（用户要求："任务相关的日志必须放到 log/task/<task>/ 任务日志里"）
	conf.TaskDebug(newTaskWebConf.TaskIde, conf.LogOption{LangKey: "scan.scanInit-01"}, "", newTaskWebConf.TaskIde)
	conf.LTask.Lock()
	taskInfo := conf.GConf.TaskRun[newTaskWebConf.TaskIde]
	if taskInfo.ScanCompletedHash == nil {
		taskInfo.ScanCompletedHash = make(map[string]string)
	}

	Progress := taskInfo.Config.ScanningProgress[conf.GConf.UUID]
	conf.LTask.Unlock()

	var taskResult conf.TaskScanCompleted
	taskResult.TaskIde = newTaskWebConf.TaskIde
	taskResult.HttpReqPackNum = Progress.HttpReqPackNum
	taskResult.FullCompletedPacksHash = Progress.FullCompletedPacksHash
	taskResult.ScanCompletePackAge = Progress.ScanCompletePackAge
	// 网站指纹过滤跳过的 POC（2026-10-22）：控制器从该节点 AssignPoc 中剔除后再写增量历史。
	taskResult.SkippedPoc = append([]string(nil), taskInfo.SkippedPoc...)

	//2026-09-25：404 基线样本随任务完成上报控制器（Body 采集时已截断），
	//控制器据此对全部已上报漏洞做全局误报兜底比对
	conf.LTask.Lock()
	if taskInfo, ok := conf.GConf.TaskRun[newTaskWebConf.TaskIde]; ok && taskInfo.Baselines != nil {
		taskResult.NotFoundBaselines = append(taskResult.NotFoundBaselines, taskInfo.Baselines.Samples...)
	}
	conf.LTask.Unlock()

	_ = conf.Call.SendTcpDataJson(
		nil,
		"scan",
		"TaskScanCompleted", // 发送任务扫描完成指令
		newTaskWebConf.TargetUUID,
		"",
		"TaskScanCompleted",
		taskResult,
	)

	return taskInfo.Config
}

// TaskJob 代表最小的扫描单元（数据包+POC）
type TaskJob struct {
	HttpPack conf.HttpCapturedFlow
	Poc      conf.VulnFormYaml
}

// ProgressIncrementReport 工业终极压缩版进度包
type ProgressIncrementReport struct {
	TaskIde     string `json:"TaskIde"`
	ScanNodeIde string `json:"ScanNodeIde"`

	// 1. 满分结业包：只要放进这个切片里的 PackHash，代表它已经【100%跑完了当前任务的所有POC】
	// 控制器收到后，直接在后端把这个包和所有 POC 绑定，传输体积：极小！
	FullCompletedPacksHash []string `json:"FullCompletedPacksHash"`

	// 2. 离散未完成包：只有当这个包还没有跑完所有 POC 时，才用这个 Map 汇报它阶段性完成的少数 POC
	// 结构：Map["PackHash"] -> ["PocId1", "PocId2"...]
	IncompletePairs map[string][]string `json:"IncompletePairs"`

	// 3. 工作量进度（2026-09-10 新增）：节点自报累计进度
	// 总工作量 = 数据包×POC 按估算请求数加权（特权漏洞 SQLi/XSS 等按发包量估算，见 progressEstimate.go），
	// 任务启动时一次性算定、运行期不变；已完成工作量随每个 (包,POC) 完成累加 → 进度严格单调递增。
	// 控制器侧按 多节点平均/单节点直取 汇总为任务进度（旧节点未上报这两个字段时控制器回退包数口径）。
	ProgressDone  int64 `json:"ProgressDone"`  //已完成工作量（估算请求数累计）
	ProgressTotal int64 `json:"ProgressTotal"` //总工作量（估算请求数）

	HttpReqPackNum int64 `json:"HttpReqPackNum"` //http请求包的数量（累计值：节点本地累计，控制器直接覆盖节点进度）
	// SkippedPoc 因网站指纹不适用被跳过的 POC（2026-10-22）：持续上报，控制器落 ScanningProgress.SkippedPoc。
	SkippedPoc []string `json:"SkippedPoc,omitempty"`
	// CurrentConcurrency 当前生效并发（自适应降并发后的值；未启用健康监测时=任务配置并发）。
	CurrentConcurrency int `json:"CurrentConcurrency"`
}

// LocalProgress 本地单条进度记录
type LocalProgress struct {
	PocId      string
	PackHash   string
	PackageNum int64 //请求包总数
	// PackTotal 该目标包在本任务中实际会跑的 POC 数（2026-10-22 指纹过滤）：
	// 0=未设置，回退总 POC 数；跳过 POC 后用它判断“满分结业包”，避免包永远达不到结业条件。
	PackTotal int
}

// ForTaskStart 升级版：自适应 TestDepth 去重分发,已包含LTask 锁
func ForTaskStart(newTaskWebConf conf.NewWebScanTaskConfig) {
	// 清掉本任务上一次运行留下的探测缓存（2026-10-20，见 dirProbeCache.go）：
	// 缓存语义是"本任务内已探测过"，跨"同一任务号的两次扫描"复用会漏探（用户的认证态/站点内容都变了）。
	ResetProbeCaches(newTaskWebConf.TaskIde)

	// 1. 获取所有去重后的原始数据包和 POC 列表
	allHttpPack := common.CopyHttpCapPack(newTaskWebConf.TaskIde, newTaskWebConf.HttpSelectedScanUrlRowIde, true)
	scanAllPack := make([]conf.HttpCapturedFlow, 0)
	hashTemp := make(map[string]string)

	//把任务里面标记已完成的数据包标记到已完成的Hash里面
	if newTaskWebConf.ScanningProgress != nil {
		for _, progress := range newTaskWebConf.ScanningProgress {
			if progress.FullCompletedPacksHash != nil && len(progress.FullCompletedPacksHash) > 0 {
				for _, oneHash := range progress.FullCompletedPacksHash { //所有节点已经跑完的Hash
					hashTemp[oneHash] = oneHash
				}
			}
		}
	}

	for _, httpPack := range allHttpPack {
		// 2026-09-09：去重指纹纳入 Domain（域名 + URL路径 + 参数名结构 + Body 结构）——
		// URL 字段只存路径，不同主机的同路径数据包不应互相去重合并
		hash := T.CalcRequestPackHash(httpPack.Method, httpPack.Domain+httpPack.URL, common.ParseHeaders(T.ToStr(httpPack.RequestHeadersRaw)), httpPack.RequestBody)
		if hashTemp[hash] == "" {
			scanAllPack = append(scanAllPack, httpPack)
			hashTemp[hash] = hash
		}
	}
	allHttpPack = make([]conf.HttpCapturedFlow, 0) // 释放临时内存

	// 根域名标记（2026-10-21）：必须在工作量估算与分发之前落到流量包上，
	// 否则 single-domain 的目标估算与实际请求不一致（进度会失真）。
	ApplyRootDomainMarks(newTaskWebConf.HttpRootDomainMarks, scanAllPack)

	allPocs := conf.DeepCopyVulnFormYamlList(newTaskWebConf.SelectedVulnIds)
	// 综合外部调用工具（2026-09-26 起为纯插件）：任务启动拉起工具进程由插件包
	// plugin-exttools 自带 wasm 的「应用_OnTaskStart」钩子承担（TaskStartHook 已在
	// QueueTaskInit 调用过），平台内不再有专属启动代码。

	// 分离 WASM POC：WASM 走专用批处理（插件一次加载扫描全部去重流量包后再卸载），
	// 其余 POC（yaml/go）继续走 worker 池逐包分发
	var wasmPocs []conf.VulnFormYaml
	var normalPocs []conf.VulnFormYaml
	for _, p := range allPocs {
		// 扫描类别互斥兜底（2026-10-25）：主机组件模板（ScanCategory=host）由主机扫描执行器
		// 消费，Web 流量包扫描拿到它只会空转（无 HTTP 请求步骤）。控制器 GetScanPoc 已按任务
		// 类别过滤（主关口），这里拦旧任务配置/手工构造任务里可能残留的跨类别模板。
		if p.ScanCategory == conf.ScanCategoryHost {
			continue
		}
		if p.PocType == "wasm" {
			wasmPocs = append(wasmPocs, p)
		} else {
			normalPocs = append(normalPocs, p)
		}
	}

	// ─── 步骤 1：加载分布式断点续传历史（2026-09-10 从分发协程前移：工作量估算也需要跳过已扫完的 POC）───
	// 控制器（后台）在分配任务时，会下发之前已经扫描完成的进度。
	// 我们将其转换为 Map，实现 O(1) 的超高速本地过滤。
	completedPocsMap := make(map[string]bool)

	// 检查当前节点（SelectedEngine）在该任务中是否有已完成的 POC 进度记录
	if prog, exists := newTaskWebConf.ScanningProgress[newTaskWebConf.SelectedEngine]; exists {
		// 下发的已完成 POC 格式通常为 "uuid1|uuid2|uuid3..."
		for _, pid := range strings.Split(prog.ScanCompletePoC, "|") {
			if pid != "" {
				completedPocsMap[pid] = true // 标记该 POC 在断点前已全部扫完
			}
		}
	}

	// ─── 步骤 1.5：工作量进度预计算（2026-09-10 新增）───
	// 总工作量 = 数据包×POC 按估算请求数加权（特权漏洞 SQLi/XSS 等按发包量估算，见 progressEstimate.go），
	// 运行期固定不变；汇报协程每完成一个 (包,POC) 累加对应权重，进度严格单调递增，
	// 根治旧"包数口径"进度回退问题（分母随分发增长 / 每批只上报当批毕业包导致百分比回落）。
	weightByPocId, totalWorkUnits := estimateTaskWorkUnits(newTaskWebConf, scanAllPack, normalPocs, wasmPocs, completedPocsMap)
	// 网站指纹画像 + POC 适用性过滤（2026-10-22）：
	// 在真正的包×POC 分发之前，按域名构建技术画像（被动证据不足时补主动探测），
	// 生成过滤计划。dry-run 只记录“本应跳过”；on 真正跳过并重算进度分母/每包适用 POC 数。
	fingerprintPlan := runWebFingerprintFilter(newTaskWebConf, scanAllPack, allPocs, normalPocs, wasmPocs, completedPocsMap, weightByPocId)
	progressTotal := totalWorkUnits
	var fingerprintSkippedPocs []string
	if fingerprintPlan != nil && fingerprintPlan.On {
		progressTotal = fingerprintPlan.ApplicableWork
		if progressTotal <= 0 {
			progressTotal = totalWorkUnits // 兜底：避免分母为 0 导致进度异常
		}
		fingerprintSkippedPocs = fingerprintPlan.SkippedPocIDs
		// 任务级保存：TaskScanEnd 不是 ForTaskStart 的调用栈，需通过 TaskRun 传递。
		conf.LTask.Lock()
		info := conf.GConf.TaskRun[newTaskWebConf.TaskIde]
		info.SkippedPoc = append([]string(nil), fingerprintSkippedPocs...)
		conf.GConf.TaskRun[newTaskWebConf.TaskIde] = info
		conf.LTask.Unlock()
	}
	conf.TaskDebug(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.ForTaskStart-03"},
		"工作量进度预计算: 总工作量 %d (数据包 %d, POC %d, 指纹过滤后工作量 %d)", totalWorkUnits, len(scanAllPack), len(allPocs), progressTotal)

	// 2. 初始化取消 Context
	ctx, cancel := context.WithCancel(context.Background())
	id := GlobalTaskManager.Register(newTaskWebConf.TaskIde, cancel)
	defer GlobalTaskManager.Unregister(newTaskWebConf.TaskIde, id)
	defer cancel()

	// 2.1 任务健康监测 / 自适应并发（2026-10-20，见 taskHealth.go）：
	// 域名数 < 100 且任务开启「智能调节线程」时启用——同一域名连续失败/响应持续超时会折半并发，
	// 降到 2 后再触发则挂起并每 5 分钟探测目标；目标恢复正常后并发逐步回升到用户设置值。
	// 用户关闭开关（2026-10-21）时不创建监测器，任务始终使用 ScanConcurrency 固定并发；
	// 未启用时 NewTaskHealth 返回 nil，后面所有闸门函数都是零开销放行。
	//
	// 探测样本直接取**原始被动流量包**（Domain+路径+查询），不是域名根路径：
	// 有些站点根路径访问不到、只有具体接口正常（用户口径，2026-10-22）。
	probeRequests := NewHealthProbeRequests(scanAllPack)
	health := NewTaskHealth(TaskHealthOptions{
		Context:                   ctx,
		TaskIde:                   newTaskWebConf.TaskIde,
		TaskName:                  newTaskWebConf.TaskName,
		TargetUUID:                newTaskWebConf.TargetUUID,
		SourceUUID:                newTaskWebConf.SourceUUID,
		Concurrency:               newTaskWebConf.ScanConcurrency,
		DomainCount:               countDistinctDomains(scanAllPack),
		Timeout:                   newTaskWebConf.Timeout,
		Proxy:                     newTaskWebConf.SecTestProxyAddress,
		ProbeRequests:             probeRequests,
		SmartThreadAdjustDisabled: !newTaskWebConf.SmartThreadAdjustEnabled(),
		TaskType:                  newTaskWebConf.TaskType,
		SpecialFlag:               newTaskWebConf.SpecialFlag,
		ScheduleTask:              newTaskWebConf.ScheduleTask,
	})
	if health != nil {
		probeURLs := make([]string, 0, len(probeRequests))
		for _, p := range probeRequests {
			if p != nil {
				probeURLs = append(probeURLs, p.URL)
			}
		}
		//任务[%s]健康探测使用 %d 个原始接口: %v
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.TaskHealth-07"}, "",
			newTaskWebConf.TaskName, len(probeURLs), probeURLs)
	}
	RegisterTaskHealth(health)
	defer UnregisterTaskHealth(newTaskWebConf.TaskIde)

	// 2.2 根页面响应缓存（2026-10-20，见 rootResponseCache.go）：任务内同域名首页只真实请求一次。
	ClearRootResponseCache(newTaskWebConf.TaskIde)
	defer ClearRootResponseCache(newTaskWebConf.TaskIde)

	// 3. 构建通道
	jobChan := make(chan TaskJob, 5000)
	reportChan := make(chan LocalProgress, 10000)

	var wg sync.WaitGroup
	var reportWg sync.WaitGroup // 专门用于管理：汇报协程

	// ==========================================
	// 异步批量进度汇报器（修改点：使用独立的 reportWg）
	// ==========================================
	// ==========================================
	// 异步批量进度汇报器（自适应降维压缩版）
	// ==========================================
	reportWg.Add(1)
	go func() {
		defer reportWg.Done()
		maxBatchSize := 500 // 聚合算法很强大，缓冲区可以进一步放大
		tickInterval := 2 * time.Second
		localBuffer := make([]LocalProgress, 0, maxBatchSize)
		ticker := time.NewTicker(tickInterval)

		defer ticker.Stop()

		// 获取当前任务期望运行的总 POC 数量
		totalPocCount := len(allPocs)

		// 本地内存中，长期维护一个【包状态追踪表】（仅当前节点生命周期有效）
		// 记录：Map[PackHash] -> 已经在这个包上跑完的 Poc 计数
		packProgressTracker := make(map[string]int)

		// 2026-09-10：已完成工作量累计（每完成一个 (包,POC) 累加该 POC 的估算请求量权重）
		// 总工作量任务启动时已算定（totalWorkUnits），done/total 单调递增，控制器直接据此计算节点进度
		doneUnits := int64(0)

		flushProgress := func() {
			if len(localBuffer) == 0 {
				return
			}

			// 离散聚合 Map
			incompleteMap := make(map[string][]string)
			// 满分结业包切片（当批新毕业的包，稍后与历史累计合并）
			var fullCompletedPacksHash []string

			// 用于在当前批次内去重的临时表
			duplicateCheck := make(map[string]bool)
			var allPackageNum int64

			for _, p := range localBuffer {
				key := p.PackHash + "_" + p.PocId
				if duplicateCheck[key] {
					continue
				}

				duplicateCheck[key] = true
				allPackageNum = allPackageNum + p.PackageNum //记录总请求包的数量
				// 2026-09-10：累加已完成工作量（未知 POC 兜底按 1 计）
				if w, ok := weightByPocId[p.PocId]; ok {
					doneUnits += w
				} else {
					doneUnits++
				}
				// 1. 累加这个数据包在本地跑完的 POC 数量
				packProgressTracker[p.PackHash]++

				// 2. 检查这个包是否已经达到了“功德圆满”的条件。
				// 2026-10-22 指纹过滤：PackTotal > 0 时用它（该包实际会跑的 POC 数），
				// 否则回退 len(allPocs)，保持未开启过滤时的历史口径。
				packTotal := p.PackTotal
				if packTotal <= 0 {
					packTotal = totalPocCount
				}
				if packProgressTracker[p.PackHash] >= packTotal {
					// 如果刚好等于总数，说明在这个批次里它彻底完成了，晋升到“满分结业”切片
					fullCompletedPacksHash = append(fullCompletedPacksHash, p.PackHash)
					// 既然已经全量完成了，就把它从离散 Map 中剔除（防止重复发送）
					delete(incompleteMap, p.PackHash)
				} else {
					// 如果还没满，先委屈在离散 Map 里待着
					incompleteMap[p.PackHash] = append(incompleteMap[p.PackHash], p.PocId)
				}
			}

			//把进度标记到全局配置里面
			conf.LTask.Lock()
			taskInfo := conf.GConf.TaskRun[newTaskWebConf.TaskIde]
			if taskInfo.ScanCompletedHash == nil {
				taskInfo.ScanCompletedHash = make(map[string]string)
			}

			Progress := taskInfo.Config.ScanningProgress[conf.GConf.UUID]
			// 2026-09-10 修复：满分包改为【累计合并】——此前每批直接替换为当批毕业包，
			// 某批没有包毕业时上报空切片，控制器分子清零导致任务进度回跳 0%；同时增量续扫的历史毕业包也会丢失
			mergedFull := mergeStringSlices(Progress.FullCompletedPacksHash, fullCompletedPacksHash)
			Progress.FullCompletedPacksHash = mergedFull
			Progress.IncompletePairs = incompleteMap
			Progress.HttpReqPackNum = Progress.HttpReqPackNum + allPackageNum

			taskInfo.Config.ScanningProgress[conf.GConf.UUID] = Progress
			conf.GConf.TaskRun[newTaskWebConf.TaskIde] = taskInfo
			conf.LTask.Unlock()

			// 构造极其紧凑的传输对象
			reportData := ProgressIncrementReport{
				TaskIde:                newTaskWebConf.TaskIde,
				ScanNodeIde:            newTaskWebConf.SelectedEngine,
				FullCompletedPacksHash: mergedFull,              // 累计毕业包（2026-09-10 起为全量历史）
				IncompletePairs:        incompleteMap,           // 零星未完成的走这里
				ProgressDone:           doneUnits,               // 已完成工作量（2026-09-10 新增）
				ProgressTotal:          progressTotal,           // 总工作量（指纹过滤后只计适用 POC）
				HttpReqPackNum:         Progress.HttpReqPackNum, // 累计 HTTP 请求数（2026-10-21：原为当批增量，任务列表需累计值）
				SkippedPoc:             fingerprintSkippedPocs,  // 指纹不适用 POC（2026-10-22）：控制器从增量历史剔除
				CurrentConcurrency:     taskCurrentConcurrency(newTaskWebConf.TaskIde, newTaskWebConf.ScanConcurrency),
			}

			// 发送给控制器
			_ = conf.Call.SendTcpDataJson(
				nil,
				"scan",
				"ProgressIncrementReport",
				newTaskWebConf.TargetUUID,
				"",
				"ProgressIncrementReport",
				reportData,
			)

			localBuffer = localBuffer[:0]
		}

		for {
			select {
			case report, ok := <-reportChan:
				if !ok {
					flushProgress()
					return
				}
				localBuffer = append(localBuffer, report)
				if len(localBuffer) >= maxBatchSize {
					flushProgress()
				}
			case <-ticker.C:
				flushProgress()
			}
		}
	}()

	// ==========================================
	// 阶段一：工作协程集群（消费者）
	// ==========================================
	for i := 0; i < newTaskWebConf.ScanConcurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobChan {
				select {
				case <-ctx.Done():
					return
				default:
				}

				// 自适应并发闸门（2026-10-20）：降并发/暂停/挂起期间在这里阻塞，
				// ctx 取消（用户停止/暂停）时返回 false 直接退出。
				if !health.Acquire(ctx) {
					return
				}

				//获取数据包Hash值
				packHash := T.CalcRequestPackHash(job.HttpPack.Method, job.HttpPack.URL, common.ParseHeaders(T.ToStr(job.HttpPack.RequestHeadersRaw)), job.HttpPack.RequestBody)

				// 执行扫描（无论成功/失败/panic 都必须释放并发位）
				var packageNum int64
				func() {
					defer health.Release()
					packageNum = executeSinglePocScan(newTaskWebConf, job.HttpPack, job.Poc, ctx)
				}()

				// 任务结束，上报,只有上面那行执行完了，才会走到这一步，塞入本地汇报通道
				select {
				case reportChan <- LocalProgress{
					PocId:      job.Poc.VulnIde,
					PackHash:   packHash,
					PackageNum: packageNum,
					PackTotal:  fingerprintPlan.packTotal(packHash, len(allPocs)),
				}:
				case <-ctx.Done(): //// 如果扫完的一瞬间用户刚好点了暂停，这里会直接退出，放弃汇报，确保绝对安全
					return
				}
			}
		}()
	}

	// =========================================================================
	// WASM POC 批量执行：加载一个插件 → 扫描全部去重流量包 → 卸载 → 下一个插件
	// （避免几千个 2-3MB 的 WASM 插件同时驻留内存；每个插件默认 30s 超时，可 scan_set_timeout 调整）
	// =========================================================================
	if len(wasmPocs) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runWasmBatchScan(newTaskWebConf, scanAllPack, wasmPocs, fingerprintPlan, len(allPocs), ctx, reportChan, health)
		}()
	}

	// =========================================================================
	// 阶段二：任务分发协程 (生产者)
	// =========================================================================
	// 核心职责：
	//   1. 监听任务取消/暂停信号 (`ctx.Done()`)，实现毫秒级快速响应。
	//   2. 读取控制器下发的断点数据，跳过在其他节点/历史中已完成的整个 POC 扫描。
	//   3. 核心机制：根据当前漏洞的 TestDepth (扫描深度)，将原始完整的被动流量包转换成
	//      对应的“纯域名包”或“多级目录包”。
	//   4. 重新计算转换后数据包的结构 Hash 值，并在当前扫描任务生命周期内，针对
	//      “漏洞 ID + 目标包 Hash”进行极其精准的局部去重，防止重复发包。
	//   5. 将加工好的最小扫描单元 (TaskJob) 投递给工作协程池。
	// =========================================================================
	go func() {
		// 【生命周期安全保证】
		// 当此生产者协程退出时（无论是正常跑完，还是中途因 ctx 取消退出），
		// 必须关闭 jobChan。工作协程池（Wokers）发现 jobChan 被关闭后，
		// 会在消费完通道内积压的任务后自动、安全地结束。
		defer close(jobChan)

		// 【局部去重映射表】
		// 结构：Map[POC唯一ID] -> Map[转换后数据包的Hash指纹] -> bool
		// 作用：记录在当前这个扫描节点的生命周期中，某个 POC 已经对哪些路径发起过请求。
		// 为什么这么设计？
		//   - 如果 POC 要求 "single-domain"（域名级扫描），1000 个不同接口包剪裁后都会变成 `http://domain/`。
		//     此时，该 Map 保证此域名包在这个 POC 运行时，只会被投递【1次】，其余 999 次全部在分发前过滤。
		//   - 如果 POC 要求 "pack"（完整包扫描），1000 个接口对应 1000 个完全不同的 Hash 指纹。
		//     此时，该 Map 不会触发拦截，1000 个不同的接口测试全部能安全投递。
		localProcessedHistory := make(map[string]map[string]bool)

		// ─── 步骤 1：加载分布式断点续传历史 ──────────────────────────────────
		// （2026-09-10 前移至 ForTaskStart 主流程：completedPocsMap 同时供工作量估算使用，此处直接用闭包变量）

		// ─── 步骤 2：开始嵌套循环分发（原始数据包 ✕ 非 WASM 漏洞模版） ────────────
		// 静态资源目标跳过的任务级统计（2026-10-20，见 pocStaticTarget.go）：只汇总一条日志，不逐包打
		staticStats := PocStaticTargetStats{}
		staticResourceURLs := make(map[string]bool)
		defer func() {
			ReportPocStaticTargetStats(newTaskWebConf.TaskIde, newTaskWebConf.TaskName, newTaskWebConf.SourceUUID, staticStats)
		}()

		for _, httpPack := range scanAllPack {
			packDomain := webFingerprintDomainOf(httpPack)
			// 工具型检测插件（2026-09-26 插件化改造）：按**原始数据包**维度广播
			// 应用_OnTaskPacket 钩子（sqlmap 是 URL/参数级注入检测，外部工具是流量重放，
			// 均与具体 POC 无关，不能放进 包×POC 双重循环重复提交）；无插件实现时内部直接返回零开销。
			wasmApp.Manager.TaskPacketHook(newTaskWebConf.TaskIde,
				httpPack.Method, httpPack.URL, httpPack.Domain,
				string(httpPack.RequestHeadersRaw), string(httpPack.RequestBody))
			for _, poc := range normalPocs {

				// 【取消信号检查点 1】
				// 在处理每个“包-漏洞”组合前，优先检查用户是否点击了“停止”或“暂停”。
				// 如果触发，立刻退出当前生产者协程，中断后续所有分发。
				select {
				case <-ctx.Done():
					return
				default:
				}

				// 【断点续传过滤】
				// 如果这个漏洞（POC）在之前的扫描或者其他节点中已经确认跑完了，直接跳过。
				if completedPocsMap[poc.VulnIde] {
					continue
				}

				// 【静态资源目标跳过】（2026-10-20，见 pocStaticTarget.go / CLAUDE.md 3.692）
				// 用户口径：js/css/png/jpg/jpeg/xlsx 这类资源文件，"目录扫描"与"完整包参数包替换"
				// 两种测试深度的 POC 都没必要跑 —— 只有目录浏览（vuln-000004）与敏感信息泄露类例外。
				// 为什么放在这里（POC 循环内、转换之前）：跳过的判定同时依赖"POC 的测试深度/规则"与
				// "数据包 URL 是不是资源文件"，两者都拿到的最早位置就是这里；提前跳过还能省掉包转换开销。
				if ShouldSkipStaticResourceTarget(poc, httpPack.URL) {
					staticStats.PocPairs++
					if !staticResourceURLs[httpPack.URL] {
						staticResourceURLs[httpPack.URL] = true
						staticStats.ResourcePacks++
					}
					continue
				}

				// 【局部去重表初始化】
				// 确保当前 POC 在去重 Map 中拥有独立的二级子 Map。
				if _, ok := localProcessedHistory[poc.VulnIde]; !ok {
					localProcessedHistory[poc.VulnIde] = make(map[string]bool)
				}

				// ─── 核心机制 3：自适应流量包转换 (裁切) ─────────────────────────
				// 依据当前 POC 的 TestDepth（single-domain/single-dir/pack）与 **POC 类型** 转换/切片：
				//   - yaml + single-dir: 不裂变（目录层级由 yaml 引擎逐级展开，见 ConvertPackByDepthForPoc）
				//   - single-domain:     返回 1 个纯域名包 (Scheme://Host/)
				//   - 其它 single-dir:   返回 根 + 各级目录 共 N 个包 (裂变，供 go/wasm 模版)
				//   - pack / 默认:       返回 1 个原封不动的数据包
				targetPacks := ConvertPackByDepthForPoc(httpPack, poc)

				// ─── 步骤 4：对转换后的每一条子流量进行 Hash 计算与精准去重 ─────────
				for _, targetPack := range targetPacks {

					// 【计算专属 Hash】
					// 必须对【转换/裁切后】的包重新计算 Hash 指纹，否则 single-domain/single-dir 场景下
					// 无法过滤裁剪后相同的包。口径见 dispatchDedupKey（2026-12-26）：方法 | 路径 | 参数名，
					// 不含请求头与参数值；纯路径包先按 Domain 补全（2026-12-16：主机必须进 Hash，
					// 否则 http://a/ 与 http://a:811/ 两个主机会被当成同一个包只扫一个）。
					targetHash := dispatchDedupKey(targetPack, poc)

					// 【网站指纹过滤】（2026-10-22，仅 on 模式）：
					// 按**转换后的目标路径**选择画像（混合部署 /blog/ 用路径级画像），
					// 站点已确认是另一种语言/框架时跳过该 POC；dry-run 不进入此分支。
					if fingerprintPlan != nil && fingerprintPlan.On &&
						!fingerprintPlan.allowsURL(packDomain, targetPack.URL, poc.VulnIde) {
						continue
					}

					// 【精准局部去重判断】
					// 检查当前的漏洞（POC）先前是否已经对该指纹（Hash）的数据包进行过扫描。
					// 如果已存在，代表这是一个重复的探测目标（例如：同一个域名的不同 API），直接丢弃该子任务。
					if localProcessedHistory[poc.VulnIde][targetHash] {
						continue
					}

					// 【记录历史】
					// 标记该漏洞针对该请求结构的扫描任务已经进入投递队列。
					localProcessedHistory[poc.VulnIde][targetHash] = true

					// ─── 步骤 5：安全投递到工作队列 ──────────────────────────────
					// 此时投递的 TaskJob.HttpPack 已经是经过深度自适应裁剪的专属流量包
					select {
					// 如果 jobChan 未满，直接塞入；如果已满，该协程会在此阻塞等待
					case jobChan <- TaskJob{HttpPack: targetPack, Poc: poc}:

					// 【取消信号检查点 2】
					// 如果在队列处于积压（满载阻塞）状态时，用户突然点击暂停，
					// 这一步能让生产者瞬间感知并安全退出，绝不会产生“死锁卡顿”。
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()

	// ==========================================
	// 阶段三：主线程安全等待与资源释放 (重构重点)
	// ==========================================

	// 1. 首先等待所有工作协程（包括批量汇报器）全部安全退出
	wg.Wait()

	// 2. 此时可以确保绝对没有任何一个协程会再向 reportChan 写入数据了！
	// 我们可以安全地关闭它，进而优雅地触发批量进度汇报器里面的（!ok）Flush 机制
	close(reportChan)
	// 3. 等待汇报协程把最后一批缓冲区的数据上报完毕
	reportWg.Wait()

	// ── 工具型检测插件收口（2026-09-26 插件化改造，沿用原用户硬性要求）──────
	// 任务"完成/停止"上报**之前**必须保证插件自启的本地服务（sqlmapapi 等）收尾：
	//   应用_OnTaskEnd 钩子 drain 阶段循环调用（插件每轮收割一批，报 done 结束），
	//   上限 DrainTimeout 秒（任务配置，默认 1800s）；用户停止/取消 → 只等 30 秒；
	// 最后 close 阶段让插件关闭自启进程。排空循环由平台驱动，单轮受插件超时约束。
	{
		// 上限 30 分钟（任务级 DrainTimeout 字段已随内置配置一起移除；插件报 done 会提前结束循环）
		drainLimit := 1800 * time.Second
		if ctx.Err() != nil {
			drainLimit = 30 * time.Second
		}
		wasmApp.Manager.TaskEndHook(newTaskWebConf.TaskIde, ctx.Err() != nil, drainLimit)
	}

	// 综合外部调用工具（2026-09-26 起为纯插件）：工具进程拉起/流量重放/结果收集
	// 全部由插件包 plugin-exttools 自带的 wasm 经公开钩子（应用_OnTaskStart/OnTaskPacket/
	// OnTaskEnd）完成，随上方 TaskEndHook 收口，平台内不再有专属收口代码。
}

// IsJobCompletedInMemory 用于启动时在本地快速过滤（按需实现）
func IsJobCompletedInMemory(taskIde, packHash, pocId string) bool {
	// 如果你的控制器在下发任务时就已经过滤掉了已扫描的组合，这里直接返回 false 即可
	return false
}

func executeSinglePocScan(newTaskWebConf conf.NewWebScanTaskConfig, httpPack conf.HttpCapturedFlow, onePoc conf.VulnFormYaml, ctx context.Context) int64 {
	// 离线 DNSlog 批量 oracle 检查：每扫完 100 个包触发一次
	//（兜底；主判定是探针发出 5 秒后的逐条反查，见 dnslogOffline.go）
	dnsLogBumpPacketCounter()

	/*if len(vulnIde) < 1 {
		return
	}*/

	// Go 热加载插件（PocType="go"）：走 yaegi 解释器执行，不走 yaml 扫描引擎
	if onePoc.PocType == "go" {
		return executeGoPocScan(newTaskWebConf, httpPack, onePoc, ctx)
	}

	// WASM 模板（PocType="wasm"）：走 wazero 运行时执行（仅加载签名验证通过的 wasm）
	if onePoc.PocType == "wasm" {
		return executeWasmScan(newTaskWebConf, httpPack, onePoc, ctx)
	}

	//  初始化指针，为其分配内存空间（此时内部的 Rules 切片为 nil，Total 为 0）
	var hookRules *conf.HookRules = new(conf.HookRules)
	var reqNum int64
	// 如果你的深拷贝函数需要内部切片也提前有空间（可选）：
	hookRules.Rules = make([]conf.HookList, 0)
	DeepCopyHookRules(hookRules) //深拷贝全局Hook规则

	// 在这里直接执行原有的 NewScanner 和 scanner.Run()
	// 此时 scanner 传入的 ctx 是外层控制暂停的全局 ctx
	// 一旦外层调用 GlobalTaskManager.Cancel()，这里面正在等待的 HTTP 请求会立刻中断退出
	// 检查任务是否启用全局检测（应用错误 v6 / S3 v5 / 敏感信息 v7）
	enableAppError, appErrorForm := getAppErrorCheckConfig(newTaskWebConf)
	enableS3, s3Form := getS3CheckConfig(newTaskWebConf)
	enableSensitive, sensitiveForm := getSensitiveCheckConfig(newTaskWebConf)
	// 越权检测（vuln-000019）的任务级输入：权限标记表 + 低权限标记包（非该模板时返回 nil，零开销）
	authzMarks, authzLowFlows := authzInputsForTask(newTaskWebConf, onePoc)

	scanner, err := NewScanner(ScannerOption{
		ParentCtx:            ctx,
		VulnForm:             &onePoc,
		Flow:                 &httpPack,
		TaskIde:              newTaskWebConf.TaskIde,
		UUID:                 newTaskWebConf.SourceUUID,
		Timeout:              newTaskWebConf.Timeout,    //扫描超时时间
		MaxRetry:             newTaskWebConf.RetryCount, //最大重试次数
		Proxy:                newTaskWebConf.SecTestProxyAddress,
		HookRules:            hookRules, //全局Hook规则
		IgnoreCertErrors:     true,
		AllowRedirects:       true,
		ScanSeed:             newTaskWebConf.ScanSeed,         //扫描速度/深度（特权漏洞检测 payload 数量依据）
		EnableAppErrorCheck:  enableAppError,                  //全局应用错误检测
		AppErrorVulnForm:     appErrorForm,                    //应用错误漏洞模板（vuln-000006）
		EnableS3Check:        enableS3,                        //全局 S3 存储桶检测
		S3VulnForm:           s3Form,                          //S3 存储桶漏洞模板（vuln-000005）
		EnableSensitiveCheck: enableSensitive,                 //全局敏感信息检测
		SensitiveVulnForm:    sensitiveForm,                   //敏感信息漏洞模板（vuln-000007）
		SpecialRules:         loadSpecialRules(sensitiveForm), //专项漏洞规则（vuln-000007 模板 MatchRule.SpecialRules）
		AuthzMarks:           authzMarks,                      //越权检测：权限标记（ide → high/low）
		AuthzLowFlows:        authzLowFlows,                   //越权检测：低权限标记包（换认证用）
		EnableTimeDeferral:   true,                            //耗时对比命中延迟到任务结束复验（2026-10-22）
	})
	if err != nil {
		return reqNum
	}
	packageNum, _, _ := scanner.Run()
	reqNum = reqNum + packageNum

	return reqNum
}

// authzInputsForTask 越权检测（vuln-000019）的任务级输入：权限标记表 + 全部低权限标记包。
//
// 三条口径：
//  1. **只在模板确实是越权检测器时才构建**（其余模板直接返回 nil,nil —— 每个作业都会调本函数，
//     不做模板判断就等于给全库每个模版都加一遍取包开销）；
//  2. 低权限包按标记表里的 "low" 键去任务被动流量里取（与"404 基线采样"共用 CopyHttpCapPack）；
//  3. **不缓存**：低权限包数量 = 用户标记数（通常个位数），CopyHttpCapPack 只做结构体浅拷贝
//     （响应体切片共享底层数组），每作业重取一次的成本远小于维护"任务级缓存 + 失效清理"的复杂度。
func authzInputsForTask(newTaskWebConf conf.NewWebScanTaskConfig, poc conf.VulnFormYaml) (map[string]string, []conf.HttpCapturedFlow) {
	if poc.VulnIde != "vuln-000019" {
		return nil, nil
	}
	marks := newTaskWebConf.HttpAuthzMarks
	if len(marks) == 0 {
		return marks, nil
	}
	lowIdes := make([]string, 0, len(marks))
	for ide, role := range marks {
		if strings.EqualFold(strings.TrimSpace(role), "low") && strings.TrimSpace(ide) != "" {
			lowIdes = append(lowIdes, ide)
		}
	}
	if len(lowIdes) == 0 {
		return marks, nil
	}
	// RetainOriginalReqData=false：越权检测只用低权限包的**请求头/请求体**做"换认证"，
	// 捕获到的响应体与修改后报文一概用不到 —— 丢掉它们（响应体可能是 MB 级）能显著少占内存。
	return marks, common.CopyHttpCapPack(newTaskWebConf.TaskIde, lowIdes, false)
}

// executeGoPocScan 执行单个 Go 热加载 POC 插件（PocType="go"）
func executeGoPocScan(newTaskWebConf conf.NewWebScanTaskConfig, httpPack conf.HttpCapturedFlow, onePoc conf.VulnFormYaml, ctx context.Context) int64 {
	// go 模板不经过 yaml 引擎：在交给解释器前把「请求包配置 > 附加协议头」合并进流量包，
	// 未声明的头（Cookie/Token 等）保留被动流量原值（2026-10-21）。
	MergePocAdditionalHeaders(&httpPack, &onePoc)
	if strings.TrimSpace(onePoc.GoSource) == "" {
		//Go POC 漏洞[%s]源码为空，无法执行
		conf.TaskError(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeGoPocScan-01"}, "", onePoc.VulnIde)
		return 0
	}

	opts := gopoc.GoPocRunOpts{
		TaskIde:    newTaskWebConf.TaskIde,
		TargetUUID: newTaskWebConf.SourceUUID,
		Config: map[string]string{
			"timeout": fmt.Sprintf("%d", newTaskWebConf.Timeout),
			"proxy":   newTaskWebConf.SecTestProxyAddress,
			"seed":    fmt.Sprintf("%d", newTaskWebConf.ScanSeed),
			"taskIde": newTaskWebConf.TaskIde,
		},
		Timeout:        time.Duration(newTaskWebConf.Timeout) * time.Second,
		Proxy:          newTaskWebConf.SecTestProxyAddress,
		IgnoreCertErrs: true,
		AllowRedirects: true,
	}

	findings, logs, httpCount, err := gopoc.RunGoPoc(onePoc.GoSource, &httpPack, opts)
	if err != nil {
		//Go POC 漏洞[%s]执行失败: %v
		conf.TaskError(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeGoPocScan-02"}, "", onePoc.VulnIde, err)
		return 0
	}

	// 输出调试日志
	for _, logLine := range logs {
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeGoPocScan-03"}, "", onePoc.VulnIde, logLine)
	}

	// 逐条上报漏洞
	for _, f := range findings {
		reportGoFinding(newTaskWebConf, httpPack, onePoc, f)
	}

	return httpCount
}

// executeWasmScan 执行单个 WASM POC（PocType="wasm"）
// 安全策略：仅执行签名验证通过（verified）的 wasm，其余直接跳过。
func executeWasmScan(newTaskWebConf conf.NewWebScanTaskConfig, httpPack conf.HttpCapturedFlow, onePoc conf.VulnFormYaml, ctx context.Context) int64 {
	// wasm 模板同样不经过 yaml 引擎：先合并模板「附加协议头」再构造 GoFlow。
	MergePocAdditionalHeaders(&httpPack, &onePoc)
	if onePoc.WasmDirPath == "" {
		return 0
	}
	poc, err := wasmScan.LoadOneWasmPoc(onePoc.WasmDirPath)
	if err != nil {
		return 0
	}
	// 仅签名验证通过的 wasm 才执行（防恶意文件）
	if poc.SignStatus != wasmScan.SignVerified {
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeWasmScan-01"}, "", onePoc.VulnIde, poc.SignStatus)
		return 0
	}

	opts := wasmScan.RunOpts{
		Timeout: time.Duration(newTaskWebConf.Timeout) * time.Second,
		Proxy:   newTaskWebConf.SecTestProxyAddress,
		TaskConfig: map[string]string{
			"timeout": fmt.Sprintf("%d", newTaskWebConf.Timeout),
			"seed":    fmt.Sprintf("%d", newTaskWebConf.ScanSeed),
			"taskIde": newTaskWebConf.TaskIde,
		},
	}
	gf := gopoc.FlowToGoFlow(&httpPack)
	result := wasmScan.RunWasmPoc(poc, *gf, opts)

	for _, logLine := range result.Logs {
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeWasmScan-02"}, "", onePoc.VulnIde, logLine)
	}
	if result.Error != "" {
		conf.TaskError(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeWasmScan-03"}, "", onePoc.VulnIde, result.Error)
	}
	for _, f := range result.Findings {
		reportGoFinding(newTaskWebConf, httpPack, onePoc, f)
	}
	return result.HttpCount
}

// runWasmBatchScan WASM POC 批量执行：
//   - 对每个 wasm 插件：加载/编译一次（BatchRunner）→ 依次扫描全部去重流量包 → 卸载，
//     避免几千个 WASM 插件同时驻留内存、也避免每包重复加载；
//   - 每个插件默认 30s 超时（插件内可调 scan_set_timeout 动态延长），超时/崩溃自动跳过继续下一个；
//   - 进度照常通过 reportChan 上报（与 worker 池共用汇报协程）。
func runWasmBatchScan(newTaskWebConf conf.NewWebScanTaskConfig, scanAllPack []conf.HttpCapturedFlow, wasmPocs []conf.VulnFormYaml, fingerprintPlan *webFingerprintPlan, fallbackPackTotal int, ctx context.Context, reportChan chan LocalProgress, health *TaskHealth) {
	for i := range wasmPocs {
		if ctx.Err() != nil {
			return
		}
		onePoc := wasmPocs[i]
		if onePoc.WasmDirPath == "" {
			continue
		}
		poc, err := wasmScan.LoadOneWasmPoc(onePoc.WasmDirPath)
		if err != nil {
			continue
		}
		// 仅签名验证通过的 wasm 才执行（防恶意文件）
		if poc.SignStatus != wasmScan.SignVerified {
			conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeWasmScan-01"}, "", onePoc.VulnIde, poc.SignStatus)
			continue
		}

		opts := wasmScan.RunOpts{
			Timeout: 30 * time.Second, // 插件未通过 scan_set_timeout 设置时默认 30s
			Proxy:   newTaskWebConf.SecTestProxyAddress,
			TaskConfig: map[string]string{
				"timeout": fmt.Sprintf("%d", newTaskWebConf.Timeout),
				"seed":    fmt.Sprintf("%d", newTaskWebConf.ScanSeed),
				"taskIde": newTaskWebConf.TaskIde,
			},
		}
		br, err := wasmScan.NewBatchRunner(poc, opts)
		if err != nil {
			conf.TaskError(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeWasmScan-03"}, "", onePoc.VulnIde, err.Error())
			continue
		}

		// 该插件处理全部去重流量包后再卸载
		for _, httpPack := range scanAllPack {
			if ctx.Err() != nil {
				break
			}
			if fingerprintPlan != nil && fingerprintPlan.On &&
				!fingerprintPlan.allowsURL(webFingerprintDomainOf(httpPack), httpPack.URL, onePoc.VulnIde) {
				continue
			}
			// 自适应并发闸门（2026-10-20）：与 worker 池一致，降并发/挂起期间不再开始新的流量包。
			if !health.Acquire(ctx) {
				_ = br.Close()
				return
			}
			// 与任务级一致：用原始流量包计算去重 Hash 上报进度
			packHash := T.CalcRequestPackHash(httpPack.Method, httpPack.URL, common.ParseHeaders(T.ToStr(httpPack.RequestHeadersRaw)), httpPack.RequestBody)
			// 批量 wasm 与单包 wasm 走同一套「附加协议头」合并（每包单独拷贝，避免跨包污染）
			packForRun := httpPack
			MergePocAdditionalHeaders(&packForRun, &onePoc)
			gf := gopoc.FlowToGoFlow(&packForRun)
			result := br.RunFlow(*gf)
			health.Release()

			for _, logLine := range result.Logs {
				conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeWasmScan-02"}, "", onePoc.VulnIde, logLine)
			}
			if result.Error != "" {
				conf.TaskError(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.executeWasmScan-03"}, "", onePoc.VulnIde, result.Error)
			}
			for _, f := range result.Findings {
				reportGoFinding(newTaskWebConf, httpPack, onePoc, f)
			}
			// 进度上报（与 worker 池共用汇报协程）
			select {
			case reportChan <- LocalProgress{
				PocId:      onePoc.VulnIde,
				PackHash:   packHash,
				PackageNum: result.HttpCount,
				PackTotal:  fingerprintPlan.packTotal(packHash, fallbackPackTotal),
			}:
			case <-ctx.Done():
				_ = br.Close()
				return
			}
		}
		_ = br.Close()
	}
}

// reportGoFinding 将 Go POC 发现的漏洞构建明细并上报给控制器
// 复用 buildVulnHash / levelToRank 计算去重哈希与数字等级，与 yaml 扫描结果一致入库
func reportGoFinding(newTaskWebConf conf.NewWebScanTaskConfig, flow conf.HttpCapturedFlow, form conf.VulnFormYaml, finding conf.GoVulnFinding) {
	// 目标 URL 优先取 finding.URL，否则用被动流量 URL
	targetURL := finding.URL
	if targetURL == "" {
		targetURL = flow.URL
	}

	//2026-09-25：404 基线误报闸门——发现响应页与任务基线相似度超阈值 ⇒ 判定误报不上报。
	//Go 热加载 POC 与 WASM POC 的发现都经此函数上报，统一在此拦截
	if body := fpFindingBody(finding); len(body) > 0 {
		if sim, hasBaseline, suppress := suppressByTaskBaselines(newTaskWebConf.TaskIde, flow.Domain, body); hasBaseline && suppress {
			//漏洞[%s]响应页与任务404基线相似度[%.2f]超过阈值[%.2f],判定误报不上报 URL[%s]
			conf.TaskWarn(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.FpFilter-03"}, "",
				form.Name, sim, fpBaselineSimilarity, targetURL)
			return
		}
	}

	domainName := flow.Domain

	rank := levelToRank(finding.Level)
	if rank == "" {
		rank = levelToRank(form.Level)
	}

	vulnHash := buildVulnHash(form.VulnIde, flow.Method, targetURL, nil, flow.RequestBody)

	detail := &conf.VulnerabilityDetail{
		VulnIde:     conf.UUID("vuln-"),     // 每条漏洞明细生成一个全局唯一 ID
		TaskIde:     newTaskWebConf.TaskIde, // 归属任务 ID
		VulnHash:    vulnHash,               // 漏洞去重哈希
		DomainID:    flow.IdeTraffic,        // 归属流量包 ID
		DomainName:  domainName,             // 受影响域名
		VulnID:      form.VulnIde,           // 漏洞模板/类型 ID
		VulnName:    form.Name,              // 漏洞名称
		Rank:        rank,                   // 原始漏洞等级
		CurrentRank: rank,                   // 实时等级（初始与原始等级一致）
		URL:         targetURL,              // 受影响 URL
		HttpMethod:  flow.Method,            // HTTP 请求方法
		CveID:       form.CVEId,             // CVE 编号
		CvssScore:   form.CvssScore,         // CVSS 评分
		// Confidence 置信度（2026-10-16 修复"漏洞详情里置信度恒 N/A"）：
		// Go/WASM 发现此前漏传该字段 ⇒ 上报 0，与 yaml 路径（scanner.go 的 buildDetailForSnapshots）
		// 不一致。取模板值（GoPocMeta/WASM meta 的 Confidence，同级 yaml 模板 100% 填写）。
		Confidence:        form.Confidence,
		AffectedProduct:   form.AffectedProducts,          // 受影响产品
		IssueDescription:  form.Description,               // 漏洞详细描述（基准语言文本）
		FixRecommendation: form.Solution,                  // 修复建议（基准语言文本）
		Requests:          make([]conf.RequestData, 0, 1), // 请求/响应数据包列表

		// 多语言文本快照（2026-09-27 单文件多语言）：全语言文本随明细上报入库，
		// GUI 按查看者界面语言渲染；finding 覆盖名称/详情时清空快照（覆盖文本是 POC 代码
		// 生成的单语言字符串，语言快照不再适用，GUI 回退平面字段）。
		// TextsSource="template"：文本来自 POC 模板库，展示时控制器实时回库取最新（改模板后历史结果自动更新）；
		// finding 覆盖后同样清空（覆盖文本不来自模板）。
		DefaultLanguage: form.DefaultLanguage,
		Languages:       form.Languages,
		TextsSource:     "template",
		DetectMethod:    form.DetectMethod, //检测方式（2026-11-01）：随模板上报，GUI 标注版本指纹类发现
	}

	// 用 finding 覆盖漏洞名/详情/证据/CVE
	if finding.Name != "" {
		detail.VulnName = finding.Name
		detail.Languages = nil  //POC 代码生成的发现名为单语言文本，语言快照失效
		detail.TextsSource = "" //快照失效 → 不再标注"来自模板库实时取值"
	}
	if finding.Detail != "" {
		detail.IssueDescription = finding.Detail
		detail.Languages = nil //POC 代码生成的发现详情为单语言文本，语言快照失效
		detail.TextsSource = ""
	}
	if finding.CVEId != "" {
		detail.CveID = finding.CVEId
	}
	if finding.Request != "" || finding.Response != "" {
		detail.Requests = append(detail.Requests, conf.RequestData{
			RequestID:    conf.UUID("req-"),
			Index:        0,
			RequestData:  finding.Request,
			ResponseData: finding.Response,
			SourceTag:    "poc", // URL 级发现来源短代码（2026-09-11 语言无关，GUI 渲染时经语言包映射文案；与 yaml POC 同口径）
		})
	} else if finding.Evidence != "" {
		detail.Requests = append(detail.Requests, conf.RequestData{
			RequestID:    conf.UUID("req-"),
			Index:        0,
			ResponseData: finding.Evidence,
			SourceTag:    "poc", // URL 级发现来源短代码（2026-09-11 语言无关，GUI 渲染时经语言包映射文案；与 yaml POC 同口径）
		})
	}

	_ = conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", detail)
}

// loadSpecialRules 从漏洞模板的 MatchRules[].SpecialRules 提取专项漏洞规则
func loadSpecialRules(form *conf.VulnFormYaml) []conf.SpecialRule {
	var rules []conf.SpecialRule
	if form == nil {
		return rules
	}
	for _, mr := range form.MatchRules {
		if len(mr.SpecialRules) > 0 {
			rules = append(rules, mr.SpecialRules...)
		}
	}
	return rules
}

// getAppErrorCheckConfig 检查任务选中的漏洞模板是否包含 vuln-000006（全局应用错误检测）
// 返回 (是否启用, 应用错误漏洞模板)。若启用但本地无该模板则模板为 nil。
func getAppErrorCheckConfig(newTaskWebConf conf.NewWebScanTaskConfig) (bool, *conf.VulnFormYaml) {
	return getGlobalVulnForm(newTaskWebConf, "vuln-000006")
}

// getS3CheckConfig 检查任务选中的漏洞模板是否包含 vuln-000005（全局 S3 存储桶检测）
func getS3CheckConfig(newTaskWebConf conf.NewWebScanTaskConfig) (bool, *conf.VulnFormYaml) {
	return getGlobalVulnForm(newTaskWebConf, "vuln-000005")
}

// getSensitiveCheckConfig 检查任务选中的漏洞模板是否包含 vuln-000007（全局敏感信息匹配检测）
func getSensitiveCheckConfig(newTaskWebConf conf.NewWebScanTaskConfig) (bool, *conf.VulnFormYaml) {
	return getGlobalVulnForm(newTaskWebConf, "vuln-000007")
}

// getGlobalVulnForm 通用：判断任务选中的漏洞模板是否包含指定 vulnIde，并返回其模板
func getGlobalVulnForm(newTaskWebConf conf.NewWebScanTaskConfig, vulnIde string) (bool, *conf.VulnFormYaml) {
	for _, vid := range newTaskWebConf.SelectedVulnIds {
		if vid == vulnIde {
			conf.LTask.Lock()
			f, ok := conf.GConf.POC.GoPoc[vid]
			conf.LTask.Unlock()
			if ok {
				cp := f // 拷贝，避免并发修改共享模板
				return true, &cp
			}
			return true, nil
		}
	}
	return false, nil
}

// ForTaskStartOld 循环所有被动流量数据包启动单个数据包POC扫描功能
//
// newTaskWebConf 任务基本配置
func ForTaskStartOld(newTaskWebConf conf.NewWebScanTaskConfig) {
	allHttpPack := common.CopyHttpCapPack(newTaskWebConf.TaskIde, newTaskWebConf.HttpSelectedScanUrlRowIde, true)
	scanAllPack := make([]conf.HttpCapturedFlow, 0)
	hashTemp := make(map[string]string)

	//先查计算一遍所有需要扫描的数据Hash值，方便后续扫描进度显示比较准确一些
	for _, httpPack := range allHttpPack {
		//计算数据包的Hash值
		hash := T.CalcRequestPackHash(httpPack.Method, httpPack.URL, common.ParseHeaders(T.ToStr(httpPack.RequestHeadersRaw)), httpPack.RequestBody)
		if hashTemp[hash] == "" {
			scanAllPack = append(scanAllPack, httpPack)
			hashTemp[hash] = hash
		}
	}

	//计算Web扫描任务[%s]URL地址Hash完成,共发现可扫描URL[%d]个
	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.ForTaskStart-01"}, "", newTaskWebConf.TaskName, newTaskWebConf.TaskIde, len(scanAllPack))
	allHttpPack = make([]conf.HttpCapturedFlow, 0) //清空掉复制的数据包,节省内存

	// 根域名标记（2026-10-21）：旧版循环链路同样要在裁剪/分发前落到包上（见 rootDomain.go）
	ApplyRootDomainMarks(newTaskWebConf.HttpRootDomainMarks, scanAllPack)
	// semaphore：同时最多运行 newTaskWebConf.ScanConcurrency 个 goroutine
	sem := make(chan struct{}, newTaskWebConf.ScanConcurrency)

	var wg sync.WaitGroup
	for _, httpPack := range scanAllPack {
		if httpPack.Domain != "" { //扫描的URL为空的情况下，实际扫描没有任何意义
			hash := T.CalcRequestPackHash(httpPack.Method, httpPack.URL, common.ParseHeaders(T.ToStr(httpPack.RequestHeadersRaw)), httpPack.RequestBody)
			// 先从全局里面判断这个数据包或者相同的数据包是否已经扫描过
			conf.LTask.Lock()
			taskInfo := conf.GConf.TaskRun[newTaskWebConf.TaskIde]
			if taskInfo.ScanCompletedHash == nil {
				taskInfo.ScanCompletedHash = make(map[string]string)
			}
			needScan := false
			if taskInfo.ScanCompletedHash[hash] == "" {
				taskInfo.ScanCompletedHash[hash] = hash
				conf.GConf.TaskRun[newTaskWebConf.TaskIde] = taskInfo
				needScan = true
			}

			conf.LTask.Unlock()

			if needScan {
				// 只有真正启动协程才占用 semaphore
				sem <- struct{}{}
				wg.Add(1)
				pack := httpPack

				go func() {
					defer wg.Done()
					defer func() {
						<-sem
					}()

					WebTaskScan(newTaskWebConf, &pack)
				}()
			}
		}

	}

	// 等待所有协程结束
	wg.Wait()

}

// WebTaskScan 单个 HTTP 包的完整扫描流程
//
// newWebTaskConf 任务基本配置信息
//
// httpPack 一个Http被动流量数据包
//
// 返回值:

func WebTaskScan(newWebTaskConf conf.NewWebScanTaskConfig, httpPack *conf.HttpCapturedFlow) {
	ctx, cancel := context.WithCancel(context.Background())
	// 1. 无论如何，退出时必须释放 context 资源（最先声明，最后执行）
	defer cancel()

	// 2. 注册到全局管理器，拿到唯一的自增 id (取代不安全的 slice index)
	id := GlobalTaskManager.Register(newWebTaskConf.TaskIde, cancel)
	// 3. 退出时精准注销自己（后声明，先执行：先注销，再执行 cancel 释放）
	defer GlobalTaskManager.Unregister(newWebTaskConf.TaskIde, id)

	conf.LogDebug(conf.LogOption{LangKey: "scan.scanInit-02"}, "", httpPack)

	conf.TaskInfo(newWebTaskConf.TaskIde, conf.LogOption{TargetUUID: newWebTaskConf.SourceUUID, LangKey: "scan.WebTaskScan-01"}, "", newWebTaskConf.TaskName, newWebTaskConf.TaskIde, httpPack.URL)
	NewPocScan(newWebTaskConf, httpPack, newWebTaskConf.SelectedVulnIds, ctx)
}

// NewPocScan 遍历 POC 列表逐一扫描，支持 ctx 随时取消
func NewPocScan(newTaskWebConf conf.NewWebScanTaskConfig, httpPack *conf.HttpCapturedFlow, vulnIde []string, ctx context.Context) {
	if len(vulnIde) < 1 {
		return
	}

	//  初始化指针，为其分配内存空间（此时内部的 Rules 切片为 nil，Total 为 0）
	var hookRules *conf.HookRules = new(conf.HookRules)

	// 如果你的深拷贝函数需要内部切片也提前有空间（可选）：
	hookRules.Rules = make([]conf.HookList, 0)
	DeepCopyHookRules(hookRules) //深拷贝全局Hook规则

	allPoc := conf.DeepCopyVulnFormYamlList(vulnIde)
	for _, onePoc := range allPoc {
		select {
		case <-ctx.Done():
			conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.NewPocScan-01"}, "", newTaskWebConf.TaskName, newTaskWebConf.TaskIde, httpPack.URL)

			conf.LogDebug(conf.LogOption{LangKey: "scan.scanInit-03"}, "", newTaskWebConf.TaskIde)
			return
		default:
		}

		// 检查任务是否启用全局检测（应用错误 v6 / S3 v5 / 敏感信息 v7）
		enableAppError, appErrorForm := getAppErrorCheckConfig(newTaskWebConf)
		enableS3, s3Form := getS3CheckConfig(newTaskWebConf)
		enableSensitive, sensitiveForm := getSensitiveCheckConfig(newTaskWebConf)

		scanner, err := NewScanner(ScannerOption{
			ParentCtx:            ctx,
			VulnForm:             &onePoc,
			Flow:                 httpPack,
			TaskIde:              newTaskWebConf.TaskIde,
			UUID:                 newTaskWebConf.SourceUUID,
			Timeout:              newTaskWebConf.Timeout,    //扫描超时时间
			MaxRetry:             newTaskWebConf.RetryCount, //最大重试次数
			Proxy:                newTaskWebConf.SecTestProxyAddress,
			HookRules:            hookRules, //全局Hook规则
			IgnoreCertErrors:     true,
			AllowRedirects:       true,
			ScanSeed:             newTaskWebConf.ScanSeed,         //扫描速度/深度（特权漏洞检测 payload 数量依据）
			EnableAppErrorCheck:  enableAppError,                  //全局应用错误检测
			AppErrorVulnForm:     appErrorForm,                    //应用错误漏洞模板（vuln-000006）
			EnableS3Check:        enableS3,                        //全局 S3 存储桶检测
			S3VulnForm:           s3Form,                          //S3 存储桶漏洞模板（vuln-000005）
			EnableSensitiveCheck: enableSensitive,                 //全局敏感信息检测
			SensitiveVulnForm:    sensitiveForm,                   //敏感信息漏洞模板（vuln-000007）
			SpecialRules:         loadSpecialRules(sensitiveForm), //专项漏洞规则（vuln-000007 模板 MatchRule.SpecialRules）
			EnableTimeDeferral:   true,                            //耗时对比命中延迟到任务结束复验（2026-10-22）
		})
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.scanInit-04"}, "", newTaskWebConf.TaskIde, err)
			continue
		}

		_, found, err := scanner.Run()
		_ = found
		_ = err
	}
}
