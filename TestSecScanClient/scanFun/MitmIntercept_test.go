package scanFun

// MitmIntercept_test.go —— MITM 拦截状态机单测（2026-09-29）
// 背景事故：停止拦截时只放行了挂起包、未删除状态，cfg.Enable 残留 true，
// 节点继续拦截新包挂起而 GUI 已清空队列，包等 5 分钟超时才放行（浏览器 502、过一会又正常）。
// 本文件钉死：反复启停（暴力测试）后状态必须彻底干净、挂起包必须被原样放行。

import (
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

func TestMitmInterceptStartStopLoop(t *testing.T) {
	const taskIde = "task-loop-test"
	// 反复启停 20 次：每次停止后状态必须被删除（下次拦截重建）
	for i := 0; i < 20; i++ {
		SetMitmInterceptConfig(conf.MitmInterceptConfig{
			TaskIde: taskIde, Enable: true, CaptureRequest: true, CaptureResponse: true,
		})
		if st := getMitmInterceptState(taskIde); st == nil {
			t.Fatalf("第 %d 次启动拦截后状态缺失", i)
		}
		if st := getMitmInterceptState(taskIde); st != nil && !st.interceptCaptureOn(conf.MitmInterceptDirRequest) {
			t.Fatalf("第 %d 次启动拦截后捕获请求未开启", i)
		}

		SetMitmInterceptConfig(conf.MitmInterceptConfig{TaskIde: taskIde, Enable: false})
		if st := getMitmInterceptState(taskIde); st != nil {
			t.Fatalf("第 %d 次停止拦截后状态残留（会导致继续拦截新包）", i)
		}
	}
}

func TestMitmInterceptStopReleasesPending(t *testing.T) {
	const taskIde = "task-release-test"
	SetMitmInterceptConfig(conf.MitmInterceptConfig{
		TaskIde: taskIde, Enable: true, CaptureRequest: true, CaptureResponse: true,
	})
	st := getMitmInterceptState(taskIde)
	if st == nil {
		t.Fatal("启动拦截后状态缺失")
	}

	// 模拟两个方向的挂起项（不经网络：直接登记）
	itemReq := &mitmInterceptItem{actionCh: make(chan conf.MitmInterceptAction, 1)}
	itemResp := &mitmInterceptItem{actionCh: make(chan conf.MitmInterceptAction, 1)}
	if !st.registerItem(itemReq, interceptPendingKey("flow-a", conf.MitmInterceptDirRequest)) {
		t.Fatal("登记请求挂起项失败")
	}
	if !st.registerItem(itemResp, interceptPendingKey("flow-a", conf.MitmInterceptDirResponse)) {
		t.Fatal("登记响应挂起项失败")
	}

	// 停止拦截：挂起项必须被原样放行（forward、不带修改），状态必须删除
	SetMitmInterceptConfig(conf.MitmInterceptConfig{TaskIde: taskIde, Enable: false})

	for name, item := range map[string]*mitmInterceptItem{"request": itemReq, "response": itemResp} {
		select {
		case act := <-item.actionCh:
			if act.Action != conf.MitmInterceptActForward {
				t.Fatalf("%s 方向挂起包被以 %s 动作放行，应为原样放行", name, act.Action)
			}
			if len(act.RawRequest) != 0 || len(act.RawResponse) != 0 {
				t.Fatalf("%s 方向放行携带了修改内容", name)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s 方向挂起包未被放行（停止拦截后浏览器会挂死）", name)
		}
	}
	if st2 := getMitmInterceptState(taskIde); st2 != nil {
		t.Fatal("停止拦截后状态残留")
	}

	// 放行后新到达的包不再被拦截（interceptCaptureOn 对 nil state 安全返回 false）
	if getMitmInterceptState(taskIde) != nil {
		t.Fatal("unreachable")
	}
}

func TestMitmInterceptResolveItem(t *testing.T) {
	const taskIde = "task-resolve-test"
	SetMitmInterceptConfig(conf.MitmInterceptConfig{
		TaskIde: taskIde, Enable: true, CaptureRequest: true,
	})
	st := getMitmInterceptState(taskIde)
	if st == nil {
		t.Fatal("启动拦截后状态缺失")
	}

	item := &mitmInterceptItem{actionCh: make(chan conf.MitmInterceptAction, 1)}
	if !st.registerItem(item, interceptPendingKey("flow-b", conf.MitmInterceptDirRequest)) {
		t.Fatal("登记挂起项失败")
	}
	// 重复登记同 key 应被拒绝（防重推）
	dup := &mitmInterceptItem{actionCh: make(chan conf.MitmInterceptAction, 1)}
	if st.registerItem(dup, interceptPendingKey("flow-b", conf.MitmInterceptDirRequest)) {
		t.Fatal("同 key 重复登记未被拒绝")
	}

	// 正常放行（带修改）
	if !st.resolveItem(conf.MitmInterceptAction{
		FlowId: "flow-b", Direction: conf.MitmInterceptDirRequest,
		Action: conf.MitmInterceptActForward, RawRequest: []byte("GET / HTTP/1.1\r\n\r\n"),
	}) {
		t.Fatal("resolveItem 未找到挂起项")
	}
	select {
	case act := <-item.actionCh:
		if string(act.RawRequest) != "GET / HTTP/1.1\r\n\r\n" {
			t.Fatal("放行动作携带的修改报文不符")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("放行信号未投递")
	}

	// 再次放行同 FlowId：应返回 false（已出队）
	if st.resolveItem(conf.MitmInterceptAction{FlowId: "flow-b", Direction: conf.MitmInterceptDirRequest, Action: conf.MitmInterceptActForward}) {
		t.Fatal("已出队的挂起项被二次放行")
	}

	// 清理
	SetMitmInterceptConfig(conf.MitmInterceptConfig{TaskIde: taskIde, Enable: false})
}
