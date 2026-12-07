// gobuild.go —— 纯 Go 组件交叉编译（2026-10-03 新增）
//
// 三端 + 更新器全部 CGO_ENABLED=0，任意宿主可产出全矩阵（需求 A2/D5）。
// 版本经 -ldflags -X 注入（需求 A3）；产物旁写 .sha256.txt 伴随校验（升级服务上传表单要用）。

package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// assertExecutable 校验产物是目标平台的可执行文件（PE/ELF/Mach-O magic）。
//
// 为什么必须有：对**非 main 包**执行 `go build -o file` 会写出 ar 包归档且退出码 0
// （实机踩过：controller/scanner 产物是 998B/25KB 的归档，真机上进程根本起不来）。
// 构建期不做这个校验，坏产物会一路流进升级链路。
func assertExecutable(path, goos string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	b := make([]byte, 4)
	if _, err := io.ReadFull(f, b); err != nil {
		return err
	}
	ok := false
	switch goos {
	case "windows":
		ok = b[0] == 'M' && b[1] == 'Z'
	case "linux":
		ok = b[0] == 0x7f && b[1] == 'E' && b[2] == 'L' && b[3] == 'F'
	case "darwin":
		m := binary.LittleEndian.Uint32(b)
		ok = m == 0xfeedface || m == 0xfeedfacf || m == 0xcafebabe || m == 0xbebafeca
	}
	if !ok {
		return fmt.Errorf("产物不是 %s 可执行文件（magic=% x）—— 构建目标不是 main 包", goos, b)
	}
	return nil
}

// pprofTransitiveAllowed 允许"传递依赖含 pprof"的组件例外（目前只有扫描节点）。
//
// 扫描节点的 Go POC 解释器依赖 `github.com/traefik/yaegi/stdlib` 暴露完整标准库，
// 该包为支持 `import "net/http/pprof"` 会传递链接 net/http/pprof。完全移除需要 fork
// 19MB 的 yaegi stdlib 生成代码，代价过大；因此扫描节点在 `scanVuln/gopoc/no_pprof_release.go`
// 做发布态隔离（从解释器符号表删除 pprof + 重置 http.DefaultServeMux），
// 并在 `cmd/pprof_release.go` 不启动 6061 监听。这里只允许"传递依赖"，**直接 import 一律禁止**。
var pprofTransitiveAllowed = map[string]bool{
	CompScanner: true,
}

// assertNoPprofDependency 构建前检查目标包的依赖图：发布二进制绝不允许包含 net/http/pprof。
//
// 检查分两层：
//  1. 目标 main 包的**直接 import** 绝不允许 net/http/pprof（所有组件）；
//  2. 传递依赖：默认也不允许；仅 pprofTransitiveAllowed 的组件（扫描节点，yaegi 原因）
//     放行，且该组件必须已有发布态运行时隔离（见 map 注释）。
//
// 为什么在构建工具里做：pprof 端点未鉴权，暴露 goroutine/heap/cpu 画像会泄露内部状态；
// 控制器/扫描节点历史上无条件 `go build` 都带 pprof。现在 pprof 代码放在
// `//go:build pprof` 文件里，发布构建不带头标签即不会进二进制；本检查再兜一层，
// 防止以后有人把 pprof 导入移回普通文件、或在 BuildTags 里误加 `pprof`。
func assertNoPprofDependency(component, workDir, pkg string, tags []string, env []string) error {
	tagArgs := []string{}
	if len(tags) > 0 {
		tagArgs = append(tagArgs, "-tags", strings.Join(tags, ","))
	}

	// ① 直接 import：任何组件都不允许。
	directArgs := append([]string{"list", "-f", `{{join .Imports "\n"}}`}, tagArgs...)
	directArgs = append(directArgs, pkg)
	direct := exec.Command("go", directArgs...)
	direct.Dir = workDir
	direct.Env = env
	out, err := direct.CombinedOutput()
	if err != nil {
		return fmt.Errorf("go list %s 失败: %v\n%s", pkg, err, string(out))
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == "net/http/pprof" {
			return fmt.Errorf("%s 直接 import 了 net/http/pprof —— "+
				"pprof 调试端点不得进入发布二进制（必须放在 //go:build pprof 文件里）", pkg)
		}
	}

	// ② 传递依赖：默认禁止；扫描节点的 yaegi 例外已在 pprofTransitiveAllowed 说明。
	if pprofTransitiveAllowed[component] {
		return nil
	}
	depsArgs := append([]string{"list", "-deps"}, tagArgs...)
	depsArgs = append(depsArgs, pkg)
	deps := exec.Command("go", depsArgs...)
	deps.Dir = workDir
	deps.Env = env
	out, err = deps.CombinedOutput()
	if err != nil {
		return fmt.Errorf("go list -deps %s 失败: %v\n%s", pkg, err, string(out))
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == "net/http/pprof" {
			return fmt.Errorf("%s 的发布构建传递依赖包含 net/http/pprof —— "+
				"pprof 调试端点不得进入发布二进制（检查是否误加 pprof 标签或新增了会链接 pprof 的依赖）", pkg)
		}
	}
	return nil
}

// buildGoComponent 交叉编译一个纯 Go 组件，返回产物路径。
func buildGoComponent(repoRoot, outRoot, version string, c goComponent, goos, arch string) (string, error) {
	outDir := filepath.Join(outRoot, c.Name, goos, arch, "binary")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	bin := filepath.Join(outDir, exeName(c.Base, goos))

	ldflags := "-s -w"
	if c.VersionVar != "" {
		ldflags += " -X " + c.VersionVar + "=" + version
	}

	pkg := c.Pkg
	if pkg == "" {
		pkg = "."
	}
	if !strings.HasPrefix(pkg, ".") {
		// 相对包模式必须带 ./：裸 "cmd" 会匹配标准库 cmd/（见 matrix.go Pkg 注释）
		pkg = "./" + pkg
	}
	args := []string{"build", "-trimpath", "-ldflags", ldflags, "-o", bin}
	if len(c.BuildTags) > 0 {
		args = append(args, "-tags", strings.Join(c.BuildTags, ","))
	}
	args = append(args, pkg)
	workDir := filepath.Join(repoRoot, c.Dir)
	env := append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+arch)
	// 发布二进制不得包含 net/http/pprof：构建前先查依赖图，命中直接失败（不产出可疑产物）。
	if err := assertNoPprofDependency(c.Name, workDir, pkg, c.BuildTags, env); err != nil {
		return "", fmt.Errorf("%s (%s/%s): %w", c.Name, goos, arch, err)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = workDir
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s (%s/%s) 构建失败: %v\n%s", c.Name, goos, arch, err, string(out))
	}
	if err := assertExecutable(bin, goos); err != nil {
		return "", fmt.Errorf("%s (%s/%s): %w", c.Name, goos, arch, err)
	}

	hexStr, _, err := sha256File(bin)
	if err != nil {
		return "", fmt.Errorf("计算 %s sha256 失败: %w", bin, err)
	}
	if err := writeSha256Sidecar(bin, hexStr); err != nil {
		return "", err
	}
	return bin, nil
}
