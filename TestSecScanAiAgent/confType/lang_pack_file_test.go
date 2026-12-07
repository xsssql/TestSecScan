package confType

// lang_pack_file_test.go —— 语言包「内嵌 + 本地文件」就绪逻辑单测（2026-09-19，与控制器/扫描节点镜像）
//
// 覆盖四端一致的那套规则（见 LangPackFile.go / CLAUDE.md 2.14）：
//   文件缺失→写出内嵌；版本一致→不写（用户改动保留）；版本落后→合并回写（用户值优先）；
//   非内置语言→完全不碰；写盘被禁（TSS_LANG_NO_WRITE=1）→不写但仍返回合并视图。
// 外加两条护栏：指纹只随键集变化；仓库语言包的 _packVersion 必须等于当前指纹。
// ============================================================================

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// aiLangPackCNForTest 取内嵌中文包（测试用；缺失即 Fatal）
func aiLangPackCNForTest(t *testing.T) []byte {
	t.Helper()
	data, ok := langPackEmbedded("cn")
	if !ok || len(data) == 0 {
		t.Fatal("内嵌中文语言包缺失")
	}
	return data
}

// writeAiPack 往临时目录写一个语言包文件，返回路径
func writeAiPack(t *testing.T, dir, code string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, code+"-ai.json")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatalf("写测试语言包失败: %v", err)
	}
	return p
}

// mutatedAiPack 以内嵌包为底改一改，构造"用户改过 / 版本落后"的磁盘包。
//
//   - drop：要删掉的键（**相对 ai 节的键名**）
//   - set：要覆盖/新增的键值（**相对 ai 节**）
//   - version：写入的 `_packVersion`（空串 = 保留原值；传旧值即模拟"版本落后"）
func mutatedAiPack(t *testing.T, embedded []byte, drop string, set map[string]string, version string) []byte {
	t.Helper()
	var doc map[string]interface{}
	if err := json.Unmarshal(embedded, &doc); err != nil {
		t.Fatalf("解析内嵌包失败: %v", err)
	}
	sec, _ := doc["ai"].(map[string]interface{})
	if sec == nil {
		t.Fatal("内嵌包结构异常：缺少 ai 节")
	}
	if drop != "" {
		delete(sec, drop)
	}
	for k, v := range set {
		sec[k] = v
	}
	if version != "" {
		doc[PackVersionKey] = version
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("序列化测试包失败: %v", err)
	}
	return append(out, '\n')
}

// TestAiEnsurePackFileWritesWhenMissing 文件缺失 → 写出内嵌原文（逐字一致）。
func TestAiEnsurePackFileWritesWhenMissing(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cn-ai.json")

	content, action, err := EnsurePackFile(p, "cn")
	if err != nil {
		t.Fatalf("EnsurePackFile 失败: %v", err)
	}
	if action != PackActionWritten {
		t.Errorf("动作应为 %s，实际 %s", PackActionWritten, action)
	}
	if string(content) != string(aiLangPackCNForTest(t)) {
		t.Error("返回内容应等于内嵌原文")
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("文件未被写出: %v", err)
	}
	if string(got) != string(content) {
		t.Error("写出的文件内容应与返回内容一致（逐字保留内嵌原文，含键序）")
	}
}

// TestAiEnsurePackFileSkipsWhenVersionMatches 版本一致 → **不写文件**（用户改动保留）。
func TestAiEnsurePackFileSkipsWhenVersionMatches(t *testing.T) {
	dir := t.TempDir()
	disk := mutatedAiPack(t, aiLangPackCNForTest(t), "", map[string]string{
		"Agent-01": "用户改的任务开始文案",
	}, "")
	p := writeAiPack(t, dir, "cn", disk)

	content, action, err := EnsurePackFile(p, "cn")
	if err != nil || action != PackActionSkipped {
		t.Fatalf("动作应为 %s，实际 %s err=%v", PackActionSkipped, action, err)
	}
	if string(content) != string(disk) {
		t.Error("版本一致时应原样返回磁盘内容")
	}
	after, _ := os.ReadFile(p)
	if string(after) != string(disk) {
		t.Error("版本一致时**不得**改写文件（用户改动必须原样保留）")
	}
}

// TestAiEnsurePackFileMergesWhenVersionStale 版本落后 → 合并回写：补新键、保用户值。
func TestAiEnsurePackFileMergesWhenVersionStale(t *testing.T) {
	dir := t.TempDir()
	disk := mutatedAiPack(t, aiLangPackCNForTest(t), "LangPack-01", map[string]string{
		// 只改措辞、**保持占位符序列**：2026-10-04 起合并会纠正"占位符漂移"的磁盘值
		//（漂移会让调用点实参填不满、日志变成 %!(EXTRA …)），纯译文改动才保留用户值。
		"Agent-01": "用户改的任务开始文案: session=%s 漏洞=%q 目标=%s 模型=%s 最大轮数=%s 模式=%s",
		"MyOwn-99": "用户自加的键",
	}, "k1-oldver")
	p := writeAiPack(t, dir, "cn", disk)

	content, action, err := EnsurePackFile(p, "cn")
	if err != nil || action != PackActionMerged {
		t.Fatalf("动作应为 %s，实际 %s err=%v", PackActionMerged, action, err)
	}

	var merged map[string]interface{}
	if err := json.Unmarshal(content, &merged); err != nil {
		t.Fatalf("合并结果不是合法 JSON: %v", err)
	}
	sec := merged["ai"].(map[string]interface{})
	const userAgent01 = "用户改的任务开始文案: session=%s 漏洞=%q 目标=%s 模型=%s 最大轮数=%s 模式=%s"
	if sec["Agent-01"] != userAgent01 {
		t.Errorf("合并必须**保留用户改过的值**（占位符序列未变时磁盘优先），实际 %v", sec["Agent-01"])
	}
	if _, ok := sec["LangPack-01"]; !ok {
		t.Error("合并必须**补上程序新增的键**")
	}
	if sec["MyOwn-99"] != "用户自加的键" {
		t.Error("合并必须保留用户自加的键")
	}
	if merged[PackVersionKey] != PackFingerprint(aiLangPackCNForTest(t)) {
		t.Errorf("合并后必须写入新版本指纹，实际 %v", merged[PackVersionKey])
	}

	after, _ := os.ReadFile(p)
	if string(after) != string(content) {
		t.Error("合并结果应已回写磁盘")
	}
	if _, action2, _ := EnsurePackFile(p, "cn"); action2 != PackActionSkipped {
		t.Errorf("合并回写后再跑应 %s（否则每次启动都重写文件），实际 %s", PackActionSkipped, action2)
	}
}

// TestAiEnsurePackFileIgnoresNonEmbeddedLanguage 用户自加语言（如 hi-ai.json）→ 完全不碰文件。
func TestAiEnsurePackFileIgnoresNonEmbeddedLanguage(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "hi-ai.json")

	content, action, err := EnsurePackFile(p, "hi")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if action != PackActionNoEmbedded || content != nil {
		t.Errorf("非内置语言应返回 (%s, nil)，实际 (%s, %d 字节)", PackActionNoEmbedded, action, len(content))
	}
	if _, err := os.Stat(p); err == nil {
		t.Error("非内置语言**不得**被自动创建（否则会把用户语言包写坏）")
	}

	userPack := []byte("{\"ai\":{\"Agent-01\":\"उपयोगकर्ता\"}}\n")
	writeAiPack(t, dir, "hi", userPack)
	if _, action, _ := EnsurePackFile(p, "hi"); action != PackActionNoEmbedded {
		t.Errorf("用户自加语言的动作应为 %s，实际 %s", PackActionNoEmbedded, action)
	}
	after, _ := os.ReadFile(p)
	if string(after) != string(userPack) {
		t.Error("用户自加语言包**不得**被改写")
	}
}

// TestAiEnsurePackFileNoWriteEnvSuppressesWrite 测试/只读部署：禁止写盘但仍返回合并视图。
func TestAiEnsurePackFileNoWriteEnvSuppressesWrite(t *testing.T) {
	t.Setenv(LangNoWriteEnv, "1")
	dir := t.TempDir()
	disk := mutatedAiPack(t, aiLangPackCNForTest(t), "LangPack-01", nil, "k1-oldver")
	p := writeAiPack(t, dir, "cn", disk)

	content, action, err := EnsurePackFile(p, "cn")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if action != PackActionMerged {
		t.Errorf("动作应为 %s，实际 %s", PackActionMerged, action)
	}
	var merged map[string]interface{}
	_ = json.Unmarshal(content, &merged)
	if _, ok := merged["ai"].(map[string]interface{})["LangPack-01"]; !ok {
		t.Error("禁止写盘时仍应返回含新键的合并视图（内存兜底）")
	}
	after, _ := os.ReadFile(p)
	if string(after) != string(disk) {
		t.Error("TSS_LANG_NO_WRITE=1 时**不得**写盘（否则 go test 会污染仓库文件）")
	}
}

// TestAiPackFingerprintTracksContent 指纹随**内容**变化（2026-10-04 由"键集指纹"改为"内容指纹"）。
//
// 为什么必须含值：旧口径只看键集合，"只改译文 / 只修占位符"的上游修正就**永远不触发合并** ——
// 现场实测：Linux 节点就地升级新版二进制后，磁盘包里旧的错值（`main-02` 多一个 %s，崩溃日志
// 打 `%!s(MISSING)`）一直存活。含值之后，上游任何改动都触发一次合并回写。
// 注意"用户只改自己的译文"依旧不会触发：指纹算的是**内嵌包**，用户改动只影响磁盘包。
func TestAiPackFingerprintTracksContent(t *testing.T) {
	base := aiLangPackCNForTest(t)
	fp := PackFingerprint(base)
	if fp == "" {
		t.Fatal("指纹计算失败")
	}
	// ① 只改一个值 → 指纹**必须**变（否则上游修正永远到不了已装机）
	if got := PackFingerprint(mutatedAiPack(t, base, "", map[string]string{"Agent-01": "改了"}, "")); got == fp {
		t.Error("改值必须改变指纹（否则\"只改译文\"的上游修正无法触发合并落地）")
	}
	// ② 删一个键 → 指纹变
	if got := PackFingerprint(mutatedAiPack(t, base, "LangPack-01", nil, "")); got == fp {
		t.Error("删键必须改变指纹")
	}
	// ③ 加一个键 → 指纹变
	if got := PackFingerprint(mutatedAiPack(t, base, "", map[string]string{"NewKey-01": "x"}, "")); got == fp {
		t.Error("加键必须改变指纹")
	}
	// ④ 内容完全一致 → 指纹一致（确定性：与 map 遍历顺序无关）
	if got := PackFingerprint(append([]byte(nil), base...)); got != fp {
		t.Errorf("同样内容必须得到同样指纹（map 遍历顺序不应影响）：%s != %s", got, fp)
	}
	// ⑤ 非法 JSON → 空指纹
	if got := PackFingerprint([]byte("{不是 json")); got != "" {
		t.Errorf("非法 JSON 应返回空指纹，实际 %q", got)
	}
}

// TestAiEmbeddedPackVersionMatchesFingerprint 仓库语言包里的 _packVersion 必须等于当前指纹。
func TestAiEmbeddedPackVersionMatchesFingerprint(t *testing.T) {
	for _, code := range []string{"cn", "en"} {
		data, ok := langPackEmbedded(code)
		if !ok {
			t.Fatalf("内嵌语言包缺失: %s", code)
		}
		want := PackFingerprint(data)
		if got := packVersionOf(data); got != want {
			t.Errorf("[%s] _packVersion=%q 与当前键集指纹 %q 不一致 —— "+
				"新增/删除文案键后必须同步更新语言包里的 _packVersion", code, got, want)
		}
	}
}

// TestAiLoadLangByCodeWritesEmbeddedPackWhenMissing 全新节点（目录里没有任何语言包）→ 加载即写出内嵌包。
//
// 这是"各端自足"的端到端证据：AiAgent 不依赖控制器/其它节点、不依赖预置文件，自己把包写出来。
// 同时验证用户自加语言**不会被创建**，而是回落默认语言。
func TestAiLoadLangByCodeWritesEmbeddedPackWhenMissing(t *testing.T) {
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, "AiConfig")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	root := dir + string(filepath.Separator)
	t.Cleanup(func() { _, _ = LoadLangByCode(root, LangDefaultCode()) })

	// ① 中文：文件缺失 → 写出内嵌原文
	file, err := LoadLangByCode(root, "cn")
	if err != nil {
		t.Fatalf("加载中文包失败: %v", err)
	}
	if file != "cn-ai.json" {
		t.Fatalf("应解析到 cn-ai.json，实际 %q", file)
	}
	written, err := os.ReadFile(filepath.Join(cfgDir, "cn-ai.json"))
	if err != nil {
		t.Fatalf("全新节点上应写出内嵌语言包，实际未写出: %v", err)
	}
	if string(written) != string(aiLangPackCNForTest(t)) {
		t.Error("写出的应是内嵌原文（逐字保留格式与键序）")
	}

	// ② 英文：同样写出自己的包（**不得**被中文包顶替）
	if _, err := LoadLangByCode(root, "en"); err != nil {
		t.Fatalf("加载英文包失败: %v", err)
	}
	enWant, _ := langPackEmbedded("en")
	enWritten, err := os.ReadFile(filepath.Join(cfgDir, "en-ai.json"))
	if err != nil || string(enWritten) != string(enWant) {
		t.Errorf("英文包应被写出且等于内嵌原文（err=%v）", err)
	}

	// ③ 用户自加语言：不创建文件，回落默认语言
	if f, err := LoadLangByCode(root, "hi"); err != nil || f != "cn-ai.json" {
		t.Errorf("非内置语言应回落 cn-ai.json，实际 %q err=%v", f, err)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "hi-ai.json")); err == nil {
		t.Error("**不得**为用户自加语言造文件（否则用户语言包会被程序写坏）")
	}
}
