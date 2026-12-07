package aiFun

import (
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/tcpsec"
	T "github.com/xsssql/tools/tools"
)

// restartRequested 控制器下发软重启（ctrlRestartNode）时置位：重连等待缩短为 1 秒（2026-09-05）
var restartRequested atomic.Bool

// tcpClient 当前 TCP 客户端实例（main.go SetClient 注入；ctrlRestartNode 处理器用它断开连接触发重连）
var tcpClient *AiFunClient

// SetClient 注入 TCP 客户端实例（main.go 启动时调用一次）
func SetClient(c *AiFunClient) {
	tcpClient = c
}

// ============================================================================
// TcpClient —— AiAgent 与控制器之间的 TCP 通信客户端
// ============================================================================
// 协议与扫描节点（TestSecScanClient/scanFun/TcpClient.go）完全一致：
//   帧格式：12 字节头（8 字节密文长度 BigEndian + 4 字节 CRC32）+ AES-GCM 密文体
//   明文体：UUID<!|!>一级指令<!|!>二级指令<!|!>目标UUID<!|!>回信UUID<!|!>来源<!|!>JSON数据<!|!>
//   来源段固定填 "3"（AiAgent），控制器按该值把消息路由到任务队列。
//   断线 30 秒自动重连；心跳每 60 秒发送随机串，控制器原样回显，连续 4 次未收到回显主动断线。
// ============================================================================

// LTcp 全局状态锁（保护 conf.GConf 中 TCP 相关字段）
var LTcp sync.Mutex

// tcpWriteMutex TCP 写锁：帧的 header 与 body 必须连续写入，多协程并发写会交织导致对端拆包错乱
var tcpWriteMutex sync.Mutex

// AiFunClient AiAgent TCP 客户端服务（方法集挂在结构体上，与扫描节点 ScanFunClient 风格一致）
type AiFunClient struct{}

// StartTcp 主连接循环：连接控制器 → 注册 → 收包 → 断线后 30 秒重连，永不返回

// reconnectWaitFor 断线重连等待：控制器软重启回退时缩短为 1 秒（2026-09-06 修正：
// 旗标在真正睡眠前消费，而不是循环顶部——避免先睡满 30 秒再重连）
func reconnectWaitFor(reconnSec int) {
	if restartRequested.Swap(false) {
		time.Sleep(1 * time.Second)
	} else {
		time.Sleep(time.Duration(reconnSec) * time.Second)
	}
}

// GetTcpConn 获取当前控制器连接句柄（可能为 nil，调用方需判空）
func (fun *AiFunClient) GetTcpConn() net.Conn {
	LTcp.Lock()
	defer LTcp.Unlock()
	return conf.GConf.TcpConn
}

// handleConnection 收包循环：读帧 → CRC 校验 → AES 解密 → 拆 7 段 → 交给业务分发

// TcpServerReceivedData 收到完整解密明文后拆 7 段并分发
// 与扫描节点 scanFun/TCPData.go 的同名函数同构。
func (fun *AiFunClient) TcpServerReceivedData(conn net.Conn, data []byte) {
	tcpData := ParseTcpData(data)
	if tcpData == nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TcpClient-14"}, "", T.ToStr(data))
		return
	}
	tcpData.TcpNet = conn
	fun.TcpData(conn, *tcpData)
}

// ParseTcpData 拆 7 段 <!|!> 明文为 TcpDataType（不完整返回 nil）
// 独立成函数便于单元测试。
func ParseTcpData(data []byte) *conf.TcpDataType {
	parts := splitTcpFrame(data)
	if parts == nil {
		return nil
	}

	var tcpData conf.TcpDataType
	tcpData.UUID = parts[0]
	tcpData.Command1Str = parts[1]
	tcpData.Command2Str = parts[2]
	tcpData.Command3Str = parts[3]
	tcpData.Command4Str = parts[4]
	tcpData.Source = parts[5]
	tcpData.Data = []byte(parts[6])

	// 解析 Data 段 JSON 的 {"CommandA","Data"} 二层封装
	commandA, _ := T.JsonGetByPath(tcpData.Data, "CommandA", false)
	tcpData.JsonCommandAndData.CommandA = T.ToStr(commandA)
	tcpData.JsonCommandAndData.Data, _ = T.JsonGetByPath(tcpData.Data, "Data", true)

	return &tcpData
}

// splitTcpFrame 按 <!|!> 分隔符拆分为 7 段（不足 7 段返回 nil）
func splitTcpFrame(data []byte) []string {
	const sep = "<!|!>"
	var parts []string
	start := 0
	for i := 0; i <= len(data)-len(sep); {
		if string(data[i:i+len(sep)]) == sep {
			parts = append(parts, string(data[start:i]))
			start = i + len(sep)
			i = start
		} else {
			i++
		}
	}
	parts = append(parts, string(data[start:]))
	if len(parts) < 7 {
		return nil
	}
	return parts
}

// HeartbeatLoop 心跳协程：每 60 秒发送随机串，控制器原样回显；
// 连续 4 次比对不一致（说明链路半开/对端假死）主动断线触发重连。
func (fun *AiFunClient) HeartbeatLoop() {
	LTcp.Lock()
	running := conf.GConf.HeartFunIsItRunning
	LTcp.Unlock()
	if running {
		return // 已有心跳协程在运行，不重复启动
	}
	LTcp.Lock()
	conf.GConf.HeartFunIsItRunning = true
	LTcp.Unlock()

	// 先等连接确认，避免在未连通时空转
	for i := 0; i < 30; i++ {
		LTcp.Lock()
		ok := conf.GConf.TcpCoonOK
		LTcp.Unlock()
		if ok {
			break
		}
		time.Sleep(2 * time.Second)
	}

	for {
		heartStr := T.RandStr(1, 8) //随机心跳串
		_ = fun.SendTcpData(nil, "HeartBeat", "Ping", "", "", []byte(heartStr))
		time.Sleep(60 * time.Second)

		LTcp.Lock()
		if conf.GConf.HeartServerData == heartStr {
			conf.GConf.HeartbeatNum = 0 // 收到正确回显，重置异常计数
		} else {
			conf.GConf.HeartbeatNum++
			if conf.GConf.HeartbeatNum > 4 {
				conf.GConf.HeartbeatNum = 0
				conf.GConf.HeartFunIsItRunning = false // 即将断线，允许重连后重新启动心跳
				conn := conf.GConf.TcpConn
				LTcp.Unlock()
				if conn != nil {
					_ = conn.Close() // 断线后由 StartTcp 主循环负责重连
					conf.LogDebug(conf.LogOption{LangKey: "ai.TcpClient-15"}, "")
				}
				return
			}
		}
		LTcp.Unlock()
	}
}

// SendTcpDataJson 发送结构体数据（自动包装 {"CommandA","Data"} JSON）
// conn 为 nil 时自动使用当前控制器连接；command4Str 为空自动填本节点 UUID。
func (fun *AiFunClient) SendTcpDataJson(conn net.Conn, command1Str string, command2Str string, command3Str string, command4Str string, jsonCommand1 string, dataValue any) error {
	jsonBytes, err := json.Marshal(map[string]any{
		"CommandA": jsonCommand1,
		"Data":     dataValue,
	})
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TcpClient-16"}, "", err)
		return err
	}
	return fun.SendTcpData(conn, command1Str, command2Str, command3Str, command4Str, jsonBytes)
}

// SendTcpData 发送原始数据（conn 为 nil 自动取当前控制器连接）
func (fun *AiFunClient) SendTcpData(conn net.Conn, command1Str string, command2Str string, command3Str string, command4Str string, dataByte []byte) error {
	LTcp.Lock()
	UUID := conf.GConf.UUID
	if conn == nil {
		conn = conf.GConf.TcpConn
	}
	LTcp.Unlock()

	if command4Str == "" {
		command4Str = UUID // 回信目标默认填自己（控制器收到后可据此回送）
	}
	return fun.SendTcpDataUUID(conn, UUID, command1Str, command2Str, command3Str, command4Str, dataByte)
}

// SendTcpDataUUID 底层发送：拼 7 段明文 → AES-GCM 加密 → CRC32 → 帧封装 → 写出
// 协议格式与控制器 TcpServer.go 的 SendTcpDataUUID 完全一致（来源段固定 "3"）。
func (fun *AiFunClient) SendTcpDataUUID(conn net.Conn, UUID string, command1Str string, command2Str string, command3Str string, command4Str string, dataByte []byte) error {
	LTcp.Lock()
	if conn == nil {
		conn = conf.GConf.TcpConn
	}
	if command4Str == "" {
		command4Str = conf.GConf.UUID
	}
	LTcp.Unlock()
	if conn == nil {
		return fmt.Errorf("TCP连接无效或已关闭，发送数据失败")
	}
	payload := buildSecFrame(UUID, command1Str, command2Str, command3Str, command4Str, "3", dataByte)
	// v2 是唯一传输：机密性与完整性由 TLS 提供（v1 的 AES-GCM + CRC32 + 全局写锁已随 v1 删除）。
	if w, ok := conn.(plainFrameWriter); ok {
		return w.WritePlainFrame(payload)
	}
	frame, err := tcpsec.EncodeFrame(payload)
	if err != nil {
		return err
	}
	_, err = conn.Write(frame)
	return err
}
