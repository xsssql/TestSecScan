package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ============================================================
// 替换引擎测试
//
// 说明（诚实标注能力边界）：本文件覆盖**计划生成**与**执行语义**（跳过/覆盖/新建、无 .old 备份、
// 临时 .trash 让位、越界防护、中间产物过滤、清理）。而「Windows 上运行中的 exe 可以被改名」这一条是**
// 操作系统层面**的行为，无法在单元测试里构造出"已映射的可执行镜像"来复现 ——
// 该项由 md/自动升级方案.md 第十三章的端到端验收清单第 7 条（GUI 运行中执行升级）实测覆盖。
// ============================================================

func mkStaging(t *testing.T) (root, staging string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "app")
	staging = filepath.Join(root, ".update", "staging")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	return root, staging
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败 %s: %v", p, err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读文件失败 %s: %v", p, err)
	}
	return string(data)
}

func TestBuildPlanClassifiesCreateReplaceSkip(t *testing.T) {
	root, staging := mkStaging(t)

	// 安装根已有：same.txt（内容相同→跳过）、changed.txt（内容不同→覆盖）
	writeFile(t, filepath.Join(root, "same.txt"), "unchanged")
	writeFile(t, filepath.Join(root, "changed.txt"), "old content")

	// staging：新增 new.txt、覆盖 changed.txt、跳过 same.txt、嵌套目录
	writeFile(t, filepath.Join(staging, "new.txt"), "brand new")
	writeFile(t, filepath.Join(staging, "changed.txt"), "new content (longer)")
	writeFile(t, filepath.Join(staging, "same.txt"), "unchanged")
	writeFile(t, filepath.Join(staging, "resources", "app.asar"), "asar payload")
	writeFile(t, filepath.Join(staging, "Controller", "TestSecController.exe"), "MZ ctl")

	plan, err := BuildPlan(staging, root)
	if err != nil {
		t.Fatalf("BuildPlan 失败: %v", err)
	}

	rels := func(list []FileAction) []string {
		out := make([]string, 0, len(list))
		for _, f := range list {
			out = append(out, f.Rel)
		}
		return out
	}

	if got := rels(plan.Skip); len(got) != 1 || got[0] != "same.txt" {
		t.Errorf("跳过项应为 [same.txt]，得到 %v", got)
	}
	replaced := rels(plan.Replace)
	if len(replaced) != 1 || replaced[0] != "changed.txt" {
		t.Errorf("覆盖项应为 [changed.txt]，得到 %v", replaced)
	}
	created := rels(plan.Create)
	wantCreate := map[string]bool{
		"new.txt": true, "resources/app.asar": true, "Controller/TestSecController.exe": true,
	}
	if len(created) != len(wantCreate) {
		t.Fatalf("新建项应为 %d 个，得到 %v", len(wantCreate), created)
	}
	for _, c := range created {
		if !wantCreate[c] {
			t.Errorf("意外的新建项：%s", c)
		}
	}
	// 相对路径统一用正斜杠（跨平台稳定）
	for _, f := range append(append([]FileAction{}, plan.Create...), plan.Replace...) {
		if strings.Contains(f.Rel, "\\") {
			t.Errorf("Rel 应使用正斜杠，得到 %q", f.Rel)
		}
	}
	// TotalBytes 只统计会写入的部分
	wantBytes := int64(len("brand new") + len("new content (longer)") + len("asar payload") + len("MZ ctl"))
	if plan.TotalBytes() != wantBytes {
		t.Errorf("TotalBytes 应为 %d，得到 %d", wantBytes, plan.TotalBytes())
	}
}

func TestBuildPlanIgnoresUpdaterArtifacts(t *testing.T) {
	root, staging := mkStaging(t)
	writeFile(t, filepath.Join(staging, "TestSecScanGui.exe"), "MZ")
	// 升级自身的中间产物绝不能被铺进安装根，否则会污染/递归
	writeFile(t, filepath.Join(staging, ".update", "pending.json"), "{}")
	writeFile(t, filepath.Join(staging, ".update", "staging", "x.txt"), "x")

	plan, err := BuildPlan(staging, root)
	if err != nil {
		t.Fatalf("BuildPlan 失败: %v", err)
	}
	total := len(plan.Create) + len(plan.Replace) + len(plan.Skip)
	if total != 1 {
		t.Fatalf("应只计划 1 个文件，得到 %d（.update 下的内容必须被过滤）", total)
	}
	if plan.Create[0].Rel != "TestSecScanGui.exe" {
		t.Errorf("唯一计划项应为 TestSecScanGui.exe，得到 %s", plan.Create[0].Rel)
	}
}

func TestBuildPlanRejectsEmptyStaging(t *testing.T) {
	root, staging := mkStaging(t)
	if _, err := BuildPlan(staging, root); err == nil {
		t.Error("空暂存目录应报错（避免「什么都没做」被当成升级成功）")
	}
}

func TestBuildPlanProducesDeterministicOrder(t *testing.T) {
	root, staging := mkStaging(t)
	for _, n := range []string{"c.txt", "a.txt", "b.txt", "dir/z.txt", "dir/a.txt"} {
		writeFile(t, filepath.Join(staging, n), n)
	}
	first, err := BuildPlan(staging, root)
	if err != nil {
		t.Fatalf("BuildPlan 失败: %v", err)
	}
	second, err := BuildPlan(staging, root)
	if err != nil {
		t.Fatalf("BuildPlan 失败: %v", err)
	}
	if len(first.Create) != len(second.Create) {
		t.Fatalf("两次计划条数不一致")
	}
	for i := range first.Create {
		if first.Create[i].Rel != second.Create[i].Rel {
			t.Errorf("计划顺序不确定：第 %d 项 %s vs %s", i, first.Create[i].Rel, second.Create[i].Rel)
		}
	}
}

func TestApplyPlanCreatesAndReplacesWithOldBackup(t *testing.T) {
	root, staging := mkStaging(t)
	writeFile(t, filepath.Join(root, "keep.txt"), "keep me")
	writeFile(t, filepath.Join(root, "changed.txt"), "old")

	writeFile(t, filepath.Join(staging, "changed.txt"), "new value")
	writeFile(t, filepath.Join(staging, "added.txt"), "added")
	writeFile(t, filepath.Join(staging, "keep.txt"), "keep me")

	plan, err := BuildPlan(staging, root)
	if err != nil {
		t.Fatalf("BuildPlan 失败: %v", err)
	}
	res, err := ApplyPlan(plan, ApplyOptions{})
	if err != nil {
		t.Fatalf("ApplyPlan 失败: %v", err)
	}

	if res.Created != 1 || res.Replaced != 1 || res.Skipped != 1 {
		t.Errorf("结果统计应为 新建1/覆盖1/跳过1，得到 %d/%d/%d", res.Created, res.Replaced, res.Skipped)
	}
	if readFile(t, filepath.Join(root, "changed.txt")) != "new value" {
		t.Error("覆盖后内容不正确")
	}
	if readFile(t, filepath.Join(root, "added.txt")) != "added" {
		t.Error("新建文件内容不正确")
	}
	if readFile(t, filepath.Join(root, "keep.txt")) != "keep me" {
		t.Error("内容相同的文件不应被改动")
	}

	// 关键：2026-11-10 起不再保留 .old 备份（官方支持下载指定版本，旧文件无回滚价值）。
	// 正常删除成功时连临时 .trash 都不应产生。
	if len(res.Trash) != 0 {
		t.Fatalf("正常覆盖不应产生临时文件，得到 %v", res.Trash)
	}
	if got := readFile(t, filepath.Join(root, "changed.txt")); got != "new value" {
		t.Errorf("覆盖后内容不正确：%s", got)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(root, "*.old*")); len(leftovers) != 0 {
		t.Errorf("不应产生 .old 备份：%v", leftovers)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(root, "*.trash.*")); len(leftovers) != 0 {
		t.Errorf("不应残留 .trash 临时文件：%v", leftovers)
	}
}

func TestApplyPlanDryRunTouchesNothing(t *testing.T) {
	root, staging := mkStaging(t)
	writeFile(t, filepath.Join(root, "changed.txt"), "old")
	writeFile(t, filepath.Join(staging, "changed.txt"), "new")
	writeFile(t, filepath.Join(staging, "added.txt"), "added")

	plan, err := BuildPlan(staging, root)
	if err != nil {
		t.Fatalf("BuildPlan 失败: %v", err)
	}
	res, err := ApplyPlan(plan, ApplyOptions{DryRun: true})
	if err != nil {
		t.Fatalf("ApplyPlan 失败: %v", err)
	}
	if readFile(t, filepath.Join(root, "changed.txt")) != "old" {
		t.Error("dry-run 不应改动文件")
	}
	if _, err := os.Stat(filepath.Join(root, "added.txt")); err == nil {
		t.Error("dry-run 不应新建文件")
	}
	if res.Created != 1 || res.Replaced != 1 {
		t.Errorf("dry-run 仍应给出计划统计，得到 新建%d/覆盖%d", res.Created, res.Replaced)
	}
}

func TestApplyPlanNestedDirectories(t *testing.T) {
	root, staging := mkStaging(t)
	writeFile(t, filepath.Join(staging, "a", "b", "c", "deep.txt"), "deep")

	plan, _ := BuildPlan(staging, root)
	if _, err := ApplyPlan(plan, ApplyOptions{}); err != nil {
		t.Fatalf("ApplyPlan 失败: %v", err)
	}
	if readFile(t, filepath.Join(root, "a", "b", "c", "deep.txt")) != "deep" {
		t.Error("嵌套目录未正确创建")
	}
}

func TestUniqueTrashNameAvoidsCollision(t *testing.T) {
	root, staging := mkStaging(t)
	_ = staging
	target := filepath.Join(root, "f.txt")
	writeFile(t, target, "x")

	first := uniqueTrashName(target)
	if !strings.HasPrefix(first, target+".trash.") {
		t.Errorf("临时名应为 <file>.trash.<时间戳>，得到 %s", first)
	}
	writeFile(t, first, "1")
	second := uniqueTrashName(target)
	if second == first {
		t.Errorf("临时名必须唯一，重复得到 %s", second)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Errorf("返回的临时名必须未被占用：%s", second)
	}
}

func TestCopyFileVerifiesContent(t *testing.T) {
	root, staging := mkStaging(t)
	src := filepath.Join(staging, "big.bin")
	// 跨多个读缓冲，确保流式复制没问题
	content := strings.Repeat("0123456789abcdef", 65536)
	writeFile(t, src, content)

	dst := filepath.Join(root, "big.bin")
	if err := copyFile(src, dst); err != nil {
		t.Fatalf("copyFile 失败: %v", err)
	}
	if readFile(t, dst) != content {
		t.Error("复制后内容不一致")
	}
	// 覆盖已存在文件也应成功
	writeFile(t, dst, "shorter")
	if err := copyFile(src, dst); err != nil {
		t.Fatalf("覆盖复制失败: %v", err)
	}
	if readFile(t, dst) != content {
		t.Error("覆盖后内容不一致")
	}
}

func TestFileSHA256(t *testing.T) {
	root, _ := mkStaging(t)
	p := filepath.Join(root, "a.txt")
	writeFile(t, p, "hello")
	// echo -n hello | sha256sum
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got, err := fileSHA256(p); err != nil || got != want {
		t.Errorf("sha256 应为 %s，得到 %s (err=%v)", want, got, err)
	}
}

func TestPathWithin(t *testing.T) {
	base := filepath.Clean("C:/app")
	if !pathWithin(base, filepath.Join(base, "resources", "app.asar")) {
		t.Error("子路径应判定为在之内")
	}
	if pathWithin(base, filepath.Clean("C:/app2/x")) {
		t.Error("同前缀的兄弟目录不应判定为在之内")
	}
	if pathWithin(base, filepath.Clean("C:/other")) {
		t.Error("外部目录不应判定为在之内")
	}
}

func TestWriteAppliedAndErrorMarkers(t *testing.T) {
	root, _ := mkStaging(t)
	// pending.json 里的版本号应被带到 applied.json
	if err := writeJSONAtomic(filepath.Join(root, ".update", "pending.json"), map[string]string{"version": "1.3.0"}); err != nil {
		t.Fatalf("写 pending 失败: %v", err)
	}
	res := &ApplyResult{Created: 2, Replaced: 1, Skipped: 5, Bytes: 1234, Trash: []string{"a.trash.1"}, AppliedAt: "2026-09-24T12:00:00Z"}
	if err := writeApplied(root, res, &Plan{}); err != nil {
		t.Fatalf("writeApplied 失败: %v", err)
	}
	applied := readFile(t, filepath.Join(root, ".update", "applied.json"))
	for _, want := range []string{`"version": "1.3.0"`, `"files": 3`, `"bytes": 1234`, "a.trash.1"} {
		if !strings.Contains(applied, want) {
			t.Errorf("applied.json 应包含 %s，实际内容：%s", want, applied)
		}
	}

	writeError(root, "replace", os.ErrPermission)
	errMark := readFile(t, filepath.Join(root, ".update", "error.json"))
	if !strings.Contains(errMark, `"stage": "replace"`) {
		t.Errorf("error.json 应记录阶段，实际：%s", errMark)
	}
}

func TestWriteJSONAtomicCreatesDirsAndNoTempLeftover(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "deep", "nested", "x.json")
	if err := writeJSONAtomic(p, map[string]int{"a": 1}); err != nil {
		t.Fatalf("writeJSONAtomic 失败: %v", err)
	}
	if !strings.Contains(readFile(t, p), `"a": 1`) {
		t.Error("内容不正确")
	}
	if _, err := os.Stat(p + ".tmp"); err == nil {
		t.Error("不应残留 .tmp 文件")
	}
}

func TestCleanupRemovesArtifactsButToleratesFailure(t *testing.T) {
	root, staging := mkStaging(t)
	writeFile(t, filepath.Join(staging, "x.txt"), "x")
	writeFile(t, filepath.Join(root, "TestSecScan-update.zip"), "zip")
	writeFile(t, filepath.Join(root, "TestSecScan-update.sha256.txt"), "sha")
	writeFile(t, filepath.Join(root, ".update", "pending.json"), "{}")
	trashFile := filepath.Join(root, "app.exe.trash.1700000000000000000")
	writeFile(t, trashFile, "temp")

	logs := []string{}
	cleanup(root, staging, "", []string{trashFile}, func(f string, a ...interface{}) {
		logs = append(logs, f)
	})

	for _, p := range []string{staging, filepath.Join(root, "TestSecScan-update.zip"), filepath.Join(root, "TestSecScan-update.sha256.txt"), filepath.Join(root, ".update", "pending.json"), trashFile} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("应已清理：%s", p)
		}
	}
	if _, err := os.Stat(root); err != nil {
		t.Error("安装根本身不能被删")
	}
}
