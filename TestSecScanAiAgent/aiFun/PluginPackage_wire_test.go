package aiFun

// AiAgent 侧应用插件「下发→落盘」线协议护栏（2026-10-14，见 CLAUDE.md 3.640）。
//
// 与扫描节点 `scanFun/PluginPackage_wire_test.go` 同源：控制器一律经 `SendTcpDataJson`
// 下发（body = `{"CommandA":...,"Data":{...}}`），`tcpData.Data` 是**整帧原文**，
// 内层另存于 `tcpData.JsonCommandAndData.Data`。此前 AddPluginPackage/DeletePluginPackage
// 直接在整帧顶层取 `uuid`/`zipBase64` ⇒ 永远取不到 ⇒ 静默 return：
// 代理侧插件包从未落盘，且没有任何失败日志（"只落盘不执行"之前就已经卡在更前面）。

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
	T "github.com/xsssql/tools/tools"
)

// isolateAgentRoot 把 AiAgent 运行根目录重定向到临时目录（TSS_ROOT 为 tcpsec 显式覆盖口）
func isolateAgentRoot(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "AiConfig"), 0o755); err != nil {
		t.Fatalf("准备临时代理根目录失败: %v", err)
	}
	t.Setenv("TSS_ROOT", tmp)
	if got := conf.GetDIr(); !strings.HasPrefix(got, tmp) {
		t.Fatalf("GetDIr 未被 TSS_ROOT 重定向：%s（期望以 %s 开头）", got, tmp)
	}
	return tmp
}

// agentWireTcpData 模拟 AiAgent 收到的整帧（Command3Str=发往哪个代理，不是插件 uuid）
func agentWireTcpData(commandA string, data any, cmd3 string) conf.TcpDataType {
	body, _ := json.Marshal(map[string]any{"CommandA": commandA, "Data": data})
	td := conf.TcpDataType{
		UUID:        "ctrl-uuid",
		Command1Str: "aiagent",
		Command2Str: commandA,
		Command3Str: cmd3,
		Data:        body,
	}
	td.JsonCommandAndData.CommandA = commandA
	td.JsonCommandAndData.Data, _ = T.JsonGetByPath(body, "Data", true)
	return td
}

// agentPluginZip 按控制器 `pluginPackDir` 口径打包（顶层固定 Plugin/）
func agentPluginZip(t *testing.T, srcRoot string) []byte {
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

// TestAgentAddPluginPackage_ControllerWireShape 控制器真实报文 → 插件必须落到
// AiConfig/plugins/<uuid>/（含 build/*.wasm），且不得用目标代理 UUID 当目录名。
func TestAgentAddPluginPackage_ControllerWireShape(t *testing.T) {
	root := isolateAgentRoot(t)

	src := filepath.Join(t.TempDir(), "pack")
	const uuid = "plugin-wiretest-agent"
	if err := os.MkdirAll(filepath.Join(src, "aiagent", uuid, "build"), 0o755); err != nil {
		t.Fatalf("准备源目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, "aiagent", uuid, "build", uuid+".wasm"), []byte("FAKE"), 0o644); err != nil {
		t.Fatalf("写测试 wasm 失败: %v", err)
	}
	zipData := agentPluginZip(t, src)

	b64 := base64.StdEncoding.EncodeToString(zipData)
	td := agentWireTcpData("AddPluginPackage",
		map[string]any{"uuid": uuid, "zipBase64": b64},
		"agent-0123456789abcdef") // 目标代理 UUID —— 绝不能当插件 uuid

	// 契约钉死：整帧顶层没有 zipBase64（它在内层 Data 之下）
	if got := T.JsonGetByPathStr(td.Data, "zipBase64"); got != "" {
		t.Fatalf("整帧顶层的 zipBase64 不应存在，实测 %q", got)
	}

	AddPluginPackage(nil, td)

	if _, err := os.Stat(filepath.Join(root, "AiConfig", "plugins", uuid, "build", uuid+".wasm")); err != nil {
		t.Fatalf("插件未落盘到 AiConfig/plugins/%s/build/%s.wasm: %v", uuid, uuid, err)
	}
	if _, err := os.Stat(filepath.Join(root, "AiConfig", "plugins", "agent-0123456789abcdef")); err == nil {
		t.Error("把目标代理 UUID 当成了插件 uuid（会装到错误目录，插件永远加载不到）")
	}
}

// TestAgentDeletePluginPackage_ControllerWireShape 删除必须从内层取 uuid（广播时 Command3Str="aiagent"）
func TestAgentDeletePluginPackage_ControllerWireShape(t *testing.T) {
	root := isolateAgentRoot(t)
	const uuid = "plugin-wiretest-agent2"
	if err := os.MkdirAll(filepath.Join(root, "AiConfig", "plugins", uuid, "build"), 0o755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}

	DeletePluginPackage(nil, agentWireTcpData("DeletePluginPackage", map[string]any{"uuid": uuid}, "aiagent"))

	if _, err := os.Stat(filepath.Join(root, "AiConfig", "plugins", uuid)); err == nil {
		t.Error("插件目录未被删除（删除指令失效会让已下线的插件永久残留）")
	}
}
