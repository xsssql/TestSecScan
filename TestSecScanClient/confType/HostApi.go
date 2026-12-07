package confType

// HostApi.go —— 扫描节点 wasm 插件「宿主能力版本」（2026-09-27 新增）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 插件 wasm 是**静态导入**宿主导出函数的（`//go:wasmimport env app_free_port` 之类）：
// 节点二进制里没有这个导出，实例化就直接失败，表现为"该插件在本节点完全加载不了"。
// 此前平台没有任何校核 —— 控制器把新插件广播给全部节点，老节点收下后加载失败，
// 只能靠"整包同版本发布"兜着（用户反馈：minScanVersion 字段写了却从没人读）。
//
// 本版本号是**能力集合的单调序号**：宿主每新增/变更一个导出函数（或既有函数的载荷
// 结构），必须把本值 +1。插件在 info.yaml 里声明 `minHostApi`，控制器分发前逐个节点
// 比对（见 TestSecController/dispatch/PluginVersionGate.go）：
//   - 节点上报的 HostApi < 插件要求 → **不下发**，留痕并计数回给 GUI（绝不发一个装了
//     就报错的包过去）；
//   - 节点升级后重新注册 → 下一轮对账自然补发。
//
// 强制刷新机制（关键，防"忘了加版本号"）：scanVuln/wasmApp/host_api_version_test.go
// 用黄金表钉住「每个版本的导出函数集合」，改动 host.go 的导出表却不改本常量时，
// 该测试直接失败并提示应改成的值。
//
// 版本史：
//
//	1 = 基线：app_log / app_send_tcp / app_send_tcp_json / app_tcp_received_data / app_call /
//	    app_t / app_config / app_node_info / app_set_timeout / app_exec_tool / app_read_file /
//	    app_write_file / app_spawn_tool / app_stop_tool / app_tool_status / app_http_request /
//	    app_http_replay / app_task_env / app_list_dir（19 个）
//	2 = 新增 app_free_port（插件可申请空闲端口，避免并发任务撞端口）；
//	    app_task_env 载荷新增 secTestProxy（任务「安全测试代理设置」）
//	3 = 新增 app_register_fs_entry（插件运行时自动登记「插件目录沙箱」条目。
//	    这是 2026-10-12 的插件文件访问模型的入口：登记不等于授权，仍需管理员开关）
//	4 = 新增 app_dns_get / app_dns_set（DNS 语义化能力：Windows 在注册表、macOS 走 scutil，
//	    不是文件 ⇒ 文件接口覆盖不了；跨平台差异留在宿主 linuxMacWin。
//	    授权走插件目录沙箱的能力键 system.dns，读/写各自独立）
//	5 = 新增 app_crawler_takeover（2026-11-06：插件登记「自动化爬虫接管」配置的公开扩展点，
//	    内置爬虫每轮开始时读快照切换引擎策略；登记表按调用方插件 uuid 归属、随 LoadAll 重建）
const HostApiVersion = 5

// HostApiVersion1Exports / HostApiVersion2Exports 各版本的导出函数集合（与 wasmApp/host.go 逐字对应）。
// 仅供护栏测试与排障使用；生产代码只读 HostApiVersion。
var HostApiVersion1Exports = []string{
	"app_log", "app_send_tcp", "app_send_tcp_json", "app_tcp_received_data", "app_call",
	"app_t", "app_config", "app_node_info", "app_set_timeout", "app_exec_tool",
	"app_read_file", "app_write_file", "app_spawn_tool", "app_stop_tool", "app_tool_status",
	"app_http_request", "app_http_replay", "app_task_env", "app_list_dir",
}

// HostApiVersion2Exports = v1 + app_free_port
var HostApiVersion2Exports = append(append([]string{}, HostApiVersion1Exports...), "app_free_port")

// HostApiVersion3Exports = v2 + app_register_fs_entry
var HostApiVersion3Exports = append(append([]string{}, HostApiVersion2Exports...), "app_register_fs_entry")

// HostApiVersion4Exports = v3 + app_dns_get / app_dns_set（DNS 语义化能力）
var HostApiVersion4Exports = append(append([]string{}, HostApiVersion3Exports...), "app_dns_get", "app_dns_set")

// HostApiVersion5Exports = v4 + app_crawler_takeover（自动化爬虫接管）
var HostApiVersion5Exports = append(append([]string{}, HostApiVersion4Exports...), "app_crawler_takeover")
