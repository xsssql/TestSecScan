/**
 * eleMain/cliHelp.ts —— GUI 命令行帮助（2026-11-02 新增）
 *
 * 用途：`TestSecScan.exe help` / `-h` / `-help` / `--help` 时在终端打印使用说明并退出。
 *
 * 为什么在 main.ts 最早期处理：帮助必须在配置/语言包/窗口/三端守护全部初始化之前完成——
 * 用户往往是在"装好了但连不上"的场景下敲 help，此时任何初始化失败都不能挡住帮助输出。
 * 也正因如此，GUI 的帮助文案不依赖语言包（语言包此时可能还没释放），而是中英双语并列输出；
 * 三端（控制器/扫描节点/AiAgent）使用同一套命令行约定，正文在
 * TestSecTcpSec/tcpsec/clihelp.go 里（Go 侧同源）。
 *
 * 本文件不得 import electron（纯 Node 单测可直接跑）。
 */
import path from 'path'

/** 是否在请求帮助（四端统一：help / -h / -help / --help / /?） */
export function isHelpArg(argv: string[]): boolean {
  return argv.some((a) => {
    const v = String(a || '').trim().toLowerCase()
    return v === 'help' || v === '-h' || v === '-help' || v === '--help' || v === '/?'
  })
}

/** 生成 GUI 帮助正文（{exe} 替换为实际可执行文件名） */
export function guiHelpText(executableName: string): string {
  const exe = executableName || 'TestSecScan'
  return `TestSecScan GUI
用法:
  ${exe}                启动 GUI
  ${exe} help           显示本帮助（也支持 -h / -help / --help）

分布式注册（不需要命令行）:
  1. 在控制器机器上获取注册口令（二选一）:
       控制器 GUI: 设置 > 高级设置 > 引擎节点管理 > 开放注册，复制 tss1_ 开头的口令
       命令行    : TestSecController enroll open
                   （打印口令并倒计时 10 秒；控制器未运行时会继续启动并开始接受注册）
  2. 本机 GUI: 设置 > 运行配置 > 运行模式配置 > 选择「分布式模式」，
     填写控制器连接 IP/端口与注册口令，点「注册到控制器」。
  3. 注册成功后地址、口令与证书写入 GuiConfig/config.yaml 与 certs/gui，GUI 自动连接控制器。
  4. 同一个口令在有效期内可注册多个节点；注册成功后各节点使用自己的证书，不再依赖口令。
     节点首次注册时控制器会自动学习其连接地址（公网/NAT IP、域名）并写入证书 SAN（ctl.TcpSec.ServerNames），
     通常无需手工配置；若仍报证书 altnames 不匹配，请检查反向代理是否改写了 Host。

其他机器的节点（扫描节点 / AiAgent）:
  TestSecScanClient -controller <控制器IP>:8812 -token <注册口令>
  TestSecScanAiAgent -controller <控制器IP>:8812 -token <注册口令>
  在节点机器上执行 TestSecScanClient help 或 TestSecScanAiAgent help 可看完整说明。

English:
TestSecScan GUI
Usage:
  ${exe}                Start the GUI
  ${exe} help           Show this help (also -h / -help / --help)

Distributed registration (no CLI required on the GUI machine):
  1. Get a token on the controller machine:
       Controller GUI: Settings > Advanced > Engine Nodes > Open enrolment, copy the tss1_ token
       CLI           : TestSecController enroll open
                       (prints the token, waits 10 seconds for copying, then starts the
                        controller if it is not already running)
  2. On this GUI: Settings > Runtime Config > Run Mode Config > Distributed,
     fill in the controller IP/port and the token, then click "Register with controller".
  3. On success the address, token and certificate are written to GuiConfig/config.yaml and certs/gui;
     the GUI connects to the controller automatically.
  4. One token can register multiple nodes during its lifetime; after enrolment each node uses its own
     certificate and no longer depends on the token. On first enrolment the controller automatically learns
     the connection address (public/NAT IP or domain) into the certificate SAN (ctl.TcpSec.ServerNames), so manual configuration is
     normally unnecessary; if an altnames mismatch persists, check whether a reverse proxy rewrites Host.

Nodes on other machines (scan node / AiAgent):
  TestSecScanClient -controller <controller-ip>:8812 -token <token>
  TestSecScanAiAgent -controller <controller-ip>:8812 -token <token>
  Run "TestSecScanClient help" or "TestSecScanAiAgent help" on the node for details.`
}

/** 取当前可执行文件名（打包后为 TestSecScan.exe / testsecscan） */
export function currentExecutableName(): string {
  try {
    return path.basename(process.execPath || process.argv[0] || '')
  } catch {
    return 'TestSecScan'
  }
}
