package aiAgent

import (
	"encoding/json"
	"testing"
)

// ============================================================================
// extractBraceContent 单元测试
// 返回值不含两端花括号：extractBraceContent(`{"a":1}`, 0) == `"a":1`
// ============================================================================

func TestExtractBraceContent_Basic(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		startIdx int
		want     string
		wantOk   bool
	}{
		{"simple", `{"url":"https://x.com"}`, 0, `"url":"https://x.com"`, true},
		{"nested", `{"a":{"b":1}}`, 0, `"a":{"b":1}`, true},
		{"deeply nested", `{"a":{"b":{"c":1}}}`, 0, `"a":{"b":{"c":1}}`, true},
		{"string contains brace", `{"body":"{\"a\":1}"}`, 0, `"body":"{\"a\":1}"`, true},
		{"string contains close brace", `{"key":"val}ue"}`, 0, `"key":"val}ue"`, true},
		{"escaped backslash", `{"path":"C:\\Users"}`, 0, `"path":"C:\\Users"`, true},
		{"quoted object", `{"data":{"nested":"}"}}`, 0, `"data":{"nested":"}"}`, true},
		{"no open brace", `{"url":"x"}`, 5, "", false},
		{"unbalanced depth", `"key":"{"`, 0, "", false},
		{"empty", `{}`, 0, ``, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := extractBraceContent(tt.input, tt.startIdx)
			if ok != tt.wantOk {
				t.Errorf("extractBraceContent(%q, %d) ok=%v, want %v", tt.input, tt.startIdx, ok, tt.wantOk)
				return
			}
			if ok && got != tt.want {
				t.Errorf("extractBraceContent(%q, %d) = %q, want %q", tt.input, tt.startIdx, got, tt.want)
			}
		})
	}
}

// ============================================================================
// decodeToToolCall 单元测试
// ============================================================================

func TestDecodeToToolCall(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantOk   bool
		wantName string
	}{
		{
			name:     "format a - standard arguments string",
			input:    `{"name":"http_request","arguments":"{\"url\":\"https://x.com\"}"}`,
			wantOk:   true,
			wantName: "http_request",
		},
		{
			name:     "format b - args object",
			input:    `{"name":"tcp_request","args":{"host":"1.2.3.4","port":8080}}`,
			wantOk:   true,
			wantName: "tcp_request",
		},
		{
			name:     "format c - function_name field",
			input:    `{"function_name":"finish","args":{"conclusion":"done"}}`,
			wantOk:   true,
			wantName: "finish",
		},
		{
			name:   "invalid json",
			input:  `{not json}`,
			wantOk: false,
		},
		{
			name:   "missing name",
			input:  `{"arguments":"{}"}`,
			wantOk: false,
		},
		{
			name:   "empty args",
			input:  `{"name":"http_request"}`,
			wantOk: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			call, ok := decodeToToolCall(tt.input)
			if ok != tt.wantOk {
				t.Errorf("decodeToToolCall(%q) ok=%v, want %v", tt.input, ok, tt.wantOk)
				return
			}
			if ok && call.Function.Name != tt.wantName {
				t.Errorf("decodeToToolCall(%q) name=%q, want %q", tt.input, call.Function.Name, tt.wantName)
			}
		})
	}
}

// ============================================================================
// parseContentToolCalls 单元测试
// ============================================================================

func TestParseContentToolCalls(t *testing.T) {
	known := []string{"http_request", "tcp_request", "udp_send", "file_write", "finish", "generate_poc", "unknown_tool"}

	tests := []struct {
		name      string
		content   string
		wantCount int
		wantNames []string
	}{
		{
			name:      "plain text function call",
			content:   `让我探测目标\nhttp_request({"url":"https://example.com"})`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "function call with nested JSON in body",
			content:   `http_request({"url":"https://api.com/login","method":"POST","body":"{\"user\":\"admin\"}"})`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "function call with spaces",
			content:   `  http_request(  {"url":"https://x.com"}  )`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "finish call",
			content:   `分析完成。finish({"conclusion":"发现 SQL 注入漏洞","severity":"high"})`,
			wantCount: 1,
			wantNames: []string{"finish"},
		},
		{
			name:      "multiple calls",
			content:   `先发请求 http_request({"url":"https://a.com"}) 再发 tcp_request({"host":"1.2.3.4","port":80})`,
			wantCount: 2,
			wantNames: []string{"http_request", "tcp_request"},
		},
		{
			name:      "hex encoded full call (standard format a)",
			content:   `0x7b226e616d65223a22687474705f72657175657374222c22617267756d656e7473223a227b5c2275726c5c223a5c2268747470733a2f2f612e636f6d5c227d227d`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "hex encoded format b (args object)",
			content:   `0x7b226e616d65223a227463705f72657175657374222c2261726773223a7b22686f7374223a22312e322e332e34222c22706f7274223a383038307d7d`,
			wantCount: 1,
			wantNames: []string{"tcp_request"},
		},
		{
			name:      "base64 encoded standard format",
			content:   "base64:eyJuYW1lIjoiaHR0cF9yZXF1ZXN0IiwiYXJndW1lbnRzIjoie1widXJsXCI6XCJodHRwczovL2EuY29tXCJ9In0=",
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "hex prefix variant",
			content:   `hex:7b226e616d65223a22687474705f72657175657374222c22617267756d656e7473223a227b5c2275726c5c223a5c2268747470733a2f2f612e636f6d5c227d227d`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "unknown tool filtered out",
			content:   `先执行 unknown_tool({"x":1})，再执行 http_request({"url":"https://x.com"})`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "no calls",
			content:   `我正在分析这个漏洞，请稍候`,
			wantCount: 0,
		},
		{
			name:      "invalid json",
			content:   `http_request({not json})`,
			wantCount: 0,
		},
		{
			name:      "empty content",
			content:   ``,
			wantCount: 0,
		},
		{
			name:      "mixed text and call",
			content:   `先访问 http_request({"url":"https://test.com"}) 看看有没有响应`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "function name case insensitive match",
			content:   `HTTP_REQUEST({"url":"https://x.com"})`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "deeply nested object in args",
			content:   `http_request({"url":"https://a.com","body":"{\"a\":{\"b\":{\"c\":1}}}","headers":"X-Foo: bar"})`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
		{
			name:      "string contains closing brace",
			content:   `http_request({"url":"https://a.com","note":"hello}world"})`,
			wantCount: 1,
			wantNames: []string{"http_request"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseContentToolCalls(tt.content, known)
			if len(got) != tt.wantCount {
				t.Errorf("parseContentToolCalls count=%d, want %d", len(got), tt.wantCount)
				for _, c := range got {
					t.Logf("  got: %s(%s)", c.Function.Name, c.Function.Arguments)
				}
				return
			}
			for i, wantName := range tt.wantNames {
				if i >= len(got) {
					t.Errorf("want name[%d]=%s but no call at index", i, wantName)
					continue
				}
				if got[i].Function.Name != wantName {
					t.Errorf("call[%d] name=%s, want %s", i, got[i].Function.Name, wantName)
				}
				// 验证 Arguments 是合法 JSON
				var argsCheck map[string]any
				if err := json.Unmarshal([]byte(got[i].Function.Arguments), &argsCheck); err != nil {
					t.Errorf("call[%d] arguments not valid JSON: %s", i, got[i].Function.Arguments)
				}
				// 验证 ID 非空、Type 为 function
				if got[i].ID == "" {
					t.Errorf("call[%d] ID is empty", i)
				}
				if got[i].Type != "function" {
					t.Errorf("call[%d] Type=%s, want function", i, got[i].Type)
				}
			}
		})
	}
}

// ============================================================================
// base64 编码测试（验证已知测试向量的正确性）
// ============================================================================

func TestBase64Decode(t *testing.T) {
	// 已知向量：{"name":"http_request","arguments":"{\"url\":\"https://a.com\"}"}
	// base64: eyJuYW1lIjoiaHR0cF9yZXF1ZXN0IiwiYXJndW1lbnRzIjoie1widXJsXCI6XCJodHRwczovL2EuY29tXCJ9In0=
	vec := "eyJuYW1lIjoiaHR0cF9yZXF1ZXN0IiwiYXJndW1lbnRzIjoie1widXJsXCI6XCJodHRwczovL2EuY29tXCJ9In0="
	got, err := decodeBase64Std(vec)
	if err != nil {
		t.Fatalf("decodeBase64Std failed: %v", err)
	}
	want := `{"name":"http_request","arguments":"{\"url\":\"https://a.com\"}"}`
	if string(got) != want {
		t.Errorf("decodeBase64Std(%q) = %q, want %q", vec, string(got), want)
	}
}

// ============================================================================
// 括号配对：边界条件测试
// ============================================================================

func TestExtractBraceContent_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		startIdx int
		want     string
		wantOk   bool
	}{
		{"unicode in string", `{"emoji":"😀"}`, 0, `"emoji":"😀"`, true},
		{"startIdx at end", `{"a":"b"}`, len(`{"a":"b"}`), "", false},
		{"startIdx beyond length", `{"a":"b"}`, 100, "", false},
		{"negative startIdx", `{"a":"b"}`, -1, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := extractBraceContent(tt.input, tt.startIdx)
			if ok != tt.wantOk {
				t.Errorf("extractBraceContent(%q, %d) ok=%v, want %v", tt.input, tt.startIdx, ok, tt.wantOk)
				return
			}
			if ok && got != tt.want {
				t.Errorf("extractBraceContent(%q, %d) = %q, want %q", tt.input, tt.startIdx, got, tt.want)
			}
		})
	}
}
