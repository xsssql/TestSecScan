package scanFun

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"github.com/TestSecScanClient/ScanTask"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/gopoc"
	T "github.com/xsssql/tools/tools"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// zipPocFromTcpData 从 AddVulnZip 的 TCP 数据里取出「压缩包文件名 + 压缩包字节」。
//
// 取值必须走 `json.Unmarshal`（与 AddVuln 同一套做法），**不能**直接对
// `tcpData.JsonCommandAndData.Data` 做 base64 解码：
//  1. 控制器把 zip 字节作为 `[]byte` 放进 `Data` 字段，`json.Marshal` 会编成
//     **base64 字符串**（`"UEsDBBQ..."`）；
//  2. 节点侧的 `JsonCommandAndData.Data` 是 `T.JsonGetByPath(..., true)` 的结果，
//     即 **raw JSON 文本**，字符串值**带首尾双引号**。
//
// 于是 `T.Base64Convert(T.ToStr(Data), false)` 的第 0 个字节就是 `"` ⇒
// `illegal base64 data at input byte 0`：**>100 条 POC 的批量下发从未成功过**
// （≤100 条走逐条 AddVuln 明文，不受影响），且指纹同步会一轮轮重发同一个压缩包、
// 每轮都解压失败（2026-09-22 修复）。
// 交给 encoding/json 解 `[]byte` 字段，base64 与转义都由标准库处理。
func zipPocFromTcpData(tcpData conf.TcpDataType) (fileName string, zipData []byte, err error) {
	var zipPoc conf.JsonCommandAndDataByte
	if err := json.Unmarshal(tcpData.Data, &zipPoc); err != nil {
		return tcpData.JsonCommandAndData.CommandA, nil, err
	}
	if len(zipPoc.Data) == 0 {
		return zipPoc.CommandA, nil, errEmptyZipPoc
	}
	return zipPoc.CommandA, zipPoc.Data, nil
}

// errEmptyZipPoc 压缩包内容为空（Data 字段缺失、为 null、或不是 base64 字符串）
var errEmptyZipPoc = errors.New("zip payload is empty (Data missing, null, or not a base64 string)")

// AddZipVuln 添加多个Zip压缩后的漏洞,zip内Poc已经加密处理
func (fun *ScanFunClient) AddZipVuln(conn net.Conn, tcpData conf.TcpDataType) {
	zipFileName, zipData, err := zipPocFromTcpData(tcpData)
	if err != nil {
		// 注意：LangKey 非空时**语言包文本才是格式串**，调用方传入的 msg 会被忽略 ——
		// 参数必须全部放进 args，否则占位符与实参错位（此前日志打成
		// `%!s(int=2902398) ... %!v(MISSING)` 就是这么来的）。
		conf.LogError(conf.LogOption{
			TargetUUID: tcpData.Command4Str,
			LangKey:    "scan.AddZipVuln-08",
		}, "", zipFileName, len(tcpData.JsonCommandAndData.Data), err)
		return
	}

	outPath := conf.PocYamlDir()

	// 创建输出目录
	err = os.MkdirAll(outPath, 0755)
	if err != nil {
		_ = conf.LogError(conf.LogOption{
			TargetUUID: tcpData.Command4Str,
			LangKey:    "scan.AddZipVuln-01",
		}, "", outPath, err)

		return
	}

	// 读取 zip 数据
	zipReader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddZipVuln-02"}, "", zipFileName, err)
		return
	}

	// 解压文件
	for _, file := range zipReader.File {
		// 防止 ZipSlip 路径穿越
		cleanName := filepath.Clean(file.Name)
		// 只允许 yaml 文件
		if !strings.HasSuffix(strings.ToLower(cleanName), ".yaml") {
			continue
		}

		// 最终输出路径
		dstPath := filepath.Join(outPath, cleanName)

		// 防止 ../../ 路径逃逸
		if !strings.HasPrefix(dstPath, filepath.Clean(outPath)+string(os.PathSeparator)) {
			_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddZipVuln-03"}, "", file.Name)
			continue
		}

		// 创建父目录
		err = os.MkdirAll(filepath.Dir(dstPath), 0755)
		if err != nil {
			_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddZipVuln-04"}, "", dstPath, err)
			continue
		}

		// 打开 zip 内文件
		rc, err := file.Open()
		if err != nil {
			_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddZipVuln-05"}, "", file.Name, err)
			continue
		}

		// 读取文件内容
		fileData, err := io.ReadAll(rc)
		_ = rc.Close()

		if err != nil {
			_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddZipVuln-06"}, "", file.Name, err)
			continue
		}

		// 写入文件
		err = os.WriteFile(dstPath, fileData, 0644)
		if err != nil {
			_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddZipVuln-07"}, "", dstPath, err)
			continue
		}
	}

	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddZipVuln-09"}, "", len(zipReader.File))
}

// AddVuln 添加单个漏洞到本地磁盘
func (fun *ScanFunClient) AddVuln(conn net.Conn, tcpData conf.TcpDataType) {
	var poc conf.JsonCommandAndDataByte

	err := json.Unmarshal(tcpData.Data, &poc)
	if err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddVuln-03"}, "", err, T.ToStr(tcpData.JsonCommandAndData.Data))
		return
	}

	VulnIde := poc.CommandA
	if VulnIde == "" || conf.IsValidString(VulnIde) == false {
		VulnIde = conf.UUID("vuln-")
	}
	conf.LTask.Lock()
	key := conf.GConf.POC.Key
	conf.LTask.Unlock()

	// 检测是否为 Go 热加载 POC 源码（以 package 声明或 @meta 注释头开头）
	isGoPoc := isGoPocSource(poc.Data)

	//保存poc到文件（yaml 或 Go 热加载密文）——yaml 落当前语言目录 scan-poc/<语言>/yaml/（2026-09-08）
	outPath := conf.PocYamlDir() + VulnIde + ".yaml"
	if isGoPoc {
		// 2026-09-13：本地 Go POC 是 AES 密文，改用专属扩展名 .gopoc（旧为 .go），
		// 否则密文被 Go 工具链当源码编译 → go build ./... 报 illegal character
		outPath = conf.PocRootDir() + "/go/" + gopoc.StoreFileName(VulnIde)
	}
	_ = os.MkdirAll(filepath.Dir(outPath), 0755) //语言目录可能首次写入，确保存在

	//AES加密Poc数据
	aesData, err := conf.AesEncryptGCM(poc.Data, []byte(key))
	if err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddVuln-04"}, "", err, T.ToStr(tcpData.JsonCommandAndData.Data))
		return
	}

	err = T.WriteToFile(outPath, aesData, 0)

	if err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddVuln-02"}, "", err, T.ToStr(tcpData.JsonCommandAndData.Data))
		return
	}

	//将Poc写到全局poc列表,方便后期直接从全局map里面拿无需在从文件循环读取
	if isGoPoc {
		// Go 热加载 POC：解析 @meta 注释头注册
		source, _ := conf.AesDecryptGCM(aesData, []byte(key))
		form := gopoc.MetaToVulnForm(string(source), VulnIde)
		if form.VulnIde == "" {
			form.VulnIde = VulnIde
		}
		form.SearchText = common.SearchVulnText(form)
		conf.LTask.Lock()
		conf.GConf.POC.GoPoc[form.VulnIde] = form
		if strings.Index(conf.GConf.POC.AllVulnIde, form.VulnIde) == -1 {
			conf.GConf.POC.AllVulnIde = conf.GConf.POC.AllVulnIde + form.VulnIde + ","
		}
		delete(conf.GConf.POC.YamlHashes, form.VulnIde) //Go POC 不参与 yaml 指纹同步，从指纹表中移除
		conf.LTask.Unlock()
		return
	}

	var onePoc conf.VulnFormYaml
	err = conf.YamlPocRead(outPath, &onePoc, []byte(key))

	// 条件必须是 `err == nil`（2026-09-22 修）：`YamlPocRead` 成功时返回 nil，
	// 原先写成 `if err != nil` ⇒ **成功时永不注册**，于是文件落了盘但内存库与
	// `YamlHashes` 都没更新 ⇒ 节点继续上报旧指纹 ⇒ 控制器**每轮同步都重发同一批 POC**，
	// 且新 POC 在重启前不可用。兄弟实现 `ScanTask.GetAllVulnYaml` 用的就是 `err == nil`。
	if err == nil {
		if onePoc.VulnIde != "" {

			onePoc.NormalizeMultiLang()    //多语言规范化（2026-09-27）：必须先于指纹计算，保证 DefaultLanguage 归一口径与控制器一致
			onePoc.NormalizeScanCategory() //扫描类别兜底（与控制器装载口径一致，保证指纹对齐）
			onePoc.NormalizeDetectMethod() //检测方式兜底（与控制器装载口径一致，保证指纹对齐）
			onePoc.SearchText = common.SearchVulnText(onePoc)
			conf.LTask.Lock()
			if conf.GConf.POC.YamlHashes == nil {
				conf.GConf.POC.YamlHashes = make(map[string]string)
			}
			conf.GConf.POC.GoPoc[onePoc.VulnIde] = onePoc
			conf.GConf.POC.YamlHashes[onePoc.VulnIde] = conf.PocFingerprintOf(onePoc) //同步指纹表

			if strings.Index(conf.GConf.POC.AllVulnIde, onePoc.VulnIde) == -1 {
				conf.GConf.POC.AllVulnIde = conf.GConf.POC.AllVulnIde + onePoc.VulnIde + ","
			}

			conf.LTask.Unlock()
		}

	}

}

// isGoPocSource 判断数据是否为 Go 热加载 POC 源码
func isGoPocSource(data []byte) bool {
	s := strings.TrimSpace(T.ToStr(data))
	return strings.HasPrefix(s, "package ") || strings.Contains(s, "@meta:")
}

// SyncPocOnce 方案A POC 同步（2026-09-07）：向控制器上报本机 yaml POC 指纹（逐份内容指纹 +
// 按 VulnIde 排序汇总的总指纹），控制器同口径对比后：
//   - 指纹一致 → 无需同步；
//   - 节点缺失/内容变更 → 控制器经既有链路补发（AddVuln / AddVulnZip）；
//   - 节点多出（控制器已删除）→ 控制器下发 PocSyncDelete，节点删除本地文件并重载内存库。
//
// 触发点：TCP 连接成功后（TcpClient.StartTcp）与收到任务下发时（QueueTaskInit）。
// 指纹口径：仅 yaml POC（与控制器 GetAllVulnYaml 的 VulnType=0 同口径），Go/WASM 不参与。
func SyncPocOnce(conn net.Conn) {
	if conn == nil {
		return
	}
	req := conf.BuildPocSyncRequest()
	// 同步触发留痕（2026-11-21）：增量同步此前完全静默——节点发了没有、发了多大、控制器
	// 收没收到全靠猜（实测"内容变更后重连不补发"排障时只能人肉比对两侧文件 mtime）。
	if wire, err := json.Marshal(req); err == nil {
		conf.LogInfo(conf.LogOption{LangKey: "scan.SyncPocOnce-01"}, "", len(req.Details), len(wire))
	} else {
		conf.LogError(conf.LogOption{LangKey: "scan.SyncPocOnce-03"}, "", err)
	}
	if err := conf.Call.SendTcpDataJson(conn, "other", "PocSync", "", "", "PocSync", req); err != nil {
		// 发送失败必须响亮：静默丢失 = 控制器永远看不到这轮指纹（增量同步失效的另一个候选根因）
		conf.LogError(conf.LogOption{LangKey: "scan.SyncPocOnce-02"}, "", len(req.Details), err)
	}
}

// DeleteVulns 控制器下发删除清单（relayData/PocSyncDelete）：删除节点本地对应的 POC 文件
// （控制器侧已删除的漏洞），随后重载内存漏洞库（重建 AllVulnIde/YamlHashes/GoPoc）。
//
// 2026-10-23 扩展：原先只删 yaml（`scan-poc/yaml/<Ide>.yaml`），Go/WASM 副本会永久残留
// （Go 不参与指纹同步，PocSync 也清不掉）。现在三类一起删：
//   - yaml：scan-poc/yaml/<Ide>.yaml
//   - go  ：scan-poc/go/<Ide>.gopoc（新扩展名）+ <Ide>.go（历史密文/明文）
//   - wasm：scan-poc/wasm/<Ide>/（整个目录）
func (fun *ScanFunClient) DeleteVulns(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.PocSyncDelete
	if err := json.Unmarshal(T.ToBytes(tcpData.JsonCommandAndData.Data), &req); err != nil {
		// 2026-09-13：改用专用键并补齐参数（此前误用 scan.AddVuln-03 → 文案误导且末尾打印 %!s(MISSING)）
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.DeleteVuln-01"}, "", err, T.ToStr(tcpData.JsonCommandAndData.Data))
		return
	}

	yamlDeleted, goDeleted, wasmDeleted := 0, 0, 0
	for _, ide := range req.VulnIdes {
		if ide == "" || conf.IsValidString(ide) == false { //防路径穿越：Ide 仅允许字母数字与连字符
			continue
		}
		if err := os.Remove(conf.PocYamlDir() + ide + ".yaml"); err == nil {
			yamlDeleted++
		}

		goDir := conf.PocRootDir() + "/go/"
		if err := os.Remove(goDir + gopoc.StoreFileName(ide)); err == nil {
			goDeleted++
		} else if err := os.Remove(goDir + ide + ".go"); err == nil { // 历史扩展名
			goDeleted++
		}

		if _, statErr := os.Stat(conf.PocRootDir() + "/wasm/" + ide); statErr == nil {
			if err := os.RemoveAll(conf.PocRootDir() + "/wasm/" + ide); err == nil {
				wasmDeleted++
			}
		}
	}

	ScanTask.GetAllVulnYaml() //删除后重载内存漏洞库（重建 AllVulnIde/YamlHashes/GoPoc）
	//POC同步删除完成: yaml %d 个, go %d 个, wasm %d 个（请求 %d 个）
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.DeleteVuln-02"}, "",
		yamlDeleted, goDeleted, wasmDeleted, len(req.VulnIdes))
}
