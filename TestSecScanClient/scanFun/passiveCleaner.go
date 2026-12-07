package scanFun

// passiveCleaner.go —— 扫描节点侧被动流量超期清理（2026-10-09）
//
// 与 TestSecController/common/PassiveTrafficClean.go 是**一对**：控制器清自己那份，
// 本文件清本端内存/本地目录那份。为什么要本端也定时清（而不是只等控制器广播）：
//
//	控制器广播 `CleanPassiveTraffic` 只能到达**在线**节点。用户在任务删除时节点恰好离线，
//	那条广播就永久丢失，本端缓存再没人管 —— 这正是用户反馈的问题之一。
//	本端按同一份天数（SetPassiveDays 下发）自己扫一遍，才真正兜得住。
//
// 清理单元同样是 TaskIde（一个任务的包要么都有用、要么都是垃圾）。

import (
	"os"
	"path/filepath"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// passiveCleanInterval 扫描间隔。用户配置的粒度是"天"，但动作必须比"天"细：
// 按天整点清理会让刚超期的数据最多多留近一天。半小时一次 = 几次 stat + 少量 map 遍历。
const passiveCleanInterval = 30 * time.Minute

// StartPassiveTrafficCleaner 启动本端定时清理器（进程内只启动一次）。
func StartPassiveTrafficCleaner() {
	go func() {
		ticker := time.NewTicker(passiveCleanInterval)
		defer ticker.Stop()
		for range ticker.C {
			SweepPassiveTrafficOnce(time.Now())
		}
	}()
}

// SweepPassiveTrafficOnce 跑一轮超期清理，返回被清理的 TaskIde（便于单测断言）。
func SweepPassiveTrafficOnce(now time.Time) []string {
	expired := conf.ExpiredPassiveTaskIdes(now)
	for _, taskIde := range expired {
		DropPassiveTrafficByTaskIde(taskIde)
		conf.LogInfo(conf.LogOption{LangKey: "scan.PassiveClean-01"}, "", taskIde, conf.PassiveDays())
	}
	return expired
}

// DropPassiveTrafficByTaskIde 清掉某任务在本端的全部被动流量痕迹：
//   - 内存 `GConf.PassiveTraffic[TaskIde]`（HTTP/WebSocket/SSE 三类抓包）
//   - 本地 `ScanPack/{Http,Websocket,SSE}/<TaskIde>`（该任务的被动流量落盘目录，
//     如批量导入 URL 的 addUrl.Hash —— 任务都没了，这些也没有归属了）
//
// 幂等：不存在视为已清理（重复调用、离线补清都安全）。
func DropPassiveTrafficByTaskIde(taskIde string) {
	if taskIde == "" {
		return
	}

	conf.L.Lock()
	if conf.GConf.PassiveTraffic != nil {
		delete(conf.GConf.PassiveTraffic, taskIde)
	}
	conf.L.Unlock()

	conf.ForgetPassiveTouch(taskIde)

	base := conf.GetDIr()
	for _, kind := range []string{"Http", "Websocket", "SSE"} {
		dir := filepath.Join(base, "ScanPack", kind, taskIde)
		if _, err := os.Stat(dir); err != nil {
			continue //不存在=已清理
		}
		if err := os.RemoveAll(dir); err != nil {
			conf.LogError(conf.LogOption{LangKey: "scan.PassiveClean-02"}, "", taskIde, dir, err)
		}
	}
}
