package scanVuln

import (
	"os"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

// privilegeVulnSensitiveWhitelist_test.go 敏感信息检测「白名单过滤」护栏（2026-09-17）
//
// 由来：106 条敏感信息规则被导入 vuln-000007（敏感信息泄露）的 `MatchRules[].SpecialRules` 后，
// 其中 3 条是**过滤器**而非命中规则：
//   - 白名单域名（.baidu.com / .google.com …）：命中主机名的请求不做敏感信息检测（域名过滤）
//   - 白名单路径（image/、text/css、=、&、% 、单空格 …）：命中 URL 路径的请求跳过
//   - 白名单URL后缀（png/jpg/css/min/vue …）：静态资源跳过
//
// 若把它们当普通规则处理，会出两个方向相反的错误：
//   ① 过滤器不生效 → 搜索引擎结果页/静态资源的响应被当成"敏感信息泄露"（噪声爆炸）；
//   ② 过滤器被当命中规则 → URL 里出现 png/css 就直接报漏洞（更糟）。
// 故把判定与"是否进入命中循环"都钉住。
//
// **规则来源（2026-09-20 起）**：不再读 `TestSecScanClient/敏感信息规则.json`
// （那是一次性导入源、后续会删除），改为读 **vuln-000007 POC 模板**里的 SpecialRules ——
// 即扫描节点运行时真正加载的规则（`loadSpecialRules`）。详见 `loadWhitelistRulesFromPocYaml`。

func whitelistScanner(rules ...conf.SpecialRule) *Scanner {
	return &Scanner{opt: ScannerOption{TaskIde: "t", UUID: "u", SpecialRules: rules}}
}

func TestIsSensitiveWhitelistRule(t *testing.T) {
	for _, typ := range []string{"白名单域名", "白名单路径", "白名单URL后缀", "白名单 其他"} {
		if !isSensitiveWhitelistRule(conf.SpecialRule{"type": typ}) {
			t.Fatalf("type=%q 应被判为白名单规则", typ)
		}
	}
	for _, typ := range []string{"敏感内容", "有价值信息", "敏感路径", ""} {
		if isSensitiveWhitelistRule(conf.SpecialRule{"type": typ}) {
			t.Fatalf("type=%q 不应被判为白名单规则（它是命中规则）", typ)
		}
	}
}

func TestSensitiveWhitelistDomainAndPath(t *testing.T) {
	domainRule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单域名",
		"keyword": ".baidu.com\n.google.com", "isOpen": "true",
	}
	extRule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单URL后缀",
		"keyword": "vue\npng\ncss\nmin\nzip", "isOpen": "true",
	}
	pathRule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单路径",
		"keyword": "image/\ntext/css\n%\n=\n&", "isOpen": "true",
	}
	s := whitelistScanner(domainRule, extRule, pathRule)

	cases := []struct {
		url    string
		expect bool
		why    string
	}{
		{"https://www.baidu.com/s?wd=test", true, "域名后缀命中白名单域名（域名过滤）"},
		{"https://baidu.com/", true, "裸域也命中（.baidu.com 的关键字按裸域等价处理）"},
		{"https://www.baidu.com:8443/s", true, "带端口的主机名同样命中"},
		{"https://www.example.com/index.php", false, "普通域名不应被过滤"},
		{"https://www.example.com/static/app.min.js", true, "静态资源后缀命中白名单URL后缀"},
		{"https://www.example.com/img/logo.png", true, "png 命中白名单URL后缀"},
		{"https://www.example.com/a%20b.html", true, "% 命中白名单路径（编码垃圾路径）"},
		{"https://www.example.com/a?x=1&y=2", false, "query 不参与白名单比对（否则带参数的动态页全被跳过 → 漏报）"},
		{"https://www.example.com/api/user/detail", false, "正常业务路径不应被过滤"},
	}
	for _, c := range cases {
		_, hit := sensitiveWhitelistHit(s.opt.SpecialRules, c.url)
		if hit != c.expect {
			t.Fatalf("URL %s 白名单判定=%v，期望 %v（%s）", c.url, hit, c.expect, c.why)
		}
	}
}

// TestSensitiveWhitelistBlankKeyword 空白关键字（单空格）必须生效：
// 导入的白名单路径规则里有"URL 路径含空白字符则跳过"，历史实现 TrimSpace 会把它吞掉。
func TestSensitiveWhitelistBlankKeyword(t *testing.T) {
	rule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单路径",
		"keyword": "abc\n \ndef", "isOpen": "true",
	}
	s := whitelistScanner(rule)
	if _, hit := sensitiveWhitelistHit(s.opt.SpecialRules, "https://x.com/a b/c"); !hit {
		t.Fatal("URL 路径含空白字符时应命中白名单（空白关键字被丢弃了？）")
	}
	if _, hit := sensitiveWhitelistHit(s.opt.SpecialRules, "https://x.com/abdef"); !hit {
		t.Fatal("普通关键字 abc/def 仍应生效")
	}
	if _, hit := sensitiveWhitelistHit(s.opt.SpecialRules, "https://x.com/xyz"); hit {
		t.Fatal("无关 URL 不应命中白名单")
	}
}

// TestSensitiveWhitelistPortNotMatchedByPathRule 带端口的目标不得被白名单路径规则过滤（2026-09-20）
//
// 由来（真实事故）：白名单路径规则里有一条关键字是 `:`（语义"URL 路径含冒号 = 编码垃圾路径"）。
// 历史实现把 **主机名（含端口）与路径拼接**后统一子串比对，于是 `host:port` 里的冒号
// 命中了这条规则 —— 任何带端口的目标（http://10.10.10.192:811/…）都被整体跳过，
// **敏感信息检测对整站关闭**（实测该任务 6 个目标全部打印"命中白名单规则[白名单路径],跳过检测"）。
//
// 端口是传输层信息、不属于路径。修复后端口既不进路径比对，也不因 IPv6 字面量再泄漏一次。
func TestSensitiveWhitelistPortNotMatchedByPathRule(t *testing.T) {
	// 逐字取自 vuln-000007 POC 模板的「白名单路径」关键字（含单个冒号）
	pathRule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单路径",
		"keyword": "zh-CN\nimage/\ntext/css\n:\n：\n%\n@\n//\n&\n=\n~", "isOpen": "true",
	}
	extRule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单URL后缀",
		"keyword": "vue\npng\ncss\nmin\nzip", "isOpen": "true",
	}
	// 域名规则一并放入：验证"去掉端口"没有破坏白名单域名的命中（它本就该匹配带端口的主机名）
	domainRule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单域名",
		"keyword": ".baidu.com\n.google.com", "isOpen": "true",
	}
	s := whitelistScanner(pathRule, extRule, domainRule)

	cases := []struct {
		url    string
		expect bool
		why    string
	}{
		// 修复前这几条全部误判为 true（漏报整站敏感信息检测）
		{"http://10.10.10.192:811/.maintenance", false, "端口冒号不得命中白名单路径的 ':' 关键字"},
		{"http://10.10.10.192:811/.screenrc", false, "同上（带端口 + 无扩展名的正常路径）"},
		{"http://10.10.10.192:811/backoffice/v1/ui", false, "带端口的业务路径必须参与检测"},
		{"http://10.10.10.192:811/trace.json", false, "同上"},
		{"https://example.com:8443/api/user/detail", false, "https 带端口同样不应被跳过"},
		{"http://[::1]:811/login.php", false, "IPv6 字面量的冒号同样不得泄漏进路径比对"},
		// 白名单路径规则本身仍须生效（只比对路径）
		{"http://10.10.10.192:811/image/logo.png", true, "路径含 image/ 仍应命中白名单路径"},
		{"http://10.10.10.192:811/a%20b.html", true, "路径含 % 仍应命中（编码垃圾路径）"},
		{"http://10.10.10.192:811/static/app.min.js", true, "白名单URL后缀 min 仍应生效"},
		// 白名单域名只比主机名，不受端口影响
		{"https://www.baidu.com:8443/s", true, "带端口的主机名仍命中白名单域名"},
	}
	for _, c := range cases {
		rule, hit := sensitiveWhitelistHit(s.opt.SpecialRules, c.url)
		if hit != c.expect {
			typ := ""
			if hit {
				typ = rule["type"]
			}
			t.Fatalf("URL %s 白名单判定=%v(规则 %q)，期望 %v（%s）", c.url, hit, typ, c.expect, c.why)
		}
	}
}

// TestSensitiveWhitelistDomainRuleIgnoresPath 白名单域名的关键字只比对主机名，不比对路径
//
// 规则集的「白名单域名」关键字形如 `.baidu.com`，若拿去比对"主机名+路径"拼接串，
// 路径里出现同名片段就会误跳过（如 /files/baidu.com.txt）。分开比对后不会。
func TestSensitiveWhitelistDomainRuleIgnoresPath(t *testing.T) {
	domainRule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单域名",
		"keyword": ".baidu.com\n.google.com", "isOpen": "true",
	}
	s := whitelistScanner(domainRule)

	if _, hit := sensitiveWhitelistHit(s.opt.SpecialRules, "https://www.baidu.com/s?wd=x"); !hit {
		t.Fatal("主机名命中 .baidu.com 时应被过滤")
	}
	if _, hit := sensitiveWhitelistHit(s.opt.SpecialRules, "https://internal.corp/files/baidu.com.txt"); hit {
		t.Fatal("路径里出现 baidu.com 不应命中白名单域名（只比主机名）")
	}
	// 裸域等价只对域名类规则生效：路径类规则里的 `.css` 不得被当成"主机名 css"
	pathRule := conf.SpecialRule{
		"match": "keyword", "location": "urlPath", "type": "白名单路径",
		"keyword": ".css\n.png", "isOpen": "true",
	}
	s2 := whitelistScanner(pathRule)
	if _, hit := sensitiveWhitelistHit(s2.opt.SpecialRules, "http://css/login.php"); hit {
		t.Fatal("主机名 css 不应因路径规则的 `.css` 关键字被裸域等价命中（裸域等价仅限白名单域名）")
	}
	if _, hit := sensitiveWhitelistHit(s2.opt.SpecialRules, "http://x.com/a.css"); !hit {
		t.Fatal("路径含 .css 仍应命中白名单路径")
	}
}

// loadWhitelistRulesFromPocYaml 从 **vuln-000007 POC 模板**读取白名单规则（运行时真实来源）
//
// 为什么不再读 `TestSecScanClient/敏感信息规则.json`（2026-09-20 改）：那个 json 是**一次性导入源**，
// 规则已全部导入 vuln-000007 的 `MatchRules[].SpecialRules`，该文件后续会被删除。
// 测试若继续依赖它，删文件那天护栏就一起消失了；而 POC 模板是**运行时真正加载的规则来源**
// （扫描节点 `loadSpecialRules` → `ScannerOption.SpecialRules`），测它才测的是真实生效的规则。
//
// 路径说明：节点侧的 `poc/cn/yaml/*.yaml` 是 **AES 加密**存储（`YamlPocRead` 解密后才解析），
// 单测里拿不到任务 aesKey；控制器侧的 `TestSecController/poc/cn/yaml/` 是同一份模板的**明文**副本，
// 且正是导入脚本 `import_sensitive_rules.py` 的写入目标。故这里读控制器侧明文副本。
func loadWhitelistRulesFromPocYaml(t *testing.T) []conf.SpecialRule {
	t.Helper()
	// 路径说明（2026-10-20 修正）：控制器侧模板库已收敛到 **poc/yaml 单一根**
	// （多语言单文件改造后不再有 poc/cn|en/yaml；语言副本目录已下线），这里改为当前唯一路径。
	const yamlPath = "../../TestSecController/poc/yaml/vuln-000007.yaml"
	raw, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatalf("读取 vuln-000007 POC 模板失败: %v", err)
	}
	var form conf.VulnFormYaml
	if err := yaml.Unmarshal(raw, &form); err != nil {
		t.Fatalf("解析 vuln-000007 POC 模板失败: %v", err)
	}
	// 与运行时同一条提取路径（scanVuln/scanInit.go 的 loadSpecialRules）
	all := loadSpecialRules(&form)
	if len(all) == 0 {
		t.Fatalf("%s 里没有 SpecialRules —— 敏感信息检测规则丢了？", yamlPath)
	}
	var rules []conf.SpecialRule
	for _, r := range all {
		if isSensitiveWhitelistRule(r) {
			rules = append(rules, r)
		}
	}
	if len(rules) == 0 {
		t.Fatalf("vuln-000007 里没有白名单规则（域名/路径/URL后缀）—— 过滤器丢失会让静态资源被误报")
	}
	return rules
}

// TestPocYamlWhitelistRulesDoNotSkipPortTargets 用 **vuln-000007 POC 模板里的真实白名单规则**
// 跑用户日志里的 6 个目标（2026-09-20）
//
// 这条是本次事故的直接回归护栏：上面几条用例用手写关键字模拟，本条用运行时真正加载的规则，
// 断言用户日志里那 6 个 `http://10.10.10.192:811/...` 目标**不再**打印"命中白名单规则[白名单路径],跳过检测"。
//
// 若有人把拼接比对（主机名含端口 + 路径）改回来，本条会立刻失败。
// 若有人把白名单规则从 POC 模板里删掉，本条也会失败（防止护栏随规则一起消失）。
func TestPocYamlWhitelistRulesDoNotSkipPortTargets(t *testing.T) {
	rules := loadWhitelistRulesFromPocYaml(t)
	t.Logf("从 POC 模板加载白名单规则 %d 条", len(rules))
	s := whitelistScanner(rules...)

	for _, u := range []string{
		"http://10.10.10.192:811/.maintenance",
		"http://10.10.10.192:811/.screenrc",
		"http://10.10.10.192:811/93",
		"http://10.10.10.192:811/backoffice/v1/ui",
		"http://10.10.10.192:811/ReadMe",
		"http://10.10.10.192:811/trace.json",
	} {
		if rule, hit := sensitiveWhitelistHit(s.opt.SpecialRules, u); hit {
			t.Errorf("目标 %s 仍被白名单跳过（规则 %q）—— 敏感信息检测对该目标等于关闭", u, rule["type"])
		}
	}
}

// TestSensitiveWhitelistRespectsIsOpen 停用的白名单规则不应继续过滤
func TestSensitiveWhitelistRespectsIsOpen(t *testing.T) {
	off := conf.SpecialRule{"type": "白名单域名", "keyword": ".baidu.com", "isOpen": "false"}
	s := whitelistScanner(off)
	if _, hit := sensitiveWhitelistHit(s.opt.SpecialRules, "https://www.baidu.com/s"); hit {
		t.Fatal("isOpen=false 的白名单规则不应生效")
	}
}

// TestSplitSpecialKeywordsKeepsBlankKeyword 关键字拆分：纯空白行保留、空行丢弃、行首尾空白仍裁剪
func TestSplitSpecialKeywordsKeepsBlankKeyword(t *testing.T) {
	got := splitSpecialKeywords("pass\n \nemail\n\n  pwd  ")
	want := []string{"pass", " ", "email", "pwd"}
	if len(got) != len(want) {
		t.Fatalf("拆分结果 %q，期望 %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 个关键字=%q，期望 %q（整体 %q）", i, got[i], want[i], got)
		}
	}
	// 纯空白且无换行的值：不产生关键字（避免把空规则当命中一切）
	if got := splitSpecialKeywords("   "); len(got) != 0 {
		t.Fatalf("全空白值不应产生关键字: %q", got)
	}
}

// TestWhitelistRulesSkippedInDetectionLoop 源码级护栏：白名单规则不得进入命中循环。
// （行为级验证需要构造响应与上报链路，这里用断言保证那段 `continue` 不被删掉。）
func TestWhitelistRulesSkippedInDetectionLoop(t *testing.T) {
	raw, err := os.ReadFile("privilegeVulnSensitive.go")
	if err != nil {
		t.Fatalf("读取 privilegeVulnSensitive.go 失败: %v", err)
	}
	src := string(raw)

	// 检测循环内必须先跳过白名单规则，再匹配
	idx := strings.Index(src, "for _, rule := range s.opt.SpecialRules {")
	if idx < 0 {
		t.Fatal("找不到检测循环")
	}
	loop := src[idx:]
	if end := strings.Index(loop, "\n}"); end > 0 {
		loop = loop[:end]
	}
	if !strings.Contains(loop, "isSensitiveWhitelistRule(rule)") {
		t.Fatal("检测循环里缺少白名单跳过 —— URL 含 png/css 之类会被误报成敏感信息泄露")
	}
	// 过滤必须发生在匹配之前
	if strings.Index(loop, "isSensitiveWhitelistRule(rule)") > strings.Index(loop, "matchSpecialRule(") {
		t.Fatal("白名单跳过必须在 matchSpecialRule 之前，否则过滤器仍会被当成命中规则")
	}
}

// TestPocScanPathDoesNotApplyWhitelist 主动 POC 扫描路径**不得**套用白名单（2026-10-14 用户口径）
//
// 由来（用户报障）：任务日志里成百上千条「命中白名单规则[白名单URL后缀],跳过检测」——
// 这批关键字是对 URL 路径做**子串**判定（`ts`/`min`/`vue`/`%` …），命中面极宽，
// `/assets`、`/admin`、含百分号编码的中文路径全被判成白名单 ⇒ 等于对大部分目标**整站关闭**
// 敏感信息检测，基于 POC 的扫描因此失去意义。
//
// 用户口径：这类 URL 过滤规则**只作用于 URL 采集阶段**（爬虫爬到的 URL、被动流量里用户勾选的 URL），
// **不得在检测阶段静默跳过 POC**。故 checkSensitiveResponse 里那段过滤已删除，且：
//   - 白名单判定实现本身**必须保留**（实时被动流量匹配仍在用，那是另一条链路）；
//   - 两条噪音日志键（sensitive-06 白名单跳过 / sensitive-09 非 2xx 跳过）**必须不再被引用**；
//   - 非 2xx 的**闸门行为**保留（用户只说"不需要打印"），只是不再打日志。
func TestPocScanPathDoesNotApplyWhitelist(t *testing.T) {
	raw, err := os.ReadFile("privilegeVulnSensitive.go")
	if err != nil {
		t.Fatalf("读取 privilegeVulnSensitive.go 失败: %v", err)
	}
	src := string(raw)

	body := funcBodyOf(t, src, "func (s *Scanner) checkSensitiveResponse(")
	// 只查**调用**（带左括号），不查名字 —— 函数体里的说明注释会提到该函数名，
	// 按名字断言会把"注释写对了"误判成"代码又加回来了"。
	for _, call := range []string{"sensitiveWhitelistHit(", "sensitiveWhitelisted("} {
		if strings.Contains(body, call) {
			t.Fatal("checkSensitiveResponse 又调用了 " + call + "：URL 过滤规则只作用于采集阶段" +
				"（爬虫/被动流量勾选），检测阶段静默跳过 POC 会让敏感信息检测失去意义（用户报障）")
		}
	}
	if !strings.Contains(body, "resp.StatusCode") {
		t.Fatal("非 2xx 闸门被删了：用户只说「不需要打印」，跳过行为要保留（4xx/5xx 是误报最大来源）")
	}
	for _, k := range []string{"scan.sensitive-06", "scan.sensitive-09"} {
		if strings.Contains(src, k) {
			t.Fatalf("仍在引用日志键 %s：用户明确「不需要打印」（见 CLAUDE.md 3.628）", k)
		}
	}

	// 白名单判定实现必须留着：实时被动流量匹配用它（别把"检测阶段不用"误读成"实现可删"）
	passive, err := os.ReadFile("passiveSensitive.go")
	if err != nil {
		t.Fatalf("读取 passiveSensitive.go 失败: %v", err)
	}
	if !strings.Contains(string(passive), "sensitiveWhitelistHit(") {
		t.Fatal("passiveSensitive.go 不再调用 sensitiveWhitelistHit —— 实时被动流量的白名单过滤丢了")
	}
}

// funcBodyOf 取某个函数的函数体（从头找到下一个行首 `}`），供源码级护栏定位断言范围。
func funcBodyOf(t *testing.T, src, signature string) string {
	t.Helper()
	idx := strings.Index(src, signature)
	if idx < 0 {
		t.Fatalf("找不到函数 %s", signature)
	}
	rest := src[idx:]
	if end := strings.Index(rest, "\n}"); end > 0 {
		return rest[:end]
	}
	t.Fatalf("函数 %s 的函数体没有正常结束", signature)
	return ""
}
