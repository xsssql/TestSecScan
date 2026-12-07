package confType

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/TestSecTcpSec/tcpsec"
	"github.com/google/uuid"
	T "github.com/xsssql/tools/tools"
	"os"
	"reflect"
	"regexp"
)

// GetDIr 获取当前运行目录,目录结尾带 /  如 /root/123/
//
// 2026-10-03 接入 tcpsec.ResolveRoot 统一解析（口径与控制器 common.GetDIr 一致，
// 见 md/打包与路径方案.md 第三节）：打包态 = exe 同目录；开发态 = 仓库布局（go.work 标记）；
// 单测隔离 = TSS_ROOT 指向临时目录（tcpsec/testenv）。此前直接用 CWD，从非预期目录
// 启动会凭空生成空白配置。结果进程内缓存（ResolveEndDirCached，口径定格）。
func GetDIr() string {
	return tcpsec.ResolveRoot(tcpsec.EndScanNode, "ScanConfig").EndDir + "/"
}

// PocRootDir POC 数据根目录（<运行目录>/scan-poc/，2026-09-21 加组件标识）。
//
// 为什么加 scan- 前缀：控制器 / 扫描节点 / AiAgent 可能被部署在**同一个运行目录**下，
// 而本端与控制器的 POC 子树结构**完全同名**（poc/cn/yaml/、poc/wasm/<VulnIde>/、
// poc/pathScanTemplate/…）。同目录时本端会直接写进控制器的权威 POC 库，其中删除类操作
// （DelPathScanDir 删 poc/pathScanTemplate）会连带删掉控制器的内置目录扫描字典。
// 故本端 POC 一律落在 scan-poc/ 下，与控制器的 poc/ 彻底分离。
//
// 注意：**不做** poc/ → scan-poc/ 的一次性迁移——同目录部署时那会把控制器的 POC 库整体
// 搬走。升级后本端 POC 由指纹同步（PocSync）自动从控制器重新下发（指纹表只在内存，
// 启动时按磁盘重建，故重启后必然上报"本地为空"→ 控制器全量补发）。
func PocRootDir() string {
	return GetDIr() + "scan-poc"
}

// PocYamlDir yaml POC 存储目录（scan-poc/yaml/）。
//
// 2026-09-27 单文件多语言改造：POC 文本（名称/描述/修复建议/受影响产品）改为在单个
// YAML 文件内按语言存放（Languages + DefaultLanguage），控制器对全部节点下发**同一份**
// 多语言 POC，本端不再按语言分目录（此前 scan-poc/<语言>/yaml/ 的隔离失去意义——
// 那是为了"不同语言的节点存不同语言的 POC"，现在一份文件全语言通用）。
//
// 首次调用时做一次性迁移：旧语言目录 scan-poc/<语言>/yaml 存在且新目录不存在 → 整体改名
// 到 scan-poc/yaml（多语言改造前的存量 POC 继续可用）；迁移后的存量 POC 由指纹同步
// （PocSync）自动清理控制器已删除/更新的陈旧模版。
func PocYamlDir() string {
	dir := PocRootDir() + "/yaml/"

	// 一次性迁移：旧语言目录 → 固定目录（多语言改造前的存量）
	lang := GConf.Language
	if lang == "" || !IsValidString(lang) { //IsAlphaNumeric 同款防目录遍历
		lang = "en"
	}
	oldDir := PocRootDir() + "/" + lang + "/yaml"
	if T.IsFileDirExists(oldDir) && !T.IsFileDirExists(dir) {
		_ = os.Rename(oldDir, dir)
	}
	return dir
}

// ConfInit 配置软件包初始化
func ConfInit() {
	uuid.EnableRandPool()       // 启用随机池（大幅减少锁竞争）
	GConf.Available.Store(true) // 2026-09-05 节点管理：默认可用，控制器可下发停用
}

// UUID 获取UUID
func UUID(pfx string) string {
	id, err := uuid.NewV7()
	if err != nil {
		return pfx + uuid.NewString()
	}

	return pfx + id.String()
}

// IsValidString
// 只能包含:
// - 数字
// - 字母
// - - 符号
func IsValidString(s string) bool {
	var validNameRegex = regexp.MustCompile(`^[a-zA-Z0-9-]+$`)
	return validNameRegex.MatchString(s)
}

// ToJson 通用函数：可以是结构体、JSON 字符串或 JSON []byte 最后合并为json数据发送
// 参数1 为实际指令
// 参数2 v 可以传json数据也可以传结构体
func ToJson(commandA string, TaskIde string, v any) ([]byte, error) {
	var data any

	switch val := v.(type) {

	case json.RawMessage:
		// 直接使用原始 JSON
		data = json.RawMessage(val)

	case []byte:
		// 尝试是否是 JSON
		var tmp interface{}
		if json.Unmarshal(val, &tmp) == nil {
			data = tmp
		} else {
			// 否则，当成普通字符串
			data = string(val)
		}

	case string:
		// 尝试是否是 JSON
		var tmp interface{}
		if json.Unmarshal([]byte(val), &tmp) == nil {
			data = tmp
		} else {
			// 普通文本，不是 JSON
			// 普通文本，不是 JSON
			data = val
		}

	default:
		rv := reflect.ValueOf(v)

		// 结构体或指针 → 转 map
		if rv.Kind() == reflect.Struct || (rv.Kind() == reflect.Ptr && rv.Elem().Kind() == reflect.Struct) {
			b, err := json.Marshal(v)
			if err != nil {
				return nil, fmt.Errorf("结构体转JSON失败: %w", err)
			}
			if err := json.Unmarshal(b, &data); err != nil {
				return nil, fmt.Errorf("结构体转map失败: %w", err)
			}
		} else {
			// 普通类型（int、float、map 等）
			data = v
		}
	}

	result := TcpJson{
		Command1: commandA,
		TaskIde:  TaskIde,
		Data:     data,
	}

	return json.MarshalIndent(result, "", "  ")
}

var (
	ErrPayloadTooLarge     = errors.New("json anti-dos: payload size exceeds maximum limit")
	ErrJSONTooDeeplyNested = errors.New("json anti-dos: nesting depth exceeds maximum limit")
	ErrInvalidJSONSyntax   = errors.New("json anti-dos: invalid json syntax")
)

// IsJSONBytesAntiDoS 核心防御函数（线程安全）
// - data: 传入的原始 JSON byte 数组
// - maxBytes: 允许的最大字节长度（传 0 代表无限制）单位MB
// - maxDepth: 允许的最大嵌套层数（传 0 代表无限制）
//
// 2026-09-12 与控制器 common/Other.go 的实现逐字对齐（镜像约束）：
// 旧版是"朴素括号计数"，会把 JSON **字符串内部**的 { } 也计入嵌套深度。
// DNSLog Payload 里天然全是花括号（如 `${jndi:ldap://...}`、`${${lower:...}}`），
// 一旦某条 Payload 花括号不配对，整份 DnsLogPluginConfig 会被判为非法 JSON 而**整包丢弃**
// ——扫描节点 DnsLogUrl/Payloads 得不到更新，vuln-000008 直接"反连域名为空"跳过。
// 现改为字符串感知：引号内不计深度，并处理转义、首尾空白与最终闭合校验。
func IsJSONBytesAntiDoS(data []byte, maxBytes int, maxDepth int, TargetUUID string) error {
	if len(data) < 1 {
		return nil
	}

	// 1. 熔断大包
	if maxBytes > 0 && len(data) > maxBytes*1024*1024 {
		return ErrPayloadTooLarge
	}

	// 去除前后不可见空白字符（换行/空格/\x00 等）
	data = bytes.TrimSpace(data)

	// 2. 字符串感知的深度扫描
	if maxDepth > 0 {
		currentDepth := 0
		inString := false

		for i := 0; i < len(data); i++ {
			b := data[i]

			if inString && b == '\\' {
				i++
				continue
			}
			if b == '"' {
				inString = !inString
				continue
			}
			if inString {
				continue
			}

			switch b {
			case '[', '{':
				currentDepth++
				if currentDepth > maxDepth {
					_ = LogError(LogOption{TargetUUID: TargetUUID}, "json anti-dos: %v", ErrJSONTooDeeplyNested)
					return ErrJSONTooDeeplyNested
				}
			case ']', '}':
				currentDepth--
				if currentDepth < 0 {
					_ = LogError(LogOption{TargetUUID: TargetUUID}, "json anti-dos: %v", ErrInvalidJSONSyntax)
					return ErrInvalidJSONSyntax
				}
			}
		}

		if currentDepth != 0 {
			_ = LogError(LogOption{TargetUUID: TargetUUID}, "json anti-dos: %v", ErrInvalidJSONSyntax)
			return ErrInvalidJSONSyntax
		}
	}

	// 3. 基础语法合法性校验
	if !json.Valid(data) {
		_ = LogError(LogOption{TargetUUID: TargetUUID}, "json anti-dos: %v", ErrInvalidJSONSyntax)
		return ErrInvalidJSONSyntax
	}

	return nil
}
