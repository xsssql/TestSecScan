package aiFun

// ============================================================================
// AiTaskReceiver.go AiAgent 任务接收器（2026-09-03 新增）
// ============================================================================
// 职责：
//   1. 定期向控制器拉取任务（每 30 秒）
//   2. 收到任务后识别场景（多URL/登录/验证码/单URL）
//   3. 根据场景选择提示词组
//   4. 拉取全部被动流量批次
//   5. 调用 Agent 引擎执行工作流
//   6. 提交结果回控制器
//
// 设计：
//   - 完全拉取模式：解决 AI 渗透速度远慢于扫描速度的问题
//   - 场景自动识别：基于被动流量特征（URL 数、登录表单、验证码）
//   - 解耦设计：场景识别与提示词组匹配分离，便于测试
// ============================================================================

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/AiAgent/aiAgent"
	conf "github.com/AiAgent/confType"
	"github.com/AiAgent/tool"
)

// AiTaskReceiver AI 任务接收器
type AiTaskReceiver struct {
	pendingTasks   []*conf.AiTaskPayload
	currentTask    *conf.AiTaskPayload
	trafficCursor  map[string]int
	mu             sync.Mutex
	stopCh         chan struct{}
	client         *AiFunClient
	bannedEnforcer *AiBannedEnforcer // 禁止技能强制器（2026-09-03 新增）

	// 流量批次同步（2026-09-03 修复异步同步 bug）
	batchMu      sync.Mutex
	batchCond    *sync.Cond
	pendingBatch map[string][]conf.TrafficPair // sessionId -> 等待被消费的批次

	// 用户提示队列（2026-09-04 新增）
	hintMu    sync.Mutex
	hintQueue map[string][]string // sessionId -> 待处理的提示队列（FIFO）
}

// taskReceiver 包级任务接收器实例（2026-09-04 新增）
// TCPData 分发通过该变量找到当前任务接收器；启动时由 main.go 注册。
var taskReceiver *AiTaskReceiver

// SetTaskReceiver 注册包级任务接收器（main.go 启动时调用）
func SetTaskReceiver(r *AiTaskReceiver) {
	taskReceiver = r
}

// BanBlock 工具调用禁止技能检查（2026-09-05 新增）
// 由 cmd/main.go 启动时注入 aiAgent.SetToolBlockChecker 全局生效：
//   - 手动任务（AiPentestTask）与拉模式任务（AiTaskPayload）共用本 receiver 的 enforcer
//   - enforcer 内置危险操作基线（删除/插入数据等）任何任务都拦截；
//     拉模式任务收到 payload 时在基线上叠加任务级禁止项（HandleTaskPayload 重载）
func (r *AiTaskReceiver) BanBlock(toolName, llmReason string) (bool, string) {
	return r.bannedEnforcer.Block(toolName, llmReason)
}

// NewAiTaskReceiver 创建任务接收器
func NewAiTaskReceiver(client *AiFunClient) *AiTaskReceiver {
	r := &AiTaskReceiver{
		trafficCursor:  make(map[string]int),
		stopCh:         make(chan struct{}),
		client:         client,
		bannedEnforcer: NewAiBannedEnforcer(), // 2026-09-03 新增
		pendingBatch:   make(map[string][]conf.TrafficPair),
		hintQueue:      make(map[string][]string), // 2026-09-04 新增：用户提示队列
	}
	// 初始化流量批次同步条件变量（2026-09-03 修复）
	r.batchCond = sync.NewCond(&r.batchMu)
	return r
}

// RunPullLoop 启动拉取循环（每 60 秒一次，2026-09-11 由 30s 调整：拉取兜底通道
// 与事件通道互补，60s 足够及时且减半轮询压力——与用户约定"空闲时定时 60 秒"）
// 由 main.go 在 TCP 客户端启动后调用，进程生命周期内常驻
func (r *AiTaskReceiver) RunPullLoop() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	// 注册发送函数（tool.SendTcpFrameFunc 由本 receiver 注入）
	tool.SendTcpFrameFunc = r.sendTcpFrame

	// 2026-09-10：拉取循环可见性——启动即打一条日志，之后每 10 分钟心跳一条。
	// 2026-09-11：RequestAiTask 已扩展任务级 AI 兜底——控制器发现「勾选 AI 渗透/
	// 代码审计 + 扫描完成 + 无任务级会话」的任务会经本通道直接下发 AiPentestTask，
	// 拉取不再只是遗留 ai_task 通道的空轮询。
	// 2026-09-12：详细日志模式每次拉取都打印（此前每 10 次一条，用户看不到轮询在跑）。
	conf.LogDebug(conf.LogOption{LangKey: "ai.AiTaskReceiver-01"}, "")
	cycle := 0
	for {
		select {
		case <-r.stopCh:
			return
		case <-ticker.C:
			// 2026-09-05 节点管理：被控制器停用时不再主动拉取工作流任务
			if !conf.GConf.Available.Load() {
				conf.LogDebug(conf.LogOption{LangKey: "aiFun.TaskReceiver-01"}, "")
				continue
			}
			cycle++
			// 详细模式每轮打印；精简模式每 10 次（约 10 分钟）一条心跳证明存活
			if conf.AiLogEnabled() {
				conf.LogDebug(conf.LogOption{LangKey: "aiFun.TaskReceiver-02"}, "", cycle)
			} else if cycle%10 == 0 {
				conf.LogDebug(conf.LogOption{LangKey: "ai.AiTaskReceiver-02"}, "")
			}
			r.requestTask()
		}
	}
}

// sendTcpFrame tool.SendTcpFrameFunc 的实际实现：走 AiFunClient 发送
func (r *AiTaskReceiver) sendTcpFrame(data *tool.TcpData) {
	if r.client == nil {
		return
	}
	var payload any
	if data.Data != nil {
		_ = json.Unmarshal(data.Data, &payload)
	}
	_ = r.client.SendTcpDataJson(nil, conf.AiChannel, data.Command2, "", "", data.Command2, payload)
}

// requestTask 向控制器请求任务
func (r *AiTaskReceiver) requestTask() {
	req := map[string]interface{}{
		"agentUUID": tool.GetAgentUUID(),
		"priority":  0,
		// 随行上报本地全局扫描过滤规则指纹（2026-09-21）：控制器比对不一致会在派发
		// 任务前先重传规则（即"每次任务扫描前的 hash 比对门禁"）。
		// 字段名 ScanFilterHash 与控制器 common.ScanFilterSyncCheck 逐字镜像。
		"ScanFilterHash": aiAgent.ScanFilterHash(),
	}
	data, _ := json.Marshal(req)
	tcp := &tool.TcpData{
		Command1: conf.AiChannel,
		Command2: conf.AiCmdRequestAiTask,
		Data:     data,
	}
	tool.SendTcpFrame(tcp)
}

// HandleTaskPayload 处理控制器下发的任务负载（由 TcpData 收到响应时回调）
// 在 aiFun/TCPData.go 的 TcpData 分发函数中注册路由后调用
func (r *AiTaskReceiver) HandleTaskPayload(payload *conf.AiTaskPayload) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if payload == nil || payload.SessionId == "" {
		return // 空响应，无任务
	}

	payload.TrafficBatchSeq = 0
	r.currentTask = payload
	r.trafficCursor[payload.SessionId] = 0

	// 加载禁止技能列表：每次新任务都重载 enforcer，避免上一个任务的禁止项遗留到当前任务。
	// 2026-09-05 起 LoadFromPayload 总是安装内置危险操作基线，任务下发清单叠加在基线之上。
	// 检查器已由 cmd/main.go 启动时全局注入（aiAgent.SetToolBlockChecker(taskReceiver.BanBlock)），
	// 手动任务（AiPentestTask）与拉模式任务共用同一 enforcer，此处不再重复注入。
	r.bannedEnforcer.Clear()
	r.bannedEnforcer.LoadFromPayload(payload)

	// 启动工作流处理（异步）
	go r.processWorkflow(payload)
}

// processWorkflow 处理完整工作流：场景识别 → 提示词选择 → 拉取流量 → 执行 → 提交
func (r *AiTaskReceiver) processWorkflow(payload *conf.AiTaskPayload) {
	sessionId := payload.SessionId

	// 1. 场景识别
	scenario := r.detectScenario(payload.TrafficBatchData)

	// 2. 选择提示词组
	promptGroup := r.selectPromptGroup(scenario, payload.WorkflowPromptGroups)

	// 3. 拉取剩余流量批次
	allTraffic := append([]conf.TrafficPair{}, payload.TrafficBatchData...)
	for r.hasMoreTraffic(sessionId, payload.PassiveTrafficTotal) {
		nextBatch := r.fetchNextBatch(sessionId)
		allTraffic = append(allTraffic, nextBatch...)
	}

	// 4. 报告进度
	r.reportProgress(sessionId, 2, "traffic_analysis", "running", fmt.Sprintf("已拉取全部 %d 条流量，开始分析", len(allTraffic)))

	// 5. 检查并消费积压的用户提示（工作流开始前的一次性清空，防止遗漏）
	// 2026-09-04 新增：确保用户在任务开始前发送的提示不被遗漏
	for r.HasPendingHint(sessionId) {
		hint := r.GetNextHint(sessionId)
		r.processUserHint(sessionId, hint, 0)
	}

	// 6. 调用 Agent 引擎执行（executeWorkflow 内部按步骤检查提示队列）
	result := r.executeWorkflow(payload, scenario, promptGroup, allTraffic)

	// 7. 提交结果
	r.submitResult(result)
}

// detectScenario 场景识别（基于被动流量特征）
func (r *AiTaskReceiver) detectScenario(traffic []conf.TrafficPair) string {
	urlSet := make(map[string]bool)
	hasLogin := false
	hasCaptcha := false

	for _, t := range traffic {
		if u := extractHost(t.Url); u != "" {
			urlSet[u] = true
		}
		body := strings.ToLower(t.Response)
		if containsAny(body, []string{"password", "登录", "login", "signin"}) {
			hasLogin = true
		}
		if containsAny(body, []string{"captcha", "验证码", "recaptcha", "verification code"}) {
			hasCaptcha = true
		}
	}

	// 按优先级判断
	if hasCaptcha {
		return "captcha_handling"
	}
	if hasLogin {
		return "login_brute"
	}
	if len(urlSet) >= 5 {
		return "multi_url_analysis"
	}
	if len(urlSet) > 1 {
		return "auto_crawl"
	}
	return "single_vuln_verify"
}

// selectPromptGroup 根据场景选择提示词组
func (r *AiTaskReceiver) selectPromptGroup(scenario string, groups []conf.AiPromptGroup) *conf.AiPromptGroup {
	for i := range groups {
		if groups[i].Name == scenario && groups[i].Enabled {
			return &groups[i]
		}
	}
	for i := range groups {
		if groups[i].Enabled {
			return &groups[i]
		}
	}
	if len(groups) > 0 {
		return &groups[0]
	}
	return nil
}

// hasMoreTraffic 检查是否还有更多流量批次
// trafficTotal 为控制器返回的总数，cursor 为已拉取批次计数
func (r *AiTaskReceiver) hasMoreTraffic(sessionId string, trafficTotal int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cursor := r.trafficCursor[sessionId]
	// 每批 500 条，首批由 payload 自带
	estimatedBatches := (trafficTotal + 499) / 500
	return cursor+1 < estimatedBatches && trafficTotal > 0
}

// fetchNextBatch 同步等待下一个流量批次（2026-09-03 修复异步同步 bug）
// 通过 sync.Cond 实现阻塞等待，HandleTrafficBatch 收到响应后通过 Signal 唤醒。
// 60 秒超时防止永久等待。
func (r *AiTaskReceiver) fetchNextBatch(sessionId string) []conf.TrafficPair {
	// 提取 seq 并推进 cursor
	r.mu.Lock()
	seq := r.trafficCursor[sessionId]
	r.trafficCursor[sessionId] = seq + 1
	r.mu.Unlock()

	// 发送拉取请求
	req := map[string]interface{}{
		"sessionId": sessionId,
		"batchSeq":  seq,
		"batchSize": 500,
	}
	data, _ := json.Marshal(req)
	tcp := &tool.TcpData{
		Command1: conf.AiChannel,
		Command2: conf.AiCmdFetchTrafficBatch,
		Data:     data,
	}
	tool.SendTcpFrame(tcp)

	// 同步等待响应（最多 60 秒）
	r.batchMu.Lock()
	defer r.batchMu.Unlock()

	timeout := time.After(60 * time.Second)
	for len(r.pendingBatch[sessionId]) == 0 {
		// 使用 goroutine 监听，等待 timeout 时 Broadcast 唤醒
		// 这里用 select 不可行（Cond.Wait 不接受超时），所以用 time.AfterFunc
		var timedOut bool
		timer := time.AfterFunc(60*time.Second, func() {
			r.batchMu.Lock()
			timedOut = true
			r.batchCond.Broadcast()
			r.batchMu.Unlock()
		})
		_ = timeout // 保留 time.After 用于文档/参考

		r.batchCond.Wait()

		// 等待返回后停止 timer，并检查是否超时
		timer.Stop()
		if timedOut {
			conf.LogDebug(conf.LogOption{LangKey: "ai.AiTaskReceiver-03"}, "", sessionId, seq)
			return nil
		}

		if len(r.pendingBatch[sessionId]) == 0 {
			// 被 spurious wakeup 唤醒且未超时，继续等待
			continue
		}
		break
	}

	batch := r.pendingBatch[sessionId]
	r.pendingBatch[sessionId] = nil
	return batch
}

// HandleTrafficBatch 处理控制器返回的流量批次（由 TcpData 收到响应时回调）
// 2026-09-03 修复：收到批次后通过 batchCond.Signal 唤醒 fetchNextBatch 的等待者
func (r *AiTaskReceiver) HandleTrafficBatch(sessionId string, batch []conf.TrafficPair) {
	// 当前简化实现：批次数据直接追加到 currentTask（实际应由独立缓冲管理）
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.currentTask != nil && r.currentTask.SessionId == sessionId {
		r.currentTask.TrafficBatchData = append(r.currentTask.TrafficBatchData, batch...)
	}

	// 唤醒 fetchNextBatch 中等待该 sessionId 批次的调用者
	r.batchMu.Lock()
	r.pendingBatch[sessionId] = batch
	r.batchCond.Signal()
	r.batchMu.Unlock()
}

// HandleSendUserHint 处理用户发送的引导提示（2026-09-04 新增）
// 控制器在用户于 GUI 输入引导语后下发，按 sessionId 追加到队列等待工作流消费。
// 队列按 FIFO 顺序消费，GetNextHint 取队首并弹出。
func (r *AiTaskReceiver) HandleSendUserHint(payload []byte) error {
	var req conf.AiUserHintRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return fmt.Errorf("invalid hint payload: %w", err)
	}
	if req.SessionId == "" || req.Hint == "" {
		return fmt.Errorf("session or hint empty")
	}

	r.hintMu.Lock()
	r.hintQueue[req.SessionId] = append(r.hintQueue[req.SessionId], req.Hint)
	r.hintMu.Unlock()

	fmt.Printf("[UserHint] session=%s hint=%s\n", req.SessionId, req.Hint)
	return nil
}

// GetNextHint 取出指定 sessionId 队首的提示（2026-09-04 新增）
// 无提示返回空字符串；调用方需自行判断。
func (r *AiTaskReceiver) GetNextHint(sessionId string) string {
	r.hintMu.Lock()
	defer r.hintMu.Unlock()

	queue := r.hintQueue[sessionId]
	if len(queue) == 0 {
		return ""
	}
	hint := queue[0]
	r.hintQueue[sessionId] = queue[1:]
	return hint
}

// HasPendingHint 检查指定 sessionId 是否有待处理的提示（2026-09-04 新增）
func (r *AiTaskReceiver) HasPendingHint(sessionId string) bool {
	r.hintMu.Lock()
	defer r.hintMu.Unlock()
	return len(r.hintQueue[sessionId]) > 0
}

// processUserHint 将用户提示应用到工作流上下文（2026-09-04 新增）
// 提示语义示例：
//   - "继续深入测试这个接口" → AI 继续探测
//   - "忽略这个发现"           → AI 跳过
//   - "重点关注认证相关"       → AI 调整策略
//
// 当前实现：写入工作流日志；后续可扩展为：注入 LLM 的 system prompt 或追加 user 消息。
func (r *AiTaskReceiver) processUserHint(sessionId, hint string, step int) {
	fmt.Printf("[UserHint] session=%s step=%d applied: %s\n", sessionId, step, hint)
	// TODO: 将提示追加到 LLM 的 system prompt 中（影响下一步 LLM 调用的 prompt 上下文）
	// 当前仅记录日志：让用户从控制台/日志能追踪提示已被工作流处理
}

// executeWorkflow 调用 Agent 引擎执行工作流
// 2026-09-04 新增：在每一步执行前检查用户提示队列，提示内容会注入到 AI 决策上下文
func (r *AiTaskReceiver) executeWorkflow(payload *conf.AiTaskPayload, scenario string, promptGroup *conf.AiPromptGroup, traffic []conf.TrafficPair) *conf.AiWorkflowResult {
	result := &conf.AiWorkflowResult{
		SessionId:          payload.SessionId,
		DetectedScenario:   scenario,
		ScenarioConfidence: 0.9,
		ExecutiveSummary:   fmt.Sprintf("已分析 %d 条流量，识别场景：%s", len(traffic), scenario),
		Recommendations:    []string{},
		KeyFindings:        []conf.KeyFinding{},
	}

	if promptGroup != nil {
		result.WorkflowReport = "## 使用的提示词组\n\n" + promptGroup.Name + "\n\n## 场景分析\n\n" + scenario
	}

	// 禁止技能报告（2026-09-03 新增）：随工作流结果上送控制器 / GUI，
	// 让用户看到本次任务的禁止项清单与拦截记录
	if r.bannedEnforcer != nil {
		result.BannedSkillsReport = r.bannedEnforcer.GetReport()
	}

	// 步骤化执行：每步前消费用户提示队列，让提示影响后续 AI 决策（2026-09-04 新增）
	// 当前 executeWorkflow 是占位实现（同步返回 result），但已挂上提示检查钩子，
	// 待后续接入真实 LLM 步骤循环时，processUserHint 可直接挂入每步的 prompt 上下文。
	sessionId := payload.SessionId
	for step := 1; step <= 1; step++ {
		// 每步执行前清空积压的提示
		for r.HasPendingHint(sessionId) {
			hint := r.GetNextHint(sessionId)
			if hint != "" {
				fmt.Printf("[Workflow] session=%s step=%d processing hint: %s\n", sessionId, step, hint)
				r.processUserHint(sessionId, hint, step)
			}
		}
		// 真正的 AI 执行（占位）：当接入真实 Agent 引擎后，此处应替换为 LLM 步骤调用
	}

	return result
}

// submitResult 提交工作流结果到控制器
func (r *AiTaskReceiver) submitResult(result *conf.AiWorkflowResult) {
	data, _ := json.Marshal(result)
	tcp := &tool.TcpData{
		Command1: conf.AiChannel,
		Command2: conf.AiCmdSubmitAiResult,
		Data:     data,
	}
	tool.SendTcpFrame(tcp)
}

// reportProgress 报告任务进度到控制器
func (r *AiTaskReceiver) reportProgress(sessionId string, step int, name, status, message string) {
	progress := map[string]interface{}{
		"sessionId": sessionId,
		"flowStep":  step,
		"flowName":  name,
		"status":    status,
		"message":   message,
	}
	data, _ := json.Marshal(progress)
	tcp := &tool.TcpData{
		Command1: conf.AiChannel,
		Command2: conf.AiCmdUpdateAiTaskProgress,
		Data:     data,
	}
	tool.SendTcpFrame(tcp)
}

// Stop 停止接收器
func (r *AiTaskReceiver) Stop() {
	close(r.stopCh)
}

// ============================================================================
// 辅助函数
// ============================================================================

// extractHost 从 URL 提取 host
func extractHost(rawUrl string) string {
	if idx := strings.Index(rawUrl, "://"); idx > 0 {
		rest := rawUrl[idx+3:]
		if idx2 := strings.Index(rest, "/"); idx2 > 0 {
			return rest[:idx2]
		}
		return rest
	}
	return ""
}

// containsAny 判断字符串是否包含任一关键词
func containsAny(s string, keywords []string) bool {
	for _, k := range keywords {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

func init() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
}
