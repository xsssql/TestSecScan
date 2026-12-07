package scanFun

// AutoCrawlBrowser_e2e_test.go —— 无头浏览器回退的端到端验证（2026-10-24）
//
// 场景是真实 SPA 形态：HTML 源码里的链接全部藏在 <script> 字符串中，纯 GET 的
// HTML 解析器抽不出任何链接（autoCrawlExtractLinks 不执行 JS）；只有真实浏览器
// 执行脚本、把链接写进 DOM 后才抽得到。这正好命中「智能化回退」的第三类判定
// （200 + HTML + 零链接），验证 回退判定 → 浏览器渲染 → DOM 抽链接 → 产出数据包
// 的完整链路。本机没有 Chrome/Edge 时跳过（与生产降级路径一致）。

import (
	"net/http"
	"net/http/httptest"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestAutoCrawlFallbackSPA_E2E(t *testing.T) {
	if chrome := autoCrawlDetectChromePath(); chrome == "" {
		t.Skip("本机未找到 Chrome/Edge，跳过端到端回退验证")
	}

	spa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		//链接用 DOM API 动态创建：源码里没有任何 "<a " 文本，纯 GET 的 HTML 扫描器
		//抽不出链接（它不执行 JS）；浏览器执行后 DOM 里才有真实 <a> 标签。
		//（注意不能写成 innerHTML='<a href=...'——源码字符串里的 "<a " 同样会被
		//朴素扫描器抽到，测试就失去"零链接回退"的触发条件了。）
		//正文带路径（2026-10-24 内容去重上线后，字节级相同的页面只产出一次；
		//真实站点的列表/详情页内容也各不相同，这里对齐真实形态）。
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><h1>` + r.URL.Path + `</h1><div id="app"></div>
<script>
(function () {
  var mk = function (h, t) {
    var a = document.createElement('a');
    a.href = h; a.textContent = t;
    document.getElementById('app').appendChild(a);
  };
  mk('/list.php', '列表');
  mk('/detail.php', '详情');
})();
</script>
</body></html>`))
	}))
	defer spa.Close()

	taskIde := "t-spa-e2e"
	seedIde := "capHttp-spae2e0001"
	conf.L.Lock()
	conf.GConf.PassiveTraffic = map[string]conf.CapMap{}
	capMap := conf.CapMap{}
	capMap.AllHttpCap = append(capMap.AllHttpCap, &conf.HttpCapturedFlow{
		TaskIde:    taskIde,
		IdeTraffic: seedIde,
		Method:     "GET",
		URL:        spa.URL + "/",
		Domain:     spa.URL,
		TLS:        "HTTP",
	})
	conf.GConf.PassiveTraffic[taskIde] = capMap
	conf.L.Unlock()

	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		EnableAutoCrawl:           true,
		AutoCrawlRun:              true,
		AutoCrawlDepth:            2, //深度1只抓起点层，链接抽到也不会跟进
		HttpSelectedScanUrlRowIde: []string{seedIde},
	}

	flows, visited, err := RunAutoCrawl(task)
	if err != nil {
		t.Fatalf("爬取失败: %v", err)
	}
	if visited == 0 {
		t.Fatal("SPA 站没有任何成功抓取")
	}

	//浏览器渲染后 DOM 里必须能拿到 JS 注入的两条链接（每条链接再 GET 一轮又各自
	//命中"零链接回退"，所以产出里应包含 list.php / detail.php）
	got := map[string]bool{}
	for _, f := range flows {
		got[f.URL] = true
	}
	if !got[spa.URL+"/list.php"] || !got[spa.URL+"/detail.php"] {
		t.Fatalf("浏览器回退未拿到 JS 注入的链接, 产出: %v", got)
	}
}
