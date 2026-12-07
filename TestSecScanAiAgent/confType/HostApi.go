package confType

// HostApi.go —— AiAgent 插件「宿主能力版本」（2026-09-27 新增）
//
// 与扫描节点 confType/HostApi.go 同名同语义，但**编号独立**：两端各自有自己的插件宿主，
// 能力集合不同，共用一个数迟早对不上（一个加了接口、另一个没有，版本号却一起涨）。
//
// ★ 2026-10-13：AiAgent **已引入 wasm 插件宿主**（aiAgent/pluginHost），插件不再"只落盘不执行"，
// 并新增了宿主导出函数（aia_*）。按本文件既有约定（"一旦引入 wasm 插件宿主必须 +1"）递增到 2。
//
// 版本史：
//
//	1 = 基线：插件整包分发（AiConfig/plugins/<uuid>），无 wasm 宿主导出（只落盘、不执行）
//	2 = 引入 wasm 插件宿主 + 5 个宿主导出：
//	    aia_log / aia_read_file / aia_write_file / aia_register_fs_entry / aia_set_timeout
//	    其中 aia_read_file / aia_write_file 走「插件目录沙箱」注册表（host=aiagent），
//	    登记 ≠ 放行；aia_register_fs_entry 用于运行时自动登记（与扫描端 app_register_fs_entry 同语义）。
//	3 = 新增 aia_dns_get / aia_dns_set（DNS 语义化能力：Windows 在注册表、macOS 走 scutil，
//	    不是文件 ⇒ 文件接口覆盖不了；跨平台差异留在宿主 linuxMacWin。
//	    授权走插件目录沙箱的能力键 system.dns，读/写各自独立）
const HostApiVersion = 3

// HostApiVersion1Exports / HostApiVersion2Exports 各版本的导出函数集合
// （与 aiAgent/pluginHost/host.go 的 registerHostFunctions 逐字对应）。
// 仅供护栏测试与排障使用；生产代码只读 HostApiVersion。
var HostApiVersion1Exports = []string{} // 基线：无 wasm 宿主导出

// HostApiVersion2Exports = v1 + AiAgent 插件宿主的全部 aia_* 导出
var HostApiVersion2Exports = []string{
	"aia_log", "aia_read_file", "aia_write_file", "aia_register_fs_entry", "aia_set_timeout",
}

// HostApiVersion3Exports = v2 + app/aia_dns_get / dns_set（DNS 语义化能力）
var HostApiVersion3Exports = append(append([]string{}, HostApiVersion2Exports...), "aia_dns_get", "aia_dns_set")
