package wasmApp

// crawlerTakeover_test.go —— 爬虫接管注册表护栏（2026-11-06）
//
// 覆盖三条硬约束：
//  1. 登记按调用方 uuid 归属、可注销、可整体重建（LoadAll 语义）；
//  2. ActiveCrawlerTakeover 多插件并存时取最近登记（按 UpdatedAt）；
//  3. DetectBrowserPath 显式配置 > 环境变量 > 候选清单的优先级（显式坏路径不采纳）。

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCrawlerTakeoverRegistry(t *testing.T) {
	ResetCrawlerTakeovers()
	defer ResetCrawlerTakeovers()

	if _, active := ActiveCrawlerTakeover(); active {
		t.Fatal("空注册表不得报告接管中")
	}

	SetCrawlerTakeover("plugin-a", CrawlerTakeoverConfig{Headless: true, ReplayBody: true, UpdatedAt: "2026-11-06 10:00:00"})
	cfg, active := ActiveCrawlerTakeover()
	if !active || cfg.PluginUUID != "plugin-a" || !cfg.Headless || !cfg.ReplayBody {
		t.Fatalf("登记后应可读到接管配置, got %+v active=%v", cfg, active)
	}

	//PluginUUID 由注册表强制归属，插件传什么都不改写归属
	SetCrawlerTakeover("plugin-b", CrawlerTakeoverConfig{PluginUUID: "伪造", UpdatedAt: "2026-11-06 10:01:00"})
	cfg, _ = ActiveCrawlerTakeover()
	if cfg.PluginUUID != "plugin-b" {
		t.Fatalf("归属必须按调用方 uuid 强制填充, got %q", cfg.PluginUUID)
	}

	//多插件并存：取最近登记
	if got := len(CrawlerTakeoverStatus()); got != 2 {
		t.Fatalf("注册表应有 2 条, got %d", got)
	}

	//注销单个插件
	ClearCrawlerTakeover("plugin-b")
	cfg, _ = ActiveCrawlerTakeover()
	if cfg.PluginUUID != "plugin-a" {
		t.Fatalf("注销后应回落到剩余登记, got %q", cfg.PluginUUID)
	}

	//整体重建（LoadAll 语义）：清空后无人接管
	ResetCrawlerTakeovers()
	if _, active := ActiveCrawlerTakeover(); active {
		t.Fatal("Reset 后不得仍有接管配置")
	}
}

func TestCrawlerTakeoverActivePicksLatest(t *testing.T) {
	ResetCrawlerTakeovers()
	defer ResetCrawlerTakeovers()

	SetCrawlerTakeover("plugin-old", CrawlerTakeoverConfig{UpdatedAt: time.Now().Add(-time.Hour).Format("2006-01-02 15:04:05")})
	SetCrawlerTakeover("plugin-new", CrawlerTakeoverConfig{UpdatedAt: time.Now().Format("2006-01-02 15:04:05")})
	cfg, _ := ActiveCrawlerTakeover()
	if cfg.PluginUUID != "plugin-new" {
		t.Fatalf("多插件并存应取最近登记, got %q", cfg.PluginUUID)
	}
}

func TestDetectBrowserPathExplicitPriority(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "chrome.exe")
	if err := os.WriteFile(fake, []byte("fake"), 0o644); err != nil {
		t.Fatalf("构造假浏览器失败: %v", err)
	}

	//显式路径存在：直接采用
	if got := DetectBrowserPath(fake); got != fake {
		t.Fatalf("显式存在的路径应直接采用, got %q", got)
	}
	//显式路径不存在：回退环境变量/候选清单，绝不采用坏路径
	if got := DetectBrowserPath(filepath.Join(dir, "not-exist.exe")); got == filepath.Join(dir, "not-exist.exe") {
		t.Fatal("不存在的显式路径不得被采用")
	}
}
