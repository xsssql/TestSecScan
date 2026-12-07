package scanVuln

// timeReconfirm.go —— 耗时对比（MatchType=time）漏洞的延迟复验（2026-10-22）
//
// 用户诉求（原话要点）：
//   "POC 模版列表里如果判断条件是耗时对比，扫描节点认为发现漏洞时不要马上上报；
//    基于耗时对比的判定可能因为扫描时服务端响应慢而误报，需要等待 30 秒后再复验一次，
//    并在任务扫描完成的时候再跑一遍这类'耗时对比'漏洞，确认到底是否存在，防止误报过高。"
//
// 为什么不能立即上报：
//   time 判据只看"注入步骤耗时 ≥ 基线步骤耗时 + 阈值"。扫描期大量并发请求会把目标拖慢，
//   一段时间的慢响应就能让大量 POC 同时"命中"——这不是漏洞，而是扫描器自己造成的负载。
//   任务结束时扫描负载已经停止，同样的 POC 在更安静的环境下再跑一遍，命中才可信。
//
// 口径：
//   1. `onVulnFound` 发现本次命中**依赖 time 规则**（见 hitDependsOnTimeRule）时，
//      **仍然立即走 SaveScanVuln 入库**——任务扫描中进程可能被结束/重启，延后上报会把真实漏洞
//      一起丢掉；入库成功后再把"命中那一趟"登记为候选；
//   2. `StartScanPoc` 在 `TaskScanEnd`（上报任务完成）之前调用
//      `ReconfirmTimeBasedCandidates`：先等到距最后一条命中满 30 秒（让扫描负载消退），
//      再用原模版、原流量包、原 payload/目录前缀**只重跑命中那一趟**；
//   3. 复验仍命中 → 保留已入库结果；复验**干净地未命中**（所有请求步骤都正常返回）→
//      发 `MarkScanVulnFalsePositive` 请控制器把该条标记为误报（CurrentRank="false"）；
//      复验请求不完整/执行失败 → 结果不可信，保留已入库结果，不误标。
//
// 为什么只重跑"命中那一趟"而不是整份 POC：多趟（payload 枚举 / 目录层级）全量重跑会把
// 请求数放大数倍；命中证据只来自那一趟，复验同一趟既等价又省钱。
//
// 不适用范围：GUI「测试验证」/ AI run_temp_poc / builtin_detect 都是 SilentReport=true，
// 不经 onVulnFound 的正式上报链路，因此仍然即时返回结果，不做延迟复验。

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// timeReconfirmDelay 命中到复验的最小间隔（用户口径 30 秒）：
// 任务结束得早时补足等待；任务本来跑了很久时立即开始复验（此时扫描负载已停）。
// 变量而非常量：单测需要把它调小，否则每条用例都要真等 30 秒。
var timeReconfirmDelay = 30 * time.Second

const (
	// timeReconfirmWorkers 任务结束复验的并发度。复验请求量 = 候选数 × 1 趟，
	// 4 路并发足够快，又不会在任务刚结束时再次把目标打慢。
	timeReconfirmWorkers = 4
)

// timeReconfirmCandidate 一条待复验的耗时对比命中。
//
// 只保存重建 Scanner 所需的**只读**配置与命中趟次，不保存完整漏洞明细：
// 复验成功后由新 Scanner 重新构建明细（证据取复验那一次的真实请求/响应）。
type timeReconfirmCandidate struct {
	TaskIde     string
	TargetUUID  string
	VulnIde     string
	VulnHash    string // 已入库漏洞的去重哈希（复验未命中时用它标记误报）
	OldRank     string // 标记误报前的等级/状态（写入修改历史）
	VulnName    string // 仅日志用
	URL         string // 仅日志用
	Form        conf.VulnFormYaml
	Flow        conf.HttpCapturedFlow
	Pass        payloadPass
	HitAt       time.Time
	Timeout     int
	MaxRetry    int
	Proxy       string
	ScanSeed    int64
	MaxPayloads int
	MaxRespSize int64
}

var (
	timeReconfirmMu     sync.Mutex
	timeReconfirmByTask = make(map[string][]*timeReconfirmCandidate)

	// timeReconfirmQueryTimeout 任务续扫结束时向控制器查询"仍待复验"清单的等待上限。
	// 0 = 不查询（单测用）。查询失败只影响"重启前遗留的待复验条目"，不影响本轮内存候选。
	timeReconfirmQueryTimeout = 8 * time.Second

	timeReconfirmQueryMu      sync.Mutex
	timeReconfirmQueryWaiters = make(map[string]chan conf.TimeReconfirmQueryResult)
)

// hitDependsOnTimeRule 判断本次命中是否**依赖** time 规则。
//
// 为什么不是"模版里有 time 规则就延迟"：同一份 POC 常把 time 规则与文本/正则规则用
// OR 串起来兜底；文本规则已经独立证明漏洞时，再等 30 秒没有意义，也会推迟正常结果。
// 这里按规则链语义（第一条为起点，后续 and/or）把 time 规则**当作不成立**重算一遍：
// 去掉 time 后仍为真 ⇒ 不依赖 time（立即上报）；去掉后为假且有 time 规则命中 ⇒ 依赖 time。
func (s *Scanner) hitDependsOnTimeRule() bool {
	if len(s.matchEvidence) == 0 {
		return false
	}
	hasTimeHit := false
	withoutTime := false
	for i, ev := range s.matchEvidence {
		hit := ev.Hit
		if strings.EqualFold(strings.TrimSpace(ev.MatchType), "time") {
			if ev.Hit {
				hasTimeHit = true
			}
			hit = false
		}
		switch {
		case i == 0:
			withoutTime = hit
		case strings.EqualFold(strings.TrimSpace(ev.Logic), "or"):
			withoutTime = withoutTime || hit
		default: // 空/and 均按 AND（与 mergeRuleResult 一致）
			withoutTime = withoutTime && hit
		}
	}
	return hasTimeHit && !withoutTime
}

// queueTimeReconfirmCandidate 登记一条**已经入库**的耗时对比命中，供任务结束复验。
// VulnHash 为空时无法在复验失败后定位并标记误报，因此不登记（结果保持正常入库状态）。
func queueTimeReconfirmCandidate(s *Scanner, detail *conf.VulnerabilityDetail) {
	if s == nil || s.opt.VulnForm == nil || s.opt.Flow == nil || detail == nil || detail.VulnHash == "" {
		return
	}
	// 用户已停止/暂停：不再登记（已入库结果保留，不再做误报收敛）
	if IsTaskStopped(s.opt.TaskIde) {
		return
	}

	oldRank := detail.CurrentRank
	if oldRank == "" {
		oldRank = detail.Rank
	}
	hitAt := time.Now()
	if detail.TimeReconfirmHitAt > 0 {
		hitAt = time.UnixMilli(detail.TimeReconfirmHitAt)
	}
	c := &timeReconfirmCandidate{
		TaskIde:     s.opt.TaskIde,
		TargetUUID:  s.opt.UUID,
		VulnIde:     s.opt.VulnForm.VulnIde,
		VulnHash:    detail.VulnHash,
		OldRank:     oldRank,
		VulnName:    detail.VulnName,
		URL:         detail.URL,
		Form:        *s.opt.VulnForm,
		Flow:        *s.opt.Flow,
		Pass:        s.hitPass,
		HitAt:       hitAt,
		Timeout:     s.opt.Timeout,
		MaxRetry:    s.opt.MaxRetry,
		Proxy:       s.opt.Proxy,
		ScanSeed:    s.opt.ScanSeed,
		MaxPayloads: s.maxPayloads,
		MaxRespSize: s.opt.MaxResponseSize,
	}
	if !s.hitPassSet {
		// 防御：正常路径不会走到（onVulnFound 只在命中趟之后调用）
		c.Pass = payloadPass{}
	}

	timeReconfirmMu.Lock()
	timeReconfirmByTask[c.TaskIde] = append(timeReconfirmByTask[c.TaskIde], c)
	n := len(timeReconfirmByTask[c.TaskIde])
	timeReconfirmMu.Unlock()

	conf.TaskInfo(c.TaskIde, conf.LogOption{TargetUUID: c.TargetUUID, LangKey: "scan.TimeReconfirm-01"}, "",
		c.VulnName, c.URL, n)
}

// takeTimeReconfirmCandidates 取走某任务的全部候选（取走后 registry 清空，避免重复复验）。
func takeTimeReconfirmCandidates(taskIde string) []*timeReconfirmCandidate {
	timeReconfirmMu.Lock()
	defer timeReconfirmMu.Unlock()
	cands := timeReconfirmByTask[taskIde]
	delete(timeReconfirmByTask, taskIde)
	return cands
}

// CancelTimeReconfirm 任务被停止/暂停：放弃复验（已入库结果保留），不发送任何误报标记。
func CancelTimeReconfirm(taskIde string) {
	if cands := takeTimeReconfirmCandidates(taskIde); len(cands) > 0 {
		conf.TaskInfo(taskIde, conf.LogOption{LangKey: "scan.TimeReconfirm-03"}, "", len(cands))
	}
}

// HandleTimeReconfirmQueryResult 扫描节点收到控制器返回的"仍待复验"清单（2026-10-22）。
// 由 scanFun 的 TCP 分发调用；非阻塞投递，等待方超时退出时直接丢弃。
func HandleTimeReconfirmQueryResult(conn net.Conn, tcpData conf.TcpDataType) {
	var res conf.TimeReconfirmQueryResult
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &res); err != nil {
		//待复验漏洞清单解析json错误: %v
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.TimeReconfirm-10"}, "", err)
		return
	}
	timeReconfirmQueryMu.Lock()
	ch, ok := timeReconfirmQueryWaiters[res.TaskIde]
	timeReconfirmQueryMu.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- res:
	default: // 已有结果在通道里，无需重复投递
	}
}

// fetchPersistedTimeReconfirmVulns 任务续扫结束时向控制器查询"仍待复验"清单。
//
// 只在**任务结束前**调用（与 In-memory 候选合并后统一复验）；进程启动时不做任何立即复验。
// 查询失败/超时只影响"重启前遗留的条目"，本轮内存候选照常复验。
func fetchPersistedTimeReconfirmVulns(taskIde string) []conf.TimeReconfirmTaskVuln {
	if timeReconfirmQueryTimeout <= 0 || conf.Call.SendTcpDataJson == nil {
		return nil
	}
	ch := make(chan conf.TimeReconfirmQueryResult, 1)
	timeReconfirmQueryMu.Lock()
	timeReconfirmQueryWaiters[taskIde] = ch
	timeReconfirmQueryMu.Unlock()
	defer func() {
		timeReconfirmQueryMu.Lock()
		delete(timeReconfirmQueryWaiters, taskIde)
		timeReconfirmQueryMu.Unlock()
	}()

	if err := conf.Call.SendTcpDataJson(nil, "scan", "GetTimeReconfirmVulns", "", "",
		"GetTimeReconfirmVulns", conf.TimeReconfirmQuery{TaskIde: taskIde}); err != nil {
		conf.TaskWarn(taskIde, conf.LogOption{LangKey: "scan.TimeReconfirm-11"}, "", taskIde, err)
		return nil
	}
	select {
	case res := <-ch:
		return res.Vuls
	case <-time.After(timeReconfirmQueryTimeout):
		conf.TaskInfo(taskIde, conf.LogOption{LangKey: "scan.TimeReconfirm-12"}, "", taskIde,
			int(timeReconfirmQueryTimeout/time.Second))
		return nil
	}
}

// candidateFromPersisted 把控制器返回的复验元数据还原成候选（任务续扫/进程重启后使用）。
// POC 模版从本节点 POC 库取；缺失或目标流量不完整时跳过（记日志，不影响其它候选）。
func candidateFromPersisted(v conf.TimeReconfirmTaskVuln, task conf.NewWebScanTaskConfig) *timeReconfirmCandidate {
	if v.VulnIde == "" || v.VulnHash == "" {
		return nil
	}
	form, ok := currentDnsLogVulnForm(v.VulnIde)
	if !ok || form.VulnIde == "" {
		conf.TaskWarn(task.TaskIde, conf.LogOption{LangKey: "scan.TimeReconfirm-13"}, "", v.VulnIde, v.VulnHash)
		return nil
	}
	hitAt := time.UnixMilli(v.HitAt)
	if v.HitAt <= 0 {
		hitAt = time.Now()
	}
	return &timeReconfirmCandidate{
		TaskIde:    task.TaskIde,
		TargetUUID: task.SourceUUID,
		VulnIde:    v.VulnIde,
		VulnHash:   v.VulnHash,
		OldRank:    v.OldRank,
		VulnName:   v.VulnName,
		URL:        v.URL,
		Form:       form,
		Flow: conf.HttpCapturedFlow{
			URL:               v.FlowURL,
			Method:            v.FlowMethod,
			Domain:            v.FlowDomain,
			TLS:               v.FlowTLS,
			RequestHeadersRaw: []byte(v.FlowHeaders),
			RequestBody:       v.FlowBody,
		},
		Pass: payloadPass{
			stepIndex: v.Step,
			value:     v.Payload,
			varName:   v.PayloadVar,
			dirPrefix: v.Dir,
		},
		HitAt:       hitAt,
		Timeout:     task.Timeout,
		MaxRetry:    task.RetryCount,
		Proxy:       task.SecTestProxyAddress,
		ScanSeed:    task.ScanSeed,
		MaxPayloads: 0,
	}
}

// mergeTimeReconfirmCandidates 合并本轮内存候选与控制器返回的历史待复验候选（按 VulnHash 去重）。
// 同一漏洞两边都有时：保留本轮内存候选的精确 pass/flow，命中时间取更早的一次（冷却更保守）。
func mergeTimeReconfirmCandidates(mem, persisted []*timeReconfirmCandidate) []*timeReconfirmCandidate {
	byHash := make(map[string]*timeReconfirmCandidate, len(mem)+len(persisted))
	for _, c := range mem {
		if c != nil && c.VulnHash != "" {
			byHash[c.VulnHash] = c
		}
	}
	for _, c := range persisted {
		if c == nil || c.VulnHash == "" {
			continue
		}
		if old, ok := byHash[c.VulnHash]; ok {
			if !c.HitAt.IsZero() && (old.HitAt.IsZero() || c.HitAt.Before(old.HitAt)) {
				old.HitAt = c.HitAt
			}
			continue
		}
		byHash[c.VulnHash] = c
	}
	out := make([]*timeReconfirmCandidate, 0, len(byHash))
	for _, c := range byHash {
		out = append(out, c)
	}
	return out
}

// sendTimeReconfirmState 回报复验状态（passed/kept）；failed 由 markScanVulnFalsePositive 一并写入。
func sendTimeReconfirmState(c *timeReconfirmCandidate, state string) {
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	if err := conf.Call.SendTcpDataJson(nil, "scan", "UpdateScanVulnTimeReconfirm", "", "",
		"UpdateScanVulnTimeReconfirm", conf.ScanVulnTimeReconfirmState{
			TaskIde:  c.TaskIde,
			VulnHash: c.VulnHash,
			State:    state,
		}); err != nil {
		conf.TaskWarn(c.TaskIde, conf.LogOption{TargetUUID: c.TargetUUID, LangKey: "scan.TimeReconfirm-14"}, "",
			c.VulnName, state, c.URL, err)
	}
}

// ReconfirmTimeBasedCandidates 任务扫描结束（上报 TaskScanCompleted 之前）的耗时对比复验入口。
//
// 先合并「本轮内存候选」与「控制器里 TimeReconfirmState=pending 的历史候选」——后者覆盖
// 上一次进程被杀/重启前尚未复验的条目；任务是续扫时，复验依然在本次扫描结束点进行，
// **不在节点启动时立即复验**。
//
// 串行等待 + 并发复验：
//   - 等待以**最后一条**命中的时间为准（更早的命中早已满 30 秒，无需重复等待）；
//   - 等待期间每 500ms 检查一次任务是否被停止/暂停，收到停止立即放弃全部候选；
//   - 复验并发 4 路；每条用 SilentReport 重建 Scanner，只重跑命中那一趟。
func ReconfirmTimeBasedCandidates(taskIde string, task conf.NewWebScanTaskConfig) {
	mem := takeTimeReconfirmCandidates(taskIde)
	persisted := make([]*timeReconfirmCandidate, 0)
	for _, v := range fetchPersistedTimeReconfirmVulns(taskIde) {
		if c := candidateFromPersisted(v, task); c != nil {
			persisted = append(persisted, c)
		}
	}
	cands := mergeTimeReconfirmCandidates(mem, persisted)
	if len(cands) == 0 {
		return
	}

	// 1. 补足 30 秒冷却（任务结束得早时才需要）
	newest := cands[0].HitAt
	for _, c := range cands[1:] {
		if c.HitAt.After(newest) {
			newest = c.HitAt
		}
	}
	if wait := time.Until(newest.Add(timeReconfirmDelay)); wait > 0 {
		waitSec := int(wait/time.Second) + 1
		conf.TaskInfo(taskIde, conf.LogOption{LangKey: "scan.TimeReconfirm-02"}, "", waitSec, len(cands))
		if !timeReconfirmSleep(taskIde, wait) {
			conf.TaskInfo(taskIde, conf.LogOption{LangKey: "scan.TimeReconfirm-03"}, "", len(cands))
			return
		}
	}

	// 2. 并发复验：命中保留已入库结果；干净未命中则请求控制器标记误报
	conf.TaskInfo(taskIde, conf.LogOption{LangKey: "scan.TimeReconfirm-04"}, "", len(cands))
	sem := make(chan struct{}, timeReconfirmWorkers)
	var wg sync.WaitGroup
	for _, cand := range cands {
		c := cand
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			if IsTaskStopped(taskIde) {
				return
			}
			hit, clean, err := c.verify()
			if err != nil {
				// 复验执行失败（网络/模板渲染等）：结果不可信，保留已入库结果，不误标
				conf.TaskWarn(taskIde, conf.LogOption{TargetUUID: c.TargetUUID, LangKey: "scan.TimeReconfirm-05"}, "",
					c.VulnName, c.URL, err)
				return
			}
			if hit {
				// 复验仍命中：已入库结果就是对的，保留；状态回写 passed，避免下次续扫重复复验
				sendTimeReconfirmState(c, "passed")
				conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: c.TargetUUID, LangKey: "scan.TimeReconfirm-07"}, "",
					c.VulnName, c.URL)
				return
			}
			if !clean {
				// 有请求步骤失败/被跳过：无法确认"真的不慢"，保留已入库结果（宁可不标误报）；
				// 状态回写 kept，避免每次续扫都重复复验同一条不可信结果。
				sendTimeReconfirmState(c, "kept")
				conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: c.TargetUUID, LangKey: "scan.TimeReconfirm-08"}, "",
					c.VulnName, c.URL)
				return
			}
			if err := markScanVulnFalsePositive(c); err != nil {
				conf.TaskWarn(taskIde, conf.LogOption{TargetUUID: c.TargetUUID, LangKey: "scan.TimeReconfirm-09"}, "",
					c.VulnName, c.URL, err)
				return
			}
			conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: c.TargetUUID, LangKey: "scan.TimeReconfirm-06"}, "",
				c.VulnName, c.URL)
		}()
	}
	wg.Wait()
}

// markScanVulnFalsePositive 复验干净未命中：请求控制器把该条已入库漏洞标记为误报。
// 控制器按 (TaskIde, VulnHash) 更新 CurrentRank="false"，并广播 GUI 刷新。
func markScanVulnFalsePositive(c *timeReconfirmCandidate) error {
	if conf.Call.SendTcpDataJson == nil {
		return fmt.Errorf("节点上报通道未初始化")
	}
	return conf.Call.SendTcpDataJson(nil, "scan", "MarkScanVulnFalsePositive", "", "",
		"MarkScanVulnFalsePositive", conf.ScanVulnFalsePositiveMark{
			TaskIde:  c.TaskIde,
			VulnHash: c.VulnHash,
			VulnName: c.VulnName,
			OldRank:  c.OldRank,
		})
}

// timeReconfirmSleep 等待 d，期间每 500ms 检查任务是否被停止/暂停；被停止返回 false。
func timeReconfirmSleep(taskIde string, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if IsTaskStopped(taskIde) {
			return false
		}
		remain := time.Until(deadline)
		if remain <= 0 {
			return true
		}
		if remain > 500*time.Millisecond {
			remain = 500 * time.Millisecond
		}
		time.Sleep(remain)
	}
}

// verify 用原模版 / 原流量包 / 原命中趟重建 Scanner 并重跑一次。
//
// 返回值：
//   - hit: 复验是否仍命中；
//   - clean: 本趟是否"干净跑完"（没有中止，且每个请求步骤都有响应）。
//     只有 hit=false 且 clean=true 才能认定"这次不慢了"，可以标记误报；
//     请求失败/执行条件跳过时结论不可信，必须保留已入库结果。
//   - err: 扫描器创建或执行阶段的致命错误。
func (c *timeReconfirmCandidate) verify() (hit bool, clean bool, err error) {
	// 值拷贝：ScannerOption 持有指针，局部变量会随 Scanner 一起存活；
	// 与原任务配置解耦，避免任务结束后 TaskRun 清理影响复验。
	form := c.Form
	flow := c.Flow

	hookRules := &conf.HookRules{Rules: make([]conf.HookList, 0)}
	DeepCopyHookRules(hookRules)

	scanner, err := NewScanner(ScannerOption{
		VulnForm:         &form,
		Flow:             &flow,
		HookRules:        hookRules,
		TaskIde:          c.TaskIde,
		UUID:             c.TargetUUID,
		Proxy:            c.Proxy,
		Timeout:          c.Timeout,
		MaxRetry:         c.MaxRetry,
		MaxResponseSize:  c.MaxRespSize,
		ScanSeed:         c.ScanSeed,
		MaxPayloads:      c.MaxPayloads,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true, // 复验不走上报链路，只取命中结果
	})
	if err != nil {
		return false, false, err
	}
	defer scanner.Close()

	// 模板级 OOB 变量（$oobDomain 等）：与正式 Run 保持一致（time 与 oob 混用的模版也能复验）
	scanner.initOobForRun()

	var reqNum int64
	hit, runErr, aborted := scanner.runOnePass(c.Pass, &reqNum)
	if runErr != nil {
		return false, false, runErr
	}
	if aborted {
		// 执行条件不满足 / 被全局过滤规则拦下 / 被取消：未完整执行，结论不可信
		return false, false, nil
	}

	// 每个请求步骤都应该留下快照；Response==nil 表示该步请求失败（超时/连接失败）。
	// 只要有一步失败，就不能把"没命中"当成"漏洞不存在"，否则一次网络抖动就会误标误报。
	if len(scanner.lastSnapshots) != len(form.RequestConfigs) {
		return hit, false, nil
	}
	for _, snap := range scanner.lastSnapshots {
		if snap.Response == nil {
			return hit, false, nil
		}
	}
	return hit, true, nil
}
