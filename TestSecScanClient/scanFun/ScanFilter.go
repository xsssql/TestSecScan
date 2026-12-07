package scanFun

import (
	"encoding/json"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/scanfilter"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// 全局扫描过滤规则（扫描前门禁）—— 节点侧接收/缓存/判定（2026-09-21 新增）
// ============================================================================
// 控制器下发指令：Command1="scan"、Command2="SaveScanFilterRules"、Command2 与
// 内层 CommandA 同名，载荷为 scanfilter.Config（含 Enabled/Rules/RulesHash）。
//
// 门禁落点（两条汇聚链路，覆盖全部对目标发包的扫描流量）：
//   - yaml/go POC 引擎：scanVuln/scanner.go executeRequest 内，T.HttpUrlStruct 之前
//   - 特权漏洞引擎：scanVuln/privilegeVuln.go sqliRequest 内（27 处调用共用此汇聚点）
//
// 【无规则即放行】规则为空/总开关关闭时门禁不做任何拦截，见 confType.GateBlocked。
// ============================================================================

// SaveScanFilterRules 接收控制器下发的全局扫描过滤规则：反 DoS 校验 → 解析 → 规范化 →
// 写内存 → 落盘本地缓存。载荷与控制器 config.ScanFilter 同构（共享模块 scanfilter.Config）。
//
// TargetUUID 目标节点 UUID，仅用于日志。
func SaveScanFilterRules(data []byte, TargetUUID string) error {
	if err := conf.IsJSONBytesAntiDoS(data, 10, 15, TargetUUID); err != nil {
		return err
	}
	var cfg scanfilter.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		//保存全局扫描过滤规则解析json错误 %v
		return conf.LogError(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.ScanFilter-01"}, "", err)
	}

	scanfilter.Normalize(&cfg)
	// 指纹以本端重算为准（不信任下发值），保证上报给控制器的 hash 与实际生效的规则一致
	cfg.RulesHash = scanfilter.Fingerprint(cfg)

	conf.SetScanFilter(cfg)

	// 落盘：控制器不可达时（重启/断网）进程重启后仍按上次规则跑，不会裸扫
	if err := T.WriteToFile(scanFilterLocalPath(), mustJson(cfg), 0); err != nil {
		//写出全局扫描过滤规则失败 %v
		conf.LogError(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.ScanFilter-04"}, "", err)
	}

	//接收全局扫描过滤规则成功:共%d条规则(启用%d条),总开关%v,指纹%s
	conf.LogInfo(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.ScanFilter-02"}, "",
		len(cfg.Rules), countEnabledRules(cfg), cfg.Enabled, cfg.RulesHash)
	return nil
}

// LoadScanFilterFromDisk 启动时读取本地缓存的规则（控制器随后会下发覆盖）。
// 文件不存在（节点首次启动）时保持空规则——即"未配置该功能"，门禁放行。
func LoadScanFilterFromDisk() {
	fileData, err := T.ReadFile(scanFilterLocalPath())
	if err != nil || len(fileData) == 0 {
		return
	}
	var cfg scanfilter.Config
	if json.Unmarshal(fileData, &cfg) != nil {
		return
	}
	scanfilter.Normalize(&cfg)
	// 内置规则版本升级（2026-09-21 扩充）：控制器不可达时节点只能吃本地缓存，
	// 缓存里可能是旧版内置清单，这里做一次 ReconcileBuiltin，保证"升级节点程序即拿到新关键词"。
	// 只在【本地缓存加载】时做，控制器下发路径（SaveScanFilterRules）不做——否则节点指纹会与
	// 控制器不一致，每次拉任务都被判定为"需要重传"，白白多一轮下发。
	if scanfilter.ReconcileBuiltin(&cfg) {
		_ = T.WriteToFile(scanFilterLocalPath(), mustJson(cfg), 0)
		//本地缓存的全局扫描过滤规则内置规则已升级到 v%d,共 %d 条规则
		conf.LogInfo(conf.LogOption{TargetUUID: "", LangKey: "scan.ScanFilter-05"}, "",
			scanfilter.BuiltinVersion(), len(cfg.Rules))
	}
	cfg.RulesHash = scanfilter.Fingerprint(cfg)
	conf.SetScanFilter(cfg)
}

// scanFilterLocalPath 本地规则缓存路径
func scanFilterLocalPath() string {
	return conf.GetDIr() + "/ScanConfig/scanFilterRules.json"
}

func mustJson(v any) []byte {
	data, _ := json.MarshalIndent(v, "", "  ")
	return data
}

func countEnabledRules(cfg scanfilter.Config) int {
	n := 0
	for _, r := range cfg.Rules {
		if r.Enabled {
			n++
		}
	}
	return n
}
