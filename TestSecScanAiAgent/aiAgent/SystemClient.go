package aiAgent

// ============================================================
// SystemClient —— AiAgent→控制器系统融合查询客户端（2026-09-01）
// ============================================================
// AI 渗透代理通过本模块向控制器发起系统融合查询（漏洞列表/明细/扫描节点列表/
// 调扫描节点验证/审计规则）。
//
// 设计原则：复用已有的 oobSendRequest 长连接挂起-应答框架（见 OobClient.go），
// 不再独立维护 reqID↔channel 挂起表——reqID 由 oobSendRequest 内部管理，
// 控制器应答时 Command4=reqID 回传，OobClient.ResolveOobResponse 自动唤醒。
//
// 与 OOB/POC 工具的关键差异：
//   - oobSendRequest 内部用 sync.Map-style waiter + timeout channel；
//   - 本客户端做的是业务层封装：序列化 AiSystemQuery → 调 oobSendRequest →
//     反序列化 AiSystemQueryResult，零状态。
// ============================================================

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// systemSendQuery 向控制器发起系统融合查询，同步等待结果。
// 该函数直接复用 oobSendRequest 框架（其内部已挂起 30 秒），并由本函数反序列化
// AiSystemQueryResult。如果控制器侧不支持本 Type，会返回 Success=false。
func systemSendQuery(queryType string, params map[string]any) (conf.AiSystemQueryResult, error) {
	return systemSendQueryTimeout(queryType, params, 0)
}

// systemSendQueryTimeout 与 systemSendQuery 相同，但可指定等待时长（2026-09-17 新增）。
//
// 用途：内置漏洞检测要等扫描节点真跑一遍（数秒到一两分钟），默认 30s 会先超时——
// 模型看到"等待控制器应答超时"会误判成检测失败。timeout<=0 时回退默认值。
func systemSendQueryTimeout(queryType string, params map[string]any, timeout time.Duration) (conf.AiSystemQueryResult, error) {
	queryType = strings.TrimSpace(queryType)
	if queryType == "" {
		return conf.AiSystemQueryResult{Success: false, Error: "查询类型不能为空"}, nil
	}

	// 1. 序列化 AiSystemQuery 载荷
	payload, err := json.Marshal(conf.AiSystemQuery{
		Type:   queryType,
		Params: params,
	})
	if err != nil {
		return conf.AiSystemQueryResult{Success: false, Error: "序列化 AiSystemQuery 失败: " + err.Error()}, nil
	}

	// 2. 复用 OOB 挂起框架发送并等待应答：控制器按 reqID 唤醒，不要求同一次调用栈内返回，
	//    故控制器侧可以"异步执行 + 异步应答"（见 dispatch/AiBuiltinDetect.go 的说明）。
	raw, err := oobSendRequestTimeout(conf.AiCmdSystemQuery, string(payload), timeout)
	if err != nil {
		return conf.AiSystemQueryResult{Success: false, Error: "系统查询请求失败: " + err.Error()}, nil
	}

	// 3. 反序列化应答
	var resp conf.AiSystemQueryResult
	if err := json.Unmarshal(raw, &resp); err != nil {
		return conf.AiSystemQueryResult{Success: false, Error: "反序列化 AiSystemQueryResult 失败: " + err.Error()}, nil
	}
	if !resp.Success {
		// 控制器侧已经填好 Error 字段
		return resp, nil
	}
	if resp.Result == nil {
		return conf.AiSystemQueryResult{Success: false, Error: fmt.Sprintf("系统查询 %s 控制器返回空 Result", queryType)}, nil
	}
	return resp, nil
}
