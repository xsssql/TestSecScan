// manifest.go —— GUI 包内三端捆绑清单（2026-10-03 新增）
//
// 这是构建器与 GUI 运行时之间的**新契约**（md/打包与分发需求设计.md B2）：
//   GUI 启动时读本清单，对三端做"存在性 + sha256"校验，缺失/不符 → 从包内
//   resources/components/ 释放/重释放（首装释放、误删修复、升级后版本对齐共用一条通道）。
// 清单随 components-stage/ 经 electron-builder extraResources 落到 resources/components/manifest.json。

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// bundleEntry 单个捆绑组件。
type bundleEntry struct {
	Name    string `json:"name"`    // 服务端口径组件名（controller/scanner/aiagent）
	Dir     string `json:"dir"`     // 释放目标目录名（Controller/ScanNode/AiAgent，布局契约）
	File    string `json:"file"`    // 包内相对 components/ 的文件路径（含目录，/ 分隔）
	Version string `json:"version"` // 构建版本（与 GUI 包版本一致）
	Sha256  string `json:"sha256"`  // hex 小写
	Size    int64  `json:"size"`    // 字节
}

// bundleManifest 包内清单。Schema 升级必须走版本号（对外协议冻结原则）。
type bundleManifest struct {
	Schema     int           `json:"schema"`
	GuiVersion string        `json:"guiVersion"`
	GOOS       string        `json:"goos"`
	GOARCH     string        `json:"goarch"`
	Components []bundleEntry `json:"components"`
}

const bundleSchemaV1 = 1

// writeBundleManifest 生成并写入 manifest.json（staging 目录根部，随 extraResources 进包）。
func writeBundleManifest(stageDir, guiVersion, goos, arch string, entries []bundleEntry) error {
	m := bundleManifest{
		Schema:     bundleSchemaV1,
		GuiVersion: guiVersion,
		GOOS:       goos,
		GOARCH:     arch,
		Components: entries,
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(stageDir, "manifest.json"), data, 0o644)
}

// readBundleManifest 读回并校验清单（构建期自检 + GUI 侧镜像实现的测试基准）。
func readBundleManifest(path string) (*bundleManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m bundleManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m.Schema != bundleSchemaV1 {
		return nil, fmt.Errorf("清单 schema=%d 不被支持（期望 %d）", m.Schema, bundleSchemaV1)
	}
	if len(m.Components) == 0 {
		return nil, fmt.Errorf("清单没有任何组件")
	}
	for _, e := range m.Components {
		if e.Name == "" || e.File == "" || len(e.Sha256) != 64 {
			return nil, fmt.Errorf("组件条目字段不完整: %+v", e)
		}
	}
	return &m, nil
}
