package scanVuln

// shiroKeyBrute_test.go —— Shiro rememberMe 密钥爆破检测护栏（2026-11-19，vuln-000020）
//
// 三层把关：
//	A. **载荷构造对称可解**：CBC/GCM 构造出的 Cookie 必须能用同一密钥在 Go 侧解回原载荷
//	   （序列化字节是实际从 JDK+shiro-core 导出的 112 字节空 SimplePrincipalCollection），
//	   字典全部条目都是合法的 16 字节 base64 密钥且含 Shiro 默认密钥；
//	B. **真能检出 + 不误报**：对模拟 Shiro（rememberMe=1 → deleteMe；密钥正确 → 无 deleteMe）
//	   端到端命中并上报密钥；无 Shiro 特征跳过；oracle 异常（错误密钥不触发 deleteMe）终止；
//	   预算耗尽停止。CBC 与 GCM 两种模式都要端到端走通；
//	C. **Cookie 合并不破坏会话**：JSESSIONID 等既有 Cookie 原样保留，rememberMe 整项替换。
//
// 端到端用与 privilegeVulnCmdExec_test.go 同一套 httptest + NewScanner 脚手架。

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// shiroTestDictCached 单测内复用字典
var shiroTestDictCached []string

func shiroTestDict() []string {
	if shiroTestDictCached == nil {
		shiroTestDictCached = shiroKeyDict()
	}
	return shiroTestDictCached
}

// TestShiroKeyDictSanity A：字典体量、默认密钥、全部条目都是 16 字节合法密钥。
// 用户要求"内置 1500 个常用字典"——实际内嵌 ShiroAttack2 同源真实字典 1109 条
//（凑数造假的密钥没有意义，字典文件 shiro_keys.txt 可继续扩充），这里钉住体量下限防丢内容。
func TestShiroKeyDictSanity(t *testing.T) {
	dict := shiroTestDict()
	if len(dict) < 1000 {
		t.Fatalf("内置字典只有 %d 条,应 >=1000（ShiroAttack2 同源字典 1109 条,内容丢失?）", len(dict))
	}
	hasDefault := false
	for i, k := range dict {
		raw, err := base64.StdEncoding.DecodeString(k)
		if err != nil {
			t.Fatalf("字典第 %d 条 %q 不是合法 base64: %v", i, k, err)
		}
		// Shiro 支持任意合法 AES 密钥长度（128/192/256 位）——ShiroAttack2 同源字典里
		// 16/24/32 字节条目并存（实测第 143 条即 24 字节 AES-192），不能钉死 16。
		if len(raw) != 16 && len(raw) != 24 && len(raw) != 32 {
			t.Fatalf("字典第 %d 条 %q 解码后 %d 字节,不是合法 AES 密钥长度", i, k, len(raw))
		}
		if k == shiroDefaultKey {
			hasDefault = true
		}
	}
	if !hasDefault {
		t.Fatalf("字典必须包含 Shiro 默认密钥 %s（历史命中率最高的一条）", shiroDefaultKey)
	}
}

// TestShiroSerializedPayloadShape A：内嵌序列化载荷必须是合法 Java 序列化流
//（ACED0005 头 + TC_OBJECT + TC_CLASSDESC，类名指向 SimplePrincipalCollection）
func TestShiroSerializedPayloadShape(t *testing.T) {
	p := shiroSerializedPayload()
	if len(p) == 0 {
		t.Fatal("内嵌序列化载荷解码失败")
	}
	if !bytes.HasPrefix(p, []byte{0xAC, 0xED, 0x00, 0x05}) {
		t.Fatalf("载荷缺少 Java 序列化流魔数 ACED0005: % x", p[:4])
	}
	if !strings.Contains(shiroSerializedPrincipalB64, "vcmcuYXBhY2hlLnNoaXJv") { // org.apache.shiro
		t.Fatal("载荷应为 org.apache.shiro.subject.SimplePrincipalCollection 的序列化流")
	}
}

// TestShiroBuildCBCAndGCMSymmetric A：CBC/GCM 构造结果都能用同一密钥解回原载荷。
// 解密逻辑与真实 Shiro 服务端一致：CBC=PKCS5Padding；GCM=16 字节 IV + 128 位 tag。
func TestShiroBuildCBCAndGCMSymmetric(t *testing.T) {
	key := []byte("0123456789abcdef")
	iv := []byte("ABCDEFGHIJKLMNOP")
	payload := shiroSerializedPayload()

	// CBC：base64(IV||密文) → 解密 → 去 PKCS7 → 原载荷
	value, err := shiroBuildCBC(key, iv, payload)
	if err != nil {
		t.Fatalf("CBC 构造失败: %v", err)
	}
	raw, _ := base64.StdEncoding.DecodeString(value)
	if len(raw) != aes.BlockSize+len(shiroPKCS7Pad(payload)) {
		t.Fatalf("CBC 输出长度 %d,期望 IV16+密文%d", len(raw), len(shiroPKCS7Pad(payload)))
	}
	block, _ := aes.NewCipher(key)
	mode := cipher.NewCBCDecrypter(block, iv)
	plain := make([]byte, len(raw)-aes.BlockSize)
	copy(plain, raw[aes.BlockSize:])
	mode.CryptBlocks(plain, plain)
	// PKCS7 校验去填充
	pad := int(plain[len(plain)-1])
	if pad <= 0 || pad > 16 || !bytes.Equal(plain[len(plain)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		t.Fatalf("CBC 解密后 PKCS7 填充非法: pad=%d", pad)
	}
	if !bytes.Equal(plain[:len(plain)-pad], payload) {
		t.Fatal("CBC 构造的 Cookie 解密后与原序列化载荷不一致")
	}

	// GCM：base64(IV(16)||密文+tag) → 解密 → 原载荷
	value, err = shiroBuildGCM(key, iv, payload)
	if err != nil {
		t.Fatalf("GCM 构造失败: %v", err)
	}
	raw, _ = base64.StdEncoding.DecodeString(value)
	g, _ := cipher.NewGCMWithNonceSize(block, aes.BlockSize)
	gplain, err := g.Open(nil, raw[:aes.BlockSize], raw[aes.BlockSize:], nil)
	if err != nil {
		t.Fatalf("GCM 解密失败: %v", err)
	}
	if !bytes.Equal(gplain, payload) {
		t.Fatal("GCM 构造的 Cookie 解密后与原序列化载荷不一致")
	}
}

// TestMergeRememberMeCookie C：会话 Cookie 保留、rememberMe 整项替换、空值也不炸。
func TestMergeRememberMeCookie(t *testing.T) {
	cases := []struct{ existing, value, want string }{
		{"", "abc", "rememberMe=abc"},
		{"JSESSIONID=s1", "abc", "JSESSIONID=s1; rememberMe=abc"},
		{"JSESSIONID=s1; rememberMe=old; theme=dark", "new", "JSESSIONID=s1; theme=dark; rememberMe=new"},
		{"REMEMBERME=OLD; JSESSIONID=s1", "new", "JSESSIONID=s1; rememberMe=new"},
	}
	for i, c := range cases {
		if got := mergeRememberMeCookie(c.existing, c.value); got != c.want {
			t.Fatalf("用例 %d: got %q, want %q", i, got, c.want)
		}
	}
}

// TestShiroRespHasDeleteMe deleteMe 特征识别：RawHeaders 与 Headers 两条通道都要认。
func TestShiroRespHasDeleteMe(t *testing.T) {
	if shiroRespHasDeleteMe(nil) {
		t.Fatal("nil 响应不应判定为 deleteMe")
	}
	if shiroRespHasDeleteMe(&T.HttpResponse{}) {
		t.Fatal("空响应不应判定为 deleteMe")
	}
	resp := &T.HttpResponse{RawHeaders: "Set-Cookie: rememberMe=deleteMe\r\n"}
	if !shiroRespHasDeleteMe(resp) {
		t.Fatal("RawHeaders 带 deleteMe 未识别")
	}
	resp = &T.HttpResponse{Headers: map[string][]string{"Set-Cookie": {"rememberMe=deleteMe; Path=/"}}}
	if !shiroRespHasDeleteMe(resp) {
		t.Fatal("Headers 带 deleteMe 未识别")
	}
	resp = &T.HttpResponse{Headers: map[string][]string{"Set-Cookie": {"rememberMe=abc123"}}}
	if shiroRespHasDeleteMe(resp) {
		t.Fatal("正常 rememberMe Cookie 不应误判为 deleteMe")
	}
}

// ── 模拟 Shiro 服务端 ────────────────────────────────────────────────────────────

// shiroMock 仿真 CookieRememberMeManager 的判定行为：
//   - rememberMe=1（探针）→ 解密失败 → deleteMe；
//   - 记住值（爆破载荷）→ 尝试以 correctKey 按 gcmMode/CBC 解密：成功且载荷等于合法序列化
//     SimplePrincipalCollection ⇒ 接受（不回 deleteMe）；否则 deleteMe。
//     （真实 Shiro 对"解密成功但反序列化失败"同样回 deleteMe —— mock 用字节比对模拟。）
type shiroMock struct {
	correctKey []byte // 命中密钥（字节）
	gcmMode    bool   // true=GCM 模式命中；false=CBC
	reqCount   int
}

func (m *shiroMock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.reqCount++
	value := ""
	if c, err := r.Cookie("rememberMe"); err == nil {
		value = c.Value
	}
	// 默认判定失败（解密/反序列化失败 ⇒ deleteMe）；密钥正确时删除该头。
	// ★响应头必须在首次 Write 之前设置——Go 在首次 Write 时快照 header，之后改无效（实测踩中）。
	w.Header().Add("Set-Cookie", "rememberMe=deleteMe; Path=/; Max-Age=0")
	if value == "1" {
		_, _ = w.Write([]byte("index page"))
		return // 探针：解密垃圾必失败 → 保留 deleteMe
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(raw) <= 16 {
		_, _ = w.Write([]byte("index page"))
		return // base64/长度不合法 → deleteMe 保留
	}
	iv, ct := raw[:16], raw[16:]
	block, _ := aes.NewCipher(m.correctKey)
	if m.gcmMode {
		g, err2 := cipher.NewGCMWithNonceSize(block, 16)
		if err2 != nil {
			_, _ = w.Write([]byte("index page"))
			return
		}
		if _, err = g.Open(nil, iv, ct, nil); err != nil {
			_, _ = w.Write([]byte("index page"))
			return // 解密失败 → deleteMe 保留
		}
	} else {
		if len(ct)%16 != 0 || len(ct) == 0 {
			_, _ = w.Write([]byte("index page"))
			return
		}
		plain := make([]byte, len(ct))
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ct)
		pad := int(plain[len(plain)-1])
		if pad <= 0 || pad > 16 || !bytes.Equal(plain[len(plain)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
			_, _ = w.Write([]byte("index page"))
			return // PKCS7 非法 → deleteMe 保留
		}
		if !bytes.Equal(plain[:len(plain)-pad], shiroSerializedPayload()) {
			_, _ = w.Write([]byte("index page"))
			return // 反序列化会失败 → deleteMe 保留
		}
	}
	// 密钥正确：真实 Shiro 会正常继续业务（无 deleteMe）→ 删除默认判定再写响应
	w.Header().Del("Set-Cookie")
	_, _ = w.Write([]byte("index page"))
}

// newShiroScanner 构造跑 vuln-000020 的本地扫描器（cmdExec 测试同款脚手架）
// specialRules 为 nil 时不带专项规则；否则整组原样挂到 MatchRules[0].SpecialRules。
func newShiroScanner(t *testing.T, srvURL string, specialRules []conf.SpecialRule) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	form := conf.VulnFormYaml{
		VulnIde: "vuln-000020", Name: "Shiro rememberMe 密钥爆破", Enabled: true, PrivilegeVuln: 1,
	}
	if specialRules != nil {
		form.MatchRules = []conf.MatchRule{{SpecialRules: specialRules}}
	}
	sc, err := NewScanner(ScannerOption{
		VulnForm:         &form,
		Flow:             &conf.HttpCapturedFlow{URL: srvURL + "/", Method: "GET"},
		TaskIde:          "shiro-key-test",
		UUID:             "uuid-shiro-key-test",
		Timeout:          10,
		MaxRetry:         0,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

// TestShiroBruteEndToEndCBC B：CBC 模式命中（正确密钥故意放在字典中部，验证逐把遍历）。
func TestShiroBruteEndToEndCBC(t *testing.T) {
	dict := shiroTestDict()
	correctKey, _ := base64.StdEncoding.DecodeString(dict[len(dict)/3])
	mock := &shiroMock{correctKey: correctKey, gcmMode: false}
	srv := httptest.NewServer(mock)
	defer srv.Close()

	sc := newShiroScanner(t, srv.URL, nil)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("CBC 模式下的正确密钥未被检出")
	}
	joined := strings.Join(sc.privHitKeywords, ",")
	if !strings.Contains(joined, dict[len(dict)/3]) {
		t.Fatalf("命中证据未包含正确密钥 %s: %v", dict[len(dict)/3], sc.privHitKeywords)
	}
	if mock.reqCount < 4 {
		t.Fatalf("请求次数异常偏少(%d)：探测/对照/逐把尝试/复核应至少 4 次", mock.reqCount)
	}
}

// TestShiroBruteEndToEndGCM B：GCM 模式（shiro >=1.4.2）也要端到端走通——
// CBC 全字典必失败（deleteMe），GCM 第一把（默认密钥）命中。
func TestShiroBruteEndToEndGCM(t *testing.T) {
	dict := shiroTestDict()
	correctKey, _ := base64.StdEncoding.DecodeString(dict[0])
	mock := &shiroMock{correctKey: correctKey, gcmMode: true}
	srv := httptest.NewServer(mock)
	defer srv.Close()

	sc := newShiroScanner(t, srv.URL, nil)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("GCM 模式下的正确密钥未被检出（CBC 全败后应切换 GCM 继续）")
	}
	if !strings.Contains(strings.Join(sc.privHitKeywords, ","), dict[0]) {
		t.Fatalf("命中证据未包含正确密钥 %s: %v", dict[0], sc.privHitKeywords)
	}
}

// TestShiroBruteSkipsWithoutSignature C：无 Shiro 特征的目标只发探针、不跑字典。
func TestShiroBruteSkipsWithoutSignature(t *testing.T) {
	mock := &shiroMock{correctKey: []byte("never-used-key!!"), gcmMode: true}
	// 让 mock 连探针的 deleteMe 都不回（真实场景：目标不是 Shiro）
	plain := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mock.reqCount++
		_, _ = w.Write([]byte("index page"))
	})
	srv := httptest.NewServer(plain)
	defer srv.Close()

	sc := newShiroScanner(t, srv.URL, nil)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("无 Shiro 特征的目标被误报")
	}
	if sc.privReqNum != 1 {
		t.Fatalf("无特征目标应只发 1 次探针请求,实际 %d 次（不应跑字典）", sc.privReqNum)
	}
}

// TestShiroOracleAnomalyAborts C：探针触发 deleteMe、但错误加密密钥**不**触发 ⇒ oracle
// 不可信 ⇒ 必须终止（继续跑会把每把密钥都误判成命中）。
func TestShiroOracleAnomalyAborts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("rememberMe"); err == nil && c.Value == "1" {
			w.Header().Add("Set-Cookie", "rememberMe=deleteMe; Path=/")
		}
		_, _ = w.Write([]byte("index page"))
	}))
	defer srv.Close()

	sc := newShiroScanner(t, srv.URL, nil)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("oracle 异常（错误密钥不触发 deleteMe）时被误报")
	}
	if sc.privReqNum > 3 {
		t.Fatalf("oracle 异常应立即终止,实际发送 %d 次请求（不应跑字典）", sc.privReqNum)
	}
}

// TestShiroBudgetStops C：专项规则 maxRequests 收紧预算 → 探测/对照消耗完后停止，不跑字典。
func TestShiroBudgetStops(t *testing.T) {
	dict := shiroTestDict()
	correctKey, _ := base64.StdEncoding.DecodeString(dict[len(dict)/2])
	mock := &shiroMock{correctKey: correctKey, gcmMode: false}
	srv := httptest.NewServer(mock)
	defer srv.Close()

	sc := newShiroScanner(t, srv.URL, []conf.SpecialRule{{"maxRequests": "2"}})
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("预算只够探测+对照时应停止而不是命中（正确密钥在字典中部,不可能被试到）")
	}
	if sc.privReqNum > 4 {
		t.Fatalf("预算收紧后请求次数应接近上限,实际 %d（预算未生效?）", sc.privReqNum)
	}
}

// ── 专项规则字典（2026-11-19 用户需求：字典进 vuln-000020.yaml SpecialRules.shiroKeys）──

// TestShiroKeyDictFromRules D：字典解析纯函数——非法行过滤、\n 字面转义兼容、顺序保持、去重。
func TestShiroKeyDictFromRules(t *testing.T) {
	good16 := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))      // 16 字节
	good32 := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")) // 32 字节
	dirty := base64.StdEncoding.EncodeToString([]byte("short"))                  // 非法长度
	notB64 := "!!!not-base64!!!"

	// 真实换行形态（yaml 块标量）：非法行过滤 + 重复条目去重（用户编辑粘贴重复行时按序取一次）
	got := shiroKeyDictFrom(good16 + "\n" + dirty + "\n" + notB64 + "\n\n" + good32 + "\n" + good16)
	if len(got) != 2 || got[0] != good16 || got[1] != good32 {
		t.Fatalf("真实换行解析结果异常: %v", got)
	}
	// 字面 \n 转义形态（GUI 单行编辑约定）
	got = shiroKeyDictFrom(good16+`\n`+good32)
	if len(got) != 2 {
		t.Fatalf("字面 \\n 转义未按换行拆分: %v", got)
	}
	// 空串 → nil（调用方回落内置字典）
	if shiroKeyDictFrom("") != nil || shiroKeyDictFrom("   ") != nil || shiroKeyDictFrom("\n\n") != nil {
		t.Fatal("空字典应返回 nil 以触发内置字典回落")
	}
	// 全非法 → nil
	if shiroKeyDictFrom(notB64+"\n"+dirty) != nil {
		t.Fatal("全非法条目应返回 nil 以触发内置字典回落")
	}
}

// TestShiroRuleDictOverridesEmbedded D：专项规则 shiroKeys 里放一把**不在内置字典里**的密钥
//（base64 of "RuleDictTestKey!"，16 字节合法 AES-128）且 mock 以它为正确密钥——
// 只有规则字典被采用才可能命中。
func TestShiroRuleDictOverridesEmbedded(t *testing.T) {
	ruleKey := base64.StdEncoding.EncodeToString([]byte("RuleDictTestKey!"))
	raw, _ := base64.StdEncoding.DecodeString(ruleKey)
	mock := &shiroMock{correctKey: raw, gcmMode: false}
	srv := httptest.NewServer(mock)
	defer srv.Close()

	// 规则字典两把（均为 16 字节合法 AES 密钥）：第一把错误（触发 deleteMe），第二把正确（命中）
	// ——同时验证"逐把按序试"。
	sc := newShiroScanner(t, srv.URL, []conf.SpecialRule{{
		"shiroKeys": base64.StdEncoding.EncodeToString([]byte("WrongKeyInRule!1")) + "\n" + ruleKey,
	}})
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("专项规则 shiroKeys 中的正确密钥未被命中（规则字典未生效?）")
	}
	if !strings.Contains(strings.Join(sc.privHitKeywords, ","), ruleKey) {
		t.Fatalf("命中证据未包含规则字典密钥 %s: %v", ruleKey, sc.privHitKeywords)
	}
	if mock.reqCount > 8 {
		t.Fatalf("规则字典仅 2 把,请求次数 %d 异常（疑似回落了内置字典）", mock.reqCount)
	}
}

// TestShiroInvalidRuleDictFallsBack D：专项规则 shiroKeys 全非法 → 回落内置字典继续跑
//（预算收紧到只够探测+对照，验证它确实在跑字典而不是直接放弃）。
func TestShiroInvalidRuleDictFallsBack(t *testing.T) {
	mock := &shiroMock{correctKey: []byte("never-used-key!!"), gcmMode: false}
	srv := httptest.NewServer(mock)
	defer srv.Close()

	sc := newShiroScanner(t, srv.URL, []conf.SpecialRule{{
		"shiroKeys": "!!!not-base64!!!\nshort\n",
		"maxRequests": "2",
	}})
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("不应命中（正确密钥不在任何字典里）")
	}
	// 回落证明：若规则字典被判定为空（提前放弃），探针都不会发（privReqNum=0）；
	// 回落后内置字典继续跑，预算 2 被探测+对照耗尽 → privReqNum==2。
	if sc.privReqNum < 2 {
		t.Fatalf("全非法规则字典应回落内置字典继续跑,实际请求 %d 次（疑似直接放弃）", sc.privReqNum)
	}
}

// TestShiroEvidenceRows D：命中后 MatchEvidence 判定链 4 条留痕，命中密钥单独成行
//（2026-11-19 用户需求：判定规则展示里能直接看到成功的 key）。
func TestShiroEvidenceRows(t *testing.T) {
	dict := shiroTestDict()
	hitKey := dict[len(dict)/3]
	correctKey, _ := base64.StdEncoding.DecodeString(hitKey)
	mock := &shiroMock{correctKey: correctKey, gcmMode: false}
	srv := httptest.NewServer(mock)
	defer srv.Close()

	sc := newShiroScanner(t, srv.URL, nil)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("应命中")
	}
	ev := sc.MatchEvidence()
	if len(ev) != 4 {
		t.Fatalf("判定链应留痕 4 条 MatchEvidence,实际 %d 条", len(ev))
	}
	for i, row := range ev {
		if row.Index != i+1 {
			t.Fatalf("留痕第 %d 条 Index=%d,应从 1 连续递增", i+1, row.Index)
		}
		if !row.Hit {
			t.Fatalf("留痕第 %d 条应 Hit=true（整条判定链都是成立的判据）", i+1)
		}
	}
	// 命中密钥单独成行：第 3 条的 Evidence 直接以"命中密钥[key]"开头
	if !strings.HasPrefix(ev[2].Evidence, "命中密钥["+hitKey+"]") {
		t.Fatalf("第 3 条留痕未把命中密钥单独列出: %q", ev[2].Evidence)
	}
	// HitResponseIndex：探针/命中/复核行指向真实存在的快照；oracle 对照行（第 2 条）=-1
	//（对照包不进快照滚动窗口，语义"无独立判定包"，结论由探针与复核包佐证）。
	n := len(sc.lastSnapshots)
	for i, row := range ev {
		if i == 1 {
			if row.HitResponseIndex != -1 {
				t.Fatalf("留痕第 2 条（oracle 对照包已被滚动窗口丢弃）HitResponseIndex 应为 -1,实际 %d", row.HitResponseIndex)
			}
			continue
		}
		if row.HitResponseIndex < 0 || row.HitResponseIndex >= n {
			t.Fatalf("留痕第 %d 条 HitResponseIndex=%d 越界（快照共 %d）", i+1, row.HitResponseIndex, n)
		}
	}
	// 命中行的 HitResponseIndex 必须指向"命中那次请求"的快照（Cookie 含命中 rememberMe 值）
	hitIdx := ev[2].HitResponseIndex
	if !strings.Contains(sc.lastSnapshots[hitIdx].Cookie, "rememberMe=") {
		t.Fatalf("命中行指向的快照(%d)请求 Cookie 里没有 rememberMe: %q", hitIdx, sc.lastSnapshots[hitIdx].Cookie)
	}
}

// TestAutoJudgeSkipVulnId D：豁免集合钉死 vuln-000020（客户端上报闸门豁免口径，
// 控制器三处镜像见 falsePositiveFilter.go 注释）。
func TestAutoJudgeSkipVulnId(t *testing.T) {
	if !autoJudgeSkipVulnId("vuln-000020") {
		t.Fatal("vuln-000020 必须在自动误报/已修复豁免集合里")
	}
	if autoJudgeSkipVulnId("") || autoJudgeSkipVulnId("vuln-000019") || autoJudgeSkipVulnId("vuln-000019 ") {
		t.Fatal("其它模板不应被豁免")
	}
}
