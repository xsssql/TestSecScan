package scanVuln

// poclab142748_live_test.go —— CVE-2026-142748 (NemesIIS) 模板真机联调 harness。
//
// 仅在显式设置环境变量 TSS_POC_LIVE_TARGET 时运行（默认跳过，不影响常规 CI）：
//
//	TSS_POC_LIVE_TARGET=http://10.10.10.251 go test ./scanVuln/ -run TestPocLab142748Live -count=1 -v
//
// 靶场为授权 Windows 靶机（Searchlight 复现报告中的 10.10.10.251）。
// 模板只执行无害化命令（echo 标记 / ver / whoami）。

import (
	"fmt"
	"os"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

const pocLab142748Seed = "../../TestSecController/poc/yaml/cve/vuln-cve-2026-142748.yaml"

func TestPocLab142748Live(t *testing.T) {
	target := os.Getenv("TSS_POC_LIVE_TARGET")
	if target == "" {
		t.Skip("未设置 TSS_POC_LIVE_TARGET，跳过真机联调")
	}

	raw, err := os.ReadFile(pocLab142748Seed)
	if err != nil {
		t.Fatalf("种子模板读取失败: %v", err)
	}
	var form conf.VulnFormYaml
	if err := yaml.Unmarshal(raw, &form); err != nil {
		t.Fatalf("种子模板解析失败: %v", err)
	}

	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         &form,
		Flow:             &conf.HttpCapturedFlow{URL: target + "/", Method: "GET"},
		HookRules:        hookRules,
		TaskIde:          "task-poclab-142748",
		UUID:             "uuid-poclab-142748",
		Timeout:          20,
		MaxRetry:         0,
		IgnoreCertErrors: true,
		AllowRedirects:   false,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}

	pkgNum, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	t.Logf("请求数=%d found=%v hitPayload=%q", pkgNum, found, sc.hitPayload)

	for i, snap := range sc.allSnapshots {
		body := ""
		if snap.Response != nil {
			body = string(snap.Response.Body)
			if len(body) > 200 {
				body = body[:200]
			}
		}
		status := 0
		if snap.Response != nil {
			status = snap.Response.StatusCode
		}
		t.Logf("step %02d status=%d url=%.120s body=%q", i+1, status, snap.RequestURL, body)
	}

	if !found {
		t.Fatalf("期望在 %s 上命中 CVE-2026-142748，实际未命中", target)
	}
	fmt.Println("POCLAB-142748: HIT")
}
