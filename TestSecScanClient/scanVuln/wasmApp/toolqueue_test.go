package wasmApp

import (
	"sync/atomic"
	"testing"
	"time"
)

// TestToolSchedulerConcurrency 验证并发上限：maxConcurrent=1 时 3 个任务串行执行，
// 同时活跃数不超过 1，且全部成功。
func TestToolSchedulerConcurrency(t *testing.T) {
	s := NewToolScheduler(1)
	var active, maxActive int32
	var done int32
	start := time.Now()
	for i := 0; i < 3; i++ {
		go func() {
			res := s.run(func() ExecResult {
				cur := atomic.AddInt32(&active, 1)
				for {
					old := atomic.LoadInt32(&maxActive)
					if cur <= old || atomic.CompareAndSwapInt32(&maxActive, old, cur) {
						break
					}
				}
				time.Sleep(150 * time.Millisecond)
				atomic.AddInt32(&active, -1)
				return ExecResult{ExitCode: 0}
			})
			if res.Error != "" {
				t.Errorf("任务不应失败: %s", res.Error)
			}
			atomic.AddInt32(&done, 1)
		}()
	}
	for atomic.LoadInt32(&done) != 3 {
		time.Sleep(10 * time.Millisecond)
	}
	if atomic.LoadInt32(&maxActive) > 1 {
		t.Errorf("并发上限 1 被突破: maxActive=%d", maxActive)
	}
	if elapsed := time.Since(start); elapsed < 400*time.Millisecond {
		t.Errorf("并发 1 时应串行执行（至少 ~450ms）, 实际 %v", elapsed)
	}
}

// TestToolSchedulerQueueFull 验证队列上限：任务被占满时新任务直接拒绝（不阻塞）。
func TestToolSchedulerQueueFull(t *testing.T) {
	s := &ToolScheduler{
		sem:       make(chan struct{}, 1),
		queueWait: 50 * time.Millisecond,
		maxQueued: 1,
	}
	block := make(chan struct{})
	go func() {
		_ = s.run(func() ExecResult {
			<-block // 占住唯一并发槽
			return ExecResult{}
		})
	}()
	time.Sleep(20 * time.Millisecond)
	// 第一个排队者占满队列
	queued := make(chan ExecResult, 1)
	go func() {
		queued <- s.run(func() ExecResult { return ExecResult{ExitCode: 1} })
	}()
	time.Sleep(20 * time.Millisecond)
	// 第三个直接拒绝
	res := s.run(func() ExecResult { return ExecResult{ExitCode: 2} })
	if res.Error == "" {
		t.Error("队列满时应拒绝执行")
	}
	close(block)
	_ = <-queued
}

// TestToolSchedulerQueueTimeout 验证排队超时：并发槽被占且排队超时 → 返回队列繁忙错误。
func TestToolSchedulerQueueTimeout(t *testing.T) {
	s := &ToolScheduler{
		sem:       make(chan struct{}, 1),
		queueWait: 100 * time.Millisecond,
		maxQueued: 10,
	}
	block := make(chan struct{})
	done := make(chan struct{})
	go func() {
		_ = s.run(func() ExecResult { <-block; return ExecResult{} })
		close(done)
	}()
	time.Sleep(20 * time.Millisecond)
	res := s.run(func() ExecResult { return ExecResult{ExitCode: 1} })
	if res.Error == "" {
		t.Error("排队超时应返回错误")
	}
	close(block)
	<-done
}
