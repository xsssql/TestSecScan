package confType

import (
	"sort"
	"time"
)

// VulnLangText 单个语言的展示文本块（多语言 POC 的"语言块"，2026-09-27 单文件多语言改造）
// 一个 POC 的语言相关文本（名称/描述/修复建议/受影响产品）按语言码聚合在 VulnFormYaml.Languages，
// 语言无关字段（等级/请求包/匹配规则等）留在 VulnFormYaml 顶层。
// ⚠️ 与 TestSecController/config/VulnListType.go **逐字镜像**（跨端协议结构体）。
type VulnLangText struct {
	Name             string `json:"Name" yaml:"Name"`                         // 漏洞名称 (如: CVE-2024-1234 远程代码执行)
	Description      string `json:"Description" yaml:"Description"`           // 漏洞详细描述
	Solution         string `json:"Solution" yaml:"Solution"`                 // 修复建议/解决方案
	AffectedProducts string `json:"AffectedProducts" yaml:"AffectedProducts"` // 受影响产品/版本列表
}

// IsEmpty 语言块是否全部为空（空=该语言未翻译，读取时按回退链取其他语言）
func (t VulnLangText) IsEmpty() bool {
	return t.Name == "" && t.Description == "" && t.Solution == "" && t.AffectedProducts == ""
}

// VulnFormYaml 漏洞模版主结构体
// 对应前端 EMPTY_VULN_FORM，用于定义一个漏洞的完整配置、元数据及检测逻辑
//
// 多语言约定（2026-09-27 单文件多语言改造，与控制器同口径）：
//   - 语言相关文本（Name/Description/Solution/AffectedProducts）唯一事实源是
//     Languages[语言码]，控制器下发的 YAML 与协议传输都只认 Languages + DefaultLanguage；
//   - 顶层平面字段是**运行时解析字段**：解析 POC 后由 NormalizeMultiLang 统一回填为
//     DefaultLanguage 语言的文本；命中上报时 VulnerabilityDetail 携带全语言快照（Languages），
//     GUI 按查看者界面语言渲染；
//   - 取指定语言的文本一律走 LangText(lang)（回退链：指定语言 → DefaultLanguage → 任一非空语言）。
type VulnFormYaml struct {
	Checked       bool   `json:"Checked"  yaml:"Checked"`             //勾选状态
	Id            int    `json:"Id"  yaml:"Id"`                       // 数字编号临时
	VulnIde       string `json:"VulnIde"   yaml:"VulnIde"`            // 内部唯一 ID (UUID/数据库主键)
	Name          string `json:"Name"   yaml:"Name"`                  // 运行时解析字段=DefaultLanguage 语言的漏洞名称（唯一事实源在 Languages）
	CVEId         string `json:"CVEId"  yaml:"CVEId"`                 // 漏洞编号 (自定义编号或 CVE ID)
	PrivilegeVuln int    `json:"PrivilegeVuln"  yaml:"PrivilegeVuln"` // 特权漏洞 1=特权漏洞 0=普通漏洞，特权漏洞为扫描节点内置漏洞
	// ScanCategory 扫描类别（2026-10-24）：web=Web 漏洞模板（默认） host=主机漏洞模板（主机扫描执行器消费，
	// 模板启停联动弱口令尝试）。⚠️ 三端镜像：TestSecController/config/VulnListType.go；计入 PocFingerprintOf。
	ScanCategory   string          `json:"ScanCategory"  yaml:"ScanCategory"`     // 扫描类别 web/host（空=web）
	// DetectMethod 检测方式（2026-11-01）：real-poc=真实 POC 探测（缺省）/ version-fingerprint=版本指纹检测
	// （仅凭响应头版本号判定，无实弹验证）。空值/未知值按 real-poc 兜底（NormalizeDetectMethod）。
	// ⚠️ 三端镜像：TestSecController/config/VulnListType.go；计入 PocFingerprintOf。
	DetectMethod   string          `json:"DetectMethod,omitempty"  yaml:"DetectMethod,omitempty"` // 检测方式 real-poc/version-fingerprint（空=real-poc）
	Enabled        bool            `json:"Enabled"  yaml:"Enabled"`               // 是否启用 (扫描时是否加载此规则)
	Level          string          `json:"Level"  yaml:"Level"`                   // 危险等级 (low, medium, high, critical)
	RequestConfigs []RequestConfig `json:"RequestConfigs"  yaml:"RequestConfigs"` // 请求包序列 (有序排列的探测步骤)
	MatchRules     []MatchRule     `json:"MatchRules"  yaml:"MatchRules"`         // 匹配逻辑 (POC 核心验证规则)
	TestDepth      string          `json:"TestDepth"  yaml:"TestDepth"`           // 测试深度 single-domain=域名扫描 single-dir=目录扫描 pack=完整包参数替换
	Verification   string          `json:"Verification"  yaml:"Verification"`     // 验证状态 (unverified-未验证, verified-已验证)
	Confidence     int             `json:"Confidence"  yaml:"Confidence"`         // 置信度/可信度 (1-100)，代表漏洞的可信度
	Author         string          `json:"Author"  yaml:"Author"`                 // 规则编写者
	CweId          string          `json:"CweId"  yaml:"CweId"`                   // CWE 编号 (通用缺陷枚举)
	CvssScore      string          `json:"CvssScore"  yaml:"CvssScore"`           // CVSS 评分 (0.0 - 10.0)
	Fingerprint    string          `json:"Fingerprint"  yaml:"Fingerprint"`       // 关联指纹 (该漏洞相关的组件指纹)
	// Lang/Tech/Tags/TagStatus/TagSource 适用性标签（2026-10-22 网站指纹与 POC 智能过滤）：
	//   Lang      适用语言（php/asp/aspx/java/nodejs/python/ruby/go/perl/rust/all），空=未限制
	//   Tech      适用技术栈/框架/CMS/OA/服务器（wordpress/thinkphp/spring/nginx...），空=未限制
	//   Tags      自由标签（只用于搜索/展示，不参与过滤）
	//   TagStatus untagged=未标注(默认对所有站点生效) / auto / ai / manual / reviewed
	//   TagSource 标注来源（fingerprint/url/name/ai/manual 等，排障用）
	// ⚠️ 与 TestSecController/config/VulnListType.go 逐字镜像；并须计入 PocFingerprintOf。
	Lang             []string                `json:"Lang,omitempty" yaml:"Lang,omitempty"`           // 适用语言
	Tech             []string                `json:"Tech,omitempty" yaml:"Tech,omitempty"`           // 适用框架/组件/服务器
	Tags             []string                `json:"Tags,omitempty" yaml:"Tags,omitempty"`           // 自由标签（不参与过滤）
	TagStatus        string                  `json:"TagStatus,omitempty" yaml:"TagStatus,omitempty"` // 标注状态
	TagSource        string                  `json:"TagSource,omitempty" yaml:"TagSource,omitempty"` // 标注来源
	CvssVector       string                  `json:"CvssVector"  yaml:"CvssVector"`                  // CVSS 向量字符串
	AffectedProducts string                  `json:"AffectedProducts"  yaml:"AffectedProducts"`      // 运行时解析字段=DefaultLanguage 语言的受影响产品（唯一事实源在 Languages）
	Description      string                  `json:"Description"  yaml:"Description"`                // 运行时解析字段=DefaultLanguage 语言的漏洞描述（唯一事实源在 Languages）
	Solution         string                  `json:"Solution"  yaml:"Solution"`                      // 运行时解析字段=DefaultLanguage 语言的修复建议（唯一事实源在 Languages）
	DefaultLanguage  string                  `json:"DefaultLanguage"  yaml:"DefaultLanguage"`        // 基准语言（Languages 文本缺失时的回退语言；空按 cn 处理）
	Languages        map[string]VulnLangText `json:"Languages"  yaml:"Languages"`                    // 多语言文本块（键=语言码 cn/en/...，值=该语言的名称/描述/修复建议/受影响产品）
	AddTime          time.Time               `json:"AddTime"  yaml:"AddTime"`                        //漏洞添加时间
	References       string                  `json:"References"  yaml:"References"`                  // 参考链接 (URL)
	PocType          string                  `json:"PocType"  yaml:"PocType"`                        // POC 类型: "yaml"=YAML模板(默认) "go"=Go热加载插件 "wasm"=WASM模板
	GoSource         string                  `json:"GoSource,omitempty"  yaml:"-"`                   // Go POC 源码（运行时传输，不持久化到 yaml 文件；Go POC 源码存于 poc/go/<VulnIde>.go）
	WasmDirPath      string                  `json:"WasmDirPath,omitempty"  yaml:"-"`                // WASM POC 磁盘目录（poc/wasm/<VulnIde>/）
	SignStatus       string                  `json:"SignStatus"  yaml:"-"`                           // WASM 签名状态: verified / verify_failed / unsigned / no_signature
	SignSource       string                  `json:"SignSource"  yaml:"-"`                           // WASM 签名来源: official / private
	TestConfig       TestConfig              `json:"TestConfig"  yaml:"TestConfig"`                  // 验证调试配置 (用于测试界面)
	PocNum           int                     `json:"PocNum"  yaml:"PocNum"`                          //POC数量
	SearchText       string                  `json:"SearchText"  yaml:"SearchText"`                  //搜索的时候关键字拼接内容,内容不写入Yaml模版,启动是拼接,已统一转换为小写
	Hash             string                  `json:"Hash" yaml:"Hash"`
	// 主机漏洞模板（2026-10-24）：ScanCategory=host 且 HostProbe 非空即组件模板（主机扫描执行器消费）；
	// 探针/规则变更计入 PocFingerprintOf。⚠️ 三端镜像：TestSecController/config/VulnListType.go。
	HostProbe *HostProbe     `json:"HostProbe,omitempty" yaml:"HostProbe,omitempty"` // 组件协议解析探针（多轮发包步骤链）
	HostRules []HostVulnRule `json:"HostRules,omitempty" yaml:"HostRules,omitempty"` // 组件 CVE 版本区间规则
}

// PocLangFallback 缺省基准语言（内置库/历史模版均为中文，未显式声明 DefaultLanguage 时按 cn 处理）
const PocLangFallback = "cn"

// DetectMethod 取值常量（2026-11-01）：检测方式枚举。空值/未知值一律兜底为 DetectMethodRealPoc。
// ⚠️ 与 TestSecController/config/VulnListType.go 保持一致（跨端镜像）。
const (
	DetectMethodRealPoc            = "real-poc"          // 真实 POC 探测（缺省）：实弹请求 + 匹配规则验证
	DetectMethodVersionFingerprint = "version-fingerprint" // 版本指纹检测：仅凭响应头/指纹中的版本号判定，无实弹验证
)

// NormalizeDetectMethod 检测方式兜底：空值/未知值归一为 real-poc（旧模板/旧协议数据兼容）。
// ⚠️ 与 TestSecController/config/VulnListType.go 的同名方法保持逻辑逐字一致（跨端镜像）。
func (f *VulnFormYaml) NormalizeDetectMethod() {
	if f.DetectMethod != DetectMethodRealPoc && f.DetectMethod != DetectMethodVersionFingerprint {
		f.DetectMethod = DetectMethodRealPoc
	}
}

// NormalizeScanCategory 扫描类别兜底：空值归一为 web（旧模板/旧协议数据兼容）。
// ⚠️ 与 TestSecController/config/VulnListType.go 的同名方法保持逻辑逐字一致（跨端镜像）。
func (f *VulnFormYaml) NormalizeScanCategory() {
	if f.ScanCategory == "" {
		f.ScanCategory = ScanCategoryWeb
	}
}

// NormalizeMultiLang 多语言字段规范化（解析 POC 后调用一次）：
//  1. DefaultLanguage 为空 → cn；
//  2. Languages 为空且平面文本字段有值 → 旧版单语言模版兼容：平面字段迁入 Languages[DefaultLanguage]；
//  3. 平面字段统一回填为 DefaultLanguage 语言的文本（命中上报平面字段/日志的取值口径）。
//
// ⚠️ 与 TestSecController/config/VulnListType.go 的同名方法保持逻辑逐字一致（跨端镜像）。
func (f *VulnFormYaml) NormalizeMultiLang() {
	if f.DefaultLanguage == "" {
		f.DefaultLanguage = PocLangFallback
	}
	if f.Languages == nil {
		f.Languages = make(map[string]VulnLangText)
	}
	if len(f.Languages) == 0 {
		if f.Name != "" || f.Description != "" || f.Solution != "" || f.AffectedProducts != "" {
			f.Languages[f.DefaultLanguage] = VulnLangText{
				Name:             f.Name,
				Description:      f.Description,
				Solution:         f.Solution,
				AffectedProducts: f.AffectedProducts,
			}
		}
	}
	lt := f.LangText(f.DefaultLanguage)
	f.Name = lt.Name
	f.Description = lt.Description
	f.Solution = lt.Solution
	f.AffectedProducts = lt.AffectedProducts
}

// LangText 取指定语言的文本块，回退链：指定语言 → DefaultLanguage → 任一非空语言（按语言码排序）
// → 最后回退运行时平面字段（Languages 整体为空的极端兜底）。
// ⚠️ 与 TestSecController/config/VulnListType.go 的同名方法保持逻辑逐字一致（跨端镜像）。
func (f *VulnFormYaml) LangText(lang string) VulnLangText {
	if lang != "" {
		if lt, ok := f.Languages[lang]; ok && !lt.IsEmpty() {
			return lt
		}
	}
	if f.DefaultLanguage != "" {
		if lt, ok := f.Languages[f.DefaultLanguage]; ok && !lt.IsEmpty() {
			return lt
		}
	}
	for _, code := range f.SortedLangCodes() {
		if lt := f.Languages[code]; !lt.IsEmpty() {
			return lt
		}
	}
	return VulnLangText{Name: f.Name, Description: f.Description, Solution: f.Solution, AffectedProducts: f.AffectedProducts}
}

// SortedLangCodes 返回按语言码排序的语言清单（指纹计算/确定性遍历用）
// ⚠️ 与 TestSecController/config/VulnListType.go 的同名方法保持逻辑逐字一致（跨端镜像）。
func (f *VulnFormYaml) SortedLangCodes() []string {
	codes := make([]string, 0, len(f.Languages))
	for code := range f.Languages {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

// RequestConfig 单个 HTTP 请求包的详细配置
type RequestConfig struct {
	Method           string `json:"Method"  yaml:"Method"`                     // HTTP 方法 (GET, POST, CUSTOM 等)
	Url              string `json:"Url"  yaml:"Url"`                           // 请求路径 (支持变量如 {{BaseURL}})
	Headers          string `json:"Headers"  yaml:"Headers"`                   // 附加的 HTTP 协议头 (多行字符串)
	PostData         string `json:"PostData"  yaml:"PostData"`                 // POST 提交的数据体 (Body)
	AdditionalParams string `json:"AdditionalParams"  yaml:"AdditionalParams"` // 扫描引擎专用的附加参数 定义变量
	Remark           string `json:"Remark"  yaml:"Remark"`                     // 此请求包的用途备注 (如: 第一步获取 Cookie)

	// ExecuteCondition POC执行条件（本请求步骤执行前判断，不满足则跳过/终止本POC）
	// 支持函数检测语法：{isJson}==true AND {GetJson(user)}!=null 或 {{isPost}}==true
	// 也支持引用前面请求步骤的响应：{GetRespStatus(0)}==200（第0个请求是否返回200）
	ExecuteCondition string `json:"ExecuteCondition"  yaml:"ExecuteCondition"` // POC执行条件

	// ── payload 列表枚举（2026-09-20 新增：让 yaml 模板具备"批量替换试 payload"的能力）──
	// Payloads 非空时，本步骤**按每个 payload 各执行一次**（其余步骤只执行一次）：
	// 每次执行前把 payload 绑定到 PayloadVar 指定的变量（默认 payload），
	// 模板里用 $payload 引用（Url/Headers/PostData/AdditionalParams 均可）。
	// 匹配判定**逐 payload 进行**：任一个 payload 命中即判定本 POC 命中，
	// 命中详情记录该 payload 与那一次的真实请求/响应（供证据留存）。
	Payloads      []string `json:"Payloads,omitempty"  yaml:"Payloads,omitempty"`
	PayloadVar    string   `json:"PayloadVar,omitempty"  yaml:"PayloadVar,omitempty"`       // 绑定变量名（默认 payload）
	PayloadNoStop bool     `json:"PayloadNoStop,omitempty"  yaml:"PayloadNoStop,omitempty"` // true=命中后仍继续跑完所有 payload（默认命中即停，省请求）

	// ── payload 判定提示（2026-12-14，与控制器 config/VulnListType.go 逐字镜像）──
	// 记录“这个 POC 凭什么判定命中”的可读提示（扫描结果→漏洞详情→命中内容高亮 展示）。
	// 默认不限步骤：任意步骤声明即可；Kind 为空时按旧模板自动生成提示（不依赖本字段）。
	PayloadJudgeKind string `json:"PayloadJudgeKind,omitempty"  yaml:"PayloadJudgeKind,omitempty"` // 判定原理：rce/traversal/xss/ssrf/sqli/upload/oob/deserialize/custom
	PayloadJudgeHint string `json:"PayloadJudgeHint,omitempty"  yaml:"PayloadJudgeHint,omitempty"` // 自定义判定原理名称（仅 Kind=custom 生效）
	PayloadJudgeItem string `json:"PayloadJudgeItem,omitempty"  yaml:"PayloadJudgeItem,omitempty"`
	// ── 原始报文 + 复用连接（2026-12-26，HTTP 请求走私等需要按字节直发畸形/粘包报文的检测）──
	// Unsafe=true：本步骤按**原始报文**发送——PostData 里写完整请求原文（请求行 + 头 + 空行 + 体，
	// 仍走模板渲染，可用 {{BaseURL}}/{{randAlpha:8}} 等），引擎不经 HTTP 客户端规范化，原字节写入 TCP；
	// 响应为"同一连接上收到的全部内容"（含被走私出来的后续响应），Body 即原始字节流，供匹配规则用
	// regex/contains 判定（如统计状态行个数、查找走私标记路径）。⚠️ 与控制器 config/VulnListType.go 逐字镜像。
	Unsafe bool `json:"Unsafe,omitempty"  yaml:"Unsafe,omitempty"`
	// ReuseConn 连接复用方式：""（默认）= 本步骤新开一条连接；"reuse" = 复用**上一个原始报文步骤**的连接
	//（同一条 TCP 连接上连续写入，用于"先发走私探测包、再发正常请求观察是否拿到走私响应"的两步检测）。
	ReuseConn string `json:"ReuseConn,omitempty"  yaml:"ReuseConn,omitempty"`
 // 判定关键片段（只写关键部分；支持 $var / {{fn}} 变量绑定，渲染口径与请求 URL 一致）
}

// MatchRule POC 检测规则逻辑
type MatchRule struct {
	MatchType        string `json:"MatchType"  yaml:"MatchType,omitempty"`                                   // 匹配类型 (text: 文本, regex: 正则, hex: 十六进制, xss: HTML DOM 可执行上下文判断)
	ResponseIndex    int    `json:"ResponseIndex"  yaml:"ResponseIndex"`                           // 目标包索引 (-100: 匹配所有数据包, -1: 最后一个, 0..n: 指定第几个数据包)
	Target           string `json:"Target"  yaml:"Target"`                                         // 匹配部位 (body, header, status, req_url 等)
	Condition        string `json:"Condition"  yaml:"Condition"`                                   // 判定条件 (contains, equals, not_contains 等)
	Content          string `json:"Content"  yaml:"Content"`                                       // 期望匹配的内容或表达式 (对比值)
	Logic            string `json:"Logic"  yaml:"Logic"`                                           // 规则间逻辑 (and: 必须满足, or: 满足其一即可) 逻辑为第一个数组和第二和数组进行and或者or比较
	AdditionalParams string `json:"AdditionalParams,omitempty"  yaml:"AdditionalParams,omitempty"` // 特定参数  定义变量

	// ── 文本匹配大小写 / 返回包类型（2026-10-29，与控制器 config/VulnListType.go 镜像）──
	// CaseSensitive 仅 MatchType=text 生效：false（默认）= 不区分大小写，true = 区分。
	// 旧 YAML 没有该键 → false（不区分）；omitempty 保证零值不写回文件。
	CaseSensitive bool `json:"CaseSensitive,omitempty"  yaml:"CaseSensitive,omitempty"`
	// ResponseType 返回包类型要求：""（默认）= 不判断；json/html/binary。
	// 只对依赖响应包的判据生效（text/regex/hex/status/默认）；time/oob/expr/similarity 忽略。
	ResponseType string `json:"ResponseType,omitempty"  yaml:"ResponseType,omitempty"`

	// ── 耗时比对（2026-09-20 新增基线比对；2026-10-16 起阈值可由"对比值"决定）──
	// 用法：MatchType="time"，阈值（毫秒）取自**渲染后的 Content（对比值）**，为空/非数字时
	// 回退 DeltaMs（存量模板把阈值写在 DeltaMs 里，两种写法都支持）：
	//   Condition="gt_baseline"（默认）：目标步骤(ResponseIndex) 耗时 ≥ 基线步骤(BaselineIndex) 耗时 + 阈值
	//   Condition="lt_baseline"        ：目标步骤耗时 + 阈值 ≤ 基线步骤耗时（反向：耗时反而更短）
	//   Condition="gt_ms" / "lt_ms"    ：与**固定毫秒数**（对比值）比：耗时 ≥ 阈值 / 耗时 ≤ 阈值
	//                                    （单步 POC 或无"未注入的正常请求"可当基线时用；无可用阈值则不判定）
	// BaselineIndex 语义同 ResponseIndex（-100 不使用；通常填"未注入的正常请求"那一步的索引）。
	// 为什么要基线：绝对阈值（如"耗时>3000ms"）在慢网络上必误报、在快网络上易漏报；
	// 用同一次扫描里"未注入请求"的实测耗时作基线可自适应目标与网络。
	BaselineIndex int `json:"BaselineIndex,omitempty"  yaml:"BaselineIndex,omitempty"` // 耗时基线步骤索引
	DeltaMs       int `json:"DeltaMs,omitempty"  yaml:"DeltaMs,omitempty"`             // 允许的额外耗时（毫秒；对比值缺失时的回退）

	// ── 相似度比对（2026-10-22 新增：两个响应包的差异判定）──
	// 用法：MatchType="similarity"，把目标步骤(ResponseIndex)与基线步骤(BaselineIndex)的
	// **响应内容**做相似度比对（Target 决定比 body/header/all 等，默认 body）。
	// 典型场景：正常访问 vs 加 XFF/X-Client-IP 等绕过头访问，响应差异大 ⇒ 绕过生效。
	// Threshold 同样取自**渲染后的 Content（对比值）**，单位百分比（"30" / "30%" / "0.3" 均表示 30%）：
	//   Condition="similarity_lt"（默认）：相似度 < 阈值 ⇒ 命中（"差异足够大"）
	//   Condition="similarity_gt"        ：相似度 > 阈值 ⇒ 命中（"两包基本一致"）
	// BaselineIndex 与耗时比对共用（语义相同：通常填"未注入/未绕过"的正常请求那一步）。
	// ⚠️ 判定实现见 TestSecScanClient/scanVuln/matcher.go 的 matchSimilarityEvidence。
	// ⚠️ 与 TestSecController/config/VulnListType.go **逐字镜像**（跨端协议结构体；无新增字段）。

	// ── 反连（OOB）判定（2026-09-20 新增：无回显漏洞的判定能力）──
	// 用法：MatchType="oob"，命中条件 = 本次模版执行的反连 token 收到了回连。
	// 反连域名在模板里用 $oobDomain（或 {{oobDomain}}）引用；判定顺序：
	//   ① 平台可达 → 查全局命中记录（控制器 WS 实时推送，通常 3~5 秒到达）；
	//   ② 平台不可达/离线（内网）→ v{token}.{root} 的 oracle 校验
	//      （应答 10.10.10.2 = 服务端 2 分钟内见过该 token，是服务端侧强证据）；
	//   ③ 都不成立 → 判否，模板可用 MatchType="time" 的延时规则兜底（Logic: or 串联）。
	// OobWaitMs 是等待回连的毫秒数（0 = 默认 5000；慢速链路/多级转发可调 10000~15000）。
	// ⚠️ 与 TestSecController/config/VulnListType.go **逐字镜像**（跨端协议结构体）。
	OobWaitMs int `json:"OobWaitMs,omitempty"  yaml:"OobWaitMs,omitempty"` // 等待回连的毫秒数（0=默认 5000）

	// SpecialRules 专项漏洞规则（键值对形式，字段可自定义）
	// 格式：{{key}}:{{value}} 以英文逗号分隔组成一行，多行为多条规则。
	// 例：{{match}}:{{keyword}},{{location}}:{{body}},{{keyword}}:{{pass\r\nemail}}
	// 用于全局敏感信息检测（vuln-000007）等需要自定义字段的专项漏洞，各漏洞可定义自己的字段。
	SpecialRules []SpecialRule `json:"SpecialRules"  yaml:"SpecialRules"` // 专项漏洞规则列表

	// Remark 规则用途备注（可选）。2025-12-15 起 yaml 引擎严格解码本结构，
	// cve/vuln-yh-* 等模版在 MatchRules 里写了 Remark 说明判据；缺这个字段会让整份模版
	// 解析失败（"field Remark not found in type config.MatchRule"），故补为可选字段。
	// ⚠️ 与 TestSecScanClient/confType/VulnListType.go 逐字镜像。
	Remark string `json:"Remark,omitempty"  yaml:"Remark,omitempty"`
}

// SpecialRule 专项漏洞规则（键值对，字段灵活可自定义）
// 一条规则是一个 key→value 的映射；敏感信息检测等专项漏洞从规则中读取 match/location/keyword/describe 等键。
// 值的转义约定：\r 表示回车、\n 表示换行、0x 开头表示十六进制字节（用于包含英文逗号等特殊字符的数据）。
type SpecialRule map[string]string

// TestConfig 漏洞验证调试器的即时配置
// 主要用于前端“测试验证”功能，不一定持久化到漏洞库
type TestConfig struct {
	RequestSource string `json:"RequestSource"  yaml:"RequestSource"` // 请求数据来源 (original: 原始流, custom: 自定义)
	ForceHttps    bool   `json:"ForceHttps"  yaml:"ForceHttps"`       // 是否强制使用 HTTPS 协议
	EngineNode    string `json:"EngineNode"  yaml:"EngineNode"`       // 指定执行测试的引擎节点 ID
	RequestData   string `json:"RequestData"  yaml:"RequestData"`     // 调试发送的原始请求报文 (Raw Request)
	ResponseData  string `json:"ResponseData"  yaml:"ResponseData"`   // 调试接收的原始响应报文 (Raw Response)
}
