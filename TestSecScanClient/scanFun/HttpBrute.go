package scanFun

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// HttpBrute.go —— 爆破列表的**节点侧执行引擎**（2026-10-05 新增）
//
// 为什么放在扫描节点跑：GUI 侧并发受渲染进程与单条 TCP 链路限制，大规模爆破（几十万~上千万请求）
// 必须由节点用协程池跑；GUI 只做结果展示与配置。
//
// 指令（二级，外层走 MainGui → 控制器 relayData 白名单转发，与 httpReplay 同一条链路）：
//   GUI → 节点：httpBrute        开始（载荷由 GUI 生成/处理完，这里只做组合展开与发送）
//   GUI → 节点：httpBrute-stop   停止（按 ID）
//   GUI → 节点：httpBrute-dryrun 链式试跑（3.506：样例值串行跑一遍步骤链，逐步回传请求/响应/提取）
//   节点 → GUI：httpBrute-push   分批结果（含结束帧 Finished=true）
//   节点 → GUI：httpBrute-err    启动参数非法（模板无 Host / 载荷为空 / 组合超上限等）
//   节点 → GUI：httpBrute-dryrun-result  试跑整体回包（3.506）
//
// 结果包压缩：见 HttpBruteDiff.go（基线 + 行级补丁；整包按内容哈希去重）。
//
// 并发模型：
//   · N 个 worker 协程从原子游标取组合序号（天然负载均衡）；
//   · 结果进 channel，由 flush 协程按「32 条或 200ms」成批推送，避免小帧刷屏；
//   · 停止 = 置原子标志，worker 尽快收尾；已发出的在途请求自然返回后被丢弃。

// bruteTaskRegistry 在跑的爆破任务（按 ID 索引，支持停止指令）
var bruteTaskRegistry = struct {
	sync.Mutex
	m map[string]*bruteTask
}{m: make(map[string]*bruteTask)}

// bruteBatchMaxItems 单帧最多携带的结果条数
const bruteBatchMaxItems = 32

// bruteBatchFlushMs 无新结果时的最长攒批时间
const bruteBatchFlushMs = 200

// bruteMaxBases 节点侧基线包上限（条 / 字符），防止「每种响应都登记基线」把内存吃满
const (
	bruteMaxBases     = 32
	bruteMaxBaseChars = 8 << 20
)

// httpBrute 开始爆破（TCP 分发入口）
func httpBrute(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.HttpBruteData
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		errReq := req
		errReq.Status = "error"
		errReq.ResponseBody = []byte(err.Error())
		errReq.IdeTraffic = T.JsonGetByPathStr(tcpData.JsonCommandAndData.Data, "ID")
		_ = conf.Call.SendTcpDataJson(nil, "relayData", "httpBrute-err", tcpData.Command4Str, "", "httpBrute-err", errReq)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpBrute-01"}, "", err.Error())
		return
	}

	task, err := newBruteTask(&req, tcpData.Command3Str, tcpData.Command4Str)
	if err != nil {
		req.Status = "error"
		req.ResponseBody = []byte(err.Error())
		_ = conf.Call.SendTcpDataJson(nil, "relayData", "httpBrute-err", tcpData.Command4Str, "", "httpBrute-err", req)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpBrute-02"}, "", req.ID, err.Error())
		return
	}

	bruteTaskRegistry.Lock()
	if old, ok := bruteTaskRegistry.m[task.id]; ok {
		// 同 ID 重复下发：先把上一轮的停止标志置位，避免两个任务同时跑
		atomic.StoreInt32(&old.stop, 1)
	}
	bruteTaskRegistry.m[task.id] = task
	bruteTaskRegistry.Unlock()

	conf.LogInfo(conf.LogOption{TargetUUID: task.cmd3, LangKey: "scan.httpBrute-03"}, "", task.id, task.total, task.threads)
	go task.run()
}

// httpBruteStop 停止爆破：每个组合只处理一次，靠原子游标天然去重
func httpBruteStop(conn net.Conn, tcpData conf.TcpDataType) {
	id := T.JsonGetByPathStr(tcpData.JsonCommandAndData.Data, "ID")
	bruteTaskRegistry.Lock()
	task := bruteTaskRegistry.m[id]
	bruteTaskRegistry.Unlock()
	if task == nil {
		return
	}
	atomic.StoreInt32(&task.stop, 1)
	conf.LogInfo(conf.LogOption{TargetUUID: task.cmd3, LangKey: "scan.httpBrute-04"}, "", task.id)
}

// httpBrutePause 暂停/继续：`{ID, Paused}`；暂停期间不再发起新请求，在途请求返回后停住。
// 与停止一样按 ID 定位（同 ID 重复下发以最后一次为准）。
func httpBrutePause(conn net.Conn, tcpData conf.TcpDataType) {
	id := T.JsonGetByPathStr(tcpData.JsonCommandAndData.Data, "ID")
	// tools 只有 JsonGetByPathStr / JsonGetByPath：这里按字符串取再判断
	pausedStr := strings.ToLower(T.JsonGetByPathStr(tcpData.JsonCommandAndData.Data, "Paused"))
	paused := pausedStr == "true" || pausedStr == "1"
	bruteTaskRegistry.Lock()
	task := bruteTaskRegistry.m[id]
	bruteTaskRegistry.Unlock()
	if task == nil {
		return
	}
	if paused {
		atomic.StoreInt32(&task.paused, 1)
	} else {
		atomic.StoreInt32(&task.paused, 0)
	}
	conf.LogInfo(conf.LogOption{TargetUUID: task.cmd3, LangKey: "scan.httpBrute-08"}, "", task.id, paused)
	// 立刻回一帧：让 GUI 不用等下一个攒批周期就知道状态（帧里带 Paused）。
	// **必须带上当前计数**：这一帧若晚于某个数据帧到达，缺计数就会把界面进度清零
	//（真机踩过：进度条在暂停时跳回 0）
	task.push(&conf.HttpBrutePushData{
		ID:      task.id,
		Paused:  paused,
		Total:   int32(task.total),
		Done:    atomic.LoadInt32(&task.finalDone),
		Success: atomic.LoadInt32(&task.finalSuccess),
		Failed:  atomic.LoadInt32(&task.finalFailed),
		Retried: atomic.LoadInt32(&task.finalRetried),
		Hits:    atomic.LoadInt32(&task.finalHits),
	})
}

// ───────────────────────── 任务 ─────────────────────────

type bruteTask struct {
	id   string
	cmd3 string // 本节点 uuid（日志用）
	cmd4 string // 回包目标（发起方 GUI uuid）

	cfg      conf.HttpBruteData
	names    []string
	payloads [][]string
	sizes    []int
	total    int
	threads  int
	// DNSLog 载荷标记（3.534）：与 names/payloads 下标对齐；true = 该变量是 DNSLog 域名，
	// 每行响应完成后延时 3s 做 v 前缀 oracle 校验，命中打 bruteFlagDnslog。
	varDnslog []bool
	// 任一变量是 DNSLog 载荷（快速通道：普通攻击一行零开销，绝不 sleep）
	hasDnslog bool

	// 步骤链（3.506）：cfg.Steps 非空时生效。runVars = once 步骤提取的整轮共享变量；
	// judgeStep = 判定步下标（Steps 内最后一个 Judge=true，缺省最后一步）。
	hasOnce   bool
	judgeStep int
	runVars   map[string]string
	// once 步骤的执行摘要（runOnceSteps 串行写入，worker 只读；键 = 步骤下标）
	onceStats map[int]conf.HttpBruteStepStatData

	// 结果包压缩状态（只有 flush 协程会改，worker 通过 channel 送结果）
	baseText   string
	baseReady  bool
	fullHashes map[string]int32
	bases      []string
	baseChars  int

	stop   int32
	paused int32 // 1 = 暂停（worker 不再取新组合；在途请求返回后停住）

	// 结束帧要带**最终累计计数**：flush 协程每次推送时同步过来。
	// （血泪教训：结束帧原先只带 Total/Finished，Done/Success/... 全是零 →
	//  GUI 收到结束帧后进度条被打回 0/0，看起来像"跑完就清空"。端到端测试抓到）
	finalDone    int32
	finalSuccess int32
	finalFailed  int32
	finalRetried int32
	finalHits    int32

	// 自动报告（2026-11-07，AutoRecord=true 时启用；MCP 触发场景）：
	// hitRows 收集命中行文本（flushLoop 协程内 append，单协程无锁）；startedAt 供时长统计
	hitRows   []string
	startedAt time.Time
}

// 自动报告的命中行上限 / 单行截断（控制器 HandleBruteRecordSaveNode 有同值兜底）。
const (
	bruteRecordMaxHitRows   = 500
	bruteRecordHitRowMaxLen = 500
)

// BruteVarPayload 解出的单变量载荷
type bruteVarPayload struct {
	name     string
	payloads []string
}

func newBruteTask(req *conf.HttpBruteData, cmd3, cmd4 string) (*bruteTask, error) {
	if strings.TrimSpace(req.ID) == "" {
		return nil, fmt.Errorf("httpBrute: empty ID")
	}
	if strings.TrimSpace(req.RequestTemplate) == "" {
		return nil, fmt.Errorf("httpBrute: empty request template")
	}
	if len(req.Vars) == 0 {
		return nil, fmt.Errorf("httpBrute: no variables")
	}

	t := &bruteTask{
		id:         req.ID,
		cmd3:       cmd3,
		cmd4:       cmd4,
		cfg:        *req,
		fullHashes: make(map[string]int32),
		startedAt:  time.Now(),
	}

	// 线程数：1..200（GUI 侧也会限，这里再兜一层，避免误配置把节点打爆）
	t.threads = req.Threads
	if t.threads <= 0 {
		t.threads = 10
	}
	if t.threads > 200 {
		t.threads = 200
	}
	if t.cfg.TimeoutSec <= 0 {
		t.cfg.TimeoutSec = 30
	}
	if t.cfg.TimeoutSec > 300 {
		t.cfg.TimeoutSec = 300
	}
	if t.cfg.MaxPacketChars <= 0 {
		t.cfg.MaxPacketChars = 64 * 1024
	}
	if t.cfg.MaxResults <= 0 {
		t.cfg.MaxResults = 2_000_000
	}
	if t.cfg.RetryCount < 0 {
		t.cfg.RetryCount = 0
	}
	if t.cfg.RetryCount > 20 {
		t.cfg.RetryCount = 20
	}

	for _, v := range req.Vars {
		name := strings.TrimSpace(v.Name)
		if name == "" {
			return nil, fmt.Errorf("httpBrute: variable with empty name")
		}
		var payloads []string
		if v.Format == "json" {
			if err := json.Unmarshal([]byte(v.Payloads), &payloads); err != nil {
				return nil, fmt.Errorf("httpBrute: decode payloads of %s: %s", name, err.Error())
			}
		} else {
			// lines 格式：\n 分隔（空串 = 一个空载荷）
			payloads = strings.Split(v.Payloads, "\n")
		}
		if len(payloads) == 0 {
			return nil, fmt.Errorf("httpBrute: variable %s has empty payloads", name)
		}
		// 变量必须出现在模板里（3.506 链式：任一步骤出现即可，不再要求在 RequestTemplate 里）
		if !bruteVarInAnyTemplate(req, name) {
			return nil, fmt.Errorf("httpBrute: variable %s not found in template", name)
		}
		t.names = append(t.names, name)
		t.payloads = append(t.payloads, payloads)
		t.sizes = append(t.sizes, len(payloads))
		t.varDnslog = append(t.varDnslog, v.DnslogCheck)
		if v.DnslogCheck {
			t.hasDnslog = true
		}
	}

	// ── 步骤链（3.506）：Steps 非空 = 链式；空 = 旧单包（RequestTemplate 生效） ──
	t.judgeStep = -1
	if len(req.Steps) > 0 {
		for i := range req.Steps {
			s := &req.Steps[i]
			if strings.TrimSpace(s.Template) == "" {
				return nil, fmt.Errorf("httpBrute: step %d has empty template", i)
			}
			if s.Once {
				t.hasOnce = true
			}
			if s.Judge {
				t.judgeStep = i //多个 Judge 取最后一个（GUI 侧只允许勾一个，这里兜底）
			}
		}
		if t.judgeStep < 0 {
			t.judgeStep = len(req.Steps) - 1 //未指定判定步 = 最后一步（与旧单包语义一致）
		}
	}

	// 组合总数（与 GUI 侧计划一致：clusterBomb = ∏size；pitchfork = max(size)）
	mode := strings.TrimSpace(req.AttackMode)
	if mode != "pitchfork" {
		mode = "clusterBomb"
	}
	t.cfg.AttackMode = mode
	if mode == "pitchfork" {
		max := 0
		for _, n := range t.sizes {
			if n > max {
				max = n
			}
		}
		t.total = max
	} else {
		total := 1
		for _, n := range t.sizes {
			total *= n
			if total > t.cfg.MaxResults {
				break
			}
		}
		t.total = total
	}
	if t.total <= 0 {
		return nil, fmt.Errorf("httpBrute: empty combination")
	}
	if t.total > t.cfg.MaxResults {
		return nil, fmt.Errorf("httpBrute: combinations %d exceed limit %d", t.total, t.cfg.MaxResults)
	}

	// 模板必须能解析出 Host（否则每条请求都会失败，干脆启动就报错）。
	// 2026-12-03：模板带「真实连接地址」覆写（TargetHost）时豁免 —— 连接目标走覆写，
	// 报文 Host 头可以不写（Host 头篡改验证场景）。
	// 链式（3.506）：用第一个**非 once** 步骤的模板解析（它才是逐组合发送的主请求）；
	// 单包：RequestTemplate 本身。
	hostTemplate := req.RequestTemplate
	hostOverride := req.TargetHost
	if len(req.Steps) > 0 {
		for i := range req.Steps {
			if !req.Steps[i].Once {
				hostTemplate = req.Steps[i].Template
				hostOverride = req.Steps[i].TargetHost
				break
			}
		}
	}
	if host := bruteTemplateHost(hostTemplate); host == "" && strings.TrimSpace(hostOverride) == "" {
		return nil, fmt.Errorf("httpBrute: cannot resolve Host from template")
	}
	return t, nil
}

// bruteVarInAnyTemplate 载荷变量是否出现在任一模板里（单包 = RequestTemplate；链式 = 各步骤拼接）
func bruteVarInAnyTemplate(req *conf.HttpBruteData, name string) bool {
	if strings.Contains(templateTextFor(req.RequestTemplate, req.RequestTemplateBase64, req.TemplateBinary), "§"+name+"§") {
		return true
	}
	for i := range req.Steps {
		if strings.Contains(templateTextFor(req.Steps[i].Template, req.Steps[i].TemplateBase64, req.Steps[i].TemplateBinary), "§"+name+"§") {
			return true
		}
	}
	return false
}

// templateTextFor 取模板的"待渲染文本"（2026-10-09 二进制步骤）：
//
//	· 文本步骤：直接用 JSON 里的 Template 字符串；
//	· 二进制步骤：TemplateBase64 → 原始字节 → Go 字符串（Go 字符串可承载任意字节，
//	  strings.ReplaceAll 按字节匹配，§变量§ 标记由 GUI 以 UTF-8 双字节写入，可正常命中）。
//
// 为什么必须走字节通道：二进制模板经 JSON 传输时会被按 UTF-8 重新编码，0x80-0xFF 的字节全变；
// base64 是唯一的无损载体（与「拦截数据包 → 发送到重放」同款口径）。
func templateTextFor(tpl, b64 string, binary bool) string {
	if binary && b64 != "" {
		if raw, err := base64.StdEncoding.DecodeString(b64); err == nil {
			return string(raw)
		}
	}
	return tpl
}

// ───────────────────────── 执行 ─────────────────────────

func (t *bruteTask) run() {
	defer func() {
		bruteTaskRegistry.Lock()
		if bruteTaskRegistry.m[t.id] == t {
			delete(bruteTaskRegistry.m, t.id)
		}
		bruteTaskRegistry.Unlock()
		if r := recover(); r != nil {
			conf.LogError(conf.LogOption{TargetUUID: t.cmd3, LangKey: "scan.httpBrute-05"}, "", t.id, fmt.Sprint(r))
		}
	}()

	// 起始帧：把 Total 先告诉 GUI（进度条立刻有总数）
	t.push(&conf.HttpBrutePushData{ID: t.id, Total: int32(t.total)})

	items := make(chan conf.HttpBruteItemData, 512)
	flushDone := make(chan struct{})
	go func() {
		t.flushLoop(items)
		close(flushDone)
	}()

	// once 步骤（3.506）：worker 启动前串行执行一次，提取值进 runVars 供全组合共享。
	// 失败（网络错误）只记日志不终止任务：后续步骤引用到空值，行为与"提取不到"一致。
	if t.hasOnce {
		t.runOnceSteps(nil)
	}

	var cursor int64 // 原子游标：各 worker 自取序号
	workers := t.threads
	if workers > t.total {
		workers = t.total
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if atomic.LoadInt32(&t.stop) == 1 {
					return
				}
				// 暂停：不取新组合，短睡后重查（保持对"停止"的响应）
				for atomic.LoadInt32(&t.paused) == 1 {
					if atomic.LoadInt32(&t.stop) == 1 {
						return
					}
					time.Sleep(120 * time.Millisecond)
				}
				idx := int(atomic.AddInt64(&cursor, 1)) - 1
				if idx >= t.total {
					return
				}
				if t.cfg.DelayMs > 0 {
					time.Sleep(time.Duration(t.cfg.DelayMs) * time.Millisecond)
				}
				if atomic.LoadInt32(&t.stop) == 1 {
					return
				}
				it := t.doOne(idx)
				t.dnslogOracleCheck(&it) // 3.534：DNSLog 载荷行的 v 前缀 oracle 校验（命中打标志）
				items <- it
			}
		}()
	}
	wg.Wait()
	close(items)
	<-flushDone

	// 结束帧（**必须带最终计数**，见 bruteTask 上的说明）
	stopped := atomic.LoadInt32(&t.stop) == 1
	t.push(&conf.HttpBrutePushData{
		ID:       t.id,
		Total:    int32(t.total),
		Done:     t.finalDone,
		Success:  t.finalSuccess,
		Failed:   t.finalFailed,
		Retried:  t.finalRetried,
		Hits:     t.finalHits,
		Finished: true,
		Stopped:  stopped,
		Paused:   atomic.LoadInt32(&t.paused) == 1,
	})
	conf.LogInfo(conf.LogOption{TargetUUID: t.cmd3, LangKey: "scan.httpBrute-06"}, "", t.id, t.total, stopped)

	// 自动报告（2026-11-07，MCP 触发场景）：节点把汇总计数 + 命中行上报控制器落库，
	// MCP 客户端没有 GUI 接收 push 帧，不自动落库结果就无从查询
	t.autoRecordReport(stopped)
}

// flushLoop 攒批推送：32 条或 200ms 触发一次
func (t *bruteTask) flushLoop(items <-chan conf.HttpBruteItemData) {
	ticker := time.NewTicker(time.Duration(bruteBatchFlushMs) * time.Millisecond)
	defer ticker.Stop()

	buf := make([]conf.HttpBruteItemData, 0, bruteBatchMaxItems)
	var done, success, failed, retried, hits int32

	flush := func(force bool) {
		// 计数先同步到任务上：结束帧（在 flushLoop 退出后发）要用它，否则 GUI 进度会被清零
		t.finalDone, t.finalSuccess, t.finalFailed, t.finalRetried, t.finalHits = done, success, failed, retried, hits
		if len(buf) == 0 && !force {
			return
		}
		// 结果里携带的基线要先入账（GUI 按 BaseID 索引还原）
		t.push(&conf.HttpBrutePushData{
			ID:      t.id,
			Items:   buf,
			Paused:  atomic.LoadInt32(&t.paused) == 1,
			Total:   int32(t.total),
			Done:    done,
			Success: success,
			Failed:  failed,
			Retried: retried,
			Hits:    hits,
		})
		buf = make([]conf.HttpBruteItemData, 0, bruteBatchMaxItems)
	}

	for {
		select {
		case it, ok := <-items:
			if !ok {
				flush(true)
				return
			}
			// 结果包压缩在这里做（本协程串行，无锁）。
			// 单条编码**必须**容错：这个协程一旦退出，就不再消费 items，
			// worker 会被堵在 channel 上、任务永远发不出结束帧（界面表现为"卡在爆破中"）。
			func() {
				defer func() {
					if r := recover(); r != nil {
						conf.LogError(conf.LogOption{TargetUUID: t.cmd3, LangKey: "scan.httpBrute-09"}, "", t.id, fmt.Sprint(r))
					}
				}()
				it = t.encodePacket(it)
			}()
			buf = append(buf, it)
			done++
			if it.Err != "" {
				failed++
			} else {
				success++
			}
			retried += it.Retries
			if len(it.Hits) > 0 {
				hits++
				// 自动报告命中行收集（flushLoop 单协程，无锁；上限内截断）
				if t.cfg.AutoRecord && len(t.hitRows) < bruteRecordMaxHitRows {
					if row := t.hitRowText(it); row != "" {
						t.hitRows = append(t.hitRows, row)
					}
				}
			}
			if len(buf) >= bruteBatchMaxItems {
				flush(true)
			}
		case <-ticker.C:
			flush(false)
		}
	}
}

// encodePacket 给一条结果做「基线 + 补丁」编码（与 GUI 侧同一格式，见 HttpBruteDiff.go）
func (t *bruteTask) encodePacket(it conf.HttpBruteItemData) conf.HttpBruteItemData {
	// 列表字段一律给**数组**（空也给 []）：Go 的 nil 切片会被编码成 null，
	// 下游（GUI/契约测试）就得处处 `|| []`；在唯一的出口处统一兜住更省事
	if it.Vals == nil {
		it.Vals = []int32{}
	}
	if it.Hits == nil {
		it.Hits = []int32{}
	}
	// 惰性初始化：newBruteTask 会建好它们，但 encodePacket 是"结果出口"，
	// 任何调用方（含测试/将来新增的路径）都不该因为一个 nil map 而 panic
	if t.fullHashes == nil {
		t.fullHashes = make(map[string]int32)
	}
	text := it.Full
	if text == "" && it.Err != "" {
		// 网络错误：没有响应文本可言 → **必须显式标成 -1**（"本条没有基线可引用"）。
		// 否则 BaseID 保持零值 0，GUI 会把它理解成"与基线 0 完全一致"，
		// 于是失败行的响应栏显示的是第一条成功的响应（真机/契约测试都抓到过）
		it.BaseID = -1
		it.Full = ""
		it.Patch = ""
		return it
	}
	if !t.baseReady {
		// 第一条成功响应直接作为基线 0
		t.baseText = truncateBrutePacket(text, t.cfg.MaxPacketChars)
		t.baseReady = true
		t.bases = append(t.bases, t.baseText)
		t.baseChars += len(t.baseText)
		t.fullHashes[BruteQuickHash(t.baseText)] = 0
		it.BaseID = 0
		it.Patch = ""
		it.Full = t.baseText
		return it
	}

	full, fullText, patch, _ := EncodeBrutePacket(t.baseText, text, t.cfg.MaxPacketChars)
	if !full {
		it.BaseID = 0
		it.Full = ""
		it.Patch = patch
		return it
	}

	// 整包：先按内容哈希找同形状基线（同一类响应只回传一次）
	h := BruteQuickHash(fullText)
	if id, ok := t.fullHashes[h]; ok {
		it.BaseID = id
		it.Full = ""
		it.Patch = ""
		return it
	}
	// 新形状：登记为新基线（有预算时），让后续同形状/相似包走补丁
	if len(t.bases) < bruteMaxBases && t.baseChars+len(fullText) <= bruteMaxBaseChars {
		id := int32(len(t.bases))
		t.bases = append(t.bases, fullText)
		t.baseChars += len(fullText)
		t.fullHashes[h] = id
		it.BaseID = id
		it.Full = fullText
		it.Patch = ""
		return it
	}
	// 预算用尽：本条自带整包，不登记基线
	it.BaseID = -1
	it.Full = fullText
	it.Patch = ""
	return it
}

// stepOutcome 一次"发送生命周期"的产出（3.506 从 doOne 抽出，单包与步骤链共用）：
// 重试/负载均衡/重定向都在 sendStep 内部消化，返回最终那次响应。
type stepOutcome struct {
	respText   string //完整响应报文（状态行 + 头 + 空行 + body）
	bodyText   string //响应 body（已按编码解码成 UTF-8 文本）
	rawHeaders string //响应头（不含状态行）
	statusLine string //如 HTTP/1.1 200 OK
	status     int
	retries    int
	redirects  int
	errMsg     string //网络错误 / "stopped"
	hitRetry   bool
}

// stepHTTPS 步骤级 https（3.523）：nil = 回退顶层 cfg.IsHttps（旧 GUI 兼容），委托 conf.StepHTTPS
func (t *bruteTask) stepHTTPS(s *conf.HttpBruteStepData) bool {
	return conf.StepHTTPS(s, t.cfg.IsHttps)
}

// sendStep 发送一条已渲染报文（网络错误重试 → 负载均衡重试 → 自动重定向）。
// 从 doOne 原循环体原样抽出：行为与 2026-10-05 版单包完全一致。
// 3.523：isHttps 由调用方按步骤传入（每步可不同），单包传 cfg.IsHttps。
// 2026-12-03：targetHost = 本步「真实连接地址」覆写（host[:port]；非空 = TCP 连它，
// 报文 Host 头原样发出 —— Host 头篡改验证）。覆写在跟随重定向时**保持不变**
// （重定向只按 Location 重排报文头；连接目标固定是本步覆写地址，与"标签即连接地址"语义一致）。
// 2026-10-09：rawBinary=true（二进制步骤）时**不做请求体字符集编码** —— 报文已是原始字节，
// 再套一层 GBK/UTF-8 编码只会破坏文件内容（见 HttpBruteCharset.go 的说明）。
func (t *bruteTask) sendStep(reqText string, isHttps bool, rawBinary bool, targetHost string) stepOutcome {
	var out stepOutcome
	charset := t.cfg.BodyCharset
	if rawBinary {
		charset = ""
	}
	for {
		// 2026-12-29：自动计算 Content-Length（「爆破列表 > 数据包 > 右键 > 设置」开关，默认开）：
		// 模板里 §变量§ 已被载荷替换完，这里按最终报文的实际 body 长度重算 Content-Length。
		// 必须放在渲染之后 —— 载荷替换会改变 body 长度；也要放在重定向重建之后（循环每轮都算）。
		// 二进制步骤（rawBinary）不动：它的 Content-Length 是文件字节长度的一部分，改头会破坏原始字节。
		// 注：常规路径走 Go net/http（自己按 body 重算 CL，本修正无副作用）；绝对 URL 原样发送
		// （bruteSendRawAbsolute）与需要原样字节的场景才依赖这里的修正。
		sendText := reqText
		if !rawBinary && t.cfg.AutoContentLength {
			sendText = fixBruteContentLength(sendText)
		}
		err, resp := bruteSend(sendText, isHttps, t.cfg.TimeoutSec, charset, t.cfg.ProxyUrl, targetHost)
		if atomic.LoadInt32(&t.stop) == 1 {
			// 停止时不再重试，也不把这条算成结果
			out.errMsg = "stopped"
			return out
		}
		if err != nil {
			if out.retries < t.cfg.RetryCount {
				out.retries++
				if t.cfg.RetryPauseMs > 0 {
					time.Sleep(time.Duration(t.cfg.RetryPauseMs) * time.Millisecond)
				}
				continue
			}
			out.errMsg = err.Error()
			return out
		}

		out.status = resp.StatusCode
		// 响应体解码成 UTF-8 文本（响应头 charset 优先，其次用户选的编码）：
		// 后续所有环节（差异压缩 / 关键字匹配 / GUI 展示 / 导出）都在 UTF-8 文本上工作
		out.bodyText = bruteDecodeBody(resp.Body, bruteCharsetFromHeaders(resp.RawHeaders), t.cfg.BodyCharset)
		out.rawHeaders = resp.RawHeaders
		out.statusLine = resp.StatusLine
		out.respText = resp.StatusLine + resp.RawHeaders + "\r\n" + out.bodyText

		// 负载均衡设置：命中状态码 / 响应字符 → 重新请求。
		// 上限跟随「网络错误重试次数」，但**至少 1 次**：该字段默认 0，
		// 若直接共用预算，"配了 500 就重试却一次也不重试"，功能从界面上看像坏的
		//（2026-10-05 在线联调实证：连续两条用例静默失效）。GUI 侧同款见 balanceRetryLimit。
		needRetry := bruteStatusNeedsRetry(out.status, t.cfg.RetryStatusCodes) ||
			bruteBodyNeedsRetry(out.bodyText, t.cfg.RetryBodyKeywords)
		if needRetry {
			out.hitRetry = true
			if out.retries < bruteBalanceRetryLimit(t.cfg.RetryCount) {
				out.retries++
				if t.cfg.RetryPauseMs > 0 {
					time.Sleep(time.Duration(t.cfg.RetryPauseMs) * time.Millisecond)
				}
				continue
			}
			return out
		}

		// 自动重定向：按浏览器语义补发（303 与 301/302 上的非 GET → 降级 GET 并丢 body）。
		// 二进制步骤**不跟随**：buildBruteRedirect 会重排换行、破坏原始字节（重发即损坏文件），
		// 上行文件类报文几乎不会 3xx 重定向，直接返回原响应更安全。
		if !rawBinary && t.cfg.FollowRedirect && bruteIsRedirect(out.status) && out.redirects < 10 {
			loc := bruteLocationOf(resp.RawHeaders)
			if loc != "" {
				next, ok := buildBruteRedirect(reqText, loc, out.status)
				if ok {
					reqText = next
					out.redirects++
					continue
				}
			}
		}
		return out
	}
}

// doOne 处理第 idx 个组合：单包（旧行为）或步骤链（3.506）
func (t *bruteTask) doOne(idx int) conf.HttpBruteItemData {
	if len(t.cfg.Steps) > 0 {
		return t.doChain(idx, nil)
	}
	vals := t.combination(idx)
	it := conf.HttpBruteItemData{Idx: int32(idx), Vals: vals}
	reqText := t.render(vals)
	started := time.Now()

	// 单包模式：无步骤级配置，按顶层 IsHttps（3.523）与顶层 TargetHost 覆写（2026-12-03）
	out := t.sendStep(reqText, t.cfg.IsHttps, t.cfg.TemplateBinary, t.cfg.TargetHost)
	if out.errMsg == "stopped" {
		it.Err = "stopped"
		it.Status = 0
		return it
	}

	it.Status = int32(out.status)
	it.Length = int32(len(out.respText))
	it.TimeMs = int32(time.Since(started).Milliseconds())
	it.Retries = int32(out.retries)
	if out.errMsg != "" {
		it.Err = out.errMsg
	}
	if out.redirects > 0 {
		it.Flags |= bruteFlagRedirect
	}
	if out.hitRetry {
		it.Flags |= bruteFlagRetryMatched
	}
	if len(out.respText) > t.cfg.MaxPacketChars {
		it.Flags |= bruteFlagTruncated
	}
	it.Full = out.respText
	// 关键字命中（3.519 收口到 bruteMatchIn）：每行独立选项（排除协议头按行决定），回退旧全局三布尔
	it.Hits = t.bruteMatchIn(out.respText, out.bodyText)
	return it
}

// ───────────────────────── 步骤链（3.506） ─────────────────────────

// bruteFlagStepAbort 步骤链中止（StopIfNot 未命中；中止行不算失败也不参与关键字命中）。
// 注意：GUI 侧 bruteStore.ts 的 ROW_FLAG_ERROR = 8 —— Err 文本才映射 ERROR 标志，
// 这里必须用 bit4（16），绝不能与 8 撞位。
const bruteFlagStepAbort = 16

// bruteFlagDnslog DNSLog 载荷被目标解析过（v 前缀 oracle 校验命中；3.534）。
// 注意：GUI 侧 bruteStore.ts 的 ROW_FLAG_DNSLOG = 32 —— 必须同位。
const bruteFlagDnslog = 32

// dnslogOracleSeenIP TestSecVulnService oracle check 通道的"见过"应答 IP（没见过 = 127.0.0.1）。
const dnslogOracleSeenIP = "10.10.10.2"

// dnslogCheckDelay 行响应完成到 oracle 校验的等待：目标侧 SSRF 触发解析有延迟，立即查询
// 会漏（marker 还没进 2 分钟窗口）。DNSLog 验证通常是小量载荷，worker 阻塞 3s 可接受。
const dnslogCheckDelay = 3 * time.Second

// dnslogOracleCheck DNSLog 载荷的**离线 oracle 校验**（3.534）：
// 对每个 DnslogCheck 变量的载荷域名，向 DNSLog 服务器查询 `v{首标签}.{根域}` ——
// TestSecVulnService（buildservice/dnslog.go）的 check 通道在 2 分钟内见过该 marker
// （= 目标解析过载荷域名）时 A 应答 10.10.10.2，否则 127.0.0.1；命中打 bruteFlagDnslog。
// 走系统 resolver：内网部署时内网 DNS 指向 DNSLog 服务器即可，不依赖平台 HTTP API。
// 阻塞 worker（延时 + 一次 DNS 查询）；任一 dnslog 变量命中即打标志。
func (t *bruteTask) dnslogOracleCheck(it *conf.HttpBruteItemData) {
	// 快速通道：没有 DNSLog 变量（普通攻击）一行零开销，绝不 sleep
	if !t.hasDnslog || atomic.LoadInt32(&t.stop) == 1 {
		return
	}
	time.Sleep(dnslogCheckDelay)
	if atomic.LoadInt32(&t.stop) == 1 {
		return
	}
	for vi, need := range t.varDnslog {
		if !need || vi >= len(t.payloads) {
			continue
		}
		val := int(it.Vals[vi])
		if val < 0 || val >= len(t.payloads[vi]) {
			continue
		}
		if dnslogOracleHit(t.payloads[vi][val]) {
			it.Flags |= bruteFlagDnslog
			return
		}
	}
}

// dnslogOracleHit 查询 `v{首标签}.{根域}` 的 A 记录：应答含 10.10.10.2 = DNSLog 服务器
// 2 分钟内见过该 marker（目标解析过载荷域名）。解析失败/NXDOMAIN/其它应答 = 未命中。
func dnslogOracleHit(domain string) bool {
	d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	labels := strings.Split(d, ".")
	if len(labels) < 3 {
		return false // marker.根域 至少需要两段根域后缀，过短的串不是合法反连域名
	}
	check := "v" + labels[0] + "." + strings.Join(labels[1:], ".")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, check)
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if a == dnslogOracleSeenIP {
			return true
		}
	}
	return false
}

// chainRefName 提取变量的引用名：`$步号.名字`（步号 = Steps 数组下标，0 起；模板里写作 §$0.token§）
func chainRefName(stepIdx int, name string) string {
	return "$" + strconv.Itoa(stepIdx) + "." + name
}

// renderChainStep 渲染链式步骤模板。变量查找顺序：
//  1. comboVars —— 本组合前面步骤提取的（$N.名字）
//  2. t.runVars —— once 步骤提取的（整轮共享）
//  3. 载荷变量（GUI 下发的 Vars，URL 编码开关只作用于它们）
//
// 先替换带 $ 前缀的提取变量（名字更具体），再替换载荷变量，名字互撞时提取变量优先。
//
// 2026-10-09 二进制步骤（s.TemplateBinary）：模板取自 s.TemplateBase64 的原始字节，
// 且**不做 toCRLF** —— 整包归一化会把请求体里的 0x0A/0x0D 字节改成 CRLF，上传的文件就废了。
func (t *bruteTask) renderChainStep(s *conf.HttpBruteStepData, vals []int32, comboVars map[string]string) string {
	text := templateTextFor(s.Template, s.TemplateBase64, s.TemplateBinary)
	for name, val := range comboVars {
		text = strings.ReplaceAll(text, "§"+name+"§", val)
	}
	for name, val := range t.runVars {
		text = strings.ReplaceAll(text, "§"+name+"§", val)
	}
	for i, name := range t.names {
		val := ""
		if int(vals[i]) < len(t.payloads[i]) {
			val = t.payloads[i][vals[i]]
		}
		if t.cfg.UrlEncodePayload {
			val = urlEncodePayload(val)
		}
		text = strings.ReplaceAll(text, "§"+name+"§", val)
	}
	if s.TemplateBinary {
		return text
	}
	return toCRLF(text)
}

// bruteExtractFrom 按提取器从响应里取值（正式执行与试跑共用；正则 RE2，与 GUI 预览同一口径）。
// From = body（默认）/ headers / status（完整状态行）；Regex 空 = 整个来源文本。
// 正则编译失败或未命中返回空串（提取不到 ≠ 出错，后续步骤引用到空值继续）。
func bruteExtractFrom(out *stepOutcome, ex conf.HttpBruteExtractorData) string {
	var hay string
	switch strings.ToLower(strings.TrimSpace(ex.From)) {
	case "headers":
		hay = out.rawHeaders
	case "status":
		hay = out.statusLine
	default:
		hay = out.bodyText
	}
	pattern := strings.TrimSpace(ex.Regex)
	if pattern == "" {
		return strings.TrimSpace(hay)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	m := re.FindStringSubmatch(hay)
	if len(m) == 0 {
		return ""
	}
	if ex.Group > 0 && ex.Group < len(m) {
		return m[ex.Group]
	}
	return m[0]
}

// bruteStopIfNotHit 本步响应是否通过 StopIfNot（匹配到 = 通过，继续发后续步骤）。
// 匹配范围 = 完整响应（含协议头）：条件大多针对 body，但跳转判定要看 Location 头；
// 需要精确区分来源时用提取器。非法正则放行（宁可多跑，也不让一个写坏的条件静默灭掉全部组合）。
func bruteStopIfNotHit(respText, pattern string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return true
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return true
	}
	return re.MatchString(respText)
}

// bruteRespBodyOf 从完整响应文本里切出 body（首个空行之后；与 GUI responseBodyOf 同语义）。
// 链式结果行的关键字匹配走它（判定步响应在中止/网错场景下才有拼好的文本）。
func bruteRespBodyOf(respText string) string {
	if idx := strings.Index(respText, "\r\n\r\n"); idx >= 0 {
		return respText[idx+4:]
	}
	if idx := strings.Index(respText, "\n\n"); idx >= 0 {
		return respText[idx+2:]
	}
	return respText
}

// runOnceSteps 执行全部 once 步骤（worker 启动前调用一次；提取值进 runVars 供全组合共享）。
// 载荷取第一组值（once 语义 = 整轮只跑一次，没有"当前组合"可言）。
// trace 非 nil = 试跑模式，逐步记录请求/响应/提取（GUI 试跑展示用）。
func (t *bruteTask) runOnceSteps(trace *[]conf.HttpBruteDryRunStepData) {
	if t.runVars == nil {
		t.runVars = make(map[string]string)
	}
	if t.onceStats == nil {
		t.onceStats = make(map[int]conf.HttpBruteStepStatData)
	}
	vals := t.combination(0)
	for i := range t.cfg.Steps {
		s := &t.cfg.Steps[i]
		if !s.Once {
			continue
		}
		reqText := t.renderChainStep(s, vals, nil)
		stepStart := time.Now()
		out := t.sendStep(reqText, t.stepHTTPS(s), s.TemplateBinary, conf.StepTargetHost(s, ""))
		extracts := map[string]string{}
		if out.errMsg == "" {
			for _, ex := range s.Extractors {
				ref := chainRefName(i, ex.Name)
				val := bruteExtractFrom(&out, ex)
				t.runVars[ref] = val
				extracts[ref] = val
			}
		} else {
			// once 步骤失败：记日志并继续（后续步骤引用到空值）
			conf.LogError(conf.LogOption{TargetUUID: t.cmd3, LangKey: "scan.httpBrute-10"}, "", t.id, i+1, out.errMsg)
		}
		t.onceStats[i] = conf.HttpBruteStepStatData{
			Status: int32(out.status),
			Length: int32(len(out.respText)),
			TimeMs: int32(time.Since(stepStart).Milliseconds()),
			Err:    out.errMsg,
			// 3.515：once 步骤的报文/提取值同样随行回传（判定标记与 doChain 同口径）
			Judge:    i == t.judgeStep,
			Req:      truncateBrutePacket(reqText, t.cfg.MaxPacketChars),
			Resp:     truncateBrutePacket(out.respText, t.cfg.MaxPacketChars),
			Extracts: extracts,
		}
		if out.errMsg == "stopped" {
			return
		}
		if trace != nil {
			rec := conf.HttpBruteDryRunStepData{
				Index: i, Once: true, Request: reqText, Response: out.respText,
				Status: int32(out.status), Extracts: extracts, Err: out.errMsg,
			}
			*trace = append(*trace, rec)
		}
	}
}

// doChain 执行第 idx 个组合的步骤链（3.506）。
// 结果行语义：Full = 判定步响应（中止/网错中止时 = 最后执行到的步骤响应）；
// Hits 只统计判定步；Steps = 每步摘要；bit3 = 中止标志（中止不算失败）。
// trace 非 nil = 试跑模式（记录每步请求/响应/提取；正式跑为 nil，不占内存）。
func (t *bruteTask) doChain(idx int, trace *[]conf.HttpBruteDryRunStepData) conf.HttpBruteItemData {
	vals := t.combination(idx)
	it := conf.HttpBruteItemData{Idx: int32(idx), Vals: vals}
	started := time.Now()
	comboVars := make(map[string]string)
	// 摘要与 Steps 数组**同长度同序**（GUI 按步骤下标对应展示）：
	// once 位置从 onceStats 取（runOnceSteps 已执行），perCombo 位置在下面循环里填。
	stats := make([]conf.HttpBruteStepStatData, len(t.cfg.Steps))
	for i, st := range t.onceStats {
		if i < len(stats) {
			stats[i] = st
		}
	}
	judgeText := ""
	judgeStatus := 0
	aborted := false
	var totalRetries int32
	// 3.518 关键字匹配范围：每步响应文本（下标 = 步骤下标）；
	// 3.519 起存**整包 + body 两份**（逐行 ExcludeHeaders 在 bruteMatchIn 里按行选 haystack）
	matchHays := make([]string, len(t.cfg.Steps))
	matchBodies := make([]string, len(t.cfg.Steps))

	for i := range t.cfg.Steps {
		s := &t.cfg.Steps[i]
		if s.Once {
			// once 步骤已在 run()/runOnceSteps 执行过（runVars 已填充），这里跳过
			continue
		}
		reqText := t.renderChainStep(s, vals, comboVars)
		stepStart := time.Now()
		out := t.sendStep(reqText, t.stepHTTPS(s), s.TemplateBinary, conf.StepTargetHost(s, ""))
		totalRetries += int32(out.retries)

		if out.errMsg == "stopped" {
			it.Err = "stopped"
			it.Status = 0
			return it
		}

		stat := conf.HttpBruteStepStatData{
			Status: int32(out.status),
			Length: int32(len(out.respText)),
			TimeMs: int32(time.Since(stepStart).Milliseconds()),
			// 3.515：每步的实际请求/响应随行回传（GUI 结果页签可逐步翻看），按 MaxPacketChars 截断
			Judge: i == t.judgeStep,
			Req:   truncateBrutePacket(reqText, t.cfg.MaxPacketChars),
			Resp:  truncateBrutePacket(out.respText, t.cfg.MaxPacketChars),
		}
		extracts := map[string]string{}
		if out.errMsg == "" {
			// 提取放在 StopIfNot 判定之前：即使中止，试跑里也要展示提取到了什么
			for _, ex := range s.Extractors {
				ref := chainRefName(i, ex.Name)
				val := bruteExtractFrom(&out, ex)
				comboVars[ref] = val
				extracts[ref] = val
			}
			if s.StopIfNot != "" && !bruteStopIfNotHit(out.respText, s.StopIfNot) {
				aborted = true
				stat.Err = "step-abort"
			}
		} else {
			stat.Err = out.errMsg
		}
		if len(extracts) > 0 {
			stat.Extracts = extracts
		}
		if i < len(matchHays) {
			matchHays[i] = out.respText
			if i < len(matchBodies) {
				matchBodies[i] = bruteRespBodyOf(out.respText)
			}
		}
		stats[i] = stat
		if trace != nil {
			*trace = append(*trace, conf.HttpBruteDryRunStepData{
				Index: i, Request: reqText, Response: out.respText,
				Status: int32(out.status), Extracts: extracts,
				Stopped: aborted, Err: out.errMsg,
			})
		}
		// 展示响应：正常 = 判定步的响应（judgeStep 缺省最后一步，i == judgeStep 时赋值；
		// 判定步在中间时后面的步骤不会覆盖它）；中止 = 中止那一步的响应
		//（用户要看的正是"哪个响应触发了条件/没匹配上"）。
		if i == t.judgeStep || aborted {
			judgeText = out.respText
			judgeStatus = out.status
		}
		if aborted || out.errMsg != "" {
			// 中止（条件不满足）或网络错误：不再发后续步骤。
			// 网络错误标 Err（失败行，错误栏显示是第几步出的错）；中止只打标志不算失败。
			if out.errMsg != "" {
				it.Err = fmt.Sprintf("step %d: %s", i+1, out.errMsg)
			}
			break
		}
	}

	it.Status = int32(judgeStatus)
	it.Length = int32(len(judgeText))
	it.TimeMs = int32(time.Since(started).Milliseconds())
	it.Retries = totalRetries
	if aborted {
		it.Flags |= bruteFlagStepAbort
	}
	if len(t.cfg.Steps) > 0 {
		it.Steps = stats
	}
	it.Full = judgeText
	// 关键字命中范围（3.518）：MatchSteps 为空 = 只看判定步（兼容旧行为；中止行不参与，
	// 没走到判定步 ≠ 命中，也不算失败）；非空 = 所列步骤响应的并集命中（任一步命中即算）
	if !aborted {
		if t.cfg.MatchSteps == "" {
			if judgeText != "" {
				// 3.519：每行独立选项（排除协议头按行决定），回退旧全局三布尔
				it.Hits = t.bruteMatchIn(judgeText, bruteRespBodyOf(judgeText))
			}
		} else {
			hits := map[int32]bool{}
			for _, idxStr := range strings.Split(t.cfg.MatchSteps, ",") {
				si, err := strconv.Atoi(strings.TrimSpace(idxStr))
				if err != nil || si < 0 || si >= len(matchHays) || matchHays[si] == "" {
					continue
				}
				for _, k := range t.bruteMatchIn(matchHays[si], matchBodies[si]) {
					hits[k] = true
				}
			}
			for k := range hits {
				it.Hits = append(it.Hits, k)
			}
			sort.Slice(it.Hits, func(a, b int) bool { return it.Hits[a] < it.Hits[b] })
		}
	}
	return it
}

// combination 第 idx 个组合的载荷下标（clusterBomb 混合进制展开 / pitchfork 同序号取末值补齐）
func (t *bruteTask) combination(idx int) []int32 {
	out := make([]int32, len(t.sizes))
	if t.cfg.AttackMode == "pitchfork" {
		for i, n := range t.sizes {
			v := idx
			if v > n-1 {
				v = n - 1
			}
			out[i] = int32(v)
		}
		return out
	}
	rest := idx
	for i := len(t.sizes) - 1; i >= 0; i-- {
		n := t.sizes[i]
		out[i] = int32(rest % n)
		rest /= n
	}
	return out
}

// render 把 §变量§ 换成载荷值（可选 URL 编码）。
// 文本模板统一成 CRLF；二进制模板（TemplateBinary）取原始字节且**不做换行归一化**，
// 否则请求体里的 0x0A/0x0D 会被改写（上传的文件损坏）。
func (t *bruteTask) render(vals []int32) string {
	text := templateTextFor(t.cfg.RequestTemplate, t.cfg.RequestTemplateBase64, t.cfg.TemplateBinary)
	for i, name := range t.names {
		val := ""
		if int(vals[i]) < len(t.payloads[i]) {
			val = t.payloads[i][vals[i]]
		}
		if t.cfg.UrlEncodePayload {
			val = urlEncodePayload(val)
		}
		text = strings.ReplaceAll(text, "§"+name+"§", val)
	}
	if t.cfg.TemplateBinary {
		return text
	}
	return toCRLF(text)
}

// push 回传一帧（失败只记日志：GUI 可能已切走/断线）
func (t *bruteTask) push(data *conf.HttpBrutePushData) {
	if err := conf.Call.SendTcpDataJson(nil, "relayData", "httpBrute-push", t.cmd4, "", "httpBrute-push", data); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: t.cmd3, LangKey: "scan.httpBrute-07"}, "", t.id, err.Error())
	}
}

// ───────────────────────── 发送与解析（纯函数，便于单测） ─────────────────────────

const (
	bruteFlagRedirect     = 1 // 请求跟随过重定向
	bruteFlagTruncated    = 2 // 响应被截断
	bruteFlagRetryMatched = 4 // 命中"负载均衡"重试条件
)

// bruteSend 发一次请求（不跟随重定向：跟随由引擎按 Location 重新构造报文完成）。
// charset 非空时把**请求体**编码成目标站点的编码（中文站点 GBK 等），见 HttpBruteCharset.go。
// proxy 非空时经该代理发送（2026-10-20：来自「设置 > 基础设置 > 全局出口代理」，2026-11-01 前
// 叫安全测试代理地址；控制器转发 httpBrute 时已按保存值权威覆写 ProxyUrl，空 = 直连）。
// targetHost 非空 = 本步「真实连接地址」覆写（2026-12-03）：TCP 连它（Host 头篡改验证，
// 报文 Host 头与连接地址允许不同），报文头原样传给 HTTP 客户端；空 = 按报文 Host 头连接（旧行为）。
func bruteSend(reqText string, isHttps bool, timeoutSec int, charset string, proxy string, targetHost string) (error, *T.HttpResponse) {
	httpReq, err := common.ParseHTTPRequest([]byte(reqText))
	if err != nil {
		return err, nil
	}
	if charset != "" {
		httpReq.RequestBody = bruteEncodeBody(httpReq.RequestBody, charset)
	}
	hostDomain := strings.TrimSpace(targetHost)
	if hostDomain == "" {
		hostDomain = string(httpReq.Host)
	}
	if isHttps {
		if !strings.Contains(strings.ToLower(hostDomain), "https://") {
			hostDomain = "https://" + hostDomain
		}
	} else {
		if !strings.Contains(strings.ToLower(hostDomain), "http://") {
			hostDomain = "http://" + hostDomain
		}
	}
	// 请求行是绝对形式时的 Burp 式处理（见 HttpReplayTargetURL.go）：主机与 Host 头 / 连接目标一致 → 只留路径；
	// 不一致 → 请求行原样（仍带绝对 URL）发给连接目标（原样写字节，T.HttpUrl 表达不了这种请求）。
	reqURL, matched, absolute := replayURLForTarget(hostDomain, T.ToStr(httpReq.URL), strings.TrimSpace(string(httpReq.Host)))
	if absolute && !matched {
		if charset == "" {
			return bruteSendRawAbsolute(reqText, isHttps, timeoutSec, proxy, targetHost, strings.TrimSpace(string(httpReq.Host)))
		}
		// 指定了请求体编码：原样发送拿不到编码后的正文，退回“剔除后走 HTTP 客户端”
		reqURL, _ = replayURLPathOf(reqURL)
	}
	hostDomain += reqURL

	return T.HttpUrl(hostDomain, T.ToStr(httpReq.Method), httpReq.RequestBody, "",
		T.ToStr(httpReq.RequestHeaders), false, proxy, timeoutSec, 0, true)
}

// bruteTemplateHost 从模板里取 Host（模板里 Host 可能带变量，这里只做"有没有"的启动校验）
func bruteTemplateHost(template string) string {
	lines := strings.Split(strings.ReplaceAll(template, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if i == 0 {
			// 请求行写绝对 URL 时也认
			if u := bruteAbsURLHost(line); u != "" {
				return u
			}
			continue
		}
		if strings.TrimSpace(line) == "" {
			break
		}
		if idx := strings.Index(strings.ToLower(line), "host:"); idx == 0 {
			return strings.TrimSpace(line[len("host:"):])
		}
	}
	return ""
}

func bruteAbsURLHost(reqLine string) string {
	fields := strings.Fields(reqLine)
	if len(fields) < 2 {
		return ""
	}
	target := fields[1]
	if !strings.HasPrefix(strings.ToLower(target), "http://") && !strings.HasPrefix(strings.ToLower(target), "https://") {
		return ""
	}
	rest := target[strings.Index(target, "//")+2:]
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func bruteIsRedirect(status int) bool {
	switch status {
	case 301, 302, 303, 307, 308:
		return true
	}
	return false
}

// bruteLocationOf 从响应头文本里取 Location
func bruteLocationOf(rawHeaders string) string {
	for _, line := range strings.Split(rawHeaders, "\n") {
		l := strings.TrimSpace(line)
		if len(l) >= 9 && strings.EqualFold(l[:9], "location:") {
			return strings.TrimSpace(l[9:])
		}
	}
	return ""
}

// buildBruteRedirect 按 Location 重建请求报文（绝对 URL → 请求行目标 + Host 头）
func buildBruteRedirect(original, location string, status int) (string, bool) {
	loc := strings.TrimSpace(location)
	if loc == "" {
		return "", false
	}
	if !strings.HasPrefix(loc, "/") && !strings.HasPrefix(strings.ToLower(loc), "http://") &&
		!strings.HasPrefix(strings.ToLower(loc), "https://") && !strings.HasPrefix(loc, "//") {
		loc = "/" + loc
	}
	if strings.HasPrefix(loc, "//") {
		// 协议相对：沿用原协议
		scheme := "http://"
		if strings.Contains(strings.ToLower(bruteTemplateHost(original)), "https") {
			scheme = "https://"
		}
		loc = scheme + loc[2:]
	}

	host := ""
	pathQuery := loc
	if strings.HasPrefix(strings.ToLower(loc), "http://") || strings.HasPrefix(strings.ToLower(loc), "https://") {
		rest := loc[strings.Index(loc, "//")+2:]
		if i := strings.IndexAny(rest, "/?#"); i >= 0 {
			host = rest[:i]
			pathQuery = rest[i:]
		} else {
			host = rest
			pathQuery = "/"
		}
	}

	text := strings.ReplaceAll(original, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return "", false
	}
	fields := strings.Fields(lines[0])
	if len(fields) < 2 {
		return "", false
	}
	method := strings.ToUpper(fields[0])
	httpVer := "HTTP/1.1"
	if len(fields) >= 3 {
		httpVer = fields[2]
	}
	// 303（以及 301/302 上的非 GET/HEAD）按浏览器语义降级为 GET 并丢弃 body
	downgrade := status == 303 || ((status == 301 || status == 302) && method != "GET" && method != "HEAD")
	if downgrade {
		method = "GET"
	}

	head := lines[1:]
	sep := -1
	for i, l := range head {
		if strings.TrimSpace(l) == "" {
			sep = i
			break
		}
	}
	var headerLines []string
	body := ""
	if sep >= 0 {
		headerLines = head[:sep]
		body = strings.Join(head[sep+1:], "\n")
	} else {
		headerLines = head
	}

	out := []string{method + " " + pathQuery + " " + httpVer}
	hasHost := false
	for _, l := range headerLines {
		lower := strings.ToLower(strings.TrimSpace(l))
		if strings.HasPrefix(lower, "host:") {
			if host != "" {
				out = append(out, "Host: "+host)
			} else {
				out = append(out, l)
			}
			hasHost = true
			continue
		}
		if downgrade && (strings.HasPrefix(lower, "content-length:") || strings.HasPrefix(lower, "content-type:") ||
			strings.HasPrefix(lower, "transfer-encoding:")) {
			continue
		}
		out = append(out, l)
	}
	if !hasHost && host != "" {
		out = append(out[:1], append([]string{"Host: " + host}, out[1:]...)...)
	}
	result := strings.Join(out, "\r\n") + "\r\n\r\n"
	if !downgrade {
		result += body
	}
	return result, true
}

// bruteStatusNeedsRetry 命中"以下状态码重新请求"（`|` 分隔，支持 4xx 区间写法）
// bruteBalanceMinRetries 负载均衡重试的下限（见 doOne 里的说明：默认 0 会让该功能看起来是坏的）
const bruteBalanceMinRetries = 1

// bruteBalanceRetryLimit 负载均衡重试的实际上限：至少 bruteBalanceMinRetries，最多跟随用户设置
func bruteBalanceRetryLimit(retryCount int) int {
	if retryCount < bruteBalanceMinRetries {
		return bruteBalanceMinRetries
	}
	return retryCount
}

func bruteStatusNeedsRetry(status int, list string) bool {
	if strings.TrimSpace(list) == "" {
		return false
	}
	for _, part := range strings.Split(list, "|") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if n, err := strconv.Atoi(p); err == nil {
			if n == status {
				return true
			}
			continue
		}
		if len(p) == 3 && (p[1] == 'x' || p[1] == 'X') && (p[2] == 'x' || p[2] == 'X') {
			if d, err := strconv.Atoi(string(p[0])); err == nil && status/100 == d {
				return true
			}
		}
	}
	return false
}

// bruteBodyNeedsRetry 命中"返回存在以下字符重新请求"（`|` 分隔，只看 body）
func bruteBodyNeedsRetry(body, list string) bool {
	if strings.TrimSpace(list) == "" {
		return false
	}
	for _, part := range strings.Split(list, "|") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if strings.Contains(body, p) {
			return true
		}
	}
	return false
}

// bruteMatchKeywords 关键字匹配，返回命中的**下标**（GUI 侧按同一顺序的关键字列表展示）。
// caseInsensitive：文本走双降级 Contains；正则给 pattern 加 (?i) 前缀（编译失败回落文本比对），
// 与 GUI 侧 matchKeywords(bruteTemplate.ts) 同口径（3.503）。
func bruteMatchKeywords(text, keywords string, useRegex, caseInsensitive bool) []int32 {
	if strings.TrimSpace(keywords) == "" {
		return nil
	}
	hayLower := ""
	if caseInsensitive {
		hayLower = strings.ToLower(text)
	}
	var out []int32
	idx := 0
	for _, raw := range strings.Split(strings.ReplaceAll(keywords, "\r\n", "\n"), "\n") {
		kw := strings.TrimSpace(raw)
		if kw == "" || strings.HasPrefix(kw, "#") {
			continue
		}
		hit := false
		if useRegex {
			pattern := kw
			if caseInsensitive {
				pattern = "(?i)" + kw
			}
			if re, err := regexp.Compile(pattern); err == nil {
				hit = re.MatchString(text)
			} else if caseInsensitive {
				hit = strings.Contains(hayLower, strings.ToLower(kw))
			} else {
				hit = strings.Contains(text, kw)
			}
		} else if caseInsensitive {
			hit = strings.Contains(hayLower, strings.ToLower(kw))
		} else {
			hit = strings.Contains(text, kw)
		}
		if hit {
			out = append(out, int32(idx))
		}
		idx++
	}
	return out
}

// bruteMatchKeywordItems 每关键字一行独立选项匹配（3.519，与 GUI 侧 matchKeywordItems(bruteTemplate.ts)
// 同口径）：Enabled=false 的行**占下标但跳过**（GUI 结果列表列头按同一下标展示，删行才挪位）；
// ExcludeHeaders=true 的行只在 body 里找（body 为空时退回整包兜底）。返回命中的**下标**。
// 2026-10-30 新增匹配域 Target：'status'=仅状态行、'headers'=协议头区（含状态行）；
// 2026-10-31 新增 'full'=完整包（whole 整体匹配，与 GUI keywordHaystackOf 同口径）；
// ”/缺省 = 响应体口径不变（旧 GUI 兼容）。hay 与 GUI 侧 keywordHaystackOf 同口径。
func bruteMatchKeywordItems(whole, body string, items []conf.HttpBruteKeywordData) []int32 {
	// 匹配域的备用 hay：状态行 = 首行；协议头区 = 空行分隔符之前的内容（含状态行，与 GUI
	// 侧 keywordHaystackOf 同口径，用分隔符定位、不做"整包减响应体"的长度算术）
	statusLine := whole
	if idx := strings.IndexAny(whole, "\r\n"); idx >= 0 {
		statusLine = whole[:idx]
	}
	headerPart := whole
	if idx := strings.Index(whole, "\r\n\r\n"); idx >= 0 {
		headerPart = whole[:idx]
	} else if idx := strings.Index(whole, "\n\n"); idx >= 0 {
		headerPart = whole[:idx]
	}
	var out []int32
	for i := range items {
		it := &items[i]
		kw := strings.TrimSpace(it.Text)
		if !it.Enabled || kw == "" {
			continue
		}
		hay := whole
		switch it.Target {
		case "status":
			hay = statusLine
		case "headers":
			hay = headerPart
		case "full":
			hay = whole
		default:
			if it.ExcludeHeaders && body != "" {
				hay = body
			}
		}
		hit := false
		if it.UseRegex {
			pattern := kw
			if it.CaseInsensitive {
				pattern = "(?i)" + kw
			}
			if re, err := regexp.Compile(pattern); err == nil {
				hit = re.MatchString(hay)
			} else if it.CaseInsensitive {
				hit = strings.Contains(strings.ToLower(hay), strings.ToLower(kw))
			} else {
				hit = strings.Contains(hay, kw)
			}
		} else if it.CaseInsensitive {
			hit = strings.Contains(strings.ToLower(hay), strings.ToLower(kw))
		} else {
			hit = strings.Contains(hay, kw)
		}
		if hit {
			out = append(out, int32(i))
		}
	}
	return out
}

// bruteMatchIn 按 cfg 对一段响应做关键字命中（3.519 收口三处调用）：KeywordItems 非空时按
// 每行独立选项匹配，否则回退旧全局三布尔（旧 GUI 兼容）。whole=完整响应报文，body=响应体。
func (t *bruteTask) bruteMatchIn(whole, body string) []int32 {
	if len(t.cfg.KeywordItems) > 0 {
		return bruteMatchKeywordItems(whole, body, t.cfg.KeywordItems)
	}
	hay := whole
	if t.cfg.KeywordExcludeHeaders {
		hay = body
	}
	return bruteMatchKeywords(hay, t.cfg.Keywords, t.cfg.KeywordUseRegex, t.cfg.KeywordCaseInsensitive)
}

// urlEncodePayload 与 GUI 的 encodeURIComponent 对齐（保留 A-Za-z0-9-_.!~*'() 不编码）
func urlEncodePayload(s string) string {
	const upper = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upper[c>>4])
		b.WriteByte(upper[c&0x0F])
	}
	return b.String()
}

// toCRLF 把任意换行统一成 CRLF（与 GUI 侧 toCrlf 一致）
func toCRLF(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.ReplaceAll(text, "\n", "\r\n")
}

// fixBruteContentLength 按 header 之后的实际 body 长度重算 Content-Length（2026-12-29）。
// 与 GUI packetByteView.ts 的 fixReuseContentLength 同一口径（只认第一个头块结束符，
// 只改第一个 Content-Length 行的数字，其余字节不动）。无头块结束符 / 无 Content-Length 头 → 原样返回。
func fixBruteContentLength(text string) string {
	sepLen := 0
	sepPos := -1
	if i := strings.Index(text, "\r\n\r\n"); i >= 0 {
		sepPos, sepLen = i, 4
	} else if i := strings.Index(text, "\n\n"); i >= 0 {
		sepPos, sepLen = i, 2
	}
	if sepPos < 0 {
		return text
	}
	header := text[:sepPos]
	// 找第一个 Content-Length 头行（行首，大小写不敏感，允许前导空白）
	lines := strings.Split(header, "\n")
	clLineIdx, clValStart, clValEnd := -1, -1, -1
	offset := 0
	for i, ln := range lines {
		trimmed := strings.TrimLeft(ln, " \t")
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "content-length") {
			rest := trimmed[len("content-length"):]
			restTrim := strings.TrimLeft(rest, " \t")
			if len(restTrim) > 0 && restTrim[0] == ':' {
				valStart := len(ln) - len(rest) + 1
				valRest := strings.TrimLeft(ln[valStart:], " \t")
				valOff := len(ln) - len(valRest)
				digits := 0
				for digits < len(valRest) && valRest[digits] >= '0' && valRest[digits] <= '9' {
					digits++
				}
				if digits > 0 {
					clLineIdx = i
					clValStart = offset + valOff
					clValEnd = clValStart + digits
					break
				}
			}
		}
		offset += len(ln) + 1
	}
	if clLineIdx < 0 {
		return text
	}
	bodyLen := len(text) - (sepPos + sepLen)
	newText := text[:clValStart] + strconv.Itoa(bodyLen) + text[clValEnd:]
	return newText
}

// httpBruteDryRun 链式试跑（3.506）：用样例值把整条步骤链串行跑一遍，逐步回传请求/响应/提取结果。
// 与正式执行**共用** sendStep / 提取 / 渲染代码 —— 试跑看到的就是正式跑的行为
// （同一节点、同一套编码/重定向/重试逻辑，避免"试跑提取成功、正式跑失败"两侧不一致）。
func httpBruteDryRun(conn net.Conn, tcpData conf.TcpDataType) {
	reply := func(res *conf.HttpBruteDryRunResultData) {
		_ = conf.Call.SendTcpDataJson(nil, "relayData", "httpBrute-dryrun-result", tcpData.Command4Str, "", "httpBrute-dryrun-result", res)
	}
	var req conf.HttpBruteDryRunData
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		reply(&conf.HttpBruteDryRunResultData{Error: err.Error()})
		return
	}
	if len(req.Steps) == 0 {
		reply(&conf.HttpBruteDryRunResultData{ID: req.ID, Error: "no steps"})
		return
	}

	// 构造成"单组合任务"：每个载荷变量一个样例值（sizes 全 1 → total = 1），
	// doChain/runOnceSteps 原样复用，零分叉。
	task := &bruteTask{
		id:   req.ID,
		cmd3: tcpData.Command3Str,
		cmd4: tcpData.Command4Str,
		cfg: conf.HttpBruteData{
			IsHttps:          req.IsHttps,
			ProxyUrl:         req.ProxyUrl, // 2026-10-20：试跑与正式爆破走同一安全测试代理
			Steps:            req.Steps,
			FollowRedirect:   req.FollowRedirect,
			UrlEncodePayload: req.UrlEncodePayload,
			TimeoutSec:       req.TimeoutSec,
			BodyCharset:      req.BodyCharset,
			// 2026-12-29：试跑与正式爆破同口径（自动计算 Content-Length）
			AutoContentLength: req.AutoContentLength,
		},
		fullHashes: make(map[string]int32),
		judgeStep:  -1,
	}
	for i := range req.Steps {
		if req.Steps[i].Judge {
			task.judgeStep = i
		}
		// 3.514：试跑也要执行 once 步骤并回传其请求/响应（原先漏设 hasOnce，
		// 勾了"仅一次"的步骤在试跑里被整体跳过，GUI 看不到该步的报文）
		if req.Steps[i].Once {
			task.hasOnce = true
		}
	}
	if task.judgeStep < 0 {
		task.judgeStep = len(req.Steps) - 1
	}
	if task.cfg.TimeoutSec <= 0 {
		task.cfg.TimeoutSec = 30
	}
	for name, val := range req.Samples {
		task.names = append(task.names, name)
		task.payloads = append(task.payloads, []string{val})
		task.sizes = append(task.sizes, 1)
	}

	res := &conf.HttpBruteDryRunResultData{ID: req.ID}
	trace := make([]conf.HttpBruteDryRunStepData, 0, len(req.Steps))
	if task.hasOnce {
		task.runOnceSteps(&trace)
	}
	// perCombo 步骤（全 once 时循环体全部跳过，trace 只有 once 记录）
	it := task.doChain(0, &trace)
	if it.Err != "" && it.Err != "stopped" {
		res.Error = it.Err
	}
	res.Steps = trace
	reply(res)
}

// ============================================================================
// 自动报告（2026-11-07，MCP 触发场景）：AutoRecord=true 的爆破结束后由节点把
// 汇总计数 + 命中行上报控制器 BruteRecordSaveNode 落压测/爆破报告库。
// 背景：MCP 客户端没有 GUI 接收 httpBrute-push 帧，不自动落库结果就无从查询；
// GUI 触发的路径不受影响（AutoRecord 恒为 false，报告仍由 GUI 结束后上报）。
// ============================================================================

// hitRowText 命中行文本：组合载荷的 "变量=值" 拼接（如 "user=admin pass=123456"）。
// 链式/单包同口径（载荷变量都在 t.names/payloads，Vals 是本组合的载荷下标）。
func (t *bruteTask) hitRowText(it conf.HttpBruteItemData) string {
	var sb strings.Builder
	for vi, val := range it.Vals {
		if vi >= len(t.names) || vi >= len(t.payloads) {
			break
		}
		valIdx := int(val)
		if valIdx < 0 || valIdx >= len(t.payloads[vi]) {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(t.names[vi])
		sb.WriteByte('=')
		sb.WriteString(t.payloads[vi][valIdx])
	}
	row := sb.String()
	if len(row) > bruteRecordHitRowMaxLen {
		row = row[:bruteRecordHitRowMaxLen]
	}
	return row
}

// autoRecordReport 任务结束后上报精简报告（失败只记日志——报告缺一条不影响爆破本身）。
func (t *bruteTask) autoRecordReport(stopped bool) {
	if !t.cfg.AutoRecord || t.finalDone <= 0 {
		return
	}
	target, method := bruteTargetOfTemplate(t.cfg.RequestTemplate, t.cfg.IsHttps)
	taskName := strings.TrimSpace(t.cfg.RecordTaskName)
	if taskName == "" {
		taskName = "MCP爆破 " + target
	}
	req := conf.BruteRecordNodeSave{
		BruteID:    t.id,
		TaskName:   taskName,
		NodeUUID:   conf.GConf.UUID,
		Target:     target,
		Method:     method,
		IsHttps:    t.cfg.IsHttps,
		Threads:    t.threads,
		AttackMode: t.cfg.AttackMode,
		StartedAt:  t.startedAt.UTC().Format(time.RFC3339),
		FinishedAt: time.Now().UTC().Format(time.RFC3339),
		Total:      int64(t.total),
		Done:       int64(t.finalDone),
		Success:    int64(t.finalSuccess),
		Failed:     int64(t.finalFailed),
		Retried:    int64(t.finalRetried),
		Hits:       int64(t.finalHits),
		ElapsedMs:  time.Since(t.startedAt).Milliseconds(),
		Stopped:    stopped,
		HitRows:    t.hitRows,
	}
	if err := conf.Call.SendTcpDataJson(nil, "scan", "BruteRecordSaveNode", "", "", "BruteRecordSaveNode", req); err != nil {
		//爆破任务 %s 自动报告上报控制器失败: %v
		_ = conf.LogError(conf.LogOption{TargetUUID: t.cmd3, LangKey: "scan.httpBrute-12"}, "", t.id, err)
		return
	}
	//爆破任务 %s 自动报告已上报控制器[%s]: 命中行 %d 条
	conf.LogInfo(conf.LogOption{TargetUUID: t.cmd3, LangKey: "scan.httpBrute-13"}, "", t.id, taskName, len(t.hitRows))
}

// bruteTargetOfTemplate 从请求模板解析目标 URL 与方法（首行 "METHOD path HTTP/x" + Host 头；
// scheme 由 IsHttps 决定。解析不出返回空串——报告页空目标可接受，不阻断上报）。
func bruteTargetOfTemplate(template string, isHTTPS bool) (target, method string) {
	scheme := "http"
	if isHTTPS {
		scheme = "https"
	}
	lines := strings.Split(strings.ReplaceAll(template, "\r\n", "\n"), "\n")
	first := strings.TrimSpace(lines[0])
	fields := strings.Fields(first)
	if len(fields) >= 2 {
		method = fields[0]
	}
	host := ""
	for _, line := range lines[1:] {
		if strings.HasPrefix(strings.ToLower(line), "host:") {
			host = strings.TrimSpace(line[5:])
			break
		}
		if strings.TrimSpace(line) == "" {
			break // 协议头结束
		}
	}
	path := "/"
	if len(fields) >= 2 {
		path = fields[1]
	}
	if host == "" {
		return "", method
	}
	return scheme + "://" + host + path, method
}
