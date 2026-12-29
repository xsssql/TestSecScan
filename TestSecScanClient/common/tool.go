package common

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	T "github.com/xsssql/tools/tools"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/transform"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	resolver = &net.Resolver{}

	dnsCache = make(map[string]string)
	mu       sync.RWMutex
)

const (
	_  = 1 << (10 * iota) // 忽略第一个 1
	KB                    // 1024
	MB                    // 1024 * 1024
	GB                    // 1024 * 1024 * 1024
	TB                    // 1024 * 1024 * 1024 * 1024
)

// GetUrlAdd 从url地址里面获取域名后面的Url地址
func GetUrlAdd(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}

	if u.RawQuery != "" {
		return u.Path + "?" + u.RawQuery
	}

	return u.Path
}

// GetDomain 获取规范化的根路径地址 (例如: http://example.com:8080)
//
// 2026-10-22 加固：只接受以下两种输入形态：
//   - 带 scheme 的绝对 URL（http/https/ws/wss）；
//   - `host[:port][/path][?query]`（自动补 http://）。
//
// 相对路径、查询/片段、以及裸的协议词（"http"/"https"）一律返回空串。
// 旧实现对 `"http"` 会补成 `"http://http"`（Host 被当成 `http`），导致 flow.Domain
// 变成 `http://http`、扫描基址与健康探测目标全部指向不存在的主机，任务反复被挂起
// （节点日志表现为 `域名[http]`）。
// NormalizeWSScheme 把 ws:// / wss:// 前缀归一成 http:// / https://。
//
// WebSocket 升级握手在 HTTP 语义上就是一个普通请求（101 是它的响应）：被动流量的 Domain、
// 扫描基址、重放目标一律用 http/https（与 Burp 一致）。扫描节点的 POC 引擎只发 HTTP 请求，
// 目标是 ws:// 时基址会被拼成 http://ws://host、整包扫描失败（2026-12-27）。
// 只认前缀、大小写不敏感；其它输入原样返回。
func NormalizeWSScheme(raw string) string {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "wss://"):
		return "https://" + trimmed[len("wss://"):]
	case strings.HasPrefix(lower, "ws://"):
		return "http://" + trimmed[len("ws://"):]
	}
	return raw
}

func GetDomain(raw string) string {
	raw = NormalizeWSScheme(strings.TrimSpace(raw))
	if raw == "" {
		return ""
	}

	candidate := raw
	switch {
	case strings.HasPrefix(candidate, "//"):
		// 协议相对 URL（//host/path）：补 http 后按绝对 URL 解析。
		candidate = "http:" + candidate
	case !strings.Contains(candidate, "://"):
		// 相对路径 / 查询 / 片段不是可扫描目标，不能当成 host。
		if strings.HasPrefix(candidate, "/") || strings.HasPrefix(candidate, "?") || strings.HasPrefix(candidate, "#") {
			return ""
		}
		// 裸协议词（"http"/"https"）不是主机名。
		if isProtocolKeywordHost(candidate) {
			return ""
		}
		candidate = "http://" + candidate
	}

	u, err := url.Parse(candidate)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return ""
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "ws", "wss":
	default:
		// ftp/data/file 等不是扫描目标；旧实现会把它们拼成 http://ftp://… 的垃圾。
		return ""
	}
	if isProtocolKeywordHost(u.Hostname()) {
		return ""
	}

	// 返回标准根地址（抹去用户名、密码与路径）。
	return scheme + "://" + u.Host
}

// isProtocolKeywordHost 主机名恰好是协议关键字 —— URL 归一函数把裸值 `http`
// 当成主机时的典型畸形（会生成 http://http）。
func isProtocolKeywordHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "http", "https", "ws", "wss", "ftp", "file":
		return true
	}
	return false
}

// fallbackGetDomain 已删除（2026-10-22）：旧兜底会把解剖失败的输入强行拼成
// `http://…`，正是 `http` → `http://http` 畸形域名的来源之一。现在解析失败
// 一律返回空串，由调用方跳过该流量包。

func ResolveIP(raw string) ([]string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}

	host := u.Hostname() // 自动去掉端口

	ips, err := net.LookupIP(host)
	if err != nil {
		return nil, err
	}

	var result []string
	for _, ip := range ips {
		result = append(result, ip.String())
	}
	return result, nil
}

func GetOneIP(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}

	host := u.Hostname()
	if host == "" {
		return ""
	}

	// 如果是 IP
	if net.ParseIP(host) != nil {
		return host
	}

	// ===== 读缓存 =====
	mu.RLock()
	if ip, ok := dnsCache[host]; ok {
		mu.RUnlock()
		return ip
	}
	mu.RUnlock()

	// ===== DNS 查询 =====
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ips, err := resolver.LookupHost(ctx, host)
	if err != nil || len(ips) == 0 {
		return ""
	}

	ip := ips[0]

	// ===== 写缓存 =====
	mu.Lock()
	dnsCache[host] = ip
	mu.Unlock()

	return ip
}

/**
 * 将任意编码内容转换为 UTF-8
 * @param body 原始响应体
 * @param contentType 响应头 Content-Type
 */
func DecodeToUTF8(body []byte, contentType string) ([]byte, error) {
	// 自动检测编码（优先 header，其次 meta）
	e, _, _ := charset.DetermineEncoding(body, contentType)

	reader := transform.NewReader(bytes.NewReader(body), e.NewDecoder())
	return io.ReadAll(reader)
}

var titleRegex = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

/**
 * 从 UTF-8 HTML 中提取 title
 */
func ExtractTitle(html []byte) string {
	/*	if len(html) > 64*1024 {
		html = html[:64*1024]
	}*/

	if strings.Index(string(html), "<title") != -1 {
		conf.LogDebug(conf.LogOption{LangKey: "scan.tool-01"}, "")
	}

	matches := titleRegex.FindSubmatch(html)
	if len(matches) < 2 {
		return ""
	}

	title := strings.TrimSpace(string(matches[1]))
	conf.LogDebug(conf.LogOption{LangKey: "scan.tool-02"}, "", title)
	return title
}

func SplitHTTPPacket(packet []byte) (header []byte, body []byte) {
	// 定义标准分隔符
	const stdSep = "\r\n\r\n"
	const fallbackSep = "\n\n"

	//  只有在标准分隔符完全不存在时，才尝试兼容分隔符
	if idx := bytes.Index(packet, []byte(fallbackSep)); idx != -1 {
		// 注意：有些异常报文可能是 \r\n\n，所以这里需要小心
		return packet[:idx], packet[idx+len(fallbackSep):]
	}

	//优先尝试标准分隔符
	if idx := bytes.Index(packet, []byte(stdSep)); idx != -1 {
		return packet[:idx], packet[idx+len(stdSep):]
	}

	// 3. 如果都没找到，说明这个包可能还不完整，或者只有 Header
	// 此时不应该盲目返回 packet 为 header，除非你能确认它确实没有 Body
	return packet, nil
}

func GetContentType(header []byte) string {
	lines := bytes.Split(header, []byte("\n"))

	for _, line := range lines {
		line = bytes.TrimSpace(line)

		if bytes.HasPrefix(bytes.ToLower(line), []byte("content-type:")) {
			return string(bytes.TrimSpace(line[len("Content-Type:"):]))
		}
	}
	return ""
}

// GetContentTypeFromString 提取请求的类型 content-type: 直接接收 string 类型的多行请求头，无需转换字节数组，效率更高
func GetContentTypeFromString(headers string) string {
	// 统一按换行符切分
	lines := strings.Split(headers, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)

		// 不区分大小写判断前缀
		if strings.HasPrefix(strings.ToLower(line), "content-type:") {
			// 切割掉 "content-type:" 并去除两端空格返回
			return strings.TrimSpace(line[len("content-type:"):])
		}
	}
	return ""
}

func ExtractMIMEFromHeader(headerStr string, key string) string {
	if headerStr == "" {
		return ""
	}

	// 默认 key
	if key == "" {
		key = "Content-Type"
	}

	keyLen := len(key)
	start := 0
	for i := 0; i <= len(headerStr); i++ {
		// 按行切割（兼容最后一行）
		if i == len(headerStr) || headerStr[i] == '\n' {
			line := headerStr[start:i]
			// 去掉 \r
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}

			// 判断是否匹配 key（忽略大小写）
			if len(line) > keyLen+1 {
				// 快速判断 ":" 位置
				if line[keyLen] == ':' &&
					(equalFold(line[:keyLen], key)) {
					// 跳过 ": "
					valStart := keyLen + 1
					if valStart < len(line) && line[valStart] == ' ' {
						valStart++
					}

					ct := line[valStart:]
					if ct == "" {
						return ""
					}

					// 截断 ;
					for j := 0; j < len(ct); j++ {
						if ct[j] == ';' {
							return ct[:j]
						}
					}

					return ct
				}
			}

			start = i + 1
		}
	}

	return ""
}
func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		c1 := a[i]
		c2 := b[i]

		// 转小写比较（只处理 ASCII）
		if 'A' <= c1 && c1 <= 'Z' {
			c1 += 32
		}
		if 'A' <= c2 && c2 <= 'Z' {
			c2 += 32
		}

		if c1 != c2 {
			return false
		}
	}
	return true
}

/**
 * GetTitleFromRawPacket 获取网页body标题，支持直接传入解析好的 Header
 * headers: map[string][]string
 */
func GetTitleFromRawPacket(body []byte, headers string) string {
	if len(body) == 0 {
		return ""
	}

	// 检查 Content-Type (直接从 map 获取)
	contentType := ExtractMIMEFromHeader(headers, "")
	if contentType != "" && !strings.Contains(strings.ToLower(contentType), "text/html") {
		return ""
	}
	//  转 UTF-8 (传入最新的 finalBody)
	utf8Body, err := DecodeToUTF8(body, contentType)
	if err != nil {
		return ""
	}

	if len(body) > 64*1024 {
		utf8Body = utf8Body[:64*1024]
	}

	// 提取标题
	title := ExtractTitle(utf8Body)

	// 调试日志：如果 title 还是空，打印 body 前 100 字符看是否还有乱码
	if title == "" {
		preview := string(utf8Body)
		if len(preview) > 100 {
			preview = preview[:100]
		}
	}

	return title
}

func ExtractMIME(h http.Header) string {
	ct := h.Get("Content-Type")
	if ct == "" {
		return ""
	}

	for i := 0; i < len(ct); i++ {
		if ct[i] == ';' {
			return ct[:i]
		}
	}

	return ct
}

// DecompressPayload 自动解析 Content-Encoding 并解压数据包。
// 它可以同时处理 Request 和 Response 的解压逻辑。
// 返回解压后的完整 []byte。
func DecompressPayload(headers http.Header, body []byte) ([]byte, error) {
	if len(body) == 0 {
		return body, nil
	}

	contentEncoding := headers.Get("Content-Encoding")
	// 如果没有编码，或者显式声明为 identity（无压缩），直接返回
	if contentEncoding == "" || contentEncoding == "identity" {
		return body, nil
	}

	// 暂存原始数据，万一解压失败可以回退
	originalBody := body

	// HTTP 规范支持多重编码叠加，例如 "deflate, gzip"
	// 需要用逗号分隔，并按照从后往前的逆序依次解压
	encodings := strings.Split(contentEncoding, ",")
	for i := len(encodings) - 1; i >= 0; i-- {
		enc := strings.TrimSpace(strings.ToLower(encodings[i]))
		if enc == "" || enc == "identity" {
			continue
		}

		var err error
		body, err = decompressSingle(enc, body)
		if err != nil {
			return originalBody, fmt.Errorf("failed to decompress %s: %w", enc, err)
		}
	}

	// 解压成功后，必须清理 Header
	// 1. 移除 Content-Encoding，防止客户端二次解压报错
	headers.Del("Content-Encoding")
	// 2. 移除 Content-Length，因为解压后体积变化，如果不删会导致长链接阻塞或截断
	headers.Del("Content-Length")

	return body, nil
}

// decompressSingle 处理单一算法的解压逻辑
func decompressSingle(encoding string, body []byte) ([]byte, error) {
	switch encoding {
	case "gzip":
		r, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)

	case "deflate":
		// 历史遗留问题：部分不规范的服务端直接发送原生的 flate (无 zlib 包装)
		// 策略：优先使用标准 zlib 尝试，如果报 header 错误则回退到 flate
		r, err := zlib.NewReader(bytes.NewReader(body))
		if err == nil {
			defer r.Close()
			decompressed, readErr := io.ReadAll(r)
			if readErr == nil {
				return decompressed, nil
			}
		}

		// 回退逻辑：尝试使用裸 flate 解析
		fr := flate.NewReader(bytes.NewReader(body))
		defer fr.Close()
		return io.ReadAll(fr)

	case "br":
		r := brotli.NewReader(bytes.NewReader(body))
		// brotli 不需要手动 close 抛出异常
		return io.ReadAll(r)

	case "zstd":
		// 使用 klauspost 的 zstd 库性能最好
		dec, err := zstd.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer dec.Close()
		return io.ReadAll(dec)

	default:
		// 遇到不支持的类型，返回错误（如古老的 compress / lzw 等目前几乎绝迹，无需实现）
		return nil, fmt.Errorf("unsupported encoding type: %s", encoding)
	}
}

// SendLocalPathScanTplFileHash 发送本地已经存在的路径扫描的模版文件Hash值,算法为CRC32
func SendLocalPathScanTplFileHash(conn net.Conn) {
	allHash := make([]string, 0)
	dir := conf.PocRootDir() + "/pathScanTemplate"
	if T.IsFileDirExists(dir) == true {
		fileAll, _ := T.ListAllFilesByModTime(dir, []string{"*.json"})
		for _, v := range fileAll {
			hash, _ := T.HashCalc(v, 2, 7)
			if hash != "" {
				allHash = append(allHash, hash)
			}
		}
	}

	_ = conf.Call.SendTcpDataJson(conn, "scan", "RequestGetPathScanTpl", "", "", "RequestGetPathScanTpl", allHash)

}

// FormatBytes 直观分支法：将字节大小转换为更易读的字符串
func FormatBytes(bytes int64) string {
	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.2f TB", float64(bytes)/float64(TB))
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
