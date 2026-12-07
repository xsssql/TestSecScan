package aiAgent

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// audit_loader —— 代码审计包落盘与解压（2026-08-29 阶段3 P3-T5）
// ============================================================================
// 数据流：
//   控制器 (startAiTask) → task.AuditPackages (base64 字节) → 本文件
//   → 落盘到 <GetDIr>/aiagent-audit/<TaskIde>/<Hash>/<Name>
//   → **平铺解压到 <GetDIr>/aiagent-audit/<TaskIde>/<Hash>/**（与控制器 common.ArchiveExtract 口径一致，
//      2026-09-14 统一；此前 AiAgent 多套一层 <name-without-ext>/ 导致源码路径两端不一致）
//   → 返回的目录追加到 task.AuditPackageDirs，供 tool_audit 沙箱使用
//   → 写入 .tss_audit_extracted 标记用于幂等复用（见 auditExtractMarker）
//
// 2026-09-21：根目录由 audit/ 改为 aiagent-audit/（见 confType.AuditRootDir 的说明）。
// **平铺解压的层级口径不变**——控制器按 AuditPackageDirs 里本端返回的路径读文件，与根目录名无关。
// ============================================================================

// auditMaxSingleSize 单个审计包解压后总大小上限（500MB；防止恶意 zip 炸弹）
const auditMaxSingleSize = 500 * 1024 * 1024

// auditMaxFileCount 单个审计包内文件数上限（防止大量小文件打爆 inode）
const auditMaxFileCount = 100000

// auditExtractMarker 解压完成标记（幂等复用依据，2026-09-14）。
//
// 为什么需要标记：统一后解压产物**平铺在 pkgDir**（与控制器一致），而原归档文件也在 pkgDir 里，
// 用"目录非空"判断是否已解压会被原归档本身误判为已解压 → 必须用独立标记文件。
const auditExtractMarker = ".tss_audit_extracted"

// DeleteTaskAuditDirs 删除任务在本机落盘/解压的代码审计包目录 aiagent-audit/<TaskIde>/（2026-09-10）。
// 控制器永久删除任务后随 DeleteTaskClean 指令调用；目录不存在视为已清理。
func DeleteTaskAuditDirs(taskIde string) error {
	if taskIde == "" {
		return nil
	}
	root := filepath.Join(conf.AuditRootDir(), taskIde)
	if _, err := os.Stat(root); err != nil {
		return nil
	}
	return os.RemoveAll(root)
}

// saveAndExtractAuditPackages 处理任务随行的所有审计包
//   - 已存在的目录（按 hash 判重）直接复用，避免重复解压
//   - 解压成功/复用成功的目录一并返回
//   - 任何单个包失败都不影响其它包，错误信息拼接后返回
func saveAndExtractAuditPackages(task *conf.AiPentestTask) ([]string, error) {
	if task == nil || len(task.AuditPackages) == 0 {
		return nil, nil
	}

	root := filepath.Join(conf.AuditRootDir(), task.TaskIde)
	if err := os.MkdirAll(root, 0755); err != nil {
		return nil, fmt.Errorf("创建审计根目录失败: %w", err)
	}

	var (
		dirs []string
		errs []string
	)

	for _, pkg := range task.AuditPackages {
		dir, err := processOneAuditPackage(root, pkg)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", pkg.Name, err))
			continue
		}
		if dir != "" {
			dirs = append(dirs, dir)
		}
	}

	if len(errs) > 0 {
		return dirs, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return dirs, nil
}

// processOneAuditPackage 处理单个审计包：
//  1. base64 解码 + 校验 hash（hash 匹配则跳过 base64 写入，已落盘复用即可）
//  2. 落盘原文件到 root/<Hash>/<Name>
//  3. 解压到 root/<Hash>/<dir-no-ext>/（按扩展名分发 zip / rar / 7z）
//  4. 返回解压后的目录路径（已存在则直接返回已存在目录）
func processOneAuditPackage(root string, pkg conf.AiAuditPackageFile) (string, error) {
	hash := strings.TrimSpace(pkg.Hash)
	name := strings.TrimSpace(pkg.Name)
	if hash == "" || name == "" {
		return "", fmt.Errorf("包元数据缺失 hash/name")
	}
	// 仅允许 [0-9a-f]{64} 形式的 hash（与 SHA-256 一致）
	if len(hash) != 64 {
		return "", fmt.Errorf("hash 长度异常: %s", hash)
	}
	for _, c := range hash {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return "", fmt.Errorf("hash 含非 hex 字符: %s", hash)
		}
	}
	// 文件名安全：拒绝 ../、绝对路径
	cleanName := filepath.Clean(name)
	if cleanName == ".." || strings.HasPrefix(cleanName, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("拒绝文件名穿越: %s", name)
	}
	if filepath.IsAbs(cleanName) {
		return "", fmt.Errorf("拒绝绝对文件名: %s", name)
	}

	pkgDir := filepath.Join(root, hash)
	srcPath := filepath.Join(pkgDir, cleanName)
	markerPath := filepath.Join(pkgDir, auditExtractMarker)

	// 已按统一口径解压过 → 直接复用（幂等标记，见 auditExtractMarker 说明）
	if _, err := os.Stat(markerPath); err == nil {
		return pkgDir, nil
	}

	// 确保原归档就位：已在盘且 hash 一致则复用，否则从 base64 落盘并强校验
	archiveReady := false
	if fi, err := os.Stat(srcPath); err == nil && pkg.Size > 0 && fi.Size() == pkg.Size {
		if h, err := fileSHA256Hex(srcPath); err == nil && h == hash {
			archiveReady = true
		}
	}
	if !archiveReady {
		raw, verr := decodeBase64Loose(pkg.Base64)
		switch {
		case verr != nil || len(raw) == 0:
			verr = fmt.Errorf("base64 解码失败: %v", verr)
		case int64(len(raw)) != pkg.Size:
			verr = fmt.Errorf("字节数不匹配（声明 %d 实际 %d）", pkg.Size, len(raw))
		default:
			sum := sha256.Sum256(raw)
			if hex.EncodeToString(sum[:]) != hash {
				verr = fmt.Errorf("hash 校验失败（数据被篡改或传输错误）")
			}
		}
		if verr != nil {
			// 控制器已解压（Extracted=true）且 pkgDir 有内容 → 以控制器产物为准直接复用：
			// 控制器在上传时已校验 hash 并解压完成，此处不必因重新校验失败而中断
			// （也兼容"只下发目录、未带 base64"的场景）。
			if pkg.Extracted {
				if entries, e := os.ReadDir(pkgDir); e == nil && len(entries) > 0 {
					_ = os.WriteFile(markerPath, []byte("controller"), 0644)
					return pkgDir, nil
				}
			}
			return "", verr
		}
		if err := os.MkdirAll(pkgDir, 0755); err != nil {
			return "", fmt.Errorf("创建包目录失败: %w", err)
		}
		if err := os.WriteFile(srcPath, raw, 0644); err != nil {
			return "", fmt.Errorf("写入原文件失败: %w", err)
		}
	}

	ext := strings.ToLower(filepath.Ext(cleanName))
	dirName := strings.TrimSuffix(cleanName, filepath.Ext(cleanName))
	if dirName == "" {
		dirName = "extracted"
	}

	// 统一解压口径（2026-09-14 根因修复）：**平铺解压到 pkgDir**，与控制器
	// common.ArchiveExtract(DstDir=audit/<TaskIde>/<Hash>) 完全一致。
	// 旧实现解压到 pkgDir/<归档名去扩展名>/，控制器平铺 → 同一 zip 两个目录层级不一致：
	// ca_finding.File 记的是 AiAgent 侧带前缀路径（如 127.0.0.1/ping.php），
	// 控制器按平铺找不到文件 → 结果面板「代码内容为空或文件不可读」。
	// 兼容清理：先移除旧实现可能留下的嵌套目录（若归档内确有同名目录，随后的解压会重新创建），
	// 这样历史任务目录在下次运行时自动纠正为平铺。
	if legacy := filepath.Join(pkgDir, dirName); legacy != pkgDir {
		_ = os.RemoveAll(legacy)
	}
	if err := os.MkdirAll(pkgDir, 0755); err != nil {
		return "", fmt.Errorf("创建解压目录失败: %w", err)
	}

	switch ext {
	case ".zip", ".jar", ".war", ".apk":
		if err := unzipToDir(srcPath, pkgDir); err != nil {
			return "", err
		}
	case ".rar":
		if err := extractWithSystemTool("unrar", []string{"x", "-y", "-o+", srcPath, pkgDir}, pkgDir); err != nil {
			return "", fmt.Errorf("rar 解压失败（需安装 unrar 并加入 PATH）: %w", err)
		}
	case ".7z":
		if err := extractWithSystemTool("7z", []string{"x", "-y", "-o" + pkgDir, srcPath}, pkgDir); err != nil {
			return "", fmt.Errorf("7z 解压失败（需安装 7z/7za 并加入 PATH）: %w", err)
		}
	case ".tar", ".tar.gz", ".tgz", ".tar.bz2", ".tbz2":
		// tar 系列暂不内置（与控制器 common.ArchiveExtract 一致：rar/7z/tar 需系统工具；阶段3 先支持 zip）
		return "", fmt.Errorf("暂不支持的归档格式: %s（阶段3 仅内置 zip；rar/7z/tar 可后续扩展）", ext)
	default:
		return "", fmt.Errorf("不支持的归档格式: %s", ext)
	}

	_ = os.WriteFile(markerPath, []byte("extracted"), 0644)
	return pkgDir, nil
}

// unzipToDir 纯 Go 解压 zip 到目标目录（带 zip 炸弹防御：单文件、总大小、文件数上限）
func unzipToDir(zipPath, dstDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("打开 zip 失败: %w", err)
	}
	defer r.Close()

	if len(r.File) > auditMaxFileCount {
		return fmt.Errorf("zip 内文件数过多（%d > %d）", len(r.File), auditMaxFileCount)
	}

	var totalSize int64
	for _, f := range r.File {
		// 路径穿越防御：拒绝 ../、绝对路径
		name := f.Name
		if filepath.IsAbs(name) || strings.Contains(name, ".."+string(filepath.Separator)) ||
			strings.HasPrefix(name, "../") || name == ".." {
			return fmt.Errorf("zip 内条目路径非法: %s", name)
		}
		totalSize += int64(f.UncompressedSize64)
		if totalSize > auditMaxSingleSize {
			return fmt.Errorf("zip 解压后总大小超限（> %d 字节）", auditMaxSingleSize)
		}
	}

	for _, f := range r.File {
		// 再次校验（防止 size 累加在循环外被绕过）
		target := filepath.Join(dstDir, f.Name)
		if !strings.HasPrefix(filepath.Clean(target), dstDir) {
			return fmt.Errorf("zip 内条目越界: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}

		// 单文件 5GB 上限（与 auditMaxFileBytes 对齐）
		if f.UncompressedSize64 > 5*1024*1024*1024 {
			return fmt.Errorf("zip 内单文件过大: %s", f.Name)
		}

		src, err := f.Open()
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
		if err != nil {
			src.Close()
			return err
		}
		// 限制写入字节数（防止解压炸弹）
		if _, err := io.CopyN(dst, src, int64(f.UncompressedSize64)+1); err != nil && err != io.EOF {
			src.Close()
			dst.Close()
			return err
		}
		src.Close()
		dst.Close()
	}
	return nil
}

// extractWithSystemTool 调用系统外部工具解压（unrar / 7z）
func extractWithSystemTool(tool string, args []string, _ string) error {
	cmd := exec.Command(tool, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s 执行失败: %w (输出: %s)", tool, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// decodeBase64Loose 宽松 base64 解码（去空白 + 容忍 data:xxx;base64, 前缀）
func decodeBase64Loose(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if idx := strings.Index(s, ";base64,"); idx > 0 {
		s = s[idx+len(";base64,"):]
	}
	// 去空白
	var b strings.Builder
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		b.WriteRune(r)
	}
	return base64.StdEncoding.DecodeString(b.String())
}

// fileSHA256Hex 读取文件并计算 SHA-256 hex 字符串
func fileSHA256Hex(path string) (string, error) {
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

// 防止 import 未使用警告
var _ = bytes.NewReader
