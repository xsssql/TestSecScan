package confType

// LangPackFile.go —— 语言包「内嵌 + 本地文件」就绪逻辑（2026-09-19，与控制器/AiAgent 镜像）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 语言包原来只存在于磁盘（`ScanConfig/<code>-scan.json`）。发布后有两类麻烦：
//  1. 节点机器上如果没有这个文件（或只有一份旧版本），升级后**程序新增的文案键就取不到值**；
//  2. 同时又要允许用户/译者**直接改文件**（甚至自己加一种语言），所以不能简单地
//     "每次启动都用内嵌包覆盖磁盘"——那会把用户的改动冲掉。
//
// 现在：**编译期内嵌（cn/en）+ 本地文件就绪**：
//   - 文件缺失 → 写出内嵌原文（用户拿到一份可编辑的完整包）；
//   - 文件在、且 `_packVersion` == 当前程序内嵌包的**内容指纹** → **不写文件**（用户改动原样保留）；
//   - 版本不一致（通常是程序升级加了键）→ 合并（内嵌打底、**磁盘已有键保留用户值**、只补新键）后回写；
//   - 非内置语言（用户自己加的 `ja-scan.json`）→ **完全不碰**该文件。
//
// 版本标识用**内容指纹**（键 + 值）而非手写版本号：程序加/删键、或改任何一条译文/占位符，
// 指纹都会自动变化（不会忘改）→ 触发一次合并回写，**上游修正因此能落到已装机**；
// 而"用户改自己的译文"不影响内嵌包指纹，磁盘包照样 skipped，用户改动得以保留。
//
// ⚠️ 四端**各自自足**：控制器 / 扫描节点 / AiAgent / GUI 可能在不同机器上，各自内嵌、各自读写
// 自己运行目录下的语言包，**不存在共享目录或跨节点下发语言包**（跨节点只传语言代码）。见 CLAUDE.md 2.14。
// ============================================================================

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	scanassets "github.com/TestSecScanClient/ScanConfig"
)

const (
	// PackVersionKey 语言包版本标识键（顶层）。**不是文案**：语言查找按点分路径取值，
	// 永远不会取到它；它的值 = 该包键集合的指纹，供"要不要回写文件"判定与人工排障。
	PackVersionKey = "_packVersion"

	// LangNoWriteEnv 置 1 时禁止语言包写盘（供 `go test` 与只读部署使用）。
	// 测试期必须禁止：护栏用例会加载仓库真实语言包，若发生"版本不一致→合并回写"，
	// `go test` 就会改写仓库文件（键序重排）污染工作区。
	LangNoWriteEnv = "TSS_LANG_NO_WRITE"

	// 就绪动作（返回值，供日志与单测断言）
	PackActionNoEmbedded = "no-embedded" // 非内置语言：不碰文件
	PackActionWritten    = "written"     // 文件缺失：写出内嵌原文
	PackActionSkipped    = "skipped"     // 版本一致：不写文件
	PackActionMerged     = "merged"      // 版本不一致：合并回写
)

// langPackEmbedded 取本端内嵌语言包（只有内置语言 cn/en 有；用户自加语言返回 false）。
// 单独包一层是为了把"内嵌资源包"的依赖限制在本文件里。
func langPackEmbedded(code string) ([]byte, bool) {
	return scanassets.LangPack(code)
}

// langWriteDisabled 是否禁止写盘（测试/只读部署）。
func langWriteDisabled() bool {
	return strings.TrimSpace(os.Getenv(LangNoWriteEnv)) == "1"
}

// PackFingerprint 计算语言包**内容指纹**，形如 `k554-1a2b3c4d`（叶子数 + 键值内容 sha256 前 4 字节）。
//
// 口径：取**字符串叶子的点分路径 + 其值**（嵌套/平铺书写形式等价，同一路径只计一次，按路径排序），
// **排除 `_packVersion` 自身**（含计数，否则写入版本号后指纹又变，形成自指）。
//
// ⚠️ 2026-10-04 由"**键集**指纹"改为"**内容**指纹"（现场事故驱动）：
//
//	旧口径只看键集合，于是"只改译文 / 只修占位符"的上游修正**永远不触发合并** —— 磁盘包的
//	`_packVersion` 与内嵌指纹相等即 skipped，哪怕内嵌值已修好。现场实测：Linux 节点就地升级新版
//	二进制后，磁盘包里旧的错值（`main-02` 多一个 `%s`）一直存活，崩溃日志继续打 `%!s(MISSING)`。
//	改成内容指纹后：上游任何改动都会触发**一次**合并回写；此后若用户只改自己的译文，磁盘指纹
//	未变 → 依旧 skipped，用户改动照样保留（不是"每次启动都写"）。
//
// 与另两处 Go 端 / `tools_langpack_fingerprint.py` / GUI `eleMain/langPack.ts` **逐字镜像**。
func PackFingerprint(data []byte) string {
	var doc map[string]interface{}
	if err := json.Unmarshal(data, &doc); err != nil {
		return ""
	}
	leaves := collectStringLeaves(doc)
	paths := make([]string, 0, len(leaves))
	for k := range leaves {
		if k != PackVersionKey { // 排除自身（含计数）：否则写入版本号后指纹又变，形成自指
			paths = append(paths, k)
		}
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, k := range paths {
		h.Write([]byte(k))
		h.Write([]byte{0})
		h.Write([]byte(leaves[k]))
		h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	return fmt.Sprintf("k%d-%x", len(paths), sum[:4])
}

// collectStringLeaves 收集字符串叶子的**点分路径 → 值**（map 递归；与护栏 flatScanPack 的拍平口径一致）。
//
// 确定性：按 key **排序**遍历（Go 的 map 遍历顺序随机，会算出不稳定指纹）；
// 同一路径只保留首个（嵌套/平铺两种书写形式等价，防重复路径导致计数漂移）。
func collectStringLeaves(doc map[string]interface{}) map[string]string {
	out := map[string]string{}
	var walk func(prefix string, v interface{})
	walk = func(prefix string, v interface{}) {
		switch vv := v.(type) {
		case map[string]interface{}:
			keys := make([]string, 0, len(vv))
			for k := range vv {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				p := k
				if prefix != "" {
					p = prefix + "." + k
				}
				walk(p, vv[k])
			}
		case string:
			if _, seen := out[prefix]; !seen {
				out[prefix] = vv
			}
		}
	}
	keys := make([]string, 0, len(doc))
	for k := range doc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		walk(k, doc[k])
	}
	return out
}

// packVersionOf 读语言包里的 `_packVersion`（缺失/非字符串返回空串）。
func packVersionOf(data []byte) string {
	var doc map[string]interface{}
	if err := json.Unmarshal(data, &doc); err != nil {
		return ""
	}
	if v, ok := doc[PackVersionKey].(string); ok {
		return v
	}
	return ""
}

// mergeLangPack 合并语言包：**内嵌打底、磁盘已有键保留用户值**，只补内嵌新增的键，
// 并写入新的版本指纹。返回待写盘/待加载的字节。
func mergeLangPack(embedded, disk []byte, version string) []byte {
	em := map[string]interface{}{}
	dk := map[string]interface{}{}
	_ = json.Unmarshal(embedded, &em)
	_ = json.Unmarshal(disk, &dk)

	merged := deepMergeMap(em, dk) // dk 覆盖 em
	merged[PackVersionKey] = version

	out, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return embedded // 理论不可达；兜底返回内嵌原文
	}
	return append(out, '\n')
}

// deepMergeMap 递归合并：两边都是 map 就继续下钻，否则 **b 覆盖 a**（磁盘值优先）。
//
// 唯一例外（2026-10-04）：字符串键的**占位符序列不一致时改回内嵌(a)值**。
//
// 为什么需要：合并策略是"磁盘值优先"，而磁盘包 = 上次安装时的内嵌包 + 用户改动 ——
// 于是**上游修正好的占位符错误永远到不了已装机**。实测（多机联调，Linux 节点就地换新版
// 二进制后）：扫描节点的崩溃日志仍然打出 `[CRASH][%s] … pid=%!d(string=…) path=%!s(MISSING)`，
// 因为磁盘包里的旧错值被"保留"了。
//
// 判据用**占位符序列**而不是整串：占位符是**代码契约**（要与调用点实参个数对得上），
// 序列不同必然导致运行时 `%!verb(...)` / `(MISSING)`；而纯译文改动（序列不变）仍保留
// 用户/译者的措辞 —— 这正是"保留用户值"的本意。
func deepMergeMap(a, b map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, bv := range b {
		if av, ok := out[k]; ok {
			am, aIsMap := av.(map[string]interface{})
			bm, bIsMap := bv.(map[string]interface{})
			if aIsMap && bIsMap {
				out[k] = deepMergeMap(am, bm)
				continue
			}
			if as, aIsStr := av.(string); aIsStr {
				if bs, bIsStr := bv.(string); bIsStr && langPlaceholderSeq(as) != langPlaceholderSeq(bs) {
					continue // 保留内嵌(a)值：占位符错位以上游为准
				}
			}
		}
		out[k] = bv
	}
	return out
}

// langPlaceholderSeq 提取 fmt 占位符序列（`%%` 视为字面百分号跳过）。
// 仅用于上面的"该不该用内嵌值覆盖磁盘值"判断；与单测里的 verbRe 同口径。
func langPlaceholderSeq(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '%' {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && strings.ContainsRune("#+- 0.123456789*", rune(s[j])) {
			j++
		}
		if j < len(s) && strings.ContainsRune("sdvfgqtbxXeE", rune(s[j])) {
			b.WriteByte('%')
			b.WriteByte(s[j])
			i = j
		}
	}
	return b.String()
}

// EnsurePackFile 就绪语言包文件，并返回**应当加载的内容**。
//
// 返回 (内容, 动作, 错误)：
//   - 内容为 nil 表示"非内置语言，按原逻辑读文件"（动作 PackActionNoEmbedded）；
//   - 错误非 nil 表示**写盘失败**，但返回的内容仍是可用的合并视图 —— 调用方记日志后照常加载，
//     不能因为"写不进文件"就让节点起不来（只读目录部署也要能用）。
func EnsurePackFile(path, code string) ([]byte, string, error) {
	embedded, ok := langPackEmbedded(code)
	if !ok || len(embedded) == 0 {
		// 用户自加语言（如 ja-scan.json）：程序**不碰**用户的文件，按原逻辑加载
		return nil, PackActionNoEmbedded, nil
	}
	version := PackFingerprint(embedded)

	disk, readErr := os.ReadFile(path)
	if readErr != nil {
		// 文件缺失：写出内嵌原文（逐字保留，格式与键序即仓库里的样子）
		if langWriteDisabled() {
			return embedded, PackActionWritten, nil
		}
		if err := os.WriteFile(path, embedded, 0o644); err != nil {
			return embedded, PackActionWritten, fmt.Errorf("lang: 写出内嵌语言包 %s 失败: %w", path, err)
		}
		return embedded, PackActionWritten, nil
	}

	if packVersionOf(disk) == version {
		// 版本一致：**不写文件**（用户/译者的改动原样保留），直接用磁盘内容
		return disk, PackActionSkipped, nil
	}

	// 版本不一致（程序升级加了键 / 是旧版本文件 / 用户手工新建缺版本键）：
	// 合并后回写，同时返回合并视图（写盘失败也不缺键）
	merged := mergeLangPack(embedded, disk, version)
	if langWriteDisabled() {
		return merged, PackActionMerged, nil
	}
	if err := os.WriteFile(path, merged, 0o644); err != nil {
		return merged, PackActionMerged, fmt.Errorf("lang: 合并回写语言包 %s 失败: %w", path, err)
	}
	return merged, PackActionMerged, nil
}
