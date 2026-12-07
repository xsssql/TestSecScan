package scanVuln

// dirScanDomainGate_test.go —— 目录扫描"域名单趟门禁"集成回归（2026-11-07）。
//
// 用户报障口径：勾选 200 多个数据包建 Web 任务，总请求数 200 万~500 万。主放大源是
// 目录字典探测（vuln-000016，TestDepth=single-dir）：派发侧把每个包裂变成"域名根+各级目录"
// 的扫描单元，旧实现每个单元都完整跑一遍字典循环，per-URL 缓存键里的认证上下文
// （Cookie/Authorization）不同就整体重跑——200 个不同 Cookie ≈ 9637×200 ≈ 193 万请求。
//
// 门禁语义（用户需求"目录扫描每个域名默认就扫描一次"）：同（漏洞×域名×认证上下文）只跑
// 第一趟；同（漏洞×域名）的认证上下文数达到 DirScanMaxAuthContexts 后其余单元整体跳过。
// 本文件用真实 Scanner + mock 目标钉住四条行为：
//   ① 首单元正常执行字典探测；② 同域同上下文第二单元零请求；③ 换 Cookie（上限内）允许重跑；
//   ④ 超上限的单元零请求。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// newDirGateScanner 构造跑 vuln-000016 目录扫描探测的本地扫描器（与 cmdExec 测试同款脚手架）。
func newDirGateScanner(t *testing.T, srvURL, taskIde, flowURL, cookie string) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	headers := ""
	if cookie != "" {
		headers = "Cookie: " + cookie
	}
	sc, err := NewScanner(ScannerOption{
		VulnForm: &conf.VulnFormYaml{
			VulnIde: "vuln-000016", Name: "目录扫描探测", Enabled: true, PrivilegeVuln: 1,
		},
		Flow:             &conf.HttpCapturedFlow{URL: flowURL, Method: "GET", Domain: "", RequestHeadersRaw: []byte(headers)},
		TaskIde:          taskIde,
		UUID:             "uuid-" + taskIde,
		Timeout:          10,
		MaxRetry:         0,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

func TestDirScanDomainGate_Integration(t *testing.T) {
	// 模板夹具：小字典（webRoot 模式缺省），模板解析走本地 scan-poc 目录
	t.Setenv("TSS_ROOT", t.TempDir())
	pocDir := conf.PocRootDir()
	cleanupTestPocDir(t)
	dir := filepath.Join(pocDir, "pathScanTemplate")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("创建模板目录失败: %v", err)
	}
	tpl := conf.PathScanTemplate{Id: conf.DefaultPathScanTplId, PathTplIde: conf.DefaultPathScanTplIde,
		ConfigPathData: conf.PathScanConfig{Paths: []conf.Paths{
			{Selected: true, Path: "/admin", DictType: "dir"},
			{Selected: true, Path: "/backup", DictType: "dir"},
		}}}
	data, _ := json.Marshal(tpl)
	if err := os.WriteFile(filepath.Join(dir, "default.json"), data, 0644); err != nil {
		t.Fatalf("写模板失败: %v", err)
	}

	// mock 目标：统计收到的请求数（目录探测全部是 GET）
	var hits int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
	}))
	defer srv.Close()

	const taskIde = "task-dir-gate-int"
	ResetProbeCaches(taskIde)
	defer ResetProbeCaches(taskIde)

	// ① 首单元：基线 3 条 + 字典 2 条 = 5 个请求（404 基线按域名缓存）
	reqNo := atomic.LoadInt64(&hits)
	_, _ = newDirGateScanner(t, srv.URL, taskIde, srv.URL+"/app/index.php", "").dirScanProbeScan(true)
	first := atomic.LoadInt64(&hits) - reqNo
	if first < 3 {
		t.Fatalf("首单元应至少完成 404 基线 + 字典探测，实际 %d 个请求", first)
	}

	// ② 同域同上下文第二单元（模拟下一个裂变包）：整体跳过，零请求
	reqNo = atomic.LoadInt64(&hits)
	_, _ = newDirGateScanner(t, srv.URL, taskIde, srv.URL+"/app/user/list.jsp", "").dirScanProbeScan(true)
	if d := atomic.LoadInt64(&hits) - reqNo; d != 0 {
		t.Fatalf("同（域名×上下文）第二单元必须零请求（门禁），实际发出 %d 个", d)
	}

	// ③ 换 Cookie（第 2 个认证上下文，上限内）：允许重跑字典（+2），基线按域名复用不再请求
	reqNo = atomic.LoadInt64(&hits)
	_, _ = newDirGateScanner(t, srv.URL, taskIde, srv.URL+"/app/index.php", "sid=2").dirScanProbeScan(true)
	if d := atomic.LoadInt64(&hits) - reqNo; d != 2 {
		t.Fatalf("第 2 个认证上下文应重跑字典 2 条（基线复用），实际 %d 个", d)
	}

	// ④ 第 3 个认证上下文（超上限）：零请求——Cookie 多样性不再线性放大请求量
	reqNo = atomic.LoadInt64(&hits)
	_, _ = newDirGateScanner(t, srv.URL, taskIde, srv.URL+"/api/v1/user", "sid=3").dirScanProbeScan(true)
	if d := atomic.LoadInt64(&hits) - reqNo; d != 0 {
		t.Fatalf("超上限的认证上下文必须整体跳过，实际发出 %d 个", d)
	}
}
