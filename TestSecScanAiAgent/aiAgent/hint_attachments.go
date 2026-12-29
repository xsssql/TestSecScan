package aiAgent

// ============================================================================
// 用户提示的附件（2026-12-27 新增）
// ============================================================================
// GUI「历史任务」聊天框里用户可以选择文件或目录随引导提示一起发（docx / xlsx / pdf / txt / 代码文件等）。
// GUI、控制器、AiAgent 可能部署在不同机器，所以文件由 GUI 读取后以 base64 随 sendUserHint 传输，
// 控制器只转发不落盘；本文件在 AiAgent 侧负责：
//   1. 把附件存到本机会话目录 AiConfig/session_files/<sessionId>/<批次>/（目录选择时保留子目录结构）；
//   2. 提取文本——txt / 代码直接读（UTF-8，回退 GB18030）；docx / xlsx 是 zip + XML，用标准库解析；
//      PDF 做简化提取（不依赖 cgo / 第三方库），提取不出时如实说明；
//   3. 拼成一段上下文，追加到用户提示后面注入模型（模型的 file_read 只能读审计包沙盒，读不到这个目录，
//      所以内容必须在这里直接给全）。

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	conf "github.com/AiAgent/confType"
)

const (
	hintAttMaxCount       = 300       // 单次提示最多附件数
	hintAttMaxFileBytes   = 32 << 20  // 单个附件上限
	hintAttMaxTotalBytes  = 128 << 20 // 单次提示附件总上限
	hintAttPerFileChars   = 150000    // 单个文件注入模型的字符上限
	hintAttTotalChars     = 600000    // 单次提示所有附件注入模型的字符总上限
	hintAttTextReadBytes  = 8 << 20   // 文本类文件最多读取这么多字节
	hintAttZipEntryBytes  = 64 << 20  // docx/xlsx 里单个 XML 解压后的读取上限
	hintAttPdfReadBytes   = 64 << 20  // PDF 最多读取这么多字节
	hintAttPdfStreamBytes = 32 << 20  // PDF 单个内容流解压后的读取上限
)

// hintAttFile 一个已落盘的附件
type hintAttFile struct {
	Rel  string // 相对路径（用户看到的名字）
	Abs  string // AiAgent 本机绝对路径
	Size int64
}

var hintAttSessionRe = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// hintAttSafeRel 校验并规范化附件的相对路径：只接受干净的相对路径，拒绝 `..`、盘符、控制字符等
// （附件名来自 GUI，落到本机磁盘前必须收敛，防止路径穿越）
func hintAttSafeRel(name string) (string, bool) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") {
		return "", false
	}
	parts := strings.Split(name, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." {
			continue
		}
		if p == ".." || strings.ContainsAny(p, `:<>"|?*`) || strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 }) {
			return "", false
		}
		out = append(out, p)
	}
	rel := strings.Join(out, "/")
	if rel == "" || len(rel) > 240 {
		return "", false
	}
	return rel, true
}

// saveHintAttachments 把附件落到会话目录。返回落盘成功的文件、失败清单（名字 + 原因）与批次目录
func saveHintAttachments(sessionId string, atts []conf.AiHintAttachment) (saved []hintAttFile, failed []string, dir string) {
	sid := strings.TrimSpace(sessionId)
	if sid == "" {
		sid = "unknown"
	}
	sid = hintAttSessionRe.ReplaceAllString(sid, "_")
	if len(sid) > 64 {
		sid = sid[:64]
	}
	dir = conf.GetDIr() + "session_files" + string(os.PathSeparator) + sid + string(os.PathSeparator) +
		filepathtimestamp() + string(os.PathSeparator)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, []string{"全部附件：创建会话目录失败：" + err.Error()}, dir
	}
	if len(atts) > hintAttMaxCount {
		atts = atts[:hintAttMaxCount]
		failed = append(failed, fmt.Sprintf("其余附件：单次最多 %d 个，已忽略多余部分", hintAttMaxCount))
	}
	var total int64
	for _, a := range atts {
		rel, ok := hintAttSafeRel(a.Name)
		if !ok {
			failed = append(failed, a.Name+"：文件名非法")
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(a.Base64)
		if err != nil {
			failed = append(failed, rel+"：内容解码失败")
			continue
		}
		if len(raw) > hintAttMaxFileBytes {
			failed = append(failed, fmt.Sprintf("%s：超过单个附件上限 %d MB", rel, hintAttMaxFileBytes>>20))
			continue
		}
		if total+int64(len(raw)) > hintAttMaxTotalBytes {
			failed = append(failed, fmt.Sprintf("%s：本次附件总大小超过 %d MB上限", rel, hintAttMaxTotalBytes>>20))
			continue
		}
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			failed = append(failed, rel+"：创建目录失败")
			continue
		}
		if err := os.WriteFile(abs, raw, 0o644); err != nil {
			failed = append(failed, rel+"：写入失败")
			continue
		}
		total += int64(len(raw))
		saved = append(saved, hintAttFile{Rel: rel, Abs: abs, Size: int64(len(raw))})
	}
	return saved, failed, dir
}

func filepathtimestamp() string {
	return strings.ReplaceAll(strings.ReplaceAll(nowFuncFormat("2006-01-02 15:04:05.000"), ":", ""), " ", "_")
}

// nowFuncFormat 以当前时间格式化（独立成函数便于测试替换）
var nowFuncFormat = func(layout string) string { return time.Now().Format(layout) }

// buildHintAttachmentContext 把已落盘附件的文本拼成注入模型的上下文段
func buildHintAttachmentContext(saved []hintAttFile, failed []string, dir string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n\n===== 用户随本条提示提供的文件（共 %d 个）=====\n", len(saved))
	if dir != "" {
		b.WriteString("已保存到 AiAgent 所在机器：" + dir + "\n")
	}
	budget := hintAttTotalChars
	for i, f := range saved {
		kind, text := hintAttExtract(f.Abs)
		fmt.Fprintf(&b, "\n【%d】%s（%s，%s）\n路径：%s\n", i+1, f.Rel, kind, humanSize(f.Size), f.Abs)
		if text == "" {
			continue
		}
		if budget <= 0 {
			b.WriteString("（本次附件内容总量已超过注入上限，该文件内容未附上；请用户缩小范围后重新提供）\n")
			continue
		}
		cut := hintAttPerFileChars
		if cut > budget {
			cut = budget
		}
		runes := []rune(text)
		if len(runes) > cut {
			budget -= cut
			fmt.Fprintf(&b, "--- 文本内容（过长，仅附前 %d 个字符，共 %d 个）---\n%s\n--- 结束 ---\n", cut, len(runes), string(runes[:cut]))
		} else {
			budget -= len(runes)
			fmt.Fprintf(&b, "--- 文本内容 ---\n%s\n--- 结束 ---\n", text)
		}
	}
	for _, f := range failed {
		b.WriteString("（未收到：" + f + "）\n")
	}
	return b.String()
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// hintAttExtract 按类型提取文本，返回（类型说明, 文本）。二进制 / 提取失败返回空文本
func hintAttExtract(path string) (string, string) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch ext {
	case "docx":
		if text, ok := hintAttReadDocx(path); ok {
			return "Word 文档", text
		}
		return "Word 文档（不是有效的 docx，未能提取内容）", ""
	case "xlsx", "xlsm":
		if text, ok := hintAttReadXlsx(path); ok {
			return "Excel 表格", text
		}
		return "Excel 表格（不是有效的 xlsx，未能提取内容）", ""
	case "pdf":
		if text, ok := hintAttReadPdf(path); ok {
			return "PDF（简化文本提取，排版/表格顺序可能不准）", text
		}
		return "PDF（未能提取出文本：可能是扫描件、加密或使用了嵌入式字体编码；请用户提供 txt / Word 版本）", ""
	}
	switch ext {
	case "doc", "xls", "ppt", "zip", "rar", "7z", "gz", "tar", "exe", "dll", "so", "dylib", "bin", "class", "jar",
		"png", "jpg", "jpeg", "gif", "bmp", "webp", "ico", "woff", "woff2", "ttf", "otf", "mp3", "mp4", "avi", "mov":
		return "二进制文件（不支持提取内容）", ""
	}
	text, ok := hintAttReadText(path)
	if !ok {
		return "二进制文件（不支持提取内容）", ""
	}
	return "文本", text
}

// hintAttReadText 读文本 / 代码文件：UTF-8 优先，回退 GB18030
func hintAttReadText(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	head := make([]byte, 8192)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", false
	}
	raw, err := io.ReadAll(io.LimitReader(f, hintAttTextReadBytes))
	if err != nil {
		return "", false
	}
	if utf8.Valid(raw) {
		return string(raw), true
	}
	// UTF-16 BOM（高字节为 NUL，必须排在二进制判定之前）
	if len(raw) > 2 && ((raw[0] == 0xFF && raw[1] == 0xFE) || (raw[0] == 0xFE && raw[1] == 0xFF)) {
		le := raw[0] == 0xFF
		body := raw[2:]
		if len(body)%2 == 1 {
			body = body[:len(body)-1]
		}
		u := make([]uint16, len(body)/2)
		for i := range u {
			if le {
				u[i] = uint16(body[2*i]) | uint16(body[2*i+1])<<8
			} else {
				u[i] = uint16(body[2*i])<<8 | uint16(body[2*i+1])
			}
		}
		return string(utf16.Decode(u)), true
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return "", false
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(raw)
	if err == nil && utf8.Valid(decoded) {
		return string(decoded), true
	}
	return "", false
}

// hintAttReadDocx docx = zip + XML：取 word/document.xml，按段落还原文字
func hintAttReadDocx(path string) (string, bool) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", false
	}
	defer zr.Close()
	var rc io.ReadCloser
	for _, zf := range zr.File {
		if zf.Name == "word/document.xml" {
			rc, err = zf.Open()
			break
		}
	}
	if rc == nil || err != nil {
		return "", false
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, hintAttZipEntryBytes))
	if err != nil {
		return "", false
	}
	var b strings.Builder
	dec := xml.NewDecoder(bytes.NewReader(raw))
	inText, inCell := false, false
	var text []byte
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t", "delText", "instrText":
				inText = true
				text = text[:0]
			case "tab":
				if inText {
					text = append(text, '\t')
				} else {
					b.WriteByte('\t')
				}
			case "br", "cr":
				if inText {
					text = append(text, '\n')
				} else {
					b.WriteByte('\n')
				}
			case "tc":
				inCell = true
			}
		case xml.CharData:
			if inText {
				text = append(text, t...)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t", "delText", "instrText":
				b.Write(text)
				inText = false
			case "tc": // 表格单元格 → 制表符
				hintAttTrimLineTail(&b)
				b.WriteByte('\t')
				inCell = false
			case "tr": // 表格行 → 换行
				hintAttTrimLineTail(&b)
				b.WriteByte('\n')
			case "p": // 段落 → 换行（单元格内的段落结束不换行，由单元格 / 行收尾）
				if !inCell {
					b.WriteByte('\n')
				}
			}
		}
	}
	out := strings.TrimRight(hintAttTidy(b.String()), "\n")
	return out, out != ""
}

// hintAttTrimLineTail 去掉当前行末尾的空白（制表符 / 换行），避免表格行尾留下 "\t\n"
func hintAttTrimLineTail(b *strings.Builder) {
	s := strings.TrimRight(b.String(), " \t\n")
	b.Reset()
	b.WriteString(s)
}

// hintAttReadXlsx xlsx = zip + XML：共享字符串 + 各工作表的单元格，按「行内以制表符分隔」还原
func hintAttReadXlsx(path string) (string, bool) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", false
	}
	defer zr.Close()
	shared := []string{}
	var sheets []string
	for _, zf := range zr.File {
		switch {
		case zf.Name == "xl/sharedStrings.xml":
			raw, err := hintAttZipEntry(zf)
			if err != nil {
				continue
			}
			shared = hintAttXlsxStrings(raw, "si")
		case strings.HasPrefix(zf.Name, "xl/worksheets/sheet") && strings.HasSuffix(zf.Name, ".xml"):
			sheets = append(sheets, zf.Name)
		}
	}
	if len(sheets) == 0 {
		return "", false
	}
	var b strings.Builder
	for _, name := range sheets {
		for _, zf := range zr.File {
			if zf.Name != name {
				continue
			}
			raw, err := hintAttZipEntry(zf)
			if err != nil {
				continue
			}
			fmt.Fprintf(&b, "### 工作表 %s\n", strings.TrimSuffix(strings.TrimPrefix(name, "xl/worksheets/"), ".xml"))
			hintAttXlsxSheet(raw, shared, &b)
		}
	}
	out := strings.TrimRight(b.String(), "\n")
	return out, out != ""
}

func hintAttZipEntry(zf *zip.File) ([]byte, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, hintAttZipEntryBytes))
}

// hintAttXlsxStrings 收集 root 元素下每个条目里全部 t 文本（富文本会被拆成多个 r/t）
func hintAttXlsxStrings(raw []byte, item string) []string {
	var out []string
	dec := xml.NewDecoder(bytes.NewReader(raw))
	cur := ""
	inItem, inT := false, false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == item {
				inItem, cur = true, ""
			} else if inItem && t.Name.Local == "t" {
				inT = true
			}
		case xml.CharData:
			if inT {
				cur += string(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case item:
				out = append(out, cur)
				inItem = false
			}
		}
	}
	return out
}

// hintAttXlsxSheet 解析一个工作表：每行一行，单元格以制表符分隔
func hintAttXlsxSheet(raw []byte, shared []string, b *strings.Builder) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	inV, inIsText := false, false
	var cellType, col, vText, isText string
	var line []string
	flushCell := func() {
		val := strings.TrimSpace(vText)
		if cellType == "s" {
			var idx int
			if _, err := fmt.Sscanf(strings.TrimSpace(val), "%d", &idx); err == nil && idx >= 0 && idx < len(shared) {
				val = strings.ReplaceAll(shared[idx], "\n", " ")
			}
		} else if cellType == "inlineStr" {
			val = strings.ReplaceAll(isText, "\n", " ")
		}
		if val != "" {
			line = append(line, col+": "+val)
		}
		col, cellType, vText, isText = "", "", "", ""
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				line = line[:0]
			case "c":
				col, cellType = "", ""
				for _, a := range t.Attr {
					if a.Name.Local == "r" {
						col = a.Value
					} else if a.Name.Local == "t" {
						cellType = a.Value
					}
				}
			case "v":
				inV = true
			case "t":
				inIsText = true
			}
		case xml.CharData:
			s := string(t)
			if inV {
				vText += s
			} else if inIsText {
				isText += s
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
			case "t":
				inIsText = false
			case "c":
				flushCell()
			case "row":
				if len(line) > 0 {
					b.WriteString(strings.Join(line, "\t") + "\n")
				}
			}
		}
	}
}

// hintAttReadPdf PDF 简化文本提取（纯标准库）：解压各内容流，取 Tj / TJ / ' / " 操作符里的字符串。
// 局限：依赖字体的字符编码——西文简单字体基本可读；CJK 嵌入字体（双字节 CID）取出来是乱码，
// 这种情况检测到可读字符比例过低时判定为"提取失败"，由上层如实告知，而不是把乱码喂给模型。
func hintAttReadPdf(path string) (string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > hintAttPdfReadBytes {
		return "", false
	}
	var all strings.Builder
	data := raw
	for len(data) > 0 {
		i := bytes.Index(data, []byte("stream"))
		if i < 0 || i+6+len("\r\n") > len(data) {
			break
		}
		body := data[i+6:]
		if bytes.HasPrefix(body, []byte("\r\n")) {
			body = body[2:]
		} else if bytes.HasPrefix(body, []byte("\n")) {
			body = body[1:]
		} else {
			data = data[i+6:]
			continue
		}
		j := bytes.Index(body, []byte("endstream"))
		if j < 0 {
			break
		}
		seg := bytes.TrimRight(body[:j], "\r\n")
		data = body[j:]
		out, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(seg)), hintAttPdfStreamBytes))
		if err != nil || !bytes.Contains(out, []byte("BT")) {
			continue
		}
		all.Write(hintAttPdfOperators(out))
		all.WriteByte('\n')
	}
	text := hintAttTidy(all.String())
	if text == "" || !hintAttReadable(text) {
		return "", false
	}
	return text, true
}

// hintAttPdfOperators 解析内容流操作符，返回其中的文字。
// TJ 数组里相邻字符串之间的负数是字距调整：小于 -200 视为词间空格（否则整行单词会粘在一起）
func hintAttPdfOperators(src []byte) []byte {
	var out bytes.Buffer
	pendingSpace := false
	emit := func(text string) {
		if text == "" {
			return
		}
		if pendingSpace && out.Len() > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(text)
		pendingSpace = false
	}
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == '(':
			text, next := hintAttPdfString(src, i)
			i = next
			emit(text)
		case c == '<' && i+1 < len(src) && src[i+1] != '<':
			j := bytes.IndexByte(src[i:], '>')
			if j < 0 {
				return out.Bytes()
			}
			i += j + 1
		case c == '%':
			j := bytes.IndexByte(src[i:], '\n')
			if j < 0 {
				return out.Bytes()
			}
			i += j + 1
		case c == '-' || c == '+' || (c >= '0' && c <= '9') || c == '.':
			j := i
			for j < len(src) && (src[j] == '-' || src[j] == '+' || src[j] == '.' || (src[j] >= '0' && src[j] <= '9')) {
				j++
			}
			var v float64
			if _, err := fmt.Sscanf(string(src[i:j]), "%g", &v); err == nil && v < -200 {
				pendingSpace = true
			}
			i = j
		default:
			if isPdfNewlineOp(src, i) {
				out.WriteByte('\n')
				pendingSpace = false
			}
			i++
		}
	}
	return out.Bytes()
}

// isPdfNewlineOp 当前位置是否是换行类操作符（ET / Td / TD / Tm / T* / ' ）
func isPdfNewlineOp(src []byte, i int) bool {
	rest := src[i:]
	for _, op := range []string{"ET", "Td", "TD", "Tm", "T*", "'"} {
		if bytes.HasPrefix(rest, []byte(op)) {
			if op == "T*" || op == "'" {
				return true
			}
			// 操作符后面必须是非字母（避免 Td 误匹配 Tdxx），且前面不是字母
			if len(rest) == len(op) || !isPdfWordByte(rest[len(op)]) {
				return i == 0 || !isPdfWordByte(src[i-1])
			}
		}
	}
	return false
}

func isPdfWordByte(b byte) bool {
	return b == '#' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// hintAttPdfString 解析 PDF 字面串（支持嵌套括号与转义），返回（西文字符串的近似文本, 下一个下标）
func hintAttPdfString(src []byte, i int) (string, int) {
	depth, j := 1, i+1
	var raw []byte
	for j < len(src) {
		c := src[j]
		if c == '\\' && j+1 < len(src) {
			j++
			switch src[j] {
			case 'n':
				raw = append(raw, '\n')
			case 'r':
				raw = append(raw, '\r')
			case 't':
				raw = append(raw, '\t')
			case 'b', 'f':
			case '\n':
			case '\r':
				if j+1 < len(src) && src[j+1] == '\n' {
					j++
				}
			default:
				if src[j] >= '0' && src[j] <= '7' {
					v := int(src[j] - '0')
					for k := 0; k < 2 && j+1 < len(src) && src[j+1] >= '0' && src[j+1] <= '7'; k++ {
						j++
						v = v*8 + int(src[j]-'0')
					}
					raw = append(raw, byte(v))
				} else {
					raw = append(raw, src[j])
				}
			}
			j++
			continue
		}
		if c == '(' {
			depth++
		} else if c == ')' {
			depth--
			if depth == 0 {
				return hintAttPdfLigatures(string(raw)), j + 1
			}
		}
		raw = append(raw, c)
		j++
	}
	return hintAttPdfLigatures(string(raw)), j
}

// hintAttPdfLigatures 还原 WinAnsi 编码里的常见连字
func hintAttPdfLigatures(s string) string {
	r := strings.NewReplacer("\u00e0", "ff", "\u00e1", "fi", "\u00e2", "fl", "\u00e3", "ffi", "\u00e4", "ffl")
	return r.Replace(s)
}

// hintAttReadable 可读字符占比（排除空白）过低 → 判定为乱码
func hintAttReadable(s string) bool {
	printable, total := 0, 0
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		total++
		if (r >= 0x20 && r != utf8.RuneError && r != 0xFFFD) || (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3000 && r <= 0x30FF) {
			printable++
		}
	}
	return total > 0 && float64(printable)/float64(total) >= 0.85
}

// hintAttTidy 归一化空白：去掉控制字符、压缩 3 个以上连续空行
func hintAttTidy(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r >= 0x20 {
			return r
		}
		return -1
	}, s)
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return s
}

// ── 供 aiFun 分发层使用的导出薄封装（两个包分离，内部函数名不导出）────────────

// HintAttachmentFile 已落盘的附件（aiFun 层只读）
type HintAttachmentFile = hintAttFile

// SaveHintAttachments 见 saveHintAttachments
func SaveHintAttachments(sessionId string, atts []conf.AiHintAttachment) ([]HintAttachmentFile, []string, string) {
	return saveHintAttachments(sessionId, atts)
}

// BuildHintAttachmentContext 见 buildHintAttachmentContext
func BuildHintAttachmentContext(saved []HintAttachmentFile, failed []string, dir string) string {
	return buildHintAttachmentContext(saved, failed, dir)
}
