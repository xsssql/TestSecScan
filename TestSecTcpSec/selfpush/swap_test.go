package selfpush

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// receive_test.go —— 分片接收、提交与状态上报
//
// 这里的用例都围绕一件事：**"看起来成功了"与"真的可用"之间的差别**。
// 升级链路最贵的错误是"GUI 显示推送成功、端上下次启动起不来"，所以每一处校验
// （大小、sha256、偏移、截断）都必须有用例钉住，而不是靠人工核验。

// newExe 造一个假的"自身可执行文件"（内容是 oldContent）。
func newExe(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "TestSecScanClient")
	if err := os.WriteFile(exe, []byte(content), 0o755); err != nil {
		t.Fatalf("造夹具失败: %v", err)
	}
	return exe
}

func shaOf(t *testing.T, b []byte) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	sha, _, err := HashFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

// pushAll 按 ChunkSize 把 payload 分片推完，返回最后一片的回执。
func pushAll(t *testing.T, exe, component, version string, payload []byte) ChunkResult {
	t.Helper()
	var last ChunkResult
	for off := 0; off < len(payload); off += ChunkSize {
		end := off + ChunkSize
		if end > len(payload) {
			end = len(payload)
		}
		chunk := payload[off:end]
		last = ReceiveChunk(exe, ChunkPush{
			Component: component,
			Version:   version,
			SHA256:    shaOf(t, payload),
			Size:      int64(len(payload)),
			Offset:    int64(off),
			Base64:    base64.StdEncoding.EncodeToString(chunk),
			Last:      end == len(payload),
		})
		if last.Error != "" {
			t.Fatalf("分片 offset=%d 失败: %s", off, last.Error)
		}
	}
	return last
}

// ───────────────── ① 正常推送：分片 → 提交为待应用包 ─────────────────

func TestReceiveChunkCommitsPendingPackage(t *testing.T) {
	exe := newExe(t, "OLD-BINARY")
	// 超过一个分片，确保真的走了多片路径（用重复内容，避免测试数据占内存）
	payload := make([]byte, ChunkSize*2+1234)
	for i := range payload {
		payload[i] = byte(i % 251)
	}

	res := pushAll(t, exe, ComponentScanner, "1.3.0", payload)

	if !res.Done {
		t.Fatalf("最后一片应标记 Done，得到 %+v", res)
	}
	if res.PendingSHA256 != shaOf(t, payload) {
		t.Errorf("回执里的 sha256 与内容不符")
	}
	if res.Total != int64(len(payload)) || res.Written != int64(len(payload)) {
		t.Errorf("大小不符：total=%d written=%d 期望 %d", res.Total, res.Written, len(payload))
	}

	p := PathsFor(exe)
	got, err := os.ReadFile(p.New)
	if err != nil {
		t.Fatalf("待应用包应存在: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("待应用包大小不符：%d != %d", len(got), len(payload))
	}
	for i := range got {
		if got[i] != payload[i] {
			t.Fatalf("待应用包内容在第 %d 字节处不符", i)
		}
	}

	// 半成品必须被移走（否则下次推送 Offset=0 会截断它，看起来"正常"，但语义混乱）
	if _, err := os.Stat(p.Part); !os.IsNotExist(err) {
		t.Error("提交后不应残留 .new.part")
	}

	meta, err := ReadMeta(exe)
	if err != nil || meta == nil {
		t.Fatalf("应写入状态记录: %v %v", meta, err)
	}
	if meta.Component != ComponentScanner || meta.Version != "1.3.0" || meta.SHA256 != res.PendingSHA256 {
		t.Errorf("状态记录字段不符: %+v", meta)
	}
	if meta.PushedAt == "" {
		t.Error("状态记录应带推送时间")
	}
	// 原文件不能被推送过程碰到（此刻还在跑旧版本）
	if b, _ := os.ReadFile(exe); string(b) != "OLD-BINARY" {
		t.Error("推送阶段绝不能改动正在运行的文件")
	}
}

// ───────────────── ② 校验失败必须拒绝，并且不能留下"看起来已就绪"的包 ─────────────────

func TestReceiveChunkRejectsBadHash(t *testing.T) {
	exe := newExe(t, "OLD")
	payload := []byte("new-binary-content")

	res := ReceiveChunk(exe, ChunkPush{
		Component: ComponentScanner, Version: "1.3.0",
		SHA256: strings64("0"), Size: int64(len(payload)),
		Offset: 0, Base64: base64.StdEncoding.EncodeToString(payload), Last: true,
	})

	if res.Done {
		t.Error("校验值不符时绝不能标记 Done")
	}
	if res.Error == "" {
		t.Error("必须给出失败原因")
	}
	p := PathsFor(exe)
	if _, err := os.Stat(p.New); !os.IsNotExist(err) {
		t.Error("校验失败时不能生成待应用包（否则下次启动会拿去替换）")
	}
	// 半成品隔离为 .bad：保留现场，同时避免下次推送被当成"已有半成品"续写
	if _, err := os.Stat(p.Part + ".bad"); err != nil {
		t.Errorf("半成品应隔离为 .bad: %v", err)
	}
	// 失败原因要留在状态记录里（GUI 要能显示"为什么没成功"）
	meta, _ := ReadMeta(exe)
	if meta == nil || meta.Error == "" {
		t.Error("失败原因应写进状态记录")
	}
}

func TestReceiveChunkRejectsSizeMismatch(t *testing.T) {
	exe := newExe(t, "OLD")
	payload := []byte("abc")

	// 声明的整包大小比实际多 1 字节 → 收齐后必须拒绝
	res := ReceiveChunk(exe, ChunkPush{
		Component: ComponentScanner, Version: "1.0.0",
		SHA256: shaOf(t, payload), Size: int64(len(payload)) + 1,
		Offset: 0, Base64: base64.StdEncoding.EncodeToString(payload), Last: true,
	})
	if res.Error == "" || res.Done {
		t.Errorf("大小不符应拒绝，得到 %+v", res)
	}
	if _, err := os.Stat(PathsFor(exe).New); !os.IsNotExist(err) {
		t.Error("大小不符时不能生成待应用包")
	}
}

func TestReceiveChunkRejectsBadInput(t *testing.T) {
	exe := newExe(t, "OLD")
	base := ChunkPush{Component: ComponentScanner, Version: "1.0.0", SHA256: strings64("a"),
		Size: 10, Offset: 0, Base64: base64.StdEncoding.EncodeToString([]byte("0123456789"))}

	cases := []struct {
		name string
		mod  func(*ChunkPush)
		want string
	}{
		{"未知组件", func(c *ChunkPush) { c.Component = "router" }, "未知组件"},
		{"整包过大", func(c *ChunkPush) { c.Size = MaxPackageSize + 1 }, "整包大小不合法"},
		{"整包为 0", func(c *ChunkPush) { c.Size = 0 }, "整包大小不合法"},
		{"负偏移", func(c *ChunkPush) { c.Offset = -1 }, "偏移不合法"},
		{"base64 非法", func(c *ChunkPush) { c.Base64 = "!!!not-base64!!!" }, "base64"},
		{"越界", func(c *ChunkPush) { c.Offset = 5; c.Size = 10 }, "本片越界"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base
			tc.mod(&req)
			res := ReceiveChunk(exe, req)
			if res.Error == "" {
				t.Fatalf("应拒绝: %+v", res)
			}
			if !contains(res.Error, tc.want) {
				t.Errorf("原因应包含 %q，实际 %q", tc.want, res.Error)
			}
		})
	}
}

// ───────────────── ③ 重新推送应从零开始（不能把上次的尾巴留给新包） ─────────────────

func TestReceiveChunkRestartsOnOffsetZero(t *testing.T) {
	exe := newExe(t, "OLD")
	// 先推一段很长的内容，只推前两片就停（模拟中途失败）
	long := make([]byte, ChunkSize+10)
	for i := range long {
		long[i] = 'A'
	}
	for off := 0; off < len(long); off += ChunkSize {
		end := off + ChunkSize
		if end > len(long) {
			end = len(long)
		}
		ReceiveChunk(exe, ChunkPush{Component: ComponentScanner, Version: "1.0.0",
			SHA256: shaOf(t, long), Size: int64(len(long)), Offset: int64(off),
			Base64: base64.StdEncoding.EncodeToString(long[off:end]), Last: false})
	}
	partSize, err := os.Stat(PathsFor(exe).Part)
	if err != nil || partSize.Size() == 0 {
		t.Fatalf("应有半成品: %v", err)
	}

	// 重新推一个更小的包：Offset=0 必须截断旧内容，否则新包尾部会残留旧字节
	short := []byte("short-new-payload")
	res := pushAll(t, exe, ComponentScanner, "1.4.0", short)
	if !res.Done {
		t.Fatalf("重推应成功: %+v", res)
	}
	got, _ := os.ReadFile(PathsFor(exe).New)
	if string(got) != string(short) {
		t.Errorf("重推后内容应为新包（说明 offset=0 没截断旧内容）：%q", string(got))
	}
}

// ───────────────── ④ Inspect：状态上报（GUI 判断"要不要推/推完对不对"的依据） ─────────────────

func TestInspectForReportsPendingState(t *testing.T) {
	exe := newExe(t, "OLD-BINARY")

	r := InspectFor(exe, ComponentScanner, "1.2.0")
	if r.ExeSHA256 == "" || r.ExeSize != int64(len("OLD-BINARY")) {
		t.Fatalf("应上报自身文件信息: %+v", r)
	}
	if r.PendingSHA256 != "" || r.PendingPath != "" {
		t.Error("没有待应用包时不应上报 pending")
	}
	if r.Error != "" {
		t.Errorf("无待应用包不算错误: %s", r.Error)
	}

	payload := []byte("NEW-BINARY")
	pushAll(t, exe, ComponentScanner, "1.3.0", payload)

	r2 := InspectFor(exe, ComponentScanner, "1.2.0")
	if r2.PendingSHA256 != shaOf(t, payload) {
		t.Errorf("应上报待应用包哈希，得到 %q", r2.PendingSHA256)
	}
	if r2.PendingVersion != "1.3.0" || r2.PendingAt == "" {
		t.Errorf("应上报待应用包版本与时间: %+v", r2)
	}
	// 自己还是旧版本（还没替换）——这一点至关重要：GUI 不能把 pending 当成"已升级"
	if r2.ExeSHA256 == r2.PendingSHA256 {
		t.Error("替换前自身哈希应与待应用包不同")
	}
}

// ───────────────── ⑤ 自替换：正常路径（含文件占用导致的"改名而非覆盖"） ─────────────────

func TestApplySwapReplacesSelfAndLaunches(t *testing.T) {
	exe := newExe(t, "OLD-BINARY")
	pushAll(t, exe, ComponentScanner, "1.3.0", []byte("NEW-BINARY"))

	st := InspectPending(exe)
	if !st.Exists || !st.Verified {
		t.Fatalf("待应用包应通过校验: %+v", st)
	}

	var spawnedExe string
	var spawnedArgs []string
	fakeSpawn := func(e string, args []string, logPath string) error {
		spawnedExe, spawnedArgs = e, args
		return nil
	}

	if err := ApplySwap(exe, []string{"-config", "x.yaml"}, "log.txt", fakeSpawn); err != nil {
		t.Fatalf("替换应成功: %v", err)
	}

	// ① 新版就位
	if b, _ := os.ReadFile(exe); string(b) != "NEW-BINARY" {
		t.Errorf("应换成新内容，实际 %q", string(b))
	}
	// ② 旧版不再保留 .old 备份（2026-11-10）：替换瞬间的 .trash 也应被删掉
	if _, err := os.Stat(PathsFor(exe).Old); !os.IsNotExist(err) {
		t.Errorf("不应保留 .old 备份（err=%v）", err)
	}
	if leftovers, _ := filepath.Glob(exe + ".trash.*"); len(leftovers) != 0 {
		t.Errorf("不应保留 .trash 临时文件：%v", leftovers)
	}
	// ③ 待应用包被消费掉
	if _, err := os.Stat(PathsFor(exe).New); !os.IsNotExist(err) {
		t.Error("替换后不应残留 .new")
	}
	// ④ 新进程必须拉起，且带上同样的启动参数（否则新进程可能读不到配置）
	if spawnedExe == "" {
		t.Fatal("必须拉起新进程")
	}
	if len(spawnedArgs) != 2 || spawnedArgs[0] != "-config" {
		t.Errorf("新进程应继承启动参数，得到 %v", spawnedArgs)
	}
	// ⑤ 状态记录标记为已应用，且指向新文件的哈希
	meta, _ := ReadMeta(exe)
	if meta == nil || meta.AppliedAt == "" {
		t.Fatalf("应记录已应用时间: %+v", meta)
	}
	if meta.SHA256 != shaOf(t, []byte("NEW-BINARY")) {
		t.Error("已应用后状态记录的 sha256 应指向当前运行的文件")
	}
	if meta.Error != "" {
		t.Errorf("成功时不应留失败原因: %s", meta.Error)
	}
}

// ───────────────── ⑥ 自替换：拉起失败必须回滚（否则服务直接没了） ─────────────────

func TestApplySwapRollsBackWhenSpawnFails(t *testing.T) {
	exe := newExe(t, "OLD-BINARY")
	pushAll(t, exe, ComponentScanner, "1.3.0", []byte("BROKEN-NEW"))

	boom := errors.New("模拟拉起失败")
	err := ApplySwap(exe, nil, "", func(string, []string, string) error { return boom })
	if err == nil {
		t.Fatal("拉起失败应返回错误")
	}

	// ① 服务必须还能用：文件回到旧版本
	if b, _ := os.ReadFile(exe); string(b) != "OLD-BINARY" {
		t.Fatalf("应回滚为旧版本，实际 %q", string(b))
	}
	// ② 坏包必须被隔离，不能被留在 .new（否则下次启动会拿它再试一次 → 无限失败）
	if _, e := os.Stat(PathsFor(exe).New); !os.IsNotExist(e) {
		t.Error("启动失败的包应从 .new 移走")
	}
	if _, e := os.Stat(PathsFor(exe).New + ".bad"); e != nil {
		t.Error("启动失败的包应隔离为 .bad 留档")
	}
	// ③ 失败原因要能被界面看到
	meta, _ := ReadMeta(exe)
	if meta == nil || meta.Error == "" {
		t.Error("失败原因应写入状态记录")
	}
	if !contains(meta.Error, "隔离") {
		t.Errorf("失败原因应说明已隔离不会重试: %s", meta.Error)
	}
}

// ───────────────── ⑦ ApplyAtStartup：三种入口状态 ─────────────────

func TestApplyAtStartupNoPending(t *testing.T) {
	exe := newExe(t, "OLD")
	applied, err := ApplyAtStartup(exe, nil, "", func(string, []string, string) error { return nil })
	if applied {
		t.Error("没有待应用包时不应替换")
	}
	if !errors.Is(err, ErrNoPending) {
		t.Errorf("应返回 ErrNoPending（调用方据此静默放行），得到 %v", err)
	}
}

func TestApplyAtStartupQuarantinesCorruptPending(t *testing.T) {
	exe := newExe(t, "OLD")
	pushAll(t, exe, ComponentScanner, "1.3.0", []byte("GOOD"))
	// 人为篡改（模拟磁盘损坏或人为替换）→ 与状态记录不符
	if err := os.WriteFile(PathsFor(exe).New, []byte("TAMPERED"), 0o644); err != nil {
		t.Fatal(err)
	}

	called := false
	applied, err := ApplyAtStartup(exe, nil, "", func(string, []string, string) error {
		called = true
		return nil
	})
	if applied || called {
		t.Fatal("校验不通过时绝不能替换")
	}
	if err == nil {
		t.Fatal("应返回错误说明为什么没替换")
	}
	if _, e := os.Stat(PathsFor(exe).New + ".bad"); e != nil {
		t.Error("损坏的待应用包应隔离")
	}
	if b, _ := os.ReadFile(exe); string(b) != "OLD" {
		t.Error("自身文件不应被改动")
	}
	// 篡改检测必须留下记录：这是"包在传输/落盘后被改过"的唯一线索
	meta, _ := ReadMeta(exe)
	if meta == nil || meta.Error == "" {
		t.Error("应记录校验失败原因")
	}
}

func TestApplyAtStartupAppliesVerifiedPending(t *testing.T) {
	exe := newExe(t, "OLD-BINARY")
	pushAll(t, exe, ComponentScanner, "1.3.0", []byte("NEW-BINARY"))

	applied, err := ApplyAtStartup(exe, nil, "", func(string, []string, string) error { return nil })
	if err != nil || !applied {
		t.Fatalf("应完成替换: applied=%v err=%v", applied, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "NEW-BINARY" {
		t.Errorf("应换成新内容，实际 %q", string(b))
	}
}

// ───────────────── ⑧ 残留清理：删不掉不算错，删得掉就别留垃圾 ─────────────────

func TestCleanupResidualsRemovesOldAndTrash(t *testing.T) {
	exe := newExe(t, "OLD")
	p := PathsFor(exe)
	// 旧版 .old（含带时间戳）与本版 .trash 都必须清掉
	for _, n := range []string{p.Old, p.Old + ".1700000000000000000", exe + ".trash.1700000000000000000"} {
		if err := os.WriteFile(n, []byte("stale"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 一个不该被误删的邻居
	keep := exe + ".keep"
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	removed := CleanupResiduals(exe)
	if len(removed) != 3 {
		t.Fatalf("应清掉 3 个残留文件，实际 %v", removed)
	}
	if _, err := os.Stat(p.Old); !os.IsNotExist(err) {
		t.Error("固定名 .old 应被清掉")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("不能误删无关文件")
	}
	// 兼容旧调用名
	if got := CleanupOld(exe); len(got) != 0 {
		t.Errorf("已清理干净后不应再有可删项：%v", got)
	}
}

func TestPickTrashNameIgnoresExistingOld(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "TestSecScanAiAgent")
	if err := os.WriteFile(exe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 模拟上一轮遗留且删不掉的 .old：新命名不应与它冲突，也不需要先删它才能替换
	old := PathsFor(exe).Old
	if err := os.WriteFile(old, []byte("locked"), 0o644); err != nil {
		t.Fatal(err)
	}

	name := pickTrashName(exe)
	if name == old {
		t.Fatalf("临时名不能复用 .old：%s", name)
	}
	if !contains(name, ".trash.") {
		t.Errorf("临时名应带 .trash.<时间戳>，得到 %s", name)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Errorf("临时名必须是未被占用的新名字：%s", name)
	}
}

// ───────────────── 小工具 ─────────────────

func strings64(c string) string {
	s := ""
	for i := 0; i < 64; i++ {
		s += c
	}
	return s
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

var _ = fmt.Sprintf
