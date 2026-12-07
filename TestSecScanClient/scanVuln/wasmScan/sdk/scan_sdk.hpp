/*
 * scan_sdk.hpp —— WASM POC 插件开发 SDK（C++ 版本）
 *
 * 用法：#include "scan_sdk.hpp"；命名空间 scan：：提供 HTTP/日志/上报/内置函数封装。
 * 内置函数由扫描节点主程序实现，插件编译体积更小、行为一致。
 * 安全提示：插件无法访问宿主文件系统/进程/任意网络，HTTP 统一走 scan::HTTP。
 */
#pragma once

#include <string>
#include <cstring>
#include <cstdlib>
#include "scan_sdk.h"

namespace scan {

// 设置本插件执行超时（毫秒）；不调用则默认 30s
inline void SetTimeout(int ms) { scan_timeout_ms(ms); }

// HTTP 响应结构（scan::HTTP 返回，JSON 解析后填充）
struct HTTPResponse {
    int statusCode = 0;
    std::string body;
    std::string headers; // 原始 JSON（简化：需要可自行解析）
    std::string url;
    std::string error;
    int timeMs = 0;
};

// 发起一次 HTTP 请求（自动 Cookie 会话），返回响应 JSON 字符串
inline std::string HTTP(const std::string& method, const std::string& url, const std::string& body) {
    char out[65536];
    int n = scan_http_req(method.c_str(), url.c_str(), body.c_str(), out, sizeof(out));
    return std::string(out, n);
}

// GET 请求
inline std::string HTTPGet(const std::string& url) { return HTTP("GET", url, ""); }

// POST 请求
inline std::string HTTPPost(const std::string& url, const std::string& body) { return HTTP("POST", url, body); }

// 输出调试日志
inline void Log(const std::string& msg) { scan_log_msg(msg.c_str()); }

// 上报漏洞发现（finding 为 VulnFinding JSON）
inline void Report(const std::string& finding) { scan_report_finding(finding.c_str()); }

// 调用内置函数（argsJSON 为参数 JSON 数组），返回结果 JSON 字符串
inline std::string Builtin(int id, const std::string& argsJSON) {
    char out[65536];
    int n = scan_builtin(id, argsJSON.c_str(), out, sizeof(out));
    return std::string(out, n);
}

// JSON 字符串字面量转义（构造参数数组用）
inline std::string JsonEscape(const std::string& s) {
    std::string r = "\"";
    for (char c : s) {
        if (c == '"' || c == '\\') r += '\\';
        r += c;
    }
    r += '"';
    return r;
}

// 单字符串参数内置函数，如 Base64Encode("hello")
inline std::string Builtin1(int id, const std::string& s) {
    return Builtin(id, "[" + JsonEscape(s) + "]");
}

// —— 常用内置函数（ID 与 Go/Rust/C SDK 一致） ——
inline std::string Base64Encode(const std::string& s) { return Builtin1(10, s); }
inline std::string Base64Decode(const std::string& s) { return Builtin1(11, s); }
inline std::string HexEncode(const std::string& s) { return Builtin1(12, s); }
inline std::string HexDecode(const std::string& s) { return Builtin1(13, s); }
inline std::string URLEncode(const std::string& s) { return Builtin1(14, s); }
inline std::string URLDecode(const std::string& s) { return Builtin1(15, s); }
inline std::string HTMLEncode(const std::string& s) { return Builtin1(16, s); }
inline std::string HTMLDecode(const std::string& s) { return Builtin1(17, s); }
inline std::string MD5(const std::string& s) { return Builtin1(20, s); }
inline std::string SHA1(const std::string& s) { return Builtin1(21, s); }
inline std::string SHA256(const std::string& s) { return Builtin1(23, s); }
inline std::string SHA512(const std::string& s) { return Builtin1(25, s); }
inline std::string CRC32(const std::string& s) { return Builtin1(26, s); }
inline std::string CRC64(const std::string& s) { return Builtin1(27, s); }
inline std::string LeftOf(const std::string& s, const std::string& sep) {
    return Builtin(40, "[" + JsonEscape(s) + "," + JsonEscape(sep) + "]");
}
inline std::string RightOf(const std::string& s, const std::string& sep) {
    return Builtin(41, "[" + JsonEscape(s) + "," + JsonEscape(sep) + "]");
}
inline std::string MiddleOf(const std::string& s, const std::string& l, const std::string& r) {
    return Builtin(42, "[" + JsonEscape(s) + "," + JsonEscape(l) + "," + JsonEscape(r) + "]");
}
inline std::string RandStr(int mode, int length) {
    return Builtin(30, "[" + std::to_string(mode) + "," + std::to_string(length) + "]");
}
inline std::string JSONGet(const std::string& data, const std::string& path) {
    return Builtin(50, "[" + JsonEscape(data) + "," + JsonEscape(path) + "]");
}

} // namespace scan
