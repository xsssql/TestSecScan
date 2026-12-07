package tcpsec

// clihelp.go —— 四端统一的命令行帮助与节点注册参数（2026-11-02 新增，2026-11-04 本地化）
//
// ============================================================================
// 为什么需要它
// ============================================================================
// 分布式部署时，控制器、扫描节点、AiAgent、GUI 分处不同机器。此前三端都没有
// `-h/help`，运维只能翻文档或猜配置键；新节点接入必须手工找到配置文件、复制令牌、
// 重启进程。GUI 虽然有「开放注册」面板，但 GUI 自己的分布式注册仍要手工改 config.yaml。
//
// 本文件提供：
//   1. `IsHelpArg`：四端统一识别 help / -h / -help / --help / /?；
//   2. `ParseNodeCLI`：扫描节点/AiAgent 的 `-controller` / `-token` 参数解析；
//   3. `PrintControllerCLIHelp` / `PrintNodeCLIHelp`：按语言打印**单语**帮助。
//
// ============================================================================
// 为什么帮助正文不进四端语言包
// ============================================================================
// CLI 必须在配置/语言包初始化之前可用（配置损坏、端口被占、数据库连不上时用户仍要
// 能看帮助），因此这里用 cn/en 两套静态常量，由调用方用 clilang 解析出的语言选择。
// 这是四端语言包规则的**既有例外**（见 CLAUDE.md 3.967 / 文档同步规则.md）；
// 其余 CLI 输出（token 列表、倒计时、错误提示）仍走各端语言包。
//
// 本文件不得 import 三端任何业务包（TestSecTcpSec 是最底层共享模块）。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// IsHelpArg 是否在请求帮助。四端统一：help / -h / -help / --help / /?
func IsHelpArg(args []string) bool {
	for _, a := range args {
		switch strings.ToLower(strings.TrimSpace(a)) {
		case "help", "-h", "-help", "--help", "/?":
			return true
		}
	}
	return false
}

// NodeCLIOptions 节点命令行可持久化的接入参数。
type NodeCLIOptions struct {
	// ControllerAddr 控制器地址（host:port），来自 -controller/--controller（或仅有的位置参数）
	ControllerAddr string
	// EnrollToken 注册口令（tss1_...），来自 -token/--token
	EnrollToken string
}

// ParseNodeCLI 解析扫描节点/AiAgent 的接入参数。
//
// 支持 `-controller value`、`-controller=value`、`--controller value`、`--controller=value`
// （token 同理）。**其余参数一律忽略**：三端启动参数里还有自替换等内部标记，
// 解析器不能因为不认识它们就拒绝启动。
//
// AiAgent 历史上支持 `AiAgent.exe <控制器地址>` 的位置参数，这里保留（仅当首参不以 '-'
// 开头且包含 ':' 时按控制器地址处理）。
func ParseNodeCLI(args []string) NodeCLIOptions {
	var out NodeCLIOptions
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasVal := splitFlag(a)
		switch name {
		case "-controller", "--controller", "-addr", "--addr":
			if !hasVal && i+1 < len(args) {
				i++
				val = args[i]
			}
			if v := strings.TrimSpace(val); v != "" {
				out.ControllerAddr = v
			}
		case "-token", "--token", "-enrolltoken", "--enrolltoken":
			if !hasVal && i+1 < len(args) {
				i++
				val = args[i]
			}
			if v := strings.TrimSpace(val); v != "" {
				out.EnrollToken = v
			}
		default:
			// 兼容历史位置参数（AiAgent.exe 10.0.0.5:8812）
			if i == 0 && !strings.HasPrefix(a, "-") && out.ControllerAddr == "" && strings.Contains(a, ":") {
				out.ControllerAddr = strings.TrimSpace(a)
			}
		}
	}
	return out
}

// splitFlag 拆分 `-name=value`；不是这种形式时返回值部分为空、hasVal=false。
func splitFlag(a string) (name, val string, hasVal bool) {
	if !strings.HasPrefix(a, "-") {
		return strings.ToLower(a), "", false
	}
	if i := strings.IndexByte(a, '='); i > 0 {
		return strings.ToLower(a[:i]), a[i+1:], true
	}
	return strings.ToLower(a), "", false
}

// HelpLanguage 把语言代码收敛成实际提供的帮助语言（cn/en）。
// 调用方通常传 clilang.HelpLang(...) 的结果；这里再兜底一次。
func HelpLanguage(lang string) string {
	if strings.EqualFold(strings.TrimSpace(lang), "cn") ||
		strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "zh") {
		return "cn"
	}
	return "en"
}

// PrintControllerCLIHelp 按语言打印控制器帮助。
func PrintControllerCLIHelp(lang string) {
	exe := filepath.Base(executableName())
	text := controllerCLIHelpEN
	if HelpLanguage(lang) == "cn" {
		text = controllerCLIHelpCN
	}
	fmt.Println(strings.ReplaceAll(text, "{exe}", exe))
}

// NodeCLIHelpInfo 节点帮助的差异化信息（扫描节点 / AiAgent 各一份）。
type NodeCLIHelpInfo struct {
	RoleCN     string // 中文显示名：扫描节点 / AiAgent
	RoleEN     string // 英文显示名：Scan Node / AiAgent
	ConfigFile string // ScanConfig/ScanConfig.yaml 或 AiConfig/AiAgent.yaml
	AddrKey    string // scan.ControllerAddr / ai.ControllerAddr
	TokenKey   string // scan.TcpSec.EnrollToken / ai.TcpSec.EnrollToken
	CertDirKey string // scan.TcpSec.CertDir / ai.TcpSec.CertDir
	CertDir    string // certs/scannode / certs/aiagent
}

// PrintNodeCLIHelp 按语言打印扫描节点/AiAgent 帮助。
func PrintNodeCLIHelp(info NodeCLIHelpInfo, lang string) {
	exe := filepath.Base(executableName())
	text := nodeCLIHelpEN
	role := info.RoleEN
	if role == "" {
		role = "Node"
	}
	if HelpLanguage(lang) == "cn" {
		text = nodeCLIHelpCN
		role = info.RoleCN
		if role == "" {
			role = info.RoleEN
		}
	}
	repl := map[string]string{
		"{exe}":        exe,
		"{role}":       role,
		"{config}":     info.ConfigFile,
		"{addrKey}":    info.AddrKey,
		"{tokenKey}":   info.TokenKey,
		"{certDirKey}": info.CertDirKey,
		"{certDir}":    info.CertDir,
	}
	for k, v := range repl {
		text = strings.ReplaceAll(text, k, v)
	}
	fmt.Println(text)
}

// executableName 取当前可执行文件名；异常场景（os.Args 为空）回落到中性占位名。
func executableName() string {
	if len(os.Args) > 0 && os.Args[0] != "" {
		return os.Args[0]
	}
	return "TestSecScan"
}

// ────────────────────────────────────────────────────────────────────────────
// 帮助正文（单语静态文本；{exe}/{role}/... 由 Print* 函数替换）
// ────────────────────────────────────────────────────────────────────────────

const controllerCLIHelpCN = `TestSecScan 控制器
================================================================
用法:
  {exe}                                    启动控制器（双击程序默认走这里）
  {exe} --help                             显示本帮助
  {exe} -reg                               启动控制器，并自动开启「免注册口令」注册窗口（10 分钟）
      窗口期内节点只需控制器 IP+端口即可注册（不需要注册口令）：
        · 固定 10 分钟，到期自动关闭；只在启动时开，运行中的控制器请用 GUI 开关
        · 来源 IP 白名单仍然生效：ctl.AllowSourceIPs 为空 = 任意 IP 可注册，
          非空 = 只有列表内的 IP 可注册（被拒会写日志并说明是白名单问题）
        · 启动时会先把白名单结论（空 / 非空 + 具体条目）写进控制台与日志

分布式部署（把其他机器上的节点注册到本控制器）:
  {exe} enroll open [--hours 2] [--countdown 10] [--no-start]
      打开注册窗口并生成注册口令：
        · 先打印口令和节点接入命令（只显示一次，请立即复制）
        · 倒计时 10 秒后，如果控制器还没运行，会继续启动控制器并开始接受注册
        · --hours N       窗口有效小时数（默认 2，最大 24）
        · --countdown N   复制口令的等待秒数（默认 10，0=不等待）
        · --max-uses N    这个口令最多可注册多少个节点（默认 0=不限）
        · --no-start      只生成口令，不启动控制器（自动化脚本用）
  {exe} enroll close                       关闭注册窗口（吊销窗口口令，已注册节点不受影响）

注册令牌管理:
  {exe} token new [--role gui|scan|ai] [--days 90] [--countdown 10] [--max-uses 0] [--no-start]
      生成长期注册令牌（默认 90 天）；默认同样在倒计时后继续启动控制器
  {exe} token list                         列出令牌（不含明文）
  {exe} token revoke <ID>                  吊销令牌（已注册节点不受影响）

节点与证书:
  {exe} node list                          查看节点台账（需要数据库可连）
  {exe} node revoke <UUID>                 吊销节点证书（该节点无法再续签/重连）
  {exe} ca info                            查看 CA 证书指纹与 PKI 目录

离线授权:
  {exe} poclicense show                    查看本地固定公钥与官方公钥
  {exe} poclicense accept --key-id <ID>    接受平台换钥后的新公钥
  {exe} poclicense reset                   清除本地固定公钥（下次启动重新拉取）

节点接入（在节点机器上执行）:
  扫描节点: TestSecScanClient -controller <控制器IP>:8812 -token <注册口令>
  AiAgent : TestSecScanAiAgent -controller <控制器IP>:8812 -token <注册口令>
  GUI     : 设置 > 运行配置 > 运行模式配置 > 分布式模式，填控制器 IP/端口与口令，
            点「注册到控制器」（GUI 不需要命令行）

配置文件:
  CtlConfig/CtlConfig.yaml
  · 首次启动（或双击控制器）时自动生成完整版本，所有配置项都带中文说明
  · 删除后下次启动会重新生成；启动时只补缺失项，不覆盖已填写的值
  · 提示词组/技能库/服务商组在 CtlConfig/ai/*.json
    每个节点的个性化配置在 CtlConfig/nodes/<节点UUID>.yaml

常见问题:
  · 节点提示来源 IP 不在白名单：把节点 IP 加入 ctl.AllowSourceIPs
  · -reg 启动后节点仍注册不上：先看控制器日志里的"来源 IP 白名单"结论——白名单非空时
    只会允许列表内的 IP，节点 IP 不在表里会收到 403 ip_not_allowed，与 -reg 是否生效无关
  · 窗口关闭/到期后不能再注册新节点：重新执行 enroll open
  · 同一个口令在有效期内可以注册多个节点；注册成功后节点使用独立证书，不再依赖口令
  · 节点首次注册会自动学习连接地址并写入证书 SAN；若仍报 altnames 不匹配，检查反向代理是否改写了 Host
  · 端口被占用：修改 ctl.TcpSec.ListenPort 后重启
  · 命令行语言：默认跟随配置/系统；可用 TSS_CLI_LANG=cn|en 强制指定`

const controllerCLIHelpEN = `TestSecScan Controller
================================================================
Usage:
  {exe}                                    Start the controller (this is what double-click does)
  {exe} --help                             Show this help
  {exe} -reg                               Start the controller and open a passwordless enrolment window (10 min)
      While the window is open a node only needs the controller IP+port (no token):
        · Fixed 10 minutes, closes automatically; startup-only (use the GUI switch for a running controller)
        · The source-IP allowlist still applies: empty ctl.AllowSourceIPs = any IP may enrol,
          non-empty = only listed IPs may enrol (rejections are logged and name the allowlist)
        · The startup log states the allowlist verdict (empty / non-empty with entries) first

Distributed deployment (enrol nodes running on other machines):
  {exe} enroll open [--hours 2] [--countdown 10] [--no-start]
      Open the enrolment window and create a token:
        · Prints the token and node commands first (shown once; copy it now)
        · After a 10-second countdown, starts the controller if it is not running
          so nodes can enrol immediately
        · --hours N       Window lifetime in hours (default 2, max 24)
        · --countdown N   Seconds to wait for copying (default 10, 0=skip)
        · --max-uses N    Max nodes this token may register (default 0=unlimited)
        · --no-start      Only create the token; do not start the controller
  {exe} enroll close                       Close the window and revoke its token

Enrolment tokens:
  {exe} token new [--role gui|scan|ai] [--days 90] [--countdown 10] [--max-uses 0] [--no-start]
      Create a long-lived token (default 90 days); also starts the controller by default
  {exe} token list                         List tokens (never prints secrets)
  {exe} token revoke <ID>                  Revoke a token (enrolled nodes are unaffected)

Nodes and certificates:
  {exe} node list                          Show the node registry (database required)
  {exe} node revoke <UUID>                 Revoke a node certificate
  {exe} ca info                            Show the CA fingerprint and PKI directory

Offline licensing:
  {exe} poclicense show                    Show pinned and official public keys
  {exe} poclicense accept --key-id <ID>    Accept a new key after platform key rotation
  {exe} poclicense reset                   Clear the pinned key (re-fetch on next start)

Node-side commands (run on the node machine):
  Scan node: TestSecScanClient -controller <controller-ip>:8812 -token <token>
  AiAgent  : TestSecScanAiAgent -controller <controller-ip>:8812 -token <token>
  GUI      : Settings > Runtime Config > Run Mode Config > Distributed, fill in the
             controller IP/port and token, then click "Register with controller"

Config file:
  CtlConfig/CtlConfig.yaml
  · Generated on first start (or double-click) with every option documented in Chinese
  · Recreated if deleted; startup only fills missing keys and never overwrites your values
  · Prompt groups / skills / provider groups live in CtlConfig/ai/*.json
    Per-node settings live in CtlConfig/nodes/<node-uuid>.yaml

Troubleshooting:
  · Node rejected by source-IP allowlist: add its IP to ctl.AllowSourceIPs
  · Node still cannot enrol after -reg: check the "source-IP allowlist" verdict in the controller log
    first — a non-empty allowlist only admits listed IPs, and other nodes get 403 ip_not_allowed
    regardless of -reg
  · Window closed/expired: run enroll open again
  · One token can register multiple nodes during its lifetime; after enrolment each node uses its own certificate
  · First enrolment auto-learns the connection address into the certificate SAN; if an altnames mismatch persists, check whether a reverse proxy rewrites Host
  · Port already in use: change ctl.TcpSec.ListenPort and restart
  · CLI language: follows config/system; override with TSS_CLI_LANG=cn|en`

const nodeCLIHelpCN = `TestSecScan {role}
用法:
  {exe}                                  按 {config} 启动
  {exe} --help                           显示本帮助
  {exe} -controller <IP:端口> -token <tss1_...>
                                         写入控制器地址与注册口令后启动

配置文件: {config}
  {addrKey}: 控制器地址（如 10.0.0.5:8812）
  {tokenKey}: 注册口令（tss1_ 开头）
  {certDirKey}: 本机证书目录（默认 {certDir}）

注册口令从哪来（在控制器所在机器执行）:
  TestSecController enroll open
  终端会打印口令 + 倒计时；把它填到上面的 -token 或 {tokenKey}。
  也可以让控制器 GUI 打开「设置 > 高级设置 > 引擎节点管理 > 开放注册」后复制口令。
首次注册会自动生成密钥并申请证书，不需要从控制器拷贝证书。
命令行语言默认跟随配置/系统；可用 TSS_CLI_LANG=cn|en 强制指定。`

const nodeCLIHelpEN = `TestSecScan {role}
Usage:
  {exe}                                  Start with {config}
  {exe} --help                           Show this help
  {exe} -controller <ip:port> -token <tss1_...>
                                         Persist the controller address and token, then start

Config file: {config}
  {addrKey}: Controller address (for example 10.0.0.5:8812)
  {tokenKey}: Enrolment token (starts with tss1_)
  {certDirKey}: Local certificate directory (default {certDir})

Where to get the token (run on the controller machine):
  TestSecController enroll open
  The terminal prints the token and a countdown; use it with -token or {tokenKey}.
  You can also open Settings > Advanced > Engine Nodes > Open enrolment in the controller GUI and copy the token.
The first enrolment generates the key and requests the certificate automatically; do not copy certificate files between machines.
The CLI language follows config/system; override with TSS_CLI_LANG=cn|en.`
