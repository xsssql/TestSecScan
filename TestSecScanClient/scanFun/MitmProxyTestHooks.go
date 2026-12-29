package scanFun

// MitmProxyTestHooks.go —— 测试可替换的 MITM 观测钩子（2026-12-14）
//
// 为什么单独抽成变量：`scanFun` 内部创建 go-mitmproxy 时把 OnClientHello /
// OnClientTLSHandshakeOK 接到业务日志上，而测试默认日志级别看不到。
// 诊断类测试（例如"首开 502、刷新就好"）需要在断言里直接看到
// "客户端到底给了什么 ALPN、最终协商成了什么"，故留两个可替换的空钩子。
//
// 生产路径下两者均为 nil（不改变任何行为）。

// mitmTestOnClientHello 测试可替换：内部代理收到客户端 ClientHello 时回调（host, protos）
var mitmTestOnClientHello func(host string, protos []string)

// mitmTestOnClientTLSOK 测试可替换：内部代理与客户端 TLS 握手成功时回调（host, proto）
var mitmTestOnClientTLSOK func(host, proto string)
