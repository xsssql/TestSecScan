package scanFun

// HostCrawlInject_test.go —— 「主机发现端口启用爬虫」的注入过滤护栏（2026-10-29）
//
// 覆盖的都是"错了会静默越界/漏扫"的分支：
//   - 开关未开时绝不能注入（默认行为必须是纯 Web）；
//   - 归属只看域名/IP（端口可以不同），但「限定扫描范围」写了端口时必须卡端口；
//   - 端点 URL 必须用主机扫描目标的原始形态（域名），不能把解析后的 IP 当成扫描目标；
//   - 爬虫种子按开关分流：只开 HostPortCrawl 时不爬勾选 URL。

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// withCrawlTask 构造任务内存流量表并注册清理。
func withCrawlTask(t *testing.T, taskIde string, packs []*conf.HttpCapturedFlow) {
	t.Helper()
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	conf.GConf.PassiveTraffic[taskIde] = conf.CapMap{AllHttpCap: packs}
	conf.L.Unlock()
	t.Cleanup(func() {
		conf.L.Lock()
		delete(conf.GConf.PassiveTraffic, taskIde)
		conf.L.Unlock()
	})
}

func TestInjectHostScanHttpFlows_RequiresSwitch(t *testing.T) {
	taskIde := "t-hostcrawl-off"
	withCrawlTask(t, taskIde, []*conf.HttpCapturedFlow{
		{IdeTraffic: "capHttp-1", Domain: "http://a.com", URL: "http://a.com/index.html", Method: "GET"},
	})
	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		HostPortCrawl:             false, //开关关闭
		HttpSelectedScanUrlRowIde: []string{"capHttp-1"},
	}
	endpoints := []hostHttpEndpoint{
		{URL: "http://192.0.2.10:8080/", Host: "a.com", StatusCode: 200},
	}
	injectHostScanHttpFlows(task, endpoints)
	if len(task.HostCrawlExtraSeeds) != 0 || len(task.HostCrawlExtraIde) != 0 {
		t.Fatalf("开关未开时不得注入，实际 seeds=%v ides=%v", task.HostCrawlExtraSeeds, task.HostCrawlExtraIde)
	}
	if len(conf.GConf.PassiveTraffic[taskIde].AllHttpCap) != 1 {
		t.Error("开关未开时不得写入内存流量表")
	}
}

func TestInjectHostScanHttpFlows_DomainMatchIgnoresPort(t *testing.T) {
	taskIde := "t-hostcrawl-domain"
	withCrawlTask(t, taskIde, []*conf.HttpCapturedFlow{
		{IdeTraffic: "capHttp-1", Domain: "http://a.com", URL: "http://a.com/index.html", Method: "GET"},
	})
	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		HostPortCrawl:             true,
		HttpSelectedScanUrlRowIde: []string{"capHttp-1"},
	}
	endpoints := []hostHttpEndpoint{
		// 探测用的是解析后 IP，但 Host 是主机扫描目标（域名）→ 必须以域名注入
		{URL: "http://192.0.2.10:8080/", Host: "a.com", StatusCode: 200},
		// 端口与勾选 URL 不同也允许（归属只看域名/IP）
		{URL: "http://192.0.2.10:9090/", Host: "a.com", StatusCode: 200},
		// 别的域名：不注入
		{URL: "http://192.0.2.11:8080/", Host: "b.com", StatusCode: 200},
	}
	injectHostScanHttpFlows(task, endpoints)

	if len(task.HostCrawlExtraSeeds) != 2 {
		t.Fatalf("应注入 2 个同域名端点，实际 %v", task.HostCrawlExtraSeeds)
	}
	want := map[string]bool{"http://a.com:8080/": true, "http://a.com:9090/": true}
	for _, seed := range task.HostCrawlExtraSeeds {
		if !want[seed] {
			t.Errorf("端点 URL 必须使用原始域名形态，实际 %q", seed)
		}
	}
	if len(task.HostCrawlExtraIde) != 2 {
		t.Errorf("注入包 Ide 应与端点一一对应，实际 %v", task.HostCrawlExtraIde)
	}
}

func TestInjectHostScanHttpFlows_ScopePortMustMatch(t *testing.T) {
	taskIde := "t-hostcrawl-scope"
	withCrawlTask(t, taskIde, []*conf.HttpCapturedFlow{
		{IdeTraffic: "capHttp-1", Domain: "http://sub.a.com", URL: "http://sub.a.com/index.html", Method: "GET"},
	})
	// 范围显式写了端口：只有 8080 能进
	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		HostPortCrawl:             true,
		ScanningRange:             "*.a.com:8080",
		HttpSelectedScanUrlRowIde: []string{"capHttp-1"},
	}
	endpoints := []hostHttpEndpoint{
		{URL: "http://192.0.2.10:8080/", Host: "sub.a.com", StatusCode: 200},
		{URL: "http://192.0.2.10:9090/", Host: "sub.a.com", StatusCode: 200},
	}
	injectHostScanHttpFlows(task, endpoints)

	if len(task.HostCrawlExtraSeeds) != 1 || task.HostCrawlExtraSeeds[0] != "http://sub.a.com:8080/" {
		t.Fatalf("范围写了端口时必须卡端口，实际 %v", task.HostCrawlExtraSeeds)
	}
}

func TestInjectHostScanHttpFlows_IPHostMatch(t *testing.T) {
	taskIde := "t-hostcrawl-ip"
	withCrawlTask(t, taskIde, []*conf.HttpCapturedFlow{
		{IdeTraffic: "capHttp-1", Domain: "http://10.0.0.5", URL: "http://10.0.0.5/index.html", Method: "GET"},
	})
	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		HostPortCrawl:             true,
		HttpSelectedScanUrlRowIde: []string{"capHttp-1"},
	}
	injectHostScanHttpFlows(task, []hostHttpEndpoint{
		{URL: "http://10.0.0.5:8080/", Host: "10.0.0.5", StatusCode: 200},
		{URL: "http://10.0.0.6:8080/", Host: "10.0.0.6", StatusCode: 200},
	})
	if len(task.HostCrawlExtraSeeds) != 1 || task.HostCrawlExtraSeeds[0] != "http://10.0.0.5:8080/" {
		t.Fatalf("IP 归属判定错误，实际 %v", task.HostCrawlExtraSeeds)
	}
}

func TestInjectHostScanHttpFlows_NoCheckedHostSkips(t *testing.T) {
	taskIde := "t-hostcrawl-nohost"
	withCrawlTask(t, taskIde, nil)
	task := &conf.NewWebScanTaskConfig{TaskIde: taskIde, HostPortCrawl: true}
	injectHostScanHttpFlows(task, []hostHttpEndpoint{
		{URL: "http://192.0.2.10:8080/", Host: "a.com", StatusCode: 200},
	})
	if len(task.HostCrawlExtraSeeds) != 0 {
		t.Fatalf("取不到勾选主机时不得注入（避免越界），实际 %v", task.HostCrawlExtraSeeds)
	}
}

func TestBuildAutoCrawlSeeds_HostPortCrawlOnly(t *testing.T) {
	taskIde := "t-hostcrawl-seeds"
	withCrawlTask(t, taskIde, []*conf.HttpCapturedFlow{
		{IdeTraffic: "capHttp-1", Domain: "http://a.com", URL: "http://a.com/index.html", Method: "GET"},
	})
	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		EnableAutoCrawl:           false, //主爬虫关闭
		HostPortCrawl:             true,
		HttpSelectedScanUrlRowIde: []string{"capHttp-1"},
		HostCrawlExtraSeeds:       []string{"http://a.com:8080/"},
	}
	seeds := buildAutoCrawlSeeds(task)
	if len(seeds) != 1 {
		t.Fatalf("只开主机端口爬虫时应只有主机端点起点，实际 %+v", seeds)
	}
	if seeds[0].URL != "http://a.com:8080/" {
		t.Errorf("起点应为主机端点，实际 %q", seeds[0].URL)
	}
}

// TestInjectHostScanHttpFlows_DefaultPortScope 钉住默认端口边界：
// 范围显式写 `a.com:80` 时，端点 http://a.com:80 必须能命中（不能因为 origin 去掉默认端口而误判为"无端口"）。
func TestInjectHostScanHttpFlows_DefaultPortScope(t *testing.T) {
	taskIde := "t-hostcrawl-port80"
	withCrawlTask(t, taskIde, []*conf.HttpCapturedFlow{
		{IdeTraffic: "capHttp-1", Domain: "http://a.com", URL: "http://a.com/index.html", Method: "GET"},
	})
	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		HostPortCrawl:             true,
		ScanningRange:             "a.com:80",
		HttpSelectedScanUrlRowIde: []string{"capHttp-1"},
	}
	injectHostScanHttpFlows(task, []hostHttpEndpoint{
		{URL: "http://192.0.2.10:80/", Host: "a.com", StatusCode: 200},
		{URL: "http://192.0.2.10:8080/", Host: "a.com", StatusCode: 200},
	})
	if len(task.HostCrawlExtraSeeds) != 1 || task.HostCrawlExtraSeeds[0] != "http://a.com:80/" {
		t.Fatalf("范围写 80 时只应保留 80 端口端点（且起点保留显式端口），实际 %v", task.HostCrawlExtraSeeds)
	}
}
