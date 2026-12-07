package aiFun

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestRegisterVersionMatchesSingleSource 注册上报的版本号必须来自唯一来源。
//
// 与 aiAgent/version_test.go 是一对：那两个上报点（注册 / 心跳）此前各写各的
// （"1.0.0" 与 "0.1.0-p4"），是自动升级"版本号不可信"的直接原因。
// 这里钉住注册侧不再自行硬编码。
func TestRegisterVersionMatchesSingleSource(t *testing.T) {
	if AgentVersion != conf.Version {
		t.Fatalf("注册版本号 %q 与唯一来源 confType.Version %q 不一致", AgentVersion, conf.Version)
	}
}
