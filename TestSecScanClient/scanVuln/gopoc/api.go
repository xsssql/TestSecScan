package gopoc

// ============================================================
// Go POC 插件暴露 API（注入到 yaegi 解释器的 "scan" 命名空间）
// ============================================================
// API 类型（GoFlow / GoHTTPResponse / GoVulnFinding）定义在 confType/GoPocType.go，
// 供 gopoc 与 scanFun/scanVuln 共用，避免循环依赖。
//
// POC 脚本通过 `import "scan"` 访问（完整符号清单见 scanapi.go）：
//   scan.Flow        — 被动流量数据（当前请求）
//   scan.Config      — 任务配置（timeout/proxy/seed 等键值对）
//   scan.HTTP()      — 发起 HTTP 请求（自动携带 Cookie 会话）
//   scan.Report()    — 上报漏洞
//   scan.Log()       — 输出调试日志（GUI 调试面板展示）
//   scan.RegexExtract / scan.JSONGet / scan.MD5 / scan.Base64Encode ... 40+ 内置函数
