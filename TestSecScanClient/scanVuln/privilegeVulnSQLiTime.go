package scanVuln

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// SQL 注入-时间盲注检测（vuln-000012，2026-09-10 强化：多延时档逐档确认）
// ============================================================
// 检测思路（时间型盲注标准检测法，候选缓存 + 延时复测 + 多档位证明）：
//   1. 每次扫描随机生成 ≥3 个不同的延时档位（每次都在 2-8 秒之间随机取值）；
//   2. 对每个延时档构造数据库延时 payload（SLEEP/pg_sleep/WAITFOR DELAY/sleep，
//      秒数取档位值，覆盖 MySQL/PostgreSQL/MSSQL），逐参数点检测：
//      耗时显著超过「基线 + 档位延时×75%」记为该档候选（先缓存，不立即判定）；
//   3. 全部参数点检测完成后等待 confirmDelay（默认 10s，等服务器从检测负载中恢复）
//      再逐候选复测，复测仍明显慢于基线才确认该档命中——排除"扫描导致网站变慢"的误报；
//   4. **至少 3 个不同延时档位复测确认**才判定时间盲注：单档命中可能巧合（网站抖动），
//      多个随机档位的耗时都与请求的延时强相关，才能证明延时由注入 payload 控制；
//   5. 命中后把确认命中的延时 payload 写入高亮数据（GUI 请求包金黄高亮），
//      匹配公式记录基线耗时与确认的档位清单。

// sqliTimeCandidate 时间盲注候选（先缓存，延时复测确认）
type sqliTimeCandidate struct {
	target  *sqliTarget
	payload string        // 完整注入值（原值+延时payload）
	delay   int           // 请求的延时秒数（2-8 随机档位）
	elapsed time.Duration // 首次检测到的耗时
}

// sqliTimeDelayTiers 生成 n 个互不相同的随机延时档位（秒，取值范围 [2,8]）
func sqliTimeDelayTiers(n int) []int {
	tiers := make([]int, 0, n)
	seen := make(map[int]bool)
	for len(tiers) < n && len(seen) < 7 { // 2..8 共 7 个取值，防死循环
		d := rand.Intn(7) + 2 // [2,8]
		if seen[d] {
			continue
		}
		seen[d] = true
		tiers = append(tiers, d)
	}
	return tiers
}

// sqliTimePayloadSuffixes 构造指定延时秒数的时间盲注 payload 后缀（覆盖 MySQL/PostgreSQL/MSSQL）
func sqliTimePayloadSuffixes(delaySec int) []string {
	d := strconv.Itoa(delaySec)
	return []string{
		" AND SLEEP(" + d + ")-- -", "' AND SLEEP(" + d + ")-- -",
		" AND pg_sleep(" + d + ")-- -", "' AND pg_sleep(" + d + ")-- -",
		"; WAITFOR DELAY '0:0:" + d + "'--", "' WAITFOR DELAY '0:0:" + d + "'--",
		" AND sleep(" + d + ")#",
	}
}

// sqliTimeBlindScan vuln-000012 SQL 时间盲注检测入口
func (s *Scanner) sqliTimeBlindScan() (int64, bool) {
	ps := s.sqliPayloadSet()

	// 1. 构造基础请求
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}

	// 2. 提取可注入参数点
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-01"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	// 3. 建立基线请求（记录原始响应耗时），供延时对比
	baselineStart := time.Now()
	baselineResp, _ := s.sqliRequest(baseReq)
	baselineTime := time.Since(baselineStart)
	if baselineResp == nil {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-07"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}
	conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-08"}, "",
		s.baseURL, len(baselineResp.Body), baselineTime.Milliseconds())

	// 4. 随机延时档位：至少 3 个不同延时（2-8 秒随机），穷尽模式 4 档
	tierCount := 3
	if s.opt.ScanSeed >= 5 {
		tierCount = 4
	}
	tiers := sqliTimeDelayTiers(tierCount)

	// 5. 逐参数点 × 逐延时档候选检测（先缓存，不立即判定；单档命中即换下一档）
	var timeCandidates []*sqliTimeCandidate
	for _, t := range targets {
		if s.isClosed.Load() {
			break
		}
		paramName := t.ParamType + ":" + strings.Join(t.ParamPath, ".")
		for _, delaySec := range tiers {
			if s.isClosed.Load() {
				break
			}
			if cand := s.detectSqliTimeBasedCandidate(baseReq, t, delaySec, baselineTime); cand != nil {
				timeCandidates = append(timeCandidates, cand)
				conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-09"}, "",
					s.baseURL, paramName, delaySec, cand.elapsed.Milliseconds())
			}
		}
	}

	// 6. 统计候选覆盖的不同档位数——不足 3 档不足以证明（直接不判定，省去复测等待）
	tierHit := make(map[int]bool)
	for _, cand := range timeCandidates {
		tierHit[cand.delay] = true
	}
	found := false
	if len(tierHit) >= 3 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-03"}, "",
			len(timeCandidates), int(ps.confirmDelay.Seconds()))
		// 等待服务器恢复（大量检测可能临时拖慢网站），任务取消时直接退出
		select {
		case <-time.After(ps.confirmDelay):
		case <-s.ctx.Done():
			return s.privReqNum, false
		}
		confirmed := s.reconfirmTimeBased(baseReq, baselineTime, timeCandidates)
		confirmedTiers := make(map[int]bool)
		for _, cand := range confirmed {
			confirmedTiers[cand.delay] = true
			// 命中关键字 = 确认命中的延时 payload（请求包金黄高亮）
			s.addPrivHitKeyword(cand.payload)
		}
		if len(confirmedTiers) >= 3 {
			found = true
			delays := make([]string, 0, len(confirmedTiers))
			for d := range confirmedTiers {
				delays = append(delays, strconv.Itoa(d)+"s")
			}
			sort.Strings(delays)
			s.privHitMatchRule = fmt.Sprintf("SQL时间盲注：%d 个不同随机延时档（%s）的 payload 均使响应耗时与请求档位强相关（基线 %d ms），延时复测确认排除误报",
				len(confirmedTiers), strings.Join(delays, "/"), baselineTime.Milliseconds())
			conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-02"}, "",
				s.baseURL, "时间盲注(复测确认)", s.privReqNum)
		} else {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-10"}, "",
				s.baseURL, len(timeCandidates))
		}
	}
	return s.privReqNum, found
}

// detectSqliTimeBasedCandidate 单参数点 × 单延时档候选检测（先缓存，延时复测）
// 命中条件：耗时 > 基线 + 档位延时×75%——注入的延时函数生效时，耗时必然接近档位值，
// 阈值取 75% 容忍网络/服务器抖动（档位越大阈值越高，天然过滤小幅抖动）。
func (s *Scanner) detectSqliTimeBasedCandidate(baseReq *T.HttpRequest, t *sqliTarget, delaySec int, baselineTime time.Duration) *sqliTimeCandidate {
	orig := t.ParamValue
	threshold := baselineTime + time.Duration(delaySec)*time.Second*3/4
	for _, suffix := range sqliTimePayloadSuffixes(delaySec) {
		if s.isClosed.Load() {
			return nil
		}
		req := s.buildInjectedReq(baseReq, t, orig+suffix)
		resp, elapsed := s.sqliRequest(req)
		if resp == nil {
			continue
		}
		if elapsed > threshold {
			return &sqliTimeCandidate{target: t, payload: orig + suffix, delay: delaySec, elapsed: elapsed}
		}
	}
	return nil
}

// reconfirmTimeBased 延时后复测候选，复测仍明显慢于基线的候选才算确认（返回确认清单）
func (s *Scanner) reconfirmTimeBased(baseReq *T.HttpRequest, baselineTime time.Duration, candidates []*sqliTimeCandidate) []*sqliTimeCandidate {
	confirmed := make([]*sqliTimeCandidate, 0)
	for _, cand := range candidates {
		if s.isClosed.Load() {
			break
		}
		req := s.buildInjectedReq(baseReq, cand.target, cand.payload)
		resp, elapsed := s.sqliRequest(req)
		if resp == nil {
			continue
		}
		// 复测仍达到「基线 + 档位延时×75%」→ 确认该档
		if elapsed > baselineTime+time.Duration(cand.delay)*time.Second*3/4 {
			confirmed = append(confirmed, cand)
		}
	}
	return confirmed
}
