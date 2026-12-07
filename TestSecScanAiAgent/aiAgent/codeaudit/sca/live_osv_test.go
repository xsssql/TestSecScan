package sca

// live_osv_test.go —— SCA 引擎对**真实 OSV 公共库**的联网回归测试（2026-10-24）
//
// 由来（用户反馈"SCA 库至今没真正扫出过漏洞"）：需要一个不依赖 GUI/审计包上传通道的
// 最小闭环验证——临时目录构造两个依赖清单（Go + npm 各一，依赖版本都有公开已知漏洞），
// 直接调 Scan 打真实 https://api.osv.dev，断言产出已知漏洞发现。
//
// **默认跳过**：只有显式设置环境变量 SCA_LIVE_TEST=1 才运行（CI / 常规 go test 不触发，
// 内网环境跑它也只会失败不产出发现——宁可不报不猜的口径使然）：
//
//	SCA_LIVE_TEST=1 go test ./aiAgent/codeaudit/sca/ -run TestLiveOSVScan -v

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveOSVScan(t *testing.T) {
	if os.Getenv("SCA_LIVE_TEST") != "1" {
		t.Skip("联网真库测试：设置 SCA_LIVE_TEST=1 后运行")
	}
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module live.example\n\nrequire golang.org/x/text v0.3.6\n")
	// lodash 4.17.15：命令注入等一串公开 GHSA；express 4.17.1 同理
	writeFile(t, dir, "web/package-lock.json",
		`{"lockfileVersion":3,"packages":{"node_modules/lodash":{"version":"4.17.15"},"node_modules/express":{"version":"4.17.1"}}}`)

	findings, st := Scan(context.Background(), []string{dir}, Options{
		Timeout: 60 * time.Second,
		Logf:    func(f string, a ...any) { t.Logf(f, a...) },
	})
	if st.Err != "" {
		t.Fatalf("真实 OSV 查询不应报错: %s", st.Err)
	}
	t.Logf("统计: 清单=%d 组件=%d 命中组件=%d 唯一漏洞=%d 发现=%d",
		st.Manifests, st.Components, st.WithVulns, st.Vulns, st.Findings)
	if st.Findings == 0 {
		t.Fatalf("golang.org/x/text v0.3.6 / lodash 4.17.15 / express 4.17.1 都有公开已知漏洞，SCA 却零发现")
	}

	// golang.org/x/text v0.3.6 的已知漏洞（GHSA-69ch-w2m2-3vjp 语言标签注入）
	hasXText := false
	for _, fd := range findings {
		if strings.Contains(fd.Component.Name, "golang.org/x/text") {
			hasXText = true
			t.Logf("命中: %s %s@%s (%s)", fd.DisplayId(), fd.Component.Name, fd.Component.Version, fd.Summary)
		}
	}
	if !hasXText {
		t.Fatalf("未产出 golang.org/x/text 的依赖漏洞发现")
	}
}
