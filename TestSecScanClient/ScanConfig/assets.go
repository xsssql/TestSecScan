// Package scanassets 承载扫描节点的**编译期内嵌资源**。
//
// 与资源文件同目录，是为了绕开 `//go:embed` 的硬约束：embed 只能引用**包目录内**的文件。
//
// 内嵌内容：中文/英文语言包（`ScanConfig/cn-scan.json`、`en-scan.json`）。
// 本地文件缺失时由程序写出、版本落后时合并回写；见 confType.EnsurePackFile。
//
// ⚠️ **只内嵌内置语言**（cn/en）：`ScanConfig/` 下可能还有用户自己放的语言包
// （例如已存在的 `ja-scan.json`）与历史死文件 `zh_CN-scan.json`，那些**刻意不内嵌** ——
// 用户的语言包程序绝不改写（见 CLAUDE.md 2.14）。
//
// ⚠️ 四端**各自内嵌自己的资源**（控制器 / 扫描节点 / AiAgent / GUI 可能在不同机器上，
// 不存在共享目录或跨节点下发语言包）：本包只被扫描节点引用。
package scanassets

import (
	_ "embed" // //go:embed 指令需要（本包只用 []byte 资源，不用 embed.FS，故空导入）
	"strings"
)

// LangPackCN / LangPackEN 内嵌的中文 / 英文语言包（原文，写出时逐字保留原格式与键序）。
//
//go:embed cn-scan.json
var LangPackCN []byte

//go:embed en-scan.json
var LangPackEN []byte

// LangPack 按语言代码取内嵌语言包；**只有内置语言**（cn/en）有内嵌包，
// 用户自己放的语言（如 ja-scan.json）返回 false —— 那种情况程序不碰用户的文件。
// 代码大小写不敏感（"CN" 与 "cn" 等价）。
func LangPack(code string) ([]byte, bool) {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "cn":
		return LangPackCN, true
	case "en":
		return LangPackEN, true
	}
	return nil, false
}
