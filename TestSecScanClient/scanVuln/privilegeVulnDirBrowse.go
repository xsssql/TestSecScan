package scanVuln

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// 目录扫描探测（vuln-000016）/ 目录浏览检测（vuln-000004）
// ============================================================
// 两者共用同一套"目录字典探测"引擎（本文件），差别只在**用哪份目录扫描模版**：
//
//   - vuln-000004 目录浏览：模板标识符写在 RequestConfigs[].AdditionalParams（PathTplIde，可多个）；
//     未配置就直接不扫（保持原口径，避免突然用全量字典扫生产站点）。
//   - vuln-000016 目录扫描探测：模板按**编号**绑定——专项漏洞规则
//     MatchRules[].SpecialRules 里的 PathScanTplId（对应 GUI「目录扫描>模版配置」列表里的 ID），
//     缺省/非法时用内置全量目录扫描模版的固定编号 conf.DefaultPathScanTplId。
//     为什么用编号而不是名称：模版名称走语言键（"内置全量目录扫描模版"会随语言变化），按名称绑定
//     切语言即失效；编号跨语言稳定，且用户可在「专项漏洞规则」里改成自建模版。
//
// 检测流程：
//   1. 解析本次要用的目录扫描模版（优先级见 resolveDirScanTemplates）；
//   2. 本地读取模版文件（scan-poc/pathScanTemplate/<PathTplIde>.json）并解析结构体；
//   3. 汇总并去重所有勾选的目录字典路径；
//   4. 根据模板 ScanMode（webRoot=网站根目录 / recursive=递归子目录）计算基础路径：
//      传入的扫描 URL 去掉文件名后逐层递归（并全局去重）；
//   5. 对每个"基础路径 + 字典路径"发起请求，检测是否返回目录列表。

// dirScanProbeScan 目录字典探测统一入口
//
// allowBuiltinFallback 控制"未配置绑定"时的行为：
//   - true（vuln-000016 目录扫描探测）：回退到内置全量目录扫描模版（开箱即用）
//   - false（vuln-000004 目录浏览）：不扫，仅告警（保持该漏洞改造前的行为）
func (s *Scanner) dirScanProbeScan(allowBuiltinFallback bool) (int64, bool) {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}

	// ── 任务级"域名单趟门禁"（2026-11-07，见 pocStaticTarget.go DirScanUnitAllowed）──
	// 目录字典是海量探测（内置全量字典 9637 条）：vuln-000016/000004 模板 TestDepth=single-dir，
	// 200 个数据包会被派发侧裂变成几百个扫描单元，旧实现每个单元都完整跑一遍字典循环——
	// per-URL 缓存键带认证上下文（Cookie/Authorization），200 个不同 Cookie 的包 ≈
	// 9637×200 ≈ 193 万请求（任务总请求量 200 万~500 万的主放大源）。门禁口径：同
	// （漏洞×域名×认证上下文）只跑第一趟；同（漏洞×域名）的认证上下文数达到
	// DirScanMaxAuthContexts 后其余单元整体跳过——连模板解析/字典构建都不做
	//（用户口径：目录扫描每个域名默认就扫描一次）。
	if !DirScanUnitAllowed(s.opt.TaskIde, s.vulnIde(), s.baseHost, authContextFingerprint(s.dirProbeHeaders(baseReq))) {
		return s.privReqNum, false
	}

	// 建立该域名404基线（排除误报）
	s.ensureNotFoundBaseline(baseReq)

	// 1. 解析目录扫描模板（标识符 / 编号 / 内置兜底）
	tpls := s.resolveDirScanTemplates(allowBuiltinFallback)
	if len(tpls) == 0 {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-01"}, "",
			s.baseURL)
		return s.privReqNum, false
	}
	names := make([]string, 0, len(tpls))
	for _, t := range tpls {
		names = append(names, t.PathTplIde)
	}
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-02"}, "",
		s.baseURL, strings.Join(names, ","))

	// 2. 汇总并去重目录字典
	dict := s.buildDirDictionary(tpls)
	if len(dict) == 0 {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-04"}, "",
			s.baseURL)
		return s.privReqNum, false
	}

	// 3. 计算基础路径（ScanMode 决定：recursive 逐层 / webRoot 仅根）
	scanMode := dirScanMode(tpls)
	bases := s.buildDirBasePaths(scanMode, baseReq.URL)
	if len(bases) == 0 {
		return s.privReqNum, false
	}
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-05"}, "",
		s.baseURL, scanMode, len(bases), len(dict))

	// 4. 逐个"基础路径 + 字典路径"发起请求并检测目录列表
	found := false
	for _, base := range bases {
		for _, dictPath := range dict {
			if s.isClosed.Load() {
				return s.privReqNum, found
			}
			targetURL := base + strings.TrimPrefix(dictPath, "/")

			// 任务级探测去重（2026-10-20，见 dirProbeCache.go）：
			// 目录字典是**按数据包**跑的，600 个数据包会裁剪出大量相同的（基础目录 × 字典项）组合；
			// 同一 URL + 同一认证上下文再探一次的响应必然相同 ⇒ 直接跳过，不重发请求。
			if DirProbeAlreadyDone(s.opt.TaskIde, s.vulnIde(), "GET", targetURL, s.dirProbeHeaders(baseReq)) {
				continue
			}

			req := s.buildDirReq(baseReq, targetURL)
			resp, _ := s.sqliRequest(req)
			if resp == nil {
				continue
			}
			// 目录浏览检测（排除与404基线相似的响应）
			// isNotFoundBody 是**字节相似度**比较（两侧都是服务器原始字节，与编码无关）
			// ⇒ 保持原始字节；isDirListing 是文本特征匹配 ⇒ 用解码后的 UTF-8 视图。
			bodyText := s.respBodyText(resp)
			if !s.isNotFoundBody(resp.Body) {
				if sig, ok := dirListingSignature(bodyText); ok {
					found = true
					// 命中关键字写进匹配结果（2026-10-20，用户要求）：目录浏览的判定特征词原本只写在
					// 节点代码里，结果里看不到 ⇒ 排查误报只能改节点代码重新发布。写进结果后
					// GUI「匹配结果」能直接看到是哪个特征词中的，调优特征词也有据可依。
					s.addPrivHitKeyword(sig)
					if s.privHitMatchRule == "" {
						s.privHitMatchRule = "目录列表特征命中：" + sig
					}
					s.setPrivHitText(bodyText, []string{sig}, 200)
					conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-07"}, "",
						targetURL, sig)
				}
			}
			// S3 存储桶检测（全局集成：目录扫描时同时检查 S3 泄露）
			s.checkS3ForResponse(req, resp)
		}
	}

	// 命中目录浏览由 runPrivilegeVulnScan 调用 onVulnFound 上报
	return s.privReqNum, found
}

// resolveDirScanTemplates 解析本次扫描要用的目录扫描模版，优先级从具体到兜底：
//  1. RequestConfigs[].AdditionalParams 里的模板标识符（PathTplIde）——vuln-000004 既有口径；
//  2. 专项漏洞规则里的 PathScanTplId 编号——vuln-000016 默认口径（缺省用内置全量模版编号）；
//  3. allowBuiltinFallback=true 时，直接读内置全量模版文件（编号/标识符都对不上也能兜住）。
func (s *Scanner) resolveDirScanTemplates(allowBuiltinFallback bool) []conf.PathScanTemplate {
	if ides := s.pathTplIdes(); len(ides) > 0 {
		if tpls := s.loadPathScanTemplates(ides); len(tpls) > 0 {
			return tpls
		}
	}

	ids, configured := s.pathScanTplIdsFromSpecialRules()
	if configured {
		if tpls := s.loadPathScanTemplatesById(ids); len(tpls) > 0 {
			return tpls
		}
		// 编号在节点本地找不到（例如控制器刚改过编号、模版文件还没同步过来）：
		// 只有允许兜底时才回落内置模版，并留告警，不让用户误以为配置生效了
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirScan-01"}, "",
			formatInts(ids), conf.DefaultPathScanTplId)
	}

	if !allowBuiltinFallback {
		return nil
	}
	// 兜底读内置全量模版：节点上它的文件名就是 default.json（控制器下发时按文件名命名），
	// 所以先按文件名读；再按标识符读一次，兼容手工按 <PathTplIde>.json 放置的部署
	if tpls := s.loadPathScanTemplatesByName([]string{conf.DefaultPathScanTplName}); len(tpls) > 0 {
		return tpls
	}
	return s.loadPathScanTemplates([]string{conf.DefaultPathScanTplIde})
}

// loadPathScanTemplatesByName 按文件名（不含 .json 后缀）读取本地目录扫描模板
func (s *Scanner) loadPathScanTemplatesByName(names []string) []conf.PathScanTemplate {
	var tpls []conf.PathScanTemplate
	for _, name := range names {
		if !conf.IsValidString(name) {
			continue
		}
		filePath := conf.PocRootDir() + "/pathScanTemplate/" + name + ".json"
		data, err := T.ReadFile(filePath)
		if err != nil {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-08"}, "",
				filePath, err)
			continue
		}
		var tpl conf.PathScanTemplate
		if err := json.Unmarshal(data, &tpl); err != nil {
			conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-09"}, "",
				name, err)
			continue
		}
		tpls = append(tpls, tpl)
	}
	return tpls
}

// pathScanTplIdsFromSpecialRules 从当前漏洞模板的专项漏洞规则中读取绑定的目录扫描模版编号
// 规则形如 {match: pathscan, PathScanTplId: "1"}。
//
// 返回 (ids, configured)：
//   - configured=false：模板里根本没配这个键（调用方据此决定是否兜底，避免改变 vuln-000004 的口径）
//   - configured=true ：配了（值非法时回落内置全量模版编号，并写告警）
func (s *Scanner) pathScanTplIdsFromSpecialRules() ([]int, bool) {
	if s.opt.VulnForm == nil {
		return nil, false
	}
	for _, mr := range s.opt.VulnForm.MatchRules {
		for _, rule := range mr.SpecialRules {
			for key, value := range rule {
				if !strings.EqualFold(strings.TrimSpace(key), "PathScanTplId") {
					continue
				}
				ids := parseIntList(value)
				if len(ids) > 0 {
					return ids, true
				}
				// 配了键但值不合法：明确告警并回落默认编号（静默回落会让用户以为配置生效了）
				conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirScan-02"}, "",
					value, conf.DefaultPathScanTplId)
				return []int{conf.DefaultPathScanTplId}, true
			}
		}
	}
	return nil, false
}

// parseIntList 解析逗号/空格/分号分隔的正整数编号列表（忽略非数字项）
func parseIntList(raw string) []int {
	replacer := strings.NewReplacer(",", " ", "\n", " ", "\r", " ", ";", " ", "，", " ", "/", " ")
	var ids []int
	for _, field := range strings.Fields(replacer.Replace(raw)) {
		n := 0
		ok := true
		for _, c := range field {
			if c < '0' || c > '9' {
				ok = false
				break
			}
			n = n*10 + int(c-'0')
		}
		if ok && n > 0 {
			ids = append(ids, n)
		}
	}
	return dedupeInts(ids)
}

// formatInts 编号列表转可读文本（日志用）
func formatInts(ids []int) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.Itoa(id))
	}
	return strings.Join(parts, ",")
}

// dedupeInts 整数切片去重（保持首次出现顺序）
func dedupeInts(in []int) []int {
	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// loadPathScanTemplatesById 按模版编号（PathScanTemplate.Id）从本地解析目录扫描模版
//
// 与 loadPathScanTemplates（按 PathTplIde 文件名）互补：编号是跨语言的绑定点，
// 文件名由控制器按标识符下发，用户改不了名字但可以改编号。
func (s *Scanner) loadPathScanTemplatesById(ids []int) []conf.PathScanTemplate {
	var tpls []conf.PathScanTemplate
	if len(ids) == 0 {
		return tpls
	}
	want := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id > 0 {
			want[id] = true
		}
	}

	dir := conf.PocRootDir() + "/pathScanTemplate"
	allFile, err := T.ListAllFilesByModTime(dir, []string{"*.json"})
	if err != nil {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirScan-03"}, "",
			dir, err)
		return tpls
	}

	for _, filePath := range allFile {
		data, err := T.ReadFile(filePath)
		if err != nil {
			continue
		}
		var tpl conf.PathScanTemplate
		if err := json.Unmarshal(data, &tpl); err != nil {
			continue
		}
		if !want[tpl.Id] {
			continue
		}
		tpls = append(tpls, tpl)
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirScan-04"}, "",
			tpl.Id, tpl.PathTplIde, len(tpl.ConfigPathData.Paths))
	}
	return tpls
}

// pathTplIdes 从 vuln-000004 模板的 RequestConfigs[].AdditionalParams 中读取目录扫描模板标识符
// 支持：JSON 数组（["tpl-1","tpl-2"]）或 逗号/空格/换行分隔的字符串。
func (s *Scanner) pathTplIdes() []string {
	var ides []string
	if s.opt.VulnForm == nil {
		return ides
	}
	for _, rc := range s.opt.VulnForm.RequestConfigs {
		raw := strings.TrimSpace(rc.AdditionalParams)
		if raw == "" {
			continue
		}
		if strings.HasPrefix(raw, "[") {
			var arr []string
			if json.Unmarshal([]byte(raw), &arr) == nil {
				ides = append(ides, arr...)
				continue
			}
		}
		replacer := strings.NewReplacer(",", " ", "\n", " ", "\r", " ", ";", " ")
		ides = append(ides, strings.Fields(replacer.Replace(raw))...)
	}
	return dedupeStrings(ides)
}

// loadPathScanTemplates 从本地读取目录扫描模板文件并解析结构体
// 模板保存路径：scan-poc/<language>/pathScanTemplate/<PathTplIde>.json
func (s *Scanner) loadPathScanTemplates(ides []string) []conf.PathScanTemplate {
	var tpls []conf.PathScanTemplate
	for _, ide := range ides {
		// 防路径穿越：PathTplIde 仅允许字母数字与连字符
		if !conf.IsValidString(ide) {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-07"}, "",
				ide)
			continue
		}
		filePath := conf.PocRootDir() + "/pathScanTemplate/" + ide + ".json"
		data, err := T.ReadFile(filePath)
		if err != nil {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-08"}, "",
				filePath, err)
			continue
		}
		var tpl conf.PathScanTemplate
		if err := json.Unmarshal(data, &tpl); err != nil {
			conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-09"}, "",
				ide, err)
			continue
		}
		tpls = append(tpls, tpl)
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-10"}, "",
			ide, tpl.Name, len(tpl.ConfigPathData.Paths))
	}
	return tpls
}

// dirDictTypesForLang 画像语言 → 允许的字典类型集合（2026-10-24）。
// dir=通用路径、other=其它（始终保留）；语言专属字典按画像收敛——
// PHP 站点没必要打 /WEB-INF/（java），Java 站点没必要打 /wp-admin/（php）。
// 未知语言（""）不过滤（全量字典，保守不漏）。
func dirDictTypesForLang(lang string) map[string]bool {
	switch lang {
	case "php":
		return map[string]bool{"dir": true, "other": true, "php": true}
	case "java":
		return map[string]bool{"dir": true, "other": true, "java": true, "jsp": true}
	case "aspx":
		return map[string]bool{"dir": true, "other": true, "aspx": true}
	case "asp":
		return map[string]bool{"dir": true, "other": true, "asp": true, "aspx": true}
	default:
		// go/python/ruby 等无专属字典类型：只保留通用 + other
		return map[string]bool{"dir": true, "other": true}
	}
}

// buildDirDictionary 汇总并去重所有模板的目录字典路径（按 ScanDictionary 勾选的字典类型过滤）。
// 2026-10-24 起叠加**画像语言过滤**：任务指纹识别出的语言（或用户指定的 SiteLang，
// 见 WebFingerprintLangOf）收敛字典类型——未开指纹过滤/未识别出语言时不过滤（全量）。
func (s *Scanner) buildDirDictionary(tpls []conf.PathScanTemplate) []string {
	lang := WebFingerprintLangOf(s.opt.TaskIde, webFingerprintDomainFromURL(s.baseURL))
	var langTypes map[string]bool
	var filtered int
	if lang != "" {
		langTypes = dirDictTypesForLang(lang)
	}
	var dict []string
	for _, tpl := range tpls {
		cfg := tpl.ConfigPathData
		// 勾选的字典类型（空=全部）
		dictTypes := make(map[string]bool)
		for _, dt := range cfg.ScanDictionary {
			dictTypes[dt] = true
		}
		for _, p := range cfg.Paths {
			if !p.Selected {
				continue
			}
			if len(dictTypes) > 0 && !dictTypes[p.DictType] {
				continue
			}
			if langTypes != nil && !langTypes[p.DictType] {
				filtered++
				continue
			}
			path := strings.TrimSpace(p.Path)
			if path != "" {
				dict = append(dict, path)
			}
		}
	}
	dict = dedupeStrings(dict)
	if langTypes != nil && filtered > 0 {
		// 画像语言过滤生效：让用户在日志里直接看到"少了多少字典项、为什么少"
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dirBrowse-12"}, "",
			s.baseURL, lang, len(dict))
	}
	return dict
}

// dirScanMode 提取目录扫描模式：recursive=递归子目录 / webRoot=网站根目录（取第一个非空）。
// 2026-10-20：全部为空时回退 **webRoot**（与 GUI/控制器的内置模版默认值一致）。
// 历史模板里 ScanMode 为空即沿用旧版默认；显式选过 recursive 的模板不受影响。
func dirScanMode(tpls []conf.PathScanTemplate) string {
	for _, tpl := range tpls {
		mode := strings.TrimSpace(tpl.ConfigPathData.ScanMode)
		if mode != "" {
			return mode
		}
	}
	return "webRoot"
}

// buildDirBasePaths 根据扫描模式计算基础路径
//   - recursive（递归）：对传入 URL 去掉文件名后逐层生成目录路径并去重
//     如 abc.com/aaa/bbb/index.php → abc.com/ 、abc.com/aaa/ 、abc.com/aaa/bbb/
//   - webRoot（网站根目录）：仅返回站点根
func (s *Scanner) buildDirBasePaths(scanMode, reqURL string) []string {
	u, err := url.Parse(reqURL)
	if err != nil || u.Host == "" {
		return nil
	}
	origin := u.Scheme + "://" + u.Host
	if scanMode == "webRoot" {
		return []string{origin + "/"}
	}

	// recursive：逐层生成目录（跳过带扩展名的最后一段文件名）
	bases := []string{origin + "/"}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	curPath := ""
	for i, part := range parts {
		if strings.TrimSpace(part) == "" {
			continue
		}
		// 最后一段带扩展名（如 index.php）→ 视为文件名，不生成目录
		if i == len(parts)-1 && strings.Contains(part, ".") {
			break
		}
		curPath += "/" + part
		bases = append(bases, origin+curPath+"/")
	}
	return dedupeStrings(bases)
}

// buildDirReq 基于基础请求构造访问指定目录 URL 的 GET 请求
func (s *Scanner) buildDirReq(baseReq *T.HttpRequest, targetURL string) *T.HttpRequest {
	newReq := new(T.HttpRequest)
	*newReq = *baseReq
	newReq.URL = targetURL
	newReq.Method = "GET"
	newReq.PostData = nil
	return newReq
}

// dirListingSignatures 目录列表的强特征（命中即基本确认目录浏览）
var dirListingSignatures = []string{
	"index of /", "index of \"", "directory listing for", "to parent directory",
	"last modified", "name=\"parent", "parent directory</a>",
}

// dirListingComboFeatures 组合特征（单独出现不算，≥3 个同时命中才判定，减少误报）
var dirListingComboFeatures = []string{"parent directory", "last modified", "<a href", "list of files", "[dir]", "folder list"}

// dirListingSignature 判断响应是否为目录列表，并**返回命中的特征词**（2026-10-20）。
//
// 返回特征词是用户要求：目录浏览的判定特征只写在节点代码里，漏洞匹配结果里看不到"到底哪个关键字命中的"，
// 误报多的时候只能改节点代码重新发布才能调；把特征词写进结果（SensitiveKeywords）后，
// GUI 匹配结果页可直接看到，调优（增删特征词）也有了依据。
//
// 返回：命中则 (特征词, true)；组合特征命中时返回 "combo:<命中的特征词列表>"。
func dirListingSignature(body string) (string, bool) {
	lower := strings.ToLower(body)
	for _, sig := range dirListingSignatures {
		if strings.Contains(lower, sig) {
			return sig, true
		}
	}
	// 组合特征：父目录链接 + 修改时间 + 大量 <a href 链接等
	hit := make([]string, 0, len(dirListingComboFeatures))
	for _, sig := range dirListingComboFeatures {
		if strings.Contains(lower, sig) {
			hit = append(hit, sig)
		}
	}
	if len(hit) >= 3 {
		return "combo:" + strings.Join(hit, "+"), true
	}
	return "", false
}

// vulnIde 本次扫描的漏洞 ID（探测去重键要用；模板缺失时返回空串，去重退化为"不去重"）
func (s *Scanner) vulnIde() string {
	if s.opt.VulnForm == nil {
		return ""
	}
	return s.opt.VulnForm.VulnIde
}

// dirProbeHeaders 目录探测的认证上下文（用于探测去重键）：Cookie + Authorization。
// 目录探测请求复用基础请求的头，这里把它们摊平成 map 供 authContextFingerprint 提取。
func (s *Scanner) dirProbeHeaders(baseReq *T.HttpRequest) map[string]string {
	if baseReq == nil {
		return nil
	}
	headers := common.ParseHeaders(baseReq.Headers)
	if headers == nil {
		headers = make(map[string]string, 1)
	}
	if baseReq.Cookie != "" {
		headers["Cookie"] = baseReq.Cookie
	}
	return headers
}
