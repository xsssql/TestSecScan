package wasmApp

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ============================================================
// 插件目录文件沙箱
//
// app_read_file / app_write_file 只能读写「插件自身目录」内的文件：
//   - 仅相对路径；拒绝绝对路径、../、Windows 反斜杠穿越；
//   - 拒绝符号链接（防逃逸到插件目录外）；
//   - 最终路径必须位于插件目录内（filepath.Rel 校验）。
// ============================================================

// safeJoin 把插件目录 + 相对路径安全拼接；越界/非法返回错误
func safeJoin(pluginDir, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" {
		return "", fmt.Errorf("路径不能为空")
	}
	rel = strings.ReplaceAll(rel, "\\", "/")
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") {
		return "", fmt.Errorf("不允许绝对路径: %s", rel)
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", fmt.Errorf("路径穿越被拒绝: %s", rel)
		}
	}
	full := filepath.Join(pluginDir, filepath.FromSlash(rel))
	relCheck, err := filepath.Rel(pluginDir, full)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("路径越界: %s", rel)
	}
	return full, nil
}

// readPluginFile 读取插件目录内文件；maxLen>0 时截断
func readPluginFile(pluginDir, rel string, maxLen int64) ([]byte, error) {
	full, err := safeJoin(pluginDir, rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("不允许符号链接: %s", rel)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	if maxLen > 0 && int64(len(data)) > maxLen {
		data = data[:maxLen]
	}
	return data, nil
}

// writePluginFile 写入插件目录内文件（自动创建父目录），返回写入字节数
func writePluginFile(pluginDir, rel string, data []byte) (int, error) {
	full, err := safeJoin(pluginDir, rel)
	if err != nil {
		return 0, err
	}
	if info, lerr := os.Lstat(full); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return 0, fmt.Errorf("不允许写入符号链接: %s", rel)
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return 0, err
	}
	f, err := os.OpenFile(full, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := f.Write(data)
	return n, err
}

// PluginDirEntry 插件沙箱目录条目（app_list_dir 返回）
type PluginDirEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"` // unix 秒
	IsDir   bool   `json:"isDir"`
}

// listPluginDir 列出插件目录内一个目录的直接子项（非递归；按名称排序）。
// 结果收集/状态检查等场景用：wasm 需要"结果目录里有哪些文件、多大、何时更新"。
func listPluginDir(pluginDir, rel string) ([]PluginDirEntry, error) {
	full, err := safeJoin(pluginDir, rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("不允许符号链接: %s", rel)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("不是目录: %s", rel)
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	out := make([]PluginDirEntry, 0, len(entries))
	for _, e := range entries {
		entry := PluginDirEntry{Name: e.Name(), IsDir: e.IsDir()}
		if fi, ferr := e.Info(); ferr == nil {
			entry.Size = fi.Size()
			entry.ModTime = fi.ModTime().Unix()
			entry.IsDir = fi.IsDir()
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
