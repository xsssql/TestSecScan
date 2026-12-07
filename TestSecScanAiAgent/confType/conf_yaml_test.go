package confType

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTestYaml 写临时配置文件并让 GConf.YamlFile 指向它
func writeTestYaml(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "AiAgent.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写测试配置失败: %v", err)
	}
	GConf.YamlFile = path
	clearYamlData()
	t.Cleanup(clearYamlData)
}

// clearYamlData 清空内存配置（必须持锁：GetYaml/SetYaml 会在其它 goroutine 访问）。
// 注意 GetYaml 每次都会从磁盘重建，这里的清理只为避免上一个用例的键残留。
func clearYamlData() {
	yamlMu.Lock()
	defer yamlMu.Unlock()
	yamlData = make(map[string]string)
}

// 回归（2026-09-01）：loadYamlFile 此前用 map[string]string 接收整个文件，
// 嵌套 ai: 块解码为 map 无法赋给 string → yaml TypeError → 内存配置全空 →
// EnsureDefaultConfig 把用户手工修改的 TcpKey 覆盖回出厂默认，导致与控制器密钥不一致、
// AiAgent 永远注册不上（GUI AI 引擎节点/在线列表全空）。
func TestLoadYamlFileNestedKeys(t *testing.T) {
	writeTestYaml(t, `ai:
  ControllerAddr: "10.0.0.8:8812"
  TcpKey: "UserCustomKey123"
  UUID: "ai-test0001"
  HeartbeatSec: 15
`)
	loadYamlFile()
	if got := GetYaml("ai.TcpKey", ""); got != "UserCustomKey123" {
		t.Fatalf("嵌套 ai.TcpKey 读取失败: %q", got)
	}
	if got := GetYaml("ai.ControllerAddr", ""); got != "10.0.0.8:8812" {
		t.Fatalf("嵌套 ai.ControllerAddr 读取失败: %q", got)
	}
	if got := GetYamlInt("ai.HeartbeatSec", 10); got != 15 {
		t.Fatalf("嵌套整型 ai.HeartbeatSec 读取失败: %d", got)
	}
}

// 兼容旧版扁平键格式（顶层 "ai.TcpKey:" 直接写）
func TestLoadYamlFileFlatKeys(t *testing.T) {
	writeTestYaml(t, "ai.TcpKey: FlatKey456\nai.UUID: ai-flat0001\n")
	loadYamlFile()
	if got := GetYaml("ai.TcpKey", ""); got != "FlatKey456" {
		t.Fatalf("扁平 ai.TcpKey 读取失败: %q", got)
	}
}

// EnsureDefaultConfig 不得覆盖用户已配置的 TcpKey（文件解析成功的前提下）
func TestEnsureDefaultConfigKeepsUserKey(t *testing.T) {
	writeTestYaml(t, "ai:\n  TcpKey: \"UserKey789\"\n")
	EnsureDefaultConfig()
	if got := GetYaml("ai.TcpKey", ""); got != "UserKey789" {
		t.Fatalf("EnsureDefaultConfig 覆盖了用户 TcpKey: %q", got)
	}
	// 缺失键补默认值
	if got := GetYamlInt("ai.ReconnectSec", 0); got != 30 {
		t.Fatalf("缺失键未补默认值 ReconnectSec=%d", got)
	}
}

// 回归（2026-09-19）：控制器把引导令牌写进本端配置文件后，**无需重启 AiAgent** 就必须能读到。
//
// 事故现象：AiAgent 是长驻进程，此前 GetYaml 只读启动时的内存快照，控制器事后写入的
// EnrollToken 永远看不见，日志无限刷「本地无可用证书且未配置注册令牌」，
// 而配置文件里其实已经有令牌了（扫描节点因为每次重读磁盘所以不受影响）。
func TestGetYamlSeesTokenWrittenAfterStartup(t *testing.T) {
	writeTestYaml(t, "ai:\n  ControllerAddr: \"127.0.0.1:8812\"\n  TcpSec:\n    EnrollToken: \"\"\n")
	loadYamlFile() // 模拟启动时加载：此时还没有令牌
	if got := GetYaml("ai.TcpSec.EnrollToken", ""); got != "" {
		t.Fatalf("启动时不应有令牌，实际 %q", got)
	}

	// 控制器在运行期补写令牌（直接改磁盘文件，不经过本进程）
	const token = "tss1_eRzibjQOkBR8o0DI3yNjb7cf2t1UNC9mO7eKB41ZNPU"
	if err := os.WriteFile(GConf.YamlFile,
		[]byte("ai:\n  ControllerAddr: \"127.0.0.1:8812\"\n  TcpSec:\n    EnrollToken: \""+token+"\"\n"), 0o644); err != nil {
		t.Fatalf("补写令牌失败: %v", err)
	}

	// 不重启、不显式 reload：下一次读取就必须拿到
	if got := GetYaml("ai.TcpSec.EnrollToken", ""); got != token {
		t.Fatalf("控制器补写的令牌未被读到（需要重读磁盘）: %q", got)
	}
	// 三层嵌套键同样要能读到（控制器写入的是 ai.TcpSec.EnrollToken）
	if got := GetYaml("ai.ControllerAddr", ""); got != "127.0.0.1:8812" {
		t.Fatalf("重读后其它键读取失败: %q", got)
	}
}

// 回归（2026-09-19）：配置文件被写坏（控制器正在写一半）时，必须**保留上一次的值**，
// 不得把内存配置清空——清空会让 TcpKey 瞬间变空，比读到旧值危险得多。
func TestGetYamlKeepsLastGoodValuesOnParseError(t *testing.T) {
	writeTestYaml(t, "ai:\n  TcpKey: \"GoodKey123\"\n")
	if got := GetYaml("ai.TcpKey", ""); got != "GoodKey123" {
		t.Fatalf("初始读取失败: %q", got)
	}
	// 写一个非法 YAML（模拟"读到写了一半的文件"）
	if err := os.WriteFile(GConf.YamlFile, []byte("ai:\n  TcpKey: \"unterminated\n\tbad: [\n"), 0o644); err != nil {
		t.Fatalf("写坏文件失败: %v", err)
	}
	if got := GetYaml("ai.TcpKey", "FALLBACK"); got != "GoodKey123" {
		t.Fatalf("解析失败时应保留上一次的值，实际 %q", got)
	}
}
