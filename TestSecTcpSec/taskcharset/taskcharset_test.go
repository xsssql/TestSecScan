package taskcharset

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// 各编码的基准字节（由 Python 独立生成，**不是**用本包自己算出来的 —— 否则是自证）：
//
//	"中文测试" GBK   = D6 D0 CE C4 B2 E2 CA D4
//	"中文测试" UTF-8 = E4 B8 AD E6 96 87 E6 B5 8B E8 AF 95
//	"中文"     Big5  = A4 A4 A4 E5
//	"あ"      SJIS  = 82 A0
//	"é"       Latin1= E9
var (
	gbkZhongWenCeShi = []byte{0xD6, 0xD0, 0xCE, 0xC4, 0xB2, 0xE2, 0xCA, 0xD4}
	big5ZhongWen     = []byte{0xA4, 0xA4, 0xA4, 0xE5}
	sjisA            = []byte{0x82, 0xA0}
)

// ─────────────────────────────────────────────────────────────────
// ① 恒等底线：UTF-8 / ASCII / 空 / 未识别 都必须逐字节零改动
// ─────────────────────────────────────────────────────────────────

// TestIdentityNeverTouchesBytes 全 0x00-0xFF 的字节串在"不做转换"的设置下必须原样往返。
//
// 这条是整条链路的**安全底线**：绝大多数站点是 UTF-8，本功能上线后它们的行为
// 必须与历史**逐字节**一致。任何"顺手也走一遍 transform"的改动都会在这里变红。
//
// 注意区分两个概念（曾经混为一谈会写出假绿护栏）：
//   - **静态恒等**（`UTF-8` / `ASCII`）：模式就是 ModeIdentity，永不转换；
//   - **运行时不动字节**（`Auto` / 空值 且尚未探测到声明）：模式是 ModeAuto，
//     但当前没有可用的编码 ⇒ 必须原样返回。它**不是**恒等模式，一旦探测到
//     charset 就会开始转换 —— 所以不能拿 `IsIdentity()` 当"字节安全"的判据。
func TestIdentityNeverTouchesBytes(t *testing.T) {
	all := make([]byte, 256)
	for i := 0; i < 256; i++ {
		all[i] = byte(i)
	}
	str := string(all)

	// （a）静态恒等：模式恒等 = 永不转换
	for _, spec := range []string{"UTF-8", "utf8", "ASCII", "us-ascii"} {
		s := New(spec)
		if !s.IsIdentity() {
			t.Fatalf("[%s] 应是静态恒等", spec)
		}
		if s.Decode(all) != str {
			t.Fatalf("[%s] Decode 改写了字节", spec)
		}
		if !bytes.Equal(s.Encode(str), []byte(str)) {
			t.Fatalf("[%s] Encode 改写了字节", spec)
		}
	}

	// （b）Auto / 空值：未探测到声明前必须原样返回
	for _, spec := range []string{"", "Auto", "auto"} {
		s := New(spec)
		if s.Mode() != ModeAuto {
			t.Fatalf("[%s] 应是自动识别模式", spec)
		}
		if s.Decode(all) != str || s.DecodeDetect("", all) != str {
			t.Fatalf("[%s] 未探测到声明时不得改写字节", spec)
		}
		if !bytes.Equal(s.Encode(str), []byte(str)) {
			t.Fatalf("[%s] 未探测到声明时不得改写字节（Encode）", spec)
		}
	}
}

// TestGarbageSpecDegradesToIdentityWithCallback 无法识别的编码名必须降级为恒等，且回调一次。
//
// 静默降级是本项目红线（用户选了编码却仍按 UTF-8 跑 = 无人能发现的退化），
// 因此必须留下痕迹。
func TestGarbageSpecDegradesToIdentityWithCallback(t *testing.T) {
	old := OnUnsupported
	defer func() { OnUnsupported = old }()

	var seen []string
	var mu sync.Mutex
	OnUnsupported = func(spec string) {
		mu.Lock()
		seen = append(seen, spec)
		mu.Unlock()
	}

	s := New("NO-SUCH-ENCODING-42")
	if !s.IsIdentity() {
		t.Fatal("未识别的编码名必须降级为恒等")
	}
	if b := s.Encode("中文"); string(b) != "中文" {
		t.Fatal("降级后应原样返回 UTF-8 字节")
	}
	mu.Lock()
	n := len(seen)
	mu.Unlock()
	if n != 1 || seen[0] != "NO-SUCH-ENCODING-42" {
		t.Fatalf("应回调一次并带上原始设置值，实际 %v", seen)
	}
}

// ─────────────────────────────────────────────────────────────────
// ② 固定编码：GBK / Big5 / Shift_JIS / ISO-8859-1(带括号后缀)
// ─────────────────────────────────────────────────────────────────

// TestFixedGBKEncodeDecodeMatchesReferenceBytes 编码结果必须等于独立算出的基准字节。
func TestFixedGBKEncodeDecodeMatchesReferenceBytes(t *testing.T) {
	s := New("GBK")
	if s.IsIdentity() {
		t.Fatal("GBK 不应是恒等")
	}
	got := s.Encode("中文测试")
	if !bytes.Equal(got, gbkZhongWenCeShi) {
		t.Fatalf("GBK 编码不符：got % X want % X", got, gbkZhongWenCeShi)
	}
	if back := s.Decode(gbkZhongWenCeShi); back != "中文测试" {
		t.Fatalf("GBK 解码不符：%q", back)
	}
}

// TestFixedOtherCharsets 其余常用编码也要真的生效（防止只有 GBK 写死能过）
func TestFixedOtherCharsets(t *testing.T) {
	cases := []struct {
		spec, text string
		want       []byte
	}{
		{"Big5", "中文", big5ZhongWen},
		{"Shift_JIS", "あ", sjisA},
	}
	for _, c := range cases {
		s := New(c.spec)
		if s.IsIdentity() {
			t.Fatalf("[%s] 不应是恒等", c.spec)
		}
		if got := s.Encode(c.text); !bytes.Equal(got, c.want) {
			t.Fatalf("[%s] 编码不符：got % X want % X", c.spec, got, c.want)
		}
		if back := s.Decode(c.want); back != c.text {
			t.Fatalf("[%s] 解码不符：%q", c.spec, back)
		}
	}
}

// TestBracketSuffixSpecIsStripped GUI 下拉里 ISO-8859-1 带 "(Raw)" 后缀，必须能识别。
//
// 如果括号后缀没被剥掉，`New("ISO-8859-1(Raw)")` 会落到"未识别 → 恒等"，
// 拉丁站点上的 é 就发不出去 —— 属于"选了没生效"的静默退化，必须钉住。
func TestBracketSuffixSpecIsStripped(t *testing.T) {
	s := New("ISO-8859-1(Raw)")
	if s.IsIdentity() {
		t.Fatal("ISO-8859-1(Raw) 应被剥成 ISO-8859-1 后生效，而不是降级恒等")
	}
	if got := s.Encode("é"); !bytes.Equal(got, []byte{0xE9}) {
		t.Fatalf("ISO-8859-1 编码不符：got % X want E9", got)
	}
}

// TestEncodeNeverTouchesNonUTF8Bytes 非法 UTF-8 的字符串是**载荷字节**，不是文本，必须原样发出。
//
// 场景（真机存在）：POC 模板用 `hexDecode(...)` / `unquote(PK\x03\x04…)` 还原二进制体
// （压缩包上传、图片马、`\x00` 截断串）；AI 用 `body_hex` / `body_b64` 传二进制体。
// 这些内容在 Go 里就是一个含非法 UTF-8 序列的 string —— 若再按站点编码"转"一次，
// GBK 编码器会把非法序列换成 `?`/U+FFFD，载荷被打坏，且**不报错**（最难查的一类）。
//
// 判据与 Decode 的兜底对称：看不懂就别动。
func TestEncodeNeverTouchesNonUTF8Bytes(t *testing.T) {
	// PK\x03\x04…（ZIP 头）+ GBK 字节的 "中文"（D6D0 CEC4）—— 两段都是非法 UTF-8
	payload := string([]byte{0x50, 0x4B, 0x03, 0x04, 0x14, 0x00, 0xD6, 0xD0, 0xCE, 0xC4, 0x00})
	if utf8.ValidString(payload) {
		t.Fatal("测试前提错误：该载荷应当是非法 UTF-8")
	}
	for _, spec := range []string{"GBK", "Big5", "Shift_JIS", "ISO-8859-1", "utf-16"} {
		s := New(spec)
		if got := s.Encode(payload); !bytes.Equal(got, []byte(payload)) {
			t.Fatalf("[%s] 非法 UTF-8 载荷被改写了：got % X want % X", spec, got, []byte(payload))
		}
	}
	// Auto 探明为 GBK 之后同样不得碰载荷
	sa := New("Auto")
	sa.DecodeDetect("text/html; charset=gbk", gbkZhongWenCeShi)
	if got := sa.Encode(payload); !bytes.Equal(got, []byte(payload)) {
		t.Fatalf("[Auto→gbk] 非法 UTF-8 载荷被改写了：got % X", got)
	}

	// 反向断言：**合法** UTF-8 的中文必须照常转码（防止把上面那条守成了"永不转码"）
	if got := New("GBK").Encode("中文测试"); !bytes.Equal(got, gbkZhongWenCeShi) {
		t.Fatalf("合法 UTF-8 文本必须仍按 GBK 转码，实际 % X", got)
	}
}

// TestRegisterSpecIfAbsentKeepsExisting 已登记的任务不得被后到的设置值覆盖。
//
// 场景：「AI 构建 POC」由控制器独立派发（AiAgent 侧无会话），会带 PageEncoding 来登记；
// 而会话可能**先于**它登记、且已探测并固定站点编码 —— 覆盖等于把探测结果丢掉。
func TestRegisterSpecIfAbsentKeepsExisting(t *testing.T) {
	const ide = "task-absent-case"
	defer Unregister(ide)

	// 无既有登记 ⇒ 按传入值建
	got := RegisterSpecIfAbsent(ide, "GBK")
	if got == nil || strings.ToLower(got.ResolvedName()) != "gbk" {
		t.Fatalf("首次登记应按 GBK 生效，实际 %v", got)
	}
	// 已有登记 ⇒ 原样返回既有实例，不覆盖
	again := RegisterSpecIfAbsent(ide, "Shift_JIS")
	if again != got {
		t.Fatal("已登记时不得新建/覆盖，必须返回既有 Set（否则会丢掉 Auto 已探测固定的编码）")
	}
	if strings.ToLower(again.ResolvedName()) != "gbk" {
		t.Fatalf("既有编码被改动了：%q", again.ResolvedName())
	}
	// 空 taskIde 不得落表（防"未登录任务"把注册表塞满）
	if RegisterSpecIfAbsent("", "GBK") == nil {
		t.Fatal("空 taskIde 应返回恒等实例而不是 nil")
	}
}

// TestNeedsDetectGuardsTheAutoShortCircuitTrap ★ 钉住"用 Passthrough() 决定要不要解码"这个陷阱。
//
// 真实缺陷（2026-10-11，本功能首次接线时踩到）：各个"入站解码"落点原先都写成
//
//	if cs.Passthrough() { return string(resp.Body) }   // ← 想把恒等站点短路掉
//	return cs.DecodeDetect(ct, resp.Body)
//
// 而 **Auto 尚未探明时 `Passthrough()` 也是 true**（Auto 的语义正是"先不做转换、边看边定"）
// ⇒ `DecodeDetect` 被整个短路，Auto **永远不去探测**，自动识别静默退化成 UTF-8。
// 症状：界面与日志全都正常（日志里 `ResolvedName()` 打印 "utf-8" 看起来也合理），
// 只有"GBK 站点上含中文的 POC 明明该命中却没命中"。
//
// 因此本用例把两者的关系钉死：`NeedsDetect()` 就是那个"现在还不能短路"的判据。
func TestNeedsDetectGuardsTheAutoShortCircuitTrap(t *testing.T) {
	auto := New("Auto")
	// 陷阱本体：Auto 未探明时这两个判断同时为 true —— 单看 Passthrough() 必然误判
	if !auto.Passthrough() {
		t.Fatal("Auto 未探明时应 Passthrough()==true（不做转换）")
	}
	if !auto.NeedsDetect() {
		t.Fatal("Auto 未探明时 NeedsDetect() 必须为 true —— 否则调用方会把探测短路掉")
	}
	// `Passthrough() && !NeedsDetect()` 才是"可以安全短路"
	if auto.Passthrough() && !auto.NeedsDetect() {
		t.Fatal("Auto 未探明时不得判定为'可短路'")
	}

	// 探明后：不再需要探测，且（探明为 utf-8 时）回到零开销短路
	auto.DecodeDetect("text/html; charset=gbk", gbkZhongWenCeShi)
	if auto.NeedsDetect() {
		t.Fatal("探明并固定后不应再需要探测")
	}

	// 探明为 UTF-8（真实响应头声明）⇒ 既不需要探测、也不做转换 = 可短路
	u := New("Auto")
	u.DecodeDetect("text/html; charset=utf-8", []byte("中文"))
	if u.NeedsDetect() {
		t.Fatal("探明为 utf-8 后不应再需要探测")
	}
	if !u.Passthrough() {
		t.Fatal("探明为 utf-8 后应当 Passthrough（零转换）")
	}

	// 恒等 / 固定编码都没有"待探测"这回事 ⇒ 永远 false
	for _, spec := range []string{"UTF-8", "ASCII", "GBK", "Big5", "不认识的名字"} {
		s := New(spec)
		if s.NeedsDetect() {
			t.Fatalf("[%s] 非 Auto 模式不得需要探测（否则会把恒等/固定编码也拖进探测分支）", spec)
		}
	}
	// ★ 空值是 Auto 的**等价写法**（GUI 未设置时就是空）—— 它同样需要探测，
	//   把空值当成"恒等"会让"没填过编码"的任务永远不做自动识别。
	if !New("").NeedsDetect() {
		t.Fatal("空值等价于 Auto，必须需要探测")
	}
	if (*Set)(nil).NeedsDetect() {
		t.Fatal("nil Set 不得需要探测")
	}
}

// ─────────────────────────────────────────────────────────────────
// ③ Auto：有声明才固定，无声明兜底 UTF-8
// ─────────────────────────────────────────────────────────────────

// TestAutoFixesFromContentTypeThenReuses 响应头声明 charset 后，该 host 整任务复用。
//
// "探测一次后任务内固定"是定稿口径：否则同一站点不同页面（有的带声明有的不带）
// 会让编码逐包抖动，同一份 POC 时而命中时而漏报。
func TestAutoFixesFromContentTypeThenReuses(t *testing.T) {
	s := New("Auto")
	body := gbkZhongWenCeShi
	if got := s.DecodeDetect("text/html; charset=gbk", body); got != "中文测试" {
		t.Fatalf("按响应头 charset=gbk 解码失败：%q", got)
	}
	if !s.Fixed() {
		t.Fatal("探测确定后必须固定")
	}
	if name := s.ResolvedName(); strings.ToLower(name) != "gbk" {
		t.Fatalf("固定后的编码名应是 gbk，实际 %q", name)
	}
	// 第二次：即使这次**没有**任何声明，也必须沿用已固定的 gbk（否则就抖动了）
	if got := s.DecodeDetect("", body); got != "中文测试" {
		t.Fatalf("站点已固定 gbk，后续无声明响应仍应按 gbk 解码：%q", got)
	}
}

// TestAutoFixesFromHTMLMeta 页面 <meta charset> 也要能识别
func TestAutoFixesFromHTMLMeta(t *testing.T) {
	s := New("auto")
	html := append([]byte(`<html><head><meta charset="gbk"><title>`), gbkZhongWenCeShi...)
	html = append(html, []byte(`</title></head></html>`)...)
	got := s.DecodeDetect("text/html", html)
	if !strings.Contains(got, "中文测试") {
		t.Fatalf("meta charset=gbk 应被识别：%q", got)
	}
	if !s.Fixed() {
		t.Fatal("meta 声明后必须固定")
	}
}

// TestAutoWithoutDeclarationKeepsBytes 无任何声明时必须**原样保留字节**（兜底 UTF-8）且**不固定**。
//
// 不能去猜 —— x/net 的嗅探在无声明时会给出 windows-1252（且 certain=false）。
// 若我们听信它，就会把所有**未声明编码**的站点（数量相当多，尤其是老站与纯 JSON 接口）
// 的响应字节整体改写成乱码，比不转换更糟。
func TestAutoWithoutDeclarationKeepsBytes(t *testing.T) {
	s := New("Auto")
	body := []byte("hello world, no charset declared at all")
	if got := s.DecodeDetect("", body); got != string(body) {
		t.Fatalf("无声明时应原样保留：%q", got)
	}
	if s.Fixed() {
		t.Fatalf("探测不确定时**不应**固定，实际固定成 %q", s.ResolvedName())
	}
	// 紧接着来一个带声明的响应，仍应能被探测到（证明"不固定"确实留出了探测机会）
	s.DecodeDetect("text/html; charset=gbk", gbkZhongWenCeShi)
	if !s.Fixed() {
		t.Fatal("首个不确定响应之后，带声明的响应仍应能固定")
	}
}

// TestAutoThenEncodeUsesFixedCharset 一旦固定，**出站请求**也必须用该编码。
//
// 这是「POC 里的中文 payload 要按站点编码发出」的核心：如果响应侧认了 GBK
// 而出站侧还发 UTF-8，GBK 站点收到的 payload 仍是乱码，POC 照样失效。
// 出站与入站必须共用**同一个**固定结果，否则就是半个功能。
func TestAutoThenEncodeUsesFixedCharset(t *testing.T) {
	s := New("Auto")
	// 先探测固定
	s.DecodeDetect("text/html; charset=gbk", gbkZhongWenCeShi)
	got := s.Encode("中文测试")
	if !bytes.Equal(got, gbkZhongWenCeShi) {
		t.Fatalf("固定 gbk 后出站应按 gbk 编码：got % X want % X", got, gbkZhongWenCeShi)
	}
	// 未探测过的任务出站必须保持 UTF-8
	fresh := New("Auto")
	if b := fresh.Encode("中文测试"); !bytes.Equal(b, []byte("中文测试")) {
		t.Fatalf("未探测的任务应保持 UTF-8：% X", b)
	}
}

// TestSniffOnlyTrustsExplicitDeclarations 探测**只认明确声明**，绝不猜。
//
// 这组用例是为了钉住一个真实踩过的坑：`x/net/html/charset.DetermineEncoding` 对
// **HTML meta 探测返回 certain=false**（只有 BOM 与响应头才是 true）。如果照 `certain`
// 判断，中文老站最常见的 `<meta charset=gbk>` 声明会被整个漏掉，表现为
// "Auto 对 GBK 站点毫无作用"——静默失效，极难定位。
func TestSniffOnlyTrustsExplicitDeclarations(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		body        string
		wantName    string
		wantOK      bool
	}{
		{"响应头 charset", "text/html; charset=GBK", "", "GBK", true},
		{"响应头 charset 带引号与多余参数", `text/html; charset="gb2312"; foo=bar`, "", "gb2312", true},
		{"响应头畸形（正则兜底）", "text/html charset=gbk junk", "", "gbk", true},
		{"meta charset", "", `<html><head><meta charset="gbk">`, "gbk", true},
		{"meta http-equiv", "", `<meta http-equiv="Content-Type" content="text/html; charset=gb2312">`, "gb2312", true},
		{"meta 单引号", "", `<meta charset='big5'>`, "big5", true},
		{"BOM UTF-8", "", "\xef\xbb\xbf<html>", "utf-8", true},
		{"无任何声明", "", `{"code":0,"msg":"ok"}`, "", false},
		{"纯 ASCII HTML 无声明", "", `<html><body>hi</body></html>`, "", false},
		// ★ 显式声明 windows-1252 必须被采纳，而不是被当成"没声明"
		{"显式 windows-1252", "text/html; charset=windows-1252", "", "windows-1252", true},
	}
	for _, c := range cases {
		gotName, gotOK := Sniff(c.contentType, []byte(c.body))
		if gotOK != c.wantOK || (gotOK && !strings.EqualFold(gotName, c.wantName)) {
			t.Fatalf("[%s] got (%q,%v) want (%q,%v)", c.name, gotName, gotOK, c.wantName, c.wantOK)
		}
	}

	// HTML5 规定声明只在**前 1024 字节**内有效：更靠后的 meta 不得被采纳。
	// （否则一个把 meta 写在 2KB 处的页面会让"探测"变成"全文搜索"，既慢又容易误判）
	pad := strings.Repeat("<!-- x -->", 200)
	if _, ok := Sniff("", []byte(pad+`<meta charset="gbk">`)); ok {
		t.Fatal("超出 1024 字节窗口的 meta 不应被采纳")
	}
}

// TestAutoHonorsDeclaredWindows1252 显式声明 windows-1252 时不能退化成 UTF-8。
//
// 反例对照：如果按 x/net 的 `certain` 判断，这条声明会返回 certain=true（响应头路径）
// 其实没问题；但**若声明写在 meta 里**就会变成 certain=false 而被丢弃。
func TestAutoHonorsDeclaredWindows1252(t *testing.T) {
	s := New("Auto")
	body := []byte{0xE9, 0x20, 0xE8} // é è（windows-1252 / ISO-8859-1）
	if got := s.DecodeDetect("text/html; charset=windows-1252", body); got != "é è" {
		t.Fatalf("windows-1252 未被采纳：%q", got)
	}
	if !s.Fixed() {
		t.Fatal("响应头声明后应固定")
	}
}

// ─────────────────────────────────────────────────────────────────
// ④ 可逆性：Encode(Decode(站点字节)) == 站点字节
// ─────────────────────────────────────────────────────────────────
//
// 这条性质是整套设计的支点：响应侧 `Decode` 出来的 UTF-8 文本，会被 POC 用
// `{{resp:N:body}}` 取出来再拼进下一个请求体，出站时又经 `Encode` 编回站点字节。
// 若不可逆，就会出现"取出来的内容再发回去已经变了"的隐性损坏（且**不会报错**）。
//
// 注：hex 匹配**不**依赖本性质 —— 它走 `extractTargetBytes` 直接拿服务器原始字节
// （见 scanVuln/matcher.go），因为"编回来"对非法字节序列必然有损。
func TestEncodeDecodeRoundTripIsLossless(t *testing.T) {
	s := New("GBK")
	raw := gbkZhongWenCeShi
	back := s.Encode(s.Decode(raw)) // 站点字节 → UTF-8 → 站点字节
	if !bytes.Equal(back, raw) {
		t.Fatalf("GBK 往返不一致：got % X want % X", back, raw)
	}
	// 恒等模式同样成立（且必须是同一批字节，不能有任何改写）
	id := New("UTF-8")
	if b := id.Encode(id.Decode(raw)); !bytes.Equal(b, raw) {
		t.Fatal("恒等模式往返不一致")
	}
	// 含非 UTF-8 字节的原始流：恒等模式必须逐字节原样
	all := make([]byte, 256)
	for i := 0; i < 256; i++ {
		all[i] = byte(i)
	}
	if b := id.Encode(id.Decode(all)); !bytes.Equal(b, all) {
		t.Fatal("恒等模式对任意字节流必须逐字节原样")
	}
}

// TestDecodeIsReversibleOrLeavesBytesAlone ★ 可逆性判据：非文本的字节**绝不**被静默改写。
//
// 真机实测（写成测试钉住）：`GBK` 解码器对二进制体**既不报错也不产生 U+FFFD**——
// PNG 头 `89 50 4E 47 0D 0A 1A 0A` 被解成 `塒NG\r\n\x1a\n`（`89 50` 被当成一个汉字）。
// 因此"看有没有报错 / 有没有替换符"两种判据都**拦不住**这类损坏，只能靠可逆性：
// 解出来的文本必须能编回同一串字节；编不回去就说明这不是该编码的文本 ⇒ 退回原始字节。
//
// 无论走哪条分支，`Encode(Decode(x)) == x` 都必须成立（这是"内部 UTF-8 / 边界转换"
// 整套设计的支点：上下文里存的文本被 POC 取出再用时，线协议上必须还是原字节）。
func TestDecodeIsReversibleOrLeavesBytesAlone(t *testing.T) {
	raws := [][]byte{
		{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, // PNG 头
		{0x50, 0x4B, 0x03, 0x04, 0x14, 0x00},             // ZIP 头
		{0x81, 0x40, 0xFE, 0xFE, 0xFF, 0x00, 0x80},       // 高位随机字节（含不可映射序列）
		{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46}, // JPEG 头
	}
	for _, spec := range []string{"GBK", "Big5", "Shift_JIS", "ISO-8859-1"} {
		s := New(spec)
		for _, raw := range raws {
			got := s.Encode(s.Decode(raw))
			if !bytes.Equal(got, raw) {
				t.Fatalf("[%s] 非文本字节被静默改写：% X → Decode → Encode → % X", spec, raw, got)
			}
		}
	}
	// 不可映射序列必须**整串退回原始字节视图**（而不是把坏字节换成 '?' 混在文本里）
	bad := []byte{0x81, 0x40, 0xFE, 0xFE, 0xFF, 0x00, 0x80}
	if got := New("GBK").Decode(bad); got != string(bad) {
		t.Fatalf("不可逆的字节串应原样退回，实际 %q", got)
	}
	// 反向断言：**文本**仍然照常解码（防把上面守成"永不解码"）
	if got := New("GBK").Decode(gbkZhongWenCeShi); got != "中文测试" {
		t.Fatalf("GBK 文本必须仍被正常解码，实际 %q", got)
	}
}

// ─────────────────────────────────────────────────────────────────
// ⑤ 注册表
// ─────────────────────────────────────────────────────────────────

// TestRegistryFallsBackToIdentity 未注册的任务必须拿到恒等实例，**绝不能返回 nil**
// （nil 会让调用方到处判空，漏一处就是空指针崩溃）。
func TestRegistryFallsBackToIdentity(t *testing.T) {
	if got := Get("never-registered"); got == nil {
		t.Fatal("未注册任务必须返回恒等实例，不得为 nil")
	} else if !got.IsIdentity() {
		t.Fatal("未注册任务必须是恒等")
	}
	if Get("").IsIdentity() != true {
		t.Fatal("空 taskIde 必须是恒等")
	}

	s := RegisterSpec("task-1", "GBK")
	if got := Get("task-1"); got != s {
		t.Fatal("已注册任务应取回同一个实例")
	}
	Unregister("task-1")
	if !Get("task-1").IsIdentity() {
		t.Fatal("注销后必须退回恒等")
	}
	// 不该 panic
	Unregister("")
	Register("", New("GBK"))
}

// TestConcurrentUseIsSafe 扫描引擎是多 goroutine 的：Auto 模式的"探测+固定"必须并发安全
// （用 `-race` 跑才算数）。
func TestConcurrentUseIsSafe(t *testing.T) {
	s := New("Auto")
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.DecodeDetect("text/html; charset=gbk", gbkZhongWenCeShi)
			_ = s.Encode("中文测试")
			_ = s.Decode(gbkZhongWenCeShi)
			_ = s.ResolvedName()
		}()
	}
	wg.Wait()
	if got := s.Decode(gbkZhongWenCeShi); got != "中文测试" {
		t.Fatalf("并发后解码结果应稳定：%q", got)
	}
}

// TestNilSetIsSafe nil 接收者（如宿主未初始化）必须安全降级为恒等，而不是 panic
func TestNilSetIsSafe(t *testing.T) {
	var s *Set
	if !s.IsIdentity() {
		t.Fatal("nil Set 应视为恒等")
	}
	if b := s.Encode("中文"); string(b) != "中文" {
		t.Fatal("nil Set Encode 应原样返回")
	}
	if got := s.Decode([]byte{0x89, 0xFF}); string(got) != string([]byte{0x89, 0xFF}) {
		t.Fatal("nil Set Decode 应原样返回")
	}
}
