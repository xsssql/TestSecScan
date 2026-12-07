package confType

// DnsLogHit 一条反连平台命中记录（dnslog / icmp / tcp / udp）
type DnsLogHit struct {
	Kind      string // 命中类型 dnslog / icmp / tcp / udp
	SourceIP  string // 来源 IP
	QName     string // DNSLog 命中的完整域名
	Payload   string // DNSLog 包编码
	Port      int    // TCP/UDP 命中时的监听端口
	CreatedAt string // 命中时间
}

// DnsLogPluginConfig DNSLog扫描Payload配置
type DnsLogPluginConfig struct { //默认保存目录 GetDIr()+"/CtlConfig/dnsLogScan.yaml"
	Platform       string      //选择的平台 DNSLog=内置平台
	PlatformUrl    string      //DNSLog平台URL,*号替换为随机字符
	MergeParams    bool        //多参数合并为一个请求
	Payloads       []string    //实际需要执行的Poc,包中需要将TestSecScan替换为 PlatformUrl的值
	ConnectSuccess bool        //是否成功连接上 TestSecVulnService 反连平台；false=后续扫描不依赖命中记录
	DnsLogUrl      string      //自动申请的 DNSLog 反连地址（如 asedfg*.dns.secscan.cn）
	IcmpUrl        string      //自动申请的 ICMP 反连地址（如 qwerty*.dns.secscan.cn）
	TcpHost        string      //自动申请的 TCP 监听主机
	TcpPort        int         //自动申请的 TCP 监听端口
	UdpHost        string      //自动申请的 UDP 监听主机
	UdpPort        int         //自动申请的 UDP 监听端口
	DnslogHits     int         //DNSLog 命中总数
	IcmpHits       int         //ICMP 命中总数
	TcpHits        int         //TCP 命中总数
	UdpHits        int         //UDP 命中总数
	LastHitTime    string      //最近一次命中时间
	Hits           []DnsLogHit //最近命中记录（保留上限 100 条）
	// ── 内置/已获取的反连根域名（2026-10-08，**跨端镜像**：控制器 config.DnsLogPluginConfig 同名）──
	// 纯根域名（不带 *、不带前缀），**不依赖控制器与平台的连通**（控制器启动写内置默认、
	// 注册成功后被平台返回值覆盖）。离线（ConnectSuccess=false）时用它做 oracle 探测：
	// 发 `<标记>.<DnslogRoot>` → 查 `v<标记>.<DnslogRoot>` 的 A 记录 → 10.10.10.2 = 平台见过该标记。
	// 没有它，纯内网环境下 DnsLogUrl/PlatformUrl 皆空 ⇒ 整段 DNSLog 检测被跳过（scan.dnsLog-02）。
	DnslogRoot string `json:"DnslogRoot"`
	IcmpRoot   string `json:"IcmpRoot"`
}
