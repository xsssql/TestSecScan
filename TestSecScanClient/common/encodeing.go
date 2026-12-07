// Package tool provides charset encode/decode functionality
// mirroring the Node.js encodingService.js implementation.
// Only stdlib is required — no external dependencies.
package common

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ─────────────────────────────────────────────────────────────────
// 1. Encoding configuration table
// ─────────────────────────────────────────────────────────────────

// EncodingGroup mirrors ENCODING_CONFIG in encodingService.js
type EncodingGroup struct {
	Group string
	Types []string
}

var EncodingConfig = []EncodingGroup{
	{
		Group: "Special",
		Types: []string{"Auto", "None", "Uint8Array", "Hex", "UTF-8", "ISO-8859-1(Raw)"},
	},
	{
		Group: "ASCII / Latin",
		Types: []string{
			"ASCII", "Latin1",
			"ISO-8859-2", "ISO-8859-3", "ISO-8859-4", "ISO-8859-5",
			"ISO-8859-6", "ISO-8859-7", "ISO-8859-8", "ISO-8859-9",
			"ISO-8859-10", "ISO-8859-13", "ISO-8859-14", "ISO-8859-15",
			"Windows-1250", "Windows-1251", "Windows-1252",
			"Windows-1253", "Windows-1254", "Windows-1255",
			"Windows-1256", "Windows-1257", "Windows-1258",
		},
	},
	{
		Group: "Unicode",
		Types: []string{"UTF-16", "UTF-16LE", "UTF-16BE", "UTF-32", "UTF-32LE", "UTF-32BE"},
	},
	{
		Group: "Chinese",
		Types: []string{"GB2312", "GBK", "GB18030", "Big5", "Big5-HKSCS"},
	},
	{
		Group: "Japanese",
		Types: []string{"Shift_JIS", "EUC-JP", "ISO-2022-JP"},
	},
	{
		Group: "Korean",
		Types: []string{"EUC-KR", "ISO-2022-KR"},
	},
	{
		Group: "Other",
		Types: []string{"KOI8-R", "KOI8-U", "IBM866", "TIS-620", "UTF-7"},
	},
}

// ─────────────────────────────────────────────────────────────────
// 2. Internal codec token constants
// ─────────────────────────────────────────────────────────────────

const (
	tokenPassthrough = "__PASSTHROUGH__"
	tokenHex         = "__HEX__"
	tokenAuto        = "__AUTO__"
)

// ─────────────────────────────────────────────────────────────────
// 3. Alias map: display name (lower) → internal token or codec name
// ─────────────────────────────────────────────────────────────────

var encodingAlias = map[string]string{
	// Special
	"auto":            tokenAuto,
	"none":            tokenPassthrough,
	"uint8array":      tokenPassthrough,
	"hex":             tokenHex,
	"utf-8":           "utf-8",
	"utf8":            "utf-8",
	"iso-8859-1(raw)": "iso-8859-1",

	// ASCII / Latin
	"ascii":        "ascii",
	"latin1":       "iso-8859-1",
	"iso-8859-1":   "iso-8859-1",
	"iso-8859-2":   "iso-8859-2",
	"iso-8859-3":   "iso-8859-3",
	"iso-8859-4":   "iso-8859-4",
	"iso-8859-5":   "iso-8859-5",
	"iso-8859-6":   "iso-8859-6",
	"iso-8859-7":   "iso-8859-7",
	"iso-8859-8":   "iso-8859-8",
	"iso-8859-9":   "iso-8859-9",
	"iso-8859-10":  "iso-8859-10",
	"iso-8859-13":  "iso-8859-13",
	"iso-8859-14":  "iso-8859-14",
	"iso-8859-15":  "iso-8859-15",
	"windows-1250": "windows-1250",
	"windows-1251": "windows-1251",
	"windows-1252": "windows-1252",
	"windows-1253": "windows-1253",
	"windows-1254": "windows-1254",
	"windows-1255": "windows-1255",
	"windows-1256": "windows-1256",
	"windows-1257": "windows-1257",
	"windows-1258": "windows-1258",
	"win1250":      "windows-1250",
	"win1251":      "windows-1251",
	"win1252":      "windows-1252",
	"win1253":      "windows-1253",
	"win1254":      "windows-1254",
	"win1255":      "windows-1255",
	"win1256":      "windows-1256",
	"win1257":      "windows-1257",
	"win1258":      "windows-1258",

	// Unicode
	"utf-16":   "utf-16",
	"utf-16le": "utf-16le",
	"utf-16be": "utf-16be",
	"utf-32":   "utf-32",
	"utf-32le": "utf-32le",
	"utf-32be": "utf-32be",
	"utf16":    "utf-16",
	"utf16le":  "utf-16le",
	"utf16be":  "utf-16be",
	"utf32":    "utf-32",
	"utf32le":  "utf-32le",
	"utf32be":  "utf-32be",

	// Chinese
	"gb2312":     "gbk",
	"gbk":        "gbk",
	"gb18030":    "gb18030",
	"big5":       "big5",
	"big5-hkscs": "big5",

	// Japanese
	"shift_jis":   "shift_jis",
	"shiftjis":    "shift_jis",
	"euc-jp":      "euc-jp",
	"eucjp":       "euc-jp",
	"iso-2022-jp": "iso-2022-jp",

	// Korean
	"euc-kr":      "euc-kr",
	"euckr":       "euc-kr",
	"iso-2022-kr": "euc-kr", // limited support, fallback to euc-kr

	// Other
	"koi8-r":  "koi8-r",
	"koi8r":   "koi8-r",
	"koi8-u":  "koi8-u",
	"koi8u":   "koi8-u",
	"ibm866":  "ibm866",
	"tis-620": "tis-620",
	"tis620":  "tis-620",
	"utf-7":   "utf-7",
	"utf7":    "utf-7",
}

// ResolveAlias converts a display name to the internal codec token/name.
func ResolveAlias(displayName string) string {
	if displayName == "" {
		return tokenPassthrough
	}
	key := strings.ToLower(strings.TrimSpace(displayName))
	if v, ok := encodingAlias[key]; ok {
		return v
	}
	return key // pass through as-is
}

// ─────────────────────────────────────────────────────────────────
// 4. Result types
// ─────────────────────────────────────────────────────────────────

// DecodeResult mirrors { type, data, error } from JS decode()
type DecodeResult struct {
	Type  string // "text" | "bytes"
	Text  string // valid when Type == "text"
	Bytes []byte // valid when Type == "bytes"
	Error string
}

// EncodeResult mirrors { type, data, error } from JS encode()
type EncodeResult struct {
	Type  string // "bytes"
	Data  []byte
	Error string
}

// ─────────────────────────────────────────────────────────────────
// 5. BOM detection helper
// ─────────────────────────────────────────────────────────────────

func detectBOM(b []byte) string {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return "utf-8"
	}
	if len(b) >= 4 && b[0] == 0xFF && b[1] == 0xFE && b[2] == 0x00 && b[3] == 0x00 {
		return "utf-32le"
	}
	if len(b) >= 4 && b[0] == 0x00 && b[1] == 0x00 && b[2] == 0xFE && b[3] == 0xFF {
		return "utf-32be"
	}
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		return "utf-16le"
	}
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		return "utf-16be"
	}
	return ""
}

// ─────────────────────────────────────────────────────────────────
// 6. DetectEncoding: heuristic charset detection (no external deps)
// ─────────────────────────────────────────────────────────────────

// DetectEncoding returns a resolved codec name (not a display name).
// header is optional HTTP/HTML header text; pass "" if unavailable.
func DetectEncoding(header string, buf []byte) string {
	if len(buf) == 0 {
		return "utf-8"
	}

	// 1. BOM (highest priority)
	if bom := detectBOM(buf); bom != "" {
		return bom
	}

	// 2. HTTP header charset
	if header != "" {
		if enc := extractCharsetFromHeader(header); enc != "" {
			return enc
		}
	}

	// 3. HTML <meta charset=...> sniff (first 40 KB)
	snipLen := 40960
	if snipLen > len(buf) {
		snipLen = len(buf)
	}
	snip := string(buf[:snipLen])
	if enc := extractCharsetFromMeta(snip); enc != "" {
		return enc
	}

	// 4. Statistical heuristics
	return heuristicDetect(buf)
}

func extractCharsetFromHeader(header string) string {
	lower := strings.ToLower(header)
	idx := strings.Index(lower, "charset=")
	if idx < 0 {
		return ""
	}
	rest := header[idx+8:]
	// strip optional quotes/spaces
	rest = strings.TrimLeft(rest, "\"' ")
	end := strings.IndexAny(rest, " \t\r\n;\"'")
	if end > 0 {
		rest = rest[:end]
	}
	if rest == "" {
		return ""
	}
	alias := ResolveAlias(rest)
	if codecExists(alias) {
		return alias
	}
	return ""
}

func extractCharsetFromMeta(html string) string {
	lower := strings.ToLower(html)
	// <meta charset="..."> or <meta http-equiv="content-type" content="...;charset=...">
	for _, prefix := range []string{`charset="`, `charset='`, `charset=`} {
		idx := strings.Index(lower, prefix)
		if idx < 0 {
			continue
		}
		rest := html[idx+len(prefix):]
		rest = strings.TrimLeft(rest, "\"' ")
		end := strings.IndexAny(rest, " \t\r\n;\"'>")
		if end > 0 {
			rest = rest[:end]
		}
		if rest == "" {
			continue
		}
		alias := ResolveAlias(rest)
		if codecExists(alias) {
			return alias
		}
	}
	return ""
}

// heuristicDetect does lightweight byte-frequency analysis
func heuristicDetect(buf []byte) string {
	sample := buf
	if len(sample) > 65536 {
		sample = sample[:65536]
	}

	// Count null bytes (UTF-16/32 indicator)
	nulls := bytes.Count(sample, []byte{0x00})
	if nulls > len(sample)/10 {
		if len(sample) >= 4 && sample[0] == 0x00 && sample[1] == 0x00 {
			return "utf-32be"
		}
		if len(sample) >= 4 && sample[2] == 0x00 && sample[3] == 0x00 {
			return "utf-32le"
		}
		if len(sample) >= 2 && sample[0] == 0x00 {
			return "utf-16be"
		}
		return "utf-16le"
	}

	// Check if valid UTF-8
	if utf8.Valid(sample) {
		return "utf-8"
	}

	// Count high bytes and distribution for CJK detection
	var hi, gb, sjis, euc int
	for i := 0; i < len(sample)-1; i++ {
		b := sample[i]
		next := sample[i+1]
		if b >= 0x80 {
			hi++
		}
		// GBK: lead 0x81-0xFE, trail 0x40-0xFE
		if b >= 0x81 && b <= 0xFE && next >= 0x40 && next <= 0xFE {
			gb++
		}
		// Shift_JIS: lead 0x81-0x9F or 0xE0-0xEF, trail 0x40-0xFC
		if ((b >= 0x81 && b <= 0x9F) || (b >= 0xE0 && b <= 0xEF)) &&
			next >= 0x40 && next != 0x7F && next <= 0xFC {
			sjis++
		}
		// EUC-JP: both >= 0xA1
		if b >= 0xA1 && b <= 0xFE && next >= 0xA1 && next <= 0xFE {
			euc++
		}
	}

	if hi == 0 {
		return "ascii"
	}

	if gb > sjis && gb > euc {
		return "gbk"
	}
	if sjis > euc && sjis > gb {
		return "shift_jis"
	}
	if euc > gb && euc > sjis {
		return "euc-jp"
	}

	// Default to windows-1252 for mostly-Latin high bytes
	return "windows-1252"
}

// codecExists reports whether we have a decoder for the given resolved name
func codecExists(name string) bool {
	switch name {
	case tokenPassthrough, tokenHex, tokenAuto:
		return true
	}
	_, ok := getDecoder(name)
	return ok
}

// ─────────────────────────────────────────────────────────────────
// 7. scoreText — prefer text with few replacement chars
// ─────────────────────────────────────────────────────────────────

func scoreText(s string) int {
	bad := strings.Count(s, "\uFFFD")
	ctrl := 0
	readable := 0
	for _, r := range s {
		if (r >= 0x00 && r <= 0x08) || r == 0x0B || r == 0x0C || (r >= 0x0E && r <= 0x1F) {
			ctrl++
		}
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') ||
			(r >= 0x4E00 && r <= 0x9FFF) {
			readable++
		}
	}
	return readable*2 - bad*20 - ctrl*5
}

// smartDecode tries a set of candidate encodings and returns the best result
func smartDecode(buf []byte, detectedEnc string) string {
	seen := map[string]bool{}
	candidates := []string{detectedEnc, "utf-8", "gbk", "gb18030", "shift_jis", "big5", "windows-1252", "iso-8859-1"}

	type result struct {
		enc   string
		score int
		text  string
	}
	var best *result

	for _, enc := range candidates {
		if seen[enc] {
			continue
		}
		seen[enc] = true

		dec, ok := getDecoder(enc)
		if !ok {
			continue
		}
		text, err := dec(buf)
		if err != nil {
			continue
		}
		score := scoreText(text)
		if enc == detectedEnc {
			score += 20
		}
		if best == nil || score > best.score {
			best = &result{enc, score, text}
		}
	}

	if best != nil && best.score > 0 {
		return best.text
	}
	// final fallback: lossy UTF-8
	return lossyUTF8(buf)
}

func lossyUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return strings.ToValidUTF8(string(b), "\uFFFD")
}

// ─────────────────────────────────────────────────────────────────
// 8. Public API: Decode
// ─────────────────────────────────────────────────────────────────

// Decode mirrors the JS decode(rawBytes, encoding, header) function.
func Decode(rawBytes []byte, encoding string, header string) DecodeResult {
	if len(rawBytes) == 0 {
		return DecodeResult{Type: "text", Text: ""}
	}

	alias := ResolveAlias(encoding)

	switch alias {
	case tokenPassthrough:
		return DecodeResult{Type: "bytes", Bytes: rawBytes}

	case tokenHex:
		upper := strings.ToUpper(hex.EncodeToString(rawBytes))
		// insert spaces between pairs
		var sb strings.Builder
		for i := 0; i < len(upper); i += 2 {
			if i > 0 {
				sb.WriteByte(' ')
			}
			sb.WriteString(upper[i : i+2])
		}
		return DecodeResult{Type: "text", Text: sb.String()}

	case tokenAuto:
		detected := DetectEncoding(header, rawBytes)
		return DecodeResult{Type: "text", Text: smartDecode(rawBytes, detected)}
	}

	// Normal codec path
	dec, ok := getDecoder(alias)
	if !ok {
		return DecodeResult{
			Type:  "text",
			Text:  lossyUTF8(rawBytes),
			Error: fmt.Sprintf("unsupported encoding: %s", encoding),
		}
	}
	text, err := dec(rawBytes)
	if err != nil {
		return DecodeResult{
			Type:  "text",
			Text:  lossyUTF8(rawBytes),
			Error: err.Error(),
		}
	}
	return DecodeResult{Type: "text", Text: text}
}

// ─────────────────────────────────────────────────────────────────
// 9. Public API: Encode
// ─────────────────────────────────────────────────────────────────

// Encode mirrors the JS encode(input, encoding, header) function.
// input should be a string; bytes input path is also handled (treated as auto-detected source).
func Encode(input interface{}, encoding string, header string) EncodeResult {
	alias := ResolveAlias(encoding)

	switch alias {
	case tokenPassthrough:
		switch v := input.(type) {
		case []byte:
			return EncodeResult{Type: "bytes", Data: v}
		case string:
			return EncodeResult{Type: "bytes", Data: []byte(v)}
		}
		return EncodeResult{Type: "bytes", Data: []byte{}}

	case tokenHex:
		switch v := input.(type) {
		case string:
			clean := strings.ReplaceAll(v, " ", "")
			clean = strings.ReplaceAll(clean, "\t", "")
			clean = strings.ReplaceAll(clean, "\n", "")
			if !isValidHex(clean) {
				return EncodeResult{Type: "bytes", Data: []byte{}, Error: "Invalid HEX"}
			}
			if len(clean)%2 != 0 {
				return EncodeResult{Type: "bytes", Data: []byte{}, Error: "HEX length must be even"}
			}
			b, _ := hex.DecodeString(clean)
			return EncodeResult{Type: "bytes", Data: b}
		case []byte:
			return EncodeResult{Type: "bytes", Data: v}
		}
		return EncodeResult{Type: "bytes", Data: []byte{}}

	case tokenAuto:
		// Auto: detect source encoding, re-encode in detected encoding
		switch v := input.(type) {
		case []byte:
			det := DetectEncoding(header, v)
			text := smartDecode(v, det)
			enc, ok := getEncoder(det)
			if !ok {
				return EncodeResult{Type: "bytes", Data: []byte(text)}
			}
			b, err := enc(text)
			if err != nil {
				return EncodeResult{Type: "bytes", Data: []byte(text), Error: err.Error()}
			}
			return EncodeResult{Type: "bytes", Data: b}
		case string:
			// String Auto → UTF-8
			return EncodeResult{Type: "bytes", Data: []byte(v)}
		}
		return EncodeResult{Type: "bytes", Data: []byte{}}
	}

	// Normal path: resolve input to a string first
	var text string
	switch v := input.(type) {
	case string:
		text = v
	case []byte:
		det := DetectEncoding(header, v)
		text = smartDecode(v, det)
	default:
		return EncodeResult{Type: "bytes", Data: []byte{}}
	}

	enc, ok := getEncoder(alias)
	if !ok {
		return EncodeResult{
			Type:  "bytes",
			Data:  []byte(text),
			Error: fmt.Sprintf("unsupported encoding: %s", encoding),
		}
	}
	b, err := enc(text)
	if err != nil {
		return EncodeResult{Type: "bytes", Data: []byte(text), Error: err.Error()}
	}
	return EncodeResult{Type: "bytes", Data: b}
}

// ─────────────────────────────────────────────────────────────────
// 10. GetEncodingConfig with optional excludes filter
// ─────────────────────────────────────────────────────────────────

// GetEncodingConfig mirrors encoding:getEncodingType IPC handler.
func GetEncodingConfig(excludes []string) []EncodingGroup {
	if len(excludes) == 0 {
		return EncodingConfig
	}
	excSet := make(map[string]bool, len(excludes))
	for _, e := range excludes {
		excSet[strings.ToLower(e)] = true
	}

	var result []EncodingGroup
	for _, g := range EncodingConfig {
		if excSet[strings.ToLower(g.Group)] {
			continue
		}
		var types []string
		for _, t := range g.Types {
			if !excSet[strings.ToLower(t)] {
				types = append(types, t)
			}
		}
		if len(types) > 0 {
			result = append(result, EncodingGroup{Group: g.Group, Types: types})
		}
	}
	return result
}

func isValidHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
