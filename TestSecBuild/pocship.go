package main

// pocship.go —— 发布包随包携带内置 POC 模板库（2026-10-20 新增，见 CLAUDE.md 3.695）
//
// 【为什么现在要随包带】
//
// 2026-10-14 的做法是"控制器二进制内嵌整库 + 启动自举"（空目录才释放），代价是：
//   - 自举的"非空一律不动作"策略让**存量机器永远拿不到模板更新**（而更新模板是常态操作：
//     误报调优、加规则、导入新 POC 都要改模板）；
//   - 每次升级都要为 3000+ 小文件做"暂存目录 + 原子换入"的写入编排。
//
// 用户口径（2026-10-20）："内置 POC 库的自举这个功能根本不需要：内网环境用户直接拷贝 poc 目录即可。"
// 于是自举与内嵌库整体下线，改为**发行包直接带 `poc/yaml`** —— 内网机器上把 `poc` 目录拷到控制器
// 运行目录旁边即可用，"拷贝 poc 目录"这句话因此是可执行的（此前包里根本没有这个目录）。
//
// 【只带 yaml，不带 pathScanTemplate】
//
// `poc/pathScanTemplate/`（目录字典）由控制器启动时自建/自愈（`common.EnsureDefaultPathScanTemplate`），
// 且体积大、属运行态数据，继续留在「暂不打包」清单里（见 stageexclude.go）。
// `poc/go`、`poc/wasm` 是开发/用户态的热加载与 WASM 模板，同样不进包。
//
// 【落点】
//
// staging 里的 `Controller/poc/yaml`，与控制器运行目录结构一致（控制器只从
// `<运行目录>/poc/yaml` 读模板）⇒ 免安装 zip / 安装包里就是同一个相对路径，拷贝即生效。

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// pocYamlRepoRel 仓库内置库的**单一事实源**（相对仓库根）。
	pocYamlRepoRel = "TestSecController/poc/yaml"
	// pocYamlStageRel 发布包内的落点（相对 staging 根）：与控制器运行目录结构一致。
	pocYamlStageRel = "Controller/poc/yaml"
)

// stagePocYaml 把仓库内置 POC 模板库拷进 staging（递归），返回拷贝的文件数。
//
// 调用方（stageComponents）必须在 sanitizeStage **之前**调用：清理步骤是"按清单删除"，
// 顺序反了会把刚拷进去的内容删掉。
func stagePocYaml(repoRoot, stageDir string) (int, error) {
	src := filepath.Join(repoRoot, filepath.FromSlash(pocYamlRepoRel))
	// 注意用 Stat+IsDir：本包 fileExists 的语义是"存在且**不是**目录"，拿它判目录会永远为假。
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return 0, fmt.Errorf("内置 POC 模板库缺失（发布包不允许打出没有模板的控制器）: %s", src)
	}
	count := 0
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, path)
		if rerr != nil {
			return rerr
		}
		dst := filepath.Join(stageDir, filepath.FromSlash(pocYamlStageRel), rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if err := copyFile(path, dst); err != nil {
			return err
		}
		count++
		return nil
	})
	if err != nil {
		return count, err
	}
	if count == 0 {
		return 0, fmt.Errorf("内置 POC 模板库为空（%s）：发布包会打出没有模板的控制器", src)
	}
	return count, nil
}
