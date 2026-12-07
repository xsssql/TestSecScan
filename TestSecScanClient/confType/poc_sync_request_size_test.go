package confType

// poc_sync_request_size_test.go —— PocSync 指纹请求体尺寸护栏（2026-11-21）
//
// 由来（用户实测：节点 POC 内容变更后重连，增量同步静默失效）：
// 控制器 PocSync 入口的反 DoS 上限是 2MB（IsJSONBytesAntiDoS(data, 2, 15)），而
// BuildPocSyncRequest 的载荷随 POC 库规模线性增长——1.5 万份 POC 时 Details（逐份
// SHA-256）+ AllIdes 已经贴着 2MB。超限的请求会被 handler **静默拒绝**
//（`_ = IsJSONBytesAntiDoS(...); if err != nil { return }`），表现为
// "增量同步永远不触发、只有清空节点缓存全量同步才生效"。
//
// 本测试把"全量库指纹请求的线上的真实尺寸"钉在护栏里：一旦加对象（更多 POC / 更长
// VulnIde / 指纹字段扩容）导致请求逼近上限，测试先红，逼着同步改分片或调上限，
// 而不是像本次一样在用户环境静默断链。

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// TestBuildPocSyncRequestSizeUnderControllerCap 全量库（1.5 万份量级）指纹请求必须留足上限余量。
// 控制器 PocSync 入口当前上限 16MB（2026-11-21 从 2MB 上调，见 dispatch/PocSync.go）；
// 这里按 1.6 万份真实长度形态的 VulnIde 构造请求并断言落在上限的 1/2 以内，
// 给后续库增长留出至少 2 倍余量。
func TestBuildPocSyncRequestSizeUnderControllerCap(t *testing.T) {
	const pocCount = 16000
	// ⚠️ 不能持 LTask 调 BuildPocSyncRequest（它内部自己加锁 → 死锁）；
	// 测试进程无并发读者，直接赋值后调用即可。
	oldHashes := GConf.POC.YamlHashes
	oldKey := GConf.POC.Key
	GConf.POC.Key = "0123456789abcdef"
	GConf.POC.YamlHashes = make(map[string]string, pocCount)
	for i := 0; i < pocCount; i++ {
		// 真实库里的 VulnIde 形态：短（vuln-Tss-10054）、长（41 字符 UUID 形态）、中文产品长名。
		switch i % 3 {
		case 0:
			GConf.POC.YamlHashes[fmt.Sprintf("vuln-Tss-%d", 1000+i)] = strings.Repeat("a", 64)
		case 1:
			GConf.POC.YamlHashes[fmt.Sprintf("vuln-%08x-%04x-%04x-%04x-%012x", i, i, i, i, i)] = strings.Repeat("b", 64)
		default:
			GConf.POC.YamlHashes[fmt.Sprintf("vuln-conv4-CVE-%d-%d", 2000+i%30, i)] = strings.Repeat("c", 64)
		}
	}
	req := BuildPocSyncRequest()
	GConf.POC.YamlHashes = oldHashes
	GConf.POC.Key = oldKey

	if len(req.Details) != pocCount {
		t.Fatalf("Details 数量不符: %d != %d", len(req.Details), pocCount)
	}
	wire, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	sizeMB := float64(len(wire)) / 1024 / 1024
	t.Logf("PocSync 请求体实测 %.2f MB（%d 条 Details）", sizeMB, len(req.Details))
	if sizeMB > 8.0 { // 控制器上限 16MB 的一半：给库增长留 2 倍余量
		t.Fatalf("PocSync 请求体 %.2f MB 已超过余量红线 8MB（控制器上限 16MB）——请改分片上报或上调上限并同步本测试", sizeMB)
	}
}
