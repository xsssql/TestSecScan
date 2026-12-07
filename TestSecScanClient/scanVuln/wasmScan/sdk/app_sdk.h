// app_sdk.h —— 应用插件开发 SDK（C 语言版）
//
// 应用插件通过「应用_」前缀的导出函数钩住扫描节点业务点：
//   应用_OnTcpDataReceived / 应用_OnTcpDataSend / 应用_OnTaskStart
//   应用_OnTaskFilterVulns / 应用_OnTaskFilterFlows
//   应用_OnMitmHttpRequest / 应用_OnMitmHttpResponse / 应用_OnMitmWsMessage / 应用_OnMitmSseEvent
//
// 宿主只调用**实际导出**的钩子函数；未导出的钩子不会被调用，零开销。
// 数据通道：宿主把请求 JSON 写 stdin → 调用导出函数 → 插件把结果写到 stdout：
//   [LOG]  <消息>        调试日志
//   [RESP] <JSON>       结果（handled/error + 钩子自定义字段）
//
// 构建（WASI，clang）示例：
//   clang --target=wasm32-wasi --sysroot=<wasi-sysroot> -O2 -o scan.wasm main.c
#ifndef APP_SDK_H
#define APP_SDK_H

#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include <unistd.h>

#ifdef __cplusplus
extern "C" {
#endif

// ============================================================
// 宿主主机函数（env 命名空间，由扫描节点实现）
// ============================================================

// 输出调试日志
__attribute__((import_module("env"), import_name("app_log")))
void app_host_log(const char *msg, size_t len);

// 发送 TCP 数据（对应 conf.Call.SendTcpData）
__attribute__((import_module("env"), import_name("app_send_tcp")))
void app_host_send_tcp(const char *c1, size_t c1l, const char *c2, size_t c2l,
                       const char *c3, size_t c3l, const char *c4, size_t c4l,
                       const char *data, size_t dl);

// 发送 TCP JSON 数据（对应 conf.Call.SendTcpDataJson，dataJSON 为任意 JSON 值）
__attribute__((import_module("env"), import_name("app_send_tcp_json")))
void app_host_send_tcp_json(const char *c1, size_t c1l, const char *c2, size_t c2l,
                            const char *c3, size_t c3l, const char *c4, size_t c4l,
                            const char *commandA, size_t al, const char *dataJSON, size_t dl);

// 把一条 TCP 数据（TcpDataRequest JSON）重新注入宿主收包流程（深度限制防循环）
__attribute__((import_module("env"), import_name("app_tcp_received_data")))
void app_host_tcp_received_data(const char *json, size_t len);

// 调用宿主内置工具函数（funcID 见文档，argsJSON 为 JSON 数组，结果写 out，返回长度）
__attribute__((import_module("env"), import_name("app_call")))
uint32_t app_host_call(uint32_t funcID, const char *argsJSON, size_t al,
                       uint8_t *out, size_t outCap);

// 语言包文本（键空间 <语言>.<插件UUID>.<key>）
__attribute__((import_module("env"), import_name("app_t")))
uint32_t app_host_t(const char *key, size_t kl, uint8_t *out, size_t outCap);

// 读取插件配置
__attribute__((import_module("env"), import_name("app_config")))
uint32_t app_host_config(const char *key, size_t kl, uint8_t *out, size_t outCap);

// 当前扫描节点信息（JSON）
__attribute__((import_module("env"), import_name("app_node_info")))
uint32_t app_host_node_info(uint8_t *out, size_t outCap);

// 设置本插件单次钩子执行超时（毫秒，不调用默认 30s）
__attribute__((import_module("env"), import_name("app_set_timeout")))
void app_host_set_timeout(uint32_t ms);

// ============================================================
// 便捷辅助
// ============================================================

// app_load_request 读取 stdin 中的请求 JSON（每个钩子执行时调用一次）
static inline size_t app_load_request(char *buf, size_t cap) {
    if (cap == 0) return 0;
    size_t n = 0;
    while (n < cap) {
        ssize_t r = read(0, buf + n, cap - n);
        if (r <= 0) break;
        n += (size_t)r;
    }
    if (n < cap) buf[n] = 0;
    return n;
}

// app_write_log 输出 [LOG] 行
static inline void app_write_log(const char *msg, size_t len) {
    const char head[] = "[LOG] ";
    write(1, head, sizeof(head) - 1);
    write(1, msg, len);
    write(1, "\n", 1);
}

// app_write_resp 输出 [RESP] 行（结果 JSON）
static inline void app_write_resp(const char *json, size_t len) {
    const char head[] = "[RESP] ";
    write(1, head, sizeof(head) - 1);
    write(1, json, len);
    write(1, "\n", 1);
}

// app_write_init 输出 [INIT] 能力声明行（与控制器 wasmPlugin 机制一致）。
// capabilities_line：逗号分隔的能力点（如 "应用_OnTcpDataReceived"；无能力传 ""）。
// 在任意钩子函数开头调用一次即可，宿主每次执行后解析刷新。
static inline void app_write_init(const char *capabilities_line) {
    char caps[512];
    strncpy(caps, capabilities_line, sizeof(caps) - 1);
    caps[sizeof(caps) - 1] = '\0';
    const char head[] = "[INIT] {\"capabilities\":[";
    write(1, head, sizeof(head) - 1);
    int first = 1;
    for (char *q = strtok(caps, ","); q; q = strtok(NULL, ",")) {
        const char *sep = first ? "" : ",";
        write(1, sep, strlen(sep));
        write(1, "\"", 1);
        write(1, q, strlen(q));
        write(1, "\"", 1);
        first = 0;
    }
    write(1, "]}\n", 3);
}

// app_log 输出调试日志（走宿主收集）
static inline void app_log(const char *msg) {
    app_host_log(msg, strlen(msg));
}

// app_send_tcp 发送 TCP 数据
static inline void app_send_tcp(const char *c1, const char *c2, const char *c3,
                                const char *c4, const char *data) {
    app_host_send_tcp(c1, strlen(c1), c2, strlen(c2), c3, strlen(c3),
                      c4, strlen(c4), data, strlen(data));
}

// app_send_tcp_json 发送 TCP JSON 数据
static inline void app_send_tcp_json(const char *c1, const char *c2, const char *c3,
                                     const char *c4, const char *commandA, const char *dataJSON) {
    app_host_send_tcp_json(c1, strlen(c1), c2, strlen(c2), c3, strlen(c3),
                           c4, strlen(c4), commandA, strlen(commandA), dataJSON, strlen(dataJSON));
}

// app_config 读取插件配置
static inline void app_config(const char *key, char *out, size_t cap) {
    uint32_t n = app_host_config(key, strlen(key), (uint8_t *)out, cap);
    if (n < cap) out[n] = 0;
}

// app_set_timeout 设置单次执行超时（毫秒）
static inline void app_set_timeout(uint32_t ms) {
    app_host_set_timeout(ms);
}

#ifdef __cplusplus
}
#endif

#endif // APP_SDK_H
