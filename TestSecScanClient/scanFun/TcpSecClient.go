package scanFun

// TcpSecClient.go —— 扫描节点侧 v2 传输（2026-09-19 新增）
//
// ============================================================================
// 与 v1 的差别
// ============================================================================
// v1：明文 TCP + 应用层 AES-GCM（四端共享 TcpKey，无身份、无吊销）→ 见 TcpClient.go
// v2：TLS 1.3 **双向认证** + 内建 CA + 注册令牌 + HTTP/2 常驻双向控制流 → 见本文件
//
// 业务侧（注册、POC 指纹同步、路径模板、被动代理、扫描结果上报…）**完全不用改**：
// v2 连接同样满足 `net.Conn`，赋值给 `conf.GConf.TcpConn` 后所有既有发送路径照常工作
// （`SendTcpDataUUID` 里按能力接口分派到明文帧分支）。
//
// 证书与私钥落盘在 `scan.TcpSec.CertDir`（默认 `ScanConfig/certs`）：
//   - node.key 本机私钥（永不上传，注册时只提交 CSR）
//   - node.crt 控制器签发的节点证书（默认 30 天，到期前自动续签）
//   - ca.crt   控制器内建 CA（用于完整校验控制器证书）

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/tcpsec"
)

// secClientMu 保护 v2 客户端实例（重连时复用，避免重复注册/续签）。
var (
	secClientMu sync.Mutex
	secClient   *tcpsec.Client
)

// TcpSecLogger 把共享模块的日志接进扫描节点统一日志（语言键 → 落盘 + 上报）。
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

// getSecClient 取（或构造）v2 客户端。地址/令牌等配置变更时会重建。
func getSecClient(addr string) (*tcpsec.Client, error) {
	secClientMu.Lock()
	defer secClientMu.Unlock()
	// **每次连之前重读自己的 key**（用户要求）：令牌或地址变化时重建客户端，
	// 这样控制器补写令牌后**下一轮重连即生效，不需要重启节点**。
	token := conf.GetYamlStr("scan.TcpSec.EnrollToken", "")
	if secClient != nil && secClient.ControllerAddr() == addr && secClient.EnrollToken() == strings.TrimSpace(token) {
		return secClient, nil
	}
	c, err := tcpsec.NewClient(tcpsec.ClientConfig{
		ControllerAddr: addr,
		Role:           tcpsec.RoleScan,
		UUID:           conf.GConf.UUID,
		EnrollToken:    conf.GetYamlStr("scan.TcpSec.EnrollToken", ""),
		// 证书目录统一到 <运行目录>/certs/scannode（见 tcpsec/certdir.go）：除 mitm 代理证书外，
		// 四端证书全部归拢到 certs/<服务>/；历史默认值 ScanConfig/certs 会被自动迁移过来。
		CertDir: tcpsec.ResolveCertDir(conf.GetDIr(),
			conf.GetYamlStr("scan.TcpSec.CertDir", tcpsec.CertDirRel("scannode")),
			"scannode", "ScanConfig/certs"),
		ServerName: conf.GetYamlStr("scan.TcpSec.ServerName", ""),
		Log:        TcpSecLogger{},
	})
	if err != nil {
		return nil, err
	}
	secClient = c
	return c, nil
}

// StartTcpSec v2 连接主循环（与 StartTcp 同构：连上→注册→读循环→断线重连）。
func (fun *ScanFunClient) StartTcpSec(TcpAdderPort string) {
	// 上报本端路径（每轮重连都写一次：目录可能被移动，且控制器据此找到本端配置补写令牌）
	registerSelfPath(TcpAdderPort)

	for {
		// 地址热读（2026-11-22，与上方令牌热读同口径）：控制器换端口（自动改配回写）后，
		// followNodeAddr 会把 scan.ControllerAddr 改写成新地址；循环内每轮重读一次，
		// 运行中的节点**下一轮重连自动跟到新端口，不需要重启**。命令行 -controller 在
		// 启动时已被 applyNodeCLI 写回配置，热读同样涵盖。
		if cur := strings.TrimSpace(conf.GetYamlStr("scan.ControllerAddr", "")); cur != "" {
			TcpAdderPort = cur
		}
		c, err := getSecClient(TcpAdderPort)
		if err != nil {
			conf.LogError(conf.LogOption{LangKey: "TcpSec.Client-07"}, "", err)
			reconnectWait()
			continue
		}
		// 注册/续签（幂等）：没有证书用注册令牌换，快到期用已有证书续签
		if err := c.EnsureCertificate(context.Background()); err != nil {
			// 共享模块返回的是**语言键错误**（如"未配置注册令牌"带完整操作指引），
			// 这里用本端语言包渲染；非语言键错误才走通用文案。
			if k, args, ok := tcpsec.ErrKey(err); ok {
				_ = conf.LogError(conf.LogOption{LangKey: k}, "", args...)
			} else {
				_ = conf.LogError(conf.LogOption{LangKey: "TcpSec.Client-08"}, "", err)
			}
			reconnectWait()
			continue
		}
		conn, err := c.Connect(context.Background())
		if err != nil {
			// 证书"对该控制器已不可用"（换机器整目录拷贝、控制器换了对外地址、换过 CA）：
			// 退役旧证书，下一轮 EnsureCertificate 会重新注册（令牌 or 免注册口令窗口）。
			// 网络类失败与 409 身份冲突不在此列——前者删证书没用，后者必须人工确认接管。
			if tcpsec.IsCertUnusable(err) {
				n, ok, reason := c.RecoverIdentity()
				if ok {
					conf.LogWarn(conf.LogOption{LangKey: "TcpSec.Client-23"}, "", n, tcpsec.MaxIdentityRecover)
				} else if reason != "" {
					// 两条 reason 文案都吃 (上限次数, 原始错误)，保持一致以免参数错位。
					conf.LogError(conf.LogOption{LangKey: reason}, "", tcpsec.MaxIdentityRecover, err)
				}
			} else {
				conf.LogError(conf.LogOption{LangKey: "TcpSec.Client-09"}, "", err)
			}
			reconnectWait()
			continue
		}

		LTcp.Lock()
		conf.GConf.TcpConn = conn
		conf.GConf.TcpCoonOK = false
		LTcp.Unlock()

		// 预开**停泊下行流**：控制器用它向本节点推送大负载（插件/WASM/外部工具/任务内嵌审计包）。
		// HTTP/2 只允许客户端开流，所以必须由节点先开好等着。开不出来也不致命——
		// 控制器侧会回落到控制流（大负载会占控制面，但功能不受影响）。
		if dl, derr := c.OpenDownlink(context.Background()); derr == nil {
			safeGo("cmd-handleDownlinkSec", func() { fun.handleDownlinkSec(conn, dl) })
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "TcpSec.Client-10"}, "", derr)
		}

		// 以下流程与 v1 完全一致（业务层不知道底层换了传输）
		fun.GetClientInfo()
		SyncPocOnce(conn)
		// 指纹库启动校验（2026-10-23）：上报本地缓存 hash，控制器不一致即推全量库
		// （延迟 6 秒，避开注册期风暴；库在控制器 DB，节点只存缓存）。
		safeGo("finger-lib-check", func() {
			time.Sleep(6 * time.Second)
			sendFingerLibCheck()
		})
		common.SendLocalPathScanTplFileHash(conn)
		// 插件指纹启动自检（2026-10-15，用户要求："各节点启动的时候必须检验插件hash，
		// 不一致则需要重新下发"）：注册上线后主动上报本节点全部插件指纹，控制器比对不一致
		// 即定点重发（AddPluginPackage，节点解压覆盖 + 自动重载 wasm）。
		// **延迟 5 秒**：先让控制器处理完 regClient（否则它还不知道往哪个节点推），
		// 同时避开启动期与证书/代理初始化的争用。与上面 POC / 字典模板的启动对账同一套路
		// （节点主动报指纹、控制器补发差异），不依赖控制器那一轮"注册后 15s 查询 + 5 分钟轮询"。
		safeGo("cmd-reportPluginHashes", func() {
			time.Sleep(5 * time.Second)
			ReportPluginHashes()
		})
		// 注册成功后对齐控制器语言（2026-09-22）：本节点可能在"GUI 切语言那次广播"之后才连上来，
		// 那时指令已经过去；主动查一次，不一致时由 ScanTask.ApplyControllerLanguage 对齐。
		AskControllerLanguage(conn)

		fun.handleConnectionSec(conn)

		StopMITMByTaskIde("all")
		closeAllSharedProxySessions()
		LTcp.Lock()
		conf.GConf.TcpConn = nil
		LTcp.Unlock()
		reconnectWait()
	}
}

// handleConnectionSec v2 读循环：8 字节长度 + 7 段明文（无 CRC、无 AES——TLS 已经保证）。
//
// 与 v1 的 handleConnection 相比：
//   - 不再解密/校验（TLS 层已完成）；
//   - **先校验声明长度、再按实际到达数据增长缓冲**（v1 是按声明长度一次性分配）。
func (fun *ScanFunClient) handleConnectionSec(conn net.Conn) {
	for {
		if conn == nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.TcpClient-05"}, "")
			return
		}
		payload, err := tcpsec.ReadFrame(conn)
		if err != nil {
			if errors.Is(err, io.EOF) {
				conf.LogDebug(conf.LogOption{LangKey: "scan.TcpClient-06"}, "")
			} else {
				conf.LogDebug(conf.LogOption{LangKey: "scan.TcpClient-07"}, "", err)
			}
			break
		}
		if len(payload) == 0 {
			// 文案是 `非法数据包长度: %d，断开连接`：原先没传实参，长度被 `%!d(MISSING)` 顶掉
			conf.LogDebug(conf.LogOption{LangKey: "scan.TcpClient-08"}, "", len(payload))
			break
		}
		LTcp.Lock()
		conf.GConf.TcpCoonOK = true // 通知 TcpDetectionConnClose 连接正常
		LTcp.Unlock()

		ClientCmdQueue <- conf.ClientTask{Conn: conn, Data: payload}
	}
	LTcp.Lock()
	conf.GConf.GTcpTemp = []byte("")
	LTcp.Unlock()

	// 与控制器断开 ⇒ 立刻释放本节点的被动代理实例（2026-11-26）。
	//
	// 为什么必须在这里做：断线后控制器已不可能再给本节点下发任何指令（包括"停止"），
	// 而网关端口仍在本节点监听——浏览器还会往这儿打流量，抓到的包也无处投递。
	// 历史实现只在"重连成功后、执行到主循环那行"才 StopMITMByTaskIde("all")，这段空窗期内
	// 端口一直被占着：用户在 GUI 上点停止，指令落到已离线的节点（或被 GUI 改投到别的节点）
	// ⇒ 返回「未找到任务[xxx]的被动代理实例」而端口永不释放，最终只能重启节点/GUI。
	releaseMitmOnControllerDisconnect()
}

// releaseMitmOnControllerDisconnect 控制器连接断开时的被动代理清场（幂等，可重复调用）。
//
// 只停实例、不动其它任务状态：控制面断开不影响本节点已承载的其它模块。
func releaseMitmOnControllerDisconnect() {
	n := mitmEngineCount()
	if n == 0 {
		return
	}
	conf.LogInfo(conf.LogOption{LangKey: "scan.MitmStop-10"}, "", n)
	if err := StopMITMByTaskIde("all"); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmStop-11"}, "", err)
	}
	closeAllSharedProxySessions()
}

// plainFrameWriter 由 v2 连接实现（见共享模块的 clientStream）。
// 用它做分派：v2 → 明文帧（不加密/不校验/不抢全局写锁）；否则走 v1 原有路径。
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

// TcpSecAddr 解析控制器地址：优先配置项，其次命令行参数，最后本地回环默认值。
//
// 为什么要配置项：v1 时代扫描节点连控制器的地址**硬编码**在 cmd/main.go
// （`go scanFun.StartTcp("127.0.0.1:8812")`），装到别的机器上必须改代码重编译——
// 这是分布式部署的硬约束（见 CLAUDE.md 3.189）。
func TcpSecAddr(cliAddr string) string {
	return resolveAddr(conf.GetYamlStr("scan.ControllerAddr", ""), cliAddr)
}

// resolveAddr 地址优先级：配置项 > 命令行参数 > 本地默认。
// 抽成纯函数是为了可单测——配置读取依赖进程 CWD 下的 ScanConfig.yaml，
// 在单测里改 CWD 既脆弱又会影响其他用例。
func resolveAddr(configured, cliAddr string) string {
	if v := strings.TrimSpace(configured); v != "" {
		return v
	}
	if v := strings.TrimSpace(cliAddr); v != "" {
		return v
	}
	return "127.0.0.1:8812"
}

// TcpSecEnabled 恒为 true：v1 已删除（2026-09-19），**v2 是唯一传输**。
// 保留该函数只是为了让既有调用点（诊断日志等）不必改动。
func TcpSecEnabled() bool { return true }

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
// 与控制器侧 tcp.buildPlainFrame 是镜像实现（协议结构四端一致，见 AGENTS.md）。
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

// handleDownlinkSec 读停泊下行流：控制器推来的大负载在这里落地，交给同一套业务队列。
//
// 用**控制连接**作为任务里的 Conn（业务层把 conn 当身份句柄，回包也要走控制流）。
func (fun *ScanFunClient) handleDownlinkSec(ctrl net.Conn, dl net.Conn) {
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
		ClientCmdQueue <- conf.ClientTask{Conn: ctrl, Data: payload}
	}
}

// HandlePrepareV2Upgrade 控制器下发"准备升级到 v2"指令：**把令牌与开关写进本机配置**。
//
// 为什么要节点自己写：分布式部署时运维无法逐台去改配置；令牌通过当前这条 v1 连接下发，
// 节点落盘后，控制器重启（端口换成 TLS）时本节点重连即自动走 v2、用这枚令牌注册。
// 只写配置、不自行重启（重启时机由运维决定，避免"节点突然消失"）。
func HandlePrepareV2Upgrade(token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	if err := conf.SetYaml("scan.TcpSec.EnrollToken", token); err != nil {
		return err
	}
	if err := conf.SetYaml("scan.TcpSec.Enable", "true"); err != nil {
		return err
	}
	conf.LogWarn(conf.LogOption{LangKey: "TcpSec.Client-19"}, "")
	return nil
}

// registerSelfPath 把本端配置路径写进机器级注册表（控制器据此补写引导令牌，见 tcpsec/pathreg.go）。
func registerSelfPath(addr string) {
	root := tcpsec.ResolveRoot(tcpsec.EndScanNode, "ScanConfig").Root
	if err := tcpsec.RegisterEnd(root, tcpsec.EndScanNode, conf.GetDIr(), conf.GConf.YamlFile, conf.GConf.UUID); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "TcpSec.Client-22"}, "", err)
	}
	_ = addr
}

// AskControllerLanguage 注册成功后向控制器查询"当前语言"（2026-09-22 新增，见 CLAUDE.md 3.266）。
//
// 为什么由节点主动查、而不是等控制器推：切语言的广播只在"用户点菜单那一刻"发生，
// 而节点可能比 GUI 后连上来（或控制器重启后节点才连上），那时广播已经过去 —— 只能自己查一次。
// 控制器用 `LanguageInfo` 原路回给本连接（不是广播），本端在 ScanTask.ApplyControllerLanguage
// 里**只在与本地保存的语言不一致时**才切换。
func AskControllerLanguage(conn net.Conn) {
	conf.L.Lock()
	local := conf.GConf.Language
	conf.L.Unlock()
	if err := conf.Call.SendTcpDataJson(conn, "scan", "GetLanguage", "", "", "GetLanguage", local); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.LanguageSync-04"}, "", err)
	}
}
