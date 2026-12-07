package wasmApp

// crawlerTakeover.go —— 「自动化爬虫接管」注册表（2026-11-06）
//
// ============================================================================
// 定位（第三方插件扩展点）
// ============================================================================
// 内置自动化爬虫（scanFun/AutoCrawl.go）默认是「HTTP GET 为主、无头浏览器智能回退」。
// 本注册表给**应用插件**提供一个公开扩展点：插件经宿主函数 app_crawler_takeover
// 把「接管配置」登记到这里，内置爬虫在每轮爬取开始时读取快照，切换为
// 「无头浏览器主导、HTTP GET 兜底」的引擎策略（显式浏览器路径/有头无头/非GET种子
// 请求体重放均由插件配置驱动）。
//
// 生命周期（单一代码路径，无独立落盘）：
//   - 配置真源 = 控制器 plugin.config.json（SavePluginConfig 下发 AddPluginConfig）；
//   - 节点落盘 scan-poc/plugin/<uuid>/plugin.config.json 后 Manager.Reload() →
//     LoadAll 重载 → 对导出 应用_Init 的插件调一次 → 插件读自身配置后经
//     app_crawler_takeover(set/clear) 登记 —— 因此**节点重启**（LoadAll）与
//     **配置更新**（Reload）都会重建注册表，天然满足「重启后恢复上次保存的状态」；
//   - LoadAll 开头统一 ResetCrawlerTakeovers()：插件包被删除/重载后残留登记自动清零，
//     不存在"插件没了接管还在"的悬挂状态。
//
// 任务隔离（多任务并发都开「启用自动化爬虫」时）：
//   - 爬虫在每轮 runAutoCrawl 开始时**快照**一次 ActiveCrawlerTakeover()，
//     进行中的任务不受配置热更新影响；
//   - 每个任务的浏览器实例独立（chromedp 每实例独立临时 user-data-dir，见
//     AutoCrawlBrowser.go），任务间不共享 Cookie 池/进程。

import (
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

// CrawlerTakeoverConfig 一个插件登记的爬虫接管配置。
type CrawlerTakeoverConfig struct {
	PluginUUID  string `json:"pluginUUID"`  //登记方插件（宿主函数按调用方 uuid 强制填充，插件冒充不了别人）
	BrowserPath string `json:"browserPath"` //浏览器可执行文件路径；空 = 自动探测（内置探测 > 环境变量）
	Headless    bool   `json:"headless"`    //true=无头（缺省）；false=有头（需要桌面会话，失败自动回退 HTTP）
	ReplayBody  bool   `json:"replayBody"`  //true=非GET种子按原方法+请求体重放渲染（过全局扫描过滤规则门禁）
	UpdatedAt   string `json:"updatedAt"`   //最近登记时间（YYYY-MM-DD HH:MM:SS，仅展示用）
}

// crawlerTakeoverRegistry 注册表本体（进程内、不落盘；见文件头生命周期说明）
var (
	crawlerTakeoverMu       sync.RWMutex
	crawlerTakeoverRegistry = map[string]CrawlerTakeoverConfig{}
)

// SetCrawlerTakeover 登记/更新一个插件的接管配置（uuid 由宿主按调用方强制填充）。
func SetCrawlerTakeover(uuid string, cfg CrawlerTakeoverConfig) {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return
	}
	cfg.PluginUUID = uuid
	if cfg.UpdatedAt == "" {
		cfg.UpdatedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	crawlerTakeoverMu.Lock()
	crawlerTakeoverRegistry[uuid] = cfg
	crawlerTakeoverMu.Unlock()
}

// ClearCrawlerTakeover 注销一个插件的接管配置。
func ClearCrawlerTakeover(uuid string) {
	crawlerTakeoverMu.Lock()
	delete(crawlerTakeoverRegistry, strings.TrimSpace(uuid))
	crawlerTakeoverMu.Unlock()
}

// ResetCrawlerTakeovers 清空注册表（Manager.LoadAll 开头调用：重载后由各插件的
// 应用_Init 重新登记，删除的插件自然不再出现）。
func ResetCrawlerTakeovers() {
	crawlerTakeoverMu.Lock()
	crawlerTakeoverRegistry = map[string]CrawlerTakeoverConfig{}
	crawlerTakeoverMu.Unlock()
}

// ActiveCrawlerTakeover 当前生效的接管配置（多个插件都登记时取最近登记的一个）。
// 每轮爬取开始时快照一次，之后配置变化不影响进行中的任务。
func ActiveCrawlerTakeover() (CrawlerTakeoverConfig, bool) {
	crawlerTakeoverMu.RLock()
	defer crawlerTakeoverMu.RUnlock()
	if len(crawlerTakeoverRegistry) == 0 {
		return CrawlerTakeoverConfig{}, false
	}
	uuids := make([]string, 0, len(crawlerTakeoverRegistry))
	for uuid := range crawlerTakeoverRegistry {
		uuids = append(uuids, uuid)
	}
	sort.Slice(uuids, func(i, j int) bool {
		return crawlerTakeoverRegistry[uuids[i]].UpdatedAt > crawlerTakeoverRegistry[uuids[j]].UpdatedAt
	})
	return crawlerTakeoverRegistry[uuids[0]], true
}

// CrawlerTakeoverStatus 注册表全量快照（插件指令 get-status 回显用）。
func CrawlerTakeoverStatus() []CrawlerTakeoverConfig {
	crawlerTakeoverMu.RLock()
	defer crawlerTakeoverMu.RUnlock()
	out := make([]CrawlerTakeoverConfig, 0, len(crawlerTakeoverRegistry))
	for _, cfg := range crawlerTakeoverRegistry {
		out = append(out, cfg)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PluginUUID < out[j].PluginUUID })
	return out
}

// DetectBrowserPath 跨平台探测本机可用的 Chrome/Edge/Chromium（2026-11-06 自
// scanFun/AutoCrawlBrowser.go 迁移收口：wasmApp 与 scanFun 两侧共用，避免复制两份清单。
// scanFun → wasmApp 单向依赖，wasmApp 不能反向 import scanFun）。
//
// 优先级：插件显式配置 > 环境变量 TSS_AUTO_CRAWL_CHROME > 系统候选清单。
// explicit 非空且存在时直接采用（插件「浏览器路径」配置）。
func DetectBrowserPath(explicit string) string {
	if p := strings.TrimSpace(explicit); p != "" {
		if crawlerTakeoverFileExists(p) {
			return p
		}
	}
	if p := strings.TrimSpace(os.Getenv("TSS_AUTO_CRAWL_CHROME")); p != "" {
		if crawlerTakeoverFileExists(p) {
			return p
		}
	}

	candidates := make([]string, 0, 12)
	if os.PathSeparator == '\\' { //Windows
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			candidates = append(candidates,
				base+`\Google\Chrome\Application\chrome.exe`,
				base+`\Microsoft\Edge\Application\msedge.exe`,
			)
		}
	} else { //Linux / macOS
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge"} {
			if path, err := exec.LookPath(name); err == nil {
				return path
			}
		}
		candidates = append(candidates,
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		)
	}

	for _, p := range candidates {
		if crawlerTakeoverFileExists(p) {
			return p
		}
	}
	return ""
}

// crawlerTakeoverFileExists 判断文件存在且不是目录
func crawlerTakeoverFileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}
