package wasmScan

import (
	"encoding/json"
	"fmt"
	"strconv"

	T "github.com/xsssql/tools/tools"
)

// ============================================================
// WASM 插件内置工具函数（env.scan_call 统一入口）
//
// 从 github.com/xsssql/tools/tools 提取「安全」函数公开给 WASM 插件调用：
//   - 编码/解码：Base64 / Hex / URL / HTML / 字符编码转换
//   - 哈希：MD5 / SHA1 / SHA224 / SHA256 / SHA384 / SHA512 / CRC32 / CRC64
//   - 字符串/CSV/JSON 读取/时间/随机/类型转换
//
// 安全边界（防 RCE，类 Lua 历史问题）：
//   - 不公开任何文件读写、进程/系统命令、DNS/任意网络、HTTP 直连能力；
//   - HTTP 统一走 env.scan_http（经任务代理、限时、响应大小限制）；
//   - 插件无法访问宿主文件系统与执行外部程序，只能通过受控 API 做检测。
// ============================================================

// builtinFunc 一个内置函数
type builtinFunc struct {
	ID   int
	Name string
	Desc string
	Args []string // 参数说明（SDK 注释用）
	Fn   func(args []any) (string, error)
}

// builtinFuncs 内置函数表（ID 与 SDK 保持一致，新增函数在表尾追加 ID）
var builtinFuncs = []builtinFunc{
	{1, "to_str", "任意值转字符串", []string{"value"}, func(a []any) (string, error) { return T.ToStr(arg(a, 0)), nil }},
	{2, "to_int", "任意值转整数", []string{"value"}, func(a []any) (string, error) { return fmt.Sprintf("%d", T.ToInt(arg(a, 0))), nil }},
	{3, "to_int64", "任意值转 int64", []string{"value"}, func(a []any) (string, error) { return fmt.Sprintf("%d", T.ToInt64(arg(a, 0))), nil }},
	{4, "to_uint32", "任意值转 uint32", []string{"value"}, func(a []any) (string, error) { return fmt.Sprintf("%d", T.ToUint32(arg(a, 0))), nil }},
	{5, "to_uint64", "任意值转 uint64", []string{"value"}, func(a []any) (string, error) { return fmt.Sprintf("%d", T.ToUint64(arg(a, 0))), nil }},
	{6, "to_float", "任意值转浮点数", []string{"value"}, func(a []any) (string, error) { return strconv.FormatFloat(T.ToFloat64(arg(a, 0)), 'f', -1, 64), nil }},
	{7, "to_bool", "任意值转布尔", []string{"value"}, func(a []any) (string, error) { return fmt.Sprintf("%v", T.ToBool(arg(a, 0))), nil }},
	{8, "to_bytes", "任意值转字节串（字符串形式返回）", []string{"value"}, func(a []any) (string, error) { return string(T.ToBytes(arg(a, 0))), nil }},

	{10, "base64_encode", "Base64 编码", []string{"data"}, func(a []any) (string, error) { return bytesToString(T.Base64Convert(arg(a, 0), true)) }},
	{11, "base64_decode", "Base64 解码", []string{"data"}, func(a []any) (string, error) { return bytesToString(T.Base64Convert(arg(a, 0), false)) }},
	{12, "bytes_to_hex", "字节转十六进制（无空格）", []string{"data"}, func(a []any) (string, error) { return T.BytesToHexString(T.ToBytes(arg(a, 0)), false), nil }},
	{13, "hex_to_bytes", "十六进制转字节串", []string{"hex"}, func(a []any) (string, error) {
		b, err := T.HexStringToBytes(argStr(a, 0))
		if err != nil {
			return "", err
		}
		return string(b), nil
	}},
	{14, "url_encode", "URL 编码", []string{"input"}, func(a []any) (string, error) { return T.URLEncodeDecode(argStr(a, 0), true) }},
	{15, "url_decode", "URL 解码", []string{"input"}, func(a []any) (string, error) { return T.URLEncodeDecode(argStr(a, 0), false) }},
	{16, "html_encode", "HTML 实体编码", []string{"data"}, func(a []any) (string, error) { return bytesToString(T.HTMLConvert(arg(a, 0), true)) }},
	{17, "html_decode", "HTML 实体解码", []string{"data"}, func(a []any) (string, error) { return bytesToString(T.HTMLConvert(arg(a, 0), false)) }},
	{18, "charset_convert", "字符编码转换（如 GBK→UTF-8）", []string{"data", "targetEncoding", "autoDetect"}, func(a []any) (string, error) {
		return bytesToString(T.EncodeConvert(arg(a, 0), argStr(a, 1), argBool(a, 2)))
	}},

	{20, "md5", "MD5 哈希（内存模式）", []string{"data"}, func(a []any) (string, error) { return hashOne(a, T.HashMD5) }},
	{21, "sha1", "SHA1 哈希", []string{"data"}, func(a []any) (string, error) { return hashOne(a, T.HashSHA1) }},
	{22, "sha224", "SHA224 哈希", []string{"data"}, func(a []any) (string, error) { return hashOne(a, T.HashSHA224) }},
	{23, "sha256", "SHA256 哈希", []string{"data"}, func(a []any) (string, error) { return hashOne(a, T.HashSHA256) }},
	{24, "sha384", "SHA384 哈希", []string{"data"}, func(a []any) (string, error) { return hashOne(a, T.HashSHA384) }},
	{25, "sha512", "SHA512 哈希", []string{"data"}, func(a []any) (string, error) { return hashOne(a, T.HashSHA512) }},
	{26, "crc32", "CRC32 校验", []string{"data"}, func(a []any) (string, error) { return hashOne(a, T.HashCRC32) }},
	{27, "crc64", "CRC64 校验", []string{"data"}, func(a []any) (string, error) { return hashOne(a, T.HashCRC64) }},

	{30, "rand_str", "随机字符串（mode: 1小写|2数字|4大写|8特殊，可组合）", []string{"mode", "length"}, func(a []any) (string, error) {
		return T.RandStr(argInt(a, 0), argInt(a, 1)), nil
	}},

	{40, "left_of", "取分隔符左侧内容", []string{"s", "keyWord"}, func(a []any) (string, error) { return T.GetLeftOfUnderscore(argStr(a, 0), argStr(a, 1)), nil }},
	{41, "right_of", "取分隔符右侧内容", []string{"s", "keyWord"}, func(a []any) (string, error) { return T.GetRightOfSeparator(argStr(a, 0), argStr(a, 1)), nil }},
	{42, "middle_of", "取两个标记之间的内容", []string{"s", "left", "right"}, func(a []any) (string, error) {
		return T.GetMiddleOfSeparator(argStr(a, 0), argStr(a, 1), argStr(a, 2)), nil
	}},
	{43, "text_between", "取两个文本之间的内容（返回 {\"pos\":n,\"text\":\"\"}）", []string{"source", "start", "end", "startPosition", "offset", "fallbackToSource"}, func(a []any) (string, error) {
		pos, text := T.GetTextTwoMiddle(argStr(a, 0), argStr(a, 1), argStr(a, 2), argInt(a, 3), argStr(a, 4), argBool(a, 5))
		b, _ := json.Marshal(map[string]any{"pos": pos, "text": text})
		return string(b), nil
	}},
	{44, "csv_to_line", "字符串切片转一行 CSV", []string{"fields", "lineBreak"}, func(a []any) (string, error) {
		fields := argStrs(a, 0)
		return string(T.CSVStringsToLine(fields, argBool(a, 1))), nil
	}},
	{45, "csv_clean", "清洗字符串切片（返回 JSON 数组）", []string{"fields"}, func(a []any) (string, error) {
		cleaned := T.CsvCleanStrings(argStrs(a, 0))
		b, _ := json.Marshal(cleaned)
		return string(b), nil
	}},

	{50, "json_get", "按路径读取 JSON 值（返回字符串）", []string{"jsonData", "path"}, func(a []any) (string, error) {
		return T.JsonGetByPathStr(T.ToBytes(arg(a, 0)), argStr(a, 1)), nil
	}},
	{51, "json_get_raw", "按路径读取 JSON 原始值", []string{"jsonData", "path"}, func(a []any) (string, error) {
		b, err := T.JsonGetByPath(T.ToBytes(arg(a, 0)), argStr(a, 1), true)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}},

	{60, "timestamp", "时间转时间戳", []string{"timeStr", "isMilli"}, func(a []any) (string, error) {
		return fmt.Sprintf("%d", T.TimeToTimeStamp(arg(a, 0), argBool(a, 1))), nil
	}},
	{61, "timestamp_str", "时间戳转时间字符串", []string{"ts", "isMilli"}, func(a []any) (string, error) {
		return T.TimeStampToStr(argInt64(a, 0), argBool(a, 1)), nil
	}},
	{62, "format_time", "时间偏移计算（param: 天/时/分/秒等，见 tools 文档）", []string{"now", "param"}, func(a []any) (string, error) {
		return T.GetFormatTimeByParam(argStr(a, 0), argInt(a, 1)), nil
	}},
}

// builtinByID 按 ID 索引内置函数
func builtinByID(id int) *builtinFunc {
	for i := range builtinFuncs {
		if builtinFuncs[i].ID == id {
			return &builtinFuncs[i]
		}
	}
	return nil
}

// CallBuiltinByID 按 ID 调用内置工具函数（供 wasmApp 等外部包复用同一安全函数表）。
// args 为解析后的参数切片（JSON 数组反序列化结果），返回函数执行结果字符串。
func CallBuiltinByID(id int, args []any) (string, error) {
	fn := builtinByID(id)
	if fn == nil {
		return "", fmt.Errorf("未知的内置函数 ID: %d", id)
	}
	return fn.Fn(args)
}

// hashOne 内存模式哈希计算
func hashOne(a []any, hashType int) (string, error) {
	h, ok := T.HashCalc(arg(a, 0), 1, hashType)
	if !ok {
		return "", fmt.Errorf("哈希计算失败")
	}
	return h, nil
}

// bytesToString 字节结果转字符串
func bytesToString(b []byte, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ---- 参数辅助（args 来自 JSON 数组解析，可能是 string/float64/bool/nil） ----
func arg(args []any, i int) any {
	if i < len(args) {
		return args[i]
	}
	return nil
}
func argStr(args []any, i int) string  { return T.ToStr(arg(args, i)) }
func argInt(args []any, i int) int     { return T.ToInt(arg(args, i)) }
func argInt64(args []any, i int) int64 { return T.ToInt64(arg(args, i)) }
func argBool(args []any, i int) bool   { return T.ToBool(arg(args, i)) }
func argStrs(args []any, i int) []string {
	if i >= len(args) {
		return nil
	}
	if arr, ok := args[i].([]any); ok {
		out := make([]string, 0, len(arr))
		for _, v := range arr {
			out = append(out, T.ToStr(v))
		}
		return out
	}
	if arr, ok := args[i].([]string); ok {
		return arr
	}
	return []string{argStr(args, i)}
}

// builtinNames 返回全部内置函数名（SDK 生成/调试用）
func builtinNames() []string {
	names := make([]string, 0, len(builtinFuncs))
	for _, f := range builtinFuncs {
		names = append(names, f.Name)
	}
	return names
}
