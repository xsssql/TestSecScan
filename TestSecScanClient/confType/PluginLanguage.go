package confType

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LoadPluginLanguages 扫描 scan-poc/plugin/<uuid>/language-<lang>.json 并注入语言包。
//
// 注入键格式：<语言>.<插件ID>.<key>
// 每个插件运行时通过 scan.T(key) 读取当前语言、当前插件 ID 下的文本。
//
// 2026-09-27：漏洞 WASM POC 目录（scan-poc/wasm/<VulnIde>/）下的 language-<lang>.json
// 一并加载（此前只有应用插件目录被扫描，漏洞 wasm 内用 scan.T() 取文案会回退返回 key 本身）。
func LoadPluginLanguages(baseDir string) error {
	if baseDir == "" {
		baseDir = PocRootDir() + "/plugin"
	}
	if err := loadPluginLanguagesDir(baseDir); err != nil {
		return err
	}
	// 漏洞 WASM POC 目录：同样按 <目录ID>/language-<lang>.json 注入（键空间 <语言>.<VulnIde>.<key>）
	return loadPluginLanguagesDir(PocRootDir() + "/wasm")
}

// loadPluginLanguagesDir 扫描一个插件根目录下的 <子目录>/language-<lang>.json 并注入语言包
func loadPluginLanguagesDir(baseDir string) error {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pluginID := e.Name()
		pluginDir := filepath.Join(baseDir, pluginID)
		files, _ := os.ReadDir(pluginDir)
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			name := strings.ToLower(f.Name())
			if !strings.HasPrefix(name, "language-") || !strings.HasSuffix(name, ".json") {
				continue
			}
			lang := strings.TrimSuffix(strings.TrimPrefix(name, "language-"), ".json")
			if lang == "" {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(pluginDir, f.Name()))
			if err != nil {
				return fmt.Errorf("读取插件语言包失败 %s: %w", f.Name(), err)
			}
			var m map[string]interface{}
			if err := json.Unmarshal(raw, &m); err != nil {
				return fmt.Errorf("解析插件语言包失败 %s: %w", f.Name(), err)
			}
			for key, val := range m {
				SetLang(lang+"."+pluginID+"."+key, val)
			}
		}
	}
	return nil
}
