package wasmrt

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/AiAgent/aiAgent/codeaudit/wasmassets"
)

// newTestRuntime 从内置资源建运行时（验证 go:embed 资源可用）
func newTestRuntime(t *testing.T) *Runtime {
	t.Helper()
	wasm, src, err := wasmassets.LoadWasm("")
	if err != nil {
		t.Fatalf("加载 wasm 失败: %v", err)
	}
	if len(wasm) == 0 {
		t.Fatal("wasm 为空")
	}
	t.Logf("wasm 来源=%s 大小=%d 资源版本=%s", src, len(wasm), wasmassets.Version())
	r, err := New(context.Background(), wasm, 2)
	if err != nil {
		t.Fatalf("创建运行时失败: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func hasKind(tr *Tree, kind string) bool {
	for i := range tr.Nodes {
		if tr.Nodes[i].Kind == kind {
			return true
		}
	}
	return false
}

// TestParseAllLanguages 逐语言解析真实代码并断言关键节点 kind 出现
func TestParseAllLanguages(t *testing.T) {
	r := newTestRuntime(t)
	t.Logf("运行时 ABI=%d 语言数=%d 语言=%v", r.RuntimeABI(), r.LangCount(), r.LangNames())

	cases := []struct {
		lang   string
		src    string
		expect []string
	}{
		{"php", "<?php\n$a = $_GET['x'];\nsystem($a);\n", []string{"assignment_expression", "function_call_expression", "variable_name"}},
		{"python", "import os\ncmd = request.args.get('c')\nos.system(cmd)\n", []string{"assignment", "call", "attribute"}},
		{"java", "class A { void f() { String s = req.getParameter(\"x\"); Runtime.getRuntime().exec(s); } }", []string{"class_declaration", "method_invocation"}},
		{"javascript", "const cp = require('child_process');\ncp.exec(req.query.c);\n", []string{"lexical_declaration", "call_expression", "member_expression"}},
		{"typescript", "function f(c: string) { exec(c); }", []string{"function_declaration", "call_expression"}},
		{"tsx", "const el = <div>{x}</div>;", []string{"lexical_declaration"}},
		{"go", "package m\nfunc f(c *gin.Context) { cmd := c.Query(\"c\"); exec.Command(cmd) }\n", []string{"function_declaration", "call_expression", "short_var_declaration"}},
		{"c", "int main(int argc,char**argv){ char b[64]; strcpy(b, argv[1]); system(b); }", []string{"function_definition", "call_expression"}},
		{"cpp", "void f(char* p) { system(p); }", []string{"function_definition", "call_expression"}},
		{"csharp", "class A { void F() { var q = Request.QueryString[\"id\"]; Process.Start(q); } }", []string{"method_declaration", "invocation_expression"}},
		{"ruby", "cmd = params[:c]\nsystem(cmd)\n", []string{"assignment", "call"}},
	}
	for _, c := range cases {
		c := c
		t.Run(c.lang, func(t *testing.T) {
			id, ok := r.LangID(c.lang)
			if !ok {
				t.Fatalf("语言 %s 不在 wasm 语言表中", c.lang)
			}
			tr, err := r.Parse(id, []byte(c.src))
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if len(tr.Nodes) == 0 {
				t.Fatal("无 AST 节点")
			}
			if tr.Nodes[tr.Root].Kind == "" {
				t.Fatal("根节点 kind 为空")
			}
			for _, k := range c.expect {
				if !hasKind(tr, k) {
					var got []string
					for i := range tr.Nodes {
						if i > 40 {
							break
						}
						got = append(got, tr.Nodes[i].Kind+"#"+tr.Nodes[i].Field)
					}
					t.Fatalf("未找到节点 kind=%s；实际前 40 个: %v", k, got)
				}
			}
			// 字段名必须被解析出来（数据流分析依赖它）
			fieldSeen := false
			for i := range tr.Nodes {
				if tr.Nodes[i].Field != "" {
					fieldSeen = true
					break
				}
			}
			if !fieldSeen {
				t.Error("未解析出任何字段名（field），数据流分析会退化")
			}
			// 子节点索引应可遍历
			if len(tr.Children) != len(tr.Nodes) {
				t.Fatalf("Children 维度不一致: %d vs %d", len(tr.Children), len(tr.Nodes))
			}
		})
	}
}

// TestParseConcurrent 实例池并发安全（shim 内部有全局缓冲，必须每实例独占）
func TestParseConcurrent(t *testing.T) {
	r := newTestRuntime(t)
	id, _ := r.LangID("php")
	src := []byte("<?php\n$a = $_GET['x'];\nsystem($a);\n")
	done := make(chan error, 16)
	for i := 0; i < 16; i++ {
		go func() {
			tr, err := r.Parse(id, src)
			if err == nil && len(tr.Nodes) == 0 {
				err = errNoNodes
			}
			done <- err
		}()
	}
	for i := 0; i < 16; i++ {
		if err := <-done; err != nil {
			t.Fatalf("并发解析失败: %v", err)
		}
	}
}

var errNoNodes = os.ErrInvalid

// TestEnsureExtractedIdempotent 释放幂等 / 损坏重写 / 版本目录
func TestEnsureExtractedIdempotent(t *testing.T) {
	base := t.TempDir()
	e1, err := wasmassets.EnsureExtracted(base)
	if err != nil {
		t.Fatalf("首次释放失败: %v", err)
	}
	if e1.CacheHit {
		t.Error("首次释放不应命中缓存")
	}
	if fi, err := os.Stat(e1.WasmPath); err != nil || fi.Size() == 0 {
		t.Fatalf("释放文件不可用: %v", err)
	}
	// 二次：应命中缓存
	e2, err := wasmassets.EnsureExtracted(base)
	if err != nil {
		t.Fatalf("二次释放失败: %v", err)
	}
	if !e2.CacheHit {
		t.Error("二次释放应命中缓存")
	}
	// 损坏：截断文件后应被重写
	if err := os.WriteFile(e1.WasmPath, []byte("corrupted"), 0o644); err != nil {
		t.Fatal(err)
	}
	e3, err := wasmassets.EnsureExtracted(base)
	if err != nil {
		t.Fatalf("损坏后释放失败: %v", err)
	}
	if e3.CacheHit {
		t.Error("损坏文件不应命中缓存")
	}
	fi, err := os.Stat(e3.WasmPath)
	if err != nil || fi.Size() < 1024 {
		t.Fatalf("重写后文件仍异常: %v size=%v", err, fi)
	}
	if filepath.Base(filepath.Dir(e3.WasmPath)) != e3.Version {
		t.Errorf("释放目录应包含版本号: %s vs %s", e3.WasmPath, e3.Version)
	}
}

// TestManifestConsistent 清单与内置字节一致（防止"改了脚本忘了重编"）
func TestManifestConsistent(t *testing.T) {
	m, err := wasmassets.Manifest()
	if err != nil {
		t.Fatalf("读取清单失败: %v", err)
	}
	if len(m.Languages) < 10 {
		t.Errorf("语言数偏少: %d", len(m.Languages))
	}
	if m.AssetVersion != wasmassets.Version() {
		t.Errorf("清单版本(%s)与 version() 不一致", m.AssetVersion)
	}
}
