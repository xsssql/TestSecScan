package scanFun

import (
	"fmt"
	"strconv"
	"strings"
)

// HttpBruteDiff.go —— 爆破结果的报文差异压缩（2026-10-05 新增）
//
// 背景：爆破列表要能撑到百万/千万行，而绝大多数响应包高度相似（同页面只差几个数字）。
// 逐条回传整包会把 TCP 与 GUI 内存一起打死，因此结果只回传「基线包 + 补丁」：
//   · 与基线完全一致 → 空补丁（几字节）；
//   · 只变了几行     → `保留N行;删除N行;新增N行` + 新增行文本（十几字节）；
//   · 差异过大       → 整包回传（GUI 侧还会按内容哈希去重，同形状只留一份）。
// GUI 点某一行时才做「基线 + 补丁 → 完整报文」的还原。
//
// 补丁文本格式（**与 GUI src/components/js/utils/bruteForce/bruteDiff.ts 逐字镜像**）：
//
//	<头部>\x1E<新增行1>\n<新增行2>…
//	头部 = 若干操作，`;` 分隔，每项：k<行数>（保留基线行）/ d<行数>（跳过基线行）/ a<行数>（新增 N 行）
//	新增行文本统一放 `\x1E` 之后，按 `\n` 分隔、按 a 出现的先后顺序消费。
//	行本身不可能含 `\n`，因此不需要转义；空串 = 与基线完全一致。

// patchSeparator 补丁「头部」与「新增行文本」之间的分隔符（\x1E，Record Separator）
const patchSeparator = "\x1e"

// patchMinKeepRatio 相似度阈值：保留行占比低于它即改传整包（0.4 = 变化超过 40% 就整包）
const patchMinKeepRatio = 0.4

// BruteDiffOp 一段编辑操作：保留 k 行 / 删除 d 行 / 新增 a 行（新增行文本只在补丁尾部出现）
type BruteDiffOp struct {
	Kind  byte // 'k' / 'd' / 'a'
	Count int
}

// splitBruteLines 文本 → 行数组。按 `\n` 切并**保留行尾的 `\r`**，
// 这样 strings.Join(lines, "\n") 能逐字节还原原文（HTTP 报文的 CRLF 不被吃掉）。
func splitBruteLines(text string) []string {
	return strings.Split(text, "\n")
}

func joinBruteLines(lines []string) string {
	return strings.Join(lines, "\n")
}

// DiffBruteLines 计算 base → next 的行级差异，输出游程压缩后的操作序列。
// 先削公共前后缀（HTTP 报文最常见的形态），中间段用唯一行锚点递归切分；
// 没有任何锚点时整段「全删 + 全加」。
func DiffBruteLines(base, next []string) []BruteDiffOp {
	var ops []BruteDiffOp
	diffBruteRange(base, 0, len(base), next, 0, len(next), &ops)
	merged := mergeBruteOps(ops)
	// 归一化：全是"保留"= 两份文本逐行相同 → 返回空列表（调用方据此存空补丁）
	allKeep := true
	for _, op := range merged {
		if op.Kind != 'k' {
			allKeep = false
			break
		}
	}
	if allKeep {
		return nil
	}
	return merged
}

func pushBruteOp(ops *[]BruteDiffOp, kind byte, count int) {
	if count > 0 {
		*ops = append(*ops, BruteDiffOp{Kind: kind, Count: count})
	}
}

func mergeBruteOps(ops []BruteDiffOp) []BruteDiffOp {
	out := make([]BruteDiffOp, 0, len(ops))
	for _, op := range ops {
		if op.Count <= 0 {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Kind == op.Kind {
			out[n-1].Count += op.Count
			continue
		}
		out = append(out, op)
	}
	return out
}

func diffBruteRange(a []string, aStart, aEnd int, b []string, bStart, bEnd int, out *[]BruteDiffOp) {
	// 1) 公共前缀
	prefix := 0
	for aStart+prefix < aEnd && bStart+prefix < bEnd && a[aStart+prefix] == b[bStart+prefix] {
		prefix++
	}
	if prefix > 0 {
		pushBruteOp(out, 'k', prefix)
		aStart += prefix
		bStart += prefix
	}

	// 2) 公共后缀（先数出来，中间段处理完再补）
	suffix := 0
	for aEnd-suffix > aStart && bEnd-suffix > bStart && a[aEnd-suffix-1] == b[bEnd-suffix-1] {
		suffix++
	}

	aMidLen := aEnd - suffix - aStart
	bMidLen := bEnd - suffix - bStart
	if aMidLen > 0 && bMidLen > 0 {
		ai, bi, ok := findBruteAnchor(a, aStart, aEnd-suffix, b, bStart, bEnd-suffix)
		if ok {
			diffBruteRange(a, aStart, ai, b, bStart, bi, out)
			pushBruteOp(out, 'k', 1)
			diffBruteRange(a, ai+1, aEnd-suffix, b, bi+1, bEnd-suffix, out)
		} else {
			pushBruteOp(out, 'd', aMidLen)
			pushBruteOp(out, 'a', bMidLen)
		}
	} else {
		pushBruteOp(out, 'd', aMidLen)
		pushBruteOp(out, 'a', bMidLen)
	}

	if suffix > 0 {
		pushBruteOp(out, 'k', suffix)
	}
}

// findBruteAnchor 在 a/b 的 [start,end) 内找一对"两侧都只出现一次且相同"的行（取 b 中最靠前的）
func findBruteAnchor(a []string, aStart, aEnd int, b []string, bStart, bEnd int) (int, int, bool) {
	aCount := make(map[string]int, aEnd-aStart)
	for i := aStart; i < aEnd; i++ {
		aCount[a[i]]++
	}
	bSeen := make(map[string]int, bEnd-bStart)
	for j := bStart; j < bEnd; j++ {
		line := b[j]
		bSeen[line]++
		if aCount[line] != 1 || bSeen[line] != 1 {
			continue
		}
		for i := aStart; i < aEnd; i++ {
			if a[i] == line {
				return i, j, true
			}
		}
	}
	return 0, 0, false
}

// EncodeBrutePatch 把操作序列编码成补丁文本（与 GUI 侧同格式）
func EncodeBrutePatch(ops []BruteDiffOp, next []string) string {
	if len(ops) == 0 {
		return ""
	}
	head := make([]string, 0, len(ops))
	added := make([]string, 0, 8)
	cursor := 0
	for _, op := range ops {
		if op.Count <= 0 {
			continue
		}
		head = append(head, string(op.Kind)+strconv.Itoa(op.Count))
		switch op.Kind {
		case 'k':
			cursor += op.Count // 保留行在 next 里同样存在 → 双指针都前进
		case 'd':
			// 删除行只存在于基线，next 里没有 → next 游标不动
		case 'a':
			for i := 0; i < op.Count; i++ {
				if cursor+i < len(next) {
					added = append(added, next[cursor+i])
				} else {
					added = append(added, "")
				}
			}
			cursor += op.Count
		}
	}
	return strings.Join(head, ";") + patchSeparator + strings.Join(added, "\n")
}

// DecodeBrutePatch 解码补丁文本 → 操作序列 + 新增行
func DecodeBrutePatch(patch string) ([]BruteDiffOp, []string) {
	if patch == "" {
		return nil, nil
	}
	head := patch
	tail := ""
	if idx := strings.Index(patch, patchSeparator); idx >= 0 {
		head = patch[:idx]
		tail = patch[idx+len(patchSeparator):]
	}
	var added []string
	if tail != "" {
		added = strings.Split(tail, "\n")
	}
	var ops []BruteDiffOp
	if head != "" {
		for _, part := range strings.Split(head, ";") {
			if len(part) < 2 {
				continue
			}
			kind := part[0]
			if kind != 'k' && kind != 'd' && kind != 'a' {
				continue
			}
			n, err := strconv.Atoi(part[1:])
			if err != nil || n < 0 {
				continue
			}
			ops = append(ops, BruteDiffOp{Kind: kind, Count: n})
		}
	}
	return ops, added
}

// ApplyBrutePatch 应用补丁：基线行 + 补丁 → 结果行（空补丁 = 与基线一致）
func ApplyBrutePatch(base []string, patch string) []string {
	ops, added := DecodeBrutePatch(patch)
	if len(ops) == 0 {
		return base
	}
	out := make([]string, 0, len(base)+8)
	cursor := 0
	addIdx := 0
	for _, op := range ops {
		switch op.Kind {
		case 'k':
			for i := 0; i < op.Count; i++ {
				if cursor+i < len(base) {
					out = append(out, base[cursor+i])
				}
			}
			cursor += op.Count
		case 'd':
			cursor += op.Count
		case 'a':
			for i := 0; i < op.Count; i++ {
				if addIdx < len(added) {
					out = append(out, added[addIdx])
				}
				addIdx++
			}
		}
	}
	return out
}

// EncodeBrutePacket 编码一条响应：给出基线，决定"整包"还是"补丁"。
//
//	baseText    基线包全文（空串 → 必然整包，并由调用方登记为基线）
//	currentText 本次响应全文
//	maxChars    单条报文保留上限（超出截断）
//
// 返回：full=true 时 fullText 为整包；否则 patch 为补丁文本。
func EncodeBrutePacket(baseText, currentText string, maxChars int) (full bool, fullText string, patch string, keepRatio float64) {
	text := truncateBrutePacket(currentText, maxChars)
	if baseText == "" {
		return true, text, "", 0
	}
	baseLines := splitBruteLines(baseText)
	curLines := splitBruteLines(text)
	ops := DiffBruteLines(baseLines, curLines)
	keep, changed := 0, 0
	for _, op := range ops {
		if op.Kind == 'k' {
			keep += op.Count
		} else {
			changed += op.Count
		}
	}
	total := keep + changed
	if total == 0 {
		keepRatio = 1
	} else {
		keepRatio = float64(keep) / float64(total)
	}
	if keepRatio < patchMinKeepRatio {
		return true, text, "", keepRatio
	}
	p := EncodeBrutePatch(ops, curLines)
	// 单行超长（压缩过的 HTML/JSON 只有一行）时补丁≈整包 → 退回整包，
	// 省一次还原、也省同样的存储
	if len(p) >= len(text) {
		return true, text, "", keepRatio
	}
	return false, "", p, keepRatio
}

// truncateBrutePacket 超长报文截断（保留头部；截断后仍可正常做基线/补丁）
func truncateBrutePacket(text string, maxChars int) string {
	if maxChars <= 0 {
		maxChars = 64 * 1024
	}
	if len(text) <= maxChars {
		return text
	}
	// 按字节截断可能切坏 UTF-8，回退到合法边界
	cut := maxChars
	for cut > 0 && !utf8StartByte(text[cut]) {
		cut--
	}
	return text[:cut]
}

// utf8StartByte 判断某字节是否为 UTF-8 字符的首字节（截断时避免切出半个字）
func utf8StartByte(b byte) bool {
	return b&0xC0 != 0x80
}

// BruteQuickHash 轻量内容哈希（FNV-1a 32 位），用于"同形状整包只回传一次"的去重
func BruteQuickHash(text string) string {
	var h uint32 = 0x811c9dc5
	for i := 0; i < len(text); i++ {
		h ^= uint32(text[i])
		h *= 16777619
	}
	return strconv.FormatUint(uint64(h), 16)
}

// 供日志/排障：补丁规模统计
func brutePatchStat(patch string) string {
	ops, added := DecodeBrutePatch(patch)
	return fmt.Sprintf("ops=%d addedLines=%d", len(ops), len(added))
}
