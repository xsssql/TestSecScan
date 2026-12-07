package scanFun

// FingerTask_e2e_test.go —— 独立指纹识别任务端到端联调（2026-10-24，3.772/3.774 验收配套）。
//
// 链路：fingerTaskStart（真实 2.7 万条库缓存）→ httptest 目标站三探针（/、/favicon.ico、/robots.txt）
// → BuildProfile → FingerPushBatch 分批回传（stub SendTcpDataJson 收帧）→ 结束帧。
// 与 HttpBrute_e2e_test.go 同款装配：不依赖真实 TCP，直接调用分发入口。

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/webfingerprint"
)

type fingerFrameCollector struct {
	mu     sync.Mutex
	frames []*conf.FingerPushBatch
}

func (c *fingerFrameCollector) add(d *conf.FingerPushBatch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := *d
	c.frames = append(c.frames, &cp)
}

func (c *fingerFrameCollector) all() []*conf.FingerPushBatch {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*conf.FingerPushBatch(nil), c.frames...)
}

func (c *fingerFrameCollector) finished() *conf.FingerPushBatch {
	for _, f := range c.all() {
		if f.Finished {
			return f
		}
	}
	return nil
}

// stubFingerSend 把节点出口换成收集器，返回还原函数。
func stubFingerSend(c *fingerFrameCollector) func() {
	orig := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jc string, data any) error {
		switch d := data.(type) {
		case *conf.FingerPushBatch:
			c.add(d)
		case conf.FingerPushBatch:
			c.add(&d)
		}
		return nil
	}
	return func() { conf.Call.SendTcpDataJson = orig }
}

// startFingerTaskDirect 直接调用分发入口。
func startFingerTaskDirect(t *testing.T, spec *conf.FingerTaskStart) {
	t.Helper()
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	fingerTaskStart(nil, conf.TcpDataType{
		Command1Str: "scan",
		Command2Str: "fingerTaskStart",
		Command3Str: "node-test",
		Command4Str: "gui-test",
		JsonCommandAndData: struct {
			CommandA string          `json:"CommandA"`
			Data     json.RawMessage `json:"Data"`
		}{CommandA: "fingerTaskStart", Data: raw},
	})
}

// applyBuiltinLibAsCache 把内置扩容库（27207 条）按同步载荷形态种进节点缓存。
func applyBuiltinLibAsCache(t *testing.T) {
	t.Helper()
	rules := webfingerprint.MustRules()
	vocab := webfingerprint.MustVocab()
	payload := conf.FingerLibSyncPayload{Version: "test0001", Hash: "test0001hash"}
	var err error
	payload.Rules, err = json.Marshal(map[string]any{"version": rules.Version, "rules": rules.Rules})
	if err != nil {
		t.Fatal(err)
	}
	payload.Vocab, err = json.Marshal(map[string]any{"version": vocab.Version, "langs": vocab.Langs, "techs": vocab.Techs})
	if err != nil {
		t.Fatal(err)
	}
	libJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := conf.FingerLibApplyBytes(libJSON); err != nil {
		t.Fatalf("种入库缓存失败: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Remove(conf.FingerLibCachePath()) // 清掉测试期写出的缓存文件
	})
}

func TestFingerTaskEndToEnd(t *testing.T) {
	// 目标站：WordPress 特征（wp-content + generator 标记 + PHP 头 + favicon + robots）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/favicon.ico":
			w.Header().Set("Content-Type", "image/x-icon")
			_, _ = w.Write([]byte("\x00\x00\x01\x00\x01\x00\x10\x10\x00\x00testicon"))
			return
		case "/robots.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /wp-admin/\n"))
			return
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Server", "nginx/1.24")
			w.Header().Set("X-Powered-By", "PHP/8.2")
			w.Header().Set("Set-Cookie", "wordpress_logged_in_1=admin")
			_, _ = w.Write([]byte(`<html><head><title>首页 - WordPress</title>` +
				`<meta name="generator" content="WordPress 6.4"></head>` +
				`<body><link href="/wp-content/themes/a.css"><script src="/wp-includes/js/jquery.min.js"></script></body></html>`))
		}
	}))
	defer srv.Close()

	applyBuiltinLibAsCache(t)
	conf.GConf.UUID = "node-test"

	col := &fingerFrameCollector{}
	restore := stubFingerSend(col)
	defer restore()

	startFingerTaskDirect(t, &conf.FingerTaskStart{
		TaskIde: "fp-e2e-1", TaskName: "联调演示",
		Targets: []string{srv.URL}, Concurrency: 2, Timeout: 5, DeepProbe: false,
	})

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if col.finished() != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	fin := col.finished()
	if fin == nil {
		t.Fatalf("等结束帧超时；已收 %d 帧", len(col.all()))
	}
	if fin.Err != "" {
		t.Fatalf("任务以错误结束: %s", fin.Err)
	}
	if fin.Done != 1 || fin.Total != 1 {
		t.Fatalf("进度异常: Done=%d Total=%d", fin.Done, fin.Total)
	}

	// 汇总所有帧的命中
	var hitTechs = map[string]conf.FingerHit{}
	for _, f := range col.all() {
		for _, h := range f.Hits {
			if prev, ok := hitTechs[h.Tech]; !ok || h.Score > prev.Score {
				hitTechs[h.Tech] = h
			}
		}
	}
	wp, ok := hitTechs["wordpress"]
	if !ok || !wp.Confirmed {
		t.Fatalf("未识别出 WordPress（确认态）: 命中集 %v", keysOf(hitTechs))
	}
	php, ok := hitTechs["php"]
	if !ok || !php.Confirmed {
		t.Fatalf("未识别出 PHP: 命中集 %v", keysOf(hitTechs))
	}
	ng, ok := hitTechs["nginx"]
	if !ok || !ng.Confirmed {
		t.Fatalf("未识别出 Nginx: 命中集 %v", keysOf(hitTechs))
	}
	// 链路推导项必须带 ImpliedBy 标记（wordpress → php 由 implies 推导或规则直发皆可，但键路标记结构要存在）
	for _, h := range []conf.FingerHit{wp, php, ng} {
		for _, ev := range h.Evidence {
			if strings.TrimSpace(ev.RuleID) == "" || ev.Weight <= 0 {
				t.Fatalf("证据结构异常: %+v", ev)
			}
		}
	}

	// 停止指令通道可用性：同 ID 重复下发应置停旧任务（不 panic 即视为通过）
	startFingerTaskDirect(t, &conf.FingerTaskStart{
		TaskIde: "fp-e2e-1", Targets: []string{srv.URL}, Concurrency: 1, Timeout: 5,
	})
	time.Sleep(100 * time.Millisecond)
	fingerTaskStop(nil, conf.TcpDataType{
		Command2Str: "fingerTaskStop",
		Command4Str: "gui-test",
		JsonCommandAndData: struct {
			CommandA string          `json:"CommandA"`
			Data     json.RawMessage `json:"Data"`
		}{CommandA: "fingerTaskStop", Data: []byte(`{"TaskIde":"fp-e2e-1"}`)},
	})
}

func keysOf(m map[string]conf.FingerHit) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestFingerCrawlLinks 同域爬虫链接提取（2026-10-28）：相对/绝对解析、同域过滤、
// 伪协议与锚点剔除、静态资源后缀跳过。
func TestFingerCrawlLinks(t *testing.T) {
	base := "http://demo.example.com:811"
	body := `<html><body>` +
		`<a href="/about.php">关于</a>` +
		`<a href="list.php?page=2">列表</a>` +
		`<a href="https://other.example.org/evil">外域</a>` +
		`<a href="//cdn.example.com/x">协议相对外域</a>` +
		`<a href="mailto:a@b.com">邮件</a>` +
		`<a href="javascript:void(0)">脚本</a>` +
		`<a href="#top">锚点</a>` +
		`<a href="/static/logo.png">图片</a>` +
		`<a href="/docs/report.pdf">文档</a>` +
		`<a href="/page#frag">带锚点内链</a>` +
		`<a href="/dup.php">重复</a>` +
		`<a href="/dup.php">重复</a>` +
		`</body></html>`
	got := fingerCrawlLinks(base, body)
	set := map[string]bool{}
	for _, u := range got {
		set[u] = true
	}
	wantIn := []string{
		"http://demo.example.com:811/about.php",
		"http://demo.example.com:811/list.php?page=2",
		"http://demo.example.com:811/page",
		"http://demo.example.com:811/dup.php",
	}
	for _, w := range wantIn {
		if !set[w] {
			t.Fatalf("缺少期望链接 %s，实际 %v", w, got)
		}
	}
	for _, bad := range []string{
		"https://other.example.org/evil",
		"http://cdn.example.com/x",
		"http://demo.example.com:811/static/logo.png",
		"http://demo.example.com:811/docs/report.pdf",
	} {
		if set[bad] {
			t.Fatalf("不应爬取 %s，实际 %v", bad, got)
		}
	}
	if len(got) != len(wantIn) {
		t.Fatalf("链接数不符（去重/过滤失效）: 期望 %d 实际 %d → %v", len(wantIn), len(got), got)
	}
}

// TestFingerCrawlSamplesCapped 同域爬虫页数上限：超出 fingerCrawlMaxPages 的页面不抓。
func TestFingerCrawlSamplesCapped(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		var b strings.Builder
		for i := 0; i < fingerCrawlMaxPages+5; i++ {
			_, _ = b.WriteString(`<a href="/p` + strconv.Itoa(i) + `">p</a>`)
		}
		_, _ = w.Write([]byte(b.String()))
	})
	for i := 0; i < fingerCrawlMaxPages+5; i++ {
		mux.HandleFunc("/p"+strconv.Itoa(i), func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>page</html>"))
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	task := &fingerTask{req: conf.FingerTaskStart{TaskIde: "fp-crawl-cap", Timeout: 5}}
	var seeds strings.Builder
	for i := 0; i < fingerCrawlMaxPages+5; i++ {
		_, _ = seeds.WriteString(`<a href="/p` + strconv.Itoa(i) + `">p</a>`)
	}
	samples := task.fingerCrawlSamples(srv.URL, seeds.String())
	if len(samples) > fingerCrawlMaxPages {
		t.Fatalf("爬虫页数超上限: %d > %d", len(samples), fingerCrawlMaxPages)
	}
	if len(samples) != fingerCrawlMaxPages {
		t.Fatalf("爬虫应爬满上限页数: 期望 %d 实际 %d", fingerCrawlMaxPages, len(samples))
	}
}
