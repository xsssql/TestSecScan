package scanfilter

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestNoRulesPassThrough 无规则（含总开关关闭）时门禁必须完全放行。
func TestNoRulesPassThrough(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
	}{
		{"空配置", Config{}},
		{"Empty()", Empty()},
		{"总开关关闭但有规则", Config{Enabled: false, Rules: DefaultRules()}},
		{"总开关打开但无规则", Config{Enabled: true, Rules: nil}},
	}
	ctx := Ctx{URL: "http://a.com/user/delete?id=1", Method: "POST", Body: "insert into t values(1)"}
	for _, c := range cases {
		if _, blocked := Blocked(c.cfg, ctx); blocked {
			t.Fatalf("%s：无规则时必须放行", c.name)
		}
	}
}

// TestDefaultRulesBlockWriteOps 内置默认规则应拦下写操作类 URL 与请求体。
func TestDefaultRulesBlockWriteOps(t *testing.T) {
	cfg := Default()
	blocked := []Ctx{
		{URL: "http://a.com/user/delete?id=1"},
		{URL: "http://a.com/api/insertData"},  // camelCase 接口
		{URL: "http://a.com/api/UpdateUser"},  // camelCase 接口
		{URL: "http://a.com/api/user_delete"}, // snake_case 接口
		{URL: "http://a.com/api/uploadFile"},  // camelCase 上传
		{URL: "http://a.com/x", Body: `{"act":"deleteUser"}`},
		{URL: "http://a.com/数据/删除用户"},
		{URL: "http://a.com/x", Body: `{"action":"修改"}`},
		{URL: "http://a.com/x", Body: "name=导入&file=a.csv"},
		{URL: "http://a.com/x", Body: "insert into users(name) values('a')"},
		{URL: "http://a.com/x", Body: "UPDATE users SET name='a' WHERE id=1"},
		{URL: "http://a.com/x", Body: "delete from users where id=1"},
		{URL: "http://a.com/api/upload"},
		{URL: "http://a.com/api/file-upload"},
	}
	for _, ctx := range blocked {
		r, ok := Blocked(cfg, ctx)
		if !ok {
			t.Fatalf("应被拦截但放行了: URL=%q Body=%q", ctx.URL, ctx.Body)
		}
		if r.Action != ActionSkip {
			t.Fatalf("命中规则动作应为 skip，实际 %q", r.Action)
		}
	}
}

// TestDefaultRulesBlockMultipartUpload 文件上传数据包（multipart/form-data）应被拦截。
func TestDefaultRulesBlockMultipartUpload(t *testing.T) {
	cfg := Default()
	ctx := Ctx{
		URL:     "http://a.com/api/profile",
		Method:  "POST",
		Headers: "POST /api/profile HTTP/1.1\r\nContent-Type: multipart/form-data; boundary=----x\r\n",
		Body:    "------x\r\nContent-Disposition: form-data; name=\"f\"; filename=\"a.txt\"\r\n\r\ndata\r\n------x--",
	}
	r, ok := Blocked(cfg, ctx)
	if !ok {
		t.Fatal("multipart 上传包应被拦截")
	}
	if r.Id != "bf-upload-multipart" {
		t.Fatalf("应命中 bf-upload-multipart，实际命中 %q", r.Id)
	}
	// 仅靠 body 特征（没有 Content-Type 头）也要能识别
	ctx2 := Ctx{URL: "http://a.com/x", Body: ctx.Body}
	if _, ok := Blocked(cfg, ctx2); !ok {
		t.Fatal("body 带 form-data + filename= 时应识别为上传包")
	}
}

// TestDefaultRulesAllowNormalReadTraffic 正常只读流量不得被误杀。
func TestDefaultRulesAllowNormalReadTraffic(t *testing.T) {
	cfg := Default()
	allowed := []Ctx{
		{URL: "http://a.com/", Method: "GET"},
		{URL: "http://a.com/index.html", Method: "GET"},
		{URL: "http://a.com/api/address/list", Method: "GET"},       // address 不能被 add 误伤
		{URL: "http://a.com/api/AddressBook", Method: "GET"},        // AddressBook 同理
		{URL: "http://a.com/api/user/info?id=1", Method: "GET"},     // GET 不被写方法规则拦（该规则是 log）
		{URL: "http://a.com/x", Method: "POST", Body: "name=zhang"}, // 普通表单提交
		{URL: "http://a.com/x", Method: "POST", Body: `{"a":1}`},
		{URL: "http://a.com/api/query", Method: "POST", Body: "select * from users where id=1"}, // 裸 select 不拦
	}
	for _, ctx := range allowed {
		if r, ok := Blocked(cfg, ctx); ok {
			t.Fatalf("正常流量被误拦: URL=%q Body=%q 命中规则=%s", ctx.URL, ctx.Body, r.Id)
		}
	}
}

// TestLogActionNotBlocked Action=log 的规则命中时不应拦截，但 Match 要能取到它。
func TestLogActionNotBlocked(t *testing.T) {
	cfg := Default()
	ctx := Ctx{URL: "http://a.com/x", Method: "POST", Body: "ok"}
	r, ok := Match(cfg, ctx)
	if !ok || r.Id != "bf-write-method" {
		t.Fatalf("Match 应命中写方法规则，实际 ok=%v rule=%s", ok, r.Id)
	}
	if _, blocked := Blocked(cfg, ctx); blocked {
		t.Fatal("Action=log 的规则不得拦截请求")
	}
}

// TestDisabledRuleSkipped 被禁用的规则不参与匹配。
func TestDisabledRuleSkipped(t *testing.T) {
	cfg := Default()
	for i := range cfg.Rules {
		cfg.Rules[i].Enabled = false
	}
	if _, ok := Blocked(cfg, Ctx{URL: "http://a.com/delete"}); ok {
		t.Fatal("全部规则禁用后不得拦截")
	}
}

// TestMatchTypes 五种文本匹配方式的语义（contains/prefix/suffix/equals 大小写不敏感）。
func TestMatchTypes(t *testing.T) {
	mk := func(mt, pattern string) Config {
		return Config{Enabled: true, Rules: []Rule{{Id: "r1", Enabled: true, Target: TargetURL, MatchType: mt, Pattern: pattern, Action: ActionSkip}}}
	}
	cases := []struct {
		mt, pattern, url string
		want             bool
	}{
		{MatchContains, "Delete", "http://a.com/DELETE", true},
		{MatchContains, "delete", "http://a.com/x", false},
		{MatchPrefix, "http://a.com/ADM", "http://a.com/admin", true},
		{MatchSuffix, ".PHP", "http://a.com/a.php", true},
		{MatchEquals, "HTTP://A.COM/X", "http://a.com/x", true},
		{MatchEquals, "http://a.com/x", "http://a.com/xy", false},
		{MatchRegex, `(?i)\bdelete\b`, "http://a.com/DELETE", true},
		{MatchRegex, `\badd\b`, "http://a.com/address", false},
		{MatchRegex, `\badd\b`, "http://a.com/add", true},
	}
	for _, c := range cases {
		_, got := Blocked(mk(c.mt, c.pattern), Ctx{URL: c.url})
		if got != c.want {
			t.Fatalf("%s pattern=%q url=%q 期望 %v 实际 %v", c.mt, c.pattern, c.url, c.want, got)
		}
	}
}

// TestMultiLinePattern Pattern 多行时任一命中即算命中，且 # 注释行被忽略。
func TestMultiLinePattern(t *testing.T) {
	cfg := Config{Enabled: true, Rules: []Rule{{
		Id: "r1", Enabled: true, Target: TargetURL, MatchType: MatchContains,
		Pattern: "# 写操作关键词\n删除\n导入\n", Action: ActionSkip,
	}}}
	if _, ok := Blocked(cfg, Ctx{URL: "http://a.com/导入"}); !ok {
		t.Fatal("多行模式第二行应生效")
	}
	if _, ok := Blocked(cfg, Ctx{URL: "http://a.com/写操作关键词"}); ok {
		t.Fatal("# 注释行不应参与匹配")
	}
}

// TestTargetAny 目标 any 时对 URL/方法/头/体的拼接串匹配。
func TestTargetAny(t *testing.T) {
	cfg := Config{Enabled: true, Rules: []Rule{{
		Id: "r1", Enabled: true, Target: TargetAny, MatchType: MatchContains, Pattern: "secret", Action: ActionSkip,
	}}}
	if _, ok := Blocked(cfg, Ctx{URL: "http://a.com/x", Headers: "X-Secret: 1"}); !ok {
		t.Fatal("any 目标应能匹配到请求头")
	}
}

// TestFingerprintStableAndSensitive 指纹：同内容稳定、顺序无关、时间无关，内容变化即变。
func TestFingerprintStableAndSensitive(t *testing.T) {
	base := Default()
	f1 := Fingerprint(base)
	base.RulesHash = "whatever"
	base.UpdateAt = "2026-09-21 10:00:00"
	if Fingerprint(base) != f1 {
		t.Fatal("指纹不得受 RulesHash/UpdateAt 影响（否则每次保存都会触发全量重传）")
	}
	// 顺序无关
	rev := Default()
	for i, j := 0, len(rev.Rules)-1; i < j; i, j = i+1, j-1 {
		rev.Rules[i], rev.Rules[j] = rev.Rules[j], rev.Rules[i]
	}
	if Fingerprint(rev) != f1 {
		t.Fatal("规则顺序调整不应改变指纹")
	}
	// 内容变化即变
	mod := Default()
	mod.Rules = append(mod.Rules, Rule{Id: "user-1", Enabled: true, Target: TargetURL, MatchType: MatchContains, Pattern: "zzz", Action: ActionSkip})
	if Fingerprint(mod) == f1 {
		t.Fatal("新增规则后指纹必须变化")
	}
	// 总开关变化即变
	off := Default()
	off.Enabled = false
	if Fingerprint(off) == f1 {
		t.Fatal("总开关变化后指纹必须变化")
	}
	// 空配置也有指纹，且与默认配置不同（用于"清空规则"的下发比对）
	if Fingerprint(Empty()) == "" || Fingerprint(Empty()) == f1 {
		t.Fatal("空配置指纹必须非空且不同于默认配置")
	}
}

// TestNormalizeDropsInvalidRules 规范化：丢非法正则、丢空模式、补默认字段、去重。
func TestNormalizeDropsInvalidRules(t *testing.T) {
	c := Config{Enabled: true, Rules: []Rule{
		{Id: "a", Target: "", MatchType: "", Pattern: "x"},                  // 补 any/contains
		{Id: "b", MatchType: MatchRegex, Pattern: "([unclosed"},             // 非法正则 → 丢
		{Id: "c", Target: TargetURL, MatchType: MatchContains, Pattern: ""}, // 空模式 → 丢
		{Id: "d", MatchType: MatchMultipart, Pattern: ""},                   // multipart 允许空模式
		{Id: "a", MatchType: MatchContains, Pattern: "dup"},                 // 重复 Id → 丢
	}}
	Normalize(&c)
	if len(c.Rules) != 2 {
		t.Fatalf("规范化后应剩 2 条，实际 %d 条: %+v", len(c.Rules), c.Rules)
	}
	for _, r := range c.Rules {
		if r.Target == "" || r.MatchType == "" || r.Action == "" {
			t.Fatalf("规则字段未补默认值: %+v", r)
		}
	}
	// Enabled 是用户显式选择，Normalize 不得改写
	off := Config{Enabled: false}
	Normalize(&off)
	if off.Enabled {
		t.Fatal("Normalize 不得把总开关改成 true")
	}
}

// TestAutoIdStable 无 Id 规则自动生成稳定 Id（同内容同 Id）。
func TestAutoIdStable(t *testing.T) {
	mk := func() Config {
		return Config{Enabled: true, Rules: []Rule{{Target: TargetURL, MatchType: MatchContains, Pattern: "abc", Action: ActionSkip}}}
	}
	a, b := mk(), mk()
	Normalize(&a)
	Normalize(&b)
	if a.Rules[0].Id == "" || a.Rules[0].Id != b.Rules[0].Id {
		t.Fatalf("自动 Id 必须稳定: %q vs %q", a.Rules[0].Id, b.Rules[0].Id)
	}
}

// TestDescribeNoPanic Describe 只输出数据、不参与语言包，截断超长模式。
func TestDescribeNoPanic(t *testing.T) {
	long := strings.Repeat("x", 500)
	r := Rule{Id: "r", Target: TargetURL, MatchType: MatchContains, Pattern: long + "\nsecond"}
	d := Describe(r)
	if !strings.Contains(d, "r [url/contains]") {
		t.Fatalf("Describe 内容异常: %s", d)
	}
	if strings.Contains(d, "second") || len(d) > 200 {
		t.Fatalf("Describe 应只取首行并截断: %s", d)
	}
}

// TestDefaultRulesCoverWriteScenarios 内置规则必须覆盖用户点名的六类业务场景
// （新增/删除/清空/修改/回收站/上传），中英文接口都要能命中。
func TestDefaultRulesCoverWriteScenarios(t *testing.T) {
	cfg := Default()
	cases := []struct {
		scenario string
		ctx      Ctx
	}{
		// ① 新增数据
		{"新增-中文URL", Ctx{URL: "http://a.com/api/新增用户"}},
		{"新增-中文请求体", Ctx{URL: "http://a.com/x", Body: `{"act":"新建"}`}},
		{"新增-英文URL", Ctx{URL: "http://a.com/api/createUser"}},
		{"新增-英文URL-snake", Ctx{URL: "http://a.com/api/user_create"}},
		{"新增-英文请求体", Ctx{URL: "http://a.com/x", Body: `{"op":"register"}`}},
		// ② 删除数据
		{"删除-中文URL", Ctx{URL: "http://a.com/数据/删除用户"}},
		{"删除-中文请求体", Ctx{URL: "http://a.com/x", Body: "action=移除"}},
		{"删除-英文URL", Ctx{URL: "http://a.com/api/deleteUser"}},
		{"删除-英文URL-camel", Ctx{URL: "http://a.com/api/delUser"}},
		{"删除-英文请求体", Ctx{URL: "http://a.com/x", Body: `{"op":"destroy"}`}},
		// ③ 清空/清除/重置
		{"清空-中文URL", Ctx{URL: "http://a.com/api/清空数据"}},
		{"清空-中文请求体", Ctx{URL: "http://a.com/x", Body: `{"act":"重置"}`}},
		{"清空-英文URL", Ctx{URL: "http://a.com/api/clearAll"}},
		{"清空-英文URL-truncate", Ctx{URL: "http://a.com/api/truncate"}},
		{"清空-英文请求体", Ctx{URL: "http://a.com/x", Body: `{"op":"purge"}`}},
		// ④ 修改/编辑数据
		{"修改-中文URL", Ctx{URL: "http://a.com/api/编辑文章"}},
		{"修改-中文请求体", Ctx{URL: "http://a.com/x", Body: `{"act":"变更"}`}},
		{"修改-英文URL", Ctx{URL: "http://a.com/api/updateUser"}},
		{"修改-英文URL-rename", Ctx{URL: "http://a.com/api/rename"}},
		{"修改-英文请求体", Ctx{URL: "http://a.com/x", Body: `{"op":"modify"}`}},
		// ⑤ 回收站/还原
		{"回收站-中文URL", Ctx{URL: "http://a.com/api/回收站/restore"}},
		{"回收站-中文请求体", Ctx{URL: "http://a.com/x", Body: `{"act":"还原"}`}},
		{"回收站-英文URL", Ctx{URL: "http://a.com/api/recyclebin"}},
		{"回收站-英文URL-trash", Ctx{URL: "http://a.com/api/trash/1"}},
		{"回收站-英文请求体", Ctx{URL: "http://a.com/x", Body: `{"op":"restore"}`}},
		// ⑥ 上传/导入
		{"上传-中文URL", Ctx{URL: "http://a.com/api/文件上传"}},
		{"上传-英文URL", Ctx{URL: "http://a.com/api/uploadFile"}},
		{"上传-英文URL-attachment", Ctx{URL: "http://a.com/api/attachment"}},
		// ⑦ 拼音接口（中文系统常见命名）
		{"拼音-删除", Ctx{URL: "http://a.com/api/shanchuUser"}},
		{"拼音-修改", Ctx{URL: "http://a.com/user/xiugai"}},
		{"拼音-清空", Ctx{URL: "http://a.com/api/qingkong"}},
		{"拼音-上传", Ctx{URL: "http://a.com/api/shangchuan"}},
		// ⑧ SQL 写库/改结构
		{"SQL-插入", Ctx{URL: "http://a.com/x", Body: "insert into users(name) values('a')"}},
		{"SQL-更新", Ctx{URL: "http://a.com/x", Body: "UPDATE users SET name='a' WHERE id=1"}},
		{"SQL-删表", Ctx{URL: "http://a.com/x", Body: "drop table users"}},
		{"SQL-授权", Ctx{URL: "http://a.com/x", Body: "grant all on db.* to 'u'@'%'"}},
	}
	for _, c := range cases {
		r, ok := Blocked(cfg, c.ctx)
		if !ok {
			t.Errorf("[%s] 应被拦截但放行: URL=%q Body=%q", c.scenario, c.ctx.URL, c.ctx.Body)
			continue
		}
		if r.Action != ActionSkip {
			t.Errorf("[%s] 命中规则动作应为 skip，实际 %q（规则 %s）", c.scenario, r.Action, r.Id)
		}
		if r.Category == CategoryCustom {
			t.Errorf("[%s] 内置规则的分类不应是 custom（规则 %s）", c.scenario, r.Id)
		}
	}
}

// TestDefaultRulesBlockMethodOverrideHeader 用请求头伪装写方法（X-HTTP-Method-Override）必须被拦。
//
// 只看 Method 字段时它是 GET，漏判就会把 DELETE 语义的请求发出去。
func TestDefaultRulesBlockMethodOverrideHeader(t *testing.T) {
	cfg := Default()
	ctx := Ctx{
		URL:     "http://a.com/api/user/1",
		Method:  "GET",
		Headers: "GET /api/user/1 HTTP/1.1\r\nHost: a.com\r\nX-HTTP-Method-Override: DELETE\r\n",
	}
	r, ok := Blocked(cfg, ctx)
	if !ok {
		t.Fatal("X-HTTP-Method-Override: DELETE 应被拦截")
	}
	if r.Id != "bf-method-override-header" {
		t.Fatalf("应命中 bf-method-override-header，实际 %q", r.Id)
	}
}

// TestNewBuiltinRulesAllowReadTraffic 扩充关键词后仍不得误杀常见只读流量。
//
// 重点盯"包含写关键词子串"的词：address/AddressBook（add）、dropdown（drop）、
// settings（set）、news（new）、recycleRead（recycle 前缀词）等。
func TestNewBuiltinRulesAllowReadTraffic(t *testing.T) {
	cfg := Default()
	allowed := []Ctx{
		{URL: "http://a.com/api/address/list", Method: "GET"},
		{URL: "http://a.com/api/AddressBook", Method: "GET"},
		{URL: "http://a.com/api/dropdown/options", Method: "GET"},
		{URL: "http://a.com/api/settings", Method: "GET"},
		{URL: "http://a.com/api/news/list", Method: "GET"},
		{URL: "http://a.com/api/uploader/status", Method: "GET"}, // uploader：e 后接 r 属小写，不算边界
		{URL: "http://a.com/api/product/detail?id=1", Method: "GET"},
	}
	for _, ctx := range allowed {
		if r, ok := Blocked(cfg, ctx); ok {
			t.Errorf("只读流量被误拦: URL=%q 命中规则=%s", ctx.URL, r.Id)
		}
	}
}

// TestUrlRuleAlsoMatchesQuery 记录一条**有意为之**的保守行为：URL 规则匹配的是完整 URL
// （含 query），因此查询串里出现写关键词（如 /search?q=update）也会被拦。
//
// 之所以不"只匹配路径"：`?action=delete`、`?method=update` 这类把动作放在 query 里的接口
// 非常常见，只匹配路径会把它们全部漏掉。代价是搜索类请求可能被误拦——用户按日志禁用
// 对应规则即可（门禁的取舍一贯是"宁可少扫，不要写脏目标数据"）。
func TestUrlRuleAlsoMatchesQuery(t *testing.T) {
	cfg := Default()
	ctx := Ctx{URL: "http://a.com/api/search?q=update", Method: "GET"}
	r, ok := Blocked(cfg, ctx)
	if !ok {
		t.Fatal("当前语义下 query 里的写关键词也会命中（若改为只匹配路径，本用例需同步更新）")
	}
	if r.Target != TargetURL {
		t.Fatalf("应命中 URL 目标规则，实际 %s", r.Target)
	}
}

// TestNormalizeKeepsNewCategories 规范化不得把新增的业务分类折叠成 custom。
func TestNormalizeKeepsNewCategories(t *testing.T) {
	cats := []string{CategoryWrite, CategoryCreate, CategoryDelete, CategoryClear,
		CategoryModify, CategoryRecycle, CategoryUpload, CategorySQL, CategoryCustom}
	c := Config{Enabled: true}
	for i, cat := range cats {
		c.Rules = append(c.Rules, Rule{
			Id: "r" + string(rune('a'+i)), Category: cat,
			MatchType: MatchContains, Pattern: "x", Action: ActionSkip,
		})
	}
	Normalize(&c)
	if len(c.Rules) != len(cats) {
		t.Fatalf("规范化后规则数应保持 %d，实际 %d", len(cats), len(c.Rules))
	}
	for _, r := range c.Rules {
		if r.Category == CategoryCustom && r.Id != "r"+string(rune('a'+len(cats)-1)) {
			t.Fatalf("分类被错误折叠为 custom: %+v", r)
		}
	}
}

// TestReconcileBuiltinUpgradesRules 内置版本升级：刷新内置规则、保留用户的启用选择与自建规则。
func TestReconcileBuiltinUpgradesRules(t *testing.T) {
	// 模拟"旧版落盘的规则文件"：内置版本 0 + 一条被用户禁用的内置规则 + 一条自建规则
	old := Default()
	old.BuiltinVersion = 0
	old.Rules = old.Rules[:1] // 只剩 1 条老内置规则
	old.Rules[0].Enabled = false
	old.Rules[0].Pattern = "用户改过的模式" // 升级时应被出厂定义覆盖
	old.Rules = append(old.Rules, Rule{
		Id: "user-1", Name: "我的规则", Category: CategoryCustom,
		Enabled: true, Target: TargetURL, MatchType: MatchContains, Pattern: "secret", Action: ActionSkip,
	})

	if !ReconcileBuiltin(&old) {
		t.Fatal("内置版本落后时必须执行升级")
	}
	if old.BuiltinVersion != BuiltinVersion() {
		t.Fatalf("升级后应登记当前内置版本，实际 %d", old.BuiltinVersion)
	}
	if len(old.Rules) != len(DefaultRules())+1 {
		t.Fatalf("升级后应为「出厂内置 + 1 条自建」，实际 %d 条", len(old.Rules))
	}
	byId := make(map[string]Rule, len(old.Rules))
	for _, r := range old.Rules {
		byId[r.Id] = r
	}
	kept := byId["bf-create-url-cn"]
	if kept.Enabled {
		t.Fatal("用户对内置规则的禁用选择必须保留")
	}
	if kept.Pattern == "用户改过的模式" {
		t.Fatal("内置规则的语义应回归出厂定义（不允许被恢复默认之外的方式改语义）")
	}
	if user, ok := byId["user-1"]; !ok || user.Pattern != "secret" {
		t.Fatal("用户自建规则必须原样保留")
	}

	// 幂等：版本已一致时不得再动规则（否则用户在内置规则上的启停每次重启都会丢）
	snapshot := Fingerprint(old)
	if ReconcileBuiltin(&old) {
		t.Fatal("版本一致时 ReconcileBuiltin 必须返回 false")
	}
	if Fingerprint(old) != snapshot {
		t.Fatal("版本一致时规则集不得发生变化")
	}
}

// TestDefaultRulesNameKeysExistInGuiLanguagePacks 内置规则的语言键必须在 GUI 中英文包里齐备。
//
// 规则名由 GUI 用 $t(NameKey) 渲染（动态键，静态检查覆盖不到），漏一个键界面上就会
// 直接露出 "ScanFilter.Builtin.CreateUrlCn" 这种原始键，比不翻译更糟。
func TestDefaultRulesNameKeysExistInGuiLanguagePacks(t *testing.T) {
	packs := map[string]string{
		"cn": "../../TestSecScanGui/GuiConfig/language/cn.json",
		"en": "../../TestSecScanGui/GuiConfig/language/en.json",
	}
	for code, path := range packs {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Skipf("GUI 语言包 %s 不可读，跳过跨工程护栏: %v", path, err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("解析 %s 失败: %v", path, err)
		}
		leaves := map[string]string{}
		collectLeaves("", doc, leaves)
		for _, r := range DefaultRules() {
			if r.NameKey == "" {
				continue
			}
			val, ok := leaves[r.NameKey]
			if !ok {
				t.Errorf("%s 包缺少内置规则语言键 %s（规则 %s）", code, r.NameKey, r.Id)
				continue
			}
			if code == "en" && containsCJK(val) {
				t.Errorf("%s 包键 %s 的英文文案里含中文: %q", code, r.NameKey, val)
			}
		}
	}
}

// collectLeaves 把嵌套语言包摊平成 "a.b.c" → 文案。
func collectLeaves(prefix string, node any, out map[string]string) {
	switch v := node.(type) {
	case map[string]any:
		for k, sub := range v {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			collectLeaves(key, sub, out)
		}
	case string:
		out[prefix] = v
	}
}

// containsCJK 判断文案里是否含中日韩汉字（英文包不得残留中文）。
func containsCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

// ============================================================================
// 多语言名称（I18n）与只读来源标记（Cloud/CloudSame）—— 2026-10-11 新增
// ============================================================================

// TestNormalizeRuleI18nCanonical 规范化：丢空白、紧凑重排（键序/缩进不影响结果）。
func TestNormalizeRuleI18nCanonical(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"空串", "", ""},
		{"纯空白", "   ", ""},
		{"全空字段块", `{"name":{}}`, ""},
		{"空白文本被丢", `{"name":{"en":"  "}}`, ""},
		{"保留有效翻译", `{"name":{"en":"Delete user"}}`, `{"name":{"en":"Delete user"}}`},
		{"多语言多字段", `{"name":{"ja":"削除","en":"Delete"}}`, `{"name":{"en":"Delete","ja":"削除"}}`},
		{"坏 JSON 保留原文", `{not json`, `{not json`},
	}
	for _, c := range cases {
		if got := normalizeRuleI18n(c.in); got != c.want {
			t.Fatalf("%s: normalizeRuleI18n(%q)=%q want %q", c.name, c.in, got, c.want)
		}
	}
	// 同一语义的两种书写（缩进 + 键序）必须归一到同一串 ⇒ 指纹稳定
	a := normalizeRuleI18n("{\n  \"name\": {\"en\": \"Delete\"}\n}")
	b := normalizeRuleI18n(`{"name":{"en":"Delete"}}`)
	if a != b {
		t.Fatalf("同一翻译的两种书写应归一为同一串: %q != %q", a, b)
	}
}

// TestNormalizeClearsCloudDisplayMarkers 只读展示标记绝不能进指纹/落盘（Normalize 强制清零）。
func TestNormalizeClearsCloudDisplayMarkers(t *testing.T) {
	cfg := Config{Enabled: true, Rules: []Rule{{
		Id: "user-1", Name: "n", Target: TargetURL, MatchType: MatchContains, Pattern: "x", Action: ActionSkip,
		Cloud: true, CloudSame: true,
	}}}
	before := Fingerprint(cfg)
	Normalize(&cfg)
	if cfg.Rules[0].Cloud || cfg.Rules[0].CloudSame {
		t.Fatal("Normalize 必须清零 Cloud/CloudSame（否则标记会随规则落盘并污染指纹）")
	}
	// 带标记与不带标记的同一规则，指纹必须一致
	plain := Config{Enabled: true, Rules: []Rule{{
		Id: "user-1", Name: "n", Target: TargetURL, MatchType: MatchContains, Pattern: "x", Action: ActionSkip,
	}}}
	if before != Fingerprint(plain) {
		t.Fatalf("只读标记不得影响指纹: %s != %s", before, Fingerprint(plain))
	}
}

// TestFingerprintSensitiveToI18n 翻译变化必须让指纹变化（否则各端拿不到新翻译）。
func TestFingerprintSensitiveToI18n(t *testing.T) {
	base := Config{Enabled: true, Rules: []Rule{{
		Id: "user-1", Name: "删除用户", Target: TargetURL, MatchType: MatchContains, Pattern: "delete", Action: ActionSkip,
	}}}
	f1 := Fingerprint(base)
	base.Rules[0].I18n = `{"name":{"en":"Delete user"}}`
	if Fingerprint(base) == f1 {
		t.Fatal("新增翻译后指纹必须变化")
	}
	// 空白/无意义差异不得改变指纹（Normalize 归一生效）
	base.Rules[0].I18n = "  {\"name\":{\"en\":\"Delete user\"}}  "
	if got := Fingerprint(base); got == f1 {
		t.Fatal("翻译已存在时指纹不应回到未翻译状态")
	}
}

// TestRuleI18nRoundTripJSON 规则 JSON 编解码：I18n 往返不丢，空值不出现在 JSON 里。
func TestRuleI18nRoundTripJSON(t *testing.T) {
	r := Rule{Id: "user-1", Name: "删除", I18n: `{"name":{"en":"Delete"}}`,
		Target: TargetURL, MatchType: MatchContains, Pattern: "x", Action: ActionSkip}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"I18n"`) {
		t.Fatalf("有翻译时必须序列化 I18n: %s", data)
	}
	var back Rule
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.I18n != r.I18n || back.Name != r.Name {
		t.Fatalf("I18n/Name 往返丢失: %+v", back)
	}
	// 无翻译时 omitempty 不写字段（老规则文件不因此变胖、指纹不变）
	empty, _ := json.Marshal(Rule{Id: "user-2", Pattern: "y"})
	if strings.Contains(string(empty), "I18n") {
		t.Fatalf("无翻译时不得输出 I18n 字段: %s", empty)
	}
}

// TestRuleDisplayMarkerTagsOmitempty Cloud/CloudSame 是只读展示标记，必须带 omitempty，
// 否则会被序列化进落盘的规则文件（每条规则都多两个 false 字段）。
// 用反射取 struct tag（比源码字符串断言更稳，改格式/加注释都不会误伤）。
func TestRuleDisplayMarkerTagsOmitempty(t *testing.T) {
	rt := reflect.TypeOf(Rule{})
	for _, name := range []string{"Cloud", "CloudSame"} {
		f, ok := rt.FieldByName(name)
		if !ok {
			t.Fatalf("Rule 缺少 %s 字段", name)
		}
		tag := string(f.Tag)
		if !strings.Contains(tag, `json:"`+name+`,omitempty"`) {
			t.Fatalf("Rule.%s 必须带 json:%q（避免写入落盘文件/污染指纹），实际 %s", name, name+",omitempty", tag)
		}
	}
	// I18n 也必须 omitempty：无翻译的老规则文件不因升级而变胖、指纹不变
	if f, ok := rt.FieldByName("I18n"); !ok || !strings.Contains(string(f.Tag), `json:"I18n,omitempty"`) {
		t.Fatal(`Rule.I18n 必须带 json:"I18n,omitempty"`)
	}
}
