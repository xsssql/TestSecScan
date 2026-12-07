package scanFun

import (
	"strings"
	"sync"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// 被动流量热路径日志开关（默认关闭）。
//
// 为什么默认关：每收到一个 TCP 帧、每处理一个 HTTP 响应都打日志时，节点日志量会到
// ~200 行/秒（实测 105 秒 20782 行），而节点每写一条日志都会经 ToGuiVueData 推给
// 控制器/GUI —— 既刷屏，又和控制面抢带宽和 CPU，反而拖慢被动代理本身。
// 这些日志（帧收发、响应处理、连接生命周期）只在排查协议/抓包细节时才有用，
// 因此默认关闭；需要时在 ScanConfig 的 yaml 里设置：
//
//	scan.VerboseTrafficLog: "true"
//
// 重启节点后生效（值只读一次并缓存，热路径上不做文件读取）。
var (
	trafficLogVerboseOnce sync.Once
	trafficLogVerboseVal  bool
)

func trafficLogVerbose() bool {
	trafficLogVerboseOnce.Do(func() {
		trafficLogVerboseVal = strings.EqualFold(
			T.ToStr(conf.GetYaml("scan.VerboseTrafficLog", "false")), "true")
	})
	return trafficLogVerboseVal
}

// countPendingTraffic 统计还有多少包没推给控制器（HTTP + WebSocket + SSE）。
// ForTraffic 用它做"无待发包就直接返回"的短路：浏览器全关之后不再每 500ms 白跑一趟并刷一行日志。
func countPendingTraffic() int {
	n := 0
	for _, v := range conf.GConf.PassiveTraffic {
		for _, capData := range v.AllHttpCap {
			if !capData.SendSuss {
				n++
			}
		}
		for _, wsData := range v.AllWebsocketCap {
			if !wsData.SendSuss {
				n++
			}
		}
		for _, sseData := range v.AllSSECap {
			if !sseData.SendSuss {
				n++
			}
		}
	}
	return n
}

// 单次 flush（每 500ms 一次）允许推给控制器的字节上限，默认 2MB/次（约 4MB/s）。
//
// 为什么需要：被动流量镜像与控制指令共用同一条到控制器的 TLS 连接，一次浏览器批量打开
// 页面会瞬间攒出几十 MB 的响应体（实测 105 秒 19.3MB 响应体 + 等量的原始包副本），
// 编码（JSON + base64）和发送会长时间占住 CPU 与连接，反过来拖慢被动代理本身。
// 设上限后超出的包留到下一次 flush 继续发，只是稍晚一点落到控制器，不影响完整性。
// 设为 0 表示不限速。
var (
	mirrorBudgetOnce sync.Once
	mirrorBudgetVal  int
)

func mirrorBytesPerTick() int {
	mirrorBudgetOnce.Do(func() {
		mirrorBudgetVal = T.ToInt(conf.GetYaml("scan.MirrorBytesPerTick", 2*1024*1024))
	})
	return mirrorBudgetVal
}

// estimateHttpFlowBytes / estimateWsFlowBytes / estimateSseFlowBytes 是"限速记账"用的
// 体积估算：只看几个大字段的长度，避免为了拿到精确 JSON 长度而先把包 marshal 一遍
// （marshal 本身就是我们要省的开销）。base64 会把 []byte 撑大约 4/3，这里按原长记，
// 属于偏保守的下限，用于限速足够。
func estimateHttpFlowBytes(f *conf.HttpCapturedFlow) int {
	return len(f.RawRequestModified) + len(f.RawRequestOriginal) + len(f.RequestBody) +
		len(f.RawResponseModified) + len(f.RawResponseOriginal) + len(f.ResponseBody) +
		len(f.RequestHeadersRaw) + len(f.ResponseHeadersRaw)
}

func estimateWsFlowBytes(f *conf.WebSocketTraffic) int {
	return len(f.RawRequestOriginal) + len(f.WebSocketSendMessage) + len(f.WebSocketResponseMessage)
}

func estimateSseFlowBytes(f *conf.SSETraffic) int {
	return len(f.RawRequestOriginal) + len(f.SSEEventData)
}
