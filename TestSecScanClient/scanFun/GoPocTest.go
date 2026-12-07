package scanFun

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/gopoc"
)

// RunGoPocTest 扫描节点执行 Go POC 调试运行，结果回传控制器（GoPocTestResult）
// GUI 在"漏洞配置 > Go模板"标签页点击"运行测试"时触发。
func RunGoPocTest(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.GoPocTestRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		sendGoPocTestResult(conn, tcpData, conf.GoPocTestResult{
			VulnIde: req.VulnIde,
			Success: false,
			Error:   fmt.Sprintf("解析 Go POC 调试请求失败: %v", err),
		})
		return
	}

	// 构造测试流量包：优先用传入 TestFlow，否则从 TargetURL 构造
	flow := buildTestFlow(&req)

	timeout := time.Duration(req.Timeout) * time.Second
	if req.Timeout <= 0 {
		timeout = 30 * time.Second
	}

	opts := gopoc.GoPocRunOpts{
		Config:         map[string]string{"timeout": fmt.Sprintf("%d", req.Timeout), "proxy": req.Proxy},
		Timeout:        timeout,
		Proxy:          req.Proxy,
		IgnoreCertErrs: true,
		AllowRedirects: true,
	}

	findings, logs, httpCount, err := gopoc.RunGoPoc(req.GoSource, flow, opts)

	result := conf.GoPocTestResult{
		VulnIde:   req.VulnIde,
		Success:   err == nil,
		Findings:  findings,
		Logs:      logs,
		HttpCount: httpCount,
	}
	if err != nil {
		result.Error = err.Error()
	}
	sendGoPocTestResult(conn, tcpData, result)
}

// sendGoPocTestResult 将调试结果回传控制器，由控制器转发给发起调试的 GUI
func sendGoPocTestResult(conn net.Conn, tcpData conf.TcpDataType, result conf.GoPocTestResult) {
	_ = conf.Call.SendTcpDataJson(nil, "scan", "GoPocTestResult", "", tcpData.Command4Str, "GoPocTestResult", result)
}

// buildTestFlow 构造调试用流量包：优先用传入 TestFlow，否则从 TargetURL 构造
func buildTestFlow(req *conf.GoPocTestRequest) *conf.HttpCapturedFlow {
	if req.TestFlow != nil {
		return req.TestFlow
	}
	f := &conf.HttpCapturedFlow{URL: req.TargetURL, Method: "GET"}
	if u, err := url.Parse(req.TargetURL); err == nil {
		f.Domain = u.Hostname()
		if u.Scheme == "https" {
			f.TLS = "HTTPS"
		} else {
			f.TLS = "HTTP"
		}
	}
	return f
}
