package scanVuln

// verifyPocOnce.go —— 漏洞验证的非 yaml 模板执行（2026-11-07，见 CLAUDE.md 3.1001）
//
// 背景：VerifyVuln（scanFun）此前只支持 yaml 引擎模板（NewScanner）——**Go 热加载模板**
// （PocType="go"，走 yaegi）与 **WASM 模板**（PocType="wasm"，走 wazero）根本没有请求配置，
// 在验证入口就被 poc_unavailable 拒绝，用户永远无法重新验证这两类漏洞。
//
// 本文件提供 VerifyPocOnce：按 PocType 把重建的目标流量包跑一遍对应模板，返回是否再次命中。
//   - go  ：gopoc.RunGoPoc（与扫描同一条解释器链路，findings 非空 = 漏洞仍在）；
//   - wasm：LoadOneWasmPoc + RunWasmPoc（与扫描同一条 wazero 链路，**仅签名 verified**，
//           与扫描的安全策略一致——未签名/验签失败的 wasm 拒绝执行）。
// 未命中返回 found=false：调用方按既有语义标"已修复"（与 yaml 模板一致）。

import (
	"fmt"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/gopoc"
	"github.com/TestSecScanClient/scanVuln/wasmScan"
)

// VerifyPocOnce 对非 yaml 模板执行一次验证扫描。
// 返回 (found, err)：found=true 表示模板再次命中（漏洞仍在）。
// PocType 不是 go/wasm 时返回错误（调用方应走 yaml/特权路径）。
func VerifyPocOnce(poc conf.VulnFormYaml, flow conf.HttpCapturedFlow, taskIde, targetUUID string, proxy string, timeoutSec int, scanSeed int) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(poc.PocType)) {
	case "go":
		return verifyGoPocOnce(poc, flow, taskIde, targetUUID, proxy, timeoutSec, scanSeed)
	case "wasm":
		return verifyWasmPocOnce(poc, flow, taskIde, targetUUID, proxy, timeoutSec, scanSeed)
	default:
		return false, fmt.Errorf("PocType=%s 不支持单次验证（应走 yaml/特权路径）", poc.PocType)
	}
}

// verifyGoPocOnce Go 热加载模板：yaegi 解释器执行（与扫描同链路 executeGoPocScan）
func verifyGoPocOnce(poc conf.VulnFormYaml, flow conf.HttpCapturedFlow, taskIde, targetUUID string, proxy string, timeoutSec int, scanSeed int) (bool, error) {
	MergePocAdditionalHeaders(&flow, &poc)
	if strings.TrimSpace(poc.GoSource) == "" {
		return false, fmt.Errorf("Go 模板源码为空，无法验证")
	}
	opts := gopoc.GoPocRunOpts{
		TaskIde:    taskIde,
		TargetUUID: targetUUID,
		Config: map[string]string{
			"timeout": fmt.Sprintf("%d", timeoutSec),
			"proxy":   proxy,
			"seed":    fmt.Sprintf("%d", scanSeed),
			"taskIde": taskIde,
		},
		Timeout:        time.Duration(timeoutSec) * time.Second,
		Proxy:          proxy,
		IgnoreCertErrs: true,
		AllowRedirects: true,
	}
	findings, logs, _, err := gopoc.RunGoPoc(poc.GoSource, &flow, opts)
	for _, logLine := range logs {
		conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.executeGoPocScan-03"}, "", poc.VulnIde, logLine)
	}
	if err != nil {
		return false, err
	}
	return len(findings) > 0, nil
}

// verifyWasmPocOnce WASM 模板：wazero 运行时执行（与扫描同链路 executeWasmScan，
// 仅签名 verified 的 wasm 才执行——防恶意文件的安全策略与扫描保持一致）
func verifyWasmPocOnce(poc conf.VulnFormYaml, flow conf.HttpCapturedFlow, taskIde, targetUUID string, proxy string, timeoutSec int, scanSeed int) (bool, error) {
	MergePocAdditionalHeaders(&flow, &poc)
	if strings.TrimSpace(poc.WasmDirPath) == "" {
		return false, fmt.Errorf("WASM 模板缺少构建产物路径，无法验证")
	}
	p, err := wasmScan.LoadOneWasmPoc(poc.WasmDirPath)
	if err != nil {
		return false, fmt.Errorf("加载 WASM 模板失败: %w", err)
	}
	if p.SignStatus != wasmScan.SignVerified {
		return false, fmt.Errorf("WASM 模板签名验证未通过（%s），禁止执行", p.SignStatus)
	}
	opts := wasmScan.RunOpts{
		Timeout: time.Duration(timeoutSec) * time.Second,
		Proxy:   proxy,
		TaskConfig: map[string]string{
			"timeout": fmt.Sprintf("%d", timeoutSec),
			"seed":    fmt.Sprintf("%d", scanSeed),
			"taskIde": taskIde,
		},
	}
	result := wasmScan.RunWasmPoc(p, *gopoc.FlowToGoFlow(&flow), opts)
	for _, logLine := range result.Logs {
		conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.executeWasmScan-02"}, "", poc.VulnIde, logLine)
	}
	if result.Error != "" {
		return len(result.Findings) > 0, fmt.Errorf("%s", result.Error)
	}
	return len(result.Findings) > 0, nil
}
