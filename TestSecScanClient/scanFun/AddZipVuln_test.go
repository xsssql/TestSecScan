package scanFun

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// AddVulnZip（批量 POC 下发）回归护栏 —— 2026-09-22
// ============================================================================
//
// 背景：扫描节点一直报
//
//	Func[scan.AddZipVuln-08]-base64解码poc压缩包数据文件名: %!s(int=2902398) 数据长度 &{...} 错误 %!v(MISSING)
//
// 两个叠加缺陷：
//  1. **压缩包永远解不开**：`T.ToStr(JsonCommandAndData.Data)` 拿到的是 **raw JSON 文本**
//     （`T.JsonGetByPath(..., true)` 的语义），字符串值**带首尾双引号** ⇒ 直接 base64 解
//     在第 0 字节就失败（`illegal base64 data at input byte 0`）。
//     后果：>100 条 POC 的批量下发**从未成功**，且指纹同步一轮轮重发、每轮都失败。
//  2. **日志占位符错位**：`LogError(opt, msg, args...)` 在 LangKey 非空时用**语言包文本**当格式串，
//     `msg` 被忽略 —— 旧代码把文件名当 `msg` 传、args 只剩 (len, err)，
//     于是打成 `%!s(int=...)` / `%!v(MISSING)`，真正有用的信息全丢了。
//
// 本用例用**控制器侧真实的封包格式**（`dispatch/VulnList.go` 的 sendPocsToNode 把 zip 字节
// 作为 `[]byte` 放进 Data 字段）+ **节点侧真实的解析方式**（`scanFun/TCPData.go` 用
// `T.JsonGetByPath(data, "Data", true)` 取 raw JSON）构造 TcpDataType，
// 断言解出的字节与原始 zip **逐字节一致**、且能被 `zip.NewReader` 正常读取。

// controllerEnvelope 构造控制器下发 AddVulnZip 时的 TcpDataType（两侧字段与解析方式都照抄生产代码）
func controllerEnvelope(t *testing.T, zipName string, zipBytes []byte) conf.TcpDataType {
	t.Helper()

	// 控制器侧：common.TcpJson{CommandA, Data} 经 json.Marshal —— []byte 会编成 base64 字符串
	payload, err := json.Marshal(struct {
		CommandA string `json:"CommandA"`
		Data     []byte `json:"Data"`
	}{CommandA: zipName, Data: zipBytes})
	if err != nil {
		t.Fatalf("构造下发报文失败: %v", err)
	}

	// 节点侧解析（与 scanFun/TCPData.go 的 TcpData 一致：Data 取**原始 JSON 文本**）
	raw, err := T.JsonGetByPath(payload, "Data", true)
	if err != nil {
		t.Fatalf("节点侧取 Data 失败: %v", err)
	}
	var jcad conf.JsonCommandAndData
	if err := json.Unmarshal(payload, &jcad); err != nil {
		t.Fatalf("解析 CommandA/Data 失败: %v", err)
	}
	if !bytes.Equal(jcad.Data, raw) {
		t.Fatalf("本用例的解析方式与节点侧不一致：%q vs %q", jcad.Data, raw)
	}

	return conf.TcpDataType{
		Command2Str:        "AddVulnZip",
		Command4Str:        "CTL-uuid",
		Data:               payload,
		JsonCommandAndData: jcad,
	}
}

// buildZip 生成一个真实 zip（含两个 yaml 与一个非 yaml，用于验证只落 yaml 的过滤）
func buildZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range []struct{ name, body string }{
		{"CVE-2021-0001.yaml", "aes-ciphertext-A"},
		{"CVE-2021-0002.yaml", "aes-ciphertext-B"},
		{"readme.txt", "should be skipped"},
	} {
		w, err := zw.Create(f.name)
		if err != nil {
			t.Fatalf("写 zip 条目失败: %v", err)
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			t.Fatalf("写 zip 内容失败: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("关闭 zip 失败: %v", err)
	}
	return buf.Bytes()
}

// TestAddZipVulnDecodeMatchesControllerBytes 解出的字节必须与控制器发出的 zip 完全一致
func TestAddZipVulnDecodeMatchesControllerBytes(t *testing.T) {
	zipBytes := buildZip(t)
	tcpData := controllerEnvelope(t, "batch.zip", zipBytes)

	// 先钉住"陷阱"本身：节点侧的 Data 是 **raw JSON**，字符串值带首尾双引号 ——
	// 这正是旧写法 `T.Base64Convert(T.ToStr(Data))` 必然失败的原因。
	if !bytes.HasPrefix(tcpData.JsonCommandAndData.Data, []byte{'"'}) {
		t.Fatalf("JsonCommandAndData.Data 应是带引号的 raw JSON 文本，实际: %q",
			firstN(tcpData.JsonCommandAndData.Data, 16))
	}
	if _, err := T.Base64Convert(T.ToStr(tcpData.JsonCommandAndData.Data), false); err == nil {
		t.Fatal("对带引号的 raw JSON 直接 base64 解码本应失败 —— 若这里不失败，说明本用例前提已变")
	}

	name, data, err := zipPocFromTcpData(tcpData)
	if err != nil {
		t.Fatalf("解析压缩包失败（这正是用户报的 scan.AddZipVuln-08）: %v", err)
	}
	if name != "batch.zip" {
		t.Errorf("压缩包文件名 = %q, 期望 batch.zip", name)
	}
	if !bytes.Equal(data, zipBytes) {
		t.Fatalf("解出的字节与控制器发出的 zip 不一致: 得到 %d 字节, 期望 %d 字节", len(data), len(zipBytes))
	}
}

// TestAddZipVulnUnzipIsReadable 解出的字节必须是一个能正常读取的 zip，且条目内容原样
func TestAddZipVulnUnzipIsReadable(t *testing.T) {
	zipBytes := buildZip(t)
	_, data, err := zipPocFromTcpData(controllerEnvelope(t, "batch.zip", zipBytes))
	if err != nil {
		t.Fatalf("解析压缩包失败: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader 失败（解压链路的下一环，用户报的「解压失败」即在此）: %v", err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("打开 %s 失败: %v", f.Name, err)
		}
		body, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", f.Name, err)
		}
		got[f.Name] = string(body)
	}

	want := map[string]string{
		"CVE-2021-0001.yaml": "aes-ciphertext-A",
		"CVE-2021-0002.yaml": "aes-ciphertext-B",
		"readme.txt":         "should be skipped",
	}
	if len(got) != len(want) {
		t.Fatalf("zip 条目数 = %d, 期望 %d", len(got), len(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("条目 %s 内容 = %q, 期望 %q", k, got[k], v)
		}
	}
}

// TestAddZipVulnRejectsBadPayload 坏数据必须返回错误（节点据此记日志），不能 panic
func TestAddZipVulnRejectsBadPayload(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{"Data 为 null", `{"CommandA":"batch.zip","Data":null}`},
		{"Data 不是 base64 字符串", `{"CommandA":"batch.zip","Data":"这不是base64!!!"}`},
		{"Data 是对象", `{"CommandA":"batch.zip","Data":{"a":1}}`},
		{"整个报文不是 JSON", `not-json-at-all`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tcpData := conf.TcpDataType{
				Data:               []byte(c.payload),
				JsonCommandAndData: conf.JsonCommandAndData{CommandA: "batch.zip"},
			}
			if _, _, err := zipPocFromTcpData(tcpData); err == nil {
				t.Fatal("坏数据应当返回错误，否则节点会拿空字节去解压")
			}
		})
	}
}

// TestAddZipVulnEmptyZipRejected 空压缩包要被明确拒绝（否则 zip.NewReader 的报错更难懂）
func TestAddZipVulnEmptyZipRejected(t *testing.T) {
	tcpData := controllerEnvelope(t, "batch.zip", nil)
	_, _, err := zipPocFromTcpData(tcpData)
	if err == nil {
		t.Fatal("空压缩包应当返回错误")
	}
}

func firstN(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}

// ============================================================================
// 同族缺陷：AddVuln（逐条下发）注册内存库的条件写反了
// ============================================================================
//
// `AddVuln` 落地文件后是这样注册的：
//
//	if err != nil {            // ← 反了：成功时 err == nil，于是**永不注册**
//	    if onePoc.VulnIde != "" { ...GConf.POC.GoPoc / YamlHashes... }
//	}
//
// 而兄弟实现 `ScanTask.GetAllVulnYaml`（从磁盘重建内存库）用的是 `err == nil`。
// 后果与压缩包那条同源：文件落了盘，但 `YamlHashes` 没更新 ⇒ 节点继续上报旧指纹
// ⇒ 控制器**每轮同步都重发同一批 POC**；且新 POC 在重启前不可用。
//
// 本用例钉住 `YamlPocRead` 的成功语义（成功 ⇒ err == nil），这正是"条件必须用 == "的依据。

// TestYamlPocReadSucceedsOnValidFile 一份合法的 AES 密文 yaml：读取成功且 err == nil
func TestYamlPocReadSucceedsOnValidFile(t *testing.T) {
	key := "unit-test-key-0123456789"
	dir := t.TempDir()
	path := filepath.Join(dir, "CVE-2099-0001.yaml")

	yamlText := "VulnIde: CVE-2099-0001\nVulnName: unit test poc\nRank: 3\n"
	enc, err := conf.AesEncryptGCM([]byte(yamlText), []byte(key))
	if err != nil {
		t.Fatalf("AesEncryptGCM 失败: %v", err)
	}
	if err := os.WriteFile(path, enc, 0644); err != nil {
		t.Fatalf("写临时 yaml 失败: %v", err)
	}

	var form conf.VulnFormYaml
	err = conf.YamlPocRead(path, &form, []byte(key))
	if err != nil {
		t.Fatalf("合法文件读取**必须**返回 nil（AddVuln 里 `if err != nil` 的注册条件因此是反的）: %v", err)
	}
	if form.VulnIde != "CVE-2099-0001" {
		t.Fatalf("VulnIde = %q, 期望 CVE-2099-0001（成功时字段已完整解析）", form.VulnIde)
	}

	// 反向：错 key ⇒ 必然报错（此时不应把半截数据注册进内存库）
	var bad conf.VulnFormYaml
	if err := conf.YamlPocRead(path, &bad, []byte("wrong-key")); err == nil {
		t.Fatal("用错误的 key 解密必须报错")
	}
}
