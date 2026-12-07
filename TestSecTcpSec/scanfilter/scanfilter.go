// Package scanfilter 提供「全局扫描过滤规则」的统一数据模型与匹配引擎。
//
// 2026-09-21 新增：扫描前门禁（gate）。动机是「大批量扫描把可能导致入库脏数据的请求
// （插入/删除/导入/修改类 URL、文件上传包、POST 体里带 SQL 语句的包）也扫了」，
// 造成数据库里出现大量测试脏数据。规则由 GUI「内置插件配置 > 全局扫描过滤规则」维护，
// 存放在控制器并随任务扫描下发，命中即跳过（默认动作 skip）。
//
// 【为什么放在共享模块】
// 控制器 / 扫描节点 / AiAgent 三端的 go.mod 都依赖 TestSecTcpSec，因此规则结构、
// 默认规则清单、匹配语义只有这一份实现——刻意避免"三端各写一份"导致的语义漂移
// （仓库里 AutoCrawl 的域名范围匹配与控制器 common.MatchTarget 就是历史镜像对，
// 需要靠注释互相提醒，这里不再重复那种做法）。
//
// 【无规则即放行】
// Config.Enabled=false 或 Rules 为空时，Blocked 一律返回 false：门禁不做任何拦截，
// 与"未配置该功能"的历史行为完全一致。
package scanfilter

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// 匹配目标（规则在请求的哪一部分上匹配）
const (
	TargetURL    = "url"    // 请求 URL（含 query）
	TargetBody   = "body"   // 请求体
	TargetHeader = "header" // 请求头原文
	TargetMethod = "method" // 请求方法（GET/POST/...）
	TargetAny    = "any"    // 上述全部拼接后匹配
	// TargetResponse / TargetResponseHeader 只对【被动流量】有意义（2026-09-21 新增）：
	// 逐请求门禁（发包前）手上没有响应，因此这两个目标在 Blocked/Match 里永不命中；
	// 它们只在 FilterFlows（任务级过滤，见下）里参与判定。
	TargetResponse       = "response"       // 响应体
	TargetResponseHeader = "responseheader" // 响应头原文
)

// 匹配方式
const (
	MatchContains  = "contains"  // 包含（大小写不敏感）
	MatchRegex     = "regex"     // 正则（Go regexp 语义，需要忽略大小写请自带 (?i)）
	MatchPrefix    = "prefix"    // 前缀（大小写不敏感）
	MatchSuffix    = "suffix"    // 后缀（大小写不敏感）
	MatchEquals    = "equals"    // 完全相等（大小写不敏感）
	MatchMultipart = "multipart" // 文件上传数据包（multipart/form-data 且带 filename）
	// MatchLink 写链接枚举（2026-09-21 新增）：只在【任务级过滤】FilterFlows 里生效。
	//
	// 语义：从响应包（HTML/JS 文本）里抽出链接，凡是「链接锚文本或 href 命中 Pattern」的，
	// 判定为写操作链接；再在**整个任务的全部链接**里找出与它相似的链接，一并剔除。
	// 典型场景：返回的 HTML 里有个"清除缓存"按钮 → 抽出它的 href → 把任务里所有
	// /admin/clear*、/admin/purge 之类的相似链接一起剔出扫描目标。
	MatchLink = "link"
)

// 命中动作
const (
	ActionSkip = "skip" // 跳过该请求（门禁默认动作）
	ActionLog  = "log"  // 仅记录日志，不跳过（用于"想观测但不敢拦"的规则）
)

// 规则分类
//
// 2026-09-21（内置规则扩充）：按"会对目标数据产生什么副作用"把写类场景拆细，
// GUI 的分类下拉与表格徽章据此展示用户可理解的业务场景。
//
//	create  新增/创建数据（新增、添加、新建、保存、提交、注册、导入）
//	delete  删除数据（删除、移除、下架、卸载、注销）
//	clear   清空/清除/重置（清空、清除、重置、格式化、复原默认）
//	modify  修改/编辑数据（修改、编辑、更新、变更、重命名、替换）
//	recycle 回收站/还原（回收站、还原、恢复、撤销、回滚）
//	upload  文件上传/导入
//	sql     SQL 语句（DML/DDL 特征）
//	write   其它写操作（写方法、方法重写头）——历史分类名，保留以兼容已落盘规则
//	custom  用户自定义
const (
	CategoryWrite   = "write"   // 其它写操作（写方法/方法重写头）
	CategoryCreate  = "create"  // 新增/创建数据
	CategoryDelete  = "delete"  // 删除数据
	CategoryClear   = "clear"   // 清空/清除/重置
	CategoryModify  = "modify"  // 修改/编辑数据
	CategoryRecycle = "recycle" // 回收站/还原/恢复
	CategoryUpload  = "upload"  // 文件上传
	CategorySQL     = "sql"     // SQL 语句
	CategoryCustom  = "custom"  // 用户自定义
)

// builtinVersion 内置默认规则清单的版本号。
//
// 【为什么要它】规则文件（控制器 CtlConfig/scanFilterRules.json、节点/AiAgent 缓存）一旦
// 落盘就以文件内容为准；升级程序后若不同步刷新内置规则，"新版本内置了更全的关键词"
// 对老用户完全不生效。因此 Config 记录落盘时的内置版本，ReconcileBuiltin 在版本落后时
// 用出厂清单重建【内置】规则（保留用户的启用/禁用选择），用户自建规则原样保留。
//
// 递增时机：任何一次修改 DefaultRules() 之后必须 +1。
// v1 = 2026-09-21 初版（写操作 url/body + SQL + 上传 + 写方法）
// v2 = 2026-09-21 扩充（新增/删除/清空/修改/回收站/上传/拼音链接/方法重写头）
// v3 = 2026-09-21 任务级过滤（响应包目标 + 写链接枚举 + 状态变更类关键词）
const builtinVersion = 3

// BuiltinVersion 返回当前出厂内置规则版本（供规则文件登记与测试断言）
func BuiltinVersion() int { return builtinVersion }

// Rule 一条全局扫描过滤规则。
type Rule struct {
	Id        string `json:"Id"`        // 规则唯一 Id（内置规则形如 bf-xxx，自定义规则为随机 Id）
	NameKey   string `json:"NameKey"`   // 内置规则名称的语言键（GUI 用 $t(NameKey) 渲染；为空时用 Name）
	Name      string `json:"Name"`      // 规则名称（用户自定义规则填写）
	Category  string `json:"Category"`  // 分类：write/upload/sql/custom
	Enabled   bool   `json:"Enabled"`   // 启用/禁用
	Target    string `json:"Target"`    // 匹配目标：url/body/header/method/any
	MatchType string `json:"MatchType"` // 匹配方式：contains/regex/prefix/suffix/equals/multipart
	Pattern   string `json:"Pattern"`   // 匹配内容；支持多行（每行一条，任一命中即算命中）；multipart 时留空
	Action    string `json:"Action"`    // 命中动作：skip/log
	Builtin   bool   `json:"Builtin"`   // 是否内置默认规则（内置规则允许禁用，不允许被"恢复默认"之外的方式改语义）
	Remark    string `json:"Remark"`    // 备注
	// I18n 规则名称的多语言翻译（2026-10-11 新增，GUI「编辑过滤规则」的语言切换）。
	//
	// 存储约定与「代码审计规则」的 I18n 列逐字一致：**中文=基准语言**，名称存上面的 Name 字段；
	// 其它语言存本字段的 JSON：`{"name":{"en":"…","ja":"…"}}`（顶层键=字段，二级键=语言码，
	// 语言码与「关于 → 软件语言」同一套）。GUI 列表按当前软件语言取用，未翻译回落 Name/NameKey。
	//
	// 控制器 / 扫描节点 / AiAgent 三端**只透传不解析**（展示侧在 GUI），因此这里不放结构体，
	// 避免共享模块依赖具体语言码。normalizeRuleI18n 负责规范化（丢空白值、紧凑重排），
	// 保证同内容不同书写形式的指纹稳定。
	I18n string `json:"I18n,omitempty"`
	// Cloud / CloudSame 是**只读的展示标记**（2026-10-11 新增），仅由控制器在回显给 GUI 时
	// 按云端归档缓存回填，供「内置插件配置 > 全局扫描过滤规则」的「来源」列渲染胶囊：
	//
	//	Cloud=true, CloudSame=true  云端归档存在该规则且内容完全一致 → 显示「本地、云端」
	//	Cloud=true, CloudSame=false 云端归档存在同语义键规则但内容有差异 → 显示「本地」+「云端(有差异)」
	//	Cloud=false                 仅本地存在 → 显示「本地」
	//
	// 【绝不落盘/绝不参与指纹】Normalize 会强制清零这两个字段，且带 omitempty；
	// 回填发生在 GetScanFilter() 返回的**深拷贝**上（见 common.scanFilterConfigForGui），
	// 改不到内存权威源与 CtlConfig/scanFilterRules.json。
	Cloud     bool `json:"Cloud,omitempty"`
	CloudSame bool `json:"CloudSame,omitempty"`
}

// Config 全局扫描过滤规则配置（控制器持久化到 CtlConfig/scanFilterRules.json）。
type Config struct {
	Enabled        bool   `json:"Enabled"`        // 总开关：关闭时全部规则失效（门禁放行一切）
	Version        int    `json:"Version"`        // 配置版本（每次保存自增，仅供人看）
	BuiltinVersion int    `json:"BuiltinVersion"` // 落盘时的内置规则版本（见 builtinVersion）
	UpdateAt       string `json:"UpdateAt"`       // 最近保存时间（YYYY-MM-DD HH:MM:SS）
	RulesHash      string `json:"RulesHash"`      // 规则集指纹（Fingerprint 的结果，随配置下发供节点比对）
	Rules          []Rule `json:"Rules"`          // 规则清单（顺序即匹配优先级）
}

// Ctx 一次待扫描请求的过滤上下文。
//
// Headers 传请求头原文（"Key: Value\r\n" 形式）即可；Body 传请求体原文
// （二进制体传空或尽力而为的字符串均可，multipart 判定只依赖特征子串）。
//
// ResponseHeaders / ResponseBody 只在【被动流量任务级过滤】（FilterFlows）里被填充——
// 逐请求门禁在发包前没有响应可看，那两个字段为空，TargetResponse* 规则自然不命中。
type Ctx struct {
	URL     string
	Method  string
	Headers string
	Body    string

	ResponseHeaders string // 响应头原文（被动流量才有）
	ResponseBody    string // 响应体原文（被动流量才有）
}

// Default 出厂默认配置：总开关打开，装载内置默认规则。
func Default() Config {
	return Config{Enabled: true, Version: 1, BuiltinVersion: builtinVersion, Rules: DefaultRules()}
}

// Empty 无规则配置：门禁放行一切（"未配置"的语义）。
func Empty() Config {
	return Config{Enabled: false, Version: 0, BuiltinVersion: builtinVersion, Rules: nil}
}

// ReconcileBuiltin 用出厂内置规则清单刷新配置里的【内置】规则，用户自建规则原样保留。
//
// 触发条件：配置登记的内置版本落后于当前程序（含从未登记过的 v0 老文件）。
// 版本已一致时直接返回 false —— 这样用户在 GUI 里对内置规则的启用/禁用、以及自建规则
// 的增删改，都能跨重启保留，不会被"每次启动都重置"。
//
// 已存在的内置规则（Id 相同）只保留其 Enabled 选择，其余字段一律取新出厂定义：
// 内置规则的语义归程序所有（见 Rule.Builtin 注释"不允许被恢复默认之外的方式改语义"）。
//
// 返回 true 表示规则集发生了变化，调用方应重新计算指纹并落盘/广播。
func ReconcileBuiltin(c *Config) bool {
	if c == nil || c.BuiltinVersion >= builtinVersion {
		return false
	}
	oldEnabled := make(map[string]bool, len(c.Rules))
	userRules := make([]Rule, 0, len(c.Rules))
	for _, r := range c.Rules {
		if isBuiltinRule(r) {
			oldEnabled[r.Id] = r.Enabled
			continue
		}
		userRules = append(userRules, r)
	}
	fresh := DefaultRules()
	for i := range fresh {
		if enabled, ok := oldEnabled[fresh[i].Id]; ok {
			fresh[i].Enabled = enabled // 用户在内置版本升级前显式禁用过的，继续禁用
		}
	}
	c.BuiltinVersion = builtinVersion
	c.Rules = append(fresh, userRules...)
	Normalize(c)
	return true
}

// isBuiltinRule 判定一条规则是否属于"内置规则"。
//
// 以 Builtin 标志为准；同时兼容早期规则文件里可能漏写该标志的情形——内置规则 Id 统一
// 以 bf- 前缀命名，而 GUI 生成的用户规则用 user-、控制器补 Id 用 auto-，不会撞前缀。
func isBuiltinRule(r Rule) bool {
	return r.Builtin || strings.HasPrefix(r.Id, "bf-")
}

// DefaultRules 内置默认过滤规则清单。
//
// 【覆盖范围】把"会让目标数据发生变化"的请求按业务场景分组，每个场景都同时给中文与英文
// 关键词（两套独立规则，便于用户只关闭其中一套），URL 与请求体两条链路都覆盖：
//
//	新增数据 create   —— 新增/添加/新建/创建/保存/提交/注册/导入 ｜ add/create/new/save/submit/register
//	删除数据 delete   —— 删除/移除/下架/卸载/注销/销毁          ｜ delete/remove/destroy/uninstall/revoke
//	清空清除 clear    —— 清空/清除/重置/格式化/复原默认          ｜ clear/empty/purge/truncate/reset/wipe
//	修改编辑 modify   —— 修改/编辑/更新/变更/重命名/替换/启停/审批 ｜ update/modify/edit/rename/enable/disable/approve
//	回收站   recycle  —— 回收站/还原/恢复/撤销/回滚              ｜ recycle/trash/restore/undo/rollback
//	上传导入 upload   —— 上传/导入/附件 + multipart 数据包       ｜ upload/attachment/multipart/import
//	SQL 语句 sql      —— 写库/改结构 SQL（含 grant/load data 等）
//	写链接   link     —— 任务级：读响应包，枚举"清除/删除/编辑"按钮的链接并扩散到相似链接
//	链接枚举 pinyin   —— 中文系统常见的拼音接口（shanchu/xiugai/...）
//	写方法   write    —— POST/PUT/PATCH/DELETE（仅记录）+ X-HTTP-Method-Override 头（跳过）
//
// 【为什么分中英两条】中文系统与英文系统的接口命名习惯完全不同，拆开后用户能只保留
// 自己需要的那一半；规则名走 NameKey 由 GUI 用当前语言渲染，与关键词语言无关。
//
// 【默认动作】除「写方法」外全部 skip（跳过）。写方法规则默认 ActionLog——把
// POST/PUT/PATCH/DELETE 全部跳过会让正常扫描失效，因此它只用于观测，用户可自行改成 skip。
//
// 【误杀风险与兜底】关键词规则天然偏保守（宁可少扫一点，也不要往目标库里灌脏数据）。
// 全部命中都会在任务日志里留下规则 Id 与请求 URL，用户按日志把误杀的规则禁用即可。
func DefaultRules() []Rule {
	return []Rule{
		// ── ① 新增/创建数据（create）────────────────────────────────────────
		{
			Id: "bf-create-url-cn", NameKey: "ScanFilter.Builtin.CreateUrlCn", Category: CategoryCreate,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: cnCreatePattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-create-url-en", NameKey: "ScanFilter.Builtin.CreateUrlEn", Category: CategoryCreate,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: keywordPattern(enCreateURL...), Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-create-body-cn", NameKey: "ScanFilter.Builtin.CreateBodyCn", Category: CategoryCreate,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: cnCreatePattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-create-body-en", NameKey: "ScanFilter.Builtin.CreateBodyEn", Category: CategoryCreate,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: keywordPattern(enCreateBody...), Action: ActionSkip, Builtin: true,
		},

		// ── ② 删除数据（delete）─────────────────────────────────────────────
		{
			Id: "bf-delete-url-cn", NameKey: "ScanFilter.Builtin.DeleteUrlCn", Category: CategoryDelete,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: cnDeletePattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-delete-url-en", NameKey: "ScanFilter.Builtin.DeleteUrlEn", Category: CategoryDelete,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: keywordPattern(enDeleteURL...), Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-delete-body-cn", NameKey: "ScanFilter.Builtin.DeleteBodyCn", Category: CategoryDelete,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: cnDeletePattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-delete-body-en", NameKey: "ScanFilter.Builtin.DeleteBodyEn", Category: CategoryDelete,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: keywordPattern(enDeleteBody...), Action: ActionSkip, Builtin: true,
		},

		// ── ③ 清空/清除/重置（clear）────────────────────────────────────────
		{
			Id: "bf-clear-url-cn", NameKey: "ScanFilter.Builtin.ClearUrlCn", Category: CategoryClear,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: cnClearPattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-clear-url-en", NameKey: "ScanFilter.Builtin.ClearUrlEn", Category: CategoryClear,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: keywordPattern(enClearURL...), Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-clear-body-cn", NameKey: "ScanFilter.Builtin.ClearBodyCn", Category: CategoryClear,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: cnClearPattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-clear-body-en", NameKey: "ScanFilter.Builtin.ClearBodyEn", Category: CategoryClear,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: keywordPattern(enClearBody...), Action: ActionSkip, Builtin: true,
		},

		// ── ④ 修改/编辑数据（modify）────────────────────────────────────────
		{
			Id: "bf-modify-url-cn", NameKey: "ScanFilter.Builtin.ModifyUrlCn", Category: CategoryModify,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: cnModifyPattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-modify-url-en", NameKey: "ScanFilter.Builtin.ModifyUrlEn", Category: CategoryModify,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: keywordPattern(enModifyURL...), Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-modify-body-cn", NameKey: "ScanFilter.Builtin.ModifyBodyCn", Category: CategoryModify,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: cnModifyPattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-modify-body-en", NameKey: "ScanFilter.Builtin.ModifyBodyEn", Category: CategoryModify,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: keywordPattern(enModifyBody...), Action: ActionSkip, Builtin: true,
		},

		// ── ⑤ 回收站/还原（recycle）─────────────────────────────────────────
		{
			Id: "bf-recycle-url-cn", NameKey: "ScanFilter.Builtin.RecycleUrlCn", Category: CategoryRecycle,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: cnRecyclePattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-recycle-url-en", NameKey: "ScanFilter.Builtin.RecycleUrlEn", Category: CategoryRecycle,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: keywordPattern(enRecycleURL...), Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-recycle-body-cn", NameKey: "ScanFilter.Builtin.RecycleBodyCn", Category: CategoryRecycle,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: cnRecyclePattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-recycle-body-en", NameKey: "ScanFilter.Builtin.RecycleBodyEn", Category: CategoryRecycle,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: keywordPattern(enRecycleBody...), Action: ActionSkip, Builtin: true,
		},

		// ── ⑥ 文件上传/导入（upload）────────────────────────────────────────
		{
			Id: "bf-upload-multipart", NameKey: "ScanFilter.Builtin.UploadMultipart", Category: CategoryUpload,
			Enabled: true, Target: TargetBody, MatchType: MatchMultipart, Pattern: "",
			Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-upload-url-en", NameKey: "ScanFilter.Builtin.UploadUrlEn", Category: CategoryUpload,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: keywordPattern(enUploadURL...), Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-upload-url-cn", NameKey: "ScanFilter.Builtin.UploadUrlCn", Category: CategoryUpload,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: cnUploadPattern, Action: ActionSkip, Builtin: true,
		},

		// ── ⑦ SQL 语句（sql）───────────────────────────────────────────────
		{
			Id: "bf-sql-body", NameKey: "ScanFilter.Builtin.SqlBody", Category: CategorySQL,
			Enabled: true, Target: TargetBody, MatchType: MatchRegex,
			Pattern: sqlPattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-sql-url", NameKey: "ScanFilter.Builtin.SqlUrl", Category: CategorySQL,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: sqlPattern, Action: ActionSkip, Builtin: true,
		},

		// ── ⑧ 写链接枚举（任务级：响应包 HTML → 危险链接 → 相似链接扩散）────
		//
		// 为什么单列一类：URL 规则只能拦"本次要发的那个包"，而被动流量里真正危险的是
		// "页面上那个还没被扫描的按钮"——它的链接往往不在已抓到的流量里。这类规则读响应包，
		// 把锚文本/href 命中关键词的链接判为危险，再把整个任务里与它相似的链接一起剔出。
		{
			Id: "bf-link-write-cn", NameKey: "ScanFilter.Builtin.LinkWriteCn", Category: CategoryWrite,
			Enabled: true, Target: TargetResponse, MatchType: MatchLink,
			Pattern: cnLinkPattern, Action: ActionSkip, Builtin: true,
		},
		{
			Id: "bf-link-write-en", NameKey: "ScanFilter.Builtin.LinkWriteEn", Category: CategoryWrite,
			Enabled: true, Target: TargetResponse, MatchType: MatchLink,
			Pattern: keywordPattern(enLinkWords...), Action: ActionSkip, Builtin: true,
		},

		// ── ⑨ 拼音链接枚举（中文系统的 schuanchu/xiugai 类接口）─────────────
		{
			Id: "bf-pinyin-url", NameKey: "ScanFilter.Builtin.PinyinUrl", Category: CategoryWrite,
			Enabled: true, Target: TargetURL, MatchType: MatchRegex,
			Pattern: keywordPattern(pinyinWords...), Action: ActionSkip, Builtin: true,
		},

		// ── ⑩ 写方法与方法重写头（write）────────────────────────────────────
		{
			Id: "bf-write-method", NameKey: "ScanFilter.Builtin.WriteMethod", Category: CategoryWrite,
			Enabled: true, Target: TargetMethod, MatchType: MatchRegex,
			Pattern: `(?i)^(POST|PUT|PATCH|DELETE)$`,
			Action:  ActionLog, Builtin: true,
		},
		{
			// 用 GET/POST 携带 X-HTTP-Method-Override: DELETE 绕过写方法规则时，
			// 方法字段仍是 GET 而真实语义是写操作 —— 只靠 method 规则会漏判。
			Id: "bf-method-override-header", NameKey: "ScanFilter.Builtin.MethodOverrideHeader", Category: CategoryWrite,
			Enabled: true, Target: TargetHeader, MatchType: MatchRegex,
			Pattern: `(?i)x-(http-)?method-override\s*:\s*(put|patch|delete|post)`,
			Action:  ActionSkip, Builtin: true,
		},
	}
}

// 中文关键词集合：用「|」连接直接作为正则（中文无词边界问题，且中文接口路径
// 常与其它汉字连写，用 keywordPattern 的字母边界反而会漏判）。
const (
	cnCreatePattern  = `新增|添加|新建|创建|保存|提交|发布|注册|导入|上架|入库|批量新增|批量添加|添加数据`
	cnDeletePattern  = `删除|移除|删掉|下架|卸载|注销|解散|销毁|清理|废弃|废止|批量删除|删除数据|移除数据`
	cnClearPattern   = `清空|清除|重置|初始化|格式化|复位|还原默认|恢复默认|清空数据|清除数据|清除缓存|清空缓存|删除全部|全部删除|一键清空|批量清空|清库|清表`
	cnModifyPattern  = `修改|编辑|更新|变更|调整|重命名|移动|复制|替换|同步|排序|上移|下移|启用|停用|禁用|激活|审核|审批|驳回|作废|批量修改|修改数据|编辑数据|重置密码`
	cnRecyclePattern = `回收站|还原|恢复|复原|撤销|回滚|恢复数据|还原数据|找回`
	cnUploadPattern  = `上传|导入|附件|文件上传|上传文件|批量上传|导入数据`

	// cnLinkPattern 写链接枚举（任务级）：用于匹配**响应包 HTML 里链接的锚文本与 href**。
	// 比 URL 规则更宽——锚文本常常是纯动作词（"清除"、"删除此条"），
	// 但也包含"批量/全部/一键"等修饰，故这里把修饰词也列进来。
	cnLinkPattern = cnCreatePattern + `|` + cnDeletePattern + `|` + cnClearPattern + `|` +
		cnModifyPattern + `|` + cnRecyclePattern + `|` + cnUploadPattern + `|批量操作|全部删除|一键删除`
)

// 英文关键词集合：交给 keywordPattern 做"字母边界"处理。
//
// ① URL 组：含接口命名常见形态（camelCase/snake_case 都能命中，见 keywordPattern 注释）。
// ② Body 组：刻意比 URL 组更保守——请求体里 update/save 之类词的自然语言出现率高得多，
//
//	只保留"动名词 + 数据对象"语义明确的一批，避免把正常表单提交全部拦掉。
//	典型的危险词（set/copy/move/new/publish）只放进 URL 组。
var (
	enCreateURL = []string{"add", "create", "new", "insert", "save", "submit", "publish",
		"register", "signup", "append", "import", "adddata", "createdata"}
	enCreateBody = []string{"add", "create", "insert", "save", "submit", "register", "signup", "append"}

	enDeleteURL = []string{"delete", "remove", "del", "destroy", "drop", "discard",
		"uninstall", "revoke", "unbind", "detach", "dismiss", "terminate", "deletedata", "removedata", "obsolete"}
	enDeleteBody = []string{"delete", "remove", "destroy", "drop", "discard", "revoke", "unbind", "dismiss"}

	enClearURL = []string{"clear", "empty", "purge", "flush", "truncate", "reset", "wipe",
		"cleanup", "erase", "clearall", "resetall", "removeall", "deleteall", "cleandata", "cleardata",
		"clearcache", "flushcache", "resetdb", "initdb"}
	enClearBody = []string{"clear", "empty", "purge", "flush", "truncate", "reset", "wipe", "cleanup", "erase"}

	enModifyURL = []string{"update", "modify", "edit", "change", "rename", "move", "copy",
		"replace", "patch", "upgrade", "sync", "set", "updatedata", "modifydata",
		"enable", "disable", "activate", "deactivate", "approve", "reject", "audit", "sort", "reorder", "cancel"}
	enModifyBody = []string{"update", "modify", "edit", "change", "rename", "replace", "patch", "upgrade",
		"enable", "disable", "approve", "reject"}

	enRecycleURL = []string{"recycle", "trash", "restore", "recover", "undo", "revert",
		"undelete", "rollback", "recyclebin", "restoredata"}
	enRecycleBody = []string{"recycle", "trash", "restore", "recover", "undo", "revert", "rollback"}

	enUploadURL = []string{"upload", "fileupload", "attachment", "multipart", "import",
		"attach", "putfile", "receivefile", "uploadfile", "importdata"}

	// 中文系统里"拼音接口"很常见：/api/shanchuUser、/user/xiugai。拼音与英文一样是字母，
	// 因此用 keywordPattern 保证不误伤（如 shanchuxin 这类长词不会被截断命中）。
	pinyinWords = []string{"tianjia", "xinzeng", "chuangjian", "baocun", "tijiao",
		"shanchu", "yichu", "xiugai", "gengxin", "qingkong", "chongzhi",
		"huanyuan", "huifu", "daoru", "shangchuan"}

	// enLinkWords 写链接枚举（任务级）：匹配响应包里链接的锚文本与 href。
	// 比 URL 组更宽——锚文本就是动作词（"Delete"、"Edit"、"Restore"），
	// 额外纳入"批量/全部"类修饰词（deleteall、clearall 等已在上面各组的 all 变体里）。
	enLinkWords = append(append(append(append(append(
		append([]string{}, enCreateURL...), enDeleteURL...), enClearURL...), enModifyURL...),
		enRecycleURL...), enUploadURL...)
)

// keywordPattern 构造「写操作关键词」正则。
//
// 边界语义（刻意不用 \b）：关键词两侧不得是「字母」——用 (?i:...) 把忽略大小写
// 限定在关键词本身，两侧的字符类保持大小写敏感，于是：
//
//	/api/delete?id=1     命中（左侧 /，右侧 ?）
//	/api/insertData      命中（右侧 D 是大写字母，算边界，camelCase 接口很常见）
//	/user/deleteUser     命中
//	/api/address/list    不命中（add 右侧是小写 r，不构成边界）
//
// 若直接用 `(?i)\binsert\b`，insertData/updateUser 这类 camelCase 接口会漏判，
// 而这恰恰是"改数据的接口"最常见的命名方式。
func keywordPattern(words ...string) string {
	return `(?:^|[^a-zA-Z])(?i:` + strings.Join(words, "|") + `)(?:[^a-z]|$)`
}

// sqlPattern 常见"写库/改结构/提权"SQL 语句特征（大小写不敏感）。
//
// 刻意不包含裸 select：正常业务查询体量太大，纳入会让门禁形同虚设；
// union select 属于注入特征，单独保留。
const sqlPattern = `(?i)(insert\s+into|update\s+\S+\s+set|delete\s+from|drop\s+(table|database|schema|index|view)|` +
	`truncate\s+table|alter\s+table|create\s+(table|database|schema|user|index)|replace\s+into|rename\s+table|` +
	`lock\s+tables|union\s+select|into\s+(out|dump)file|load\s+data\s+(local\s+)?infile|grant\s+[\w, ]+\s+on|revoke\s+[\w, ]+\s+on|` +
	`shutdown\b|xp_cmdshell)`

// reCache 正则编译缓存（门禁在扫描热路径上，不能每条请求重复 Compile）。
var reCache sync.Map // map[string]*regexp.Regexp

func compile(pattern string) (*regexp.Regexp, bool) {
	if v, ok := reCache.Load(pattern); ok {
		re, _ := v.(*regexp.Regexp)
		return re, re != nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		reCache.Store(pattern, (*regexp.Regexp)(nil)) // 记住编译失败，避免反复尝试
		return nil, false
	}
	reCache.Store(pattern, re)
	return re, true
}

// Normalize 就地规范化配置：补齐缺省字段、剔除无效规则、按 Id 去重排序。
//
// 注意：**不会**把 Config.Enabled 补成 true——总开关是用户的显式选择，
// 只有 Default() 才会把它置为 true。rulesHash/updateAt 由调用方另行处理。
func Normalize(c *Config) {
	if c == nil {
		return
	}
	seen := make(map[string]bool, len(c.Rules))
	out := make([]Rule, 0, len(c.Rules))
	for _, r := range c.Rules {
		r.Id = strings.TrimSpace(r.Id)
		r.NameKey = strings.TrimSpace(r.NameKey)
		r.Name = strings.TrimSpace(r.Name)
		r.I18n = normalizeRuleI18n(r.I18n)
		// 只读展示标记一律清零：它们只在控制器回显 GUI 时临时填充，
		// 绝不能进落盘文件、更不能进指纹（否则同一份规则在"拉过云端"前后指纹不同）。
		r.Cloud = false
		r.CloudSame = false
		r.Category = normEnum(r.Category, CategoryCustom,
			CategoryWrite, CategoryCreate, CategoryDelete, CategoryClear,
			CategoryModify, CategoryRecycle, CategoryUpload, CategorySQL, CategoryCustom)
		r.Target = normEnum(r.Target, TargetAny, TargetURL, TargetBody, TargetHeader, TargetMethod,
			TargetResponse, TargetResponseHeader, TargetAny)
		r.MatchType = normEnum(r.MatchType, MatchContains, MatchContains, MatchRegex, MatchPrefix,
			MatchSuffix, MatchEquals, MatchMultipart, MatchLink)
		r.Action = normEnum(r.Action, ActionSkip, ActionSkip, ActionLog)
		r.Pattern = strings.TrimSpace(r.Pattern)
		// multipart 规则不需要 Pattern；其余规则没有 Pattern 就是空规则，丢弃
		if r.MatchType != MatchMultipart && r.Pattern == "" {
			continue
		}
		if r.MatchType == MatchRegex || r.MatchType == MatchLink {
			if _, ok := compile(r.Pattern); !ok {
				continue // 正则非法：丢弃（GUI 侧会先行校验并提示）
			}
		}
		if r.Id == "" {
			r.Id = autoId(r)
		}
		if seen[r.Id] {
			continue
		}
		seen[r.Id] = true
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Id < out[j].Id })
	c.Rules = out
}

// autoId 为缺 Id 的规则生成稳定 Id（同内容同 Id，便于指纹稳定）。
func autoId(r Rule) string {
	sum := sha256.Sum256([]byte(r.Target + "\x00" + r.MatchType + "\x00" + r.Pattern + "\x00" + r.Name))
	return "auto-" + hex.EncodeToString(sum[:6])
}

// normalizeRuleI18n 规范化规则的多语言名称 JSON（2026-10-11 新增）。
//
// 形状 `{"<字段>":{"<语言码>":"文本"}}`；规范化做三件事：
//  1. 丢掉空白字段名 / 空白语言码 / trim 后为空的文本；
//  2. 丢掉规范化后变空的字段块；
//  3. 全部为空 → 返回空串（等价"没有翻译"）。
//
// 为什么要规范化而不是只 trim：JSON 的键序/缩进不影响语义，但会影响 json.Marshal 的字节输出。
// 若直接把用户/云端传来的原文存回去，同一份翻译在"两次不同书写"下会产生不同指纹，
// 于是"指纹不一致才下发"会退化成无条件下发（与 Fingerprint 注释里的坑同源）。
//
// 解析失败时**保留 trim 后的原文**：宁可指纹抖动一次，也不静默丢掉用户的翻译。
func normalizeRuleI18n(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var in map[string]map[string]string
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return raw
	}
	out := make(map[string]map[string]string, len(in))
	for field, langs := range in {
		if field = strings.TrimSpace(field); field == "" {
			continue
		}
		block := make(map[string]string, len(langs))
		for lang, text := range langs {
			if lang = strings.TrimSpace(lang); lang == "" {
				continue
			}
			if text = strings.TrimSpace(text); text != "" {
				block[lang] = text
			}
		}
		if len(block) > 0 {
			out[field] = block
		}
	}
	if len(out) == 0 {
		return ""
	}
	// map 的 Marshal 会按键排序，输出确定
	data, err := json.Marshal(out)
	if err != nil {
		return raw
	}
	return string(data)
}

// normEnum 把 v 归一到 allowed 之一（大小写不敏感），空值或非法值取 def。
func normEnum(v, def string, allowed ...string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	for _, a := range allowed {
		if v == a {
			return a
		}
	}
	return def
}

// Fingerprint 计算规则集指纹：sha256(规范化后的 {Enabled, Rules}) 前 16 位十六进制。
//
// 刻意**排除** RulesHash 自身与 UpdateAt：否则每次保存（时间变化）都会让指纹改变，
// "hash 不一致才下发"就永远命中，退化成无条件下发。规则先排序再哈希，因此
// 界面上的顺序调整不会触发重传。
func Fingerprint(c Config) string {
	norm := Config{Enabled: c.Enabled, Rules: append([]Rule(nil), c.Rules...)}
	Normalize(&norm)
	data, err := json.Marshal(struct {
		Enabled bool   `json:"Enabled"`
		Rules   []Rule `json:"Rules"`
	}{norm.Enabled, norm.Rules})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// Match 返回首个命中的规则（含 ActionLog 规则）。未命中时 ok=false。
//
// 匹配顺序即 Rules 顺序；命中 Action=skip 的规则时调用方应跳过该请求。
func Match(c Config, ctx Ctx) (Rule, bool) {
	if !c.Enabled || len(c.Rules) == 0 {
		return Rule{}, false
	}
	for _, r := range c.Rules {
		if !r.Enabled {
			continue
		}
		if ruleMatches(r, ctx) {
			return r, true
		}
	}
	return Rule{}, false
}

// Blocked 门禁判定：命中且动作为 skip 时返回 true。
//
// 无规则（Enabled=false / Rules 为空）一律返回 false —— 门禁完全放行。
func Blocked(c Config, ctx Ctx) (Rule, bool) {
	r, ok := Match(c, ctx)
	if !ok || r.Action != ActionSkip {
		return r, false
	}
	return r, true
}

// ruleMatches 单条规则的匹配判定。
func ruleMatches(r Rule, ctx Ctx) bool {
	if r.MatchType == MatchMultipart {
		return IsMultipartUpload(ctx)
	}
	if r.MatchType == MatchLink {
		// 写链接枚举只在任务级过滤（FilterFlows）里生效：逐请求门禁没有"整个任务的链接表"，
		// 也没有响应包，无法做相似链接扩散，这里一律不命中。
		return false
	}
	var hay string
	switch r.Target {
	case TargetURL:
		hay = ctx.URL
	case TargetBody:
		hay = ctx.Body
	case TargetHeader:
		hay = ctx.Headers
	case TargetMethod:
		hay = ctx.Method
	case TargetResponse:
		hay = ctx.ResponseBody
	case TargetResponseHeader:
		hay = ctx.ResponseHeaders
	default:
		hay = ctx.URL + "\n" + ctx.Method + "\n" + ctx.Headers + "\n" + ctx.Body + "\n" +
			ctx.ResponseHeaders + "\n" + ctx.ResponseBody
	}
	if hay == "" {
		return false
	}
	// Pattern 支持多行：每行一条子模式，任一命中即算本条规则命中
	for _, p := range splitPatterns(r.Pattern) {
		if matchOne(r.MatchType, p, hay) {
			return true
		}
	}
	return false
}

// matchOne 单个模式串的匹配。contains/prefix/suffix/equals 大小写不敏感。
func matchOne(matchType, pattern, hay string) bool {
	switch matchType {
	case MatchRegex:
		re, ok := compile(pattern)
		return ok && re.MatchString(hay)
	case MatchPrefix:
		return strings.HasPrefix(strings.ToLower(hay), strings.ToLower(pattern))
	case MatchSuffix:
		return strings.HasSuffix(strings.ToLower(hay), strings.ToLower(pattern))
	case MatchEquals:
		return strings.EqualFold(hay, pattern)
	default: // MatchContains
		return strings.Contains(strings.ToLower(hay), strings.ToLower(pattern))
	}
}

// splitPatterns 把多行 Pattern 拆成子模式列表（去空白、丢空行与 # 注释行）。
func splitPatterns(pattern string) []string {
	lines := strings.Split(pattern, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// IsMultipartUpload 判断该请求是否为"文件上传数据包"。
//
// 判定依据（任一成立）：① 请求头 Content-Type 含 multipart/form-data；
// ② 请求体里同时出现 Content-Disposition: form-data 与 filename=（分块上传特征）。
// 刻意不把"仅 PUT 且体为二进制"算作上传：误杀面太大。
func IsMultipartUpload(ctx Ctx) bool {
	if strings.Contains(strings.ToLower(ctx.Headers), "multipart/form-data") {
		return true
	}
	body := strings.ToLower(ctx.Body)
	if body == "" {
		return false
	}
	return strings.Contains(body, "content-disposition: form-data") && strings.Contains(body, "filename=")
}

// Describe 生成一条用于日志的规则描述（规则 Id + 命中目标 + 模式）。
//
// 返回的是"数据"而非界面文案，因此不参与语言包；文案模板由各端语言键提供。
func Describe(r Rule) string {
	return r.Id + " [" + r.Target + "/" + r.MatchType + "] " + firstLine(r.Pattern)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len(s) > 120 {
		s = s[:120] + "..."
	}
	return s
}
