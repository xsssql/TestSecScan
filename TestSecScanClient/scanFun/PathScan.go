package scanFun

import (
	"encoding/json"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
	"net"
)

// DelPathScanTemplate 删除目录扫描字典模版
func DelPathScanTemplate(conn net.Conn, tcpData conf.TcpDataType) {
	var delPathScanTemplate conf.DelPathScanTemplate
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &delPathScanTemplate)
	if err != nil {
		//批量删除目录扫描模版失败,Json数据错误:%v
		conf.LogError(conf.LogOption{LangKey: "scan.DelPathScanTemplate-01", TargetUUID: ""}, "", err)
		return
	}

	err = DeletePathScanTemplate(delPathScanTemplate)
	if err != nil {
		//批量删除目录扫描模版失败:%v
		conf.LogError(conf.LogOption{LangKey: "scan.DelPathScanTemplate-02", TargetUUID: ""}, "", err)
	}

	//批量删除目录扫描模版成功:%s
	conf.LogError(conf.LogOption{LangKey: "scan.DelPathScanTemplate-03", TargetUUID: ""}, "", len(delPathScanTemplate.PathTplIdes))

}

// PathScanAllTpl 一个完整的路径扫描模版
func PathScanAllTpl(conn net.Conn, tcpData conf.TcpDataType) {
	var savePathScanTpl conf.PathScanTemplate
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &savePathScanTpl)
	if err != nil {
		//批量删除目录扫描模版失败,Json数据错误:%v
		conf.LogError(conf.LogOption{LangKey: "scan.PathScanAllTpl-01", TargetUUID: ""}, "", err)
		return
	}

	dir := conf.PocRootDir() + "/pathScanTemplate"
	_ = T.CreateDir(dir)

	filePath := dir + "/" + tcpData.JsonCommandAndData.CommandA + ".json"
	err = T.WriteToFile(filePath, T.ToBytes(savePathScanTpl), 0)
	if err != nil {
		//保存扫描字典模版%s失败:%v
		conf.LogError(conf.LogOption{LangKey: "scan.PathScanAllTpl-02", TargetUUID: ""}, "", tcpData.JsonCommandAndData.CommandA+".json", err)
	}

	//收到控制器发送扫描字典模版，保存扫描字典模版成功%s
	conf.LogInfo(conf.LogOption{LangKey: "scan.PathScanAllTpl-03", TargetUUID: ""}, "", tcpData.JsonCommandAndData.CommandA+".json")
}

// DeletePathScanTemplate 批量删除路径扫描模版
func DeletePathScanTemplate(delTplIdes conf.DelPathScanTemplate) error {
	var err error
	DelDir := conf.PocRootDir() + "/pathScanTemplate"
	if T.IsFileDirExists(DelDir) == false {
		err = T.CreateDir(DelDir)
		if err != nil {
			return err
		}
	}

	for _, v := range delTplIdes.PathTplIdes {
		if common.IsAlphaNumeric(v) == false { //防止路径穿越
			v = ""
		}

		if v != "" {
			filePath := DelDir + "/" + v + ".json"
			if T.IsFileDirExists(filePath) == true {
				err = T.DeleteFileOrDir(filePath) //删除文件
			}
		}

	}

	return err
}

// DelPathScanDir 删除默认模版目录 保存路径为 /scan-poc/pathScanTemplate
func DelPathScanDir() {
	dir := conf.PocRootDir() + "/pathScanTemplate"
	if T.IsFileDirExists(dir) == true {
		//控制器请求删除默认模版目录失败%v
		err := T.DeleteFileOrDir(dir)
		if err != nil {
			conf.LogInfo(conf.LogOption{LangKey: "scan.DelPathScanDir-01", TargetUUID: ""}, "", err)
		}

		//控制器请求删除默认模版目录成功
		conf.LogInfo(conf.LogOption{LangKey: "scan.DelPathScanDir-02", TargetUUID: ""}, "")
	}

}
