//go:build lab
// +build lab

// poc_lab_test.go —— POC 靶场联调 harness（手动运行，不参与常规 go test）。
//
// 用途：把一份 CVE 模板 YAML 直接灌入真实 YAML 扫描引擎，对 vulhub 靶场环境
// （或任意 HTTP 目标）做阳性/阴性验证，输出命中结果、匹配证据与逐包请求/响应。
//
// 用法（工作目录 TestSecScanClient）：
//
//	LAB_POC=../../TestSecController/poc/yaml/cve/vuln-cve-XXXX.yaml \
//	LAB_TARGET=http://10.10.10.176:8080 \
//	LAB_TIMEOUT=20 \
//	go test -tags lab -run TestPocLab ./scanVuln/ -v
//
// 输出末尾打印一行 "===LABRESULT=== {...}" 的 JSON，便于编排脚本解析。
package scanVuln

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/gopoc"
	T "github.com/xsssql/tools/tools"
	"gopkg.in/yaml.v3"
)

// labExchange 单个请求步骤的请求/响应摘要（联调展示用）
type labExchange struct {
	Index    int    `json:"index"`
	URL      string `json:"url"`
	Method   string `json:"method"`
	Status   int    `json:"status"`
	TimeMs   int64  `json:"timeMs"`
	Request  string `json:"request,omitempty"`
	Response string `json:"response,omitempty"`
}

// labResult harness 一次运行的完整结果
type labResult struct {
	PocPath   string        `json:"pocPath"`
	VulnIde   string        `json:"vulnIde"`
	CVEId     string        `json:"cveId"`
	Target    string        `json:"target"`
	HitURL    string        `json:"hitUrl,omitempty"`
	Found     bool          `json:"found"`
	Err       string        `json:"err,omitempty"`
	HitPayload string       `json:"hitPayload,omitempty"`
	Evidence  []string      `json:"evidence,omitempty"`
	Steps     int           `json:"steps"`
	Exchanges []labExchange `json:"exchanges,omitempty"`
	Millis    int64         `json:"millis"`
}

func TestPocLab(t *testing.T) {
	// Go POC 模式:LAB_GOPROC=源码路径(优先)
	if goPoc := strings.TrimSpace(os.Getenv("LAB_GOPROC")); goPoc != "" {
		runPocLabGo(t, goPoc, strings.TrimSpace(os.Getenv("LAB_TARGET")))
		return
	}
	pocPath := strings.TrimSpace(os.Getenv("LAB_POC"))
	target := strings.TrimSpace(os.Getenv("LAB_TARGET"))
	if pocPath == "" || target == "" {
		t.Fatal("需要 LAB_POC 与 LAB_TARGET 环境变量")
	}
	timeoutSec := 20
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("LAB_TIMEOUT"))); err == nil && v > 0 {
		timeoutSec = v
	}
	clip := 4096
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("LAB_CLIP"))); err == nil && v > 0 {
		clip = v
	}

	raw, err := os.ReadFile(pocPath)
	if err != nil {
		t.Fatalf("POC 读取失败: %v", err)
	}
	var form conf.VulnFormYaml
	if err := yaml.Unmarshal(raw, &form); err != nil {
		t.Fatalf("POC 解析失败: %v", err)
	}

	// Flow URL：默认取 LAB_TARGET 的 scheme://host:port/，保留可能存在的路径前缀
	flowURL := target
	if !strings.HasSuffix(flowURL, "/") {
		flowURL += "/"
	}
	if u, err := url.Parse(target); err == nil && u.Host != "" {
		flowURL = u.Scheme + "://" + u.Host + "/"
	}

	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         &form,
		Flow:             &conf.HttpCapturedFlow{URL: flowURL, Method: "GET"},
		HookRules:        hookRules,
		TaskIde:          "poclab-" + form.VulnIde,
		UUID:             "uuid-poclab-" + form.VulnIde,
		Timeout:          timeoutSec,
		MaxRetry:         0,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	defer func() { sc.Close() }()

	started := time.Now()
	_, found, runErr := sc.Run()
	result := labResult{
		PocPath:  pocPath,
		VulnIde:  form.VulnIde,
		CVEId:    form.CVEId,
		Target:   flowURL,
		Found:    found,
		Millis:   time.Since(started).Milliseconds(),
	}
	if runErr != nil {
		result.Err = runErr.Error()
	}

	// 命中明细（SilentReport 模式结果在内存）
	if d := sc.LastFoundDetail(); d != nil {
		result.HitPayload = d.HitPayload
		result.HitURL = d.URL
	}

	// 匹配证据（只打印成立的规则）
	for _, ev := range sc.MatchEvidence() {
		if !ev.Hit {
			continue
		}
		result.Evidence = append(result.Evidence, fmt.Sprintf("#%d %s %s %s [%s] hit@resp%d content=%.120s",
			ev.Index, ev.MatchType, ev.Target, ev.Condition, ev.Logic, ev.HitResponseIndex, ev.Content))
	}

	// 逐包请求/响应
	result.Steps = len(form.RequestConfigs)
	for i, snap := range sc.Snapshots() {
		ex := labExchange{Index: i, URL: snap.RequestURL, Method: snap.RequestMethod, TimeMs: snap.ElapsedMs}
		reqRaw := BuildRawRequestText(snap, "")
		ex.Request = clipLab(reqRaw, clip)
		if snap.Response != nil {
			ex.Status = snap.Response.StatusCode
			ex.Response = clipLab(BuildRawResponseText(snap.Response), clip)
		}
		result.Exchanges = append(result.Exchanges, ex)
	}

	// 人类可读摘要
	fmt.Printf("\n----- POC LAB -----\nPOC   : %s (%s / %s)\nTarget: %s\nFound : %v  (%.1fs, steps=%d)\n",
		pocPath, result.VulnIde, result.CVEId, flowURL, found, float64(result.Millis)/1000.0, result.Steps)
	if result.Err != "" {
		fmt.Printf("Err   : %s\n", result.Err)
	}
	if result.HitPayload != "" {
		fmt.Printf("Hit   : %.200s\n", result.HitPayload)
	}
	for _, e := range result.Evidence {
		fmt.Printf("EV    : %s\n", e)
	}
	for _, ex := range result.Exchanges {
		fmt.Printf("STEP%d : %s %s -> %d (%dms)\n", ex.Index, ex.Method, ex.URL, ex.Status, ex.TimeMs)
	}

	// 机器可读结果行（编排脚本解析用）
	b, _ := json.Marshal(&result)
	fmt.Printf("===LABRESULT=== %s\n", string(b))
}

// runPocLabGo Go POC(yaegi)模式的靶场验证:LAB_GOPROC=源码路径 + LAB_TARGET=目标
func runPocLabGo(t *testing.T, srcPath, target string) {
	t.Helper()
	if srcPath == "" || target == "" {
		t.Fatal("需要 LAB_GOPROC 与 LAB_TARGET 环境变量")
	}
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("Go POC 源码读取失败: %v", err)
	}
	flowURL := target
	if !strings.HasSuffix(flowURL, "/") {
		flowURL += "/"
	}
	if u, err := url.Parse(target); err == nil && u.Host != "" {
		flowURL = u.Scheme + "://" + u.Host + "/"
	}
	findings, logs, httpCount, err := gopoc.RunGoPoc(string(raw),
		&conf.HttpCapturedFlow{URL: flowURL, Method: "GET"},
		gopoc.GoPocRunOpts{
			TaskIde:        "poclab-go",
			Timeout:        30 * time.Second,
			IgnoreCertErrs: true,
			AllowRedirects: true,
		})
	fmt.Printf("\n----- POC LAB (go) -----\nPOC   : %s\nTarget: %s\nHTTP requests: %d\nFindings: %d\n",
		srcPath, flowURL, httpCount, len(findings))
	for _, lg := range logs {
		fmt.Printf("LOG   : %.200s\n", lg)
	}
	result := map[string]interface{}{
		"pocPath":  srcPath,
		"target":   flowURL,
		"found":    len(findings) > 0,
		"findings": findings,
		"logs":     logs,
	}
	if err != nil {
		result["err"] = err.Error()
		fmt.Printf("Err   : %s\n", err.Error())
	}
	for _, f := range findings {
		fmt.Printf("HIT   : %s | %.200s\n", f.Name, f.Evidence)
	}
	b, _ := json.Marshal(&result)
	fmt.Printf("===LABRESULT=== %s\n", string(b))
}

// TestPocLabTpl 诊断:直接渲染一条 AdditionalParams 表达式,观察各阶段输出
// (LAB_EXPR=表达式, LAB_TPLSRC=模拟响应体文本)
func TestPocLabTpl(t *testing.T) {
	expr := os.Getenv("LAB_EXPR")
	src := os.Getenv("LAB_TPLSRC")
	if p := os.Getenv("LAB_TPLSRCFILE"); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			src = string(b)
		}
	}
	if expr == "" {
		expr = `$dir=regexExtract(GetRespBody(0), "load path: ([/0-9a-zA-Z._-]+)")`
	}
	te := newTemplateEngine()
	ctx := newTemplateContext()
	// 若给了 LAB_POCFILE:直接读真实模板文件,打印其 AdditionalParams 原文并解析
	if pf := os.Getenv("LAB_POCFILE"); pf != "" {
		if b, err := os.ReadFile(pf); err == nil {
			var form conf.VulnFormYaml
			if err := yaml.Unmarshal(b, &form); err == nil && len(form.RequestConfigs) > 1 {
				raw := form.RequestConfigs[1].AdditionalParams
				fmt.Printf("TPL-DIAG pocfile additionalParams raw=%q\n", raw)
				if src != "" {
					ctx2 := newTemplateContext()
					ctx2.setSnapshots([]RequestResponseSnapshot{{RequestMethod: "GET",
						Response: &T.HttpResponse{StatusCode: 500, Body: []byte(src)}}})
					_ = te.ParseAdditionalParams(raw, ctx2)
					if v, ok := ctx2.get("dir"); ok {
						fmt.Printf("TPL-DIAG pocfile dir=%q\n", v)
					} else {
						fmt.Printf("TPL-DIAG pocfile dir NOT SET\n")
					}
					// 再渲染步骤 URL,观察 $dir 替换结果
					rendered, rerr := te.Render(form.RequestConfigs[1].Url, ctx2)
					fmt.Printf("TPL-DIAG pocfile url=%q err=%v\n", rendered, rerr)
				}
			}
		}
	}
	if src != "" {
		snaps := []RequestResponseSnapshot{{RequestMethod: "GET", RequestURL: "http://lab/step0",
			Response: &T.HttpResponse{StatusCode: 500, Body: []byte(src)}}}
		ctx.setSnapshots(snaps)
	}
	// 直接走 ParseAdditionalParams
	if err := te.ParseAdditionalParams(expr, ctx); err != nil {
		fmt.Printf("TPL-DIAG parse err: %v\n", err)
	}
	if v, ok := ctx.get("dir"); ok {
		fmt.Printf("TPL-DIAG dir=%q len=%d\n", v, len(v))
	} else {
		fmt.Printf("TPL-DIAG dir NOT SET\n")
	}
	// 单独渲染 regexExtract 调用
	one := `regexExtract(GetRespBody(0), "load path: ([/0-9a-zA-Z._-]+)")`
	r1, err1 := te.Render(one, ctx)
	fmt.Printf("TPL-DIAG call1=%q err=%v\n", r1, err1)
	// 无引号 pattern 版本
	one2 := `regexExtract(GetRespBody(0), load path: ([/0-9a-zA-Z._-]+))`
	r2, err2 := te.Render(one2, ctx)
	fmt.Printf("TPL-DIAG call2=%q err=%v\n", r2, err2)
}

// TestPocLabHTTP 诊断:用 tools 库同款 ToHttpRequest 复现引擎请求
func TestPocLabHTTP(t *testing.T) {
	target := strings.TrimSpace(os.Getenv("LAB_TARGET"))
	rawReq := strings.TrimSpace(os.Getenv("LAB_RAWREQ"))
	if target == "" || rawReq == "" {
		t.Fatal("需要 LAB_TARGET 与 LAB_RAWREQ")
	}
	reqObj := T.ToHttpRequest(target, "POST", []byte(rawReq), "", "Content-Type: application/x-www-form-urlencoded\nUser-Agent: Mozilla/5.0", true, "", 15, 1048576, true)
	err, resp := T.HttpUrlStruct(reqObj)
	if err != nil {
		fmt.Printf("HTTPDIAG err=%v\n", err)
	}
	if resp != nil {
		fmt.Printf("HTTPDIAG status=%d bodyLen=%d body=%.200s\n", resp.StatusCode, len(resp.Body), string(resp.Body))
	}
}

func clipLab(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "\n...(truncated " + strconv.Itoa(len(s)) + " bytes)"
}
