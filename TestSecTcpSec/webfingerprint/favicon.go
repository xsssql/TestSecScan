package webfingerprint

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math/bits"
	"strings"
)

// FaviconHash 计算 favicon 的社区通用指纹：先按 Shodan/常见 favicon 库的约定
// 对原始字节做 base64（每 76 字符换行），再取 MurmurHash3 x86_32，输出无符号十进制字符串。
func FaviconHash(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder
	for len(encoded) > 76 {
		b.WriteString(encoded[:76])
		b.WriteByte('\n')
		encoded = encoded[76:]
	}
	b.WriteString(encoded)
	b.WriteByte('\n')
	return fmt.Sprintf("%d", MMH3Hash32([]byte(b.String())))
}

// MMH3Hash32 MurmurHash3 x86 32-bit（与 Python mmh3.hash 同算法，seed=0）。
func MMH3Hash32(data []byte) uint32 {
	const (
		c1 = uint32(0xcc9e2d51)
		c2 = uint32(0x1b873593)
	)
	h := uint32(0)
	n := len(data) / 4 * 4
	for i := 0; i < n; i += 4 {
		k := binary.LittleEndian.Uint32(data[i : i+4])
		k *= c1
		k = bits.RotateLeft32(k, 15)
		k *= c2
		h ^= k
		h = bits.RotateLeft32(h, 13)
		h = h*5 + 0xe6546b64
	}
	var k uint32
	switch len(data) & 3 {
	case 3:
		k ^= uint32(data[n+2]) << 16
		fallthrough
	case 2:
		k ^= uint32(data[n+1]) << 8
		fallthrough
	case 1:
		k ^= uint32(data[n])
		k *= c1
		k = bits.RotateLeft32(k, 15)
		k *= c2
		h ^= k
	}
	h ^= uint32(len(data))
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h
}

func faviconTarget(s *Sample) bool {
	if s == nil || len(s.Body) == 0 {
		return false
	}
	u := strings.ToLower(s.URL)
	ct := strings.ToLower(s.ContentType)
	return strings.Contains(u, "favicon") || strings.Contains(ct, "icon") || strings.Contains(ct, "image/x-icon")
}
