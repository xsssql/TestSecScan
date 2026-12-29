module github.com/TestSecScanClient

go 1.26.0

require (
	github.com/andybalholm/brotli v1.2.3
	github.com/google/uuid v1.6.0
	github.com/klauspost/compress v1.20.4
	github.com/lqqyt2423/go-mitmproxy v1.9.3
	github.com/shirou/gopsutil/v3 v3.24.5
	github.com/tetratelabs/wazero v1.12.0
	github.com/traefik/yaegi v0.16.1
	github.com/xsssql/tools v1.0.25
	golang.org/x/crypto v0.58.0
	golang.org/x/net v0.62.0
	golang.org/x/sys v0.49.0
	golang.org/x/text v0.43.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/chromedp/sysutil v1.1.0 // indirect
	github.com/go-json-experiment/json v0.0.0-20260623181947-01eb4420fa68 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/gobwas/httphead v0.1.0 // indirect
	github.com/gobwas/pool v0.2.1 // indirect
	github.com/gobwas/ws v1.4.0 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/lufia/plan9stats v0.0.0-20260802145828-341c2f0c90b5 // indirect
	github.com/power-devops/perfstat v0.0.0-20260805114148-88456608a4f6 // indirect
	github.com/saintfish/chardet v0.0.0-20230101081208-5e3ef4b5456d // indirect
	github.com/shoenig/go-m1cpu v0.2.2 // indirect
	github.com/sirupsen/logrus v1.10.2 // indirect
	github.com/tklauser/go-sysconf v0.4.0 // indirect
	github.com/tklauser/numcpus v0.12.0 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
)

require (
	github.com/chromedp/cdproto v0.0.0-20260714215040-dc233986426f
	github.com/chromedp/chromedp v0.16.0
	github.com/gorilla/websocket v1.5.3
	github.com/tjfoc/gmsm v1.4.1
	github.com/xsssql/TestSecScan/TestSecTcpSec v0.0.0
)

replace github.com/xsssql/TestSecScan/TestSecTcpSec => ../TestSecTcpSec

// 本地 fork：修复被动流量 MITM 的 TLS 兼容性问题（IP 目标无 SNI / 老旧套件 / 上游握手重试），
// 详见 third_party/go-mitmproxy/PATCH.md
replace github.com/lqqyt2423/go-mitmproxy => ./third_party/go-mitmproxy
