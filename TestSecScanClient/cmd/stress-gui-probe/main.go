// stress-gui-probe —— 压测功能在线联调用的无头 GUI 客户端（2026-10-31）。
//
// 作用：不启动 Electron，直接用与 GUI 相同的 v2 通道（tcpsec 注册 + mTLS + 帧协议）
// 走一遍「GetDefConfig 注册 → StressTaskStart → 收 StressTaskPush → StressTaskList /
// GetStressReport」全链路，并对账本地目标服务的请求数。
//
// 用法：
//
//	go run ./cmd/stress-gui-probe -token <注册令牌> -target http://127.0.0.1:18123/ -total 200
//
// 注册令牌来自 GuiConfig/config.yaml 的 config.TcpSec.EnrollToken（开放注册窗口期内有效）。
// 身份为**新注册的 GUI-xxxx**，不影响正在运行的 GUI。
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TestSecTcpSec/tcpsec"
)

const sep = "<!|!>"

type frame struct {
	uuid, cmd1, cmd2, cmd3, cmd4, source, body string
}

type client struct {
	conn    net.Conn
	uuid    string
	mu      sync.Mutex
	waiters map[string]chan string // cmd2 → 首个 body
	pushes  chan string            // StressTaskPush 原始 body
	closed  chan struct{}
}

func writeFrame(c *client, cmd1, cmd2, body string) error {
	// 与 GUI 的 TcpClient.send 同口径：cmd4 = 自身身份（第 0 段同值）。
	// v2 传输 = 长度前缀帧（tcpsec.EncodeFrame）包住「<!|!> 分隔的 7 段（带尾分隔符）」。
	inner := strings.Join([]string{c.uuid, cmd1, cmd2, "", c.uuid, "0", body}, sep) + sep
	enc, err := tcpsec.EncodeFrame([]byte(inner))
	if err != nil {
		return err
	}
	_, err = c.conn.Write(enc)
	return err
}

func readLoop(c *client) {
	for {
		payload, err := tcpsec.ReadFrame(c.conn)
		if err != nil {
			close(c.closed)
			return
		}
		parts := strings.Split(string(payload), sep)
		if len(parts) < 7 {
			continue
		}
		body := parts[6]
		// 控制器 SendTcpDataJson 的 body 是 {CommandA,Data} 包裹 —— 剥壳后再分发
		//（与 CLAUDE.md 3.905 修的 GUI 侧 decodePayload 同一口径）
		var env struct {
			CommandA string          `json:"CommandA"`
			Data     json.RawMessage `json:"Data"`
		}
		if json.Unmarshal([]byte(body), &env) == nil && env.CommandA != "" && len(env.Data) > 0 {
			body = string(env.Data)
		}
		f := frame{uuid: parts[0], cmd1: parts[1], cmd2: parts[2], cmd3: parts[3], cmd4: parts[4], source: parts[5], body: body}
		c.dispatch(f)
	}
}

func (c *client) dispatch(f frame) {
	c.mu.Lock()
	ch, ok := c.waiters[f.cmd2]
	if ok {
		delete(c.waiters, f.cmd2)
	}
	c.mu.Unlock()
	if ok {
		ch <- f.body
		close(ch)
		return
	}
	if f.cmd2 == "StressTaskPush" {
		select {
		case c.pushes <- f.body:
		default:
		}
	}
}

// wait 订阅一次指定回包；须在发请求**之前**调用。
func (c *client) wait(cmd2 string) <-chan string {
	ch := make(chan string, 1)
	c.mu.Lock()
	c.waiters[cmd2] = ch
	c.mu.Unlock()
	return ch
}

func main() {
	token := flag.String("token", "", "注册令牌（GuiConfig/config.yaml 的 TcpSec.EnrollToken）")
	addr := flag.String("addr", "127.0.0.1:8812", "控制器 v2 地址")
	target := flag.String("target", "http://127.0.0.1:18123/", "压测目标")
	total := flag.Int("total", 200, "总请求数")
	vus := flag.Int("vus", 20, "并发 VU")
	nodeUUID := flag.String("node", "scan-eddf605d", "执行节点")
	varName := flag.String("var", "", "载荷变量名（模板里写 §名§；非空则下发 Vars 轮转）")
	varCount := flag.Int("varcount", 100, "载荷值个数（1..N）")
	probe := flag.Bool("probe", false, "勾选「探测带宽」（ProbeBandwidth）")
	payloadMode := flag.String("payloadmode", "cycle", "载荷分配 cycle/even")
	startWaitSec := flag.Int("startwait", 30, "StressTaskStart 等待秒数（探测带宽时建议 ≥60）")
	flag.Parse()
	if *token == "" {
		fmt.Println("FAIL: 缺 -token")
		os.Exit(2)
	}

	// 0. 目标计数清零
	http.Get(strings.TrimRight(*target, "/") + "/reset")

	// 1. 注册新 GUI 身份（不复用现有证书 —— 不影响正在运行的 GUI）
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	uuid := "GUI-" + hex.EncodeToString(suffix)
	certDir, _ := os.MkdirTemp("", "stressgui-certs")
	cli, err := tcpsec.NewClient(tcpsec.ClientConfig{
		ControllerAddr: *addr,
		Role:           tcpsec.RoleGUI,
		UUID:           uuid,
		EnrollToken:    *token,
		CertDir:        certDir,
	})
	must(err, "NewClient")
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	must(cli.EnsureCertificate(ctx), "EnsureCertificate（注册新身份）")
	fmt.Printf("[1] 新 GUI 身份注册成功: %s\n", uuid)

	// 2. mTLS 连接
	conn, err := cli.Connect(ctx)
	must(err, "Connect")
	c := &client{conn: conn, uuid: uuid, waiters: map[string]chan string{}, pushes: make(chan string, 4096), closed: make(chan struct{})}
	go readLoop(c)
	fmt.Println("[2] mTLS 连接建立")

	// 3. GetDefConfig：进控制器路由表（body = tcpReg 形态：顶层 GuiNodeInfo，与 GUI 的
	//    getNodeInfo() 一致 —— 控制器从帧体顶层取 GuiNodeInfo，不走 {CommandA,Data} 包裹）
	regBody, _ := json.Marshal(map[string]any{
		"Version": "1.0.0",
		"GuiNodeInfo": map[string]any{
			"NodeUUID": uuid, "NodeMem": "-", "NodeCPU": "0", "CpusAge": "-",
			"Hostname": "stress-probe", "NodeStatus": "online", "NodeName": "",
		},
	})
	w := c.wait("GetSetConfig")
	must(writeFrame(c, "MainGui", "GetDefConfig", string(regBody)), "写 GetDefConfig")
	select {
	case <-w:
		fmt.Println("[3] GetDefConfig 完成：已进入控制器路由表")
	case <-time.After(15 * time.Second):
		fmt.Println("FAIL: GetDefConfig 无回包（15s）")
		os.Exit(1)
	}

	// 4. 发起压测（总请求数模式；-var 非空时模板带 §名§ 并下发 Vars 轮转 —— 3.908 载荷变量）
	targetURL := *target
	var vars []map[string]any
	if *varName != "" {
		sepQ := "?"
		if strings.Contains(targetURL, "?") {
			sepQ = "&"
		}
		targetURL += sepQ + *varName + "=§" + *varName + "§"
		pls := make([]string, 0, *varCount)
		for i := 1; i <= *varCount; i++ {
			pls = append(pls, strconv.Itoa(i))
		}
		vars = append(vars, map[string]any{"Name": *varName, "Payloads": pls})
	}
	conf := map[string]any{
		"Enabled": true, "Targets": []string{targetURL}, "Method": "GET",
		"LoadMode": "total", "VUs": *vus, "TotalRequests": *total, "DurationSec": 60,
		"RampUpSec": 0, "TimeoutMs": 5000, "Stages": []any{},
		"SuccessStatusCodes": "200", "SuccessKeyword": "",
		"SuccessRules": []map[string]any{{"Text": "200", "Target": "status"}},
		"NodeMode":     "manual", "NodeUUIDs": []string{*nodeUUID}, "MaxNodes": 1,
		"ShardMode": "auto", "SampleIntervalMs": 1000, "GoalTolerancePct": 10,
		"IntervalMode": false, "MaxErrorRate": 0,
		"ProbeBandwidth": *probe, "PayloadMode": *payloadMode,
	}
	if len(vars) > 0 {
		conf["Vars"] = vars
	}
	startBody, _ := json.Marshal(map[string]any{
		"CommandA": "StressTaskStart",
		"Data":     map[string]any{"TaskName": fmt.Sprintf("联调-压测-headless-%d", time.Now().Unix()), "Conf": conf},
	})
	wOK := c.wait("StressTaskStartOK")
	wErr := c.wait("StressTaskStartErr")
	must(writeFrame(c, "MainGui", "StressTaskStart", string(startBody)), "写 StressTaskStart")
	var taskIde string
	select {
	case b := <-wOK:
		var ok struct {
			TaskIde string `json:"TaskIde"`
		}
		_ = json.Unmarshal([]byte(b), &ok)
		taskIde = ok.TaskIde
		fmt.Printf("[4] 压测任务受理成功: %s\n", taskIde)
	case b := <-wErr:
		fmt.Printf("FAIL: StressTaskStartErr: %s\n", b)
		os.Exit(1)
	case <-time.After(time.Duration(*startWaitSec) * time.Second):
		fmt.Printf("FAIL: StressTaskStart 无回包（%ds）\n", *startWaitSec)
		os.Exit(1)
	}

	// 5. 收实时推送直到结束帧
	pushCount, lastPush := 0, ""
	pushDone := false
	deadline := time.After(120 * time.Second)
	for !pushDone {
		select {
		case b := <-c.pushes:
			pushCount++
			var p struct {
				TaskIde     string  `json:"TaskIde"`
				Status      int     `json:"Status"`
				Finished    bool    `json:"Finished"`
				Stopped     bool    `json:"Stopped"`
				Sent        int64   `json:"Sent"`
				Success     int64   `json:"Success"`
				Failed      int64   `json:"Failed"`
				AchievedRPS float64 `json:"AchievedRPS"`
			}
			if json.Unmarshal([]byte(b), &p) == nil && p.TaskIde == taskIde {
				lastPush = b
				if p.Sent > 0 || p.Finished {
					fmt.Printf("[5] 推送#%d status=%d sent=%d success=%d failed=%d rps=%.1f\n",
						pushCount, p.Status, p.Sent, p.Success, p.Failed, p.AchievedRPS)
				}
				if p.Finished {
					pushDone = true
				}
			}
		case <-deadline:
			fmt.Println("FAIL: 120s 内未收到结束推送")
			os.Exit(1)
		}
	}

	// 6. 拉列表 + 报告
	wList := c.wait("StressTaskList")
	listBody, _ := json.Marshal(map[string]any{"CommandA": "StressTaskList", "Data": map[string]any{"Keyword": "", "Status": -1, "Page": 1, "PageSize": 10}})
	must(writeFrame(c, "MainGui", "StressTaskList", string(listBody)), "写 StressTaskList")
	select {
	case b := <-wList:
		var l struct {
			List []struct {
				TaskIde string `json:"TaskIde"`
				Status  int    `json:"Status"`
				GoalMet int    `json:"GoalMet"`
			} `json:"List"`
			Total int `json:"Total"`
		}
		_ = json.Unmarshal([]byte(b), &l)
		fmt.Printf("[6] 任务列表: Total=%d", l.Total)
		for _, it := range l.List {
			fmt.Printf(" {ide=%s status=%d goal=%d}", it.TaskIde, it.Status, it.GoalMet)
		}
		fmt.Println()
	case <-time.After(15 * time.Second):
		fmt.Println("FAIL: StressTaskList 无回包")
		os.Exit(1)
	}

	wRep := c.wait("StressReportData")
	repBody, _ := json.Marshal(map[string]any{"CommandA": "GetStressReport", "Data": map[string]any{"TaskIde": taskIde, "StepMs": 0, "IncludeSeries": true, "IncludeErrors": true}})
	must(writeFrame(c, "MainGui", "GetStressReport", string(repBody)), "写 GetStressReport")
	select {
	case b := <-wRep:
		var r struct {
			Summary struct {
				Status     int     `json:"Status"`
				GoalMet    int     `json:"GoalMet"`
				Total      int64   `json:"TotalRequests"`
				Success    int64   `json:"Success"`
				Failed     int64   `json:"Failed"`
				ErrorRate  float64 `json:"ErrorRate"`
				AvgRPS     float64 `json:"AvgRPS"`
				DurationMs int64   `json:"DurationMs"`
			} `json:"Summary"`
			Goal struct {
				Met   bool `json:"Met"`
				Items []struct {
					Name   string  `json:"Name"`
					Target float64 `json:"Target"`
					Actual float64 `json:"Actual"`
				} `json:"Items"`
			} `json:"Goal"`
			Conditions struct {
				SuccessRules []map[string]any `json:"SuccessRules"`
			} `json:"Conditions"`
			Series []any `json:"Series"`
		}
		if json.Unmarshal([]byte(b), &r) != nil {
			fmt.Println("FAIL: 报告解析失败")
			os.Exit(1)
		}
		fmt.Printf("[7] 报告: status=%d goalMet=%d(met=%v) total=%d success=%d failed=%d errorRate=%.1f%% avgRPS=%.1f duration=%dms series=%d条 successRules=%v\n",
			r.Summary.Status, r.Summary.GoalMet, r.Goal.Met, r.Summary.Total, r.Summary.Success, r.Summary.Failed,
			r.Summary.ErrorRate, r.Summary.AvgRPS, r.Summary.DurationMs, len(r.Series), r.Conditions.SuccessRules)
		for _, it := range r.Goal.Items {
			fmt.Printf("    达标项 %s: 目标=%.0f 实际=%.2f\n", it.Name, it.Target, it.Actual)
		}
	case <-time.After(20 * time.Second):
		fmt.Println("FAIL: GetStressReport 无回包（20s）")
		os.Exit(1)
	}

	// 8. 与目标服务对账（含 §变量§ 轮转分布）
	resp, err := http.Get(strings.TrimRight(*target, "/") + "/count")
	must(err, "目标计数查询")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("[8] 目标服务计数: %s\n", string(body))
	if *varName != "" {
		base := strings.SplitN(*target, "?", 2)[0]
		resp2, err := http.Get(base + "/ids")
		must(err, "id 分布查询")
		b2, _ := io.ReadAll(resp2.Body)
		resp2.Body.Close()
		fmt.Printf("[8] 载荷轮转分布: %s\n", string(b2))
	}
	if pushCount == 0 {
		fmt.Println("FAIL: 未收到任何实时推送")
		os.Exit(1)
	}
	_ = lastPush
	fmt.Println("PASS: 压测全链路联调通过（受理→执行→实时推送→列表→报告）")
}

func must(err error, what string) {
	if err != nil {
		fmt.Printf("FAIL: %s: %v\n", what, err)
		os.Exit(1)
	}
}
