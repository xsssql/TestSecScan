package scanVuln

// zz_tmp_live_ssrf_test.go —— 实况联调探针（2026-11-19，验证后删除）
//
// 真节点离线检测逻辑 + 真 ssrf.php（http://127.0.0.1:811/ssrf.php，POST target 参数）
// + 真反连平台（dns.secscan.cn 公网可达 ns1.secscan.cn）：
//   - 不替换 dnsLogLookupIPFn（真实系统 DNS → 真平台 oracle）
//   - 不缩短 15 秒窗口（验证生产时序：探针发出 15 秒后才反查）
//   - ssrf.php 只认 POST（action=fetch&target=），用真实抓包形态构造流量
// 验证目标：内网离线配置下 vuln-000008 全链路（探针→15s 反查→3 轮确认→上报）打通。

import (
	"net"
	"sync/atomic"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

func TestZzLiveIntranetSSRFRealPlatform(t *testing.T) {
	dnsLogProbeStore.Lock()
	dnsLogProbeStore.items = nil
	dnsLogProbeStore.Unlock()

	// 内网形态配置：ConnectSuccess=false，未申请 DNSLog 记录，只有内置根域
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform:       "DNSLog",
		ConnectSuccess: false,
		DnslogRoot:     "dns.secscan.cn",
		Payloads:       []string{"http://TestSecScan/"},
	})()

	// 漏洞模板登记（离线确认/上报按 VulnIde 现查）
	conf.LTask.Lock()
	oldForm, hadOld := conf.GConf.POC.GoPoc["vuln-000008"]
	form := conf.VulnFormYaml{VulnIde: "vuln-000008", Name: "DNSLog反连检测", Enabled: true, Level: "high"}
	if conf.GConf.POC.GoPoc == nil {
		conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{}
	}
	conf.GConf.POC.GoPoc["vuln-000008"] = form
	conf.LTask.Unlock()
	defer func() {
		conf.LTask.Lock()
		if hadOld {
			conf.GConf.POC.GoPoc["vuln-000008"] = oldForm
		} else {
			delete(conf.GConf.POC.GoPoc, "vuln-000008")
		}
		conf.LTask.Unlock()
	}()

	// 上报捕获（真平台链路，但上报仍桩掉避免污染任务库）
	var reported atomic.Int32
	var reportDetail atomic.Pointer[conf.VulnerabilityDetail]
	oldSend := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jc string, data any) error {
		if jc == "SaveScanVuln" {
			if d, ok := data.(*conf.VulnerabilityDetail); ok {
				reportDetail.Store(d)
			}
			reported.Add(1)
		}
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = oldSend }()

	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         &form,
		// 真实抓包形态：POST 表单，target 值 URL 编码（和浏览器一致）
		Flow: &conf.HttpCapturedFlow{
			URL:               "http://127.0.0.1:811/ssrf.php",
			Method:            "POST",
			RequestHeadersRaw: []byte("Content-Type: application/x-www-form-urlencoded\r\n"),
			RequestBody:       []byte("action=fetch&target=http%3A%2F%2F127.0.0.1%3A1%2F"),
		},
		TaskIde:          "task-live-ssrf",
		UUID:             "uuid-live-ssrf",
		Timeout:          10,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	defer sc.Close()

	t.Logf("开始离线扫描（真实 ssrf.php + 真实平台 oracle）...")
	if _, found := sc.dnsLogScan(); found {
		t.Log("同步返回已认定漏洞（延时通道）")
	}

	// 等异步链路：探针 15 秒后反查 → 3 轮确认（每轮全新域名 + oracle）→ 上报
	deadline := time.Now().Add(120 * time.Second)
	for reported.Load() == 0 {
		if time.Now().After(deadline) {
			dnsLogProbeStore.Lock()
			for i := range dnsLogProbeStore.items {
				rec := &dnsLogProbeStore.items[i]
				t.Logf("探针 marker=%s domain=%s checked=%v hit=%v confirmStarted=%v reported=%v delayHit=%v",
					rec.Marker, rec.DnsLogDomain, rec.Checked, rec.Hit, rec.ConfirmStarted, rec.Reported, rec.DelayHit)
			}
			dnsLogProbeStore.Unlock()
			t.Fatalf("120 秒内未上报 vuln-000008（真实平台链路失败）")
		}
		time.Sleep(200 * time.Millisecond)
	}

	if d := reportDetail.Load(); d == nil || d.VulnID != "vuln-000008" {
		t.Fatalf("上报明细错误: VulnID=%q", reportDetail.Load().VulnID)
	}
	t.Logf("真实平台端到端打通：vuln-000008 已上报（marker=%s domain=%s）",
		reportDetail.Load().VulnID, reportDetail.Load().URL)
}
