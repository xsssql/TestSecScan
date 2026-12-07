package aiAgent

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTaskLimiterSerializesBeyondCapacity(t *testing.T) {
	tl := NewTaskLimiter()
	var running atomic.Int32
	var maxRunning atomic.Int32

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := tl.Acquire("taskA", 2)
			if err != nil {
				t.Errorf("Acquire 失败: %v", err)
				return
			}
			defer release()
			n := running.Add(1)
			for {
				mx := maxRunning.Load()
				if n <= mx || maxRunning.CompareAndSwap(mx, n) {
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
			running.Add(-1)
		}()
	}
	wg.Wait()
	if maxRunning.Load() > 2 {
		t.Fatalf("突破容量上限: %d", maxRunning.Load())
	}
	if maxRunning.Load() < 2 {
		t.Fatalf("未充分利用容量: %d", maxRunning.Load())
	}
}

func TestTaskLimiterIndependentTasks(t *testing.T) {
	tl := NewTaskLimiter()
	var runningA, runningB atomic.Int32

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			r, err := tl.Acquire("taskA", 1)
			if err != nil {
				t.Errorf("taskA Acquire: %v", err)
				return
			}
			defer r()
			runningA.Add(1)
			time.Sleep(20 * time.Millisecond)
			runningA.Add(-1)
		}()
		go func() {
			defer wg.Done()
			r, err := tl.Acquire("taskB", 1)
			if err != nil {
				t.Errorf("taskB Acquire: %v", err)
				return
			}
			defer r()
			runningB.Add(1)
			time.Sleep(20 * time.Millisecond)
			runningB.Add(-1)
		}()
	}
	wg.Wait()
	// taskA 容量 1 串行执行；taskB 容量 1 也串行；但跨任务互不阻塞
	if runningA.Load() > 1 {
		t.Fatalf("taskA 串行执行被破坏: max running = %d", runningA.Load())
	}
	if runningB.Load() > 1 {
		t.Fatalf("taskB 串行执行被破坏: max running = %d", runningB.Load())
	}
}

func TestTaskLimiterAcquireTimeout(t *testing.T) {
	tl := NewTaskLimiter()
	r1, err := tl.Acquire("taskX", 1)
	if err != nil {
		t.Fatalf("首次 Acquire 失败: %v", err)
	}
	defer r1()
	// 容量已满，再次 Acquire 同一任务必须能在合理时间内超时
	done := make(chan error, 1)
	go func() {
		_, err := tl.AcquireTimeout("taskX", 1, 100*time.Millisecond)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("应返回超时错误")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("AcquireTimeout 未在超时时间内返回")
	}
}

func TestTaskLimiterCapacityExpand(t *testing.T) {
	tl := NewTaskLimiter()
	// 首次注册容量 2
	r1, _ := tl.Acquire("taskY", 2)
	defer r1()
	// 扩容到 5
	if tl.Cap("taskY") != 2 {
		t.Fatalf("初始容量应=2，实际: %d", tl.Cap("taskY"))
	}
	r2, _ := tl.Acquire("taskY", 5)
	defer r2()
	if tl.Cap("taskY") != 5 {
		t.Fatalf("扩容后期望=5，实际: %d", tl.Cap("taskY"))
	}
	// 此时应该还能再获取 3 个槽位（5 - 2 已占）—— 用 channel 持有 release 让槽位不释放
	releases := make(chan func(), 5)
	for i := 0; i < 3; i++ {
		r, err := tl.Acquire("taskY", 5)
		if err != nil {
			t.Errorf("扩容后 Acquire 失败: %v", err)
		}
		releases <- r
	}
	if tl.InUse("taskY") != 5 {
		t.Fatalf("期望 5 个 inUse，实际: %d", tl.InUse("taskY"))
	}
	close(releases)
	for r := range releases {
		r()
	}
}

func TestTaskLimiterStats(t *testing.T) {
	tl := NewTaskLimiter()
	r1, _ := tl.Acquire("taskA", 3)
	r2, _ := tl.Acquire("taskB", 3)
	defer r1()
	defer r2()
	stats := tl.Stats()
	if stats["taskA"] != 1 || stats["taskB"] != 1 {
		t.Fatalf("Stats 错误: %+v", stats)
	}
}

func TestTaskLimiterDefaultThreads(t *testing.T) {
	tl := NewTaskLimiter()
	r, err := tl.Acquire("taskDef", 0) // 0 视为缺省 2
	if err != nil {
		t.Fatalf("Acquire(0) 失败: %v", err)
	}
	defer r()
	if tl.Cap("taskDef") != 2 {
		t.Fatalf("缺省容量应=2，实际: %d", tl.Cap("taskDef"))
	}
}
