package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReleaseBuildTagsDoNotEnablePprof 发布组件不得把 pprof 构建标签加进矩阵。
//
// pprof 代码只在 `//go:build pprof` 文件里；发布构建必须保持无该标签，
// 否则控制器 6060 / 扫描节点 6061 的未鉴权调试端点会重新进入发布二进制。
func TestReleaseBuildTagsDoNotEnablePprof(t *testing.T) {
	for _, c := range goComponents {
		for _, tag := range c.BuildTags {
			if strings.EqualFold(strings.TrimSpace(tag), "pprof") {
				t.Fatalf("发布组件 %s 的 BuildTags 包含 pprof —— 发布构建禁止启用 pprof 调试端点", c.Name)
			}
		}
	}
}

// TestReleaseComponentsHaveNoPprofDependency 对矩阵内全部组件做依赖图检查：
// 发布构建（当前 BuildTags，无 pprof）的传递依赖不得包含 net/http/pprof。
func TestReleaseComponentsHaveNoPprofDependency(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot, err := findRepoRoot(cwd)
	if err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "CGO_ENABLED=0")
	for _, c := range goComponents {
		pkg := c.Pkg
		if pkg == "" {
			pkg = "."
		}
		if !strings.HasPrefix(pkg, ".") {
			pkg = "./" + pkg
		}
		workDir := filepath.Join(repoRoot, c.Dir)
		if err := assertNoPprofDependency(c.Name, workDir, pkg, c.BuildTags, env); err != nil {
			t.Errorf("组件 %s: %v", c.Name, err)
		}
	}
}
