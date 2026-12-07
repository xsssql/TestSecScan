package scanFun

// ============================================================
// 插件内容指纹（hash）—— 节点侧（2026-09-26 新增）
//
// 与控制器 dispatch/PluginHashSync.go 的 pluginDirHash **逐字镜像**（含排除规则），
// 两侧各有固定夹具单测防漂移（黄金值必须一致）。改动任何一行必须两侧同改。
//
// 用途：控制器广播 QueryPluginHash → 本处理器遍历 scan-poc/plugin/<uuid>/ 计算每个
// 插件目录指纹 → 回 PluginHashReport → 控制器比对，缺失/不一致的插件走既有
// AddPluginPackage 定点重发（本节点解压覆盖后自动重载 wasm 插件管理器）。
//
// 算法：每文件 sha256(内容)；条目 = relPath(/ 分隔) + 0x00 + 文件hash + 0x00；
// 条目按 relPath 字节序**排序**后拼接再 sha256 取前 16 字节 hex。
// 排序保证同一组文件无论遍历顺序如何指纹恒定（防"内容相同顺序不同"的误判）；
// 文件改名/增删/内容变化都会改变指纹（目录镜像语义：改名不重发节点上就是旧文件名）。
// 排除项：根级 plugin.config.json（AddPluginConfig 独立通道）、根级 data/ 目录
// （wasm 状态外化/工具日志/结果收集等运行时产物）、任意层级的 sig.json（签名元数据，
// 重签名不算内容变化，2026-11-12 与控制器同步）；以及打包时被剔除的目录
// （__pycache__ / node_modules / .git / .cache / .vite-temp，见 pluginHashSkipDirs）。
// ⚠️ 排除规则必须与控制器打包规则一致，否则两侧指纹永远不等（2026-10-21 sqlmap 报障）。
// ============================================================

import (
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	conf "github.com/TestSecScanClient/confType"
)

// pluginHashSkipDirs 不参与指纹的目录（与控制器 dispatch/pluginPackSkipDirs 同源）：
// 这些目录在打包分发时被剔除。若指纹把它们算进来，控制器源目录里的 __pycache__ 等
// 会让节点侧永远算不出相同指纹 ⇒ 每轮对账重发整包（2026-10-21 sqlmapapi 报障）。
var pluginHashSkipDirs = map[string]bool{
	"node_modules": true, ".git": true, ".vite-temp": true, ".cache": true, "__pycache__": true,
}

// pluginFileHashCache 文件级 hash 缓存（size+mtime 未变直接复用，与控制器侧同语义）
var pluginFileHashCache = struct {
	sync.Mutex
	m map[string]pluginFileCacheEntry
}{m: make(map[string]pluginFileCacheEntry)}

type pluginFileCacheEntry struct {
	size    int64
	mtimeNs int64
	sum     string
}

// pluginFileHash 单文件 sha256（流式读取，带 size+mtime 缓存）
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
// 与控制器 dispatch/PluginHashSync.go 逐字镜像——改任何一行必须两侧同改并同步黄金值。
func pluginDirHash(root string) (string, error) {
	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return "", nil // 目录不存在视为"无内容"（调用方按缺失处理）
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
			// 运行时状态目录 + 打包时被剔除的目录（依赖树/版本库/构建缓存）都不属于包内容。
			if rel == "data" || pluginHashSkipDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "plugin.config.json" { // 配置走 AddPluginConfig 独立通道，不属于包内容
			return nil
		}
		if !d.Type().IsRegular() { // 跳过符号链接等非常规条目
			return nil
		}
		// 签名元数据不参与指纹（2026-11-12，与控制器 dispatch/PluginHashSync.go 同步修改）：
		// 一键签名重写 sig.json（wasm 字节与签名钥匙不变）不应被对账误判为"内容变化"
		// 而全量 RemoveAll+重发已安装插件。验签用副本自带的 sig.json，对同一 wasm 恒有效。
		if strings.EqualFold(d.Name(), "sig.json") {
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

// pluginHashInFlight 指纹计算进行中标记（超大插件目录首次计算可能耗时，
// 期间收到的新查询直接跳过——回报结果与进行中那轮一致，无需重算）
var pluginHashInFlight atomic.Bool

// QueryPluginHash 控制器请求插件指纹对账：遍历本节点插件目录逐个计算并回报。
// Data: 空。回包: {nodeUuid, hashes: {pluginUuid: hash}}（scan 通道 PluginHashReport）。
func (fun *ScanFunClient) QueryPluginHash(conn net.Conn, tcpData conf.TcpDataType) {
	ReportPluginHashes()
}

// ReportPluginHashes 计算本节点全部插件指纹并上报控制器（PluginHashReport）。
//
// **节点启动时也主动调一次**（2026-10-15，用户要求："各节点启动的时候必须检验插件hash，
// 不一致则需要重新下发"）：控制器侧本来就支持"收到 PluginHashReport 即比对 → 不一致就定点
// 重发"（dispatch/PluginHashSync.go::PluginHashReport → syncPluginsToNode），此前只是
// **节点不主动报**，全靠控制器"节点注册后延迟 15s 查一轮 + 每 5 分钟轮询"——控制器那一轮
// 若因重启/抖动错过，节点上的插件就可能长时间停在旧版本（用户报障形态：改过插件/换过版本，
// 节点仍在用旧的，只能人工重装）。
//
// 现在启动即自报：注册上线 → 本函数上报指纹 → 控制器比对 → 不一致立刻 AddPluginPackage 重发。
// 计算异步（自带完整 sqlmap 的插件目录很大，首次要读几百个文件），并有 in-flight 去重：
// 与控制器那一轮查询撞上时只算一次、只报一次。
func ReportPluginHashes() {
	if !pluginHashInFlight.CompareAndSwap(false, true) {
		return // 上一轮还在算（结果与这轮一致，无需重算）
	}
	go func() {
		defer pluginHashInFlight.Store(false)
		hashes := make(map[string]string)
		pluginRoot := filepath.Join(conf.PocRootDir(), "plugin")
		entries, err := os.ReadDir(pluginRoot)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				h, herr := pluginDirHash(filepath.Join(pluginRoot, e.Name()))
				if herr != nil || h == "" {
					continue // 目录不可读/不是插件内容：不回报，控制器按缺失处理自动补发
				}
				hashes[e.Name()] = h
			}
		}
		// 留一条可见日志：节点日志里能确认"启动已自检插件指纹"，便于排查"为什么没重发"
		conf.LogInfo(conf.LogOption{LangKey: "scan.PluginHash-01"}, "", len(hashes))
		_ = conf.Call.SendTcpDataJson(nil, "scan", "PluginHashReport", "", "",
			"PluginHashReport", map[string]any{"nodeUuid": conf.GConf.UUID, "hashes": hashes})
	}()
}
