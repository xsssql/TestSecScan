package common

import conf "github.com/TestSecScanClient/confType"

// CopyHttpCapPack 拷贝必要的数据包
//
//	TaskIde 任务唯一标识符
//
//	IdeTraffic 每个数据包唯一标识符数组
//
// 返回值: 保留原始返回包 false=不保留
func CopyHttpCapPack(TaskIde string, IdeTraffic []string, RetainOriginalReqData bool) []conf.HttpCapturedFlow {
	allHttpCap := make(map[string]conf.HttpCapturedFlow)
	//拷贝全局Http map
	httpCap := make([]conf.HttpCapturedFlow, 0)
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}

	taskCapPack := conf.GConf.PassiveTraffic[TaskIde] //获取这个任务的所有数据包
	for _, capHttp := range taskCapPack.AllHttpCap {
		allHttpCap[capHttp.IdeTraffic] = *capHttp
	}

	conf.L.Unlock()
	for _, OneIdeTraffic := range IdeTraffic {
		AddPack := allHttpCap[OneIdeTraffic]
		if RetainOriginalReqData == false { //重新请求保留原始数据没有什么意义
			AddPack.ResponseBody = []byte("")
			AddPack.RawRequestModified = []byte("")
			AddPack.RawResponseModified = []byte("")
			AddPack.RawRequestOriginal = []byte("")
			AddPack.RawResponseOriginal = []byte("")
		}

		httpCap = append(httpCap, AddPack)
	}
	//清空map，节省内存
	allHttpCap = make(map[string]conf.HttpCapturedFlow)

	return httpCap
}
