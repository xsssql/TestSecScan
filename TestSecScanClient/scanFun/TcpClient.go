package scanFun

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	"github.com/TestSecTcpSec/tcpsec"
	T "github.com/xsssql/tools/tools"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

var LTcp sync.Mutex

// 独立TCP全局写锁
var tcpWriteMutex sync.Mutex

// restartRequested 控制器下发软重启（ctrlRestartNode）时置位：重连等待缩短为 1 秒
var restartRequested atomic.Bool

// reconnectWait 断线重连等待：软重启立即重连，普通断线等 30 秒
// 2026-09-06 修复：此前批量替换误把本函数 else 分支的 time.Sleep 也替换成 reconnectWait()，
// 导致无限递归栈溢出（fatal error: stack overflow），已还原为固定 30 秒睡眠。
func reconnectWait() {
	if restartRequested.Swap(false) {
		time.Sleep(1 * time.Second)
	} else {
		time.Sleep(30 * time.Second)
	}
}

// 默认连接 127.0.0.1:8818

// GetTcpConn 获取全局tcp连接句柄,已加锁,请勿重复添加
func (fun *ScanFunClient) GetTcpConn() net.Conn {
	LTcp.Lock()
	conn := conf.GConf.TcpConn
	LTcp.Unlock()
	return conn
}

// TcpDetectionConnClose TCP连接成功，判断是否收到服务器回信，如果没收到则关闭TCP连接

// 收到TCP进行拆包和组包处理

// Md5Get 计算数据的MD5值 参数1要计算 MD5 的数据
func Md5Get(data []byte) string {
	// 创建一个新的 MD5 hash 对象
	hash := md5.New()
	// 写入数据到 MD5 hash 对象
	hash.Write(data)
	// 获取计算出的 MD5 值
	md5Sum := hash.Sum(nil)
	// 将 MD5 值转换为十六进制字符串
	md5Hex := hex.EncodeToString(md5Sum)
	return md5Hex
}

// HeartbeatDetection 心跳包检测
func (fun *ScanFunClient) HeartbeatDetection() {
	time.Sleep(5 * time.Second) //等待5秒后在开始检测,避免刚启动频繁做数据交互，减轻服务器TCP管道压力
	LTcp.Lock()                 //加锁,修改全局心跳发送的随机字符
	FunIsItRunning := conf.GConf.HeartFunIsItRunning
	LTcp.Unlock() //加锁,修改全局心跳发送的随机字符

	if FunIsItRunning == false { //检测心跳检测函数是否正在运行,只有未运行才进入心跳检测
		for {
			HeartOK := true
			HeartSr := T.RandStr(1, 6) //生成随机心跳字符串
			LTcp.Lock()                //加锁,修改全局心跳发送的随机字符
			conf.GConf.HeartFunIsItRunning = true
			tcpCoonOK := conf.GConf.TcpCoonOK

			LTcp.Unlock() //加锁,修改全局心跳发送的随机字符

			if tcpCoonOK == true { //必须服务器收到回信才进入心跳检测,否则这个函数应该退出，避免存在多个线程来检测心跳的情况
				//fmt.Println("发送心跳包:", string(HeartSr))
				//fun.SendTcpDataStr("LogOut", "HeartbeatDetection", []byte(HeartSr)) //发送心跳检测
				time.Sleep(90 * time.Second) //等待90秒后看是否收到服务器回发送过去的随机心跳字符

				LTcp.Lock() //加锁,修改全局心跳发送的随机字符

				if conf.GConf.HeartServerData == HeartSr {
					//fmt.Println("心跳包一样:", HeartServerData, HeartSr)
					conf.GConf.HeartbeatNum = 0
				} else {
					//fmt.Println(conf.GConf.HeartbeatNum, "心跳包不一致,全局心跳:", HeartServerData, "发送的心跳:", HeartSr)
					conf.GConf.HeartbeatNum = conf.GConf.HeartbeatNum + 1 //如果全局变量里面的随机心跳数据和当前发送的心跳数据不一样则需要断开TCP连接重新连接TCP
					if conf.GConf.HeartbeatNum > 4 {
						HeartOK = false                        //心跳数据已经超过3次异常了
						conf.GConf.HeartFunIsItRunning = false //设置心跳函数停止运行,因为这个函数即将跳出循环了
						conf.GConf.HeartbeatNum = 0            //并且现在设置心跳检测次数为0次,避免下次进来直接就超限了，导致TCP频繁断开
					}

				}
				conn := conf.GConf.TcpConn
				LTcp.Unlock() //加锁,修改全局心跳发送的随机字符

				if HeartOK == false { //心跳超过设定次数异常，需要重新连接TCP
					err := conn.Close() //等待5秒后程序还是没有收到服务器消息，需要主动断开TCP断开重新连接
					conf.LogDebug(conf.LogOption{LangKey: "scan.TcpClient-13"}, "", 1, err)
					break //跳出循环啦
				}

			}

		}
	}

}

// SendTcpDataJson  发送TCP数据，此处UUID使用控制器自身的
// conn Tcp连接 句柄，可为nil如果为nil则根据参数3去往对应的目标
// command1Str 参数1 一级指令
// command2Str 参数2 二级指令
// command3Str 参数3 三级指令  UUID 最终目标发给谁   填写all则发送给节点，填写空则只发给控制器， 发送的目标 gui=所有gui节点  scan=所有扫描节点 all=发送给所有节点包含gui和扫描节点 或者某个节点的uuid
// command4Str 参数4 四级指令 UUID 回信应该给谁 如果这个参数填写空则回自动添加当前节点的UUID
// 参数5 发送的字节数据
func (fun *ScanFunClient) SendTcpDataJson(conn net.Conn, command1Str string, command2Str string, command3Str string, command4Str string, jsonCommand1 string, data any) error {
	// 将结构体转换为 JSON

	LTcp.Lock()
	UUID := conf.GConf.UUID
	if conn == nil {
		conn = conf.GConf.TcpConn
	}
	LTcp.Unlock()

	if command4Str == "" {
		command4Str = UUID
	}

	var jsonTemp conf.TcpJson
	jsonTemp.Command1 = jsonCommand1
	jsonTemp.Data = data

	jsonBytes, err := json.MarshalIndent(jsonTemp, "", "  ")
	if err != nil {
		// 记录详细的错误日志，帮助调试
		conf.LogDebug(conf.LogOption{LangKey: "scan.TcpClient-14"}, "", err)
		return err
	}

	err = fun.SendTcpDataUUID(conn, UUID, command1Str, command2Str, command3Str, command4Str, jsonBytes)
	return err
}

// SendTcpData  发送TCP数据，此处UUID使用控制器自身的
// conn Tcp连接 句柄，可为nil如果为nil则根据参数3去往对应的目标
// command1Str 参数1 一级指令
// command2Str 参数2 二级指令
// command3Str 参数3 三级指令  UUID 最终目标发给谁   填写all则发送给节点，填写空则只发给控制器， 发送的目标 gui=所有gui节点  scan=所有扫描节点 all=发送给所有节点包含gui和扫描节点 或者某个节点的uuid
// command4Str 参数4 四级指令 UUID 回信应该给谁 如果这个参数填写空则回自动添加当前节点的UUID
// dataByte 发送的字节数据
func (fun *ScanFunClient) SendTcpData(conn net.Conn, command1Str string, command2Str string, command3Str string, command4Str string, dataByte []byte) error {
	//此处的 conf.GConf.UUID 启动后将不会再修改,所有不加锁
	if command4Str == "" {
		command4Str = conf.GConf.UUID
	}

	LTcp.Lock()
	UUID := conf.GConf.UUID
	if conn == nil {
		conn = conf.GConf.TcpConn
	}

	LTcp.Unlock()

	return fun.SendTcpDataUUID(conn, UUID, command1Str, command2Str, command3Str, command4Str, dataByte)
}

// SendTcpDataUUID 向Gui发送数据，需要UUID
// 参数1 节点的UUID
// 参数1 一级指令
// 参数2 二级指令
// 参数3 发送的字节数据
func (fun *ScanFunClient) SendTcpDataUUID(conn net.Conn, UUID string, command1Str string, command2Str string, command3Str string, command4Str string, dataByte []byte) error {
	// ── 应用插件钩子：将要发送的 TCP 数据（发送前）─────────────────────
	dataByte = wasmApp.Manager.TcpDataSendHook(command1Str, command2Str, command3Str, command4Str, dataByte)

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
	payload := buildSecFrame(UUID, command1Str, command2Str, command3Str, command4Str, "1", dataByte)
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
