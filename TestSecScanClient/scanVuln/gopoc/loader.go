package gopoc

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// Go POC 文件加载与元数据解析
// ============================================================
// .go 文件顶部通过 // @meta:Key=Value 注释头携带漏洞元数据：
//
//	// @meta:Name=SQL 注入检测
//	// @meta:Level=high
//	// @meta:CVEId=CVE-2024-0001
//	// @meta:CweId=CWE-89
//	// @meta:CvssScore=7.5
//	// @meta:Description=检测 SQL 报错特征
//	// @meta:Solution=使用参数化查询
//	// @meta:Author=admin
//	// @meta:Confidence=85
//	// @meta:References=https://example.com
//	// @meta:TestDepth=pack

// metaLinePattern 匹配 // @meta:Key=Value 注释行
// 支持多行续写：// @meta:Key+=续行内容 会以换行追加到 Key 的已有值
// 支持语言后缀：// @meta:Name.en=... → Key=Name, Lang=en（仅语言相关键识别后缀，
// 与控制器 config/GoPocMeta.go 同一套规则，2026-09-27 单文件多语言改造）
var metaLinePattern = regexp.MustCompile(`(?m)^\s*//\s*@meta:([A-Za-z]\w*)(?:\.([A-Za-z0-9_-]{1,16}))?(\+)?\s*=\s*(.*?)\s*$`)

// goPocLangKeys 语言相关 @meta 键：支持 `键.语言码` 语言后缀（与 conf.VulnLangText 字段对应）
var goPocLangKeys = map[string]bool{
	"Name":             true,
	"Description":      true,
	"Solution":         true,
	"AffectedProducts": true,
}

// ParseMetaAll 从 Go 源码注释头解析元数据：返回标量键值对与语言块。
// `@meta:Name.en=...` 这类"语言相关键.语言码"后缀聚合进 langs[语言码][键名]；
// 非语言相关键带后缀时不识别（键名原样含点进标量表）；其余行为与旧版完全一致。
func ParseMetaAll(source string) (meta map[string]string, langs map[string]map[string]string) {
	meta = make(map[string]string)
	langs = make(map[string]map[string]string)
	for _, m := range metaLinePattern.FindAllStringSubmatch(source, -1) {
		if len(m) < 5 {
			continue
		}
		key, langCode, val := m[1], m[2], strings.TrimSpace(m[4])
		if langCode != "" && !goPocLangKeys[key] {
			key = key + "." + langCode //非语言相关键：不识别语言后缀，按原键名保留
			langCode = ""
		}
		var target map[string]string
		storeKey := key
		if langCode != "" {
			if langs[langCode] == nil {
				langs[langCode] = make(map[string]string)
			}
			target = langs[langCode]
		} else {
			target = meta
		}
		if m[3] == "+" { // 多行追加：以 \n 连接
			if prev, ok := target[storeKey]; ok {
				target[storeKey] = prev + "\n" + val
			} else {
				target[storeKey] = val
			}
		} else {
			target[storeKey] = val
		}
	}
	return meta, langs
}

// ParseMeta 从 Go 源码注释头解析元数据键值对（旧接口：语言块见 ParseMetaAll）
func ParseMeta(source string) map[string]string {
	meta, _ := ParseMetaAll(source)
	return meta
}

// MetaToVulnForm 将 Go 源码（含 @meta 注释头）转换为 VulnFormYaml
// vulnIde 为空时自动生成（需扫描节点提供 UUID 能力时传入）
func MetaToVulnForm(source, vulnIde string) conf.VulnFormYaml {
	meta, langs := ParseMetaAll(source)

	form := conf.VulnFormYaml{
		VulnIde:  vulnIde,
		PocType:  "go",
		GoSource: source,
		Enabled:  true,
	}

	form.Name = meta["Name"]
	if form.Name == "" {
		form.Name = meta["VulnName"]
	}
	form.DefaultLanguage = meta["DefaultLanguage"]
	form.CVEId = meta["CVEId"]
	form.CweId = meta["CweId"]
	form.CvssScore = meta["CvssScore"]
	form.CvssVector = meta["CvssVector"]
	form.Level = meta["Level"]
	form.Description = meta["Description"]
	form.Solution = meta["Solution"]
	form.Author = meta["Author"]
	form.References = meta["References"]
	form.Fingerprint = meta["Fingerprint"]
	form.AffectedProducts = meta["AffectedProducts"]
	form.Verification = meta["Verification"]
	form.TestDepth = meta["TestDepth"]
	if form.TestDepth == "" {
		form.TestDepth = "pack"
	}
	// 扫描类别与自由标签（2026-10-31，主机扫描 Go POC 用）：
	// ScanCategory=host + Tags=comp-<服务名>（如 comp-smb）→ 主机扫描组件识别成功后按标签匹配执行。
	// Tags 逐字计入 PocFingerprintOf 的 TAGS 行，控制器↔节点同步口径与 yaml 模板一致。
	form.ScanCategory = strings.TrimSpace(meta["ScanCategory"])
	form.DetectMethod = strings.TrimSpace(meta["DetectMethod"])
	if t := strings.TrimSpace(meta["Tags"]); t != "" {
		for _, tag := range strings.Split(t, ",") {
			if tag = strings.TrimSpace(tag); tag != "" {
				form.Tags = append(form.Tags, tag)
			}
		}
	}
	form.PrivilegeVuln = 0

	if v, err := strconv.Atoi(meta["Confidence"]); err == nil && v > 0 {
		form.Confidence = v
	} else {
		form.Confidence = 80
	}
	if strings.EqualFold(meta["Enabled"], "false") {
		form.Enabled = false
	}

	// 多语言：无后缀键=基准语言文本进 Languages[DefaultLanguage]，语言后缀键进各自语言块
	if form.DefaultLanguage == "" {
		form.DefaultLanguage = conf.PocLangFallback
	}
	hasFlat := form.Name != "" || form.Description != "" || form.Solution != "" || form.AffectedProducts != ""
	if hasFlat || len(langs) > 0 {
		form.Languages = make(map[string]conf.VulnLangText, len(langs)+1)
		if hasFlat {
			form.Languages[form.DefaultLanguage] = conf.VulnLangText{
				Name:             form.Name,
				Description:      form.Description,
				Solution:         form.Solution,
				AffectedProducts: form.AffectedProducts,
			}
		}
		for code, kv := range langs {
			lt := form.Languages[code]
			lt.Name = kv["Name"]
			lt.Description = kv["Description"]
			lt.Solution = kv["Solution"]
			lt.AffectedProducts = kv["AffectedProducts"]
			form.Languages[code] = lt
		}
	}
	form.NormalizeMultiLang()    //回填平面字段=基准语言文本（口径与 yaml POC 一致）
	form.NormalizeScanCategory() //扫描类别兜底（空归一 web；与 yaml/控制器装载口径一致）
	form.NormalizeDetectMethod() //检测方式兜底（空归一 real-poc；与 yaml/控制器装载口径一致）

	return form
}

// ExtractPackage 提取 Go 源码的 package 声明，用于校验是否为合法的 Go 文件
func ExtractPackage(source string) string {
	re := regexp.MustCompile(`(?m)^\s*package\s+([a-zA-Z_]\w*)\s*$`)
	if m := re.FindStringSubmatch(source); len(m) > 1 {
		return m[1]
	}
	return ""
}

// ReadGoPocSource 读取 Go POC 文件源码
// aesKey 非空时先尝试 AES-GCM 解密（扫描节点本地存储按 yaml 同款加密），解密失败回退明文
func ReadGoPocSource(path string, aesKey []byte) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if len(aesKey) > 0 {
		if dec, derr := conf.AesDecryptGCM(data, aesKey); derr == nil {
			return string(dec)
		}
	}
	return string(data)
}

// ============================================================
// 本地 Go POC 存储的扩展名与迁移（2026-09-13）
// ============================================================
// 扫描节点收到的 Go POC 是 **AES 密文**（明文源码只在控制器侧）。
// 旧实现把密文写成 scan-poc/go/<VulnIde>.go —— 密文里看不到 //go:build ignore，
// Go 工具链会把该文件当源码编译，于是节点工程 `go build ./...` 报
// "illegal character U+00B0"（示例见 CLAUDE.md 3.37 附带发现）。
//
// 修复：本地密文存储改用专属扩展名 .gopoc，工具链不再识别；
// 历史 .go 密文由 MigrateLegacyStore 在启动加载前自动改名迁移（best-effort）。
const (
	// EncFileExt 扫描节点本地 Go POC 加密存储扩展名（非 Go 源码，勿用 .go）
	EncFileExt = ".gopoc"
	// legacyEncFileExt 旧版扩展名（仅用于迁移识别）
	legacyEncFileExt = ".go"
)

// StoreFileName 返回某 VulnIde 在本地存储中的文件名（含加密扩展名）
func StoreFileName(vulnIde string) string {
	return vulnIde + EncFileExt
}

// vulnIdeFromFileName 从存储文件名反推 VulnIde（兼容新旧扩展名）
func vulnIdeFromFileName(base string) string {
	if strings.HasSuffix(base, EncFileExt) {
		return strings.TrimSuffix(base, EncFileExt)
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// MigrateLegacyStore 把目录下历史的 .go 加密文件改名为 .gopoc（best-effort）。
// 返回成功迁移的文件数；目标已存在则删除旧文件（避免遗留 .go 继续污染构建）。
// 该函数在加载前调用，保证老节点升级后不再有 .go 密文残留。
func MigrateLegacyStore(dir string) int {
	files, err := filepath.Glob(filepath.Join(dir, "*"+legacyEncFileExt))
	if err != nil {
		return 0
	}
	migrated := 0
	for _, f := range files {
		base := filepath.Base(f)
		// 跳过非密文的真实源码文件（带 //go:build ignore 的明文模板不应被改名）
		if isPlainGoSource(f) {
			continue
		}
		dst := filepath.Join(dir, strings.TrimSuffix(base, legacyEncFileExt)+EncFileExt)
		if _, statErr := os.Stat(dst); statErr == nil {
			// 目标已存在：删除旧文件即可
			if os.Remove(f) == nil {
				migrated++
			}
			continue
		}
		if os.Rename(f, dst) == nil {
			migrated++
		}
	}
	return migrated
}

// isPlainGoSource 判断文件是否为可被 Go 工具链识别的明文源码
// （读取前若干字节，能解出 package 声明或 //go:build 约束即视为源码，不参与迁移）
func isPlainGoSource(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	if n == 0 {
		return false
	}
	head := string(buf[:n])
	return strings.Contains(head, "package ") || strings.Contains(head, "//go:build") || strings.Contains(head, "// +build")
}

// LoadGoPocDir 扫描目录下的 Go POC 存储文件并解析为 VulnFormYaml 列表（供扫描节点启动加载）。
// 同时兼容新扩展名 .gopoc 与历史 .go（迁移前的存量），按 VulnIde 去重（新扩展名优先）。
func LoadGoPocDir(dir string, aesKey []byte) []conf.VulnFormYaml {
	forms := make([]conf.VulnFormYaml, 0)
	seen := make(map[string]bool)

	files, err := filepath.Glob(filepath.Join(dir, "*"+EncFileExt))
	if err != nil {
		return forms
	}
	// 历史 .go 存量：若存在且未被迁移（例如权限不足），仍按密文尝试读取
	if legacy, lerr := filepath.Glob(filepath.Join(dir, "*"+legacyEncFileExt)); lerr == nil {
		files = append(files, legacy...)
	}

	for _, f := range files {
		base := filepath.Base(f)
		vulnIde := vulnIdeFromFileName(base)
		if vulnIde == "" || seen[vulnIde] {
			continue
		}
		source := ReadGoPocSource(f, aesKey)
		if source == "" || ExtractPackage(source) == "" {
			continue
		}
		seen[vulnIde] = true
		form := MetaToVulnForm(source, vulnIde)
		if form.VulnIde == "" {
			form.VulnIde = vulnIde
		}
		forms = append(forms, form)
	}
	return forms
}
