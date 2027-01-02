package aiAgent

// hardening.go —— 加固与运维开关的统一读取（2026-12-19）
//
// AiAgent 可能部署在远程服务器上批量运行，改不了环境变量；这些开关随 AiConfig.agent.hardening
// 由控制器下发（GUI「AI 渗透测试代理 → 安全加固」tab 保存后，控制器广播给所有在线代理，
// Manager.OnConfigUpdated 热更新，无需重启）。代理侧优先级：环境变量 > 下发配置 > 默认值。
// 环境变量只留给单机调试。

import (
	"os"
	"strings"

	conf "github.com/AiAgent/confType"
)

// hardeningLive 当前生效的下发配置
func hardeningLive() conf.AiHardeningConfig {
	if Manager == nil {
		return conf.AiHardeningConfig{}
	}
	return Manager.GetConfig().Agent.Hardening
}

// hardSwitch 布尔开关：环境变量（非空即生效）> 配置字段（"0"/"1"）> 默认值
func hardSwitch(env, field string, defaultOn bool) bool {
	if v, ok := os.LookupEnv(env); ok && strings.TrimSpace(v) != "" {
		return !envOff(env)
	}
	return triOn(fieldValue(hardeningLive(), field), defaultOn)
}

// hardString 字符串开关（如 egressMode）：环境变量非空优先，否则取配置
func hardString(env, field string) string {
	if v := strings.TrimSpace(os.Getenv(env)); v != "" {
		return v
	}
	return strings.TrimSpace(fieldValue(hardeningLive(), field))
}

func fieldValue(c conf.AiHardeningConfig, field string) string {
	switch field {
	case "pinDial":
		return c.PinDial
	case "resolveCheck":
		return c.ResolveCheck
	case "egressMode":
		return c.EgressMode
	case "assessUa":
		return c.AssessUa
	case "llmFailover":
		return c.LlmFailover
	case "sideQuestion":
		return c.SideQuestion
	case "riskScore":
		return c.RiskScore
	case "llmJudge":
		return c.LlmJudge
	case "trafficGuard":
		return c.TrafficGuard
	case "trafficAudit":
		return c.TrafficAudit
	}
	return ""
}

// triOn 三态字符串 → 布尔：空=默认；"0"/false/off=关；其余=开
func triOn(v string, defaultOn bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "":
		return defaultOn
	case "0", "false", "off", "no":
		return false
	}
	return true
}
