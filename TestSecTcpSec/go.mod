module github.com/TestSecTcpSec

go 1.26.0

require (
	github.com/tjfoc/gmsm v1.4.1
	golang.org/x/sys v0.49.0
)

require (
	github.com/andybalholm/brotli v1.2.0 // indirect
	github.com/klauspost/compress v1.18.4 // indirect
	github.com/saintfish/chardet v0.0.0-20230101081208-5e3ef4b5456d // indirect
	github.com/xsssql/tools v1.0.25 // indirect
	golang.org/x/crypto v0.58.0 // indirect
)

// HTML 解析（链接抽取）：scanfilter 的任务级过滤用它做真正的标签/属性解析
require golang.org/x/net v0.62.0

require (
	// 任务级「页面编码」（taskcharset 子包）：GBK/Big5/Shift_JIS 等编解码 + HTML meta 探测
	golang.org/x/text v0.43.0
	gopkg.in/yaml.v3 v3.0.1
)
