package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ============================================================
// 替换引擎：把 staging 解压出来的文件铺到安装根目录
//
// 核心策略（对应 md/自动升级方案.md 6.5.4）：
//   1. 内容相同的文件直接跳过 —— 避免每次升级都全量拷贝几百 MB；
//   2. 内容不同的既有文件**直接删除后写新文件**（2026-11-10 起不再保留 .old 备份：
//      官方升级服务支持下载指定版本，旧文件没有回滚价值，反而会让"上一轮 .old 还在
//      被占用"把替换逻辑复杂化）；删不掉（极少数仍被占用）才改名成 .trash.<时间戳>
//      临时让位，复制完成后立即尝试删除，删不掉由 GUI 下次启动清理。
//   3. 不保留任何长期备份。
// ============================================================

// FileAction 单个文件的替换动作。
type FileAction struct {
	// Rel 相对安装根的正斜杠路径（同时也是 staging 内的相对路径）
	Rel string
	// Src staging 内的绝对路径
	Src string
	// Dst 安装根内的绝对路径
	Dst string
	// Size 源文件大小
	Size int64
	// SHA256 源文件摘要（与既有文件比对用）
	SHA256 string
}

// Plan 一次升级的完整替换计划。
type Plan struct {
	Create  []FileAction // 目标不存在
	Replace []FileAction // 目标存在且内容不同
	Skip    []FileAction // 目标存在且内容相同
}

// TotalBytes 计划写入的总字节数。
func (p *Plan) TotalBytes() int64 {
	var n int64
	for _, f := range p.Create {
		n += f.Size
	}
	for _, f := range p.Replace {
		n += f.Size
	}
	return n
}

// ApplyOptions 执行选项。
type ApplyOptions struct {
	// DryRun 只统计不写盘
	DryRun bool
}

// ApplyResult 执行结果。
type ApplyResult struct {
	Created   int      `json:"created"`
	Replaced  int      `json:"replaced"`
	Skipped   int      `json:"skipped"`
	Bytes     int64    `json:"bytes"`
	Trash     []string `json:"trash,omitempty"`
	AppliedAt string   `json:"appliedAt"`
}

// 跳过这些相对路径：升级自身的中间产物不能被铺进安装根，否则会递归/污染。
var blockedPrefixes = []string{".update/", ".update"}

// BuildPlan 遍历 staging 生成替换计划。
func BuildPlan(stagingDir, rootDir string) (*Plan, error) {
	plan := &Plan{}
	total := 0

	err := filepath.Walk(stagingDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(stagingDir, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)

		// 防越界：Rel 不应含 ..（staging 内部本来就不该有，出现了说明来源可疑）
		if strings.HasPrefix(rel, "../") || rel == ".." {
			return fmt.Errorf("暂存目录内出现上跳路径：%s", rel)
		}
		// 升级自身的中间产物不参与替换
		blocked := false
		for _, bp := range blockedPrefixes {
			if rel == bp || strings.HasPrefix(rel, bp+"/") {
				blocked = true
				break
			}
		}
		if blocked {
			return nil
		}

		dst := filepath.Join(rootDir, filepath.FromSlash(rel))
		// 目标必须在安装根之内（防御 rel 归一化后越界）
		if !pathWithin(rootDir, dst) {
			return fmt.Errorf("目标路径越界：%s", rel)
		}

		action := FileAction{Rel: rel, Src: p, Dst: dst, Size: info.Size()}

		dstInfo, statErr := os.Stat(dst)
		switch {
		case statErr != nil || dstInfo.IsDir():
			// 目标不存在（或同名目录，按覆盖处理）
			plan.Create = append(plan.Create, action)
		default:
			// 目标存在：先比大小，再比摘要（大小不同就无需读盘）
			sameSize := dstInfo.Size() == info.Size()
			if sameSize {
				srcSum, herr := fileSHA256(p)
				if herr != nil {
					return herr
				}
				dstSum, herr2 := fileSHA256(dst)
				if herr2 != nil {
					return herr2
				}
				action.SHA256 = srcSum
				if srcSum == dstSum {
					plan.Skip = append(plan.Skip, action)
					total++
					return nil
				}
			}
			plan.Replace = append(plan.Replace, action)
		}
		total++
		return nil
	})
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, fmt.Errorf("暂存目录内没有任何可替换的文件：%s", stagingDir)
	}

	// 排序保证执行顺序确定（便于复现问题与人工核对日志）
	sortActions(plan.Create)
	sortActions(plan.Replace)
	sortActions(plan.Skip)
	return plan, nil
}

func sortActions(list []FileAction) {
	sort.Slice(list, func(i, j int) bool { return list[i].Rel < list[j].Rel })
}

// ApplyPlan 执行替换计划。
func ApplyPlan(plan *Plan, opts ApplyOptions) (*ApplyResult, error) {
	res := &ApplyResult{AppliedAt: time.Now().Format(time.RFC3339)}

	steps := make([]FileAction, 0, len(plan.Create)+len(plan.Replace))
	steps = append(steps, plan.Create...)
	steps = append(steps, plan.Replace...)

	for _, f := range steps {
		if opts.DryRun {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f.Dst), 0o755); err != nil {
			return res, fmt.Errorf("创建目录失败 %s: %w", filepath.Dir(f.Dst), err)
		}

		if _, err := os.Lstat(f.Dst); err == nil {
			// 既有文件：先删除（不保留 .old 备份）。删不掉（极少数：仍被独占锁定）
			// 才改名成 .trash.<时间戳> 临时让位，复制后由 cleanup 立刻尝试删除。
			if derr := os.Remove(f.Dst); derr != nil {
				trash := uniqueTrashName(f.Dst)
				if rerr := os.Rename(f.Dst, trash); rerr != nil {
					return res, fmt.Errorf("既无法删除也无法移走 %s：remove=%v, rename=%v", f.Dst, derr, rerr)
				}
				res.Trash = append(res.Trash, trash)
			}
			if err := copyFile(f.Src, f.Dst); err != nil {
				return res, fmt.Errorf("写入 %s 失败：%w", f.Dst, err)
			}
			res.Replaced++
		} else {
			if err := copyFile(f.Src, f.Dst); err != nil {
				return res, fmt.Errorf("写入 %s 失败：%w", f.Dst, err)
			}
			res.Created++
		}
		res.Bytes += f.Size
	}

	if opts.DryRun {
		res.Created = len(plan.Create)
		res.Replaced = len(plan.Replace)
	}
	res.Skipped = len(plan.Skip)
	return res, nil
}

// uniqueTrashName 生成不冲突的 `.trash.<时间戳>` 临时名。
// 只是"让出被占用文件名"的手段，不是备份：复制完成后由 cleanup 立即删除。
func uniqueTrashName(dst string) string {
	base := dst + ".trash"
	for i := 0; i < 100; i++ {
		cand := fmt.Sprintf("%s.%d", base, time.Now().UnixNano()+int64(i))
		if _, err := os.Lstat(cand); err != nil {
			return cand
		}
	}
	return fmt.Sprintf("%s.%d", base, time.Now().UnixNano())
}

// copyFile 复制文件并顺带校验摘要（就地发现写入损坏）。
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}

	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(out, h), in)
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if syncErr != nil {
		_ = os.Remove(dst)
		return syncErr
	}
	if closeErr != nil {
		return closeErr
	}

	// 回读源摘要做对比（大文件也只多读一遍源，代价可接受；写坏了能立刻发现）
	want, err := fileSHA256(src)
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		_ = os.Remove(dst)
		return fmt.Errorf("写入校验失败：期望 %s，实际 %s", want, got)
	}
	return nil
}

// fileSHA256 流式计算文件摘要。
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// pathWithin 判断 abs 是否位于 base 之内。
func pathWithin(base, abs string) bool {
	base = filepath.Clean(base)
	abs = filepath.Clean(abs)
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// ============================================================
// 与 GUI 的交接文件（<root>/.update/）
// ============================================================

// appliedMarker 与 eleMain/update/portable.ts 的 AppliedUpdate 对应。
type appliedMarker struct {
	Version   string   `json:"version"`
	AppliedAt string   `json:"appliedAt"`
	Files     int      `json:"files"`
	Bytes     int64    `json:"bytes"`
	Trash     []string `json:"trash,omitempty"`
}

type errorMarker struct {
	At      string `json:"at"`
	Stage   string `json:"stage"`
	Message string `json:"message"`
}

// writeApplied 写 applied.json（版本号取 pending.json 里的目标版本）。
func writeApplied(root string, res *ApplyResult, plan *Plan) error {
	version := ""
	if p := readPendingVersion(filepath.Join(root, ".update", "pending.json")); p != "" {
		version = p
	}
	m := appliedMarker{
		Version:   version,
		AppliedAt: res.AppliedAt,
		Files:     res.Created + res.Replaced,
		Bytes:     res.Bytes,
		Trash:     res.Trash,
	}
	_ = plan
	return writeJSONAtomic(filepath.Join(root, ".update", "applied.json"), m)
}

// writeError 写 error.json，供 GUI 下次启动时展示失败原因。
func writeError(root, stage string, err error) {
	_ = writeJSONAtomic(filepath.Join(root, ".update", "error.json"), errorMarker{
		At:      time.Now().Format(time.RFC3339),
		Stage:   stage,
		Message: err.Error(),
	})
}

func readPendingVersion(p string) string {
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	var m struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &m) != nil {
		return ""
	}
	return m.Version
}

func writeJSONAtomic(p string, v interface{}) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// cleanupTrash 删除替换时临时让位的 .trash 文件；删不掉不算失败（留待 GUI 下次启动清理）。
func cleanupTrash(trash []string, logf func(string, ...interface{})) {
	failed := 0
	for _, p := range trash {
		// RemoveAll：极少情况下被临时移走的是同名目录（BuildPlan 把"同名目录"按覆盖处理）
		if err := os.RemoveAll(p); err != nil {
			failed++
		}
	}
	if failed > 0 {
		logf("有 %d 个 .trash 临时文件暂时删不掉（文件仍被占用），将在 GUI 下次启动时清理", failed)
	}
}

// cleanup 清理升级中间产物。删不掉的不算失败（可能仍被占用，留到下次启动）。
func cleanup(root, staging, pendingPath string, trash []string, logf func(string, ...interface{})) {
	removeAll := func(p, label string) {
		if strings.TrimSpace(p) == "" {
			return
		}
		if _, err := os.Lstat(p); err != nil {
			return
		}
		if err := os.RemoveAll(p); err != nil {
			logf("清理 %s 失败（留待下次启动）：%v", label, err)
		}
	}

	removeAll(staging, "staging 目录")
	removeAll(filepath.Join(root, "TestSecScan-update.zip"), "升级包体")
	removeAll(filepath.Join(root, "TestSecScan-update.sha256.txt"), "校验文件")
	if strings.TrimSpace(pendingPath) != "" {
		removeAll(pendingPath, "pending.json")
	} else {
		removeAll(filepath.Join(root, ".update", "pending.json"), "pending.json")
	}

	// 替换时因"删不掉旧文件"而临时改名的 .trash：此刻通常已可删除；
	// 删不掉就留给 GUI 下次启动清理（并在日志里说明，不制造"备份还在"的错觉）。
	cleanupTrash(trash, logf)
}
