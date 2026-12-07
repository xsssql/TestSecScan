package aiFun

// ============================================================
// 插件目录内容指纹（hash）—— AiAgent 侧（2026-09-28 新增）
//
// 与控制器 dispatch/PluginHashSync.go、扫描节点 scanFun/PluginHash.go、GUI
// electron/eleMain/plugin/pluginFingerprint.ts **逐字镜像**（含排除规则），四侧各有
// 固定夹具单测防漂移（黄金值必须一致）。改动任何一行必须四侧同改。
//
// 用途（用户要求：插件上报走"目录内容指纹"而不是"已加载清单"）：AiAgent 注册/重连时
// 上报 AiConfig/plugins/ 下每个插件目录的内容指纹，控制器以
// <控制器插件根>/<uuid>/Plugin/aiagent/<uuid> 为基准比对：缺失 → 补发；指纹不一致
// （副本陈旧/被改）→ 重发覆盖。目录指纹与"插件是否加载成功"完全解耦。
//
// 算法：每文件 sha256(内容)；条目 = relPath(/ 分隔) + 0x00 + 文件hash(hex) + 0x00；
// 条目按 relPath 字节序**排序**后拼接再 sha256 取前 16 字节 hex（32 字符）。
// 排除项：根级 plugin.config.json（配置走独立通道）与根级 data/ 目录（运行时产物）。
// ============================================================

import (
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"

	conf "github.com/AiAgent/confType"
)

// pluginFileHashCache 文件级 hash 缓存（size+mtime 未变直接复用，与其余三侧同语义）
var pluginFileHashCache = struct {
	sync.Mutex
	m map[string]pluginFileCacheEntry
}{m: make(map[string]pluginFileCacheEntry)}

type pluginFileCacheEntry struct {
	size    int64
	mtimeNs int64
	sum     string
}

func pluginFileHash(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	abs, _ := filepath.Abs(path)
	mtimeNs := info.ModTime().UnixNano()

	pluginFileHashCache.Lock()
	cached, ok := pluginFileHashCache.m[abs]
	pluginFileHashCache.Unlock()
	if ok && cached.size == info.Size() && cached.mtimeNs == mtimeNs {
		return cached.sum, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var h hash.Hash = sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))

	pluginFileHashCache.Lock()
	pluginFileHashCache.m[abs] = pluginFileCacheEntry{size: info.Size(), mtimeNs: mtimeNs, sum: sum}
	pluginFileHashCache.Unlock()
	return sum, nil
}

// pluginDirHash 计算插件目录内容指纹；目录不存在/为空返回 ""。
// 与控制器 / 扫描节点 / GUI 三侧逐字镜像——改任何一行必须四侧同改并同步黄金值。
func pluginDirHash(root string) (string, error) {
	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	type dirEntry struct {
		rel string
		sum string
	}
	var entries []dirEntry
	walkErr := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if rel == "data" {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "plugin.config.json" {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		sum, ferr := pluginFileHash(p)
		if ferr != nil {
			return ferr
		}
		entries = append(entries, dirEntry{rel: rel, sum: sum})
		return nil
	})
	if walkErr != nil {
		return "", walkErr
	}
	if len(entries) == 0 {
		return "", nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].rel < entries[j].rel })
	h := sha256.New()
	for _, e := range entries {
		h.Write([]byte(e.rel))
		h.Write([]byte{0})
		h.Write([]byte(e.sum))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:16]), nil
}

// listLocalPluginHashes 列出本地已装插件的内容指纹（AiConfig/plugins 一级子目录 → 指纹）。
// 随注册信息上报，控制器据此做差集补装与陈旧覆盖（安装那一刻离线的代理补缺）。
// 目录不存在/读不了返回 nil——控制器按「未上报」处理，不会误判为空清单而全量重发。
func listLocalPluginHashes() map[string]string {
	root := filepath.Join(conf.GetDIr(), "AiConfig", "plugins")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := make(map[string]string, len(entries))
	for _, e := range entries {
		if !e.IsDir() || !validPluginUuid(e.Name()) {
			continue
		}
		h, herr := pluginDirHash(filepath.Join(root, e.Name()))
		if herr != nil || h == "" {
			// 读不了或目录无有效文件：只登记名字（空指纹），控制器按"同名存在但内容未知"处理
			out[e.Name()] = ""
			continue
		}
		out[e.Name()] = h
	}
	if len(out) == 0 {
		return nil // 与 listLocalPluginUUIDs 同语义：空=未上报（避免老控制器误判全量重发）
	}
	return out
}

// listLocalPluginUUIDsFromHashes 指纹表的键集合（旧控制器只认清单字段 Plugins 时的兼容口径）。
// 排序保证回包稳定（便于日志比对与单测）。
func listLocalPluginUUIDsFromHashes(hashes map[string]string) []string {
	if hashes == nil {
		return nil
	}
	out := make([]string, 0, len(hashes))
	for u := range hashes {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}
