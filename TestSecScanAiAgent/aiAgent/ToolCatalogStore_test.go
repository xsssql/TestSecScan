package aiAgent

import (
	"encoding/json"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// applyCatalogForTest 组装一份目录同步载荷并走 ApplyToolCatalogSync（测试用）
func applyCatalogForTest(t *testing.T, hash string, tools []conf.AiToolInfo) {
	t.Helper()
	data, err := json.Marshal(conf.AiToolCatalogSync{CatalogHash: hash, Tools: tools})
	if err != nil {
		t.Fatalf("组装载荷失败: %v", err)
	}
	ApplyToolCatalogSync(data)
}

// TestToolCatalogStoreApplyAndMerge 覆盖缓存核心语义：
// 哈希变化 → 内存表更新且 ToolCatalog 合并多语言/示例入参；
// 相同哈希幂等；空载荷（控制器加载失败）不覆盖已有缓存；
// 未命中合并的条目保持源码描述（无 ExampleArgs）。
// 落盘路径指向临时目录（不污染包目录/真实配置）。
func TestToolCatalogStoreApplyAndMerge(t *testing.T) {
	prevPath := toolCatalogPath
	toolCatalogPath = t.TempDir() + "/ai_tools_cache.json"
	t.Cleanup(func() { toolCatalogPath = prevPath })

	const hash1 = "hash-0001"
	tools := []conf.AiToolInfo{
		{Name: "http_request", Description: "源码中文描述", ExampleArgs: `{"url":"https://t/","method":"GET"}`,
			Languages: map[string]conf.AiToolLangText{"en": {Description: "Send a custom HTTP request"}}},
		{Name: "finish", Description: "结束任务", ExampleArgs: `{"conclusion":"ok"}`},
	}

	// 首次应用：哈希变化 → 更新
	applyCatalogForTest(t, hash1, tools)
	if args, langs, ok := toolCatalogExtrasFor("http_request"); !ok || args == "" || langs["en"].Description == "" {
		t.Fatalf("应用后应能取到 http_request 的多语言增强: %q %v %v", args, langs, ok)
	}

	// ToolCatalog 合并：http_request 条目带 ExampleArgs/Languages；Description 仍为源码文本
	catalog := ToolCatalog()
	var found *conf.AiToolInfo
	for i := range catalog {
		if catalog[i].Name == "http_request" && !catalog[i].External {
			found = &catalog[i]
			break
		}
	}
	if found == nil {
		t.Fatal("工具目录里没有 http_request")
	}
	if found.ExampleArgs == "" || found.Languages == nil || found.Languages["en"].Description == "" {
		t.Errorf("上报条目未合并多语言增强: %+v", found)
	}
	if !strings.Contains(found.Description, "HTTP") {
		// 源码描述含"HTTP"字样；合并不得替换 Description（基准语言文本）
		t.Errorf("合并不应改写源码 Description: %q", found.Description)
	}

	// 幂等：相同哈希再应用不报错、内容不变
	applyCatalogForTest(t, hash1, tools)
	if args, _, _ := toolCatalogExtrasFor("http_request"); args == "" {
		t.Fatal("幂等应用后增强数据丢失")
	}

	// 空载荷（CatalogHash 空 / Tools 空）不覆盖缓存
	emptyPayload, _ := json.Marshal(conf.AiToolCatalogSync{CatalogHash: "", Tools: nil})
	ApplyToolCatalogSync(emptyPayload)
	if _, _, ok := toolCatalogExtrasFor("http_request"); !ok {
		t.Fatal("空载荷不应清空本地缓存")
	}

	// 哈希变化 → 更新为新内容
	tools2 := []conf.AiToolInfo{
		{Name: "http_request", Description: "源码中文描述", ExampleArgs: `{"url":"https://v2/"}`,
			Languages: map[string]conf.AiToolLangText{"en": {Description: "v2 description"}}},
	}
	applyCatalogForTest(t, "hash-0002", tools2)
	if args, langs, _ := toolCatalogExtrasFor("http_request"); args != `{"url":"https://v2/"}` || langs["en"].Description != "v2 description" {
		t.Errorf("哈希变化后应更新为新内容: %q %v", args, langs)
	}

	// 未命中合并的条目：注册表里一定有 finish（源码定义），缓存里也有 → 有增强；
	// 用一个不存在的名字确认查不到时不panic且 ok=false
	if _, _, ok := toolCatalogExtrasFor("no_such_tool"); ok {
		t.Error("未命中的工具名不应返回 ok=true")
	}

	// 清理：把内存表复位，避免影响其他用例（ToolCatalog 合并增强属进程级状态）
	toolCatalogMu.Lock()
	toolCatalogMemory = nil
	toolCatalogHash = ""
	toolCatalogMu.Unlock()
}
