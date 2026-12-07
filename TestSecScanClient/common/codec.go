package common

// codec.go — pure-stdlib encoder/decoder registry.
// Decoders: []byte → string
// Encoders: string → []byte

import (
	"encoding/binary"
	"fmt"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
	"strings"
	"sync"
	"unicode/utf8"
)

type decoderFunc func([]byte) (string, error)
type encoderFunc func(string) ([]byte, error)

var (
	ianaDecoderCache sync.Map // map[string]decoderFunc
	ianaEncoderCache sync.Map
)

var (
	iso88591Encoder  = newISO8859Encoder(iso88591Table)
	iso88592Encoder  = newISO8859Encoder(iso88592Table)
	iso88593Encoder  = newISO8859Encoder(iso88593Table)
	iso88594Encoder  = newISO8859Encoder(iso88594Table)
	iso88595Encoder  = newISO8859Encoder(iso88595Table)
	iso88596Encoder  = newISO8859Encoder(iso88596Table)
	iso88597Encoder  = newISO8859Encoder(iso88597Table)
	iso88598Encoder  = newISO8859Encoder(iso88598Table)
	iso88599Encoder  = newISO8859Encoder(iso88599Table)
	iso885910Encoder = newISO8859Encoder(iso885910Table)
	iso885913Encoder = newISO8859Encoder(iso885913Table)
	iso885914Encoder = newISO8859Encoder(iso885914Table)
	iso885915Encoder = newISO8859Encoder(iso885915Table)

	windows1250Encoder = newISO8859Encoder(windows1250Table)
	windows1251Encoder = newISO8859Encoder(windows1251Table)
	windows1253Encoder = newISO8859Encoder(windows1253Table)
	windows1254Encoder = newISO8859Encoder(windows1254Table)
	windows1255Encoder = newISO8859Encoder(windows1255Table)
	windows1256Encoder = newISO8859Encoder(windows1256Table)
	windows1257Encoder = newISO8859Encoder(windows1257Table)
	windows1258Encoder = newISO8859Encoder(windows1258Table)

	koi8rEncoder  = newISO8859Encoder(koi8rTable)
	koi8uEncoder  = newISO8859Encoder(koi8uTable)
	ibm866Encoder = newISO8859Encoder(ibm866Table)
)

var windows1252Decoder = func(b []byte) (string, error) {
	return decodeWith(charmap.Windows1252.NewDecoder(), b)
}

// ─────────────────────────────────────────────────────────────────
// ISO-8859 / Windows / 单字节 Decoder（预初始化）
// ─────────────────────────────────────────────────────────────────

var (
	iso88591Decoder  = newISO8859Decoder(iso88591Table)
	iso88592Decoder  = newISO8859Decoder(iso88592Table)
	iso88593Decoder  = newISO8859Decoder(iso88593Table)
	iso88594Decoder  = newISO8859Decoder(iso88594Table)
	iso88595Decoder  = newISO8859Decoder(iso88595Table)
	iso88596Decoder  = newISO8859Decoder(iso88596Table)
	iso88597Decoder  = newISO8859Decoder(iso88597Table)
	iso88598Decoder  = newISO8859Decoder(iso88598Table)
	iso88599Decoder  = newISO8859Decoder(iso88599Table)
	iso885910Decoder = newISO8859Decoder(iso885910Table)
	iso885913Decoder = newISO8859Decoder(iso885913Table)
	iso885914Decoder = newISO8859Decoder(iso885914Table)
	iso885915Decoder = newISO8859Decoder(iso885915Table)

	windows1250Decoder = newISO8859Decoder(windows1250Table)
	windows1251Decoder = newISO8859Decoder(windows1251Table)
	windows1253Decoder = newISO8859Decoder(windows1253Table)
	windows1254Decoder = newISO8859Decoder(windows1254Table)
	windows1255Decoder = newISO8859Decoder(windows1255Table)
	windows1256Decoder = newISO8859Decoder(windows1256Table)
	windows1257Decoder = newISO8859Decoder(windows1257Table)
	windows1258Decoder = newISO8859Decoder(windows1258Table)

	koi8rDecoder  = newISO8859Decoder(koi8rTable)
	koi8uDecoder  = newISO8859Decoder(koi8uTable)
	ibm866Decoder = newISO8859Decoder(ibm866Table)
)

func decodeWith(enc transform.Transformer, b []byte) (string, error) {
	out, _, err := transform.Bytes(enc, b)
	return string(out), err
}

func encodeWith(enc transform.Transformer, s string) ([]byte, error) {
	out, _, err := transform.Bytes(enc, []byte(s))
	return out, err
}

// ─────────────────────────────────────────────────────────────────
// Registry lookup
// ─────────────────────────────────────────────────────────────────

func getDecoder(name string) (decoderFunc, bool) {
	name = normalizeEncodingName(name)

	switch name {
	// UTF family
	case "utf-8":
		return decodeUTF8, true
	case "ascii":
		return decodeASCII, true
	case "utf-16":
		return decodeUTF16Auto, true
	case "utf-16le":
		return decodeUTF16LE, true
	case "utf-16be":
		return decodeUTF16BE, true
	case "utf-32":
		return decodeUTF32Auto, true
	case "utf-32le":
		return decodeUTF32LE, true
	case "utf-32be":
		return decodeUTF32BE, true
	case "utf-7":
		return decodeUTF7, true

	// ISO-8859 / Latin family (single-byte tables)
	case "iso-8859-1":
		return iso88591Decoder, true
	case "iso-8859-2":
		return iso88592Decoder, true
	case "iso-8859-3":
		return iso88593Decoder, true
	case "iso-8859-4":
		return iso88594Decoder, true
	case "iso-8859-5":
		return iso88595Decoder, true
	case "iso-8859-6":
		return iso88596Decoder, true
	case "iso-8859-7":
		return iso88597Decoder, true
	case "iso-8859-8":
		return iso88598Decoder, true
	case "iso-8859-9":
		return iso88599Decoder, true
	case "iso-8859-10":
		return iso885910Decoder, true
	case "iso-8859-13":
		return iso885913Decoder, true
	case "iso-8859-14":
		return iso885914Decoder, true
	case "iso-8859-15":
		return iso885915Decoder, true

	// Windows code pages
	case "windows-1250":
		return windows1250Decoder, true

	case "windows-1251":
		return windows1251Decoder, true
	case "windows-1252":
		return windows1252Decoder, true
	case "windows-1253":
		return windows1253Decoder, true
	case "windows-1254":
		return windows1254Decoder, true
	case "windows-1255":
		return windows1255Decoder, true
	case "windows-1256":
		return windows1256Decoder, true
	case "windows-1257":
		return windows1257Decoder, true
	case "windows-1258":
		return windows1258Decoder, true

	// Other single-byte
	case "koi8-r":
		return koi8rDecoder, true
	case "koi8-u":
		return koi8uDecoder, true
	case "ibm866":
		return ibm866Decoder, true
	case "tis-620":
		return func(b []byte) (string, error) {
			enc, _ := ianaindex.IANA.Encoding("TIS-620")
			if enc == nil {
				return "", fmt.Errorf("unsupported encoding")
			}
			return decodeWith(enc.NewDecoder(), b)
		}, true

	// CJK
	case "gbk", "gb18030":
		return decodeGBK, true
	case "big5":
		return decodeBig5, true
	case "shift_jis":
		return decodeShiftJIS, true
	case "euc-jp":
		return decodeEUCJP, true
	case "iso-2022-jp":
		return decodeISO2022JP, true
	case "euc-kr":
		return decodeEUCKR, true
	}

	// 通用 fallback
	if fn, ok := getIANADecoder(name); ok {
		return fn, true
	}

	return nil, false
}

func getEncoder(name string) (encoderFunc, bool) {
	name = normalizeEncodingName(name)
	switch name {
	case "utf-8":
		return encodeUTF8, true
	case "ascii":
		return encodeASCII, true
	case "utf-16":
		return encodeUTF16LE, true // default to LE with BOM
	case "utf-16le":
		return encodeUTF16LE, true
	case "utf-16be":
		return encodeUTF16BE, true
	case "utf-32":
		return encodeUTF32LE, true
	case "utf-32le":
		return encodeUTF32LE, true
	case "utf-32be":
		return encodeUTF32BE, true
	case "utf-7":
		return encodeUTF7, true

	case "iso-8859-1":
		return iso88591Encoder, true
	case "iso-8859-2":
		return iso88592Encoder, true
	case "iso-8859-3":
		return iso88593Encoder, true
	case "iso-8859-4":
		return iso88594Encoder, true
	case "iso-8859-5":
		return iso88595Encoder, true
	case "iso-8859-6":
		return iso88596Encoder, true
	case "iso-8859-7":
		return iso88597Encoder, true
	case "iso-8859-8":
		return iso88598Encoder, true
	case "iso-8859-9":
		return iso88599Encoder, true
	case "iso-8859-10":
		return iso885910Encoder, true
	case "iso-8859-13":
		return iso885913Encoder, true
	case "iso-8859-14":
		return iso885914Encoder, true
	case "iso-8859-15":
		return iso885915Encoder, true

	case "windows-1250":
		return windows1250Encoder, true
	case "windows-1251":
		return windows1251Encoder, true
	case "windows-1252":
		return func(s string) ([]byte, error) {
			return encodeWith(charmap.Windows1252.NewEncoder(), s)
		}, true
	case "windows-1253":
		return windows1253Encoder, true
	case "windows-1254":
		return windows1254Encoder, true
	case "windows-1255":
		return windows1255Encoder, true
	case "windows-1256":
		return windows1256Encoder, true
	case "windows-1257":
		return windows1257Encoder, true
	case "windows-1258":
		return windows1258Encoder, true

	case "koi8-r":
		return koi8rEncoder, true
	case "koi8-u":
		return koi8uEncoder, true
	case "ibm866":
		return ibm866Encoder, true

	case "tis-620":
		return func(s string) ([]byte, error) {
			enc, _ := ianaindex.IANA.Encoding("TIS-620")
			if enc == nil {
				return nil, fmt.Errorf("unsupported encoding")
			}
			return encodeWith(enc.NewEncoder(), s)
		}, true

	case "gbk", "gb18030":
		return encodeGBK, true
	case "big5":
		return encodeBig5, true
	case "shift_jis":
		return encodeShiftJIS, true
	case "euc-jp":
		return encodeEUCJP, true
	case "iso-2022-jp":
		return encodeISO2022JP, true
	case "euc-kr":
		return encodeEUCKR, true
	}

	if fn, ok := getIANAEncoder(name); ok {
		return fn, true
	}

	return nil, false
}

func normalizeEncodingName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "_", "-")

	switch name {
	case "utf8":
		return "utf-8"
	case "latin1":
		return "iso-8859-1"
	case "gb2312":
		return "gbk"
	case "cp1252":
		return "windows-1252"
	case "shift-jis":
		return "shift_jis"
	}

	return name
}

// ─────────────────────────────────────────────────────────────────
// UTF-8
// ─────────────────────────────────────────────────────────────────

func decodeUTF8(b []byte) (string, error) {
	return lossyUTF8(b), nil
}

func encodeUTF8(s string) ([]byte, error) {
	return []byte(s), nil
}

// ─────────────────────────────────────────────────────────────────
// ASCII
// ─────────────────────────────────────────────────────────────────

func decodeASCII(b []byte) (string, error) {
	var sb strings.Builder
	for _, c := range b {
		if c > 127 {
			sb.WriteRune(0xFFFD)
		} else {
			sb.WriteByte(c)
		}
	}
	return sb.String(), nil
}

func encodeASCII(s string) ([]byte, error) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 127 {
			out = append(out, '?')
		} else {
			out = append(out, byte(r))
		}
	}
	return out, nil
}

// ─────────────────────────────────────────────────────────────────
// UTF-16
// ─────────────────────────────────────────────────────────────────

func decodeUTF16LE(b []byte) (string, error) {
	// strip BOM if present
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		b = b[2:]
	}
	return utf16BytesToString(b, binary.LittleEndian), nil
}

func decodeUTF16BE(b []byte) (string, error) {
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		b = b[2:]
	}
	return utf16BytesToString(b, binary.BigEndian), nil
}

func decodeUTF16Auto(b []byte) (string, error) {
	if len(b) >= 2 {
		if b[0] == 0xFF && b[1] == 0xFE {
			return decodeUTF16LE(b)
		}
		if b[0] == 0xFE && b[1] == 0xFF {
			return decodeUTF16BE(b)
		}
	}
	return decodeUTF16BE(b) // default BE (matches iconv-lite behaviour)
}

func utf16BytesToString(b []byte, order binary.ByteOrder) string {
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	u16s := make([]uint16, len(b)/2)
	for i := range u16s {
		u16s[i] = order.Uint16(b[i*2:])
	}
	return decodeUTF16Slice(u16s)
}

func decodeUTF16Slice(u16s []uint16) string {
	var sb strings.Builder
	for i := 0; i < len(u16s); i++ {
		r := rune(u16s[i])
		if r >= 0xD800 && r <= 0xDBFF && i+1 < len(u16s) {
			low := rune(u16s[i+1])
			if low >= 0xDC00 && low <= 0xDFFF {
				r = 0x10000 + (r-0xD800)*0x400 + (low - 0xDC00)
				i++
			}
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

func encodeUTF16LE(s string) ([]byte, error) {
	u16s := stringToUTF16(s)
	out := make([]byte, 2+len(u16s)*2)
	out[0], out[1] = 0xFF, 0xFE // BOM
	for i, v := range u16s {
		binary.LittleEndian.PutUint16(out[2+i*2:], v)
	}
	return out, nil
}

func encodeUTF16BE(s string) ([]byte, error) {
	u16s := stringToUTF16(s)
	out := make([]byte, 2+len(u16s)*2)
	out[0], out[1] = 0xFE, 0xFF // BOM
	for i, v := range u16s {
		binary.BigEndian.PutUint16(out[2+i*2:], v)
	}
	return out, nil
}

func stringToUTF16(s string) []uint16 {
	var u16s []uint16
	for _, r := range s {
		if r < 0x10000 {
			u16s = append(u16s, uint16(r))
		} else {
			r -= 0x10000
			u16s = append(u16s, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
		}
	}
	return u16s
}

// ─────────────────────────────────────────────────────────────────
// UTF-32
// ─────────────────────────────────────────────────────────────────

func decodeUTF32LE(b []byte) (string, error) {
	if len(b) >= 4 && b[0] == 0xFF && b[1] == 0xFE && b[2] == 0x00 && b[3] == 0x00 {
		b = b[4:]
	}
	return utf32BytesToString(b, binary.LittleEndian), nil
}

func decodeUTF32BE(b []byte) (string, error) {
	if len(b) >= 4 && b[0] == 0x00 && b[1] == 0x00 && b[2] == 0xFE && b[3] == 0xFF {
		b = b[4:]
	}
	return utf32BytesToString(b, binary.BigEndian), nil
}

func decodeUTF32Auto(b []byte) (string, error) {
	if len(b) >= 4 {
		if b[0] == 0xFF && b[1] == 0xFE && b[2] == 0x00 && b[3] == 0x00 {
			return decodeUTF32LE(b)
		}
		if b[0] == 0x00 && b[1] == 0x00 && b[2] == 0xFE && b[3] == 0xFF {
			return decodeUTF32BE(b)
		}
	}
	return decodeUTF32BE(b)
}

func utf32BytesToString(b []byte, order binary.ByteOrder) string {
	n := len(b) / 4
	var sb strings.Builder
	for i := 0; i < n; i++ {
		cp := order.Uint32(b[i*4:])
		sb.WriteRune(rune(cp))
	}
	return sb.String()
}

func encodeUTF32LE(s string) ([]byte, error) {
	runes := []rune(s)
	out := make([]byte, 4+len(runes)*4)
	// BOM
	binary.LittleEndian.PutUint32(out[0:], 0xFFFE0000)
	for i, r := range runes {
		binary.LittleEndian.PutUint32(out[4+i*4:], uint32(r))
	}
	return out, nil
}

func encodeUTF32BE(s string) ([]byte, error) {
	runes := []rune(s)
	out := make([]byte, 4+len(runes)*4)
	binary.BigEndian.PutUint32(out[0:], 0x0000FEFF)
	for i, r := range runes {
		binary.BigEndian.PutUint32(out[4+i*4:], uint32(r))
	}
	return out, nil
}

// ─────────────────────────────────────────────────────────────────
// UTF-7 (decode only — modified Base64 encoding; encode is minimal)
// ─────────────────────────────────────────────────────────────────

func decodeUTF7(b []byte) (string, error) {
	var sb strings.Builder
	i := 0
	for i < len(b) {
		c := b[i]
		if c == '+' {
			i++
			// find '-' or non-base64
			j := i
			for j < len(b) && isBase64Char(b[j]) {
				j++
			}
			segment := b[i:j]
			if j < len(b) && b[j] == '-' {
				j++ // skip terminating '-'
			}
			i = j
			if len(segment) == 0 {
				// "+−" → literal '+'
				sb.WriteByte('+')
				continue
			}
			// base64 decode
			decoded, err := base64DecodeUTF7(segment)
			if err != nil {
				sb.WriteRune(0xFFFD)
				continue
			}
			// decoded is UTF-16BE bytes
			text, _ := decodeUTF16BE(decoded)
			sb.WriteString(text)
		} else {
			sb.WriteByte(c)
			i++
		}
	}
	return sb.String(), nil
}

func isBase64Char(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/'
}

const utf7Base64Chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

func base64DecodeUTF7(b []byte) ([]byte, error) {
	// standard base64 (no padding)
	padded := string(b)
	for len(padded)%4 != 0 {
		padded += "="
	}
	// manual decode
	table := [256]int{}
	for i := range table {
		table[i] = -1
	}
	for i, c := range utf7Base64Chars {
		table[c] = i
	}
	table['='] = 0

	var out []byte
	buf := 0
	bits := 0
	for _, c := range []byte(padded) {
		v := table[c]
		if v < 0 {
			return nil, fmt.Errorf("invalid base64")
		}
		buf = buf<<6 | v
		bits += 6
		if bits >= 8 {
			bits -= 8
			out = append(out, byte(buf>>bits))
			buf &= (1 << bits) - 1
		}
	}
	return out, nil
}

func encodeUTF7(s string) ([]byte, error) {
	// Minimal UTF-7 encoder: ASCII printable passthrough, rest as +base64-
	var sb strings.Builder
	for _, r := range s {
		if r >= 0x20 && r <= 0x7E && r != '+' {
			sb.WriteRune(r)
		} else if r == '+' {
			sb.WriteString("+-")
		} else {
			// encode as UTF-16BE in base64
			u16 := make([]byte, 2)
			binary.BigEndian.PutUint16(u16, uint16(r))
			sb.WriteByte('+')
			sb.WriteString(base64EncodeUTF7(u16))
			sb.WriteByte('-')
		}
	}
	return []byte(sb.String()), nil
}

func base64EncodeUTF7(b []byte) string {
	var sb strings.Builder
	for i := 0; i < len(b); i += 3 {
		var block [3]byte
		n := copy(block[:], b[i:])
		val := int(block[0])<<16 | int(block[1])<<8 | int(block[2])
		for j := 0; j < 4 && (i*4/3+j) < (len(b)*4+2)/3; j++ {
			sb.WriteByte(utf7Base64Chars[val>>(18-6*j)&0x3F])
		}
		_ = n
	}
	return sb.String()
}

// ─────────────────────────────────────────────────────────────────
// Generic single-byte charset codec (ISO-8859-x, Windows-12xx, etc.)
// Table maps byte 0x80–0xFF → Unicode rune (index 0 = byte 0x80)
// ─────────────────────────────────────────────────────────────────
// getIANADecoder Decoder缓存函数
func getIANADecoder(name string) (decoderFunc, bool) {
	if v, ok := ianaDecoderCache.Load(name); ok {
		return v.(decoderFunc), true
	}

	enc, err := ianaindex.IANA.Encoding(name)
	if err != nil || enc == nil {
		return nil, false
	}

	fn := func(b []byte) (string, error) {
		return decodeWith(enc.NewDecoder(), b)
	}

	actual, _ := ianaDecoderCache.LoadOrStore(name, fn)
	return actual.(decoderFunc), true
}

// getIANAEncoder Encoder缓存函数
func getIANAEncoder(name string) (encoderFunc, bool) {
	if v, ok := ianaEncoderCache.Load(name); ok {
		return v.(encoderFunc), true
	}

	enc, err := ianaindex.IANA.Encoding(name)
	if err != nil || enc == nil {
		return nil, false
	}

	fn := func(s string) ([]byte, error) {
		return encodeWith(enc.NewEncoder(), s)
	}

	actual, _ := ianaEncoderCache.LoadOrStore(name, fn)
	return actual.(encoderFunc), true
}

func newISO8859Encoder(table []rune) encoderFunc {
	rev := make(map[rune]byte, len(table))
	for i, r := range table {
		if r != 0 {
			rev[r] = byte(i + 0x80)
		}
	}

	return func(s string) ([]byte, error) {
		out := make([]byte, 0, len(s))
		for _, r := range s {
			if r < 0x80 {
				out = append(out, byte(r))
			} else if b, ok := rev[r]; ok {
				out = append(out, b)
			} else {
				out = append(out, '?')
			}
		}
		return out, nil
	}
}

func newISO8859Decoder(table []rune) decoderFunc {
	return func(b []byte) (string, error) {
		var sb strings.Builder
		sb.Grow(len(b))

		for _, c := range b {
			if c < 0x80 {
				sb.WriteByte(c)
			} else {
				idx := int(c) - 0x80
				if idx < len(table) {
					r := table[idx]
					if r == 0 {
						sb.WriteRune(0xFFFD)
					} else {
						sb.WriteRune(r)
					}
				} else {
					sb.WriteRune(0xFFFD)
				}
			}
		}
		return sb.String(), nil
	}
}

// ─────────────────────────────────────────────────────────────────
// GBK / GB2312 / GB18030 — subset decoder using two-byte mapping
// Uses the standard GB2312 zone + GBK extension ranges
// ─────────────────────────────────────────────────────────────────
func decodeGBK(b []byte) (string, error) {
	return decodeWith(simplifiedchinese.GBK.NewDecoder(), b)
}

func encodeGBK(s string) ([]byte, error) {
	return encodeWith(simplifiedchinese.GBK.NewEncoder(), s)
}

// ─────────────────────────────────────────────────────────────────
// Big5 decoder/encoder
// ─────────────────────────────────────────────────────────────────
func decodeBig5(b []byte) (string, error) {
	return decodeWith(traditionalchinese.Big5.NewDecoder(), b)
}

func encodeBig5(s string) ([]byte, error) {
	return encodeWith(traditionalchinese.Big5.NewEncoder(), s)
}

// ─────────────────────────────────────────────────────────────────
// Shift_JIS
// ─────────────────────────────────────────────────────────────────

func decodeShiftJIS(b []byte) (string, error) {
	return decodeWith(japanese.ShiftJIS.NewDecoder(), b)
}

func encodeShiftJIS(s string) ([]byte, error) {
	return encodeWith(japanese.ShiftJIS.NewEncoder(), s)
}

// ─────────────────────────────────────────────────────────────────
// EUC-JP
// ─────────────────────────────────────────────────────────────────

func decodeEUCJP(b []byte) (string, error) {
	return decodeWith(japanese.EUCJP.NewDecoder(), b)
}

func encodeEUCJP(s string) ([]byte, error) {
	return encodeWith(japanese.EUCJP.NewEncoder(), s)
}

// ─────────────────────────────────────────────────────────────────
// ISO-2022-JP (JIS X 0208)
// ─────────────────────────────────────────────────────────────────

const (
	iso2022jpASCII = "\x1B(B"
	iso2022jpKanji = "\x1B$B"
	iso2022jpKana  = "\x1B(I"
)

func decodeISO2022JP(b []byte) (string, error) {
	return decodeWith(japanese.ISO2022JP.NewDecoder(), b)
}

func encodeISO2022JP(s string) ([]byte, error) {
	return encodeWith(japanese.ISO2022JP.NewEncoder(), s)
}

// ─────────────────────────────────────────────────────────────────
// EUC-KR
// ─────────────────────────────────────────────────────────────────
func decodeEUCKR(b []byte) (string, error) {
	return decodeWith(korean.EUCKR.NewDecoder(), b)
}

func encodeEUCKR(s string) ([]byte, error) {
	return encodeWith(korean.EUCKR.NewEncoder(), s)
}

// ─────────────────────────────────────────────────────────────────
// CJK lookup helpers — thin wrappers around the table files
// ─────────────────────────────────────────────────────────────────

// Silence unused import warning
var _ = utf8.RuneError
