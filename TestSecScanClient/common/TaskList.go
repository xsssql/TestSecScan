package common

import conf "github.com/TestSecScanClient/confType"

// TaskStatusText 将任务状态码转换为文本,翻译使用
// 返回值:0=已停止 1=等待调度 2=正在扫描 3=暂停扫描 4=扫描完成 5=正在排队 6=扫描异常 7=已取消
func TaskStatusText(status int) string {
	switch status {
	case 0:
		return conf.LangStr("scan.TaskStatusText-00", "") //已停止
	case 1:
		return conf.LangStr("scan.TaskStatusText-01", "") //"等待调度"
	case 2:
		return conf.LangStr("scan.TaskStatusText-02", "") //"正在扫描"
	case 3:
		return conf.LangStr("scan.TaskStatusText-03", "") //"暂停扫描"
	case 4:
		return conf.LangStr("scan.TaskStatusText-04", "") //"扫描完成"
	case 5:
		return conf.LangStr("scan.TaskStatusText-05", "") //"正在排队"
	case 6:
		return conf.LangStr("scan.TaskStatusText-06", "") //"扫描异常"
	case 7:
		return conf.LangStr("scan.TaskStatusText-07", "") //"已取消"
	case 8:
		return conf.LangStr("scan.TaskStatusText-Suspended", "") //"已挂起"
	default:
		return conf.LangStr("scan.TaskStatusText-08", "") //"未知状态"
	}
}
