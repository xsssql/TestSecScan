package confType

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/TestSecTcpSec/tcpsec"
	"gopkg.in/yaml.v3"
)

// ============================================================================
// confType —— AiAgent 全局配置/类型定义（与 TestSecScanClient/confType 同构）
// ============================================================================
// 本包是 AiAgent 工程的「类型与全局状态中心」，不依赖工程内其它包（aiFun/aiAgent 依赖本包，
// 反向依赖会成环）。与控制器交互的协议结构体镜像自 TestSecController/config/AiAgent.go，
// 两端字段必须一一对应，修改任何一侧必须同步另一侧（详见 CLAUDE.md AiAgent 章节）。
// ============================================================================

// TcpJson TCP 数据段（第7段）内的 JSON 包装结构：{"CommandA":"业务动作名","Data":{...}}
// 与控制器 common.TcpJson / 扫描节点 conf.TcpJson 完全一致。
type TcpJson struct {
	CommandA string          `json:"CommandA"`           // 业务动作名（与 Command2Str 通常同名）
	Command1 string          `json:"Command1,omitempty"` // 兼容字段（扫描节点侧历史命名，AiAgent 不使用）
	Data     json.RawMessage `json:"Data,omitempty"`     // 真正的业务数据
}

// TcpDataType 收到完整 TCP 数据包解密拆包后的结构（7 段 <!|!> 明文）
// 字段含义与控制器侧 conf.TcpDataType 一致。
type TcpDataType struct {
	UUID               string   //数据发起方的 UUID
	Command1Str        string   //一级指令（ToGuiVueData/aiagent/HeartBeat ...）
	Command2Str        string   //二级指令（AiPentestTask/SetAiConfig/Response ...）
	Command3Str        string   //三级指令：目标 UUID
	Command4Str        string   //四级指令：回信目标 UUID（控制器会自动填充为发送方 UUID）
	Source             string   //来源标记 0=GUI 1=控制器 2=扫描节点 3=AiAgent
	Data               []byte   //第7段原始数据（JSON 字符串 {"CommandA","Data"}）
	TcpNet             net.Conn //当前 TCP 连接句柄
	JsonCommandAndData TcpJson  //Data 段 JSON 解析结果
}

// RegAgentInfo AiAgent 注册信息（Command1="aiagent" Command2="regClient" 的 Data 负载）
// 字段与扫描节点 RegScanInfo / 控制器 ScanNodeArr 对应，控制器复用 ScanNodeArr 结构存储。
type RegAgentInfo struct {
	NodeUUID   string `json:"NodeUUID"`   //节点唯一标识
	NodeName   string `json:"NodeName"`   //节点显示名称（GUI 下拉框展示）
	NodeStatus string `json:"NodeStatus"` //节点状态 online/offline
	NodeCPU    string `json:"NodeCPU"`    //CPU 核心数
	CpusAge    string `json:"CpusAge"`    //CPU 使用率文本
	NodeMem    string `json:"NodeMem"`    //内存信息文本
	Hostname   string `json:"Hostname"`   //主机名
	Version    string `json:"Version"`    //节点版本号（2026-09-06 引擎节点管理展示）
	// HostApi 插件宿主能力版本（2026-09-27 新增，与扫描节点同名同语义但**独立编号**）：
	// AiAgent 侧目前还没有 wasm 插件宿主（插件以整包分发到 AiConfig/plugins 的形式存在），
	// 故恒为 confType.HostApiVersion=1；info.yaml 的 minAgentHostApi ≥2 会拦住所有 AiAgent。
	HostApi int `json:"HostApi"`
	// Plugins 本地已装插件 uuid 清单（2026-09-27 新增：AiConfig/plugins 一级子目录）。
	// 控制器据此做差集补装（安装那一刻本代理离线会永远缺插件，见控制器
	// dispatch/PluginDistribute.go pushMissingPluginsToAgent）；空=未上报（老版本控制器兼容）。
	Plugins []string `json:"Plugins"`
	// PluginHashes 本地已装插件的**目录内容指纹** {uuid: hash}（2026-09-28 新增，用户要求：
	// 上报以"插件目录内容"为准而不是"已加载清单"——加载失败/页面白屏的插件照样在目录里）。
	// 控制器按 <控制器插件根>/<uuid>/Plugin/aiagent/<uuid> 基准比对：缺失 → 补发；
	// 指纹不一致（副本陈旧/被改）→ 重发覆盖。空=未上报（老控制器忽略本字段）。
	// 算法与控制器/扫描节点/GUI 三侧逐字镜像，见 aiFun/PluginHash.go 文件头。
	PluginHashes map[string]string `json:"PluginHashes"`
}

// CallFun 依赖注入回调集合（aiFun.Init 时注入实现，aiAgent 包只依赖本接口）
// 与控制器 conf.Call / 扫描节点 conf.Call 的解耦思路完全一致：业务包不直接依赖 TCP 层。
type CallFun struct {
	// SendTcpData 发送原始 TCP 数据（内部完成 7 段拼接+AES-GCM 加密+CRC32+帧封装）
	SendTcpData func(conn net.Conn, command1Str string, command2Str string, command3Str string, command4Str string, dataByte []byte) error
	// SendTcpDataJson 发送结构体数据（自动包装为 {"CommandA","Data"} JSON）
	SendTcpDataJson func(conn net.Conn, command1Str string, command2Str string, command3Str string, command4Str string, jsonCommand1 string, data any) error
	// SendTaskEventToController AiAgent 业务包上报事件/结果的快捷通道（自动带控制器目标与回信地址）
	SendTaskEventToController func(command2Str string, data any) error
}

// SysConf AiAgent 全局运行状态（LTcp 锁保护）
type SysConf struct {
	TcpConn             net.Conn //与控制器的 TCP 连接句柄
	TcpCoonOK           bool     //是否收到过控制器回信（连接确认）
	AESErrNum           int      //AES 解密连续失败次数，≥3 主动断开重连
	UUID                string   //本 AiAgent 节点唯一标识（首次启动生成并写入配置文件）
	TCPKey              string   //TCP 通信密钥（与控制器一致，控制器下发后更新）
	YamlFile            string   //本地配置文件路径
	Language            string   //界面/日志语言 cn/en
	HeartFunIsItRunning bool     //心跳协程是否已启动（防重复启动）
	HeartServerData     string   //控制器回显的心跳随机串（用于比对）
	HeartbeatNum        int      //心跳异常累计次数，超限主动断线重连
	AiConfig            AiConfig //当前生效的 AI 配置（控制器 SetAiConfig 下发，整份覆盖）
	// 节点可用性（2026-09-05 引擎节点管理）：false=被控制器停用，AiAgentRequestTaskLoop 与
	// AiTaskReceiver 拉取循环停止请求任务，直到控制器下发恢复。默认 true（见 ConfInit）。
	Available atomic.Bool
}

// GConf 全局单例状态；LTcp 为其专用锁
var (
	GConf SysConf
	LTcp  sync.Mutex
	// Call 依赖注入回调集合（aiFun.Init 注入后业务包方可发送 TCP 数据）
	Call CallFun
)

// DefaultTCPKey 出厂默认 TCP 通讯密钥（与控制器/扫描节点的初始密钥一致）。
// 控制器「初始密钥」只在首次启动会话内有效：首次启动内存用本默认值、CtlConfig.yaml 写入新随机
// 密钥（ctl.TcpKey），控制器重启后即换用随机密钥；此后须由控制器 GetSetConfig 广播同步（本程序
// aiFun/TCPData.go handleGetSetConfig 接收并持久化），或用户在 AiConfig/AiAgent.yaml 的 ai.TcpKey 手动对齐。
const DefaultTCPKey = "DvaDJlpm5VJRuy5ywyko9eHncH3oDCk4"

// GetDIr 返回程序运行目录（末尾带路径分隔符），配置/缓存文件相对该目录
//
// 2026-10-03 接入 tcpsec.ResolveRoot 统一解析（口径与控制器 common.GetDIr 一致，
// 见 md/打包与路径方案.md 第三节）：打包态 = exe 同目录；开发态 = 仓库布局（go.work 标记）；
// 单测隔离 = TSS_ROOT 指向临时目录（tcpsec/testenv）。此前直接用 CWD，从非预期目录
// 启动会凭空生成空白配置。结果进程内缓存（ResolveEndDirCached，口径定格）。
func GetDIr() string {
	return tcpsec.ResolveRoot(tcpsec.EndAiAgent, "AiConfig").EndDir + string(os.PathSeparator)
}

// AuditRootDir 代码审计包的落盘/解压根目录（<运行目录>/aiagent-audit/，2026-09-21 加组件标识）。
//
// 为什么加 aiagent- 前缀：控制器 / 扫描节点 / AiAgent 可能被部署在**同一个运行目录**下，
// 而控制器保存上传审计包用的是 audit/<TaskIde>/<Hash>/（common.AuditRootDir），与本端
// 解压目录结构**完全同名**。同目录时两端的"删除任务产物"会互相删掉对方正在用的目录
// （控制器 dispatch/TaskClean 删 audit/<TaskIde>、本端 DeleteTaskAuditDirs 删同一路径），
// 故本端改落 aiagent-audit/，与控制器 audit/ 彻底分离。
//
// 注意：控制器随任务下发的 AuditPackageDirs 是**控制器机器**的路径，与本函数无关
// （本端解压成功时会以自己的目录覆盖它，见 aiAgent/Manager.go 的说明）。
func AuditRootDir() string {
	return filepath.Join(GetDIr(), "aiagent-audit")
}

// ============================================================================
// 本地 YAML 配置读写（与扫描节点 confType 的 GetYamlStr/SetYaml 行为一致的最小实现）
// ============================================================================

// yamlData 配置文件内存结构（扁平键，如 "ai.UUID"）。
//
// 必须持 yamlMu 访问：GetYaml 会在心跳循环 / 任务拉取循环 / 指令处理等多个 goroutine 里被
// 调用，而 SetYaml 会写它。Go 的 map 并发读写不是"读到旧值"，而是**直接崩进程**。
var yamlData = make(map[string]string)

// yamlMu 保护 yamlData 的读写锁。
var yamlMu sync.RWMutex

// loadYamlFileLocked 在**已持锁**的前提下从磁盘重建 yamlData（调用方负责加锁）。
//
// 读/解析失败时**保留原有内容**而不是清空：控制器会并发地按「读-改-写」补写本文件
// （见 dispatch/TcpSecBootstrap.go 的 setYamlIfEmpty），恰好撞上写一半就会解析失败；
// 若此时清空内存配置，TcpKey 等键会瞬间变空，比"读到上一次的值"危险得多。
//
// 它同时承担"每次读配置前重读磁盘"的职责，这是 2026-09-19 修复的核心：
// 控制器把引导令牌/控制器地址直接写进本端配置文件（各端上报路径 → 控制器按路径补写，
// 见 tcpsec/pathreg.go），而 AiAgent 是**长驻进程**——启动时那份内存快照里 EnrollToken
// 还是空的。若只读快照，控制器事后写入的令牌永远看不见，表现为「本地无可用证书且未配置
// 注册令牌」无限重试，直到人工重启 AiAgent。扫描节点的 GetYamlStr 一直是每次重读磁盘的，
// 本端此前只有注释声称"每次连之前重读"，实现没跟上——这里补齐，两端行为对齐。
func loadYamlFileLocked() {
	data, err := os.ReadFile(GConf.YamlFile)
	if err != nil {
		return // 首次启动文件不存在属正常
	}
	var raw map[string]interface{}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return // 文件正在被写：保留上一次的值，下一次读会拿到完整内容
	}
	fresh := make(map[string]string, len(yamlData))
	flattenYamlMap("", raw, fresh)
	yamlData = fresh // 整体替换：文件里已删除的键不残留在内存
}

// loadYamlFile 从磁盘加载配置到内存（文件不存在返回静默忽略）。
// 兼容两种格式：嵌套块（ai: 下缩进键，默认模板即此格式）与旧版扁平键（顶层 "ai.TcpKey:"）。
// 2026-09-01 修复：此前直接 Unmarshal 到 map[string]string，嵌套 ai: 块解码为子 map 无法
// 赋给 string → yaml TypeError → 内存配置整体为空 → EnsureDefaultConfig 把用户手工修改的
// TcpKey 覆盖回出厂默认 → 与控制器密钥不一致 → AiAgent 永远注册不上（GUI 节点列表全空）。
func loadYamlFile() {
	yamlMu.Lock()
	defer yamlMu.Unlock()
	loadYamlFileLocked()
}

// flattenYamlMap 把嵌套 map 摊平成 "a.b.c" 键写入 dst（标量转字符串；嵌套 map 递归）
func flattenYamlMap(prefix string, m map[string]interface{}, dst map[string]string) {
	for k, v := range m {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		if sub, ok := v.(map[string]interface{}); ok {
			flattenYamlMap(key, sub, dst)
			continue
		}
		dst[key] = yamlScalarToString(v)
	}
}

// yamlScalarToString yaml 标量值转字符串（int/float/bool 等统一 fmt.Sprint，nil 视为空串）
func yamlScalarToString(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

// saveYamlFile 把内存配置写回磁盘（整表落盘，无注释——仅供无文件时的兜底；
// 常规更新走 SetYaml → writeYamlPreserveComments 行级替换，保留注释）
func saveYamlFile() error {
	yamlMu.RLock()
	data, err := yaml.Marshal(&yamlData)
	yamlMu.RUnlock()
	if err != nil {
		return err
	}
	return os.WriteFile(GConf.YamlFile, data, 0644)
}

// defaultYamlTemplate 首次启动生成的默认配置文件（带中文注释）。
// 键名即程序读取键（ai.<Key>），注释解释每项用途与「通讯密钥不一致」的处置方法。
const defaultYamlTemplate = `# ============================================================================
# TestSecScan AiAgent（AI 渗透代理节点）配置文件
# ----------------------------------------------------------------------------
#  · 首次启动自动生成本文件；缺失的键会在启动时自动补写默认值
#  · 命令行参数优先级最高：AiAgent.exe <控制器地址:端口>
#  · 控制器连接成功后：TCP 通讯密钥等由控制器自动同步并回写到本文件
# ============================================================================

ai:
  # 控制器地址（IP:端口）
  ControllerAddr: "127.0.0.1:8812"

  # TCP 通讯密钥（AES-GCM）：必须与控制器当前的通讯密钥完全一致
  #  ① 出厂默认值 DvaDJlpm5VJRuy5ywyko9eHncH3oDCk4 仅在控制器「首次启动」的会话内有效
  #     （控制器首次启动会在自己的 CtlConfig.yaml 写入新随机密钥，重启控制器后即换用）；
  #  ② 控制器重启或 GUI 保存设置后密钥会变更，AiAgent 在线时会自动接收新密钥并回写到本项；
  #  ③ 若日志出现「通讯密钥与控制器不一致 / AES 解密失败」：
  #     请把本项改为控制器当前通讯密钥（控制器 GUI 设置页可查看），保存后重启 AiAgent；
  #     或保持 AiAgent 在线等待控制器密钥同步。
  TcpKey: "DvaDJlpm5VJRuy5ywyko9eHncH3oDCk4"

  # 节点唯一标识（留空则首次启动自动生成 ai-xxxxxxxx 并回写；多实例部署请保证互不相同）
  UUID: ""

  # 心跳上报间隔（秒）：上报 CPU/内存/任务负载，供控制器监控与失联判定
  HeartbeatSec: 10

  # 空闲任务轮询间隔（秒）：节点空闲时主动向控制器拉取符合条件的 AI 任务
  RequestTaskSec: 60

  # 断线重连间隔（秒）：与控制器断开后的重试等待
  ReconnectSec: 30
`

// EnsureDefaultConfig 配置文件初始化（main.go 在 ConfInit 前调用）：
//  1. 文件不存在 → 写入带中文注释的默认模板（含出厂默认通讯密钥 DvaDJlpm5VJRuy5ywyko9eHncH3oDCk4）；
//  2. 文件已存在（旧版扁平格式/缺键）→ 逐键补写默认值，行级替换保留已有注释。
func EnsureDefaultConfig() {
	_ = os.MkdirAll(filepath.Dir(GConf.YamlFile), 0o755)
	if _, err := os.Stat(GConf.YamlFile); err != nil {
		if werr := os.WriteFile(GConf.YamlFile, []byte(defaultYamlTemplate), 0o644); werr == nil {
			LogDebug(LogOption{LangKey: "ai.conf-01"}, "", GConf.YamlFile)
		}
	}
	// 加载后补齐缺失键（老配置文件兼容；空值视为缺失）
	loadYamlFile()
	defaults := [][2]string{
		{"ai.ControllerAddr", "127.0.0.1:8812"},
		{"ai.TcpKey", DefaultTCPKey},
		{"ai.UUID", ""},
		{"ai.HeartbeatSec", "10"},
		{"ai.RequestTaskSec", "60"},
		{"ai.ReconnectSec", "30"},
	}
	for _, kv := range defaults {
		yamlMu.Lock()
		cur, ok := yamlData[kv[0]]
		if ok && cur != "" {
			yamlMu.Unlock()
			continue
		}
		if kv[1] == "" {
			yamlMu.Unlock()
			continue // UUID 留空由 main 生成后回写，不落空值
		}
		yamlData[kv[0]] = kv[1]
		yamlMu.Unlock()
		_ = writeYamlPreserveComments(kv[0], kv[1])
	}
}

// ConfInit 初始化本地配置（读取配置文件到内存；文件在首次 SetYaml 时落盘）
func ConfInit() {
	loadYamlFile()
	GConf.Available.Store(true) // 2026-09-05 节点管理：默认可用，控制器可下发停用

	// 日志/界面语言（2026-09-18）：此前 `Language` 字段已定义却从未被使用，
	// 日志文案一律内联中文。默认 cn（与 GUI 的 DEFAULT_LOCALE、控制器一致）：
	// 全新安装时 AiAgent 日志为中文，与界面默认语言对齐。
	GConf.Language = GetYaml("ai.Language", LangDefaultCode())
	if !IsSafeLangCode(GConf.Language) { // 防路径穿越：非法代码回落默认语言
		GConf.Language = LangDefaultCode()
	}
}

// InitLanguagePack 按当前语言加载语言包并登记中文默认值。
// 必须在 ConfInit 之后、任何日志输出之前调用（cmd/main.go 已按此顺序）。
// 返回实际加载的语言包文件名，供启动日志展示。
func InitLanguagePack() string {
	file, err := LoadLangByCode(GetDIr(), GConf.Language)
	if err != nil {
		// 语言包坏了不该阻塞启动：继续用内存里的默认值（GetDefaultLang 会补齐）
		LogWarn(LogOption{}, "[AiAgent] language pack load failed: %v", err)
	}
	GetDefaultLang()
	return file
}

// SetLanguage 运行期切换语言（GUI 点「英文」→ 控制器转发 ChangeLanguage）。
// 校验代码 → 持久化 → 热切换语言包（原子替换，不打断在途读操作）。
func SetLanguage(code string) (string, error) {
	if !IsSafeLangCode(code) {
		code = LangDefaultCode()
	}
	GConf.Language = code
	_ = SetYaml("ai.Language", code)
	return LoadLangByCode(GetDIr(), code)
}

// GetYaml 读取配置键原始值。
//
// **每次调用都重读磁盘**（与扫描节点 GetYamlStr 一致）：控制器会在运行期把引导令牌等
// 直接写进本端配置文件，只读启动快照会让这些值永远看不见。详见 loadYamlFileLocked 注释。
func GetYaml(key string, defVal string) string {
	yamlMu.Lock()
	loadYamlFileLocked()
	v, ok := yamlData[key]
	yamlMu.Unlock()
	if ok && v != "" {
		return v
	}
	return defVal
}

// GetYamlInt 读取配置键整数值（<=0 或非法时返回默认值）。同样每次重读磁盘。
func GetYamlInt(key string, defVal int) int {
	yamlMu.Lock()
	loadYamlFileLocked()
	v, ok := yamlData[key]
	yamlMu.Unlock()
	if ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
			return n
		}
	}
	return defVal
}

// SetYaml 写入配置键并落盘（行级替换保留文件内全部中文注释；
// 文件不存在时兜底整表落盘）
func SetYaml(key string, value string) error {
	yamlMu.Lock()
	yamlData[key] = value
	yamlMu.Unlock()
	return writeYamlPreserveComments(key, value)
}

// writeYamlPreserveComments 行级更新配置文件：只改目标键所在行的值，
// 保留文件内其余所有内容（注释/顺序/空行）。键按「最后一段」匹配
// （ai.TcpKey → 匹配 TcpKey: 行，兼容嵌套缩进与旧版扁平 "ai.TcpKey:" 两种格式）；
// 未命中则在文件末尾以扁平键追加。
func writeYamlPreserveComments(key string, value string) error {
	data, err := os.ReadFile(GConf.YamlFile)
	if err != nil {
		return saveYamlFile() // 文件不存在：整表落盘兜底
	}
	seg := key
	if i := strings.LastIndex(key, "."); i >= 0 {
		seg = key[i+1:]
	}
	lines := strings.Split(string(data), "\n")
	reKey := regexp.MustCompile(`^(\s*)(?:[\w.\-]+\.)?(` + regexp.QuoteMeta(seg) + `)\s*:`)
	for i, ln := range lines {
		if m := reKey.FindStringSubmatch(ln); m != nil {
			lines[i] = m[1] + seg + ": " + value
			return os.WriteFile(GConf.YamlFile, []byte(strings.Join(lines, "\n")), 0o644)
		}
	}
	lines = append(lines, key+": "+value)
	return os.WriteFile(GConf.YamlFile, []byte(strings.Join(lines, "\n")), 0o644)
}

// ============================================================================
// AES-GCM 加解密（与控制器/扫描节点完全一致：密钥经 SHA-256 归一化为 32 字节）
// ============================================================================

// NormalizeAESKey 任意长度密钥归一化为 AES-256 的 32 字节密钥（SHA-256）
func NormalizeAESKey(key []byte) []byte {
	hash := sha256.Sum256(key)
	return hash[:]
}

// AesEncryptGCM AES-GCM 加密：输出 = nonce(12字节) + 密文(含 tag)
func AesEncryptGCM(plain, keyVal []byte) ([]byte, error) {
	key := NormalizeAESKey(keyVal)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce, plain, nil)
	return append(nonce, ciphertext...), nil
}

// AesDecryptGCM AES-GCM 解密：输入 = nonce(12字节) + 密文(含 tag)
func AesDecryptGCM(ciphertextWithNonce, keyVal []byte) ([]byte, error) {
	key := NormalizeAESKey(keyVal)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertextWithNonce) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}
	nonce := ciphertextWithNonce[:nonceSize]
	ciphertext := ciphertextWithNonce[nonceSize:]
	return gcm.Open(nil, nonce, ciphertext, nil)
}
