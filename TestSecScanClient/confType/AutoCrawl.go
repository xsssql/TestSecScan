package confType

// AutoCrawl.go —— 自动化爬虫协议结构体（2026-09-20，与控制器 config/AutoCrawl.go 镜像）
//
// 字段名与 json tag 必须与控制器逐字一致（TCP 两侧靠 json tag 对齐）。
// 说明见 TestSecScanClient/scanFun/AutoCrawl.go 顶部注释。

// AutoCrawlReport 扫描节点 → 控制器的自动化爬虫结果
type AutoCrawlReport struct {
	TaskIde string             `json:"TaskIde"` //任务唯一Id标识符
	Flows   []HttpCapturedFlow `json:"Flows"`   //爬取到的数据包（GET，携带起点勾选数据包自带的协议头/Cookie）
	Visited int                `json:"Visited"` //实际抓取成功的页面数
	Failed  bool               `json:"Failed"`  //爬取过程整体失败（代理不可用/起点全部不可达等）
	Reason  string             `json:"Reason"`  //失败原因
	// 分批回传（2026-10-24 取消总量上限后引入，3.797）：爬取结果按体积分多帧上报，
	// 控制器累计到 Final=true 才落库并回执一次；每帧仍受 60MB AntiDoS 约束。
	Final      bool `json:"Final"`      //是否最后一批（单帧旧语义恒 true）
	BatchIndex int  `json:"BatchIndex"` //当前批次下标（0 起，仅日志可读）
	BatchTotal int  `json:"BatchTotal"` //总批次数（流式上报未知填 0，仅日志可读）
	// HostCrawlOrigins 本次爬虫使用的「主机扫描发现端口」起点（origin 形态，2026-10-29）。
	// 控制器据此单独放行这些来源的爬虫结果（同源精确匹配）；普通勾选 URL 的爬虫结果仍按
	// 原规则要求与勾选域名完全同源。与控制器 config.AutoCrawlReport 镜像。
	HostCrawlOrigins []string `json:"HostCrawlOrigins,omitempty"`
}

// AutoCrawlAck 控制器 → 扫描节点 的爬虫结果回执
type AutoCrawlAck struct {
	TaskIde                   string   `json:"TaskIde"`
	HttpSelectedScanUrlRowIde []string `json:"HttpSelectedScanUrlRowIde"` //控制器落库后的完整选中HTTP数据包标识（含爬取到的）
	Accepted                  int      `json:"Accepted"`                  //控制器实际接收并落盘的条数
	Done                      bool     `json:"Done"`                      //是否已把任务标记为"完成首轮爬取"
}
