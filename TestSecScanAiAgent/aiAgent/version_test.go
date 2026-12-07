package aiAgent

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestHeartbeatVersionMatchesSingleSource 心跳上报的版本号必须来自唯一来源。
//
// 由来（真实缺陷，2026-09-25 修复）：本文件此前是 `var agentVersion = "0.1.0-p4"`，
// 而注册上报（aiFun/Register.go）是 `const AgentVersion = "1.0.0"` —— **同一个进程向控制器
// 报了互相矛盾的两个版本号**（节点列表显示 1.0.0，心跳里是 0.1.0-p4）。
//
// 为什么这不是"小瑕疵"：自动升级用「本端版本 vs 清单里的目标版本」判断是否需要升级
// （见 TestSecVulnService/internal/upgrade/semver.go）。版本号本身不可信时，
// 升级判断的输入就是错的，而且两边日志各自看起来都正常，排障会绕很远。
//
// 这条测试钉住"心跳与唯一来源一致"，避免后来者又就地硬编码一个版本号。
func TestHeartbeatVersionMatchesSingleSource(t *testing.T) {
	if agentVersion != conf.Version {
		t.Fatalf("心跳版本号 %q 与唯一来源 confType.Version %q 不一致", agentVersion, conf.Version)
	}
	if conf.Version == "" {
		t.Fatal("confType.Version 不能为空（自动升级以它为判定输入）")
	}
}
