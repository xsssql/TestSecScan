package dataflow

// param_sink_multi_test.go —— 「同函数多 sink 多值补报」与「深链路收敛预算」回归测试（2026-09-14）
//
// 背景一（多值）：paramSink 摘要此前是三份**单值** map（行号/路径/规则号），
// 同一形参到达多个 sink 时后写覆盖前写 → 跨函数与迭代回调两条补报路径都只报得出一个
// （迭代回调里还有 `break`，且 `for range` map 顺序随机 → 报哪一条不确定）。现改为多值。
//
// 背景二（预算）：定点迭代此前每轮只跑"摘要遍"的变化判定，**产出遍也会写摘要**
// （StmtReturn 的 retSteps/retDeps 不受 summaryPass 限制）却被忽略，且预算偏小
// （引擎侧 4 / 库默认 6），跨文件链深度一深就在链尾传播到位前 break → 漏报。

import (
	"fmt"
	"strings"
	"testing"
)

// cmdSinkConfig 两个命令执行 sink（system / shell_exec）+ $_GET 源
func cmdSinkConfig() Config {
	return Config{
		Sources: []Source{{Path: "$_GET"}},
		Sinks: []Sink{
			{Path: "system", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"},
			{Path: "shell_exec", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"},
		},
	}
}

// TestCrossFileParamMultipleSinks 同一形参到达多个 sink 时，**每一个**都要补报。
// 修复前：只报最后写入的那一条（且随 map 迭代顺序漂移）。
func TestCrossFileParamMultipleSinks(t *testing.T) {
	p := buildProject(t, map[string]string{
		"lib/run.php": "<?php\nfunction runBoth($cmd) {\n  system($cmd);\n  shell_exec($cmd);\n}\n",
		"web/a.php":   "<?php\nfunction f() {\n  $x = $_GET['x'];\n  runBoth($x);\n}\n",
	})
	fs := Analyze(p, cmdSinkConfig())

	byLine := map[int]string{}
	for _, fd := range fs {
		if fd.File == "lib/run.php" {
			byLine[fd.Line] = normPath(fd.SinkPath)
		}
	}
	if len(byLine) != 2 {
		t.Fatalf("被调函数内两个 sink 都应得到跨函数补报，实际 %d 条: %+v", len(byLine), fs)
	}
	seen := map[string]bool{}
	for _, path := range byLine {
		seen[path] = true
	}
	if !seen["system"] || !seen["shell_exec"] {
		t.Errorf("两条 sink 的 SinkPath 应分别为 system / shell_exec，实际 %+v", byLine)
	}
}

// TestCrossFileParamSingleSinkUnchanged 单 sink 场景行为不变（防多值改造引入重复补报）
func TestCrossFileParamSingleSinkUnchanged(t *testing.T) {
	p := buildProject(t, map[string]string{
		"lib/run.php": "<?php\nfunction runOne($cmd) {\n  system($cmd);\n}\n",
		"web/a.php":   "<?php\nfunction f() {\n  $x = $_GET['x'];\n  runOne($x);\n}\n",
	})
	fs := Analyze(p, cmdSinkConfig())
	n := 0
	for _, fd := range fs {
		if fd.File == "lib/run.php" && normPath(fd.SinkPath) == "system" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("单 sink 应恰好补报 1 条，实际 %d 条: %+v", n, fs)
	}
}

// TestIterationCallbackMultipleSinks 迭代回调内同一形参到达多个 sink 时逐个补报。
// 修复前该路径有 `break`，只报一条；且 `for p := range` 顺序随机，同一份代码两次扫描
// 报出的代表位置可能不同（不确定性）。
func TestIterationCallbackMultipleSinks(t *testing.T) {
	p := buildProject(t, map[string]string{
		"cb.js": "function f() {\n  const list = req.body.list;\n  list.forEach(function (x) {\n    exec(x);\n    execSync(x);\n  });\n}\n",
	})
	cfg := Config{
		Sources: []Source{{Path: "req.body"}},
		Sinks: []Sink{
			{Path: "exec", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"},
			{Path: "execSync", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"},
		},
	}
	fs := Analyze(p, cfg)
	lines := map[int]bool{}
	for _, fd := range fs {
		if fd.Name == "集合元素经迭代回调到达危险点" {
			lines[fd.Line] = true
		}
	}
	if len(lines) != 2 {
		t.Fatalf("回调内两个 sink 都应补报，实际 %d 条: %+v", len(lines), fs)
	}
	// 确定性：重复分析结果必须一致（排序后逐条相同）
	fs2 := Analyze(p, cfg)
	if len(fs) != len(fs2) {
		t.Fatalf("两次分析命中数不一致：%d vs %d", len(fs), len(fs2))
	}
	for i := range fs {
		if fs[i].Line != fs2[i].Line || fs[i].SinkPath != fs2[i].SinkPath {
			t.Errorf("第 %d 条命中不稳定：%+v vs %+v", i, fs[i], fs2[i])
		}
	}
}

// TestDeepCrossFileChainNeedsBudget 深链路跨文件收敛需要足够的迭代预算。
// 链：entry → a1 → a2 → … → aN → system($x)，每轮摘要只能多传一跳，故预算须 ≥ 跳数。
// 断言：预算 1（显然不够）不命中；默认预算下命中链尾 sink（修复前引擎侧预算 4 / 库默认 6 不够）。
func TestDeepCrossFileChainNeedsBudget(t *testing.T) {
	const hops = 8
	var sb strings.Builder
	sb.WriteString("<?php\n")
	for i := 1; i <= hops; i++ {
		if i == hops {
			sb.WriteString(fmt.Sprintf("function a%d($x) {\n  system($x);\n}\n", i))
			continue
		}
		sb.WriteString(fmt.Sprintf("function a%d($x) {\n  a%d($x);\n}\n", i, i+1))
	}
	sb.WriteString("function entry() {\n  $v = $_GET['v'];\n  a1($v);\n}\n")
	p := buildProject(t, map[string]string{"chain.php": sb.String()})

	// 预算 1：一跳都传不出去，必须不命中（证明本用例确实受预算约束）
	short := cmdSinkConfig()
	short.MaxIter = 1
	if hasFinding(Analyze(p, short), "chain.php", "system") {
		t.Errorf("预算 1 轮不应命中 %d 跳链尾的 sink（用例失去区分度）", hops)
	}

	// 默认预算：链尾 sink 必须命中
	if !hasFinding(Analyze(p, cmdSinkConfig()), "chain.php", "system") {
		t.Fatalf("默认迭代预算应能收敛 %d 跳跨函数链，实际未命中链尾 sink", hops)
	}
}
