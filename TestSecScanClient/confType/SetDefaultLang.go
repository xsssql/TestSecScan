package confType

// GetDefaultLang 写出全局所有语言包数据
func GetDefaultLang() {
	//common.LogError(common.LogEntry{Conn: nil, LangKey: "Ctl.TcpServerStart-01", TargetUUID: ""}, ipPort, err)
	//common.LogInfo(common.LogEntry{Conn: nil, LangKey: "Ctl.TcpServerStart-02", TargetUUID: ""}, ipPort)
	//
	// ---- v2 传输客户端（TLS 1.3 双向认证 + HTTP/2，2026-09-19 新增）----
	// 注意：这些键由**共享模块** TestSecTcpSec/tcpsec 发出（扫描节点与 AiAgent 共用同一份客户端实现），
	// 因此键名不带 scan./ai. 前缀，两个端的语言包里都要注册同名键。
	LangStr("TcpSec.Client-01", "本地节点证书无法解析，将重新注册: %v")
	LangStr("TcpSec.Client-02", "本地节点证书已过期（%s），将重新注册")
	LangStr("TcpSec.Client-03", "证书续签失败（当前证书仍有效，稍后重试）: %v")
	LangStr("TcpSec.Client-04", "已生成本机节点密钥对: %s")
	LangStr("TcpSec.Client-05", "节点注册成功: 角色=%s UUID=%s 到期=%s")
	LangStr("TcpSec.Client-06", "节点证书续签成功: 到期=%s")
	LangStr("TcpSec.Client-07", "构造 v2 客户端失败: %v")
	LangStr("TcpSec.Client-08", "节点注册/续签失败: %v")
	LangStr("TcpSec.Client-09", "建立 v2 控制流失败: %v")
	LangStr("TcpSec.Client-10", "v2 停泊下行流建立失败（大负载将走控制流）: %v")
	LangStr("TcpSec.Client-11", "v2 停泊下行流已断开: %v")
	LangStr("TcpSec.Client-12", "本地无可用证书且未配置注册令牌，无法注册。【令牌从哪来】控制器 GUI「设置 > 高级设置 > 引擎节点管理」打开\"开放注册\"开关后显示，可复制；也可在控制器日志里找 Ctl.TcpSec-70 那一行；全新部署首次启动会自动开启一次（2 小时）。【令牌什么格式】以 tss1_ 开头的字符串（约 48 字符），必须从控制器复制，不要自行编造、不要填任意字符。【写在哪个键下】本端配置文件的 TcpSec 段：扫描节点是 ScanConfig.yaml 的 scan.TcpSec.EnrollToken；AiAgent 是 AiAgent.yaml 的 ai.TcpSec.EnrollToken；GUI 是 config.yaml 的 config.TcpSec.EnrollToken。【证书要不要手工处理】不需要：节点首次启动会自行生成密钥对并向控制器申请证书，无需从控制器拷贝任何证书文件，也不要把别的节点的 certs 目录拷过来（那会让两台机器变成同一个身份、互相顶掉）。【还可能被拒的原因】来源 IP 不在控制器白名单（控制器日志 Ctl.TcpSec-64）、令牌已过期或被吊销（Ctl.TcpSec-08）。")
	LangStr("TcpSec.Client-13", "读取本机节点私钥失败: %v")
	LangStr("TcpSec.Client-14", "本机节点证书已过期（%s），无法自动续签，需要重新注册（需开放注册窗口+令牌）")
	LangStr("TcpSec.Client-15", "主动续签失败（剩余有效期 %s，将自动重试）: %v")
	LangStr("TcpSec.Client-16", "主动续签成功（原剩余有效期 %s，不依赖重连）")
	LangStr("TcpSec.Client-17", "来源 IP 不在控制器白名单，注册/连接被拒绝（当前本机地址：%s）。解决：在控制器 GUI「设置 > 白名单ip设置」里把上面这个地址加进去（每行一个，支持网段如 10.0.0.0/24），保存后节点会自动重连；也可直接改控制器 CtlConfig.yaml 的 ctl.AllowSourceIPs（不配置表示允许任意地址）。注意扫描节点、GUI、AiAgent 都要各自加，它们的来源地址可能不同。")
	LangStr("TcpSec.Client-18", "本机与另一台在线节点使用了同一身份（UUID=%s，来源 IP 不同），连接被拒绝。【最可能的原因】你把另一台机器的整个目录（含 certs）拷到了本机——证书绑定的是密钥对，两台机器共用一把私钥就是同一个身份，控制器无法替它换一个新身份。【怎么修】在本机删除 certs 目录（扫描节点 certs/scannode、AiAgent certs/aiagent、GUI certs/gui），然后在控制器 GUI「设置 > 高级设置 > 引擎节点管理」打开「开放注册」，把口令填入本机配置的 TcpSec.EnrollToken，重启本机——它会自己生成新的密钥对并拿到独立身份。【另一种可能】本机 IP 变了而旧连接尚未释放，稍候会自动接管（无需处理）。")
	LangStr("TcpSec.Client-19", "已收到控制器下发的 v2 升级指令：本机配置已写入（TcpSec.Enable=true + EnrollToken）。控制器重启后本节点重连时会自动改用证书连接（无需人工改配置）；若希望立即生效，重启本节点即可。")
	LangStr("TcpSec.Client-20", "写入 v2 升级配置失败: %v")
	LangStr("TcpSec.Client-21", "本机未配置注册令牌，已按控制器的「免注册口令注册」窗口完成注册（角色=%s UUID=%s）。注意：这条路径没有口令挑战-应答，本机无法证明对面确实是控制器，建议随后在控制器设置页关闭该开关，并核对节点台账里出现的这台节点是不是你自己。")
	LangStr("TcpSec.Client-22", "控制器拒绝注册（未提供注册令牌，且控制器的「免注册口令注册」窗口未开启或已过期）: %s。解决：在控制器 GUI「设置 > 高级设置 > 引擎节点管理 > 开放注册」里打开「免注册口令注册」（默认 10 分钟），或打开「允许新节点注册」后把显示的注册口令填入本机配置的 TcpSec.EnrollToken。")
	LangStr("TcpSec.Client-23", "本地证书无法用于该控制器（常见于：把节点目录拷到了另一台机器、控制器换了对外地址、或控制器重建过 CA），正在退役旧证书并重新注册（第 %d/%d 次）。若随后注册失败，请确认本机配置的 TcpSec.EnrollToken 有效，或在控制器 GUI 打开「免注册口令注册」窗口。旧证书已备份为 certs 目录下的 *.bak。")
	LangStr("TcpSec.Client-24", "本地证书自动重新注册已达上限（%d 次），已停止重试: %v。请人工处理：删除节点 certs 目录（扫描节点 certs/scannode、AiAgent certs/aiagent）后重启本端，并确认注册口令有效，或在控制器 GUI 打开「免注册口令注册」窗口。")
	LangStr("TcpSec.Client-25", "距上次自动重新注册不足 3 分钟，本轮跳过（上限 %d 次）: %v。确认口令/免口令窗口就绪后会自动重试。")

	LangStr("scan.Init-01", "创建目录失败 %s ,请用管理员身份运行程序或root权限运行后再试! %v")
	LangStr("scan.Init-02", "初始化语言包失败: %v")
	LangStr("scan.Init-03", "语言包刷盘失败: %v")
	// 插件指纹启动自检（2026-10-15）：节点启动主动上报插件指纹，控制器不一致即定点重发
	LangStr("scan.PluginHash-01", "节点启动插件指纹自检：已上报 %d 个插件的指纹（与控制器不一致的将自动重新下发）")
	// POC 根目录加组件标识（2026-09-21）：旧 poc/ 目录残留时的告警（占位符序列 %s %s 必须与语言包一致）
	LangStr("scan.Init-04", "检测到旧版 POC 目录 %s：本版 POC 根目录已改为 %s（避免与控制器同目录部署时互相覆盖）。旧目录不会自动迁移，其中的 Go/WASM POC 如需保留，请在控制器上重新保存该 POC 以重新下发。")
	// 日志收集（2026-09-22，见 scanFun/NodeLog.go）
	LangStr("scan.NodeLog-01", "日志收集：上报本机日志清单 %d 个文件")
	LangStr("scan.NodeLog-02", "日志收集：解析指令失败: %v")
	LangStr("scan.NodeLog-03", "日志收集：已回传日志 %d 个文件（跳过 %d 个，共 %d 字节）")
	LangStr("scan.NodeLog-04", "日志收集：按控制器指令删除本机日志 %d 个（跳过 %d 个：哈希不一致或文件不存在）")
	// 任务日志上报（2026-09-22，见 confType/TaskLogReport.go）
	LangStr("scan.TaskLogReport-01", "任务日志上报：读取任务日志失败（任务=%s）: %v")
	LangStr("scan.TaskLogReport-02", "任务日志上报失败（任务=%s）: %v")
	LangStr("scan.TaskLogReport-03", "任务日志上报：任务=%s 结果=%s 字节=%d")
	LangStr("scan.TaskLogPull-01", "任务日志拉取：解析请求失败: %v")
	LangStr("scan.TaskLogPull-02", "任务日志拉取：本端没有该任务的日志（任务=%s）: %v")
	LangStr("scan.TaskLogPull-03", "任务日志拉取：任务=%s 字节=%d（文件可能仍被写句柄持有，已按需重开读全文）")
	LangStr("scan.LanguageSync-01", "语言同步：显示语言已切换为 [%s]")
	LangStr("scan.LanguageSync-02", "语言同步：控制器语言为 [%s]，本端为 [%s]，正在对齐")
	LangStr("scan.LanguageSync-03", "语言同步：与控制器语言一致（%s），无需切换")
	LangStr("scan.LanguageSync-04", "语言同步：查询控制器语言失败: %v")
	// 开发者模式（2026-10-09）：控制器下发日志级别，debug 时本端 debug 日志实时推送 GUI
	LangStr("scan.LogLevel-01", "已按控制器设置日志级别：%s（debug=本端调试日志实时推送到 GUI 日志信息）")
	// 被动流量超期清理（2026-10-09，见 scanFun/passiveCleaner.go 与 passiveCleanCommands.go）
	LangStr("scan.PassiveClean-01", "超期清理被动流量：任务[%s]（未创建任务 / 已删除任务 / 节点离线残留），保留期 %d 天")
	LangStr("scan.PassiveClean-02", "超期清理被动流量失败 task=%s path=%s: %v")
	LangStr("scan.PassiveClean-03", "被动流量保留期已更新为 %d 天")
	LangStr("scan.PassiveClean-04", "被动流量清理指令：原因=%s，本轮清理 %d 个任务")
	LangStr("scan.PassiveClean-05", "被动流量清理：任务[%s]，原因=%s")

	LangStr("scan.httpReplay-01", "重放数据 %s 包解析json错误: %v")
	LangStr("scan.httpReplay-02", "重放数据包Http请求包 %s 解析错误: %v")
	LangStr("scan.httpReplay-03", "http包 %s 请求错误: %v")
	LangStr("scan.httpReplay-04", "[%s]重放数据包完成,请求Url地址为:[%s]")
	// 复用连接批量重放（2026-12-22）
	LangStr("scan.httpReplayReuse-01", "复用连接重放 %s 连接目标不一致: %s 与 %s")
	LangStr("scan.httpReplayReuse-02", "[%s]复用连接重放完成: 共 %d 个数据包, 目标 [%s]")
	LangStr("scan.httpReplayReuse-03", "复用连接重放结果回传失败: %v")
	LangStr("scan.httpReplayReuse-04", "复用连接重放 %s 失败: %v")

	LangStr("scan.httpBrute-01", "爆破参数解析json错误: %v")
	LangStr("scan.httpBrute-02", "爆破任务 %s 启动失败: %v")
	LangStr("scan.httpBrute-03", "爆破任务 %s 已启动: 组合总数 %d, 线程数 %d")
	LangStr("scan.httpBrute-04", "爆破任务 %s 收到停止指令")
	LangStr("scan.httpBrute-05", "爆破任务 %s 异常: %v")
	LangStr("scan.httpBrute-06", "爆破任务 %s 结束: 组合总数 %d, 用户停止=%v")
	LangStr("scan.httpBrute-07", "爆破结果回传失败: %v")
	LangStr("scan.httpBrute-08", "爆破任务 %s 暂停状态已切换: paused=%v")
	LangStr("scan.httpBrute-09", "爆破结果编码异常（该条按原样推送）: %v")
	LangStr("scan.httpBrute-10", "爆破任务 %s once 步骤 %v 执行失败（后续步骤引用到空值继续）: %v")
	// 2026-11-07：MCP 触发的爆破自动报告（AutoRecord=true，无 GUI 接收 push 帧的场景）
	LangStr("scan.httpBrute-12", "爆破任务 %s 自动报告上报控制器失败: %v")
	LangStr("scan.httpBrute-13", "爆破任务 %s 自动报告已上报控制器[%s]: 命中行 %d 条")
	LangStr("scan.ForTraffic-01", "发送HTTP被动流量数据包[%s]错误:[%v]")
	LangStr("scan.ForTraffic-02", "发送Websocket被动流量数据包[%s]错误:[%v]")
	LangStr("scan.ForTraffic-03", "发送SSE被动流量数据包[%s]错误:[%v]")
	LangStr("scan.jsonSetTcpKeyConfig-01", "设置Hosts错误:[%v]")
	LangStr("scan.jsonSetTcpKeyConfig-02", "设置DNS服务器错误:[%v]")
	LangStr("scan.handleProxyTunnelData-01", "[扫描引擎-TCP]解析隧道数据失败:[%v]")
	LangStr("scan.decodeTunnelPayload-01", "[扫描引擎-TCP]Base64解码失败，使用原始字符串:[%v]")
	LangStr("scan.handleClientRegister-01", "[扫描引擎-TCP]注册成功")
	LangStr("scan.MitmStop-01", "解析停止任务Json数据 %+v 错误: %v")
	LangStr("scan.MitmStop-02", "%s 发送Tcp数据错误: %v")
	LangStr("scan.MitmStop-03", "停止MITM代理失败: %v")
	LangStr("scan.MitmStop-04", "%s 发送Tcp数据错误: %v")
	LangStr("scan.MitmStop-05", " 任务代理已停止")
	// 停止时按 TaskIde 找不到实例（2026-10-20）：原先是硬编码中文串，英文模式下也会显示中文
	LangStr("scan.MitmStop-07", "未找到任务[%s]的被动代理实例（可能已停止）")
	// 停止的幂等 / 端口兜底 / 断线释放（2026-11-26）：
	//   用户报障：停止偶发失败后既停不掉也起不了新端口，只能重启 GUI。
	//   详情见 scanFun/StopMITMByTaskIde 与 releaseMitmOnControllerDisconnect 的注释。
	LangStr("scan.MitmStop-08", "任务[%s]在本节点没有被动代理实例，按已停止处理（幂等）")
	LangStr("scan.MitmStop-09", "任务[%s]在本节点无实例；按端口兜底释放端口 %d 上原属任务[%s]的实例")
	LangStr("scan.MitmStop-10", "与控制器连接断开，释放本节点 %d 个被动代理实例")
	LangStr("scan.MitmStop-11", "与控制器连接断开后释放被动代理实例失败: %v")
	LangStr("scan.MitmStart-01", "%s 扫描节点解析端口监听Json数据错误 %v")
	LangStr("scan.MitmStart-02", "%s 启动MITM代理引擎（多实例模式）")
	LangStr("scan.MitmStart-03", "配置Hosts数据 %s 错误: %v")
	LangStr("scan.MitmStart-04", "任务 %s 扫描节点 MITM代理启动失败: %v 结构体数据 %+v")
	LangStr("scan.MitmStart-05", "扫描节点 MITM代理启动失败")
	LangStr("scan.MitmStart-06", "[%s]- MITM代理已成功启动（多实例模式），HTTPS流量将根据控制器端口路由到对应的MITM实例,代理端口 %s")
	LangStr("scan.MitmStart-07", "(HTTP/socks4/socks5)代理端口:")
	LangStr("scan.MitmStart-08", "[%s]-TCP发送启动MItm错误 Error: %v")
	// 实例生命周期（2026-10-20）：注册表改为按 TaskIde 键控后的端口冲突/重启诊断。
	// 这些文案会经控制器原样显示到 GUI 的启动失败提示里，所以要写清"谁占着、该怎么办"。
	LangStr("scan.MitmStart-09", "代理端口 %d 已被本节点任务[%s]的被动代理监听占用，请改用其他端口，或先停止该任务")
	LangStr("scan.MitmStart-10", "代理端口 %d 监听失败（被其他程序占用）: %v，请更换端口后重试")
	LangStr("scan.MitmStart-11", "任务[%s]重复启动被动代理：先关闭其在端口 %d 上的旧实例，避免野实例占着端口且无法被停止")
	LangStr("scan.MitmStart-12", "任务[%s]的旧被动代理实例关闭失败（仍继续启动新实例）: %v")
	LangStr("scan.MitmStart-13", "任务标识(TaskIde)为空，无法启动被动代理监听")
	LangStr("scan.MitmStart-14", "代理端口 %d 被本节点任务[%s]的内部代理端口占用（该端口仅本机回环、不对外），请更换端口后重试")
	// MITM 上游 TLS 握手诊断（2026-10-22）：浏览器侧只会显示 SSL_ERROR_INTERNAL_ERROR_ALERT，
	// 真实原因（目标要求客户端证书 / 只支持历史套件 / 算法无法协商）必须写进节点日志。
	LangStr("scan.MitmTls-01", "上游 TLS 握手失败（目标 %s）: %v；浏览器侧会显示 SSL 错误。请确认目标是否要求客户端证书，或只支持 MITM 无法协商的加密算法")
	LangStr("scan.MitmTls-02", "上游 TLS 握手已自动降级兼容（目标 %s），镜像握手首次失败原因: %v")
	LangStr("scan.MitmTls-03", "上游请求 TLS 错误（目标 %s）: %v")
	LangStr("scan.MitmTls-04", "上游请求错误（目标 %s）: %v")
	LangStr("scan.MitmTls-05", "普通 TLS 握手失败，已自动改用国密（SM2/TLCP）握手成功（目标 %s），原始错误: %v")
	// 系统代理探测（2026-10-15 引入；2026-10-17 改为"只提示、不代填"）：扫描节点本机设了
	// HTTP_PROXY / 系统代理时，启动被动监听会探测它；**不再**自动填入「被动流量代理设置」，
	// 只打印这条明细提示用户"下游可能从该代理出口发出"。
	// %s = 命中的环境变量名（HTTP_PROXY / HTTPS_PROXY / ALL_PROXY），%s = 规范化代理地址
	LangStr("scan.SystemProxy-01", "扫描节点检测到全局系统代理 %s=%s，在 MITM 抓包过程中下游请求可能会从该代理出口发出（安全测试同样可能受影响）；如非本意请取消该代理后重新启动监听")
	// 例外分支：探测到的代理端口**就是本任务 MITM 的监听端口** ⇒ 用户是刻意把系统代理指向
	// 本 MITM 以便抓包（抓包的正常前提），不再提示。
	// %s = 规范化代理地址，%s = 本任务 MITM 监听端口
	LangStr("scan.SystemProxy-02", "扫描节点检测到的系统代理 %s 与本任务 MITM 监听端口 %s 一致，视为用户刻意指向本 MITM 抓包，不再提示")
	// MITM 根证书（2026-09-23）：控制器统一下发 + 系统信任库自动安装
	LangStr("scan.MitmCert-01", "直接以 https 访问代理端口：本机没有可用的 MITM 根证书，无法完成 TLS 握手（来源 %s）: %v")
	LangStr("scan.MitmCert-02", "直接以 https 访问代理端口：TLS 握手失败（来源 %s）: %v")
	LangStr("scan.MitmCert-03", "初始化 MITM 根证书失败: %v")
	LangStr("scan.MitmCert-04", "本机没有控制器下发的 MITM 根证书，已兜底自签一套（目录 %s，指纹 %s）；控制器注册时会下发统一证书并覆盖它")
	LangStr("scan.MitmCert-05", "已载入本机 MITM 根证书（指纹 %s）")
	LangStr("scan.MitmCert-06", "解析控制器下发的 MITM 根证书失败: %v")
	LangStr("scan.MitmCert-07", "应用控制器下发的 MITM 根证书失败: %v")
	LangStr("scan.MitmCert-08", "控制器下发的 MITM 根证书与本机一致（指纹 %s），无需处理")
	LangStr("scan.MitmCert-09", "已应用控制器下发的 MITM 根证书（指纹 %s，是否重启 MITM 实例 %v，目录 %s）")
	LangStr("scan.MitmCert-10", "解析自动安装根证书请求失败: %v")
	LangStr("scan.MitmCert-11", "本机没有可用的 MITM 根证书且生成失败: %v")
	LangStr("scan.MitmCert-12", "自动安装根证书成功（平台 %s，方式 %s，指纹 %s）")
	LangStr("scan.MitmCert-13", "自动安装根证书失败（平台 %s）: %s")
	LangStr("scan.MitmCert-14", "更换 MITM 根证书后停止旧 MITM 实例失败: %v")
	LangStr("scan.MitmCert-15", "更换 MITM 根证书后按原配置重建 MITM 实例失败（任务 %s）: %v")
	LangStr("scan.MitmCert-16", "回传自动安装根证书结果失败：本机尚未与控制器建立 TCP 连接（请求 %s）")
	LangStr("scan.MitmCert-17", "回传自动安装根证书结果失败（请求 %s）: %v")
	LangStr("scan.MitmCert-18", "上报本机 MITM 根证书状态失败: %v")
	LangStr("scan.MitmCert-19", "接收控制器下发的 MITM 根证书失败: %v")
	LangStr("scan.MitmCert-20", "控制器要求上传本机 MITM 根证书（目录 %s，指纹 %s）")
	LangStr("scan.MitmCert-21", "上传本机 MITM 根证书到控制器失败: %v")
	LangStr("scan.MitmCert-22", "本次无法上传 MITM 根证书：本机没有可用证书（%v）")
	LangStr("scan.MitmCert-23", "初始化国密 MITM 根证书失败（普通 HTTPS 抓包不受影响）: %v")
	LangStr("scan.MitmCert-24", "已生成国密 MITM 根证书（目录 %s，指纹 %s）")
	LangStr("scan.MitmCert-25", "已加载本机国密 MITM 根证书（指纹 %s）")
	LangStr("scan.MitmCert-26", "解析控制器下发的国密 MITM 根证书失败: %v")
	LangStr("scan.MitmCert-27", "应用国密 MITM 根证书失败: %v")
	LangStr("scan.MitmCert-28", "国密 MITM 根证书未变化（指纹 %s），无需重启代理")
	LangStr("scan.MitmCert-29", "已应用国密 MITM 根证书（指纹 %s，已重启代理=%v，目录 %s）")
	LangStr("scan.MitmCert-30", "处理国密 MITM 根证书下发失败: %v")
	LangStr("scan.AddHttpCapPack-01", "[%s]-扫描节点请求补全扫描HTTP数据包 %v 解析json错误: %v")
	LangStr("scan.AddWsCapPack-01", "[%s]-扫描节点请求补全扫描Websocket数据包 %v 解析json错误: %v")
	LangStr("scan.AddSSECapPack-01", "[%s]-扫描节点请求补全扫描SSE数据包 %v 解析json错误: %v")
	LangStr("scan.ReRequest-01", "设置Hosts-[%s]错误: %v")
	LangStr("scan.ReRequest-02", "重新请求完成,共: %s URL")
	LangStr("scan.ReRequest-03", "重新请求解析json数据 %s 错误: %v")
	LangStr("scan.TempHosts-01", "任务[%s]临时应用任务Hosts失败,已跳过本轮Cookie刷新: %v")
	LangStr("scan.TempHosts-02", "任务[%s]还原用户Hosts失败(任务Hosts可能残留,请检查系统hosts文件): %v")
	LangStr("scan.handleCommand2-01", "%s 停止被动代理MITM服务错误: %v")
	LangStr("scan.handleCommand2-02", "%s 停止对应的MITM实例服务错误: %v")
	LangStr("scan.handleCommand2-03", "原始数据 %s 执行系统命令错误: %v 结果:%v")

	LangStr("scan.AddVuln-01", "保存Poc漏洞解析json数据错误: %v 数据: %s")
	LangStr("scan.AddVuln-02", "保存Poc漏洞Yaml文件到磁盘错误: %v 数据: %s")
	LangStr("scan.AddVuln-03", "保存Poc漏洞解析json数据错误: %v 数据: %s")
	LangStr("scan.AddVuln-04", "Aes加密Poc错误: %v")
	// 2026-09-13：POC 同步删除专用键（此前 DeleteVulns 误用 scan.AddVuln-03，日志文案与参数个数都不对）
	LangStr("scan.DeleteVuln-01", "POC同步删除解析json数据错误: %v 数据: %s")
	// 2026-10-23：删除范围扩到 yaml + go + wasm（此前只删 yaml，Go/WASM 副本会永久残留）
	LangStr("scan.DeleteVuln-02", "POC同步删除完成: yaml %d 个, go %d 个, wasm %d 个（请求 %d 个）")
	LangStr("scan.GetAllVulnYaml-01", "枚举本地poc/cn/yaml漏洞错误: %s %v")
	LangStr("scan.AddZipVuln-01", "创建POC目录失败: %s %v")
	LangStr("scan.AddZipVuln-02", "解析POC压缩包失败: %s %v")
	LangStr("scan.AddZipVuln-03", "非法ZIP路径(疑似ZipSlip攻击): %s")
	LangStr("scan.AddZipVuln-04", "创建POC父目录失败: %s %v")
	LangStr("scan.AddZipVuln-05", "打开ZIP内POC文件失败: %s %v")
	LangStr("scan.AddZipVuln-06", "读取ZIP内POC文件失败: %s %v")
	LangStr("scan.AddZipVuln-07", "写入POC文件失败: %s %v")
	LangStr("scan.AddZipVuln-08", "base64解码poc压缩包数据文件名: %s  数据长度 %d 错误 %v")
	LangStr("scan.AddZipVuln-09", "扫描节点初始化压缩包Poc文件数据完成,文件个数 %d")
	LangStr("scan.QueueTaskInit-01", "任务扫描准备初始化,解析Json数据 %s 错误: %v")
	LangStr("scan.QueueTaskInit-02", "漏洞扫描请求控制器发送Http被动流量完成,总扫描Http被动流量包数量: %d")
	LangStr("scan.QueueTaskInit-03", "漏洞扫描请求控制器发送Websocket被动流量完成,总扫描WebSocket被动流量包数量: %d")
	LangStr("scan.QueueTaskInit-04", "漏洞扫描请求控制器发送SSE被动流量完成,总扫描SSE被动流量包数量: %d")

	LangStr("scan.QueueTaskInit-05", "任务扫描准备初始化,扫描任务名称[%s],扫描任务TaskIde [%s] 本次当前节点扫描的漏洞模版为[%v] \n扫描任务最大并发数[%d] 扫描任务基本配置信息[%+v]")

	// ---- Scanner 初始化 ----
	LangStr("scan.NewScanner-01", "POC扫描器初始化失败: VulnForm 参数不能为空 %v")
	LangStr("scan.NewScanner-02", "POC扫描器初始化跳过: POC [%s] 未启用")
	LangStr("scan.NewScanner-03", "POC扫描器初始化失败: 解析目标 BaseURL 错误 %v")
	// 本地 POC 库缺本任务要扫的 POC（2026-09-20）：与「POC 未启用」区分开，
	// 否则 map 未命中被零值表单伪装成"未启用"，掩盖真实原因。
	LangStr("scan.CopyData-01", "本地 POC 库缺少本任务要扫的 POC[%d/%d]个,已跳过;缺失ID: %s")
	// 停用 POC 提前跳过（2026-11-22 联调）：控制器已过滤下发，这里是兜底，汇总一条 WARN。
	LangStr("scan.CopyData-02", "本任务清单里有 %d 个处于停用状态的 POC,已跳过(不会扫描);停用ID: %s")

	// ---- Scanner.Run ----
	LangStr("scan.Scanner.Run-01", "POC扫描执行失败: %v")            // RequestConfigs 为空
	LangStr("scan.Scanner.Run-02", "POC扫描步骤执行失败: %v")          // 单个请求执行失败（索引在 %v 的错误正文里，勿再加 %d）
	LangStr("scan.Scanner.Run-03", "POC扫描匹配失败: 规则评估过程出现错误 %v") // 匹配规则执行失败

	// ---- Scanner.onVulnFound ----
	LangStr("scan.Scanner.onVulnFound-01", "POC扫描发现漏洞! 漏洞名称: %s, 目标URL: %s, 风险等级: %s") // 漏洞命中提示
	LangStr("scan.Scanner.onVulnFound-02", "构建漏洞详情失败,漏洞名称: %s")                        // 构建漏洞详情失败
	LangStr("scan.Scanner.onVulnFound-03", "上报漏洞 [%s] 到控制器失败: %v")                     // 上报漏洞到控制器失败

	// ---- 耗时对比漏洞延迟复验（2026-10-22，见 scanVuln/timeReconfirm.go）----
	LangStr("scan.TimeReconfirm-01", "漏洞[%s]的判定依赖耗时对比规则，已先入库；任务结束后复验 URL[%s]（当前待复验 %d 条）")
	LangStr("scan.TimeReconfirm-02", "任务扫描结束，等待 %d 秒让服务端恢复后再复验 %d 条耗时对比漏洞")
	LangStr("scan.TimeReconfirm-03", "任务已停止/暂停，取消 %d 条耗时对比漏洞的复验（已入库结果保留）")
	LangStr("scan.TimeReconfirm-04", "开始复验 %d 条耗时对比漏洞（命中保留，干净未命中则标记误报）")
	LangStr("scan.TimeReconfirm-05", "耗时对比漏洞[%s]复验执行失败（结果不可信，保留已入库结果）URL[%s]: %v")
	LangStr("scan.TimeReconfirm-06", "耗时对比漏洞[%s]复验干净未命中，已请求控制器标记为误报 URL[%s]")
	LangStr("scan.TimeReconfirm-07", "耗时对比漏洞[%s]复验仍命中，保留已入库结果 URL[%s]")
	LangStr("scan.TimeReconfirm-08", "耗时对比漏洞[%s]复验请求不完整/被跳过，无法确认，保留已入库结果 URL[%s]")
	LangStr("scan.TimeReconfirm-09", "耗时对比漏洞[%s]复验未命中但误报标记请求发送失败，保留已入库结果 URL[%s]: %v")
	LangStr("scan.TimeReconfirm-10", "待复验漏洞清单解析json错误: %v")
	LangStr("scan.TimeReconfirm-11", "任务[%s]查询待复验漏洞清单失败: %v")
	LangStr("scan.TimeReconfirm-12", "任务[%s]查询待复验漏洞清单超时(%d 秒)，跳过重启前遗留条目")
	LangStr("scan.TimeReconfirm-13", "POC 模版[%s]不存在，跳过待复验漏洞[%s]")
	LangStr("scan.TimeReconfirm-14", "耗时对比漏洞[%s]复验状态[%s]上报失败 URL[%s]: %v")

	// ---- Scanner.VerifyVuln 漏洞验证 ----
	LangStr("scan.VerifyVuln-01", "漏洞验证请求解析漏洞明细json错误: %v 数据: %s") // 解析漏洞明细失败
	LangStr("scan.VerifyVuln-02", "创建验证扫描器失败,漏洞[%s]错误: %v")        // 创建扫描器失败
	LangStr("scan.VerifyVuln-03", "验证漏洞[%s]扫描执行错误: %v")            // 验证扫描执行错误
	LangStr("scan.VerifyVuln-04", "验证漏洞[%s]目标[%s]完成,命中结果: %s")     // 验证完成
	LangStr("scan.VerifyVuln-05", "漏洞[%s]验证结果回传控制器失败: %v")         // 回传结果失败
	// 2026-10-23：POC 已被删除/不可执行时不能按"未命中→已修复"处理，改为回 ErrorCode
	LangStr("scan.VerifyVuln-06", "本地不存在该 POC（可能已被删除）")
	LangStr("scan.VerifyVuln-07", "该 POC 缺少请求配置，无法重新执行验证")
	LangStr("scan.VerifyVuln-08", "插件重验证已触发，暂未再次命中；漏洞状态保持不变（插件检测异步执行，结果将以新漏洞上报体现）")
	LangStr("scan.VerifyVuln-09", "验证插件漏洞: 重触发插件[%s]检测, 目标[%s]")
	// 2026-11-07：版本匹配类漏洞（vuln-cvelib）复检——重新探测目标识别版本，结论由控制器判定
	LangStr("scan.VerifyVuln-10", "版本匹配漏洞[%s]复检: 目标[%s] 观测组件版本 %v")
	// 2026-11-07：主机组件模板漏洞（vuln-host-comp-*）重探针验证
	LangStr("scan.VerifyVuln-14", "目标探针不通（连接失败或无响应），无法验证，漏洞状态保持不变")
	LangStr("scan.VerifyVuln-15", "验证主机组件漏洞[%s]目标[%s]完成: 识别=%v 版本=%s 命中结果: %s")

	// ---- Scanner 特权漏洞检测（PrivilegeVuln=1 内置漏洞）----
	LangStr("scan.privilegeVuln-01", "特权漏洞检测: 未实现的漏洞ID[%s] 名称[%s],跳过检测")                // 未实现的特权漏洞
	LangStr("scan.privilegeVuln-02", "特权漏洞检测: 开始检测漏洞ID[%s] 名称[%s] 目标[%s] ScanSeed[%d]") // 检测开始
	LangStr("scan.privilegeVuln-03", "特权漏洞检测: 漏洞ID[%s] 名称[%s] 检测命中,共发送[%d]个请求")         // 检测命中
	LangStr("scan.privilegeVuln-04", "特权漏洞检测: 漏洞ID[%s] 名称[%s] 未命中,共发送[%d]个请求")          // 未命中
	LangStr("scan.PrivilegeAuthz-01", "越权检测: 当前数据包不是高权限标记包,跳过对比 URL[%s]")
	LangStr("scan.PrivilegeAuthz-02", "越权检测: 任务未标记低权限数据包,跳过对比 URL[%s]")
	LangStr("scan.PrivilegeAuthz-03", "越权检测: 疑似越权(低权限会话可访问高权限接口) URL[%s] 高/低权限响应相似度[%.0f%%] 阈值[%d%%] 清空认证后相似度[%.0f%%]")
	LangStr("scan.PrivilegeAuthz-04", "越权检测: 判定为误报(无需认证亦可访问),不上报 URL[%s] 清空认证与替换认证的响应相似度[%.0f%%] 阈值[%d%%]")
	LangStr("scan.PrivilegeAuthz-05", "越权检测: 未命中 URL[%s] 高/低权限响应相似度[%.0f%%] 阈值[%d%%]")
	LangStr("scan.PrivilegeAuthz-06", "越权检测: 跳过静态资源(js/css/图片/字体等) URL[%s]")
	LangStr("scan.PrivilegeAuthz-07", "越权检测: 对比请求失败 URL[%s] 步骤[%s]")
	LangStr("scan.PrivilegeAuthz-08", "越权检测: 跳过破坏性方法(不重放) URL[%s] 方法[%s]")
	LangStr("scan.PrivilegeAuthz-09", "越权检测: 该高权限数据包本任务已对比过,跳过 URL[%s]")
	LangStr("scan.PrivilegeAuthz-10", "越权检测: 开始对比 URL[%s] 低权限标记包[%d]个 高权限认证头[%d]个")
	LangStr("scan.PrivilegeAuthz-11", "越权检测: 高权限基线不可用(状态码[%d] 响应体[%d]字节),跳过对比 URL[%s]")
	LangStr("scan.PrivilegeAuthz-12", "越权检测: 同URL的低权限标记包不参与对比(高低权限URL一致无需越权对比) URL[%s] 跳过[%d]个")
	LangStr("scan.privilegeTpl-01", "渲染用户自定义模板[%s]错误: %v")               // 模板渲染失败
	LangStr("scan.buildBaseRequest-01", "构造特权漏洞检测基础请求失败: 被动流量为空,任务[%s]") // 基础请求构造失败

	// ---- 404基线探测 ----
	LangStr("scan.notFound-01", "404基线探测: 域名[%s] 路径[%s] 状态码[%d] 响应长度[%d] 耗时[%d]ms") // 探测成功
	LangStr("scan.notFound-02", "404基线探测: 域名[%s] 路径[%s] 请求失败")                      // 探测失败
	LangStr("scan.notFound-03", "404基线探测: 域名[%s] 成功建立基线,候选[%d]个 基线长度[%d]")          // 基线建立
	// ---- 误报抑制：与随机页面基线的相似度比对（2026-09-22）----
	LangStr("scan.FpFilter-01", "误报抑制: 漏洞[%s] 目标[%s] 与随机页面基线相似度[%.2f](阈值[%.2f]), 判定为非漏洞不上报")
	LangStr("scan.FpFilter-02", "站点[%s] 已上报漏洞达[%d]条(阈值[%d]), 进入全量比对模式: 后续所有结果都与随机页面基线比对")
	// ---- 任务级 404 基线采样与误报闸门（2026-09-25）----
	LangStr("scan.FpFilter-03", "误报抑制: 漏洞[%s]响应页与任务404基线相似度[%.2f]超过阈值[%.2f],判定误报不上报 URL[%s]")
	LangStr("scan.NotFoundBase-01", "任务[%s]开始采样404基线,待采样域名[%d]个")   // 采样开始
	LangStr("scan.NotFoundBase-02", "任务[%s]404基线采样完成,共[%d]条样本")     // 采样完成
	LangStr("scan.NotFoundBase-03", "404基线域名级探测失败,域名[%s] URL[%s]")  // 域名级探测失败
	LangStr("scan.NotFoundBase-04", "404基线数据包级探测失败,域名[%s] URL[%s]") // 数据包级探测失败

	// ---- SQL 注入检测 ----
	LangStr("scan.sqlInjection-01", "SQL注入检测: 目标[%s] 方法[%s] 未发现可注入参数,跳过")                   // 无注入参数
	LangStr("scan.sqlInjection-02", "SQL注入检测: 目标[%s] 命中SQL注入漏洞,检测方式[%s] 共发送[%d]个请求")        // 命中SQL注入
	LangStr("scan.sqlInjection-03", "SQL注入检测: 发现[%d]个时间盲注候选,等待[%d]秒后复测确认(排除扫描导致网站变慢的误报)")   // 时间盲注延时复测
	LangStr("scan.sqlInjection-04", "SQL注入检测: 目标[%s] 待检测参数[%d]个:[%s], 布尔盲注轮数[%d] 联合注入[%v]") // 参数明细
	LangStr("scan.sqlInjection-05", "SQL注入检测: 目标[%s] 测试参数[%s]")                             // 单参数开始
	LangStr("scan.sqlInjection-07", "SQL注入检测: 目标[%s] 方法[%s] 建立基线请求失败")                      // 基线失败
	LangStr("scan.sqlInjection-08", "SQL注入检测: 目标[%s] 基线响应长度[%d] 耗时[%d]ms")                  // 基线详情
	LangStr("scan.sqlInjection-09", "SQL注入检测: 目标[%s] 参数[%s] 时间盲注候选,首次延时[%d]ms")             // 时间候选
	LangStr("scan.sqlInjection-10", "SQL注入检测: 目标[%s] [%d]个时间盲注候选复测后未确认(排除误报)")              // 复测未确认
	LangStr("scan.sqlInjection-11", "SQL注入检测: 目标[%s] 原始包响应已含数据库报错特征[%s],注入后出现相同特征不计入命中")    // 报错注入基线特征

	// ---- XSS 检测 ----
	LangStr("scan.xss-01", "XSS检测: 目标[%s] 方法[%s] 未发现可注入参数,跳过")                                  // 无注入参数
	LangStr("scan.xss-02", "XSS检测: 目标[%s] 命中反射型XSS漏洞,命中参数[%s] 共发送[%d]个请求")                      // 命中反射型XSS
	LangStr("scan.xss-03", "XSS检测: 目标[%s] 待检测参数[%d]个:[%s]")                                     // 参数明细
	LangStr("scan.xss-04", "XSS检测: 目标[%s] 测试参数[%s]")                                            // 单参数开始
	LangStr("scan.xss-05", "XSS检测: 目标[%s] 响应为JSON接口(Content-Type非HTML),浏览器不会将其渲染为HTML,跳过XSS判定") // JSON 响应闸门

	// ---- 未授权访问检测 ----
	LangStr("scan.unauthorized-01", "未授权访问检测: 目标[%s] 方法[%s] 请求中无认证信息可移除,跳过")                          // 无认证信息
	LangStr("scan.unauthorized-02", "未授权访问检测: 目标[%s] 命中未授权访问漏洞,共发送[%d]个请求")                           // 命中未授权访问
	LangStr("scan.unauthorized-03", "未授权访问检测: 目标[%s] 方法[%s] 请求失败")                                    // 请求失败
	LangStr("scan.unauthorized-04", "未授权访问检测: 目标[%s] 认证响应[%d]字节 无认证响应[%d]字节 相似度[%.2f]")               // 相似度对比
	LangStr("scan.unauthorized-05", "未授权访问检测: 目标[%s] 排除: %s")                                         // 排除原因
	LangStr("scan.unauthorized-06", "未授权访问检测: 目标[%s] 认证响应状态码[%d] 无认证响应状态码[%d] 排除: 仅状态码200且响应体非空参与判定") // 状态码闸门

	// ---- 目录浏览检测（vuln-000004）----
	LangStr("scan.dirBrowse-01", "目录浏览检测: 目标[%s] 未配置目录扫描模板标识符,跳过")              // 无模板标识符
	LangStr("scan.dirBrowse-02", "目录浏览检测: 目标[%s] 读取到目录扫描模板标识符[%s]")             // 模板标识符
	LangStr("scan.dirBrowse-03", "目录浏览检测: 目标[%s] 读取本地目录扫描模板[%s]失败")             // 模板读取失败
	LangStr("scan.dirBrowse-04", "目录浏览检测: 目标[%s] 目录字典为空,跳过")                    // 空字典
	LangStr("scan.dirBrowse-05", "目录浏览检测: 目标[%s] 扫描模式[%s] 基础路径[%d]个 字典路径[%d]个") // 扫描规模
	LangStr("scan.dirBrowse-06", "目录浏览检测: 目标[%s] 命中目录浏览漏洞")                     // 命中目录浏览
	LangStr("scan.dirBrowse-07", "目录浏览检测: 目录扫描模板标识符[%s]包含非法字符,跳过")              // 非法标识符
	LangStr("scan.dirBrowse-08", "目录浏览检测: 读取模板文件[%s]错误: %v")                    // 文件读取错误
	LangStr("scan.dirBrowse-09", "目录浏览检测: 解析模板[%s]错误: %v")                      // 解析错误
	LangStr("scan.dirBrowse-10", "目录浏览检测: 加载模板[%s] 名称[%s] 路径数[%d]")             // 模板加载
	// 命中特征词随日志输出（2026-10-20）：关键字同时写进漏洞匹配结果，便于误报调优（见 CLAUDE.md 3.692）
	LangStr("scan.dirBrowse-11", "目录浏览检测: 目标[%s] 命中目录浏览漏洞,命中特征[%s]")      // 命中+特征词
	LangStr("scan.dirBrowse-12", "目录字典按画像语言过滤: 目标[%s] 语言[%s]，过滤后字典 %d 项") // 2026-10-24 指纹画像收敛目录字典
	// 静态资源目标跳过汇总（2026-10-20）：按测试深度跳过 js/css/图片等资源文件，任务级只打一条
	LangStr("scan.PocStaticSkip-01", "按测试深度跳过静态资源目标:%d 个资源文件 URL,%d 个「数据包×漏洞」组合未下发扫描")

	// ---- 任意文件读取（vuln-000017）----
	LangStr("scan.fileRead-01", "任意文件读取检测: 目标[%s] 文件路径清单为空(模板专项规则未配置且无临时追加),跳过")
	LangStr("scan.fileRead-02", "任意文件读取检测: 目标[%s] 生效路径[%s] 本次临时追加[%s] 本次临时排除[%s]")
	LangStr("scan.fileRead-03", "任意文件读取检测: 目标[%s] 方法[%s] 无可注入参数点,跳过")
	LangStr("scan.fileRead-04", "任意文件读取检测: 目标[%s] 命中路径[%s]")
	LangStr("scan.fileRead-05", "任意文件读取检测: 目标[%s] 命中文件[%s] 参数点[%s] 请求数[%d]")
	LangStr("scan.fileRead-06", "任意文件读取检测: 目标[%s] 未命中 请求数[%d]")

	// ---- 目录扫描探测（vuln-000016，按专项规则 PathScanTplId 编号绑定目录扫描模版）----
	LangStr("scan.dirScan-01", "目录扫描探测: 编号[%s]在本地未匹配到目录扫描模版,回落内置全量模版编号[%d]")        // 编号未命中
	LangStr("scan.dirScan-02", "目录扫描探测: 专项规则 PathScanTplId 值[%s]非法,回落内置全量模版编号[%d]") // 规则值非法
	LangStr("scan.dirScan-03", "目录扫描探测: 枚举本地目录扫描模版[%s]失败: %v")                      // 枚举失败
	LangStr("scan.dirScan-04", "目录扫描探测: 按编号[%d]加载模版[%s] 路径数[%d]")                   // 按编号加载

	// ---- S3 存储桶检测（vuln-000005）----
	LangStr("scan.s3Bucket-02", "S3存储桶检测: 目标[%s] 命中S3/OSS存储桶配置漏洞") // 命中S3
	LangStr("scan.s3Bucket-03", "S3存储桶检测: 目标[%s] 上报漏洞失败: %v")      // 上报失败

	// ---- 全局应用错误检测（vuln-000006）----
	LangStr("scan.appError-02", "应用错误检测: 目标[%s] 命中关键报错信息[%s]")   // 命中应用错误
	LangStr("scan.appError-03", "应用错误检测: 目标[%s] 上报漏洞失败[%s]: %v") // 上报失败

	// ---- 全局敏感信息检测（vuln-000007）----
	LangStr("scan.sensitive-03", "敏感信息检测: 已加载专项漏洞规则[%d]条")           // 规则加载成功
	LangStr("scan.sensitive-04", "敏感信息检测: 目标[%s] 规则[%s] 上报漏洞失败: %v") // 上报失败
	LangStr("scan.sensitive-05", "敏感信息检测: 目标[%s] 命中敏感信息规则[%s]")      // 命中敏感信息
	// ---- 敏感信息误报抑制（2026-09-22）：非 2xx 不检测 + 反射型不检测 ----
	// 注意（2026-10-14，CLAUDE.md 3.628）：非 2xx 那条**已不再打日志**（用户明确"不需要打印"），
	// 相应键 scan.sensitive-09 已删除；白名单跳过键 scan.sensitive-06 也随之删除 ——
	// 主动 POC 扫描已不再套用白名单规则（URL 过滤只作用于采集阶段）。
	LangStr("scan.sensitive-08", "敏感信息检测跳过: 目标[%s] 规则[%s] 命中内容来自请求回显(反射型误报)")
	// 值级闸门（2026-10-20，见 CLAUDE.md 3.694）：把"只出现字段名"与"无意义 IP"的命中挡在门外
	LangStr("scan.sensitive-10", "敏感信息检测跳过: 目标[%s] 规则[%s] 命中值[%v]属无意义值(回环/未指定地址)")
	LangStr("scan.sensitive-11", "敏感信息检测跳过: 目标[%s] 规则[%s] 命中值[%v]就是被扫描目标自身的IP")
	// ---- 命令执行（RCE）检测（2026-10-14 新增，vuln-000018，见 scanVuln/privilegeVulnCmdExec.go）----
	// 确认手段是"由 shell 自己拼接出来的回显标记"（载荷字面量里不含该标记），
	// 因此参数回显型页面不会误报；01=无注入点跳过，02=命中，03=常见命令旁证（Debug）。
	LangStr("scan.cmdExec-01", "命令执行检测: 目标[%s] 方法[%s] 未发现可注入参数,跳过")
	LangStr("scan.cmdExec-02", "命令执行检测: 目标[%s] 命中命令执行漏洞,命中参数点[%s] 共发送[%d]个请求")
	LangStr("scan.cmdExec-03", "命令执行检测: 目标[%s] 参数点[%s] 常见命令旁证[%s] 命中签名[%s]")
	// ---- Shiro rememberMe 密钥爆破（2026-11-19 新增，vuln-000020，见 scanVuln/privilegeVulnShiro.go）----
	// 01=未检出 deleteMe 特征跳过；02=开始爆破；03=命中；04=全字典未命中；
	// 05=预算耗尽；06=判定 oracle 异常终止；07=内嵌字典为空；08=内嵌序列化载荷为空。
	LangStr("scan.shiroKey-01", "Shiro密钥爆破: 目标[%s] 未检出 rememberMe=deleteMe 特征,跳过爆破")
	LangStr("scan.shiroKey-02", "Shiro密钥爆破: 目标[%s] 检出 rememberMe 特征,开始密钥爆破 字典[%d]条(CBC→GCM 两模式)")
	LangStr("scan.shiroKey-03", "Shiro密钥爆破: 目标[%s] 命中密钥[%s] 模式[%s] 共发送[%d]个请求")
	LangStr("scan.shiroKey-04", "Shiro密钥爆破: 目标[%s] 密钥字典全部未命中(字典[%d]条),共发送[%d]个请求")
	LangStr("scan.shiroKey-05", "Shiro密钥爆破: 目标[%s] 请求预算已用尽(剩余额度[%d]),字典共[%d]条未全部尝试,可在专项规则调大 maxRequests")
	LangStr("scan.shiroKey-06", "Shiro密钥爆破: 目标[%s] 判定oracle异常(错误密钥未触发 rememberMe=deleteMe),继续爆破会产生误报,已终止")
	LangStr("scan.shiroKey-07", "Shiro密钥爆破: 内嵌密钥字典为空,跳过检测")
	LangStr("scan.shiroKey-08", "Shiro密钥爆破: 内嵌序列化载荷解码失败,跳过检测")
	// ---- 服务未授权访问：协议级检测器（2026-10-14 新增，见 scanVuln/serviceUnauth.go）----
	// 01=无认证拿到有效响应（命中，证据是服务返回的协议原文）；02=探测失败（Debug，服务可能没开）
	LangStr("scan.svcUnauth-01", "服务未授权检测: 目标[%s] 服务[%s] 端口[%d] 无认证即拿到有效响应,证据: %s")
	LangStr("scan.svcUnauth-02", "服务未授权检测: 目标[%s] 服务[%s] 端口[%d] 探测失败(服务可能未开启): %v")
	LangStr("scan.sensitive-07", "敏感信息检测: 规则正则无法编译,该规则不会命中(RE2 不支持前瞻/后顾/反向引用):%s 错误:%v") // 正则编译失败

	// ---- DNSLog 反连检测（vuln-000008）----
	LangStr("scan.dnsLog-01", "DNSlog检测: 反连平台未连接(ConnectSuccess=false)，跳过DNSlog专项检测") // 未连接反连平台
	LangStr("scan.dnsLog-02", "DNSlog检测: 反连域名为空(DnsLogUrl/PlatformUrl未配置)，跳过")        // 域名未配置
	LangStr("scan.dnsLog-03", "DNSlog检测: 未配置DNSlog Payload，跳过")                       // Payload 为空
	// ---- 模板级 OOB 反连判定（MatchType=oob，2026-09-20）----
	LangStr("scan.oob-01", "OOB 反连命中(%s): 域名=%s 来源IP=%s 时间=%s")                          // 模板级 OOB 命中（附证据三要素）
	LangStr("scan.oob-02", "OOB 反连未命中(等待 %d 毫秒超时): token=%s 域名=%s")                      // 未命中：不报错，交延时规则兜底
	LangStr("scan.dnsLog-04", "DNSlog检测: 目标[%s] 无可注入参数，跳过")                              // 无注入点
	LangStr("scan.dnsLog-05", "DNSlog检测: Payload[%s] 不含反连域名(*)，无法关联，跳过")                 // Payload 无 *
	LangStr("scan.dnsLog-06", "DNSlog检测: 目标[%s] 疑似命中[%d]个探测，等待4秒复查延迟到达的命中")              // 疑似命中等待
	LangStr("scan.dnsLog-07", "DNSlog检测: 目标[%s] 确认第[%d]轮命中(标记[%s])")                     // 确认轮命中
	LangStr("scan.dnsLog-08", "DNSlog检测: 目标[%s] 确认第[%d]轮未命中(标记[%s])，不认定漏洞")              // 确认轮未命中
	LangStr("scan.dnsLog-09", "DNSlog检测: 目标[%s] 3轮确认全部命中，认定DNSlog反连漏洞(标记[%s])")          // 认定漏洞
	LangStr("scan.dnsLog-10", "DNSlog检测: 延迟确认全部命中，认定DNSlog反连漏洞(域名[%s] 标记[%s])")          // 延迟确认认定
	LangStr("scan.dnsLog-11", "DNSlog检测: 收到控制器转发的[%s]命中记录，回溯最近500条匹配到探测(标记[%s])，执行3轮确认") // 转发命中回溯
	LangStr("scan.dnsLog-12", "DNSlog检测: 延迟确认重建扫描器失败(标记[%s]): %v")                       // 延迟确认失败
	LangStr("scan.dnsLog-13", "DNSlog检测: 延迟确认查询漏洞模板[%s]失败(标记[%s])，跳过")                   // 模板查询失败
	LangStr("scan.dnsLog-14", "DNSlog检测: 离线延时检测命中(目标[%s] 标记[%s])，已登记候选，任务结束后复确认")        // 离线延时命中
	LangStr("scan.dnsLog-15", "DNSlog检测: 离线批量oracle检查[%d]个探测，命中[%d]个，执行3轮确认")            // 批量oracle
	LangStr("scan.dnsLog-16", "DNSlog检测: 离线oracle确认3轮全部命中，上报漏洞(标记[%s])")                 // oracle确认上报
	LangStr("scan.dnsLog-17", "DNSlog检测: 任务结束复确认命中，上报漏洞(标记[%s]) 置信度30")                  // 复确认上报
	LangStr("scan.dnsLog-18", "DNSlog检测: 离线上报漏洞失败(域名[%s]): %v")                          // 离线上报失败
	LangStr("scan.dnsLog-19", "DNSlog检测: 离线oracle反查命中(标记[%s])，执行3轮确认")                   // 探针发出5秒后oracle命中

	// ---- POC 执行条件（RequestConfig.ExecuteCondition）----
	LangStr("scan.execCondition-01", "POC执行条件不满足,跳过本POC: 第[%d]个请求步骤 条件[%s]") // 执行条件不满足

	// ---- Scanner.executeRequest ----
	LangStr("scan.Scanner.executeRequest-01", "请求初始化失败: 解析 AdditionalParams 变量错误 %v") // AdditionalParams 解析失败
	LangStr("scan.Scanner.executeRequest-02", "请求初始化失败: 渲染请求 URL 模版错误 %v")            // URL 渲染失败
	LangStr("scan.Scanner.executeRequest-03", "请求初始化失败: 渲染请求协议头模版错误 %v")              // Headers 渲染失败
	LangStr("scan.Scanner.executeRequest-04", "请求初始化失败: 渲染 PostData 模版错误 %v")         // PostData 渲染失败
	LangStr("scan.Scanner.executeRequest-05", "HTTP请求失败: %v")                         // HTTP 请求重试失败
	LangStr("scan.Scanner.executeRequest-06", "响应体读取不完整，已按部分响应参与判定: %v")

	// ---- Scanner.renderRequestURL ----
	LangStr("scan.Scanner.renderRequestURL-01", "请求URL渲染失败: 模版渲染错误 %v") // URL 模版渲染失败

	// ---- Scanner.executeGoPocScan（Go 热加载 POC）----
	LangStr("scan.executeGoPocScan-01", "Go POC 漏洞[%s]源码为空，无法执行") // Go POC 源码为空
	LangStr("scan.executeGoPocScan-02", "Go POC 漏洞[%s]执行失败: %v")  // Go POC 执行失败
	LangStr("scan.executeGoPocScan-03", "Go POC 漏洞[%s]日志: %s")    // Go POC 调试日志

	// ---- Scanner.evalMatchRules ----
	LangStr("scan.Scanner.evalMatchRules-01", "匹配规则评估失败(参数解析): %v") // 规则 AdditionalParams 解析失败
	LangStr("scan.Scanner.evalMatchRules-02", "匹配规则评估失败(内容渲染): %v") // 规则 Content 渲染失败
	LangStr("scan.Scanner.evalMatchRules-03", "匹配规则评估失败(规则执行): %v") // 规则匹配执行失败

	// ---- RunBulkScan ----
	LangStr("scan.RunBulkScan-01", "批量扫描任务异常: goroutine panic, 详情: %v") // goroutine panic

	// ---- 原始报文步骤（RequestConfig.Unsafe，2026-12-26，见 rawRequest.go）----
	LangStr("scan.RawRequest-01", "原始报文请求: %s %s 漏洞[%s] 代理地址=%s")   // 按字节直发的原始报文请求
	LangStr("scan.RawRequest-02", "原始报文步骤建立连接失败: %v")                 // TCP/TLS/代理 CONNECT 失败
	LangStr("scan.RawRequest-03", "原始报文步骤目标无效: %v")                     // 无法从扫描基址确定主机
	LangStr("scan.RawRequest-04", "第 %d 步要求复用连接，但前面没有可复用的原始报文连接，已改为新建连接") // ReuseConn 无连接可复用
	LangStr("scan.RawRequest-05", "第 %d 步 [%s] 的连接在对端读取/写入时已断开，按无响应处理")           // 连接被服务端关闭

	LangStr("scan.StartScanPoc-01", "启动Web任务准备开始扫描 [%s-%s]")                      // 启动web扫描任务
	LangStr("scan.StartScanPoc-02", "Web扫描任务运行完成,扫描线程结束 [%s-%s]")                 // 启动web扫描任务
	LangStr("scan.StartScanPoc-03", "任务[%s-%s]已收到停止/暂停信号，跳过POC扫描")                // 2026-10-21 准备阶段停止
	LangStr("scan.StartScanPoc-04", "任务[%s-%s]在404基线采样后收到停止/暂停信号，跳过POC扫描")        // 2026-10-21 准备阶段停止
	LangStr("scan.StartScanPoc-05", "任务[%s-%s]已按用户请求停止/暂停，扫描线程结束")                // 2026-10-21 停止/暂停收尾
	LangStr("scan.ForTaskStart-01", "计算Web扫描任务[%s-%s]URL地址Hash完成,共发现可扫描URL[%d]个") // 启动web扫描任务
	LangStr("scan.ForTaskStart-03", "工作量进度预计算完成: 总工作量[%d] 数据包[%d] POC[%d]")       // 2026-09-10 工作量进度（特权漏洞按发包量加权）
	// 网站指纹画像 / POC 适用性 DryRun（2026-10-22）
	LangStr("scan.WebFingerprint-01", "站点画像: 域名=%s 识别结果=%s")                                                               // 每域名一行画像摘要
	LangStr("scan.WebFingerprint-02", "指纹过滤(DryRun): 任务=%s 域名=%s POC总数=%d 适用=%d 本应跳过=%d（语言不匹配=%d 框架不匹配=%d 负证据=%d 未标注=%d）") // 每域名 DryRun 统计
	LangStr("scan.WebFingerprint-03", "指纹过滤配置为 on，但当前版本仅支持 dry-run，已按 dry-run 处理: 任务=%s")                                  // on 模式降级提示
	LangStr("scan.WebFingerprint-04", "站点画像构建失败: %v")                                                                      // 词表/规则加载失败
	LangStr("scan.WebFingerprint-05", "指纹过滤汇总(DryRun): 任务=%s 域名数=%d POC总数=%d 适用=%d 本应跳过=%d")                               // 任务级汇总
	LangStr("scan.WebFingerprint-06", "指纹过滤: 任务=%s 域名数=%d POC总数=%d 适用=%d 实际跳过=%d（语言不匹配=%d 框架不匹配=%d 负证据=%d 未标注=%d）")        // on 模式实际跳过
	LangStr("scan.WebFingerprint-07", "主动指纹探测完成: 域名=%s 首页状态=%d favicon状态=%d robots状态=%d")                                  // 主动探测摘要
	LangStr("scan.WebTaskScan-01", "web扫描任务[%s-%s]开始扫描数据包URL[%s]")                                                         // 启动web扫描任务
	LangStr("scan.NewPocScan-01", "web扫描任务[%s-%s]已取消停止扫描URL位置[%s]")                                                        // 启动web扫描任务
	LangStr("scan.ModifyTaskType-01", "修改任务状态解析Json数据[%s]错误: %v")                                                          // 修改任务状态
	LangStr("scan.ModifyTaskType-02", "用户申请扫描节点修改任务[%s]状态为[%s]")                                                           // 修改任务状态
	LangStr("scan.ModifyTaskType-03", "用户申请扫描节点任务[%s]状态为停止,已发送停止信号")                                                       // 修改任务状态
	LangStr("scan.ModifyTaskType-04", "用户申请扫描节点任务[%s]状态为暂停,已发送暂停信号")                                                       // 修改任务状态
	LangStr("scan.ModifyTaskType-05", "任务[%s]等待扫描执行退出超时(%s)，仍回报状态变更结果")                                                    // 2026-10-21 暂停/停止回执
	LangStr("scan.ModifyTaskType-06", "上报任务[%s]状态变更结果失败: %v")                                                              // 2026-10-21 暂停/停止回执
	LangStr("scan.TaskStatusText-00", "已停止")
	LangStr("scan.TaskStatusText-01", "等待调度")
	LangStr("scan.TaskStatusText-02", "正在扫描")
	LangStr("scan.TaskStatusText-03", "暂停扫描")
	LangStr("scan.TaskStatusText-04", "扫描完成")
	LangStr("scan.TaskStatusText-05", "正在排队")
	LangStr("scan.TaskStatusText-06", "扫描异常")
	LangStr("scan.TaskStatusText-07", "已取消")
	LangStr("scan.TaskStatusText-08", "未知状态")
	LangStr("scan.TaskStatusText-Suspended", "已挂起")
	LangStr("scan.TaskHealth-01", "任务[%s]域名[%s]连续失败[%d]次，并发[%d]降至[%d]，暂停[%d]秒后继续")
	LangStr("scan.TaskHealth-02", "任务[%s]域名[%s]连续失败[%d]次，并发[%d]无法继续降低，任务挂起，每[%d]分钟探测一次目标")
	LangStr("scan.TaskHealth-03", "任务[%s]目标恢复响应，已从挂起状态恢复，当前并发[%d]")
	LangStr("scan.TaskHealth-04", "任务[%s]域名[%s]响应耗时[%.0f]ms超过阈值[%.0f]ms（3倍基准[%.0f]ms，最低6秒），触发降并发（并发[%d]降至[%d]）")
	LangStr("scan.TaskHealth-05", "任务[%s]域名[%s]连续失败[%d]次，但目标[%s]仍可访问，判定为单条请求超时/错误，不降并发")
	LangStr("scan.TaskHealth-06", "任务[%s]目标响应恢复正常，并发由[%d]逐步恢复至[%d]（上限为用户设置[%d]）")
	LangStr("scan.TaskHealth-07", "任务[%s]健康探测使用 %d 个原始接口: %v")
	LangStr("Ctl.ChangeLanguage-01", "用户%s设置显示语言,但保存默认启动语言失败:%v")
	LangStr("Ctl.ChangeLanguage-02", "节点%s修改语言成功,建议重启所有程序后生效!")

	LangStr("scan.SavePathScanTemplate-01", "保存目录扫描模版失败,Json数据错误:%v")
	LangStr("scan.SavePathScanTemplate-02", "保存目录扫描模版失败:%v")
	LangStr("scan.SavePathScanTemplate-03", "保存目录扫描模版成功:%s")
	LangStr("scan.DelPathScanTemplate-01", "批量删除目录扫描模版失败,Json数据错误:%v")
	LangStr("scan.DelPathScanTemplate-02", "批量删除目录扫描模版失败:%v")
	LangStr("scan.DelPathScanTemplate-03", "批量删除目录扫描模版[%d]个成功")

	LangStr("scan.PathScanAllTpl-01", "批量删除目录扫描模版失败,Json数据错误:%v")
	LangStr("scan.PathScanAllTpl-02", "保存扫描字典模版%s失败:%v")
	LangStr("scan.PathScanAllTpl-03", "收到控制器发送扫描字典模版，保存扫描字典模版成功%s")
	LangStr("scan.DelPathScanDir-01", "控制器请求删除默认模版目录失败%v")
	LangStr("scan.DelPathScanDir-02", "控制器请求删除默认模版目录成功")
	LangStr("scan.SaveDnsLogPluginConfig-01", "保存DNSLog配置解析json错误 %v")
	LangStr("scan.SaveDnsLogPluginConfig-02", "DNSLog配置平台URL不能为空,保存配置无效,请填写平台URL地址!")
	LangStr("scan.SaveDnsLogPluginConfig-03", "DNSLog配置Payload不能为空,请勾选Payload后再试!")
	LangStr("scan.SaveDnsLogPluginConfig-04", "写出DNSLog配置失败,请检查CtlConfig目录是否有可写权限!")
	LangStr("scan.SaveDnsLogPluginConfig-05", "接收解析DNSLog配置成功")
	LangStr("scan.SaveDnsLogPluginConfig-06", "收到空的DNSLog配置，已忽略")
	// 全局扫描过滤规则（扫描前门禁，2026-09-21）
	LangStr("scan.ScanFilter-01", "保存全局扫描过滤规则解析json错误 %v")
	LangStr("scan.ScanFilter-02", "接收全局扫描过滤规则成功:共%d条规则(启用%d条),总开关%v,指纹%s")
	LangStr("scan.ScanFilter-03", "全局扫描过滤规则命中,已跳过请求:%s 漏洞:%s 规则:%s")
	LangStr("scan.ScanFilter-04", "写出全局扫描过滤规则本地缓存失败 %v")
	LangStr("scan.ScanFilter-05", "本地缓存的全局扫描过滤规则内置规则已升级到 v%d,共 %d 条规则")
	LangStr("scan.ScanFilter-06", "任务[%s]全局扫描过滤规则剔除数据包 %d 个(共 %d 个),枚举写链接 %d 条")
	LangStr("scan.ScanFilter-07", "任务[%s]全局扫描过滤规则剔除数据包:%s 原因:%s")
	LangStr("scan.ScanFilter-08", "任务[%s]全局扫描过滤规则枚举写链接:%s 锚文本:%s 命中规则:%s")
	LangStr("scan.AddPluginPackage-01", "应用插件[%s]下发成功，已加载:%s 跳过:%s")
	LangStr("scan.AddPluginPackage-02", "应用插件[%s]安装失败: %v")
	LangStr("scan.AddPluginConfig-01", "应用插件[%s]配置保存失败: %v")
	LangStr("scan.AddPluginConfig-02", "应用插件[%s]配置已更新，插件运行时已重载")
	// 插件自定义指令（2026-10-22，见 scanFun/PluginCommand.go；平台不解析业务语义）
	LangStr("scan.PluginCommand-01", "收到插件指令：插件=%s 指令=%s 来源=%s")
	LangStr("scan.PluginCommand-02", "插件指令执行失败：插件=%s 指令=%s 错误=%s")
	LangStr("scan.PluginCommand-03", "插件指令执行完成：插件=%s 指令=%s 结果=%s")
	LangStr("scan.DeletePluginPackage-01", "Plugin [%s] deletion failed: %v")
	LangStr("scan.DeletePluginPackage-02", "Plugin [%s] deleted, loaded: %s skipped: %s")
	LangStr("scan.wasmApp-01", "%s")
	LangStr("scan.QueueTaskInit-06", "任务[%s]应用插件过滤漏洞 %d 个，剩余扫描漏洞 %d 个")
	LangStr("scan.QueueTaskInit-07", "任务[%s]应用插件过滤流量包 %d 个")
	LangStr("scan.QueueTaskInit-08", "任务[%s]开始自动化爬虫：按勾选URL爬取同域链接，爬虫深度 %d 层")
	LangStr("scan.QueueTaskInit-09", "任务[%s]自动化爬虫后扫描目标 %d 个，本节点HTTP被动流量包 %d 个")
	// 重复下发被忽略（2026-10-15）：控制器在节点上报完成前会把同一份分配再发一次，
	// 节点侧判重后忽略，避免同一任务并发跑出多份完整扫描（见 confType/TaskAssignment.go）
	LangStr("scan.QueueTaskInit-10", "忽略重复下发的任务分配（本节点正在扫同一份）: 任务[%s] POC[%d] 数据包[%d]")
	// 准备阶段收到停止/暂停（2026-10-21）：GlobalTaskManager 里还没注册扫描协程，
	// 用独立的停止标记拦住爬虫与扫描启动，避免"已点暂停却整轮照扫"
	LangStr("scan.QueueTaskInit-11", "任务[%s]在数据包准备阶段收到停止/暂停信号，跳过自动化爬虫与扫描")
	LangStr("scan.QueueTaskInit-12", "任务[%s]在扫描启动前收到停止/暂停信号，不进入 POC 扫描")
	// 混合任务（2026-10-25，见 CLAUDE.md 3.813）：Web 任务勾选「主机扫描」开关（HostScanConf 带值），
	// Web POC 扫描完成后附带跑主机扫描，收尾上报由主机阶段统一执行
	LangStr("scan.QueueTaskInit-13", "任务[%s] Web 扫描完成，开始附带主机扫描（混合任务）：目标 %d 个")
	// 混合任务端口阶段先行（2026-10-28）：Web 任务勾选「主机扫描」+「自动爬虫」时，
	// 端口扫描/服务识别在爬虫之前执行，发现的 HTTP 端点注入爬虫起点与扫描目标
	LangStr("scan.QueueTaskInit-14", "任务[%s] 混合任务：开始主机扫描端口阶段（Web 扫描前），目标 %d 个")
	LangStr("scan.HostCrawl-01", "任务 %s 主机扫描发现 %d 个 HTTP 服务端点，过滤后保留 %d 个并加入自动化爬虫起点与扫描目标（域名/IP 不符 %d 个，范围不符 %d 个）")
	// 主机发现端口启用爬虫（2026-10-29）：开关打开但取不到勾选主机时不能注入，避免越界
	LangStr("scan.HostCrawl-03", "任务 %s 主机扫描发现 %d 个 HTTP 服务端点，但取不到勾选 URL 的域名/IP，已跳过注入")
	LangStr("scan.HostCrawl-04", "任务 %s 主机扫描发现 %d 个 HTTP 服务端点，按勾选域名/IP 与扫描范围过滤后无可用端点（域名/IP 不符 %d 个，范围不符 %d 个）")
	LangStr("scan.HostCrawl-05", "任务 %s 仅启用「主机发现端口启用爬虫」，本轮未发现可爬取的 HTTP 端点，跳过爬虫")
	LangStr("scan.AutoCrawl-01", "自动化爬虫：任务 %s 没有可用的爬取起点（勾选的URL为空或都无法解析），跳过")
	LangStr("scan.AutoCrawl-02", "任务 %s 自动化爬虫完成：深度 %d，抓取页面 %d 个，产出数据包 %d 条，全局过滤规则丢弃 %d 条，无头浏览器渲染 %d 页，回传体积 %d 字节，提前结束=%v")
	LangStr("scan.AutoCrawl-03", "自动化爬虫：安全测试代理 %s 不可用，本次不爬取: %v")
	LangStr("scan.AutoCrawl-04", "自动化爬虫：安全测试代理地址 %s 无法解析，本次不爬取: %v")
	LangStr("scan.AutoCrawl-05", "自动化爬虫：抓取页面 %s 失败: %v")
	LangStr("scan.AutoCrawl-06", "自动化爬虫：读取页面 %s 响应体失败: %v")
	LangStr("scan.AutoCrawl-07", "任务 %s 自动化爬虫被用户停止/暂停打断，已提前结束（已爬到的 %d 条数据包仍会回传控制器）")
	LangStr("scan.AutoCrawl-08", "自动化爬虫：地址 %s 命中全局扫描过滤规则（规则 %s），已丢弃")
	LangStr("scan.AutoCrawl-09", "自动化爬虫：无头浏览器启动失败，本轮禁用浏览器回退: %v")
	LangStr("scan.AutoCrawl-10", "自动化爬虫：页面 %s 直接访问无产出，已用无头浏览器重取（状态 %d，页面 %d 字节）")
	LangStr("scan.AutoCrawl-11", "自动化爬虫：无头浏览器渲染页面 %s 失败: %v")
	LangStr("scan.AutoCrawl-12", "自动化爬虫：无头浏览器启用网络域失败: %v")
	LangStr("scan.AutoCrawl-13", "自动化爬虫：无头浏览器注入协议头失败: %v")
	LangStr("scan.AutoCrawl-14", "自动化爬虫：无头浏览器导航 %s 失败: %v")
	LangStr("scan.AutoCrawl-15", "任务 %s 爬虫智能过滤：非文档类型跳过 %d 条，重复内容跳过 %d 条（均不作为扫描目标）")
	// 插件接管模式（2026-11-06）：无头浏览器爬虫插件登记接管后，引擎切为浏览器主导
	LangStr("scan.AutoCrawl-16", "自动化爬虫：无头浏览器重放 %s（%s）失败: %v")
	LangStr("scan.AutoCrawl-17", "任务 %s 自动化爬虫已由插件[%s]接管：无头浏览器主导（%s，浏览器 %s，非GET请求体重放=%v）")
	LangStr("scan.AutoCrawl-18", "自动化爬虫：种子 %s 命中全局扫描过滤规则（规则 %s），跳过非GET请求体重放，按 GET 渲染")
	LangStr("scan.AutoCrawl-19", "自动化爬虫：种子 %s 请求体 %d 字节超过重放上限 %d，按 GET 渲染")
	LangStr("scan.AutoCrawlRun-01", "任务 %s 自动化爬虫未产出结果，本次按原扫描目标继续: %v")
	LangStr("scan.AutoCrawlRun-02", "任务 %s 自动化爬虫结果上报控制器失败: %v")
	LangStr("scan.AutoCrawlRun-03", "任务 %s 自动化爬虫结果已上报控制器（末帧数据包 %d 条，共 %d 帧），等待落库回执")
	LangStr("scan.AutoCrawlRun-04", "任务 %s 自动化爬虫回执：控制器接收 %d 条，已标记完成爬取=%v，扫描目标 %d 个")
	LangStr("scan.AutoCrawlRun-05", "任务 %s 等待自动化爬虫回执超时（%s），本次按原扫描目标继续")
	LangStr("scan.AutoCrawlRun-06", "任务 %s 自动化爬虫批次 %d 上报控制器失败（数据包 %d 条）: %v")
	LangStr("scan.AutoCrawlRun-07", "任务 %s 自动化爬虫批次 %d 已上报（数据包 %d 条），继续爬取")
	LangStr("scan.AutoCrawlAck-01", "自动化爬虫回执解析json错误: %v")
	LangStr("scan.ClientCmdWorker-01", "ClientCmdWorker 异常崩溃，正在自我复活:%v")
	LangStr("scan.main-01", "[CRASH][%s] 程序崩溃，进程即将退出: panic=%v\n堆栈:\n%s")
	LangStr("scan.main-02", "崩溃兜底已就绪：stderr 已重定向到 system 日志（pid=%d path=%s）")
	LangStr("scan.main-03", "[CRASH][%s] 崩溃兜底安装失败（stderr 未重定向，崩溃现场可能不落盘）: path=%s err=%v")
	LangStr("scan.SafeGo-01", "会话协程 panic 已隔离（仅该会话/连接结束，节点继续运行）: 位置=%s panic=%v 堆栈=%s")

	LangStr("scan.HookRulesScanNodeList-01", "接收全局Hook规则,json数据长度异常:%v")
	LangStr("scan.HookRulesScanNodeList-02", "接收全局Hook规则解析json错误 %v")
	LangStr("scan.HookRulesScanNodeList-03", "接收全局Hook规则成功")

	LangStr("scan.SaveHookScanPack-01", "保存Hook流量劫持数据包失败,任务 TaskIde 不能为空")
	LangStr("scan.SaveHookScanPack-02", "保存Hook流量劫持任务%s数据包创建目录失败 %v")
	LangStr("scan.SaveHookScanPack-03", "保存Hook流量劫持任务%s数据包失败,json转换为byte错误 %v")
	LangStr("scan.SaveHookScanPack-04", "保存Hook流量劫持任务%s数据包失败,写到文件错误 %v")
	LangStr("scan.SaveHookScanPack-05", "保存Hook流量劫持任务%s数据包%s成功")

	LangStr("scan.GetHookPacketDetail-01", "获取Hook流量数据包,json数据长度异常:%v")
	LangStr("scan.GetHookPacketDetail-02", "获取Hook流量数据包,解析json错误 %v")
	LangStr("scan.GetHookPacketDetail-03", "获取Hook流量数据包失败,任务标识符TaskIde 包含非法字符")
	LangStr("scan.GetHookPacketDetail-04", "获取Hook流量数据包失败,数据包标识符PackIde 包含非法字符")
	LangStr("scan.GetHookPacketDetail-05", "获取Hook流量数据包失败,文件不存在")
	LangStr("scan.GetHookPacketDetail-06", "获取Hook流量数据包失败,读取Hook流量包文件失败:%v")
	LangStr("scan.GetHookPacketDetail-07", "获取Hook流量数据包失败,解析json文件错误:%v")
	LangStr("scan.GetHookPacketDetail-08", "获取Hook流量数据包失败,发送到gui界面错误:%v")

	LangStr("scan.DelHookScanTaskPack-01", "任务启动初始化 %s,删除全局Hook流量数据目录%s错误:%v")
	LangStr("scan.DelHookScanTaskPack-02", "任务启动初始化 %s,删除全局Hook流量数据目录%s成功")

	LangStr("scan.SaveBatchAddUrlFile-01", "任务批量添加URL文件数据 json解析错误: %v 数据: %s")
	LangStr("scan.SaveBatchAddUrlFile-02", "任务[%s]批量添加URL文件数据，写出文件失败,创建目录[%s]错误: %v")
	LangStr("scan.SaveBatchAddUrlFile-03", "任务[%s]批量添加URL文件数据，写出文件失败,异常的目录[%s]")
	LangStr("scan.SaveBatchAddUrlFile-04", "任务[%s]批量添加URL文件数据，写出文件失败,异常的文件路径[%s]")
	LangStr("scan.SaveBatchAddUrlFile-05", "任务[%s]批量添加URL文件数据，写出文件[%s]错误 %v")
	LangStr("scan.SaveBatchAddUrlFile-06", "任务[%s]批量添加URL文件数据，写出文件[%s]成功")
	LangStr("scan.SaveBatchAddUrlFile-07", "收到任务[%s]批量添加URL文件数据，本次跳过自动更新,原因可能是该任务不存在手工添加的URL或手工添加的URL地址与当前扫描节点完全一致")
	LangStr("scan.WaitSaveBatchAddUrlFileStatus-01", "任务[%s] 等待批量添加URL文件数据传送")
	LangStr("scan.WaitSaveBatchAddUrlFileStatus-02", "任务[%s] 批量添加URL文件数据 传送完成")
	LangStr("scan.WaitSaveBatchAddUrlFileStatus-03", "任务[%s] 批量添加URL文件数据 读取本地文件数据错误:%v")
	LangStr("scan.WaitSaveBatchAddUrlFileStatus-04", "任务[%s] 批量添加URL文件数据 初始化URL文件数据到全局流量列表完成")

	// ---- AI 派发内置漏洞检测（2026-09-17 新增）----
	LangStr("scan.BuiltinDetect-01", "内置检测: 查询 payload 清单, 类型[%s] 返回[%d]个类型定义") // 清单查询
	LangStr("scan.BuiltinDetect-02", "内置检测: 类型[%s] 命中[%v] 发送请求[%d]个 走代理[%v]")   // 检测完成
	LangStr("scan.BuiltinDetect-03", "内置检测: 结果回传控制器失败: %v (reqId=%s)")          // 结果回传失败
	LangStr("scan.BuiltinDetect-04", "内置检测: payload 清单回传控制器失败: %v (reqId=%s)")  // 清单回传失败

	// ── 原 fmt.Print* 直写文案（2026-09-18 抽取为语言键）──
	LangStr("scan.ClientHttpsWeb-01", "[黑名单] ⚠️  域名 %s 失败次数: %d")
	LangStr("scan.ClientHttpsWeb-02", "[黑名单] 🚫 新增黑名单域名: %s")
	LangStr("scan.ClientHttpsWeb-03", "[黑名单] 🗑️  清理过期黑名单: %s (失败次数: %d)")
	LangStr("scan.ClientHttpsWeb-04", "[清理] 🧹 关闭超时隧道: %s (存活: %v)")
	LangStr("scan.ClientHttpsWeb-05", "[黑名单] 🚫 域名在黑名单中，快速拒绝: %s")
	LangStr("scan.ClientHttpsWeb-06", "[扫描引擎-HTTPS] ❌ 连接MITM代理失败: %v")
	LangStr("scan.ClientHttpsWeb-07", "[扫描引擎-HTTPS] ✅ 已连接到MITM代理")
	LangStr("scan.ClientHttpsWeb-08", "[扫描引擎-HTTPS] ❌ 发送CONNECT失败: %v")
	LangStr("scan.ClientHttpsWeb-09", "[扫描引擎-HTTPS] 📤 已向MITM代理发送CONNECT: %s")
	LangStr("scan.ClientHttpsWeb-10", "[扫描引擎-HTTPS] ❌ 读取MITM响应失败: %v")
	LangStr("scan.ClientHttpsWeb-11", "[扫描引擎-HTTPS] 📥 MITM代理响应: %s")
	LangStr("scan.ClientHttpsWeb-12", "[扫描引擎-HTTPS] ❌ MITM代理返回错误")
	LangStr("scan.ClientHttpsWeb-13", "[扫描引擎-HTTPS] ✅ MITM代理隧道已建立")
	LangStr("scan.ClientHttpsWeb-14", "[扫描引擎-HTTPS] 📤 通知控制器隧道已建立")
	LangStr("scan.ClientHttpsWeb-15", "[扫描引擎-HTTPS] ✅ 隧道建立完成，等待双向转发数据")
	LangStr("scan.ClientHttpsWeb-16", "[扫描引擎] ⚠️  TCP连接不可用，使用默认控制器地址 127.0.0.1")
	LangStr("scan.ClientHttpsWeb-17", "[扫描引擎] 📡 TCP连接远程地址: %s")
	LangStr("scan.ClientHttpsWeb-18", "[扫描引擎] ✅ 解析控制器IP: %s")
	LangStr("scan.ClientHttpsWeb-19", "[扫描引擎] ⚠️  解析控制器IP失败，使用默认地址 127.0.0.1")
	LangStr("scan.ClientHttpsWeb-20", "[扫描引擎-HTTPS] 🔍 查找MITM实例: controllerPort=%s")
	LangStr("scan.ClientHttpsWeb-21", "[扫描引擎-HTTPS] 📝 提取端口号: %s -> %s")
	LangStr("scan.ClientHttpsWeb-22", "[扫描引擎-HTTPS] 📋 当前可用的MITM实例:")
	LangStr("scan.ClientHttpsWeb-23", "  - 端口: %s, MITM监听: %d, 运行状态: %v, 下游代理: %s")
	LangStr("scan.ClientHttpsWeb-24", "[扫描引擎-HTTPS] ✅ 找到匹配的MITM实例: %s -> %s (下游代理: %s)")
	LangStr("scan.ClientHttpsWeb-25", "[扫描引擎-HTTPS] ⚠️  未找到端口 %s 的精确匹配")
	LangStr("scan.ClientHttpsWeb-26", "[扫描引擎-HTTPS] ⚠️  未找到端口 %s 的配置，使用默认实例: %s")
	LangStr("scan.ClientHttpsWeb-27", "[扫描引擎-HTTPS] ⚠️  未找到端口 %s 的配置，使用第一个可用实例 %s: %s")
	LangStr("scan.ClientHttpsWeb-28", "[扫描引擎-HTTPS] ❌ 没有可用的MITM实例，使用默认地址: 127.0.0.1:9080")
	LangStr("scan.ClientHttpsWeb-29", "[扫描引擎-HTTPS] 🔌 MITM连接已关闭: %s")
	LangStr("scan.ClientHttpsWeb-30", "[扫描引擎-HTTPS] ⏰ 等待1秒后清理隧道: %s")
	LangStr("scan.ClientHttpsWeb-31", "[扫描引擎-HTTPS] 🗑️  隧道已清理: %s")
	LangStr("scan.ClientHttpsWeb-32", "[扫描引擎-HTTPS] 🔄 开始监听MITM代理数据: %s")
	LangStr("scan.ClientHttpsWeb-33", "[扫描引擎-HTTPS] ⏰ 连接空闲超时（%v无数据），关闭隧道: %s")
	LangStr("scan.ClientHttpsWeb-34", "[扫描引擎-HTTPS] ❌ 读取MITM数据错误: %v (RequestID: %s, Host: %s)")
	LangStr("scan.ClientHttpsWeb-35", "[扫描引擎-HTTPS] ❌ MITM代理主动关闭连接 (RequestID: %s, Host: %s)")
	LangStr("scan.ClientHttpsWeb-36", "[扫描引擎-HTTPS] ❌ 发送隧道数据失败: %v")
	LangStr("scan.ClientHttpsWeb-37", "[扫描引擎-HTTPS] 🔌 目标连接已关闭: %s")
	LangStr("scan.ClientHttpsWeb-38", "[扫描引擎-HTTPS] 🔄 开始监听目标服务器数据: %s")
	LangStr("scan.ClientHttpsWeb-39", "[扫描引擎-HTTPS] ⚠️  读取目标数据错误: %v")
	LangStr("scan.ClientHttpsWeb-40", "[扫描引擎-HTTPS] 📪 目标服务器关闭连接")
	LangStr("scan.ClientHttpsWeb-41", "[扫描引擎-HTTPS] 📥 从目标服务器收到 %d 字节")
	LangStr("scan.ClientHttpsWeb-42", "[扫描引擎-HTTPS] ✅ 已转发 %d 字节到控制器")
	LangStr("scan.ClientHttpsWeb-43", "[扫描引擎-HTTPS] ⚠️  未知的数据方向: %s")
	LangStr("scan.ClientHttpsWeb-44", "[扫描引擎-HTTPS] ❌ 写入MITM代理失败: %v")
	LangStr("scan.ClientHttpsWeb-45", "\\n[扫描引擎-HTTPS] 🛑 收到停止隧道通知")
	LangStr("scan.ClientHttpsWeb-46", "[扫描引擎-HTTPS] ❌ 解析停止数据失败: %v")
	LangStr("scan.ClientHttpsWeb-47", "[扫描引擎-HTTPS] 停止隧道: %s, 原因: %s")
	LangStr("scan.ClientHttpsWeb-48", "[扫描引擎-HTTPS] ✅ 已强制关闭MITM连接: %s")
	LangStr("scan.ClientHttpsWeb-49", "[扫描引擎-HTTPS] ℹ️  隧道已经关闭: %s")
	LangStr("scan.ClientHttpsWeb-50", "[扫描引擎-HTTPS] ⚠️  未找到隧道: %s")
	LangStr("scan.ClientHttpsWeb-51", "\\n[扫描引擎-专用隧道] 🌐 收到专用隧道请求")
	LangStr("scan.ClientHttpsWeb-52", "[扫描引擎-专用隧道] ❌ 解析请求数据失败: %v")
	LangStr("scan.ClientHttpsWeb-53", "[扫描引擎-专用隧道] ❌ 未找到专用端口")
	LangStr("scan.ClientHttpsWeb-54", "[扫描引擎-专用隧道] ❌ 请求格式错误")
	LangStr("scan.ClientHttpsWeb-55", "[扫描引擎-专用隧道] 📋 RequestID: %s")
	LangStr("scan.ClientHttpsWeb-56", "[扫描引擎-专用隧道] 🎯 目标: %s")
	LangStr("scan.ClientHttpsWeb-57", "[扫描引擎-专用隧道] 🔌 专用端口: %d")
	LangStr("scan.ClientHttpsWeb-58", "[扫描引擎-专用隧道] 🔗 连接控制器专用端口: %s")
	LangStr("scan.ClientHttpsWeb-59", "[扫描引擎-专用隧道] ❌ 连接控制器专用端口失败: %v")
	LangStr("scan.ClientHttpsWeb-60", "[扫描引擎-专用隧道] ✅ 已连接到控制器专用端口")
	LangStr("scan.ClientHttpsWeb-61", "[扫描引擎-专用隧道] 📝 从地址 %s 提取端口号: %s")
	LangStr("scan.ClientHttpsWeb-62", "[扫描引擎-专用隧道] 🔍 查找MITM引擎: controllerPort=%s")
	LangStr("scan.ClientHttpsWeb-63", "[扫描引擎-专用隧道] ❌ 未找到控制器端口 %s 对应的MITM引擎")
	LangStr("scan.ClientHttpsWeb-64", "[扫描引擎-专用隧道] 📋 当前可用的MITM引擎:")
	LangStr("scan.ClientHttpsWeb-65", "  - 端口: %s, MITM监听: %d, 运行状态: %v")
	LangStr("scan.ClientHttpsWeb-66", "[扫描引擎-专用隧道] 🔗 连接MITM代理: %s")
	LangStr("scan.ClientHttpsWeb-67", "[扫描引擎-专用隧道] ❌ 连接MITM代理失败: %v")
	LangStr("scan.ClientHttpsWeb-68", "[扫描引擎-专用隧道] ✅ 已连接到MITM代理")
	LangStr("scan.ClientHttpsWeb-69", "[扫描引擎-专用隧道] ❌ 发送CONNECT请求失败: %v")
	LangStr("scan.ClientHttpsWeb-70", "[扫描引擎-专用隧道] 📤 已发送CONNECT请求: %s")
	LangStr("scan.ClientHttpsWeb-71", "[扫描引擎-专用隧道] ❌ 读取MITM响应状态行失败: %v")
	LangStr("scan.ClientHttpsWeb-72", "[扫描引擎-专用隧道] ❌ MITM响应非200: %s")
	LangStr("scan.ClientHttpsWeb-73", "[扫描引擎-专用隧道] ❌ 读取MITM响应头失败: %v")
	LangStr("scan.ClientHttpsWeb-74", "[扫描引擎-专用隧道] ✅ MITM隧道已建立")
	LangStr("scan.ClientHttpsWeb-75", "[扫描引擎-专用隧道] 🔄 开始双向数据转发")
	LangStr("scan.ClientHttpsWeb-76", "[扫描引擎-专用隧道] 🛑 隧道关闭: %s")
	LangStr("scan.ClientHttpsWeb-77", "[MITM→专用隧道] ❌ 读取MITM失败 [%s]: %v")
	LangStr("scan.ClientHttpsWeb-78", "[MITM→专用隧道] ❌ 写入专用连接失败 [%s]: %v")
	LangStr("scan.ClientHttpsWeb-79", "[MITM→专用隧道] ✅ 转发结束 [%s], 总计: %d 字节")
	LangStr("scan.ClientHttpsWeb-80", "[专用隧道→MITM] ❌ 读取失败 [%s]: %v")
	LangStr("scan.ClientHttpsWeb-81", "[专用隧道→MITM] ❌ 写入MITM失败 [%s]: %v")
	LangStr("scan.ClientHttpsWeb-82", "[专用隧道→MITM] ✅ 转发结束 [%s], 总计: %d 字节")
	LangStr("scan.ClientHttpsWeb-83", "[扫描引擎] ❌ 解析请求数据失败: %v")
	LangStr("scan.ClientHttpsWeb-84", "[扫描引擎] ❌ 请求格式错误")
	LangStr("scan.ClientHttpsWeb-85", "\\n[扫描引擎-HTTP] 🚀 开始处理HTTP请求")
	LangStr("scan.ClientHttpsWeb-86", "[扫描引擎-HTTP] URL: %s")
	LangStr("scan.ClientHttpsWeb-87", "[扫描引擎-HTTP] 来自控制器端口: %s")
	LangStr("scan.ClientHttpsWeb-88", "[扫描引擎-HTTP] ❌ 创建请求失败: %v")
	LangStr("scan.ClientHttpsWeb-89", "[扫描引擎-HTTP] 📤 发送请求到目标服务器: %s")
	LangStr("scan.ClientHttpsWeb-90", "[扫描引擎-HTTP] ❌ 请求失败: %v")
	LangStr("scan.ClientHttpsWeb-91", "[扫描引擎-HTTP] ✅ 收到响应: %d %s")
	LangStr("scan.ClientHttpsWeb-92", "[扫描引擎-HTTP] ⚠️  读取响应体失败: %v")
	LangStr("scan.ClientHttpsWeb-93", "[扫描引擎-HTTP] 📦 响应体大小: %d 字节")
	LangStr("scan.ClientHttpsWeb-94", "[扫描引擎] ❌ 响应包含错误: %v")
	LangStr("scan.ClientHttpsWeb-95", "[扫描引擎] ✅ 准备发送响应: Status=%d, BodySize=%d")
	LangStr("scan.ClientHttpsWeb-96", "[扫描引擎] ❌ TCP连接不可用")
	LangStr("scan.ClientHttpsWeb-97", "[扫描引擎] 📤 发送响应回控制器: RequestID=%s")
	LangStr("scan.ClientHttpsWeb-98", "[扫描引擎] ❌ 发送响应失败: %v")
	LangStr("scan.ClientHttpsWeb-99", "[扫描引擎] ✅ 响应已发送回控制器")
	LangStr("scan.DnsLinux-01", "正在尝试还原 Linux DNS 为自动获取...")
	LangStr("scan.DnsLinux-02", "DNS 还原成功 (通过 resolvectl)")
	LangStr("scan.DnsLinux-03", "DNS 还原成功 (通过 nmcli)")
	LangStr("scan.DnsMac-01", "正在尝试还原 macOS DNS 为自动获取 (Empty)...")
	LangStr("scan.DnsMac-02", "DNS 还原成功 (通过 networksetup)")
	LangStr("scan.DnsWindows-01", "DNS设置成功 (通过 Windows API)")
	LangStr("scan.DnsWindows-02", "DNS设置成功 (通过 Netsh)")
	LangStr("scan.DnsWindows-03", "DNS设置成功 (通过 WMI/PowerShell)")
	LangStr("scan.DnsWindows-04", "正在尝试还原 DNS 为自动获取 (DHCP)...")
	LangStr("scan.DnsWindows-05", "DNS 还原成功 (通过 Windows API)")
	LangStr("scan.DnsWindows-06", "DNS 还原成功 (通过 Netsh)")
	LangStr("scan.DnsWindows-07", "DNS 还原成功 (通过 WMI/PowerShell)")
	LangStr("scan.DualProtocolProxy-01", "[双协议代理] ✅ 启动成功，监听端口: %d")
	LangStr("scan.DualProtocolProxy-02", "[双协议代理] 📋 支持协议: HTTP CONNECT, SOCKS5")
	LangStr("scan.DualProtocolProxy-03", "[双协议代理] ❌ 接受连接失败: %v")
	LangStr("scan.DualProtocolProxy-04", "[双协议代理] ❌ 读取协议标识失败: %v")
	LangStr("scan.DualProtocolProxy-05", "[双协议代理] 🔵 检测到SOCKS5协议")
	LangStr("scan.DualProtocolProxy-06", "[双协议代理] 🟢 检测到HTTP协议")
	LangStr("scan.DualProtocolProxy-07", "[SOCKS5→MITM] 🎯 目标地址: %s")
	LangStr("scan.DualProtocolProxy-08", "[SOCKS5→MITM] ❌ 连接MITM代理失败: %v")
	LangStr("scan.DualProtocolProxy-09", "[SOCKS5→MITM] ❌ 发送CONNECT请求失败: %v")
	LangStr("scan.DualProtocolProxy-10", "[SOCKS5→MITM] ❌ 读取MITM响应失败: %v")
	LangStr("scan.DualProtocolProxy-11", "[SOCKS5→MITM] ❌ MITM返回错误: %s")
	LangStr("scan.DualProtocolProxy-12", "[SOCKS5→MITM] ✅ 隧道建立成功，开始转发")
	LangStr("scan.DualProtocolProxy-13", "[SOCKS5→MITM] 🔌 连接关闭: %s")
	LangStr("scan.DualProtocolProxy-14", "[HTTP→MITM] ❌ 连接MITM代理失败: %v")
	LangStr("scan.DualProtocolProxy-15", "[HTTP→MITM] ✅ 开始转发HTTP请求")
	LangStr("scan.DualProtocolProxy-16", "[HTTP→MITM] 🔌 连接关闭")
	LangStr("scan.Hook-01", "接收Hook全部规则%v")
	LangStr("scan.Hook-02", "漏洞Hook命中啦=====================：")
	LangStr("scan.HttpParse-01", "═══ 测试1：请求包（\\\\r 换行 + 二进制 Body）═══")
	LangStr("scan.HttpParse-02", "❌ 解析失败:")
	LangStr("scan.HttpParse-03", "协议:    %s")
	LangStr("scan.HttpParse-04", "方法:    %s")
	LangStr("scan.HttpParse-05", "原始Sep: %q → 修复后统一为 \\\\r\\\\n")
	LangStr("scan.HttpParse-06", "Body(%d字节) hex: % X")
	LangStr("scan.HttpParse-07", "✅ Body 二进制完整性验证通过")
	LangStr("scan.HttpParse-08", "重建后长度: %d 字节")
	LangStr("scan.HttpParse-09", "\\n═══ 测试2：响应包（\\\\n 换行 + gzip Body）═══")
	LangStr("scan.HttpParse-10", "状态码:  %s")
	LangStr("scan.HttpParse-11", "状态文本:%s")
	LangStr("scan.HttpParse-12", "\\n═══ 测试3：响应包（404 Not Found）═══")
	LangStr("scan.HttpParse-13", "协议: %s | 状态码: %s | 状态文本: %s")
	LangStr("scan.HttpParse-14", "✅ 重建与原始完全一致")
	LangStr("scan.Init-Host-01", "获取主机名错误: %v")
	LangStr("scan.MitmHTTP-01", "准备对请求进行匹配和替换符合条件的匹配和替换规则%+v:")
	LangStr("scan.MitmHTTP-02", "[MITM-Request] 方法: %s")
	LangStr("scan.MitmHTTP-03", "[MITM-Request] 📄 请求体预览(文本): %s")
	LangStr("scan.MitmHTTP-04", "[MITM-Request] 📄 请求体预览(十六进制): %x")
	LangStr("scan.MitmHTTP-05", "[SSE] 跳过 Body 解析，进入流处理")
	LangStr("scan.MitmHTTP-06", "[MITM-Response] 请求URL地址 %s 返回的实际数据包长度: %d")
	LangStr("scan.MitmHTTP-07", "响应替换全部规则: %+v ")
	LangStr("scan.MitmHTTP-08", "[MITM-Response] 📥 拦截到响应")
	LangStr("scan.MitmHTTP-09", "[MITM-Response] 状态码: %d")
	LangStr("scan.MitmHTTP-10", "[MITM-Response] 📦 响应体大小: %d 字节")
	LangStr("scan.MitmHTTP-11", "\\n[Scan] ❌ 请求失败")
	LangStr("scan.MitmHTTP-12", "[Scan] 错误: %v")
	LangStr("scan.MitmHTTP-13", "\\n[Scan] ❌ CONNECT隧道失败")
	LangStr("scan.MitmHTTP-14", "[Scan] 目标: %s")
	LangStr("scan.MitmHTTP-15", "[conf.GConf.ChanStop.CapMapStopChan] 不为空值，管道已经启动")
	LangStr("scan.MitmHTTP-16", "停止转发")
	LangStr("scan.MitmHTTP-17", "[StartForwardTraffic] ==============退出")
	LangStr("scan.MitmHTTP-18", "[ForTraffic] 准备发送远程被动流量，任务数=%v")
	LangStr("scan.MitmHTTP-19", "[ForTraffic] 单包 %d 字节超过单轮预算 %d 字节：本轮仍发送该包（避免大包把被动流量镜像永久卡死）%s")
	LangStr("scan.MitmSSE-01", "[SSE] 检测到 SSE 流:")
	LangStr("scan.MitmSSE-02", "[SSE] BodyReader 为空")
	LangStr("scan.MitmSSE-03", "[SSE] 流结束:")
	LangStr("scan.MitmSSE-04", "handleSSEEvent===================函数")
	LangStr("scan.MitmSSE-05", "[MITM-SSE] AllSSECap 总条数=%d")
	LangStr("scan.MitmSSE-06", "触发SSEMessage 函数%+v:")
	LangStr("scan.MitmSSE-07", "[MITM-SSE] SSEEnd 连接关闭 URL=%s")
	LangStr("scan.MitmSSE-08", "[MITM-SSE] 关闭连接已记录，AllSSECap 总条数=%d")
	LangStr("scan.MitmWebsocket-01", "[MITM-Websocket] AllWebsocketCap 总条数=%d")
	LangStr("scan.MitmWebsocket-02", "[MITM-Websocket] WebSocketEnd 连接关闭 URL=%s")
	LangStr("scan.MitmWebsocket-03", "[MITM-Websocket] 关闭连接已记录，AllWebsocketCap 总条数=%d")
	LangStr("scan.MitmWsClose-01", "任务[%s] 主动断开 WebSocket 连接: %s")
	LangStr("scan.MitmWsClose-02", "主动断开 WebSocket 参数错误: 数据=%s err=%v")
	LangStr("scan.MitmWsClose-03", "任务[%s] 主动断开 WebSocket 失败（连接 %s）: %v")
	LangStr("scan.MitmWsClose-04", "任务[%s] 的被动代理实例不存在（可能已停止）")
	LangStr("scan.TCPData-01", "[扫描引擎收到TCP数据] command=%s uuid=%s sub=%s source=%s action=%s payload=%s")
	LangStr("scan.TCPData-02", "[扫描引擎收到TCP数据-不完整] payload=%s")
	LangStr("scan.TCPData-03", "更新配置数据:")
	LangStr("scan.TCPData-04", "注意扫描节点解析远程通讯密钥错误,请手动核对通讯密钥是否完全一致!")
	LangStr("scan.TCPData-05", "TCP收到数据: command=%s payload=%s")
	LangStr("scan.TCPData-06", "二级指令")
	LangStr("scan.TCPData-07", "收到执行系统命令参数")
	LangStr("scan.TCPData-08", "[excCommand] 开始执行: type=%s ipUrl=%s 回信cmd4=%s")
	LangStr("scan.TCPData-09", "[excCommand] 执行完成: type=%s 耗时=%v\\n结果如下:\\n%s")
	LangStr("scan.TCPData-10", "[excCommand] 回传 GUI 失败: cmd3=%s err=%v")
	LangStr("scan.TCPData-11", "[excCommand] 回传 GUI 成功: relayData/excCommand cmd3=%s（发起方）")
	LangStr("scan.TCPData-12", "收到控制器发送全部HTTP数据包完成")
	LangStr("scan.TCPData-13", "收到控制器发送全部Ws数据包完成")
	LangStr("scan.TCPData-14", "[ScanNode] 节点可用状态切换: available=%v")
	LangStr("scan.TCPData-15", "[ScanNode] 任务 %s 已被控制器永久删除，节点内存关联数据已清理")
	LangStr("scan.TCPData-16", "[ScanNode] 收到退出进程指令，本进程即将退出")
	LangStr("scan.TCPData-17", "[ScanNode] 收到重启指令，重启进程")
	LangStr("scan.TCPData-18", "[ScanNode] 进程重启失败，回退为断开连接自动重连")
	LangStr("scan.TCPData-19", "[ScanNode] 已启动新进程（PID %d），本进程即将退出；新进程日志输出: %s")
	LangStr("scan.TCPData-20", "[ScanNode] 重启进程启动失败: %v（候选exe=%v），回退为断开连接自动重连")
	LangStr("scan.TCPData-35", "[ScanNode] 删除任务日志目录失败（任务 %s）: %v")
	LangStr("scan.TCPData-36", "[ScanNode] 已按清理墓碑删除 %d/%d 个任务日志目录")
	LangStr("scan.TCPData-37", "[ScanNode] 删除任务日志目录失败（任务 %s）: %v")
	LangStr("scan.TCPData-38", "[ScanNode] 已按控制器删除清单删除 %d/%d 个任务日志目录")
	// 任务日志目录空闲对账（2026-11-12，见 scanFun/TaskLogDirAudit.go）
	LangStr("scan.TaskLogDirAudit-01", "[ScanNode] 任务日志目录清单上报失败（%d 个目录）: %v")
	LangStr("scan.TaskLogDirAudit-02", "[ScanNode] 已上报任务日志目录清单 %d 个，等待控制器判删")
	LangStr("scan.TaskLogDirAudit-03", "[ScanNode] 删除任务日志目录失败（%s）: %v")
	LangStr("scan.TaskLogDirAudit-04", "[ScanNode] 任务日志目录对账完成：删除 %d/%d 个")
	// 自推送与自替换（2026-09-25）：GUI 推送二进制 → 下次启动替换自身（见 scanFun/SelfPush.go）
	LangStr("scan.SelfPush-01", "Scan node self-replacement done, new process launched (exe=%s), exiting")
	LangStr("scan.SelfPush-02", "Scan node self-replacement skipped or failed: %v (continuing with the current version)")
	LangStr("scan.SelfPush-03", "Received pending self-update package (version=%s, bytes=%d); it will be applied on the next start")
	LangStr("scan.SelfPush-04", "Failed to receive self-update package pushed by GUI: %v")
	LangStr("scan.TCPData-21", "[扫描引擎-TCP] 🌐 收到专用隧道请求")
	LangStr("scan.TCPData-22", "[扫描引擎-TCP] 🌐 收到代理请求（旧模式）")
	LangStr("scan.TCPData-23", "[扫描引擎-TCP] 💓 收到心跳响应")
	LangStr("scan.TCPData-24", "[共享代理] 指令解析失败: %v")
	LangStr("scan.TCPData-25", "[共享代理] 缺少任务或会话标识: task=%s session=%s")
	LangStr("scan.TCPData-26", "[共享代理] 未找到运行中的 MITM 任务: %s")
	LangStr("scan.TCPData-27", "[共享代理] v2 客户端不可用: task=%s session=%s")
	LangStr("scan.TCPData-28", "[共享代理] 打开控制器代理流失败: task=%s session=%s err=%v")
	LangStr("scan.TCPData-29", "[共享代理] 连接本地 MITM 失败: task=%s port=%d err=%v")
	LangStr("scan.TCPData-30", "[共享代理] 打开代理流: task=%s session=%s internalPort=%d")
	LangStr("scan.TCPData-31", "[共享代理] 控制器代理流已建立: task=%s session=%s")
	LangStr("scan.TCPData-32", "[共享代理] 开始连接 MITM 双向转发: task=%s session=%s port=%d")
	LangStr("scan.TCPData-33", "[共享代理] 控制器到 MITM 转发结束: task=%s session=%s bytes=%d err=%v")
	LangStr("scan.TCPData-34", "[共享代理] MITM 到控制器转发结束: task=%s session=%s bytes=%d err=%v")
	LangStr("scan.TaskCheck-01", "向控制器请求扫描任务 RequestTask")
	LangStr("scan.TaskCheck-02", "WASM POC 跳过（签名异常，不加载）: %v") // WASM POC 跳过（2026-09-18）
	// 安全软件拦截 YAML POC 读取（2026-11-02，3.950）：文件保留、不删除，提示加白名单。
	LangStr("scan.TaskCheck-03", "检测到 %d 个本地 YAML POC 被安全软件拦截，无法读取（Windows 错误 225/226）；文件已保留，请把目录 [%s] 加入杀毒软件白名单后重启节点。示例：%s")
	// 任务级页面编码（2026-10-11）：入口日志 + 无法识别时的降级提示。
	// 这两条必须存在且被真的打出来 —— 否则"用户选了 GBK 却仍按 UTF-8 跑"这类静默退化
	// 在界面上完全看不出来（见 taskcharset.OnUnsupported 的说明）。
	LangStr("scan.TaskCharset-01", "任务页面编码[%s]，本次扫描实际生效编码[%s]（POC 提交与响应匹配均按实际生效编码处理；Auto 未探明前先按 UTF-8）")
	LangStr("scan.TaskCharset-02", "任务页面编码[%s]无法识别，已按 UTF-8 处理（提交与匹配均不做编码转换）")
	LangStr("scan.TcpClient-01", "连接TCP失败")
	LangStr("scan.TcpClient-02", "连接已断开，30 秒后重试...")
	LangStr("scan.TcpClient-03", "TCP公共消息通道连接成功，并收到服务器回复完整数据!")
	LangStr("scan.TcpClient-04", "TCP等待30秒未收到服务器回信,检测到连接异常,将自动断开重新连接")
	LangStr("scan.TcpClient-05", "检测到TCP连接异常，退出读取")
	LangStr("scan.TcpClient-06", "TCP服务器断开连接")
	LangStr("scan.TcpClient-07", "读取header失败:")
	LangStr("scan.TcpClient-08", "非法数据包长度: %d，断开连接")
	LangStr("scan.TcpClient-09", "读取数据体失败:")
	LangStr("scan.TcpClient-10", "CRC32校验失败，数据损坏，丢弃本包")
	LangStr("scan.TcpClient-11", "AES解密失败:")
	LangStr("scan.TcpClient-12", "TCP多次解密失败，主动断开:")
	LangStr("scan.TcpClient-13", "TCP心跳检测异常,将自动断开重新连接")
	LangStr("scan.TcpClient-14", "TCP发送数据序列化失败JSON:")
	LangStr("scan.TcpClient-15", "TCP发送数据加密失败:")
	LangStr("scan.Yaml-01", "读取Yaml键值错误:")
	LangStr("scan.LangPack-01", "语言包已就绪：%s（动作=%s）")
	LangStr("scan.LangPack-02", "语言包写盘失败（已改用内存合并视图继续）：%s err=%v")
	LangStr("scan.Yaml-02", "设置Yaml键值错误:")
	LangStr("scan.Yaml-03", "读取时并设置Yaml键值错误:")
	LangStr("scan.excPingTelnet-01", "[udpProbe] 开始: 目标=%s 端口=%d 载荷=%d字节%s")
	LangStr("scan.excPingTelnet-02", "[udpProbe] dial 失败: %v")
	LangStr("scan.excPingTelnet-03", "[udpProbe] UDP socket 建立成功")
	LangStr("scan.excPingTelnet-04", "[udpProbe] SIO_UDP_CONNRESET 已启用（Windows：关闭端口将收到 ICMP Port Unreachable）")
	LangStr("scan.excPingTelnet-05", "[udpProbe] 第%d次发包失败: %v")
	LangStr("scan.excPingTelnet-06", "[udpProbe] 第%d次发包成功(%d字节)，等待响应/ICMP...")
	LangStr("scan.excPingTelnet-07", "[udpProbe] 第%d次读回: n=%d err=%v")
	LangStr("scan.excPingTelnet-08", "[udpProbe] 收到服务响应 %d 字节 → OPEN")
	LangStr("scan.excPingTelnet-09", "[udpProbe] 第%d次无响应(超时)，%s")
	LangStr("scan.excPingTelnet-10", "[udpProbe] 收到 ICMP Port Unreachable（%v）→ CLOSED")
	LangStr("scan.excPingTelnet-11", "[udpProbe] 两次探测均无响应也无 ICMP → open|filtered（耗时 %v）")
	LangStr("scan.matchReplace-01", "[MatchReplace] 当前请求 URL: %s")
	LangStr("scan.matchReplace-02", "[MatchReplace] URL 不匹配，跳过规则 ide=%s specifyUrl=%s")
	LangStr("scan.matchReplace-03", "[MatchReplace] 命中规则 ide=%s type=%d")
	LangStr("scan.matchReplace-04", "[MatchReplace] 请求头替换: %s: %s → %s")
	LangStr("scan.matchReplace-05", "[MatchReplace] 响应状态行替换: %d → %d (%s)")
	LangStr("scan.matchReplace-06", "[MatchReplace] 响应头替换: %s: %s → %s")
	LangStr("scan.matchReplace-07", "[MatchReplace] body 整体覆盖")
	LangStr("scan.matchReplace-08", "[MatchReplace] body 替换完成")
	LangStr("scan.matchReplace-09", "[MatchReplace] 请求行替换: %s → %s")
	LangStr("scan.matchReplace-10", "[MatchReplace] 参数值替换: %s=%s → %s=%s")
	LangStr("scan.matchReplace-11", "[MatchReplace] JSON参数值替换: %s → %s")
	LangStr("scan.matchReplace-12", "[MatchReplace] multipart参数值替换: %s → %s")
	LangStr("scan.matchReplace-13", "[MatchReplace] 正则编译失败 ide=%s err=%v")
	LangStr("scan.matchReplace-14", "[CustomHeader] Cookie 合并完成，共 %d 个")
	LangStr("scan.matchReplace-15", "[CustomHeader] 自定义头写入: %s: %s")
	LangStr("scan.mitmProxyClient-01", "🚀 启动MITM代理引擎（多实例模式）")
	LangStr("scan.mitmProxyClient-02", "🚀 初始化MITM代理引擎")
	LangStr("scan.mitmProxyClient-03", "[MITM] 🚀 开始创建MITM实例mitmListenPort:%s   ControllerProxyListenPort:%s....")
	LangStr("scan.mitmProxyClient-04", "[MITM] ❌ 创建MITM实例失败: %v")
	LangStr("scan.mitmProxyClient-05", "[MITM] 🔍 检查创建结果...")
	LangStr("scan.mitmProxyClient-06", "[MITM] 📊 实际创建的实例数量: %d")
	LangStr("scan.mitmProxyClient-07", "[MITM]   - 端口 %s: MITM监听=%d, 下游代理=%s, 运行状态=%v")
	LangStr("scan.mitmProxyClient-08", "\\n[MITM] ✅ 成功创建 %d 个MITM实例")
	LangStr("scan.mitmProxyClient-09", "[Gateway] ✅ 多协议认证网关启动: %s → %s")
	LangStr("scan.mitmProxyClient-10", "[Gateway] ❌ IP不在白名单: %s")
	LangStr("scan.mitmProxyClient-11", "[Gateway] ❌ 读取协议失败: %v")
	LangStr("scan.mitmProxyClient-12", "[Gateway] ❌ 未知协议首字节，断开: %s")
	LangStr("scan.mitmProxyClient-13", "[Gateway][HTTP] 🔄 返回407 (来自: %s)")
	LangStr("scan.mitmProxyClient-14", "[Gateway][HTTP] ❌ 等待重试失败: %v (来自: %s)")
	LangStr("scan.mitmProxyClient-15", "[Gateway][HTTP] 🔄 收到重试请求 (来自: %s)\\n%s")
	LangStr("scan.mitmProxyClient-16", "[Gateway][HTTP] ❌ 认证失败 (来自: %s)")
	LangStr("scan.mitmProxyClient-17", "[Gateway][HTTP] ✅ 认证成功，缓存IP: %s")
	LangStr("scan.mitmProxyClient-18", "[Gateway][HTTP] ✅ IP已缓存直接放行: %s")
	LangStr("scan.mitmProxyClient-19", "[Gateway][HTTP] 转发给后端响应体长度:\\n%d")
	LangStr("scan.mitmProxyClient-20", "[Gateway][SOCKS5] ❌ 认证失败: user=%s (来自: %s)")
	LangStr("scan.mitmProxyClient-21", "[Gateway][SOCKS5] ✅ 用户名密码认证成功: user=%s (来自: %s)")
	LangStr("scan.mitmProxyClient-22", "[Gateway][SOCKS5] ⚠️  客户端不支持密码认证，IP白名单已通过，放行 (来自: %s)")
	LangStr("scan.mitmProxyClient-23", "[Gateway][SOCKS5] ❌ 无可用认证方法 (来自: %s)")
	LangStr("scan.mitmProxyClient-24", "[Gateway][SOCKS5] 🔗 转发: %s → %s")
	LangStr("scan.mitmProxyClient-25", "[Gateway][SOCKS4] 🔗 放行(userid=%s) → %s (来自: %s)")
	LangStr("scan.mitmProxyClient-26", "[MITM] 🔧 使用默认配置:")
	LangStr("scan.mitmProxyClient-27", "  控制器端口: default")
	LangStr("scan.mitmProxyClient-28", "  下游代理: %s")
	LangStr("scan.mitmProxyClient-29", "[MITM] 🔧 网关对外地址: %s")
	LangStr("scan.mitmProxyClient-30", "[MITM] 🔧 go-mitmproxy内部地址: %s")
	LangStr("scan.mitmProxyClient-31", "符合条件的匹配和替换规则%+v:")
	LangStr("scan.mitmProxyClient-32", "[MITM] 📁 证书路径: %s")
	LangStr("scan.mitmProxyClient-33", "[MITM] 🔗 配置下游代理: %s")
	LangStr("scan.mitmProxyClient-34", "[MITM] 🔐 下游代理认证: 用户=%s")
	LangStr("scan.mitmProxyClient-35", "[MITM] 🌐 直连模式（无下游代理）")
	LangStr("scan.mitmProxyClient-36", "[MITM] 🎯 go-mitmproxy启动中（内部端口: %d）...")
	LangStr("scan.mitmProxyClient-37", "[MITM] ❌ go-mitmproxy启动失败: %v")
	LangStr("scan.mitmProxyClient-38", "[Gateway] ❌ 认证网关启动失败: %v")
	LangStr("scan.mitmProxyClient-39", "[MITM] ✅ 全部启动完成")
	LangStr("scan.mitmProxyClient-40", "   对外网关: %s（浏览器配置这个）")
	LangStr("scan.mitmProxyClient-41", "   内部MITM: %s（不对外）")
	LangStr("scan.mitmProxyClient-42", "[Gateway] 🛑 网关已关闭: %v")
	LangStr("scan.mitmProxyClient-43", "[Gateway]第一个连接进入网关: %v")
	LangStr("scan.mitmProxyClient-44", "[MITM]  停止任务 %s 的代理实例 (controllerPort=%s)")
	LangStr("scan.mitmProxyClient-45", "[MITM] ⚠️  关闭网关监听失败: %v")
	LangStr("scan.mitmProxyClient-46", "[MITM] 没有任何被动流量线程在运行，无需再发送远程流量了")
	LangStr("scan.mitmProxyClient-47", "[MITM] ✅ 任务 %s 的 %d 个代理实例已停止")
	LangStr("scan.mitmProxyClient-48", "\\n🛑 正在停止MITM代理...")
	LangStr("scan.mitmProxyClient-49", "✅ MITM代理已停止")
	LangStr("scan.mitmProxyClient-50", "\\n🚀 正在启动MITM代理...")
	LangStr("scan.mitmProxyClient-51", "[MITM] ❌ MITM代理服务启动失败: %v")
	LangStr("scan.mitmProxyClient-52", "✅ MITM代理已启动")
	LangStr("scan.mitmProxyClient-53", "📊 MITM代理状态")
	LangStr("scan.mitmProxyClient-54", "❌ MITM引擎未初始化")
	LangStr("scan.mitmProxyClient-55", "🟢 状态: 运行中")
	LangStr("scan.mitmProxyClient-56", "⏱️  运行时间: %v")
	LangStr("scan.mitmProxyClient-57", "📅 启动时间: %s")
	LangStr("scan.mitmProxyClient-58", "🔌 监听端口: 9080")
	LangStr("scan.mitmProxyClient-59", "🔴 状态: 已停止")
	LangStr("scan.mitmProxyClient-60", "[Scan] 🔌 客户端连接: %s")
	LangStr("scan.mitmProxyClient-61", "[Scan] 🌐 服务器连接: %s")
	LangStr("scan.mitmProxyClient-62", "[Scan] 🌐 服务器断开: %s")
	LangStr("scan.mitmProxyClient-63", "[Scan] 🔒 TLS握手完成: %s")
	LangStr("scan.mitmProxyClient-64", "流式数据:")
	// 被动代理诊断（2026-11-02 临时开启；2026-11-03 排查结束后清理高频项：
	// 01/02/03/04/08/16/17 已删除，只保留失败/重试/DEBUG 细节，避免刷满 GUI 日志面板）
	LangStr("scan.MitmDiag-05", "[Diag] 连接后端失败: backend=%s err=%v")
	LangStr("scan.MitmDiag-06", "[Diag] 写后端失败: backend=%s err=%v")
	LangStr("scan.MitmDiag-07", "[Diag] 读请求头失败: remote=%s err=%v")
	LangStr("scan.MitmDiag-09", "[Diag] 连接结束: remote=%s err=%v")
	LangStr("scan.MitmDiag-10", "[Diag] 内层请求: flow=%s %s %s")
	LangStr("scan.MitmDiag-11", "[Diag] 内层响应: flow=%s status=%d url=%s")
	LangStr("scan.MitmDiag-12", "[Diag] 内层请求异常: flow=%s url=%s err=%v")
	LangStr("scan.MitmDiag-13", "[Diag] 抓包入库: task=%s flow=%s total=%d")
	LangStr("scan.MitmDiag-23", "[Diag] MITM 已收到页面请求: %s %s")
	LangStr("scan.MitmRawRelay-01", "[MITM] 畸形报文原样透传（不经过解析/匹配替换/拦截）: client=%s reason=%s 首行=%s")
	LangStr("scan.MitmDiag-15", "[Diag] 客户端TLS握手失败: host=%s err=%v")
	LangStr("scan.MitmDiag-18", "[Diag] MITM启动: ALPN策略=prefer-h2")
	LangStr("scan.MitmDiag-19", "[Diag] 上游断连重试: url=%s err=%v")
	LangStr("scan.MitmDiag-20", "[Diag] 客户端ALPN: host=%s protos=[%s]")
	LangStr("scan.MitmDiag-21", "[Diag] 客户端TLS握手成功: host=%s proto=%s")
	LangStr("scan.MitmDiag-22", "[Diag] CONNECT隧道失败（浏览器将看到 502）: host=%s err=%v")
	LangStr("scan.MitmDiag-24", "[Diag] 客户端 ALPN=%s 但首个请求是 HTTP/1.x（已按 h1 处理，旧版本会断开→502）: host=%s 首行=%s")
	LangStr("scan.scanInit-01", "TaskScanEnd 节点本地扫描队列已空，申请校验...")
	LangStr("scan.scanInit-02", "WebTaskScan 扫描的数据包实际数据: %+v")
	LangStr("scan.scanInit-03", "[%s] 任务已取消，停止扫描")
	LangStr("scan.scanInit-04", "[%s] 初始化 POC 失败: %v")
	LangStr("scan.scanner-01", "渲染请求 URL renderedURL=[%s] 漏洞=[%s] 代理地址=%s ")
	// 模版渲染诊断（2026-10-15）：模版里出现引擎不认识的写法时按字面量原样发出，并留一条告警。
	// 参数：%s=原文片段（如 {{password}}），%s=未求值原因（如 未知的模版函数: password）
	LangStr("scan.template-01", "模版片段未求值，已按字面量原样发送: %s（原因: %s）")
	LangStr("scan.SyncPocOnce-01", "PocSync 指纹上报: %d 条明细, %d 字节（连接成功/任务下发/语言切换时触发）")
	LangStr("scan.SyncPocOnce-02", "PocSync 指纹上报失败: %d 条明细, 错误=%v——本轮指纹控制器收不到，增量同步失效")
	LangStr("scan.SyncPocOnce-03", "PocSync 请求序列化失败: %v")
	LangStr("scan.tool-01", "==================提取标题=======不等于-1====")
	LangStr("scan.tool-02", "==================提取标题=======成功====")
	LangStr("scan.webTaskHttp-01", "[WaitHttpCap] 任务 %s 已到达 %d/%d 个数据包，10 秒无新包，第 %d 次主动向控制器重新请求")
	LangStr("scan.webTaskHttp-02", "<检查需要扫描的数据包:>")
	LangStr("scan.webTaskHttp-03", "发送给控制器http请求获取数据包:%+v")
	LangStr("scan.webTaskHttp-04", "发送给控制器ws请求获取数据包:%+v")
	LangStr("scan.webTaskHttp-05", "[%s] 失败: %v")
	LangStr("scan.webTaskHttp-06", "代理地址:[%s] ID[%s] 重新请求成功: %s")
	LangStr("scan.webTaskHttp-07", "开始请求:")
	// MITM 拦截（2026-09-29，新建Web任务>拦截数据包 tab）
	LangStr("scan.MitmIntercept-01", "MITM拦截已开启: 任务=%v 捕获请求=%v 捕获响应=%v")
	LangStr("scan.MitmIntercept-02", "MITM拦截停止(%s), 已放行挂起包 %d 个")
	LangStr("scan.MitmIntercept-03", "收到停止拦截指令: 任务=%v")
	LangStr("scan.MitmIntercept-04", "拦截包推送失败(GUI可能离线), 已原样放行: URL=%s 错误=%v")
	LangStr("scan.MitmIntercept-05", "修改后的请求报文解析失败, 已原样放行: FlowId=%s 错误=%v")
	LangStr("scan.MitmIntercept-06", "修改后的响应报文解析失败, 已原样返回: FlowId=%s 错误=%v")
	LangStr("scan.MitmIntercept-07", "等待拦截放行超时, 已原样放行: URL=%s")
	LangStr("scan.MitmIntercept-08", "拦截队列已满, 本包不拦截直接放行: URL=%s")
	LangStr("scan.MitmIntercept-09", "mitmInterceptEnable 指令解析失败: 数据=%s 错误=%v")
	LangStr("scan.MitmIntercept-10", "mitmInterceptAction 指令解析失败: 数据=%s 错误=%v")
	// 综合外部调用工具（2026-09-26 起为纯插件）：原 scan.ExtTool-01..11 日志键随内置
	// 引擎 extToolApp 一并删除；插件运行日志由插件 wasm 的 app_log 输出（不走语言包）。
}

// Web 指纹识别日志文案（2026-10-23，独立指纹任务/指纹库同步）
func init() {
	LangStr("scan.Finger-01", "指纹库已应用: 版本 %s（vocab %d B / rules %d B）")
	LangStr("scan.Finger-02", "本地指纹库缓存加载失败: %v")
	LangStr("scan.Finger-03", "控制器下发的指纹库应用失败: %v")
	LangStr("scan.Finger-04", "上报指纹库 hash 失败: %v")
	LangStr("scan.Finger-05", "本地无指纹库缓存，已请求控制器下发")
	LangStr("scan.Finger-06", "本地指纹库版本 %s")
	LangStr("scan.Finger-07", "指纹库版本校验未收敛: 本地 %s / 控制器 %s，按本地库继续")
	LangStr("scan.Finger-08", "指纹任务下发解析失败: %v")
	LangStr("scan.Finger-09", "指纹任务 %s 开始: 目标 %d，并发 %d，深度探测 %v")
	LangStr("scan.Finger-10", "指纹任务 %s 已停止")
	LangStr("scan.Finger-11", "指纹任务 %s 本机无可用 Chrome/Edge，浏览器回退不可用，仅按直连探测识别")
	LangStr("scan.Finger-12", "指纹任务 %s 无头浏览器渲染 %s 失败，按直连探测结果继续")
	LangStr("scan.Finger-13", "指纹任务 %s 目标 %s 直连探测失败，已用无头浏览器渲染识别（最终地址 %s）")
	LangStr("scan.Finger-14", "指纹任务 %s 执行 panic（已收尾结束帧）: %v")
	LangStr("scan.Finger-15", "指纹任务 %s 单目标 %s 探测 panic（按无结果继续）: %v")
	LangStr("scan.Finger-16", "指纹任务 %s 目标 %s 探测超过 %v 未完成，按无结果放弃")
	LangStr("scan.Finger-17", "指纹库未同步，已回退内置指纹库（规则 %d 条）")
	LangStr("scan.Finger-18", "指纹任务 %s 同域爬虫已爬取 %d 页（预算 %v）")
	// 主机扫描（2026-10-24）：scanFun/HostScan.go 执行器文案
	LangStr("scan.HostScan-01", "目标备注: %s")
	LangStr("scan.HostScan-02", "主机扫描任务 [%s] 目标解析结果为空（全部被排除或输入为空），任务结束")
	LangStr("scan.HostScan-03", "主机扫描任务 %s 启动: 目标 %d，端口预设 %s，扫描方式 %s")
	LangStr("scan.HostScan-04", "主机扫描任务 [%s] 端口清单为空（预设与自定义表达式均未解析出端口），任务结束")
	LangStr("scan.HostScan-05", "任务 %s 扫描方式已选 SYN，但本节点原始套接字不可用（%v，SYN 需管理员/root 权限，Windows 受系统限制），已自动回退 TCP Connect 全连接扫描")
	LangStr("scan.HostScan-06", "存活探测后无存活主机，主机扫描任务 [%s] 结束")
	LangStr("scan.HostScan-08", "主机 %s SYN 扫描失败（%v），回退 TCP Connect")
	LangStr("scan.HostScan-09", "主机 %s 资产上报失败: %v")
	LangStr("scan.HostScan-10", "主机 %s 端口 %d 弱口令命中: %s")
	LangStr("scan.HostScan-11", "任务 %s 弱口令尝试暂不支持 MongoDB/Memcached 凭据爆破，这两个服务由内置未授权探测覆盖")
	LangStr("scan.HostScan-12", "任务 %s 弱口令模板 %s 已在模板库禁用，跳过该服务的弱口令尝试")
	LangStr("scan.HostScan-13", "任务 %s 组件模板 %s：主机 %s:%d 识别组件=%s 版本=%s")
	LangStr("scan.HostScan-14", "主机 %s:%d 组件 CVE 命中：%s %s（版本 %s）")
	LangStr("scan.HostScan-15", "主机组件探针实测请求解析失败: %v")
	// 主机扫描探测参数（2026-10-28）：排除端口 / ARP 存活探测 / 重试 / 两级限速 / 探测超时
	LangStr("scan.HostScan-16", "主机扫描排除端口生效: 表达式 %s 剔除 %d 个端口（剩余 %d 个）")
	LangStr("scan.HostScan-17", "任务 %s 已开启 ARP 存活探测：ICMP 不通时通过广播 ARP 请求判定同网段主机存活")
	LangStr("scan.HostScan-18", "任务 %s 的 ARP 存活探测不可用（%v），存活判定按 ICMP/ping 结果执行")
	LangStr("scan.HostScan-19", "主机扫描排除端口后端口清单为空（排除表达式 %s），任务结束")
	LangStr("scan.HostScan-20", "任务 %s 探测参数: 最大重试 %d 次、节点限速 %d pps、任务限速 %d pps、探测超时 %d 秒")
	// 存活探测不可用（2026-10-28）：ping 找不到/执行失败时不能把主机判死，必须照扫
	LangStr("scan.HostScan-21", "任务 %s 存活探测不可用（%v），已跳过存活预筛并按存活处理继续扫描")

	// 主机扫描 Go POC（2026-10-31）：组件识别成功后按 comp-<svc> 标签执行 ScanCategory=host 的 Go 热加载 POC
	LangStr("scan.HostGoPoc-01", "主机 Go POC [%s] 执行失败（主机 %s:%d）: %v")
	LangStr("scan.HostGoPoc-02", "主机 Go POC [%s] 日志: %s")
	LangStr("scan.HostGoPoc-03", "主机 Go POC [%s] 执行完成：主机 %s:%d 命中 %d 条")
	LangStr("scan.HostGoPoc-04", "主机 Go POC 命中：主机 %s:%d %s（%s）")
	LangStr("scan.HostGoPoc-05", "端口 %d 服务 %s 匹配到 %d 个主机 Go POC")

	// —— 压力测试（2026-10-30） ——
	LangStr("scan.Stress-01", "压测任务参数解析失败: %v")
	LangStr("scan.Stress-02", "压测任务 %s 启动（节点 %s，VU=%d，RPS=%d，目标=%d）")
	LangStr("scan.Stress-03", "压测任务 %s 已停止")
	LangStr("scan.Stress-04", "压测任务 %s 暂停/恢复：%v")
	LangStr("scan.Stress-05", "压测任务 %s 执行 panic（已收尾）：%v")
	LangStr("scan.Stress-06", "压测任务 %s 指标帧发送失败：%v")
	LangStr("scan.Stress-07", "压测任务 %s 连续 %d 次发送失败，自动停止")
	LangStr("scan.Stress-08", "压测任务 %s 完成：发送 %d，成功 %d，失败 %d，用时 %s")
	LangStr("scan.Stress-09", "压测 VU 超过本机上限，已钳制：%d -> %d")
	LangStr("scan.Stress-10", "压测速率超过本机上限，已钳制：%d -> %d")
	LangStr("scan.Stress-11", "压测目标 %s 非法，已跳过")
	LangStr("scan.Stress-12", "压测任务 %s 错误率超阈值（%.2f%% > %.2f%%），自动停止")
	LangStr("scan.Stress-13", "压测请求构造失败：%v")
	LangStr("scan.Stress-14", "压测任务 %s 等待统一起压 %s")

	// —— 压测起压前带宽探测（2026-11-01 用户需求） ——
	LangStr("scan.StressBw-01", "带宽探测开始（任务 %s，%dms × 上下行）")
	LangStr("scan.StressBw-02", "上一轮带宽探测尚未结束，拒绝新探测（任务 %s）")
	LangStr("scan.StressBw-03", "带宽探测完成（任务 %s）：上行块 %d 字节，下行收 %d 字节，错误 %s")
	LangStr("scan.StressBw-04", "带宽探测上行发送失败（任务 %s）: %v")
	LangStr("scan.StressBw-05", "带宽探测参数解析失败: %v")
	LangStr("scan.StressBw-06", "带宽探测 panic（任务 %s）：%v")
}
