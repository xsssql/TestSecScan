package scanFun

// HostScan_test.go —— 主机扫描目标解析单测（2026-10-25 流式化：段/CIDR 不展开、区间减法）。
// 只测纯函数（IP 段解析 / 区间减法 / 目标集 / Each 迭代），不做 DNS 与真实拨号——
// 域名分支依赖运行环境网络，由真机联调覆盖。

import (
	"net"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// TestParseHostIPRange IP 段表达式识别：完整形式 / 尾段简写 / 非法与歧义输入。
func TestParseHostIPRange(t *testing.T) {
	cases := []struct {
		in           string
		ok, reversed bool
		start, end   uint32
	}{
		{"192.168.1.1-192.168.1.48", true, false, 0xC0A80101, 0xC0A80130},
		{"192.168.1.10-12", true, false, 0xC0A8010A, 0xC0A8010C},         // 尾段简写
		{"10.0.0.5-5", true, false, 0x0A000005, 0x0A000005},              // 单 IP 段（起=止）
		{"192.168.1.48-192.168.1.1", true, true, 0xC0A80130, 0xC0A80101}, // 反向
		// 非段输入（交由 CIDR/IP/域名分支）
		{"192.168.1.1", false, false, 0, 0},
		{"192.168.1.0/24", false, false, 0, 0},
		{"my-host.example.com", false, false, 0, 0},
		{"192.168.1.1-300", false, false, 0, 0}, // 尾段 >255
		{"a-192.168.1.1", false, false, 0, 0},   // 左侧非 IP
		{"192.168.1.1-", false, false, 0, 0},    // 右侧为空
		{"-192.168.1.1", false, false, 0, 0},    // 左侧为空
	}
	for _, c := range cases {
		r, ok, reversed := parseHostIPRange(c.in)
		if ok != c.ok || reversed != c.reversed {
			t.Fatalf("%s：期望 ok=%v reversed=%v，实际 ok=%v reversed=%v", c.in, c.ok, c.reversed, ok, reversed)
		}
		if ok && (r.start != c.start || r.end != c.end) {
			t.Fatalf("%s：期望 [%d,%d]，实际 [%d,%d]", c.in, c.start, c.end, r.start, r.end)
		}
	}
}

// TestSubtractIPRange 区间减法：不相交 / 相交 / 覆盖 / 多洞 / 边界回绕。
func TestSubtractIPRange(t *testing.T) {
	rg := func(a, b uint32) hostIPRange { return hostIPRange{start: a, end: b} }
	// 无洞
	if got := subtractIPRange(rg(1, 10), nil); len(got) != 1 || got[0].start != 1 || got[0].end != 10 {
		t.Fatalf("无洞应原样返回，实际 %v", got)
	}
	// 中间挖洞 → 两段
	got := subtractIPRange(rg(1, 10), []hostIPRange{rg(4, 6)})
	if len(got) != 2 || got[0].start != 1 || got[0].end != 3 || got[1].start != 7 || got[1].end != 10 {
		t.Fatalf("中间挖洞应剩 [1,3]+[7,10]，实际 %v", got)
	}
	// 头部/尾部覆盖
	got = subtractIPRange(rg(1, 10), []hostIPRange{rg(0, 2), rg(9, 20)})
	if len(got) != 1 || got[0].start != 3 || got[0].end != 8 {
		t.Fatalf("头尾覆盖应剩 [3,8]，实际 %v", got)
	}
	// 全覆盖 → 空
	if got := subtractIPRange(rg(1, 10), []hostIPRange{rg(0, 20)}); len(got) != 0 {
		t.Fatalf("全覆盖应剩空，实际 %v", got)
	}
	// 不相交洞
	if got := subtractIPRange(rg(1, 10), []hostIPRange{rg(20, 30)}); len(got) != 1 || got[0].start != 1 || got[0].end != 10 {
		t.Fatalf("不相交洞应原样，实际 %v", got)
	}
	// 多洞乱序输入
	got = subtractIPRange(rg(1, 100), []hostIPRange{rg(50, 60), rg(10, 20), rg(30, 40)})
	if len(got) != 4 || got[0].start != 1 || got[0].end != 9 || got[3].start != 61 || got[3].end != 100 {
		t.Fatalf("三洞乱序应剩 4 段，实际 %v", got)
	}
	// 挖到 0xFFFFFFFF 回绕安全（洞含末址）
	if got := subtractIPRange(rg(0xFFFFFFFE, 0xFFFFFFFF), []hostIPRange{rg(0xFFFFFFFF, 0xFFFFFFFF)}); len(got) != 1 || got[0].start != 0xFFFFFFFE {
		t.Fatalf("末址单点挖除应剩 [0xFFFFFFFE]，实际 %v", got)
	}
}

// TestCidrToIPRange CIDR → 区间（含两端：网络号~广播地址）。
func TestCidrToIPRange(t *testing.T) {
	_, ipnet24, _ := net.ParseCIDR("192.168.1.0/24")
	r := cidrToIPRange(ipnet24)
	if r.start != 0xC0A80100 || r.end != 0xC0A801FF || r.size() != 256 {
		t.Fatalf("/24 区间应为 .0~.255（256 台），实际 [%x,%x]", r.start, r.end)
	}
	_, ipnet32, _ := net.ParseCIDR("10.1.2.3/32")
	r = cidrToIPRange(ipnet32)
	if r.size() != 1 {
		t.Fatalf("/32 应为单点，实际 size=%d", r.size())
	}
	_, ipnet0, _ := net.ParseCIDR("0.0.0.0/0")
	r = cidrToIPRange(ipnet0)
	if r.size() != 1<<32 {
		t.Fatalf("/0 应为 42.9 亿台（无上限流式），实际 size=%d", r.size())
	}
}

// TestResolveHostTargetsStream 目标解析流式语义：段/CIDR 保留区间不展开；排除走区间减法。
func TestResolveHostTargetsStream(t *testing.T) {
	// 完整段：1 个区间，Len=5
	set, notes := resolveHostTargets([]string{"192.168.1.1-192.168.1.5"}, nil)
	if len(set.singles) != 0 || len(set.ranges) != 1 || set.Len() != 5 || len(notes) != 0 {
		t.Fatalf("完整段应为 1 区间 5 台无提示，实际 singles=%d ranges=%d len=%d notes=%v",
			len(set.singles), len(set.ranges), set.Len(), notes)
	}
	if set.ranges[0].start != 0xC0A80101 || set.ranges[0].end != 0xC0A80105 {
		t.Fatalf("区间应为 .1~.5，实际 [%x,%x]", set.ranges[0].start, set.ranges[0].end)
	}

	// 尾段简写：区间等价 192.168.1.10-192.168.1.12
	set, _ = resolveHostTargets([]string{"192.168.1.10-12"}, nil)
	if set.Len() != 3 || set.ranges[0].start != 0xC0A8010A || set.ranges[0].end != 0xC0A8010C {
		t.Fatalf("尾段简写应为 .10~.12 三台，实际 len=%d [%x,%x]", set.Len(), set.ranges[0].start, set.ranges[0].end)
	}

	// 排除 IP 段：区间减法 → 剩 [.1,.2]+[.5,.5] 两子段；单台 .4 落在排除区间内被挡下
	set, notes = resolveHostTargets(
		[]string{"192.168.1.1-192.168.1.5", "192.168.1.4"},
		[]string{"192.168.1.3-192.168.1.4"},
	)
	if len(set.ranges) != 2 || set.ranges[0].start != 0xC0A80101 || set.ranges[0].end != 0xC0A80102 ||
		set.ranges[1].start != 0xC0A80105 || set.ranges[1].end != 0xC0A80105 {
		t.Fatalf("排除减法后应剩 [.1,.2]+[.5,.5]，实际 %v", set.ranges)
	}
	if set.Len() != 3 || len(set.singles) != 0 {
		t.Fatalf("段剩 3 台且单台 .4 被排除区间挡下，实际 len=%d singles=%v", set.Len(), set.singles)
	}
	if len(notes) == 0 {
		t.Fatalf("命中排除应有提示，实际无")
	}

	// 段与单台重叠不去重（流式语义：singles 与段独立产出，重复台由资产表幂等覆盖兜底）
	set, _ = resolveHostTargets([]string{"10.0.0.1-10.0.0.3", "10.0.0.2", "10.0.0.4"}, nil)
	if set.Len() != 5 || len(set.singles) != 2 || len(set.ranges) != 1 {
		t.Fatalf("段 3 台 + 2 单台 = 5 台（.2 与段重叠不去重），实际 len=%d singles=%d ranges=%d",
			set.Len(), len(set.singles), len(set.ranges))
	}

	// 排除 CIDR 与单 IP 排除同样生效（区间归一）
	set, notes = resolveHostTargets(
		[]string{"10.0.0.0-10.0.0.255", "10.0.1.7"},
		[]string{"10.0.0.128/25", "10.0.1.7"},
	)
	if set.Len() != 128 {
		t.Fatalf("段减 /25 后应剩 128 台，实际 %d", set.Len())
	}
	if len(set.singles) != 0 || len(notes) == 0 {
		t.Fatalf("单台 10.0.1.7 应被单 IP 排除挡下并提示，实际 singles=%v notes=%v", set.singles, notes)
	}

	// 反向段：空 + 提示
	set, notes = resolveHostTargets([]string{"192.168.1.5-192.168.1.1"}, nil)
	if set.Len() != 0 || len(notes) != 1 {
		t.Fatalf("反向段应 0 台 1 提示，实际 len=%d %d 提示", set.Len(), len(notes))
	}
}

// TestResolveHostTargetsUnlimited 巨段不截断（无上限流式）：/8 网段 1677 万台完整保留。
func TestResolveHostTargetsUnlimited(t *testing.T) {
	set, _ := resolveHostTargets([]string{"10.0.0.0-10.255.255.255"}, nil)
	if set.Len() != 1<<24 {
		t.Fatalf("/8 段应完整保留 16777216 台（无截断），实际 %d", set.Len())
	}
	// CIDR 大网段同样不截断
	set, _ = resolveHostTargets([]string{"10.0.0.0/8"}, nil)
	if set.Len() != 1<<24 {
		t.Fatalf("/8 CIDR 应完整保留 16777216 台（无截断），实际 %d", set.Len())
	}
}

// TestHostTargetSetEach Each 迭代：单台在前、段内升序、回调 false 即终止、边界 IP 不回绕。
func TestHostTargetSetEach(t *testing.T) {
	set, _ := resolveHostTargets([]string{"192.168.1.250-192.168.1.252", "10.0.0.1"}, nil)
	var got []string
	set.Each(func(tg hostTarget) bool {
		got = append(got, tg.Host)
		return true
	})
	want := []string{"10.0.0.1", "192.168.1.250", "192.168.1.251", "192.168.1.252"}
	if len(got) != len(want) {
		t.Fatalf("Each 应产出 %v，实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Each 顺序应为 %v，实际 %v", want, got)
		}
	}
	// 提前终止
	n := 0
	set.Each(func(tg hostTarget) bool {
		n++
		return n < 2
	})
	if n != 2 {
		t.Fatalf("回调 false 后应立即停止，实际产出 %d 台", n)
	}
	// 末址边界：段止于 255.255.255.255 不回绕产出 0.0.0.0
	set2, _ := resolveHostTargets([]string{"255.255.255.254-255.255.255.255"}, nil)
	cnt := 0
	set2.Each(func(tg hostTarget) bool {
		cnt++
		if tg.Host == "0.0.0.0" {
			t.Fatalf("末址段迭代不得回绕产出 0.0.0.0")
		}
		return true
	})
	if cnt != 2 {
		t.Fatalf("末址段应产出 2 台，实际 %d", cnt)
	}
}

// TestHostWeakDicts 自定义字典优先与组合上限放宽。
func TestHostWeakDicts(t *testing.T) {
	// 空 conf → 内置 + 默认上限
	u, p, maxTries := hostWeakDicts(nil)
	if len(u) != len(hostWeakUsernames) || len(p) != len(hostWeakPasswords) || maxTries != hostScanWeakTries {
		t.Fatalf("空配置应回落内置字典与默认上限")
	}
	// 自定义密码字典 → passes 替换 + 上限放宽；users 仍内置
	hsConf := &conf.HostScanConf{WeakPassDict: []string{"P@ss1", "P@ss2"}}
	_, p, maxTries = hostWeakDicts(hsConf)
	if len(p) != 2 || p[0] != "P@ss1" || maxTries != hostScanWeakTriesCustom {
		t.Fatalf("自定义密码字典应生效并放宽上限，实际 %v max=%d", p, maxTries)
	}
}

// TestExpandPortExprListSeparators 端口表达式分隔符与区间（2026-10-28 排除端口）。
func TestExpandPortExprListSeparators(t *testing.T) {
	got := expandPortExprList("80,81,88-91")
	want := []int{80, 81, 88, 89, 90, 91}
	if len(got) != len(want) {
		t.Fatalf("逗号+区间应展开 %v，实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("逗号+区间应展开 %v，实际 %v", want, got)
		}
	}
	// 多行/分号/空白（GUI 排除端口 textarea 的多行输入）
	got = expandPortExprList("80\n81;88-89\t1000 1001")
	want = []int{80, 81, 88, 89, 1000, 1001}
	if len(got) != len(want) {
		t.Fatalf("多行分隔应展开 %v，实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("多行分隔应展开 %v，实际 %v", want, got)
		}
	}
	// 非法/越界项忽略，不 panic
	if got = expandPortExprList("0,65536,abc,80-x"); len(got) != 0 {
		t.Fatalf("非法项应全部忽略，实际 %v", got)
	}
}

// TestSubtractPortList 排除端口：命中剔除、未命中保留、空排除原样返回。
func TestSubtractPortList(t *testing.T) {
	ports := []int{20, 21, 22, 80, 443}
	got := subtractPortList(ports, []int{21, 443, 9999})
	want := []int{20, 22, 80}
	if len(got) != len(want) {
		t.Fatalf("排除后应剩 %v，实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("排除后应剩 %v，实际 %v", want, got)
		}
	}
	if got = subtractPortList(ports, nil); len(got) != len(ports) {
		t.Fatalf("空排除清单应原样返回，实际 %v", got)
	}
	if got = subtractPortList(ports, []int{20, 21, 22, 80, 443}); len(got) != 0 {
		t.Fatalf("全部排除应返回空，实际 %v", got)
	}
}

// TestHostScanPacketOptsDefaults 探测参数默认值与越界钳制（2026-10-28）。
func TestHostScanPacketOptsDefaults(t *testing.T) {
	defer releaseHostScanRate("test-opts-default")
	opts := newHostScanPacketOpts(nil, "test-opts-default")
	if opts.retries != hostScanDefaultMaxRetries || opts.nodePPS != hostScanDefaultNodeMaxPPS ||
		opts.taskPPS != 0 || opts.timeout != hostScanDefaultProbeTimeout {
		t.Fatalf("空配置应回落默认值（重试 %d / 节点 %d / 任务 %d / 超时 %v），实际 %+v",
			hostScanDefaultMaxRetries, hostScanDefaultNodeMaxPPS, 0, hostScanDefaultProbeTimeout, opts)
	}

	defer releaseHostScanRate("test-opts-clamp")
	hs := &conf.HostScanConf{MaxRetries: 99, NodeMaxPPS: 9999999, TaskMaxPPS: -1, ProbeTimeout: 600}
	opts = newHostScanPacketOpts(hs, "test-opts-clamp")
	if opts.retries != 10 || opts.nodePPS != 1000000 || opts.taskPPS != 0 || opts.timeout.Seconds() != 600 {
		t.Fatalf("越界值应按上限钳制（重试 10 / 节点 1000000 / 任务 0 / 超时 600s），实际 %+v", opts)
	}
}

// TestHostScanRateBucketStop 令牌桶：突发可取、限速生效、停止信号立即返回。
func TestHostScanRateBucketStop(t *testing.T) {
	b := newHostScanRateBucket(1000) // burst=20
	start := time.Now()
	for i := 0; i < 5; i++ {
		if !b.wait(nil) {
			t.Fatalf("第 %d 个令牌应立即可取", i)
		}
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("突发令牌不应被限速拖慢，实际耗时 %v", elapsed)
	}

	slow := newHostScanRateBucket(1) // burst=1
	if !slow.wait(nil) {
		t.Fatal("首个令牌应立即可取")
	}
	if slow.wait(func() bool { return true }) {
		t.Fatal("停止信号为真时 wait 应立即返回 false")
	}
}
