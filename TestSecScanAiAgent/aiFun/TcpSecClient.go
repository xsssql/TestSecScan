package aiFun

// TcpSecClient.go —— AiAgent 侧 v2 传输（2026-09-19 新增）
//
// 与扫描节点 `scanFun/TcpSecClient.go` **同构**：两者共用共享模块 `TestSecTcpSec/tcpsec`
// 里的客户端实现（密钥对、自动注册/续签、mTLS 常驻控制流），因此不存在"两端各抄一份、
// 改一边忘另一边"的漂移风险（本仓库在语言包与 TcpKey 同步上已经吃过这类亏）。
//
// v2 与 v1 的差别见 CLAUDE.md 3.189；业务层（注册、任务、过程事件、结果上报）完全不用改：
// v2 连接同样满足 `net.Conn`，赋值给 `conf.GConf.TcpConn` 后既有发送路径照常工作。

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/tcpsec"
)

var (
	secClientMu sync.Mutex
	secClient   *tcpsec.Client
)

// TcpSecLogger 把共享模块的日志接进 AiAgent 统一日志（语言键 → 落盘 + 上报）。
type TcpSecLogger struct{}

func (TcpSecLogger) Info(langKey string, args ...any) {
	conf.LogInfo(conf.LogOption{LangKey: langKey}, "", args...)
}

func (TcpSecLogger) Warn(langKey string, args ...any) {
	conf.LogWarn(conf.LogOption{LangKey: langKey}, "", args...)
}

func (TcpSecLogger) Error(langKey string, args ...any) {
	_ = conf.LogError(conf.LogOption{LangKey: langKey}, "", args...)
}

// plainFrameWriter 由 v2 连接实现（共享模块的 clientStream）。
type plainFrameWriter interface {
	WritePlainFrame(payload []byte) error
}

// IsTcpSecConn 该连接是否 v2（供诊断/日志使用）。
func IsTcpSecConn(conn net.Conn) bool {
	if conn == nil {
		return false
	}
	_, ok := conn.(plainFrameWriter)
	return ok
}

// resolveSecConn 解析出 v2 连接（conn 为 nil 时回落到全局连接）。
func resolveSecConn(conn net.Conn) (plainFrameWriter, bool) {
	LTcp.Lock()
	c := conn
	if c == nil {
		c = conf.GConf.TcpConn
	}
	LTcp.Unlock()
	pw, ok := c.(plainFrameWriter)
	return pw, ok
}

// buildSecFrame 拼接 7 段明文帧（与 v1 **完全同格式**，只是不加密、不带 CRC）。
// 与控制器侧 tcp.buildPlainFrame、扫描节点 scanFun.buildSecFrame 是镜像实现。
func buildSecFrame(uuid, command1Str, command2Str, command3Str, command4Str, source string, data []byte) []byte {
	sep := []byte("<!|!>")
	total := len(uuid) + len(command1Str) + len(command2Str) + len(command3Str) + len(command4Str) +
		len(source) + len(data) + 7*len(sep)
	out := make([]byte, 0, total)
	for _, s := range []string{uuid, command1Str, command2Str, command3Str, command4Str, source} {
		out = append(out, s...)
		out = append(out, sep...)
	}
	out = append(out, data...)
	out = append(out, sep...)
	return out
}

// TcpSecEnabled 恒为 true：v1 已删除（2026-09-19），**v2 是唯一传输**。
func TcpSecEnabled() bool { return true }

func getSecClient(addr string) (*tcpsec.Client, error) {
	secClientMu.Lock()
	defer secClientMu.Unlock()
	// 每次连之前重读自己的 key（令牌变化即重建客户端，控制器补写后下一轮重连生效）
	token := conf.GetYaml("ai.TcpSec.EnrollToken", "")
	if secClient != nil && secClient.ControllerAddr() == addr && secClient.EnrollToken() == strings.TrimSpace(token) {
		return secClient, nil
	}
	c, err := tcpsec.NewClient(tcpsec.ClientConfig{
		ControllerAddr: addr,
		Role:           tcpsec.RoleAI,
		UUID:           conf.GConf.UUID,
		EnrollToken:    conf.GetYaml("ai.TcpSec.EnrollToken", ""),
		// 证书目录统一到 <运行目录>/certs/aiagent（见 tcpsec/certdir.go）：除 mitm 代理证书外，
		// 四端证书全部归拢到 certs/<服务>/；历史默认值 AiConfig/certs 会被自动迁移过来。
		CertDir: tcpsec.ResolveCertDir(conf.GetDIr(),
			conf.GetYaml("ai.TcpSec.CertDir", tcpsec.CertDirRel("aiagent")),
			"aiagent", "AiConfig/certs"),
		ServerName: conf.GetYaml("ai.TcpSec.ServerName", ""),
		Log:        TcpSecLogger{},
	})
	if err != nil {
		return nil, err
	}
	secClient = c
	return c, nil
}

// StartTcpSec v2 主连接循环（与 StartTcp 同构：连上→注册→心跳→收包→断线重连，永不返回）。
func (fun *AiFunClient) StartTcpSec(TcpAdderPort string) {
	for {
		// 地址热读（2026-11-22，与令牌热读同口径）：控制器换端口（自动改配回写）后，
		// followNodeAddr 会把 ai.ControllerAddr 改写成新地址；循环内每轮重读一次，运行中的
		// AiAgent **下一轮重连自动跟到新端口，不需要重启**。命令行 -controller 在启动时
		// 已被 applyNodeCLI 写回配置，热读同样涵盖。
		if cur := strings.TrimSpace(conf.GetYaml("ai.ControllerAddr", "")); cur != "" {
			TcpAdderPort = cur
		}
		registerSelfPath(TcpAdderPort)
		reconnSec := conf.GetYamlInt("ai.ReconnectSec", 30)
		if reconnSec < 5 {
			reconnSec = 5
		}

		c, err := getSecClient(TcpAdderPort)
		if err != nil {
			conf.LogError(conf.LogOption{LangKey: "TcpSec.Client-07"}, "", err)
			reconnectWaitFor(reconnSec)
			continue
		}
		// 注册/续签（幂等）：没有证书用注册令牌换，快到期用已有证书续签
		if err := c.EnsureCertificate(context.Background()); err != nil {
			// 同扫描节点：语言键错误用本端语言包渲染（见共享模块 errors.go）
			if k, args, ok := tcpsec.ErrKey(err); ok {
				_ = conf.LogError(conf.LogOption{LangKey: k}, "", args...)
			} else {
				_ = conf.LogError(conf.LogOption{LangKey: "TcpSec.Client-08"}, "", err)
			}
			reconnectWaitFor(reconnSec)
			continue
		}
		conn, err := c.Connect(context.Background())
		if err != nil {
			// 同扫描节点：证书对该控制器已不可用（换机器/控制器换地址/换 CA）→ 退役后重新注册。
			// 网络类失败与 409 身份冲突不在此列（后者需人工确认接管，见 identity_recover.go）。
			if tcpsec.IsCertUnusable(err) {
				n, ok, reason := c.RecoverIdentity()
				if ok {
					conf.LogWarn(conf.LogOption{LangKey: "TcpSec.Client-23"}, "", n, tcpsec.MaxIdentityRecover)
				} else if reason != "" {
					conf.LogError(conf.LogOption{LangKey: reason}, "", tcpsec.MaxIdentityRecover, err)
				}
			} else {
				conf.LogError(conf.LogOption{LangKey: "TcpSec.Client-09"}, "", err)
			}
			reconnectWaitFor(reconnSec)
			continue
		}

		LTcp.Lock()
		conf.GConf.TcpConn = conn
		conf.GConf.TcpCoonOK = false
		LTcp.Unlock()

		// 预开**停泊下行流**（控制器→节点的大负载走它，见扫描节点同名注释）
		if dl, derr := c.OpenDownlink(context.Background()); derr == nil {
			go fun.handleDownlinkSec(conn, dl)
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "TcpSec.Client-10"}, "", derr)
		}

		// 注册本节点（Command1="aiagent", Command2="regClient"；身份由证书决定，帧内自报值会被戳记覆盖）
		fun.RegisterAgent(conn)

		go fun.HeartbeatLoop()

		fun.handleConnectionSec(conn)

		LTcp.Lock()
		conf.GConf.TcpConn = nil
		LTcp.Unlock()
		reconnectWaitFor(reconnSec)
	}
}

// handleConnectionSec v2 收包循环：8 字节长度 + 7 段明文（无 CRC、无 AES——TLS 已保证）。
//
// 与 v1 的 handleConnection 相比：不解密/不校验；**先校验声明长度、再按实际到达数据增长缓冲**。
func (fun *AiFunClient) handleConnectionSec(conn net.Conn) {
	for {
		payload, err := tcpsec.ReadFrame(conn)
		if err != nil {
			if errors.Is(err, io.EOF) {
				conf.LogDebug(conf.LogOption{LangKey: "ai.TcpClient-05"}, "")
			} else {
				conf.LogDebug(conf.LogOption{LangKey: "ai.TcpClient-06"}, "", err)
			}
			return
		}
		if len(payload) == 0 {
			conf.LogDebug(conf.LogOption{LangKey: "ai.TcpClient-07"}, "")
			return
		}
		LTcp.Lock()
		conf.GConf.AESErrNum = 0
		conf.GConf.TcpCoonOK = true
		LTcp.Unlock()
		fun.TcpServerReceivedData(conn, payload)
	}
}

// 确保 time 包被引用（reconnectWaitFor 在 TcpClient.go 中定义，本文件不直接使用 time）。
var _ = time.Second

// handleDownlinkSec 读停泊下行流：控制器推来的大负载（如内嵌审计包的任务 JSON）在这里落地。
func (fun *AiFunClient) handleDownlinkSec(ctrl net.Conn, dl net.Conn) {
	defer dl.Close()
	for {
		payload, err := tcpsec.ReadFrame(dl)
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "TcpSec.Client-11"}, "", err)
			return
		}
		if len(payload) == 0 {
			continue
		}
		LTcp.Lock()
		conf.GConf.TcpCoonOK = true
		LTcp.Unlock()
		fun.TcpServerReceivedData(ctrl, payload)
	}
}

// HandlePrepareV2Upgrade 控制器下发"准备升级到 v2"指令：把令牌与开关写进本机配置。
// 同扫描节点：只写配置、不自行重启（见 scanFun/TcpSecClient.go 同名函数注释）。
func HandlePrepareV2Upgrade(token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	if err := conf.SetYaml("ai.TcpSec.EnrollToken", token); err != nil {
		return err
	}
	if err := conf.SetYaml("ai.TcpSec.Enable", "true"); err != nil {
		return err
	}
	conf.LogWarn(conf.LogOption{LangKey: "TcpSec.Client-19"}, "")
	return nil
}

// registerSelfPath 把本端配置路径写进机器级注册表（控制器据此补写引导令牌）。
func registerSelfPath(addr string) {
	root := tcpsec.ResolveRoot(tcpsec.EndAiAgent, "AiConfig").Root
	cfg := conf.GetDIr() + "AiConfig" + string(os.PathSeparator) + "AiAgent.yaml"
	if err := tcpsec.RegisterEnd(root, tcpsec.EndAiAgent, conf.GetDIr(), cfg, conf.GConf.UUID); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "TcpSec.Client-22"}, "", err)
	}
	_ = addr
}
