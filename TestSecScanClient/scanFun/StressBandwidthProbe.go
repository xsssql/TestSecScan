package scanFun

// ============================================================================
// StressBandwidthProbe.go —— 压测起压前的节点带宽探测·节点侧（2026-11-01 用户需求）
// ============================================================================
// 控制器在压测任务下发前对本节点做一次 链路容量 探测（协议见 confType/StressType.go）：
//   上行（节点→控制器）：收到 stressBwProbeStart 后，把随机块连发 stressBwUpData
//     帧 Ms 毫秒，再发 stressBwUpEnd —— 控制器按收到的解码字节数/到达间隔测上行；
//   下行（控制器→节点）：控制器连发 stressBwDownData Ms 毫秒后发 stressBwDownEnd，
//     本节点计数测速，经 stressBwProbeResult 回报。
//
// 设计要点：
//   · 单飞：同一时刻只允许一个探测会话（原子 CAS），重复 stressBwProbeStart 立即回 busy；
//   · 发送走 SendTcpDataJson → 控制流通道（与压测回传同路径，测得即"回传通道可达吞吐"），
//     SendTcpDataUUID 对满缓冲 socket 是阻塞写 —— 天然按线速匀速发出，无需自行限速；
//   · 随机块来自控制器（crypto/rand），zlib 无法压缩，两端按 base64 解码字节数计数 ≈ 线速；
//   · 探测与压测任务无关（起压前进行），不进 stressTaskRegistry，结束即释放。

import (
	"encoding/json"
	"net"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// bwProbeSession 一次探测的下行相位收数状态（上行相位由发流协程自计时）。
type bwProbeSession struct {
	taskIde string

	mu        sync.Mutex
	downBytes int64
	downFirst time.Time
	downLast  time.Time

	downEnd chan struct{}
	endOnce sync.Once
}

// bwProbeActive 单飞标志（0 空闲 / 1 探测中）。
var bwProbeActive int32

// bwProbeMu / bwProbeCur 当前会话（按 taskIde 匹配帧，防串扰）。
var (
	bwProbeMu  sync.Mutex
	bwProbeCur *bwProbeSession
)

func bwProbeSet(s *bwProbeSession) {
	bwProbeMu.Lock()
	bwProbeCur = s
	bwProbeMu.Unlock()
}

func bwProbeGet(taskIde string) *bwProbeSession {
	bwProbeMu.Lock()
	defer bwProbeMu.Unlock()
	if bwProbeCur != nil && bwProbeCur.taskIde == taskIde {
		return bwProbeCur
	}
	return nil
}

func bwProbeClear(taskIde string) {
	bwProbeMu.Lock()
	if bwProbeCur != nil && bwProbeCur.taskIde == taskIde {
		bwProbeCur = nil
	}
	bwProbeMu.Unlock()
}

// stressBwProbeStart 控制器 → 节点：开始带宽探测（上行发流 + 配合下行计数）。
func stressBwProbeStart(conn net.Conn, tcpData conf.TcpDataType) {
	if err := conf.IsJSONBytesAntiDoS(tcpData.JsonCommandAndData.Data, 2, 12, tcpData.Command4Str); err != nil {
		return
	}
	var start conf.StressBwProbeStart
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &start); err != nil ||
		start.TaskIde == "" || start.Ms <= 0 || len(start.Block) == 0 {
		//压测带宽探测参数解析失败: %v
		conf.LogError(conf.LogOption{LangKey: "scan.StressBw-05"}, "", err)
		return
	}
	if !atomic.CompareAndSwapInt32(&bwProbeActive, 0, 1) {
		//上一轮带宽探测尚未结束，拒绝新探测（任务 %s）
		conf.LogWarn(conf.LogOption{LangKey: "scan.StressBw-02"}, "", start.TaskIde)
		_ = conf.Call.SendTcpDataJson(nil, "scan", "stressBwProbeResult", "", "", start.TaskIde,
			conf.StressBwProbeResult{TaskIde: start.TaskIde, Err: "busy"})
		return
	}
	//带宽探测开始（任务 %s，%dms × 上下行）
	conf.LogInfo(conf.LogOption{LangKey: "scan.StressBw-01"}, "", start.TaskIde, start.Ms)

	sess := &bwProbeSession{taskIde: start.TaskIde, downEnd: make(chan struct{})}
	bwProbeSet(sess)
	go runBwProbe(start, sess)
}

// runBwProbe 探测主体：上行发流 → 等下行计数收尾 → 回报结果 → 释放单飞。
func runBwProbe(start conf.StressBwProbeStart, sess *bwProbeSession) {
	res := conf.StressBwProbeResult{TaskIde: start.TaskIde}
	defer func() {
		if r := recover(); r != nil {
			//带宽探测 panic（任务 %s）：%v
			conf.LogError(conf.LogOption{LangKey: "scan.StressBw-06"}, "", start.TaskIde, r)
			res.Err = "panic"
		}
		_ = conf.Call.SendTcpDataJson(nil, "scan", "stressBwProbeResult", "", "", start.TaskIde, res)
		bwProbeClear(start.TaskIde)
		atomic.StoreInt32(&bwProbeActive, 0)
		//带宽探测完成（任务 %s）：上行 %d 字节，下行 %d 字节，错误 %s
		conf.LogInfo(conf.LogOption{LangKey: "scan.StressBw-03"}, "", start.TaskIde, len(start.Block), res.Bytes, res.Err)
	}()

	// ── 上行相位：Ms 毫秒内把随机块帧尽力发出去（阻塞写天然匀速） ──
	frame := conf.StressBwDataFrame{TaskIde: start.TaskIde, Data: start.Block}
	deadline := time.Now().Add(time.Duration(start.Ms) * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := conf.Call.SendTcpDataJson(nil, "scan", "stressBwUpData", "", "", start.TaskIde, frame); err != nil {
			//带宽探测上行发送失败（任务 %s）: %v
			conf.LogError(conf.LogOption{LangKey: "scan.StressBw-04"}, "", start.TaskIde, err)
			res.Err = "up_send_failed"
			return
		}
	}
	_ = conf.Call.SendTcpDataJson(nil, "scan", "stressBwUpEnd", "", "", start.TaskIde,
		conf.StressBwProbeMark{TaskIde: start.TaskIde})

	// ── 下行相位：等控制器发流结束（stressBwDownEnd），取计数结果 ──
	select {
	case <-sess.downEnd:
	case <-time.After(time.Duration(start.Ms*2)*time.Millisecond + 14*time.Second):
		res.Err = "down_wait_timeout"
		return
	}
	sess.mu.Lock()
	res.Bytes = sess.downBytes
	res.ElapsedMs = sess.downLast.Sub(sess.downFirst).Milliseconds()
	sess.mu.Unlock()
}

// stressBwDownData 控制器 → 节点：下行探测数据帧（计数）。
func stressBwDownData(conn net.Conn, tcpData conf.TcpDataType) {
	if err := conf.IsJSONBytesAntiDoS(tcpData.JsonCommandAndData.Data, 2, 12, tcpData.Command4Str); err != nil {
		return
	}
	var frame conf.StressBwDataFrame
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &frame); err != nil || frame.TaskIde == "" {
		return
	}
	sess := bwProbeGet(frame.TaskIde)
	if sess == nil {
		return
	}
	now := time.Now()
	sess.mu.Lock()
	sess.downBytes += int64(len(frame.Data))
	if sess.downFirst.IsZero() {
		sess.downFirst = now
	}
	sess.downLast = now
	sess.mu.Unlock()
}

// stressBwDownEnd 控制器 → 节点：下行相位结束标记。
func stressBwDownEnd(conn net.Conn, tcpData conf.TcpDataType) {
	if err := conf.IsJSONBytesAntiDoS(tcpData.JsonCommandAndData.Data, 2, 12, tcpData.Command4Str); err != nil {
		return
	}
	var mark conf.StressBwProbeMark
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &mark); err != nil || mark.TaskIde == "" {
		return
	}
	sess := bwProbeGet(mark.TaskIde)
	if sess == nil {
		return
	}
	sess.endOnce.Do(func() { close(sess.downEnd) })
}
