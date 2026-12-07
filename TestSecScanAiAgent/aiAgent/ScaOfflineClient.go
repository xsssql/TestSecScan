package aiAgent

// ============================================================================
// ScaOfflineClient.go —— SCA 离线库客户端（经控制器查询，2026-10-24）
// ============================================================================
// 解决什么问题：内网部署下 AiAgent 无法直连 OSV 漏洞库，依赖成分分析（SCA）整个
// 维度空白。开关 AuditScaOfflineCache 打开后，SCA 的漏洞查询改为：
//
//	AiAgent（组件清单）→ 控制器 AiScaQuery → 查本地离线库 CtlConfig/sca →
//	回漏洞详情原文 → AiAgent 本地做版本区间匹配（sca.NewRawResolver 内置）→
//	库未命中的组件由 sca.Scan 走在线兜底（有网时）。
//
// 链路上只有"控制器↔AiAgent"一条内网 TCP；控制器同时把组件名沉淀进库，
// 每日同步会拉取这些组件的全部漏洞——"用过一次、离线永久可用"。
//
// 请求-应答模型与 OobClient 完全同源：发起时注册 pending chan（reqID 经 Command3Str
// 携带），控制器应答（AiScaQueryResult）由 aiFun.TCPData 分发到 ResolveScaResponse
// 唤醒等待者。协议结构镜像控制器 config.AiScaQueryReq/Resp（改动需两侧同改）。
// ============================================================================

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/AiAgent/aiAgent/codeaudit/sca"
	conf "github.com/AiAgent/confType"
)

const (
	// scaQueryTimeout 单次离线库查询超时（含控制器查库 + 本地 TCP 往返；查库是纯文件读，
	// 但 500 组件的详情回传可能数 MB，给足余量）
	scaQueryTimeout = 60 * time.Second
)

var (
	scaMu      sync.Mutex
	scaWaiters = make(map[string]chan []byte) // reqID → waiter
	scaReqSeq  uint64
)

// scaSendRequest 发送离线库查询并等待应答（同步阻塞；OobClient 同款模型）
func scaSendRequest(command string, payload any) ([]byte, error) {
	if conf.Call.SendTcpDataJson == nil {
		return nil, fmt.Errorf("TCP 通道未初始化")
	}
	scaMu.Lock()
	scaReqSeq++
	reqID := fmt.Sprintf("sca-%d-%d", time.Now().UnixNano(), scaReqSeq)
	ch := make(chan []byte, 1)
	scaWaiters[reqID] = ch
	scaMu.Unlock()

	defer func() {
		scaMu.Lock()
		delete(scaWaiters, reqID)
		scaMu.Unlock()
	}()

	if err := conf.Call.SendTcpDataJson(nil, conf.AiChannel, command, reqID, "", command, payload); err != nil {
		return nil, fmt.Errorf("发送 %s 失败: %w", command, err)
	}
	select {
	case data := <-ch:
		return data, nil
	case <-time.After(scaQueryTimeout):
		return nil, fmt.Errorf("%s 等待控制器应答超时（%d 秒）", command, int(scaQueryTimeout.Seconds()))
	}
}

// ResolveScaResponse 控制器应答入口（aiFun.TCPData 分发调用；reqID=Command3Str 回传值）
func ResolveScaResponse(reqID string, data []byte) {
	scaMu.Lock()
	ch, ok := scaWaiters[reqID]
	scaMu.Unlock()
	if ok && ch != nil {
		select {
		case ch <- data:
		default:
		}
	}
}

// scaLookupComponents ScaQuery 协议的传输实现：组件清单 → 各组件的库内漏洞详情原文。
// 与 sca.NewRawResolver 的 lookup 契约一致：同序返回，nil = 库未命中。
func scaLookupComponents(ctx context.Context, comps []sca.Component) ([][]json.RawMessage, error) {
	if len(comps) == 0 {
		return nil, nil
	}
	req := conf.AiScaQueryReq{Components: make([]conf.AiScaQueryComp, 0, len(comps))}
	for _, c := range comps {
		req.Components = append(req.Components, conf.AiScaQueryComp{
			Ecosystem: c.Ecosystem, Name: c.Name, Version: c.Version,
		})
	}
	data, err := scaSendRequest(conf.AiCmdScaQuery, req)
	if err != nil {
		return nil, err
	}
	var resp conf.AiScaQueryResp
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("SCA 离线库应答解析失败: %w", err)
	}
	if !resp.Success {
		return nil, fmt.Errorf("%s", resp.Error)
	}
	out := make([][]json.RawMessage, len(comps))
	for _, h := range resp.Hits {
		if h.Idx < 0 || h.Idx >= len(out) {
			continue
		}
		if len(h.Vulns) > 0 {
			out[h.Idx] = h.Vulns
		}
	}
	// Truncated（响应超限截断）时未返回的组件视为未命中——由 Scan 在线兜底，不在此报错
	return out, nil
}

// newScaOfflineResolver 构造离线库 Resolver（audit_sca.go 在开关打开时挂到 sca.Options）
func newScaOfflineResolver() sca.Resolver {
	return sca.NewRawResolver(scaLookupComponents)
}
