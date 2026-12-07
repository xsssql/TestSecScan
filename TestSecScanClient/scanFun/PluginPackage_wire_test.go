package scanFun

// 应用插件「下发→落盘」线协议护栏（2026-10-14，见 CLAUDE.md 3.640）。
//
// 用户报障：插件（SqlmapApi 检测）已在控制器启用、任务也扫完了，但**插件完全没动静**，
// 节点任务日志里连一行转发 sqlmapapi 的痕迹都没有，**也没有任何失败原因**。
//
// 真因：控制器一律经 `SendTcpDataJson` 下发，body 是 `{"CommandA":...,"Data":{...}}`，
// 而 `tcpData.Data` 存的是**整帧原文**（内层另存于 `tcpData.JsonCommandAndData.Data`）。
// 节点侧三个 handler 却直接在整帧顶层取 `uuid` / `zipBase64` / `config` —— 都在内层
// `Data` 之下，**永远取不到** ⇒ 每个 handler 都在第一道校验处静默 return：
// 插件包从未落盘（`scan-poc/plugin/` 一直为空）、配置即使写了也是整帧原文
// （wasm 读 `Enabled` 取不到 → 按缺省 **false** → 静默不工作）。控制器还以为已装过
// （`.distributed.json` 有记录），只在 5 分钟一轮的指纹对账里反复重发、反复无效。
//
// 本文件用**控制器真实的报文形状**做端到端复现（= 联机调试的最小化），任何一处退回
// "读整帧顶层字段"都会立刻失败。

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// isolateScanRoot 把节点的运行根目录重定向到临时目录（TSS_ROOT 是 tcpsec 的显式覆盖口），
// 用例结束后自动还原；顺带建好 ScanConfig（resolveUnderRoot 需要它确认"根"）。
func isolateScanRoot(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "ScanConfig"), 0o755); err != nil {
		t.Fatalf("准备临时节点根目录失败: %v", err)
	}
	t.Setenv("TSS_ROOT", tmp)
	// 自检：重定向必须真的生效，否则用例会写进真实 scan-poc
	if got := conf.PocRootDir(); !strings.HasPrefix(got, tmp) {
		t.Fatalf("PocRootDir 未被 TSS_ROOT 重定向：%s（期望以 %s 开头）", got, tmp)
	}
	return tmp
}

// buildPluginPackageZip 按控制器 `pluginPackDir` 的口径打包：遍历 srcRoot，
// 每个文件写成 "Plugin/" + 相对路径（顶层固定 Plugin/ 前缀）。
func buildPluginPackageZip(t *testing.T, srcRoot string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := filepath.Walk(srcRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, rerr := filepath.Rel(srcRoot, path)
		if rerr != nil {
			return rerr
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		fw, cerr := zw.Create("Plugin/" + filepath.ToSlash(rel))
		if cerr != nil {
			return cerr
		}
		_, werr := fw.Write(data)
		return werr
	})
	if err != nil {
		t.Fatalf("打包测试插件失败: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("关闭 zip 失败: %v", err)
	}
	return buf.Bytes()
}

// writeFileT 写文件并自动建目录
func writeFileT(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
}

// controllerWireBody 组装控制器真实下发的整帧 body（SendTcpDataJson 的产物）
func controllerWireBody(t *testing.T, commandA string, data any) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{"CommandA": commandA, "Data": data})
	if err != nil {
		t.Fatalf("组装报文失败: %v", err)
	}
	return body
}

// wireTcpData 模拟节点收到的帧：Data=整帧原文，Command3Str=发往哪个节点（不是插件 uuid）
func wireTcpData(body []byte) conf.TcpDataType {
	td := conf.TcpDataType{
		UUID:        "ctrl-uuid",
		Command1Str: "scan",
		Command2Str: "AddPluginPackage",
		Command3Str: "scan-eddf605d", // 目标节点 UUID —— 绝不能当插件 uuid 用
		Data:        body,
	}
	td.JsonCommandAndData.CommandA = T.ToStr(mustJSONPath(body, "CommandA"))
	td.JsonCommandAndData.Data = mustJSONPath(body, "Data")
	return td
}

func mustJSONPath(body []byte, path string) []byte {
	v, _ := T.JsonGetByPath(body, path, true)
	return v
}

// TestAddPluginPackage_ControllerWireShape 端到端复现：控制器真实报文 → 插件必须落到
// scan-poc/plugin/<uuid>/（含 build/*.wasm 与嵌套 tools/ 子树），且不得用目标节点 UUID 当目录名。
func TestAddPluginPackage_ControllerWireShape(t *testing.T) {
	root := isolateScanRoot(t)

	// 造一个与控制器插件包同构的源目录（真实插件是 Plugin/scan/<uuid>/{build,tools,engine.json}）
	src := filepath.Join(t.TempDir(), "pack")
	const uuid = "plugin-wiretest-0001"
	writeFileT(t, filepath.Join(src, "scan", uuid, "build", uuid+".wasm"), "FAKE-WASM-CONTENT")
	writeFileT(t, filepath.Join(src, "scan", uuid, "engine.json"), `{"engine":"sqlmap"}`)
	writeFileT(t, filepath.Join(src, "scan", uuid, "tools", "sqlmap", "sqlmapapi.py"), "print('sqlmapapi')")

	zipData := buildPluginPackageZip(t, src)

	// 旧实现的"取字段位置"必须是取不到的 —— 这条断言把线协议契约钉死
	if got := T.JsonGetByPathStr(zipData, "x"); got != "" {
		_ = got
	}
	inner := map[string]any{"uuid": uuid, "zipBase64": base64.StdEncoding.EncodeToString(zipData)}
	body := controllerWireBody(t, "AddPluginPackage", inner)
	if got := T.JsonGetByPathStr(body, "zipBase64"); got != "" {
		t.Fatalf("整帧顶层的 zipBase64 不应存在（它在内层 Data 之下）——本用例正是为这个陷阱写的，实测取到 %q", got)
	}

	fun := &ScanFunClient{}
	fun.AddPluginPackage(nil, wireTcpData(body))

	dest := filepath.Join(root, "scan-poc", "plugin", uuid)
	if _, err := os.Stat(filepath.Join(dest, "build", uuid+".wasm")); err != nil {
		t.Fatalf("插件未落盘到 %s/build/%s.wasm：%v（扫描节点上 plugin/ 目录为空 = 插件永远不执行）", dest, uuid, err)
	}
	// 嵌套子树（插件自带 sqlmap 工具）必须一起保留
	if _, err := os.Stat(filepath.Join(dest, "tools", "sqlmap", "sqlmapapi.py")); err != nil {
		t.Errorf("插件包内嵌套文件丢失（tools/sqlmap/sqlmapapi.py）: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "engine.json")); err != nil {
		t.Errorf("插件包根文件丢失（engine.json）: %v", err)
	}
	// <插件id> 这一层必须被剥掉（否则 wasmApp 只认 <dest>/build/*.wasm，会加载出 0 个插件）
	if _, err := os.Stat(filepath.Join(dest, uuid)); err == nil {
		t.Errorf("插件包多剥了一层/没剥：不应存在 %s/%s（落盘布局必须是 <dest>/build/*.wasm）", dest, uuid)
	}
	// 目标节点 UUID 不得被当成插件 uuid 建目录
	if _, err := os.Stat(filepath.Join(root, "scan-poc", "plugin", "scan-eddf605d")); err == nil {
		t.Error("把目标节点 UUID 当成了插件 uuid —— 插件会装到错误目录里，wasmApp 永远加载不到")
	}
}

// TestAddPluginConfig_StoresConfigNotWrapper 配置体必须原样落盘（不能是整帧原文）：
// 否则节点侧 wasm 读 `Enabled` 取不到 → 缺省 false → 插件静默不工作（本次报障的另一半）。
//
// 同时钉死**路由字段语义**：Command3Str 是"发往哪个目标"（节点 UUID / "scan"），插件 uuid
// 在内层 Data —— 旧实现把插件 uuid 填在 Command3Str 上，而控制器 matchTarget 只认角色名 /
// 节点 UUID ⇒ 配置**一个节点都收不到**（第二个独立根因）。
func TestAddPluginConfig_StoresConfigNotWrapper(t *testing.T) {
	root := isolateScanRoot(t)
	const uuid = "plugin-sqlmap"
	const nodeUUID = "scan-eddf605d"
	const cfgJSON = `{"Enabled":"true","Host":"127.0.0.1","Port":"8775"}`

	// 控制器新形态：路由 = 节点 UUID；内层 Data = {uuid, config}
	body := controllerWireBody(t, "AddPluginConfig", map[string]any{"uuid": uuid, "config": cfgJSON})
	td := wireTcpData(body)
	td.Command2Str = "AddPluginConfig"
	td.Command3Str = nodeUUID // 路由目标，**不是**插件 uuid

	fun := &ScanFunClient{}
	fun.AddPluginConfig(nil, td)

	cfgPath := filepath.Join(root, "scan-poc", "plugin", uuid, "plugin.config.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("插件配置未落盘到 %s: %v", cfgPath, err)
	}
	if strings.TrimSpace(string(raw)) != cfgJSON {
		t.Fatalf("落盘的配置不是配置体本身：%q（写成整帧原文会让 wasm 读不到 Enabled、按缺省 false 处理）", string(raw))
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("落盘配置不是合法 kv JSON: %v", err)
	}
	if m["Enabled"] != "true" {
		t.Fatalf(`wasm 侧 cfgBool("Enabled") 必须读到 true，实测 %q`, m["Enabled"])
	}
	// 路由字段（节点 UUID）绝不能被当插件 uuid 建目录
	if _, serr := os.Stat(filepath.Join(root, "scan-poc", "plugin", nodeUUID)); serr == nil {
		t.Error("把路由目标（节点 UUID）当成了插件 uuid —— 配置会写到垃圾目录里，wasm 永远读不到")
	}

	// 内容未变 → 不重写（控制器对账轮次会周期性重推，避免每轮都重载插件运行时）
	sentinel := time.Unix(1000000, 0)
	if err := os.Chtimes(cfgPath, sentinel, sentinel); err != nil {
		t.Fatalf("准备 mtime 失败: %v", err)
	}
	fun.AddPluginConfig(nil, td)
	fi, serr := os.Stat(cfgPath)
	if serr != nil {
		t.Fatalf("stat 配置失败: %v", serr)
	}
	if !fi.ModTime().Equal(sentinel) {
		t.Errorf("配置内容未变化时不应重写文件（mtime 由哨兵 %v 变为 %v —— 每轮对账重写会重载插件运行时、打断在跑的工具进程）",
			sentinel, fi.ModTime())
	}

	// 内容变化 → 必须更新
	body2 := controllerWireBody(t, "AddPluginConfig", map[string]any{"uuid": uuid, "config": `{"Enabled":"false"}`})
	fun.AddPluginConfig(nil, wireTcpDataWithUUID(body2, nodeUUID))
	raw2, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(raw2), `"Enabled":"false"`) {
		t.Errorf("配置变化后必须更新，实测 %q", string(raw2))
	}

	// 兼容旧形态：内层直接是配置文本、插件 uuid 落在 Command3Str（老控制器）
	const legacyUUID = "plugin-legacy-0001"
	legacyBody := controllerWireBody(t, "AddPluginConfig", `{"Enabled":"true","Legacy":"1"}`)
	fun.AddPluginConfig(nil, wireTcpDataWithUUID(legacyBody, legacyUUID))
	legacyRaw, lerr := os.ReadFile(filepath.Join(root, "scan-poc", "plugin", legacyUUID, "plugin.config.json"))
	if lerr != nil {
		t.Fatalf("旧形态（内层直接是配置文本 + Command3Str 带插件 uuid）必须继续可用: %v", lerr)
	}
	if !strings.Contains(string(legacyRaw), `"Legacy":"1"`) {
		t.Errorf("旧形态配置落盘内容错误: %q", string(legacyRaw))
	}
}

// wireTcpDataWithUUID 同 wireTcpData，但把 Command3Str 设为给定值（路由目标）
func wireTcpDataWithUUID(body []byte, cmd3 string) conf.TcpDataType {
	td := wireTcpData(body)
	td.Command3Str = cmd3
	return td
}

// TestDeletePluginPackage_ControllerWireShape 删除指令同样必须从内层取 uuid：
// 广播时 Command3Str 是 "scan"（不是插件 uuid），旧代码取不到就整条删除失效。
func TestDeletePluginPackage_ControllerWireShape(t *testing.T) {
	root := isolateScanRoot(t)
	const uuid = "plugin-wiretest-0002"
	writeFileT(t, filepath.Join(root, "scan-poc", "plugin", uuid, "build", uuid+".wasm"), "x")

	body := controllerWireBody(t, "DeletePluginPackage", map[string]any{"uuid": uuid})
	td := wireTcpData(body)
	td.Command2Str = "DeletePluginPackage"
	td.Command3Str = "scan" // 广播标记

	fun := &ScanFunClient{}
	fun.DeletePluginPackage(nil, td)

	if _, err := os.Stat(filepath.Join(root, "scan-poc", "plugin", uuid)); err == nil {
		t.Error("插件目录未被删除（删除指令失效会让已下线的插件永远残留在节点上）")
	}
}
