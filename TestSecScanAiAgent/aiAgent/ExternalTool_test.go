package aiAgent

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// ExternalTool 单测（2026-09-19）
// ============================================================================
// 最要紧的一条是**跨模块夹具**：包摘要算法必须与控制器 config.ExtToolPackageDigest 完全一致。
// 两侧各有一份同值常量（extToolFixtureDigest），任一侧改了算法都会有一侧失败——
// 这是唯一能在编译期之外挡住"控制器签的摘要 AiAgent 算不出来"的机制。
// ============================================================================

var extToolFixtureFiles = map[string]string{
	"tool.json":      `{"name":"demo_tool"}`,
	"bin/tool.exe":   "MZ-fake-exe",
	"bin/lib.dll":    "fake-dll",
	"bin/helper.dll": "helper",
	"sig.json":       `{"shouldBeIgnored":true}`,
}

// extToolFixtureDigest 与 TestSecController/config/ExternalTool_test.go 的同名常量必须一致
const extToolFixtureDigest = "bf3c6f850ea7fd2deeddd647f9d17911e370a3cb81c49caf43fa8286c6f12140"

func writeExtToolFixture(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
}

// prepareExtToolDir 建一个"清单完整 + 入口存在"的工具目录（夹具里的 tool.json 只是占位内容，
// 真正参与注册的是下面写入的完整清单）。
// 注意顺序：先覆盖 tool.json 再算摘要/签名，否则摘要与实际文件不符。
func prepareExtToolDir(t *testing.T, dir, name string, perm int) {
	t.Helper()
	writeExtToolFixture(t, dir, extToolFixtureFiles)
	if err := extToolWriteManifest(dir, &conf.ExtToolManifest{
		Name: name, Description: name + " 描述", Entry: "bin/tool.exe",
		Runtime: conf.ExtToolRuntimeExec, Perm: perm, TimeoutSec: 30,
	}); err != nil {
		t.Fatalf("写入清单失败: %v", err)
	}
}

// signExtToolDirForTest 用给定私钥对目录签名（摘要以当前磁盘内容为准）
func signExtToolDirForTest(t *testing.T, dir, pubB64 string, priv ed25519.PrivateKey, note string) conf.ExtToolSigInfo {
	t.Helper()
	digest, count, err := extToolPackageDigest(dir)
	if err != nil {
		t.Fatalf("计算摘要失败: %v", err)
	}
	sig := conf.ExtToolSigInfo{
		PackageHash:   hex.EncodeToString(digest),
		UserPubkey:    pubB64,
		UserSignature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, digest)),
		SignStatus:    conf.ExtToolSignVerified,
		SignSource:    conf.ExtToolSourceController,
		FileCount:     count,
		SignNote:      note,
	}
	if err := extToolWriteSig(dir, &sig); err != nil {
		t.Fatalf("写入签名失败: %v", err)
	}
	return sig
}

func newTestKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return pub, priv, base64.StdEncoding.EncodeToString(pub)
}

// withExtToolRoot 把外部工具根目录指向临时目录。
// conf.GetDIr() 取进程工作目录，测试里无法直接改；这里改用 GConf 无关的方式——
// 直接设置内部变量 extToolRootOverride（见 ExternalTool.go 的 extToolRootDir 实现）。
func withExtToolRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	prev := extToolRootOverride
	extToolRootOverride = root
	t.Cleanup(func() {
		extToolRootOverride = prev
		extToolLock.Lock()
		extToolPub = nil
		extToolLoaded = make(map[string]*loadedExtTool)
		extToolLastReport = nil
		extToolLock.Unlock()
	})
	return root
}

func TestExtToolPackageDigestFixture(t *testing.T) {
	dir := t.TempDir()
	writeExtToolFixture(t, dir, extToolFixtureFiles)

	digest, count, err := extToolPackageDigest(dir)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if count != 4 {
		t.Fatalf("参与摘要的文件数 = %d, 期望 4（sig.json 应被排除）", count)
	}
	if got := hex.EncodeToString(digest); got != extToolFixtureDigest {
		t.Fatalf("包摘要 = %s\n期望 %s\n（必须与控制器 config.ExtToolPackageDigest 一致，否则签名无法互认）", got, extToolFixtureDigest)
	}
}

func TestExtToolVerifyRejectsUnsignedAndSelfSigned(t *testing.T) {
	dir := t.TempDir()
	writeExtToolFixture(t, dir, extToolFixtureFiles)

	// 无 sig.json → unsigned
	if status, _ := extToolVerifyDir(dir, nil); status != conf.ExtToolSignUnsigned {
		t.Fatalf("无签名状态 = %s, 期望 unsigned", status)
	}
	// 有签名但无公钥 → 不得放行
	if err := extToolWriteSig(dir, &conf.ExtToolSigInfo{
		PackageHash:   extToolFixtureDigest,
		UserSignature: base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize)),
	}); err != nil {
		t.Fatal(err)
	}
	if status, _ := extToolVerifyDir(dir, nil); status != conf.ExtToolSignFailed {
		t.Fatalf("无公钥时状态 = %s, 期望 verify_failed", status)
	}
	// 攻击者自签 → 用控制器公钥验签必须失败
	attackerPub, attackerPriv, _ := newTestKey(t)
	digest, _, err := extToolPackageDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := extToolWriteSig(dir, &conf.ExtToolSigInfo{
		PackageHash:   hex.EncodeToString(digest),
		UserSignature: base64.StdEncoding.EncodeToString(ed25519.Sign(attackerPriv, digest)),
	}); err != nil {
		t.Fatal(err)
	}
	controllerPub, _, _ := newTestKey(t)
	if status, _ := extToolVerifyDir(dir, controllerPub); status != conf.ExtToolSignFailed {
		t.Fatalf("自签工具用控制器公钥验签 = %s, 期望 verify_failed", status)
	}
	// 但用攻击者自己的公钥能通过 —— 证明"必须显式传期望公钥"这条约束真的在起作用
	if status, _ := extToolVerifyDir(dir, attackerPub); status != conf.ExtToolSignVerified {
		t.Fatal("自签工具用其自身公钥应能通过（说明验签确实用的是传入公钥）")
	}
}

func TestExtToolVerifyDetectsTampering(t *testing.T) {
	dir := t.TempDir()
	writeExtToolFixture(t, dir, extToolFixtureFiles)
	pub, priv, _ := newTestKey(t)
	digest, _, err := extToolPackageDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := extToolWriteSig(dir, &conf.ExtToolSigInfo{
		PackageHash:   hex.EncodeToString(digest),
		UserSignature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, digest)),
	}); err != nil {
		t.Fatal(err)
	}
	if status, _ := extToolVerifyDir(dir, pub); status != conf.ExtToolSignVerified {
		t.Fatal("前置条件失败：应验签通过")
	}
	// 塞一个额外 DLL（多 DLL 工具的典型攻击：把恶意 DLL 混进已签名目录）
	if err := os.WriteFile(filepath.Join(dir, "bin", "evil.dll"), []byte("evil"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status, _ := extToolVerifyDir(dir, pub); status != conf.ExtToolSignFailed {
		t.Fatalf("新增 DLL 后状态 = %s, 期望 verify_failed", status)
	}
}

func TestExtToolReloadOnlyRegistersVerified(t *testing.T) {
	root := withExtToolRoot(t)
	_, priv, pubB64 := newTestKey(t)
	if err := extToolSetPublicKey(pubB64); err != nil {
		t.Fatalf("设置公钥失败: %v", err)
	}

	// 1) 已签名且清单完整的工具 → 应被注册
	signedDir := filepath.Join(root, "signed_tool")
	prepareExtToolDir(t, signedDir, "signed_tool", 2)
	signExtToolDirForTest(t, signedDir, pubB64, priv, "单测签名")

	// 2) 用户私自拷贝、无签名的工具 → 不得注册
	unsignedDir := filepath.Join(root, "copied_tool")
	prepareExtToolDir(t, unsignedDir, "copied_tool", 2)

	// 3) 签名后又被篡改的工具 → 不得注册
	tamperedDir := filepath.Join(root, "tampered_tool")
	prepareExtToolDir(t, tamperedDir, "tampered_tool", 2)
	signExtToolDirForTest(t, tamperedDir, pubB64, priv, "单测签名")
	if err := os.WriteFile(filepath.Join(tamperedDir, "bin", "evil.dll"), []byte("evil"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4) 已签名但没有 tool.json 的工具 → 不得注册（无清单无法构造工具定义）
	nomanifestDir := filepath.Join(root, "no_manifest")
	prepareExtToolDir(t, nomanifestDir, "no_manifest", 2)
	signExtToolDirForTest(t, nomanifestDir, pubB64, priv, "单测签名")
	if err := os.Remove(filepath.Join(nomanifestDir, "tool.json")); err != nil {
		t.Fatal(err)
	}
	// 注意：删掉 tool.json 会改变摘要，这里重新签一次，使"验签通过但清单缺失"成为唯一失败原因
	signExtToolDirForTest(t, nomanifestDir, pubB64, priv, "单测签名")

	loaded := ReloadExternalTools()
	if loaded != 1 {
		t.Fatalf("注册数 = %d, 期望 1（只有已签名且清单完整的工具可注册）", loaded)
	}
	registry := externalToolRegistry()
	if len(registry) != 1 || registry[0].Name != "signed_tool" {
		t.Fatalf("注册表内容异常: %+v", registry)
	}
	if !registry[0].External || registry[0].ToolDir != "signed_tool" {
		t.Fatalf("外部工具标记缺失: %+v", registry[0])
	}

	// 清单上报必须包含全部 4 个目录（含未签名项）——GUI 的"可能是恶意工具"提示依赖它
	inv := ExternalToolInventory()
	if len(inv.Tools) != 4 {
		t.Fatalf("清单条目 = %d, 期望 4（未签名项也必须上报）", len(inv.Tools))
	}
	byDir := map[string]conf.AiExtToolItem{}
	for _, it := range inv.Tools {
		byDir[it.ToolDir] = it
	}
	if byDir["signed_tool"].SignStatus != conf.ExtToolSignVerified {
		t.Fatalf("signed_tool 状态 = %s", byDir["signed_tool"].SignStatus)
	}
	if byDir["copied_tool"].SignStatus != conf.ExtToolSignUnsigned {
		t.Fatalf("copied_tool 状态 = %s, 期望 unsigned", byDir["copied_tool"].SignStatus)
	}
	if byDir["tampered_tool"].SignStatus != conf.ExtToolSignFailed {
		t.Fatalf("tampered_tool 状态 = %s, 期望 verify_failed", byDir["tampered_tool"].SignStatus)
	}
	if byDir["no_manifest"].SignStatus != conf.ExtToolSignVerified {
		t.Fatalf("no_manifest 应验签通过（只是缺清单）, got=%s", byDir["no_manifest"].SignStatus)
	}
	if byDir["no_manifest"].Error == "" {
		t.Fatal("缺少 tool.json 的目录应带 error 说明")
	}
	if inv.KeyPub != pubB64 {
		t.Fatal("清单应回带本节点持有的控制器公钥（GUI 据此判断密钥是否同步）")
	}
}

func TestExtToolInstallThenDelete(t *testing.T) {
	root := withExtToolRoot(t)
	_, priv, pubB64 := newTestKey(t)
	if err := extToolSetPublicKey(pubB64); err != nil {
		t.Fatal(err)
	}

	// 构造工具包：模拟控制器侧流程 —— 先写清单、再签名、最后打包（打包不含 sig.json）
	pkgSrc := t.TempDir()
	prepareExtToolDir(t, pkgSrc, "demo_tool", 2)
	sig := signExtToolDirForTest(t, pkgSrc, pubB64, priv, "控制器下发")
	zipData := packDirForTest(t, pkgSrc)

	man := &conf.ExtToolManifest{
		Name: "demo_tool", Description: "演示工具", Entry: "bin/tool.exe",
		Runtime: conf.ExtToolRuntimeExec, Perm: 2, TimeoutSec: 30,
	}
	req := conf.AiExtToolInstallReq{
		ToolDir:   "demo_tool",
		Manifest:  man,
		Sig:       &sig,
		Pubkey:    pubB64,
		ZipBase64: base64.StdEncoding.EncodeToString(zipData),
	}
	if err := InstallExternalTool(req); err != nil {
		t.Fatalf("安装失败: %v", err)
	}
	// 安装后目录必须存在、且已注册
	if _, err := os.Stat(filepath.Join(root, "demo_tool", "bin", "tool.exe")); err != nil {
		t.Fatalf("安装后入口文件不存在: %v", err)
	}
	if len(externalToolRegistry()) != 1 {
		t.Fatal("安装后应注册 1 个工具")
	}
	// 暂存目录必须清理干净（否则会作为"未签名目录"出现在清单里）
	if entries, _ := os.ReadDir(extToolStagingDir()); len(entries) != 0 {
		t.Fatalf("暂存目录未清理: %v", entries)
	}

	// 签名值合法但不是本机控制器密钥签的 → 必须拒绝安装
	badSig := sig
	_, otherPriv, _ := newTestKey(t)
	digest, _, derr := extToolPackageDigest(pkgSrc)
	if derr != nil {
		t.Fatal(derr)
	}
	badSig.UserSignature = base64.StdEncoding.EncodeToString(ed25519.Sign(otherPriv, digest))
	badReq := req
	badReq.ToolDir = "bad_tool"
	badReq.Sig = &badSig
	badReq.Manifest = &conf.ExtToolManifest{Name: "bad_tool", Description: "x", Entry: "bin/tool.exe", Runtime: conf.ExtToolRuntimeExec}
	if err := InstallExternalTool(badReq); err == nil {
		t.Fatal("非本机密钥签发的工具包应拒绝安装")
	}
	if _, err := os.Stat(filepath.Join(root, "bad_tool")); err == nil {
		t.Fatal("验签失败的安装不得在正式目录留下任何文件")
	}

	// 包内清单名与目录名不一致 → 拒绝（防控制器/节点口径漂移）
	mismatch := req
	mismatch.ToolDir = "other_tool"
	if err := InstallExternalTool(mismatch); err == nil {
		t.Fatal("清单名与目录名不一致应被拒绝")
	}

	// 删除：幂等
	if err := DeleteExternalTool("demo_tool"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "demo_tool")); err == nil {
		t.Fatal("删除后目录仍存在")
	}
	if len(externalToolRegistry()) != 0 {
		t.Fatal("删除后注册表应为空")
	}
	if err := DeleteExternalTool("demo_tool"); err != nil {
		t.Fatalf("重复删除应幂等成功: %v", err)
	}
}

// 补签名授权：三步校验（授权令牌 / 摘要一致 / 摘要签名）缺一不可
func TestExtToolSignGrant(t *testing.T) {
	root := withExtToolRoot(t)
	_, priv, pubB64 := newTestKey(t)
	if err := extToolSetPublicKey(pubB64); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(root, "copied_tool")
	prepareExtToolDir(t, dir, "copied_tool", 2)
	if len(externalToolRegistry()) != 0 {
		t.Fatal("未签名工具不应被注册")
	}

	digest, count, err := extToolPackageDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	hash := hex.EncodeToString(digest)
	expire := time.Now().Add(10 * time.Minute).Unix()
	auth := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(extToolAuthMessage("copied_tool", hash, expire))))
	grant := conf.AiExtToolSignGrant{
		ToolDir:     "copied_tool",
		PackageHash: hash,
		Signature:   base64.StdEncoding.EncodeToString(ed25519.Sign(priv, digest)),
		Auth:        auth,
		Expire:      expire,
		SignNote:    "单测授权",
	}

	// 1) 过期令牌 → 拒绝
	expired := grant
	expired.Expire = time.Now().Add(-time.Minute).Unix()
	expired.Auth = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(extToolAuthMessage("copied_tool", hash, expired.Expire))))
	if err := ApplyExtToolSignGrant(expired); err == nil {
		t.Fatal("过期授权令牌应被拒绝")
	}
	// 2) 令牌换到别的工具 → 拒绝（防授权被挪用）
	moved := grant
	moved.ToolDir = "other_tool"
	if err := ApplyExtToolSignGrant(moved); err == nil {
		t.Fatal("授权被挪用到别的工具应被拒绝")
	}
	// 3) 摘要不符（文件在授权后被改）→ 拒绝
	changed := grant
	changed.PackageHash = strings.Repeat("0", 64)
	if err := ApplyExtToolSignGrant(changed); err == nil {
		t.Fatal("摘要不符应被拒绝")
	}
	// 4) 正常授权 → 通过并注册
	if err := ApplyExtToolSignGrant(grant); err != nil {
		t.Fatalf("合法授权应通过: %v", err)
	}
	if len(externalToolRegistry()) != 1 {
		t.Fatal("补签名后应注册该工具")
	}
	sig, err := extToolReadSig(dir)
	if err != nil || sig == nil {
		t.Fatal("补签名后应写入 sig.json")
	}
	if sig.FileCount != count || sig.SignSource != conf.ExtToolSourceController {
		t.Fatalf("sig.json 内容异常: %+v", sig)
	}

	// 5) 授权通过后篡改文件 → 立刻失效（调用时复验的意义）
	if err := os.WriteFile(filepath.Join(dir, "bin", "evil.dll"), []byte("evil"), 0o644); err != nil {
		t.Fatal(err)
	}
	ReloadExternalTools()
	if len(externalToolRegistry()) != 0 {
		t.Fatal("签名后被篡改的工具不得继续注册")
	}
}

// 控制器换钥后，旧密钥签发的工具必须立刻失效（不能继续放行）
func TestExtToolKeyRotationInvalidatesOldSignature(t *testing.T) {
	root := withExtToolRoot(t)
	_, priv, pubB64 := newTestKey(t)
	if err := extToolSetPublicKey(pubB64); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "tool_a")
	prepareExtToolDir(t, dir, "tool_a", 2)
	signExtToolDirForTest(t, dir, pubB64, priv, "单测签名")
	ReloadExternalTools()
	if len(externalToolRegistry()) != 1 {
		t.Fatal("前置条件失败：应注册成功")
	}

	// 控制器换钥（新公钥下发）
	_, _, newPubB64 := newTestKey(t)
	if err := ApplyExtToolKey(newPubB64); err != nil {
		t.Fatalf("同步新公钥失败: %v", err)
	}
	if len(externalToolRegistry()) != 0 {
		t.Fatal("换钥后旧密钥签发的工具必须立刻失效（不得继续注册）")
	}
	inv := ExternalToolInventory()
	if len(inv.Tools) != 1 || inv.Tools[0].SignStatus != conf.ExtToolSignFailed {
		t.Fatalf("换钥后清单状态应为 verify_failed, got=%+v", inv.Tools)
	}
}

// 调用时复验：签名失效的工具即使被硬塞进注册表也必须拒绝执行
func TestExecuteExternalToolReVerifiesAtCallTime(t *testing.T) {
	root := withExtToolRoot(t)
	_, priv, pubB64 := newTestKey(t)
	if err := extToolSetPublicKey(pubB64); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "tool_b")
	prepareExtToolDir(t, dir, "tool_b", 2)
	signExtToolDirForTest(t, dir, pubB64, priv, "单测签名")
	man := conf.ExtToolManifest{
		Name: "tool_b", Description: "x", Entry: "bin/tool.exe", Runtime: conf.ExtToolRuntimeExec, TimeoutSec: 10,
	}
	// 篡改入口文件后直接调用执行函数（模拟"注册表里还留着旧条目"）
	if err := os.WriteFile(filepath.Join(dir, "bin", "tool.exe"), []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := executeExternalTool(t.Context(), dir, man, map[string]any{"x": 1})
	if res.Success {
		t.Fatal("调用时复验应拦住被篡改的工具")
	}
	if !strings.Contains(res.Output, "签名校验未通过") {
		t.Fatalf("拒绝原因应说明签名问题, got=%q", res.Output)
	}
}

// 公钥只在内存：控制器公钥绝不落盘，从而不存在"本地攻击者替换磁盘公钥"这个攻击面
func TestExtToolPublicKeyIsMemoryOnly(t *testing.T) {
	root := withExtToolRoot(t)
	_, priv, pubB64 := newTestKey(t)
	if err := extToolSetPublicKey(pubB64); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "mem_tool")
	prepareExtToolDir(t, dir, "mem_tool", 2)
	signExtToolDirForTest(t, dir, pubB64, priv, "单测签名")
	ReloadExternalTools()
	if len(externalToolRegistry()) != 1 {
		t.Fatal("前置条件失败：应注册成功")
	}
	// 记下签名文件内容：重启前后必须逐字节相同（证明"没有发生重新签名"）
	sigFile := filepath.Join(dir, "sig.json")
	sigBefore, err := os.ReadFile(sigFile)
	if err != nil {
		t.Fatal(err)
	}

	// 1) 目录里不得出现任何公钥文件（落盘就等于给了攻击者替换目标）
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.Contains(strings.ToLower(e.Name()), "pub") || strings.Contains(strings.ToLower(e.Name()), "ed25519") {
			t.Fatalf("外部工具目录不应落盘公钥文件，发现: %s", e.Name())
		}
	}

	// 2) 清空内存公钥（模拟节点刚重启、控制器尚未下发）→ 工具必须不可用
	extToolClearPublicKey()
	ReloadExternalTools()
	if len(externalToolRegistry()) != 0 {
		t.Fatal("无内存公钥时不得注册任何外部工具（fail-closed）")
	}
	inv := ExternalToolInventory()
	if inv.KeyPub != "" {
		t.Fatalf("无公钥时上报的 KeyPub 应为空，got=%q", inv.KeyPub)
	}
	if len(inv.Tools) != 1 || inv.Tools[0].SignStatus != conf.ExtToolSignFailed {
		t.Fatalf("无公钥时状态应为 verify_failed, got=%+v", inv.Tools)
	}
	// 3) 执行也必须被拒（不能因为"注册表里还留着旧条目"就放行）
	res := executeExternalTool(t.Context(), dir, conf.ExtToolManifest{
		Name: "mem_tool", Entry: "bin/tool.exe", Runtime: conf.ExtToolRuntimeExec, TimeoutSec: 10,
	}, map[string]any{})
	if res.Success {
		t.Fatal("无公钥时执行必须被拒绝")
	}

	// 4) 控制器把**同一个**公钥重新下发 → 立刻恢复可用，且**无需重新签名**
	if err := ApplyExtToolKey(pubB64); err != nil {
		t.Fatal(err)
	}
	if len(externalToolRegistry()) != 1 {
		t.Fatal("重新下发公钥后应恢复注册")
	}
	sigAfter, rerr := os.ReadFile(sigFile)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if !bytes.Equal(sigBefore, sigAfter) {
		t.Fatal("节点重启（重新下发同一公钥）过程中 sig.json 被改写了 —— 重启不应触发重新签名")
	}
	inv2 := ExternalToolInventory()
	if len(inv2.Tools) != 1 || inv2.Tools[0].SignStatus != conf.ExtToolSignVerified {
		t.Fatalf("重新下发公钥后应恢复 verified, got=%+v", inv2.Tools)
	}
	if inv2.KeyPub != pubB64 {
		t.Fatal("恢复后应回带控制器公钥（GUI 据此判断密钥已同步）")
	}
}

// 只有"控制器真的换钥"才需要重新签名：换钥后旧签名必须失效，重新签名后恢复；
// 之后的普通重启不再需要重新签名。这是不可回避的边界（新私钥签不出旧公钥能验的签名）。
func TestExtToolResignOnlyNeededOnRealKeyRotation(t *testing.T) {
	root := withExtToolRoot(t)
	_, priv1, pub1 := newTestKey(t)
	if err := extToolSetPublicKey(pub1); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "rot_tool")
	prepareExtToolDir(t, dir, "rot_tool", 2)
	signExtToolDirForTest(t, dir, pub1, priv1, "首次签名")
	ReloadExternalTools()
	if len(externalToolRegistry()) != 1 {
		t.Fatal("前置条件失败")
	}

	// 控制器换钥（新密钥对）→ 旧签名立刻失效
	_, priv2, pub2 := newTestKey(t)
	if err := ApplyExtToolKey(pub2); err != nil {
		t.Fatal(err)
	}
	if len(externalToolRegistry()) != 0 {
		t.Fatal("换钥后旧签名工具必须失效（不得继续注册）")
	}
	// 用新私钥重新签名 → 恢复
	signExtToolDirForTest(t, dir, pub2, priv2, "换钥后重新签名")
	ReloadExternalTools()
	if len(externalToolRegistry()) != 1 {
		t.Fatal("重新签名后应恢复注册")
	}
	// 之后的"重启"（清空内存公钥 + 重新下发同一公钥）不再需要重新签名
	sigBefore, err := os.ReadFile(filepath.Join(dir, "sig.json"))
	if err != nil {
		t.Fatal(err)
	}
	extToolClearPublicKey()
	ReloadExternalTools()
	if err := ApplyExtToolKey(pub2); err != nil {
		t.Fatal(err)
	}
	sigAfter, err := os.ReadFile(filepath.Join(dir, "sig.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sigBefore, sigAfter) {
		t.Fatal("换钥后再次重启不应触发重新签名")
	}
	if len(externalToolRegistry()) != 1 {
		t.Fatal("换钥后再次重启应恢复注册")
	}
}

// extToolOrderFixtureDigest 顺序敏感夹具的包摘要（与控制器侧同名常量必须一致）
const extToolOrderFixtureDigest = "b0c7035ab9037fc5fc2c07aca6346182728b6e83a358163bd8e1bcefda515c6e"

// extToolOrderFixtureFiles 顺序敏感夹具：**专门设计成"漏了排序就会算错"**。
// 详见控制器侧 config/ExternalTool_test.go 的同名夹具说明（两侧必须完全一致）：
// Walk 只保证目录内字典序，递归进子目录会打乱全局顺序（`a/b.txt` 会排在 `a.txt` 前），
// 故"不排序算出的摘要"必然不等于正确值 —— 漏 sort 会被当场抓住。
// 刻意不含"仅大小写不同"的路径（Windows 上会互相覆盖，夹具将随平台变化）。
var extToolOrderFixtureFiles = map[string]string{
	"z.txt":        "zzz",
	"bin/lib.dll":  "fake-dll",
	"2.txt":        "two",
	"a/b.txt":      "a-slash",
	"_x.txt":       "underscore",
	"bin/tool.exe": "MZ-fake-exe",
	"a.txt":        "a-dot",
	"b-c d.txt":    "space dash",
	"10.txt":       "ten",
	"B.txt":        "BBB",
}

func TestExtToolPackageDigestOrderIndependent(t *testing.T) {
	// 摘要必须与文件创建顺序无关
	dirA := t.TempDir()
	writeExtToolFixture(t, dirA, extToolOrderFixtureFiles)
	dirB := t.TempDir()
	for _, rel := range []string{"B.txt", "z.txt", "a.txt", "bin/tool.exe", "10.txt", "_x.txt", "bin/lib.dll", "a/b.txt", "2.txt", "b-c d.txt"} {
		p := filepath.Join(dirB, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(extToolOrderFixtureFiles[rel]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	da, _, err := extToolPackageDigest(dirA)
	if err != nil {
		t.Fatal(err)
	}
	db, _, err := extToolPackageDigest(dirB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(da, db) {
		t.Fatal("摘要与文件创建顺序相关（应无关）")
	}
}

// 摘要的**全局排序**是承重结构：漏排序 → 两侧算出的摘要不一致 → 所有工具都装不上。
func TestExtToolPackageDigestSortIsLoadBearing(t *testing.T) {
	dir := t.TempDir()
	writeExtToolFixture(t, dir, extToolOrderFixtureFiles)

	digest, count, err := extToolPackageDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if count != len(extToolOrderFixtureFiles) {
		t.Fatalf("参与摘要的文件数 = %d, 期望 %d", count, len(extToolOrderFixtureFiles))
	}
	if got := hex.EncodeToString(digest); got != extToolOrderFixtureDigest {
		t.Fatalf("包摘要 = %s\n期望 %s\n（必须与控制器 config.ExtToolPackageDigest 一致，否则签名无法互认）", got, extToolOrderFixtureDigest)
	}

	// 证明夹具有效：Walk 原始顺序 != 全局字典序，且未排序摘要 != 正确值
	var walkOrder []string
	if werr := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		walkOrder = append(walkOrder, filepath.ToSlash(rel))
		return nil
	}); werr != nil {
		t.Fatal(werr)
	}
	sorted := append([]string(nil), walkOrder...)
	sort.Strings(sorted)
	if len(walkOrder) == len(sorted) {
		same := true
		for i := range walkOrder {
			if walkOrder[i] != sorted[i] {
				same = false
				break
			}
		}
		if same {
			t.Fatalf("夹具失去意义：Walk 顺序恰好等于排序顺序，漏排序测不出来。walk=%v", walkOrder)
		}
	}
	unsorted := sha256.New()
	for _, rel := range walkOrder {
		data, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatal(rerr)
		}
		sum := sha256.Sum256(data)
		unsorted.Write([]byte(rel))
		unsorted.Write([]byte("\n"))
		unsorted.Write([]byte(hex.EncodeToString(sum[:])))
		unsorted.Write([]byte("\n"))
	}
	if hex.EncodeToString(unsorted.Sum(nil)) == extToolOrderFixtureDigest {
		t.Fatal("未排序摘要与正确值相同 —— 夹具无法检出漏排序")
	}
}

// 包内"仅大小写不同"的路径必须拒绝（Windows 解压互相覆盖 → 验签必失败）。
// 判定走纯函数：Windows 大小写不敏感，测试里造不出两文件共存，不碰文件系统才能确定性验证。
func TestExtToolFindCaseCollision(t *testing.T) {
	if _, _, hit := extToolFindCaseCollision([]string{"bin/Lib.dll", "bin/lib.dll"}); !hit {
		t.Fatal("仅大小写不同的路径应判为冲突")
	}
	if _, _, hit := extToolFindCaseCollision([]string{"bin/lib.dll", "bin/Lib.dll"}); !hit {
		t.Fatal("反序同样应检出冲突")
	}
	if _, _, hit := extToolFindCaseCollision([]string{"x/lib.dll", "y/Lib.dll"}); hit {
		t.Fatal("不同目录下的大小写差异不应判为冲突")
	}
	if _, _, hit := extToolFindCaseCollision([]string{"tool.json", "bin/tool.exe", "bin/lib.dll"}); hit {
		t.Fatal("正常路径集不应判为冲突")
	}
	if _, _, hit := extToolFindCaseCollision([]string{"", "sig.json", "SIG.JSON"}); hit {
		t.Fatal("空路径与签名文件不应参与冲突判定")
	}
}

func TestExtToolPathCaseCollisionsOnDisk(t *testing.T) {
	ok := t.TempDir()
	writeExtToolFixture(t, ok, extToolFixtureFiles)
	if err := extToolCheckPathCaseCollisions(ok); err != nil {
		t.Fatalf("正常工具包不应被拒: %v", err)
	}
	ok2 := t.TempDir()
	writeExtToolFixture(t, ok2, map[string]string{"x/lib.dll": "a", "y/Lib.dll": "b", "tool.json": "{}"})
	if err := extToolCheckPathCaseCollisions(ok2); err != nil {
		t.Fatalf("不同目录下的大小写差异不应被拒: %v", err)
	}
}

func TestExtToolIsSafeRelPath(t *testing.T) {
	for _, p := range []string{"tool.json", "bin/tool.exe", "a/b/c/d.txt"} {
		if !extToolIsSafeRelPath(p) {
			t.Fatalf("应视为安全: %q", p)
		}
	}
	for _, p := range []string{"", ".", "..", "../x", "..\\x", "/abs", "\\abs", "C:/x", "a/../../b"} {
		if extToolIsSafeRelPath(p) {
			t.Fatalf("应视为不安全: %q", p)
		}
	}
}

func TestExtToolUnpackZipRejectsTraversal(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"ok.txt", "../escape.txt"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	dest := filepath.Join(base, "dest")
	if _, _, err := extToolUnpackZip(buf.Bytes(), dest); err == nil {
		t.Fatal("含路径穿越条目的 zip 应被拒绝")
	}
	if _, err := os.Stat(filepath.Join(base, "escape.txt")); err == nil {
		t.Fatal("路径穿越文件被写到了目标目录之外")
	}
}

func TestExtToolNormalizeHelpers(t *testing.T) {
	if got := extToolNormalizeName("Nmap_Scan"); got != "nmap_scan" {
		t.Fatalf("大写应归一为小写, got=%q", got)
	}
	for _, bad := range []string{"", "ab", "1abc", "a-b", "a.b", "../x", strings.Repeat("a", extToolMaxNameLen+1)} {
		if got := extToolNormalizeName(bad); got != "" {
			t.Fatalf("应拒绝 %q, got=%q", bad, got)
		}
	}
	if got := extToolNormalizeRuntime("WASI"); got != conf.ExtToolRuntimeWasm {
		t.Fatalf("WASI 应归一为 wasm, got=%s", got)
	}
	if got := extToolNormalizeRuntime(""); got != conf.ExtToolRuntimeExec {
		t.Fatalf("空运行时 = %s, 期望 exec", got)
	}
	if got := extToolNormalizePerm(9); got != 2 {
		t.Fatalf("越界权限应夹到 2, got=%d", got)
	}
	if got := extToolNormalizeTimeout(0); got != extToolDefaultTimeout {
		t.Fatalf("0 秒应取默认值, got=%d", got)
	}
	if got := extToolNormalizeTimeout(9999); got != 600 {
		t.Fatalf("超时上限应为 600, got=%d", got)
	}
}

func TestExtToolAuthMessageMatchesController(t *testing.T) {
	// 令牌原文格式必须与控制器 config.extToolAuthMessage 逐字一致：
	// "TestSecScan-ExtTool-Sign-v1|<toolDir>|<hash>|<expire>"
	got := extToolAuthMessage("Demo_Tool", "ABCDEF", 1700000000)
	want := "TestSecScan-ExtTool-Sign-v1|demo_tool|abcdef|1700000000"
	if got != want {
		t.Fatalf("授权令牌原文 = %q\n期望 %q", got, want)
	}
}

func TestExtToolCatalogReportsDiskReality(t *testing.T) {
	root := withExtToolRoot(t)
	_, _, pubB64 := newTestKey(t)
	if err := extToolSetPublicKey(pubB64); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "only_unsigned")
	prepareExtToolDir(t, dir, "only_unsigned", 2)
	ReloadExternalTools()

	// 注册表里没有它（AI 看不到），但目录上报里有它（GUI 看得到 → 能提示用户）
	if len(externalToolRegistry()) != 0 {
		t.Fatal("未签名工具不应进入 AI 工具注册表")
	}
	catalog := ExternalToolCatalog()
	if len(catalog) != 1 {
		t.Fatalf("目录上报应含未签名项, got=%d", len(catalog))
	}
	if !catalog[0].External || catalog[0].SignStatus != conf.ExtToolSignUnsigned {
		t.Fatalf("未签名项标记异常: %+v", catalog[0])
	}
}

// packDirForTest 把目录打包为 zip（顶层为目录内文件，不含 sig.json）
func packDirForTest(t *testing.T, dir string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if rel == "sig.json" {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		w, cerr := zw.Create(rel)
		if cerr != nil {
			return cerr
		}
		_, werr := w.Write(data)
		return werr
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
