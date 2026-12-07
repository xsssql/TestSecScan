package scanFun

import (
	"net"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================================
// 被动流量镜像的「进度保证」回归测试（2026-10-16）
// ============================================================================
// 报障：GUI「新建Web任务 > 扫描URL」表格恒为空白（一条数据包都不显示），
// 而控制器日志里连一条 proxyHttpData 都收不到、节点侧也没有任何发送错误。
//
// 根因（本文件即复现）：单轮字节预算（scan.MirrorBytesPerTick，默认 2MiB）被
// **首个未发包**顶满后，`budgetExhausted` 在本轮内**不再复位**，而该包又是切片头部
// ⇒ 之后每一轮都在同一位置被跳过：不发送、也不置 SendSuss=true。
// 于是 pending 永不为 0（日志每 500ms 刷一行），镜像流量**永久卡死**。
//
// 为什么"首个包超预算"很容易发生：flow 里响应体存了三份
// （ResponseBody + RawResponseOriginal + RawResponseModified），估算 ≈ 3×资源大小
// ⇒ 一个 700KiB 的 JS/CSS 就超过 2MiB 预算。
//
// 期望语义：**每轮至少发出一个包**（大包交给 v2 的大负载流承载），其余包照旧按预算限速。

// stubSendTcpData 把 conf.Call.SendTcpData 换成"只记录不发送"，返回已发出指令的记录切片。
func stubSendTcpData(t *testing.T) (*[]string, func()) {
	t.Helper()
	orig := conf.Call.SendTcpData
	sent := make([]string, 0, 8)
	conf.Call.SendTcpData = func(_ net.Conn, c1, c2, c3, c4 string, data []byte) error {
		sent = append(sent, c2)
		return nil
	}
	return &sent, func() { conf.Call.SendTcpData = orig }
}

// forceMirrorBudget 固定单轮字节预算，让测试不依赖节点 yaml 的真实配置。
func forceMirrorBudget(bytes int) func() {
	mirrorBudgetOnce.Do(func() {}) // 先占住 sync.Once，防止被测代码自己读 yaml 覆盖
	old := mirrorBudgetVal
	mirrorBudgetVal = bytes
	return func() { mirrorBudgetVal = old }
}

func TestForTrafficAlwaysMakesProgressOnOversizedFlow(t *testing.T) {
	savedTraffic := conf.GConf.PassiveTraffic
	defer func() { conf.GConf.PassiveTraffic = savedTraffic }()

	defer forceMirrorBudget(2 * 1024 * 1024)()
	sent, restoreSend := stubSendTcpData(t)
	defer restoreSend()

	// 响应体三份拷贝 ⇒ 估算 ≈ 3 × 800KiB ≈ 2.4MiB > 2MiB 预算
	blob := make([]byte, 800*1024)
	big := &conf.HttpCapturedFlow{
		TaskIde: "t-big", IdeTraffic: "capHttp-big", Domain: "http://10.0.0.1", Method: "GET", URL: "/app.js",
		ResponseBody: blob, RawResponseOriginal: blob, RawResponseModified: blob,
	}
	small := &conf.HttpCapturedFlow{
		TaskIde: "t-big", IdeTraffic: "capHttp-small", Domain: "http://10.0.0.1", Method: "GET", URL: "/index.html",
		ResponseBody: []byte("<html></html>"),
	}

	conf.GConf.PassiveTraffic = map[string]conf.CapMap{
		"t-big": {
			TaskConfig: conf.NewWebScanTaskConfig{TaskIde: "t-big", SourceUUID: "GUI-1", TargetUUID: "scan-1"},
			AllHttpCap: []*conf.HttpCapturedFlow{big, small},
		},
	}

	// 第 1 轮：超预算的头部包必须被发出（进度保证），后面的小包按预算留到下一轮
	ForTraffic()
	if len(*sent) != 1 {
		t.Fatalf("第 1 轮应发出头部的超预算包（进度保证），实际发出 %d 个 —— 镜像被永久卡死", len(*sent))
	}
	if !big.SendSuss {
		t.Fatal("超预算包发出后必须置 SendSuss=true，否则 pending 永不为 0、日志每 500ms 刷屏")
	}
	if small.SendSuss {
		t.Fatal("同一轮内超预算之后的包应留到下一轮（字节预算仍然生效）")
	}

	// 第 2 轮：小包成为头部 ⇒ 正常发出
	ForTraffic()
	if !small.SendSuss {
		t.Fatal("第 2 轮应发出剩余的小包")
	}
	if len(*sent) != 2 {
		t.Fatalf("两轮共应发出 2 个包，实际 %d", len(*sent))
	}

	// 全部发完 ⇒ 无待发（countPendingTraffic 归零，日志不再刷屏）
	if got := countPendingTraffic(); got != 0 {
		t.Fatalf("全部发送后待发包应为 0，实际 %d", got)
	}
}

// 预算内的小包不受进度保证影响：一轮里多个小包一次性发完（限速只在总量超预算时生效）。
func TestForTrafficSendsSmallFlowsWithinBudgetInOneTick(t *testing.T) {
	savedTraffic := conf.GConf.PassiveTraffic
	defer func() { conf.GConf.PassiveTraffic = savedTraffic }()

	defer forceMirrorBudget(2 * 1024 * 1024)()
	sent, restoreSend := stubSendTcpData(t)
	defer restoreSend()

	mk := func(ide string) *conf.HttpCapturedFlow {
		return &conf.HttpCapturedFlow{
			TaskIde: "t-s", IdeTraffic: ide, Domain: "http://10.0.0.1", Method: "GET", URL: "/" + ide,
			ResponseBody: []byte("<html></html>"),
		}
	}
	conf.GConf.PassiveTraffic = map[string]conf.CapMap{
		"t-s": {
			TaskConfig: conf.NewWebScanTaskConfig{TaskIde: "t-s", SourceUUID: "GUI-1", TargetUUID: "scan-1"},
			AllHttpCap: []*conf.HttpCapturedFlow{mk("capHttp-1"), mk("capHttp-2"), mk("capHttp-3")},
		},
	}

	ForTraffic()
	if len(*sent) != 3 {
		t.Fatalf("预算内的 3 个小包应在同一轮发完，实际 %d", len(*sent))
	}
}
