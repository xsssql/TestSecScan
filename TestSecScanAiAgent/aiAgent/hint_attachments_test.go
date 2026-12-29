package aiAgent

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// 附件相对路径校验：干净的相对路径保留子目录；穿越 / 盘符 / 控制字符一律拒绝
func TestHintAttSafeRel(t *testing.T) {
	for in, want := range map[string]string{
		"a.pdf": "a.pdf", "docs\\a.md": "docs/a.md", "./x/./y.txt": "x/y.txt", " src/main.go ": "src/main.go",
	} {
		got, ok := hintAttSafeRel(in)
		if !ok || got != want {
			t.Errorf("hintAttSafeRel(%q) = %q,%v，应为 %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "..", "../a", "a/../b", "/etc/passwd", "C:/x", "a:b", "a\x00b", "a/"} {
		if got, ok := hintAttSafeRel(bad); ok {
			t.Errorf("hintAttSafeRel(%q) 应拒绝，得到 %q", bad, got)
		}
	}
}

// 写一个最小 docx（zip + document.xml），验证按段落 / 制表符还原文字
func TestHintAttReadDocx(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		`<w:p><w:r><w:t>Hello </w:t></w:r><w:r><w:t>World</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>A1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>B1</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:r><w:t>line<w:tab/>tabbed</w:t></w:r></w:p></w:body></w:document>`))
	_ = zw.Close()
	p := filepath.Join(t.TempDir(), "a.docx")
	_ = os.WriteFile(p, buf.Bytes(), 0o644)

	kind, text := hintAttExtract(p)
	if !strings.Contains(kind, "Word") {
		t.Fatalf("类型应为 Word，实际 %q", kind)
	}
	for _, want := range []string{"Hello World", "A1\tB1", "line\ttabbed"} {
		if !strings.Contains(text, want) {
			t.Errorf("docx 文本缺 %q：%q", want, text)
		}
	}
}

// 写一个最小 xlsx：共享字符串 + 内联字符串 + 数字
func TestHintAttReadXlsx(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("xl/sharedStrings.xml")
	_, _ = w.Write([]byte(`<sst><si><t>admin</t></si><si><r><t>富</t></r><r><t>文本</t></r></si></sst>`))
	w, _ = zw.Create("xl/worksheets/sheet1.xml")
	_, _ = w.Write([]byte(`<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1"><v>42</v></c><c r="D1" t="inlineStr"><is><t>inline</t></is></c></row>` +
		`<row r="2"><c r="A2"><v>7</v></c></row></sheetData></worksheet>`))
	_ = zw.Close()
	p := filepath.Join(t.TempDir(), "a.xlsx")
	_ = os.WriteFile(p, buf.Bytes(), 0o644)

	kind, text := hintAttExtract(p)
	if !strings.Contains(kind, "Excel") {
		t.Fatalf("类型应为 Excel，实际 %q", kind)
	}
	want := "A1: admin\tB1: 富文本\tC1: 42\tD1: inline\nA2: 7"
	if !strings.Contains(text, want) {
		t.Errorf("xlsx 文本不符：\n got=%q\nwant 含 %q", text, want)
	}
}

// 写一个最小 PDF（内容流 flate 压缩），验证西文可读、字距负值还原为空格、换行操作符生效
func TestHintAttReadPdf(t *testing.T) {
	var content bytes.Buffer
	fw, _ := flate.NewWriter(&content, flate.DefaultCompression)
	_, _ = fw.Write([]byte("BT /F1 12 Tf [(Hello) -300 (World) -20 (x)] TJ ET BT (admin:123456) Tj ET"))
	_ = fw.Close()
	body := "BT /F1 12 Tf raw-not-flate ET"
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n1 0 obj\n<< /Length 1 >>\nstream\n")
	pdf.Write(content.Bytes())
	pdf.WriteString("\nendstream\nendobj\n2 0 obj\n<< /Length 1 >>\nstream\n")
	pdf.WriteString(body)
	pdf.WriteString("\nendstream\nendobj\n%%EOF\n")
	p := filepath.Join(t.TempDir(), "a.pdf")
	_ = os.WriteFile(p, pdf.Bytes(), 0o644)

	kind, text := hintAttExtract(p)
	if !strings.Contains(kind, "PDF") || text == "" {
		t.Fatalf("PDF 未提取出文本：kind=%q text=%q", kind, text)
	}
	if !strings.Contains(text, "Hello Worldx") || !strings.Contains(text, "admin:123456") {
		t.Errorf("PDF 文本不符：%q", text)
	}
	// 乱码 / 空内容必须判定为失败，而不是喂给模型
	for name, raw := range map[string][]byte{"empty.pdf": []byte("%PDF-1.4\n"), "garbage.pdf": []byte("%PDF-1.4\nstream\n\x00\x01\x02\x03\xfd\xfe\xff\nendstream\n")} {
		gp := filepath.Join(t.TempDir(), name)
		_ = os.WriteFile(gp, raw, 0o644)
		if _, text := hintAttExtract(gp); text != "" {
			t.Errorf("%s 不应提取出文本：%q", name, text)
		}
	}
}

// 文本 / 代码：UTF-8、UTF-16、GB18030 都能读；含 NUL 字节判为二进制
func TestHintAttReadText(t *testing.T) {
	dir := t.TempDir()
	cases := map[string][]byte{
		"a.go":   []byte("package main\n\nfunc main() {}\n"),
		"b.txt":  {0xFF, 0xFE, 'h', 0, 'i', 0}, // UTF-16LE BOM
		"c.java": {0xD6, 0xD0, 0xCE, 0xC4},     // "中文" 的 GBK
		"d.bin":  []byte("abc\x00def"),
	}
	for name, raw := range cases {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, raw, 0o644)
		kind, text := hintAttExtract(p)
		switch name {
		case "a.go":
			if kind != "文本" || !strings.Contains(text, "package main") {
				t.Errorf("%s: kind=%q text=%q", name, kind, text)
			}
		case "b.txt":
			if !strings.Contains(text, "hi") {
				t.Errorf("UTF-16 未解码：%q", text)
			}
		case "c.java":
			if !strings.Contains(text, "中文") {
				t.Errorf("GBK 未解码：%q", text)
			}
		case "d.bin":
			if text != "" {
				t.Errorf("二进制不应提取出文本：%q", text)
			}
		}
	}
}

// 落盘：保留子目录、拒绝穿越名、限大小；上下文包含路径与内容并受字符预算约束
func TestSaveHintAttachmentsAndContext(t *testing.T) {
	dir := t.TempDir()
	// saveHintAttachments 用 conf.GetDIr() 拼落盘目录；测试结束后把这批落盘文件清掉
	t.Cleanup(func() { _ = os.RemoveAll(conf.GetDIr() + string(os.PathSeparator) + "session_files") })
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	saved, failed, out := saveHintAttachments("sess/../x", []conf.AiHintAttachment{
		{Name: "docs/a.md", Size: 5, Base64: b64("# abc")},
		{Name: "../evil", Base64: b64("x")},
		{Name: "bad", Base64: "!!!not base64!!!"},
		{Name: "big", Base64: base64.StdEncoding.EncodeToString(make([]byte, hintAttMaxFileBytes+1))},
	})
	if len(saved) != 1 || saved[0].Rel != "docs/a.md" {
		t.Fatalf("saved=%+v", saved)
	}
	if len(failed) != 3 {
		t.Fatalf("failed=%v", failed)
	}
	if !strings.Contains(filepath.ToSlash(out), "session_files/sess_.._x/") {
		t.Errorf("落盘目录应在 session_files/<清洗后的 sessionId>/ 下：%s", out)
	}
	raw, err := os.ReadFile(saved[0].Abs)
	if err != nil || string(raw) != "# abc" {
		t.Fatalf("落盘内容不符：%q err=%v", raw, err)
	}
	_ = dir

	ctx := BuildHintAttachmentContext(saved, failed, out)
	for _, want := range []string{"共 1 个", "docs/a.md", "# abc", "未收到：../evil", "未收到：bad", "未收到：big"} {
		if !strings.Contains(ctx, want) {
			t.Errorf("上下文缺 %q：\n%s", want, ctx)
		}
	}

	// 字符预算：单文件超过上限被截断并标注
	long := filepath.Join(t.TempDir(), "long.txt")
	_ = os.WriteFile(long, []byte(strings.Repeat("字", hintAttPerFileChars+500)), 0o644)
	ctx = BuildHintAttachmentContext([]HintAttachmentFile{{Rel: "long.txt", Abs: long, Size: 1}}, nil, "")
	if !strings.Contains(ctx, "仅附前") || !strings.Contains(ctx, strings.Repeat("字", hintAttPerFileChars)) || strings.Contains(ctx, strings.Repeat("字", hintAttPerFileChars+1)) {
		t.Errorf("超长文件应截断到 %d 字符", hintAttPerFileChars)
	}
}
