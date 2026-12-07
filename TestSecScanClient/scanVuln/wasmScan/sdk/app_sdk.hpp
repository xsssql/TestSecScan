// app_sdk.hpp —— 应用插件开发 SDK（C++ 语言版）
//
// 用法与 app_sdk.h 一致；本文件把 C API 包一层 namespace app，便于 C++ 调用。
// 构建（WASI，clang++）示例：
//   clang++ --target=wasm32-wasi --sysroot=<wasi-sysroot> -O2 -o scan.wasm main.cpp
#ifndef APP_SDK_HPP
#define APP_SDK_HPP

#include "app_sdk.h"
#include <string>

namespace app {

// 输出调试日志（宿主收集）
inline void log(const std::string &msg) {
    app_host_log(msg.data(), msg.size());
}

// 发送 TCP 数据（对应 conf.Call.SendTcpData）
inline void send_tcp(const std::string &c1, const std::string &c2,
                     const std::string &c3, const std::string &c4,
                     const std::string &data) {
    app_host_send_tcp(c1.data(), c1.size(), c2.data(), c2.size(),
                      c3.data(), c3.size(), c4.data(), c4.size(),
                      data.data(), data.size());
}

// 发送 TCP JSON 数据（对应 conf.Call.SendTcpDataJson）
inline void send_tcp_json(const std::string &c1, const std::string &c2,
                          const std::string &c3, const std::string &c4,
                          const std::string &commandA, const std::string &dataJSON) {
    app_host_send_tcp_json(c1.data(), c1.size(), c2.data(), c2.size(),
                           c3.data(), c3.size(), c4.data(), c4.size(),
                           commandA.data(), commandA.size(), dataJSON.data(), dataJSON.size());
}

// 重注入一条 TCP 数据（TcpDataRequest JSON）
inline void reinject_tcp_data(const std::string &json) {
    app_host_tcp_received_data(json.data(), json.size());
}

// 调用宿主内置工具函数，返回结果 JSON 字符串
inline std::string call_builtin(uint32_t funcID, const std::string &argsJSON) {
    char out[65536];
    uint32_t n = app_host_call(funcID, argsJSON.data(), argsJSON.size(),
                               (uint8_t *)out, sizeof(out));
    return std::string(out, n);
}

// 读取插件配置
inline std::string config_get(const std::string &key) {
    char out[4096];
    uint32_t n = app_host_config(key.data(), key.size(), (uint8_t *)out, sizeof(out));
    return std::string(out, n);
}

// 读取语言包文本
inline std::string t(const std::string &key) {
    char out[4096];
    uint32_t n = app_host_t(key.data(), key.size(), (uint8_t *)out, sizeof(out));
    return std::string(out, n);
}

// 设置单次执行超时（毫秒）
inline void set_timeout(uint32_t ms) {
    app_host_set_timeout(ms);
}

// 输出 [RESP] 结果行
inline void write_resp(const std::string &json) {
    app_write_resp(json.data(), json.size());
}

// 输出 [INIT] 能力声明行（与控制器 wasmPlugin 机制一致）。
// capabilities 逗号分隔（如 "应用_OnTcpDataReceived"；无能力传 ""）。
inline void write_init(const std::string &capabilities) {
    std::string line = "[INIT] {\"capabilities\":[";
    std::size_t start = 0;
    bool first = true;
    while (start <= capabilities.size()) {
        std::size_t pos = capabilities.find(',', start);
        std::string cap = capabilities.substr(start, pos == std::string::npos ? std::string::npos : pos - start);
        if (!cap.empty()) {
            if (!first) line += ",";
            line += "\"" + cap + "\"";
            first = false;
        }
        if (pos == std::string::npos) break;
        start = pos + 1;
    }
    line += "]}\n";
    write(1, line.data(), line.size());
}

// 输出 [LOG] 日志行（stdout 兜底；推荐用 app::log 走宿主收集）
inline void write_log(const std::string &msg) {
    app_write_log(msg.data(), msg.size());
}

} // namespace app

#endif // APP_SDK_HPP
