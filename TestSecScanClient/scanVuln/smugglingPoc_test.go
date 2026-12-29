package scanVuln

// smugglingPoc_test.go —— 内置 HTTP 请求走私检测模版（vuln-smug-100x，2026-12-26）护栏。
//
// 用裸 TCP 服务端模拟三类后端，逐份模版跑一遍：
//   - strict（规范）：CL 与 TE 并存 / TE 值不合法 → 直接 400 并断开 → 任何模版都不得命中；
//   - clFirst（CL 优先型后端，TE.CL 的后端侧）：忽略 TE，只按 Content-Length 读完请求体，
//     剩余字节当作同一连接上的下一个请求处理 → vuln-smug-1001 / 1002 命中，1003 / 1004 不得命中；
//   - lenientTE（解析不严格的后端，TE.TE 的后端侧）：任何 TE 头都按分块编码解析（不校验取值、
//     不要求 chunked 在末尾），分块体之后的字节当作下一个请求 → vuln-smug-1003 / 1004 命中，
//     1001 / 1002 不得命中（它们的分块体把被走私请求整个包在里面，按 TE 读完就没有剩余）。

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

const smugDir = "../../TestSecController/poc/yaml/common"

func loadSmugglingTemplates(t *testing.T) map[string]*conf.VulnFormYaml {
	t.Helper()
	entries, err := os.ReadDir(smugDir)
	if err != nil {
		t.Fatalf("read builtin dir: %v", err)
	}
	out := map[string]*conf.VulnFormYaml{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".yaml") || !strings.HasPrefix(name, "vuln-smug-") {
			continue
		}
		ide := strings.TrimSuffix(name, ".yaml")
		if form := loadBuiltinTemplate(t, ide); form != nil {
			out[ide] = form
		}
	}
	if len(out) != 4 {
		t.Fatalf("内置走私检测模版应有 4 份，实际加载到 %d 份", len(out))
	}
	return out
}

func newSmugScanner(t *testing.T, baseURL string, form *conf.VulnFormYaml) *Scanner {
	t.Helper()
	sc, err := NewScanner(ScannerOption{
		VulnForm:     form,
		Flow:         &conf.HttpCapturedFlow{URL: baseURL + "/", Method: "GET"},
		TaskIde:      "smuggling-test",
		UUID:         "smuggling-uuid",
		Timeout:      5,
		SilentReport: true,
	})
	if err != nil {
		t.Fatalf("NewScanner(%s): %v", form.VulnIde, err)
	}
	return sc
}

// chunkedBodyLen 返回分块体（含终止块与 trailer 空行）的字节长度；解析不了返回 -1。
func chunkedBodyLen(body string) int {
	pos := 0
	for {
		i := strings.Index(body[pos:], "\r\n")
		if i < 0 {
			return -1
		}
		size, err := strconv.ParseInt(strings.TrimSpace(body[pos:pos+i]), 16, 64)
		if err != nil {
			return -1
		}
		pos += i + 2
		if size == 0 {
			// trailer：读到空行为止
			for {
				j := strings.Index(body[pos:], "\r\n")
				if j < 0 {
					return -1
				}
				if j == 0 {
					return pos + 2
				}
				pos += j + 2
			}
		}
		pos += int(size)
		if !strings.HasPrefix(body[pos:], "\r\n") {
			return -1
		}
		pos += 2
	}
}

// startSmugBackend 起一个模拟后端。mode: strict / clFirst / lenientTE。
// 收到"读不完/多出来的字节"时：剩余字节非空就多回一个响应（= 把它当成了下一个请求）。
func startSmugBackend(t *testing.T, mode string) *rawTestServer {
	t.Helper()
	return startRawTestServer(t, func(data string, write func(string)) {
		head, body, _ := strings.Cut(data, "\r\n\r\n")
		lower := strings.ToLower(head)
		cl := -1
		if i := strings.Index(lower, "content-length:"); i >= 0 {
			line := head[i+len("content-length:"):]
			if j := strings.Index(line, "\r\n"); j >= 0 {
				line = line[:j]
			}
			if n, err := strconv.Atoi(strings.TrimSpace(line)); err == nil {
				cl = n
			}
		}
		hasTE := strings.Contains(lower, "transfer-encoding:")

		if mode == "strict" {
			// 规范：CL 与 TE 并存必须拒绝；TE 取值不是单独的 chunked 也必须拒绝
			bad := (hasTE && cl >= 0) || strings.Contains(lower, "transfer-encoding: chunked,") ||
				strings.Contains(lower, "transfer-encoding: xchunked") || strings.Contains(lower, "transfer-encoding: chunked;")
			if bad {
				write("HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
				return
			}
			write(okResp("ok"))
			return
		}

		consumed := len(body)
		switch mode {
		case "clFirst":
			if cl >= 0 && cl <= len(body) {
				consumed = cl
			}
		case "lenientTE":
			if hasTE {
				if n := chunkedBodyLen(body); n >= 0 && n <= len(body) {
					consumed = n
				}
			} else if cl >= 0 && cl <= len(body) {
				consumed = cl
			}
		}
		if consumed < len(body) && strings.TrimSpace(body[consumed:]) != "" {
			write(okResp("first") + notFoundResp("smuggled"))
			return
		}
		write(okResp("first"))
	})
}

// TestBuiltinSmugglingTemplatesShape 模版自身形态：必须是原始报文步骤、判定看同一连接上的两个状态行。
func TestBuiltinSmugglingTemplatesShape(t *testing.T) {
	for ide, form := range loadSmugglingTemplates(t) {
		if len(form.RequestConfigs) != 1 {
			t.Errorf("%s: 应只有 1 个请求步骤，实际 %d", ide, len(form.RequestConfigs))
			continue
		}
		rc := form.RequestConfigs[0]
		if !rc.Unsafe {
			t.Errorf("%s: 请求步骤必须是原始报文（Unsafe=true）", ide)
		}
		raw := rc.PostData
		if !strings.Contains(raw, "Transfer-Encoding:") || !strings.Contains(raw, "Content-Length: ") {
			t.Errorf("%s: 原始报文应同时带 Transfer-Encoding 与 Content-Length", ide)
		}
		// 被走私的请求必须是固定长度的 HTTP/1.0 请求：不依赖 Host 长度，Content-Length 才能写成常量
		if !strings.Contains(raw, " HTTP/1.0\r\n") || strings.Contains(strings.SplitN(raw, "\r\n\r\n", 2)[1], "{{Host}}") {
			t.Errorf("%s: 被走私的请求应为固定长度的 HTTP/1.0 请求", ide)
		}
		if len(form.MatchRules) != 1 || form.MatchRules[0].MatchType != "regex" || form.MatchRules[0].ResponseIndex != 0 {
			t.Errorf("%s: 应只有 1 条针对第 1 步的 regex 规则", ide)
		}
		if form.TestDepth != "single-domain" {
			t.Errorf("%s: 应为 single-domain（每个主机只探一次），实际 %q", ide, form.TestDepth)
		}
	}
}

// TestBuiltinSmugglingTemplatesAgainstBackends 三类后端 × 四份模版：只有对应类型的解析缺陷才命中。
func TestBuiltinSmugglingTemplatesAgainstBackends(t *testing.T) {
	// want[mode][ide] = 是否应命中
	want := map[string]map[string]bool{
		"strict":    {"vuln-smug-1001": false, "vuln-smug-1002": false, "vuln-smug-1003": false, "vuln-smug-1004": false},
		"clFirst":   {"vuln-smug-1001": true, "vuln-smug-1002": true, "vuln-smug-1003": false, "vuln-smug-1004": false},
		"lenientTE": {"vuln-smug-1001": false, "vuln-smug-1002": false, "vuln-smug-1003": true, "vuln-smug-1004": true},
	}
	for mode, expects := range want {
		srv := startSmugBackend(t, mode)
		for ide, form := range loadSmugglingTemplates(t) {
			t.Run(ide+"@"+mode, func(t *testing.T) {
				sc := newSmugScanner(t, srv.url(), form)
				_, found, err := sc.Run()
				if err != nil {
					t.Fatalf("Run: %v", err)
				}
				if found != expects[ide] {
					t.Fatalf("found=%v，期望 %v", found, expects[ide])
				}
				if found {
					// 命中证据：请求原文原样；响应按条目拆开——[请求｜首个响应] + [空请求｜被走私请求的响应]
					detail := sc.buildDetailForSnapshots(sc.opt.VulnForm, sc.opt.Flow, sc.lastSnapshots)
					if detail == nil || len(detail.Requests) != 2 {
						t.Fatalf("命中证据应为 2 个条目（请求+响应1、被走私请求的响应），实际 %d", len(detail.Requests))
					}
					if !strings.HasPrefix(detail.Requests[0].RequestData, "POST / HTTP/1.") || !strings.Contains(detail.Requests[0].ResponseData, "200 OK") {
						t.Errorf("第 1 条应为探测请求与它自己的响应: %q / %q", detail.Requests[0].RequestData, detail.Requests[0].ResponseData)
					}
					if detail.Requests[1].RequestData != "" || !strings.Contains(detail.Requests[1].ResponseData, "404") {
						t.Errorf("第 2 条应为空请求 + 被走私请求的响应: %q / %q", detail.Requests[1].RequestData, detail.Requests[1].ResponseData)
					}
				}
			})
		}
	}
}

// TestSmugglingPocFilesPresent 四份模版文件都在内置目录里（防止被误删/改名后上面的循环静默跳过）。
func TestSmugglingPocFilesPresent(t *testing.T) {
	for _, ide := range []string{"vuln-smug-1001", "vuln-smug-1002", "vuln-smug-1003", "vuln-smug-1004"} {
		if _, err := os.Stat(filepath.Join(smugDir, ide+".yaml")); err != nil {
			t.Errorf("内置模版 %s.yaml 缺失: %v", ide, err)
		}
	}
}
