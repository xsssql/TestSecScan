package scanVuln

// taskExecution_test.go —— 暂停/停止「节点回执」护栏（2026-10-21）。
//
// 背景：控制器修复 ModifyTaskStatus 路由后，还需要节点明确回报"扫描执行已真正退出"。
// 本用例钉住两条最容易退化的语义：
//  1. 任务执行未结束时**不得**回执（否则界面显示已暂停、节点还在推日志）；
//  2. 执行结束后回执必须带 RequestId / 目标状态，供控制器只认最新一次请求。

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

func TestWaitTaskExecutionTracksNestedExecutions(t *testing.T) {
	const ide = "task-exec-test"
	end1 := BeginTaskExecution(ide)
	end2 := BeginTaskExecution(ide)

	if !IsTaskExecutionRunning(ide) {
		t.Fatal("BeginTaskExecution 后应处于执行中")
	}
	if WaitTaskExecution(ide, 50*time.Millisecond) {
		t.Fatal("还有执行未退出时 WaitTaskExecution 不应返回 true")
	}

	end1()
	if WaitTaskExecution(ide, 50*time.Millisecond) {
		t.Fatal("只退出一个执行时仍应超时（重复分配场景必须等全部退出）")
	}

	end2()
	if !WaitTaskExecution(ide, time.Second) {
		t.Fatal("全部执行退出后 WaitTaskExecution 应立即返回 true")
	}
	if IsTaskExecutionRunning(ide) {
		t.Fatal("全部执行退出后不应仍为执行中")
	}

	// 下一轮执行重新计数（暂停后用户又启动）
	end3 := BeginTaskExecution(ide)
	if WaitTaskExecution(ide, 30*time.Millisecond) {
		t.Error("新一轮执行开始后 WaitTaskExecution 应再次等待")
	}
	end3()
}

func TestModifyTaskTypeACKWaitsForExecutionExit(t *testing.T) {
	origSend := conf.Call.SendTcpDataJson
	origRun := conf.GConf.TaskRun
	defer func() {
		conf.Call.SendTcpDataJson = origSend
		conf.LTask.Lock()
		conf.GConf.TaskRun = origRun
		conf.LTask.Unlock()
	}()

	ackCh := make(chan conf.TaskStatusApplyReport, 4)
	conf.Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, cA string, data any) error {
		if c2 == "TaskStatusApplyReport" {
			if rep, ok := data.(conf.TaskStatusApplyReport); ok {
				ackCh <- rep
			}
		}
		return nil
	}

	const ide = "task-ack-test"
	endExec := BeginTaskExecution(ide)
	defer endExec()

	conf.LTask.Lock()
	conf.GConf.TaskRun = map[string]conf.ScanTaskInfo{}
	conf.GConf.TaskRun[ide] = conf.ScanTaskInfo{Config: conf.NewWebScanTaskConfig{TaskIde: ide, TaskStatus: 2}}
	conf.LTask.Unlock()

	payload, _ := json.Marshal(conf.ModifyTaskStatusScanNode{TaskIde: ide, TaskStatus: 3, RequestId: "req-node-1"})
	ModifyTaskType(nil, conf.TcpDataType{Command4Str: "ctl-uuid", JsonCommandAndData: conf.JsonCommandAndData{Data: payload}})

	select {
	case rep := <-ackCh:
		t.Fatalf("执行尚未退出就回了回执（界面会提前显示已暂停）: %+v", rep)
	case <-time.After(150 * time.Millisecond):
	}

	endExec()

	select {
	case rep := <-ackCh:
		if rep.TaskIde != ide || rep.RequestId != "req-node-1" || rep.TaskStatus != 3 {
			t.Errorf("回执字段不符: %+v", rep)
		}
		if !rep.Applied || rep.Timeout {
			t.Errorf("执行已退出时应 Applied=true/Timeout=false，实际 %+v", rep)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("执行退出后未收到 TaskStatusApplyReport")
	}
}
