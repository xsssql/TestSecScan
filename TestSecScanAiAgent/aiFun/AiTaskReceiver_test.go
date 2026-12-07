package aiFun

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestNewAiTaskReceiver 测试接收器创建
func TestNewAiTaskReceiver(t *testing.T) {
	receiver := NewAiTaskReceiver(nil)
	if receiver == nil {
		t.Fatal("NewAiTaskReceiver 返回 nil")
	}
	if receiver.trafficCursor == nil {
		t.Error("trafficCursor 应初始化")
	}
	if receiver.stopCh == nil {
		t.Error("stopCh 通道必须初始化")
	}
}

// TestDetectScenario 测试场景识别
func TestDetectScenario(t *testing.T) {
	receiver := NewAiTaskReceiver(nil)

	tests := []struct {
		name     string
		traffic  []conf.TrafficPair
		expected string
	}{
		{
			name: "登录页含密码",
			traffic: []conf.TrafficPair{
				{Url: "https://example.com/login", Response: `<input name="password"/>`},
			},
			expected: "login_brute",
		},
		{
			name: "登录页含验证码",
			traffic: []conf.TrafficPair{
				{Url: "https://example.com/login", Response: `<img src="/captcha.png"/>`},
			},
			expected: "captcha_handling",
		},
		{
			name: "多 URL（≥5）",
			traffic: []conf.TrafficPair{
				{Url: "https://a.example.com/"},
				{Url: "https://b.example.com/"},
				{Url: "https://c.example.com/"},
				{Url: "https://d.example.com/"},
				{Url: "https://e.example.com/"},
				{Url: "https://f.example.com/"},
			},
			expected: "multi_url_analysis",
		},
		{
			name: "单 URL 兜底",
			traffic: []conf.TrafficPair{
				{Url: "https://example.com/about"},
			},
			expected: "single_vuln_verify",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := receiver.detectScenario(tt.traffic)
			if got != tt.expected {
				t.Errorf("detectScenario() = %s, want %s", got, tt.expected)
			}
		})
	}
}

// TestSelectPromptGroup 测试提示词组选择
func TestSelectPromptGroup(t *testing.T) {
	receiver := NewAiTaskReceiver(nil)

	groups := []conf.AiPromptGroup{
		{Name: "single_vuln_verify", Enabled: true},
		{Name: "login_brute", Enabled: true},
		{Name: "disabled_one", Enabled: false},
	}

	t.Run("exact match enabled", func(t *testing.T) {
		got := receiver.selectPromptGroup("login_brute", groups)
		if got == nil || got.Name != "login_brute" {
			t.Errorf("expected login_brute, got %v", got)
		}
	})

	t.Run("fallback to first enabled", func(t *testing.T) {
		got := receiver.selectPromptGroup("unknown_scenario", groups)
		if got == nil || got.Name != "single_vuln_verify" {
			t.Errorf("expected first enabled single_vuln_verify, got %v", got)
		}
	})

	t.Run("empty groups returns nil", func(t *testing.T) {
		got := receiver.selectPromptGroup("any", nil)
		if got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})
}

// TestExtractHost 测试 URL host 提取
func TestExtractHost(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"https://example.com/path", "example.com"},
		{"http://example.com", "example.com"},
		{"https://example.com:8080/path?q=1", "example.com:8080"},
		{"invalid", ""},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := extractHost(tt.in)
			if got != tt.want {
				t.Errorf("extractHost(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestContainsAny 测试 containsAny 辅助函数
func TestContainsAny(t *testing.T) {
	if !containsAny("hello world password", []string{"password", "secret"}) {
		t.Error("should match password")
	}
	if containsAny("hello", []string{"password", "secret"}) {
		t.Error("should not match")
	}
	if containsAny("hello", nil) {
		t.Error("empty keywords should not match")
	}
}

// TestHandleTaskPayloadEmpty 测试空负载不触发工作流
func TestHandleTaskPayloadEmpty(t *testing.T) {
	receiver := NewAiTaskReceiver(nil)

	// 空指针应安全返回
	receiver.HandleTaskPayload(nil)

	// SessionId 为空也应安全返回
	receiver.HandleTaskPayload(&conf.AiTaskPayload{SessionId: ""})

	// 确认未触发 panic 且状态保持初值
	receiver.mu.Lock()
	if receiver.currentTask != nil {
		t.Error("currentTask 应保持 nil")
	}
	receiver.mu.Unlock()
}

// TestHasMoreTraffic 测试流量批次判定
func TestHasMoreTraffic(t *testing.T) {
	receiver := NewAiTaskReceiver(nil)

	// trafficTotal=0 永远不应有更多批次
	if receiver.hasMoreTraffic("s1", 0) {
		t.Error("total=0 应判定为无更多")
	}

	// trafficTotal>500 应判定有更多
	if !receiver.hasMoreTraffic("s2", 600) {
		t.Error("total=600 应判定有更多批次")
	}

	// trafficTotal=500 首批已足够
	if receiver.hasMoreTraffic("s3", 500) {
		t.Error("total=500 首批已足够")
	}
}
