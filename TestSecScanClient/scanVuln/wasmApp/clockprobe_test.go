package wasmApp

// ============================================================
// 插件宿主「真实时钟 / 真实睡眠」护栏（2026-10-15，见 CLAUDE.md 3.656）
//
// 由来（真机报障，用户原话："插件是我上次就是设置为启用状态"，但任务**完全没经过插件**）：
// sqlmap 插件拉起自带 sqlmapapi 后有一个"等端口就绪"的循环（160 × 750ms，HTTP 探测）。
// 真机上它在**同一条毫秒内**就宣告"就绪超时"并 `handled:false` 放弃整个任务 ——
// 而 sqlmapapi 其实当秒就正常启动了（插件 data/toollogs/sqlmap.log 有完整启动横幅）。
//
// 根因：宿主用 `wazero.NewModuleConfig()` 实例化插件模块时**没开 sys 时钟**。wazero 的默认实现是
//
//	Walltime/Nanotime：假时钟（实测 Now() 恒为 1640995200000 = 2026-01-01 之前）
//	Nanosleep       ：立即返回（实测 Sleep(2s) 实际耗时 10.9ms）
//
// （wazero config.go:585/610/635 的注释就写着"Use WithSys* for a usable implementation"。）
// 于是插件里一切与时间有关的行为都是错的：等待不等待、时间戳恒定、节流恒生效/恒失效。
//
// 本护栏用一个最小 wasm 探针（testdata/clockprobe）钉住两件事：
//  1. 宿主侧真实耗时 ≈ 探针里要求的 sleep 时长（>1s，而不是几十毫秒）；
//  2. 探针里的 time.Now() 不是假时钟（与真实时间的偏差在一分钟内）。
//
// 依赖 Go 工具链（GOOS=wasip1 交叉编译探针）；工具链不可用时跳过，不做假通过。
// ============================================================

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// buildClockProbePlugin 把 testdata/clockprobe/src 编译为
// testdata/clockprobe/plugin-clockprobe/build/clockprobe.wasm，返回插件根目录。
func buildClockProbePlugin(t *testing.T) string {
	t.Helper()
	abs, _ := filepath.Abs(".")
	srcDir := filepath.Join(abs, "testdata", "clockprobe", "src")
	root := filepath.Join(abs, "testdata", "clockprobe")
	outDir := filepath.Join(root, "plugin-clockprobe", "build")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("创建探针 build 目录失败: %v", err)
	}
	outPath := filepath.Join(outDir, "clockprobe.wasm")
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-o", outPath, ".")
	cmd.Dir = srcDir
	cmd.Env = append(os.Environ(),
		"GOOS=wasip1",
		"GOARCH=wasm",
		"GOWORK=off",
		"GOCACHE="+filepath.Join(os.TempDir(), "gocache-wasmapp-test"),
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("跳过：编译时钟探针失败（缺 Go 工具链？）: %v\n%s", err, out)
	}
	return root
}

func TestPluginRuntimeHasRealClockAndSleep(t *testing.T) {
	root := buildClockProbePlugin(t)
	m := newTestManagerWithRoot(t, root)

	var probe *Plugin
	for _, p := range m.Plugins() {
		if p.UUID == "plugin-clockprobe" {
			probe = p
		}
	}
	if probe == nil {
		t.Fatalf("时钟探针插件未加载：%v", m.Plugins())
	}

	req, _ := json.Marshal(map[string]any{"taskIde": "t-clock"})
	hostStart := time.Now()
	out, err := m.invoke(probe, HookTaskStart, req)
	hostElapsed := time.Since(hostStart)
	if err != nil {
		t.Fatalf("调用时钟探针失败: %v", err)
	}

	var resp struct {
		Handled   bool  `json:"handled"`
		SleptMs   int64 `json:"sleptMs"`
		NowUnixMs int64 `json:"nowUnixMs"`
	}
	if err := json.Unmarshal(out.respJSON, &resp); err != nil {
		t.Fatalf("解析探针应答失败: %v（原文 %s）", err, out.respJSON)
	}

	// ① 宿主侧必须真的等待（假睡眠时这里只有几十毫秒）
	if hostElapsed < 1200*time.Millisecond {
		t.Errorf("插件里的 time.Sleep(1500ms) 没有真的等待：宿主耗时仅 %v —— "+
			"说明宿主实例化插件模块时没开 WithSysNanosleep（wazero 默认"+
			"立即返回"+"）。"+
			"真机后果：sqlmap 插件\"等 sqlmapapi 就绪\"的循环瞬间跑完 160 次探测、直接放弃整个任务（插件完全不工作）。", hostElapsed)
	}
	// ② 探针自己也要测到"睡了"（假睡眠时 sleptMs≈0）
	if resp.SleptMs < 1200 {
		t.Errorf("探针内 time.Now() 差值只有 %dms（期望 ≥1200ms）——插件里的时间推进是假的", resp.SleptMs)
	}
	// ③ 时钟不能是假时钟（wazero 假 Walltime 实测恒为 1640995200000 = 2026-01-01 之前）
	now := time.Now().UnixMilli()
	if diff := now - resp.NowUnixMs; diff < -60_000 || diff > 60_000 {
		t.Errorf("插件里的 time.Now() 是假时钟：探针报 %d，真实时间 %d（偏差 %dms，超过 1 分钟）—— "+
			"说明宿主没开 WithSysWalltime/WithSysNanotime；后果包括：上报的耗时恒为 0、"+
			"状态上报节流恒生效/恒失效、漏洞描述里的"+"发现时间"+"恒为 2022-01-01。", resp.NowUnixMs, now, diff)
	}
	if !resp.Handled {
		t.Error("探针未声明 handled=true（夹具约定）")
	}
}
