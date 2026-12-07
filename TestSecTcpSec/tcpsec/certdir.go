package tcpsec

// certdir.go —— 证书目录统一归拢 + 旧目录一次性迁移（2026-09-22）
//
// ============================================================================
// 为什么
// ============================================================================
// 四端的证书此前散落在各端自己的配置目录下，且默认值都是**相对 CWD** 的裸路径：
//
//	控制器 v2 PKI（含 CA 私钥）  CtlConfig/pki
//	控制器 API HTTPS            ./CtlConfig/apiHttpsCert
//	控制器签名密钥              CtlConfig/wasm
//	扫描节点身份                ScanConfig/certs
//	AiAgent 身份                AiConfig/certs
//	GUI 身份                    GuiConfig/certs
//
// 用户要求：**除 mitm 代理证书外**，所有证书归拢到一个证书根目录下、按服务分子目录，于是统一为
//
//	<运行目录>/certs/<服务>/
//
// 顺带修掉「CWD ≠ 运行目录时证书目录漂移」的老问题（其余路径都基于运行目录，只有证书是相对 CWD）。
// mitm 代理证书（`mitmproxy-ca*`）**不在此范围**，仍在各节点自己的 `ScanConfig/` 下。
//
// ============================================================================
// 为什么必须做迁移
// ============================================================================
// 证书目录换地方不是"换个存放位置"这么轻：控制器 PKI 目录里是 **CA 私钥**，换了地方又找不到，
// 就会被当成"首次启动"重新生成一套 CA —— 所有节点手上的证书立刻失效、必须重新注册（要开
// 「开放注册」并逐台改配置）。所以本文件提供一次性迁移：新目录不存在而旧目录存在时，把旧目录
// **整体改名**过去（同盘 rename，不复制、不丢文件）。
// ============================================================================

import (
	"os"
	"path/filepath"
	"strings"
)

// CertRootRel 证书根目录（相对运行目录）
const CertRootRel = "certs"

// CertDirRel 某个服务在证书根下的相对目录，例如 CertDirRel("tcpsec") = "certs/tcpsec"。
// 服务名约定：tcpsec（控制器 v2 PKI）/ apiHttps（控制器 API HTTPS）/ wasm（签名密钥）/
// scannode（扫描节点身份）/ aiagent（AiAgent 身份）/ gui（GUI 身份）。
func CertDirRel(service string) string {
	return CertRootRel + "/" + service
}

// ResolveCertDir 把"配置里的证书目录"统一解析到 `<runDir>/certs/<service>`。
//
// 规则（按优先级）：
//  1. configured 为空、等于某个历史默认值（legacyDefaults）、**或等于新默认值本身** → 视为
//     **未自定义**，用新默认 `<runDir>/certs/<service>`，并把旧目录迁移过来；
//  2. configured 是相对路径 → 相对 **runDir**（而不是 CWD）解析——修掉漂移；
//  3. configured 是绝对路径 → 原样使用（运维显式指定，不迁移、不干预）。
//
// legacyDefaults 传历史默认值（如 "CtlConfig/pki"、"./CtlConfig/apiHttpsCert"），
// 只用于"识别未自定义"，不参与最终路径拼装。
func ResolveCertDir(runDir, configured, service string, legacyDefaults ...string) string {
	configured = strings.TrimSpace(configured)
	if isUncustomized(configured, service, legacyDefaults) {
		newDir := filepath.Join(runDir, filepath.FromSlash(CertDirRel(service)))
		migrateLegacyCertDir(runDir, newDir, legacyDefaults)
		return newDir
	}
	if filepath.IsAbs(configured) {
		return configured
	}
	return filepath.Join(runDir, filepath.FromSlash(configured))
}

// isUncustomized 配置值是否等于"未自定义"：空、历史默认值、或**新默认值本身**。
//
// 为什么"新默认值本身"也必须算未自定义（2026-09-22 事故修复，见 CLAUDE.md 3.264）：
// 生产调用点的写法是
//
//	ResolveCertDir(runDir, common.GetYamlStr("ctl.TcpSec.PKIDir", CertDirRel("tcpsec")), "tcpsec", "CtlConfig/pki")
//
// —— YAML 里**没有**该键时（老部署升级上来正是这种情况），GetYamlStr 返回的是**新默认值**
// （非空字符串 "certs/tcpsec"），旧实现据此判定为"运维自定义的相对路径"、直接走分支 2，
// **迁移分支永远不会执行**：旧目录 `CtlConfig/pki` 原样留着，控制器按"首次启动"在
// `certs/tcpsec` 重新生成了一套 CA —— 所有节点/GUI 手上的证书当场失效、必须重新注册。
// 当时只有传 `""` 的调用点（`config/WasmPoc.go` 的 wasm 密钥目录）碰巧走了迁移分支，
// 于是出现"wasm 密钥搬过去了、CA 没搬"的诡异现象。
func isUncustomized(configured, service string, legacyDefaults []string) bool {
	if configured == "" {
		return true
	}
	if matchesLegacyDefault(configured, legacyDefaults) {
		return true
	}
	return filepath.Clean(configured) == filepath.Clean(filepath.FromSlash(CertDirRel(service)))
}

// matchesLegacyDefault 配置值是否等于某个历史默认值（用 filepath.Clean 归一，兼容 "./x" 与 "x"）。
func matchesLegacyDefault(configured string, legacyDefaults []string) bool {
	got := filepath.Clean(configured)
	for _, old := range legacyDefaults {
		if old == "" {
			continue
		}
		if got == filepath.Clean(old) {
			return true
		}
	}
	return false
}

// migrateLegacyCertDir 旧证书目录 → 新证书目录的一次性迁移（同盘 rename）。
//
// 保守策略（任一条件不满足就不动）：
//   - 新目录已存在 → 不动（不覆盖已有证书，宁可让运维手工合并）；
//   - 旧目录不存在或不是目录 → 不动；
//   - rename 失败（跨盘等）→ 不动，由调用方按"首次启动"重新生成。
//
// 旧目录按 runDir 相对解析（历史默认值都是相对 CWD 的裸路径，而 runDir 就是 CWD/运行目录）。
func migrateLegacyCertDir(runDir, newDir string, legacyDefaults []string) {
	if _, err := os.Stat(newDir); err == nil {
		return // 新目录已就绪，无需迁移
	}
	for _, oldRel := range legacyDefaults {
		if oldRel == "" {
			continue
		}
		oldDir := oldRel
		if !filepath.IsAbs(oldDir) {
			oldDir = filepath.Join(runDir, filepath.FromSlash(oldRel))
		}
		fi, err := os.Stat(oldDir)
		if err != nil || !fi.IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(newDir), 0o700); err != nil {
			return
		}
		if err := os.Rename(oldDir, newDir); err != nil {
			return
		}
		return
	}
}
