// util.go —— 构建工具的基础设施：仓库定位 / 哈希 / 拷贝（2026-10-03 新增）

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// findRepoRoot 从 start 向上逐级找 go.work（与 tcpsec/root.go 同一口径，最多上溯 8 层）。
// 路径无关（需求 A4）的关键：构建工具从任何宿主、任何目录运行都能定位仓库根。
func findRepoRoot(start string) (string, error) {
	dir := start
	for i := 0; i < 8; i++ {
		if fileExists(filepath.Join(dir, "go.work")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("从 %s 向上未找到 go.work（请在仓库内运行）", start)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// dirExists 目录存在性（组件可用性探测用：开源仓库可能缺组件工程目录）。
func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// sha256File 计算文件 sha256（hex 小写）。
func sha256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// writeSha256Sidecar 写 sha256sum 兼容格式的伴随校验文件（"<hex>  <文件名>"，
// 与升级服务上传表单、pack-portable 的 parseSha256File 口径一致）。
func writeSha256Sidecar(path, hexStr string) error {
	name := filepath.Base(path)
	return os.WriteFile(path+".sha256.txt", []byte(fmt.Sprintf("%s  %s\n", hexStr, name)), 0o644)
}

// copyFile 按字节拷贝（保留 0755 权限位，跨平台释放后需要可执行）。
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}
