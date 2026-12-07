package wasmApp

import (
	"os"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 任务维度护栏：①宿主把任务「安全测试代理」下发给插件；②插件的任务日志落到 log/task/<task>/
//
// 由来（2026-10-15，用户两条明确要求）：
//   · "如果用户设置了 安全测试代理设置 那么也需要通过 sqlmapapi 的接口添加代理支持"
//     —— 代理值必须在**任务启动钩子**里下发：`conf.GConf.TaskRun[taskIde]` 是在
//     QueueTaskInit 的 TaskStartHook **之后**才写入的，插件若改从 app_task_env 取会静默拿到空串；
//   · "任务相关的日志必须放到 log/task/<task>/ 任务日志里"
//     —— 插件任务钩子的日志此前统一走 pluginLogf（系统日志、不带任务归属），
//     任务日志里一行插件记录都没有，用户按任务排查时只能看到"插件毫无动静"。
//
// 用仓库自带测试插件（testdata/src，编译产物由 buildTestPlugin 生成）做端到端断言：
// 该插件的 应用_OnTaskStart 会回显收到的 secTestProxy（`[LOG] secTestProxy=…`），
// 宿主把插件日志逐条写进任务日志 —— 于是"下发"与"落点"两件事能在同一处读到。
//
// 反向注入：①把 TaskStartRequest.SecTestProxy 的赋值删掉 → 本例如期失败（任务日志里没有代理值）；
//           ②把 pluginTaskLogs 换成 pluginLogf（系统日志）→ 第二条断言失败。
// ============================================================

func TestTaskScopedPluginLogsGoToTaskLog(t *testing.T) {
	buildTestPlugin(t) // 确保 fixture 产物含本次回显（每次跑测试都会重编）
	isolateScanRoot(t) // TSS_ROOT → 临时根：系统日志与任务日志都落在临时目录，不污染仓库

	conf.InitLog(4096, conf.LevelDebug)
	t.Cleanup(func() {
		// 收尾顺序很关键（Windows 上句柄未关就删不掉目录，t.TempDir 的清理会直接报 FAIL）：
		//   ① 关日志系统（等 owner goroutine 退出、释放文件句柄）→ ② 交给 t.TempDir 清理临时根
		//   → ③ 重新 InitLog 到一个**不再清理**的临时根。
		// ③ 不能省：`submit` 往**已关闭**的 channel 发送会 panic，而本包后续用例仍会打日志。
		conf.ShutdownLog()
		conf.FlushAuditLog() // 审计日志是**独立文件句柄**（log/scan-audit-*.log），不关同样删不掉目录
		if scratch, err := os.MkdirTemp("", "tss-log-scratch-"); err == nil {
			_ = os.Setenv("TSS_ROOT", scratch)
			conf.InitLog(1024, conf.LevelDebug)
		}
	})

	m := newTestManager(t)
	if loaded, skipped := m.LoadAll(); len(loaded) == 0 {
		t.Fatalf("测试插件未加载（loaded=%v skipped=%v）", loaded, skipped)
	}

	const taskIde = "t-plugin-tasklog"
	// 与扫描节点同序：先 TaskRunBegin（建立/清空任务日志），再 TaskStartHook
	conf.TaskRunBegin(taskIde, "护栏任务", "")
	m.TaskStartHook(&conf.NewWebScanTaskConfig{
		TaskIde:             taskIde,
		TaskName:            "护栏任务",
		SecTestProxyAddress: "http://127.0.0.1:8080",
	})
	conf.FlushLogs()

	logPath := conf.TaskLogPath(taskIde)
	body, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("任务日志未生成（%s）: %v", logPath, err)
	}
	txt := string(body)

	if !strings.Contains(txt, "secTestProxy=http://127.0.0.1:8080") {
		t.Errorf("任务日志里没有宿主下发的安全测试代理 —— TaskStartRequest.secTestProxy 没带上，"+
			"plugins 拿不到代理就无法让 sqlmap 走任务配置的上游代理。任务日志(%s):\n%s", logPath, txt)
	}
	if !strings.Contains(txt, "插件[plugin-0001]") {
		t.Errorf("插件日志没有落到任务日志（应形如 `插件[plugin-0001] …`）—— "+
			"任务相关的日志必须进 log/task/<task>/。任务日志(%s):\n%s", logPath, txt)
	}
}
