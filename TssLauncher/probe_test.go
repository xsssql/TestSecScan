package main

import "testing"

// TestCollectProbeDeadProcess：进程被外部强杀后，如果 cmd.Wait() 没触发（状态仍是 running），
// collect() 应通过存活探活把状态修正为 exited。这里构造一个 running 但 pid 已失效的 Proc。
func TestCollectProbeDeadProcess(t *testing.T) {
	pm := &ProcManager{procs: map[string]*Proc{"x": {status: "running", pid: 999999999}},
		hubs: map[string]*LogHub{"x": NewLogHub()}}
	// 999999999 这个 pid 不可能存在
	dead := !isProcessAlive(999999999)
	if !dead {
		t.Skip("当前系统存在 pid=999999999 的进程，跳过探活分支验证")
	}
	st := pm.collect()
	if s, ok := st["x"]; !ok || s.Status != "exited" {
		t.Fatalf("collect should mark externally-killed process as exited, got %+v", st["x"])
	}
	if p := pm.procs["x"]; p.status != "exited" {
		t.Fatalf("proc status should be updated to exited, got %q", p.status)
	}
	if len(pm.hubs["x"].Backlog()) == 0 {
		t.Fatal("collect should push a log line when it detects external kill")
	}
}

// TestCollectAliveProcess：活着且状态为 running 的进程不应被误改。
func TestCollectAliveProcess(t *testing.T) {
	// 用当前进程自己的 pid（必然存活）构造
	pm := &ProcManager{procs: map[string]*Proc{"x": {status: "running", pid: selfPID()}},
		hubs: map[string]*LogHub{"x": NewLogHub()}}
	st := pm.collect()
	if s := st["x"]; s.Status != "running" {
		t.Fatalf("alive running process should stay running, got %q", s.Status)
	}
}
