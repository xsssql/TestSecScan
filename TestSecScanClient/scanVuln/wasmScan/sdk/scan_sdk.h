/*
 * scan_sdk.h —— WASM POC 插件开发 SDK（C 版本）
 *
 * 用户插件 #include "scan_sdk.h" 后即可调用主机函数与内置工具函数。
 * 内置函数（编码/解码/哈希/字符串/转换等）由扫描节点主程序实现，
 * 插件只传参数（JSON 数组），因此编译体积更小、行为一致。
 *
 * 安全提示：插件只能调用本头文件暴露的函数，无法访问宿主文件系统/进程/任意网络；
 * HTTP 统一走 scan_http（经扫描代理、限时、响应大小限制）。
 */
#ifndef SCAN_SDK_H
#define SCAN_SDK_H

#include <string.h>

#ifdef __cplusplus
extern "C" {
#endif

/* ============================================================
 * 底层主机函数（env 命名空间）
 * 所有字符串参数均为 指针(i32) + 长度(i32)
 * ============================================================ */
__attribute__((import_module("env"), import_name("scan_http")))
extern int scan_http(int mp, int ml, int up, int ul, int bp, int bl, int op, int oc);
__attribute__((import_module("env"), import_name("scan_log")))
extern void scan_log(int p, int l);
__attribute__((import_module("env"), import_name("scan_report")))
extern void scan_report(int p, int l);
__attribute__((import_module("env"), import_name("scan_call")))
extern int scan_call(int id, int ap, int al, int op, int oc);
__attribute__((import_module("env"), import_name("scan_set_timeout")))
extern void scan_set_timeout(int ms);

/* 字符串指针/长度辅助 */
static inline int scan_ptr(const char* s) { return (int)(long)s; }
static inline int scan_len(const char* s) { return s ? (int)strlen(s) : 0; }

/* 设置本插件执行超时（毫秒）；不调用则默认 30s */
static inline void scan_timeout_ms(int ms) { scan_set_timeout(ms); }

/*
 * scan_http 封装：发起一次 HTTP 请求（自动 Cookie 会话）
 * @param method  HTTP 方法（GET/POST/...）
 * @param url     目标 URL
 * @param body    请求体
 * @param out     输出缓冲（响应 JSON，结构见 README）
 * @param outCap  输出缓冲大小
 * @return 写入 out 的字节数
 */
static inline int scan_http_req(const char* method, const char* url, const char* body, char* out, int outCap) {
    return scan_http(scan_ptr(method), scan_len(method), scan_ptr(url), scan_len(url),
                     scan_ptr(body), scan_len(body), scan_ptr(out), outCap);
}

/* 输出调试日志 */
static inline void scan_log_msg(const char* msg) { scan_log(scan_ptr(msg), scan_len(msg)); }

/* 上报漏洞发现（finding 为 VulnFinding JSON 字符串） */
static inline void scan_report_finding(const char* finding) { scan_report(scan_ptr(finding), scan_len(finding)); }

/*
 * 调用内置函数（通用入口）
 * @param id       内置函数 ID（见下方注释或 scan_sdk.hpp / README）
 * @param argsJSON 参数 JSON 数组，如 "[\"hello\", true]"
 * @param out      输出缓冲（返回 JSON 字符串）
 * @param outCap   输出缓冲大小
 * @return 写入 out 的字节数
 */
static inline int scan_builtin(int id, const char* argsJSON, char* out, int outCap) {
    return scan_call(id, scan_ptr(argsJSON), scan_len(argsJSON), scan_ptr(out), outCap);
}

/* 将字符串转义为 JSON 字符串字面量（供构造参数数组使用；需提供足够大的 dst） */
static inline int scan_json_escape(const char* s, char* dst, int dstCap) {
    int n = 0;
    if (dstCap < 2) return 0;
    dst[n++] = '"';
    while (s && *s && n < dstCap - 2) {
        char c = *s++;
        if (c == '"' || c == '\\') {
            dst[n++] = '\\';
        }
        dst[n++] = c;
    }
    if (n < dstCap - 1) dst[n++] = '"';
    dst[n] = '\0';
    return n;
}

/* 常用内置函数封装（ID 与 Go/Rust/C++ SDK 一致）：
 *   10 base64_encode / 11 base64_decode / 12 bytes_to_hex / 13 hex_to_bytes
 *   14 url_encode / 15 url_decode / 16 html_encode / 17 html_decode / 18 charset_convert
 *   20 md5 / 21 sha1 / 22 sha224 / 23 sha256 / 24 sha384 / 25 sha512 / 26 crc32 / 27 crc64
 *   30 rand_str / 40 left_of / 41 right_of / 42 middle_of / 43 text_between
 *   50 json_get / 51 json_get_raw / 60 timestamp / 61 timestamp_str / 62 format_time
 */

/* 单字符串参数的内置函数封装，如 scan_builtin_1(10, "hello", out, cap) 即 base64_encode */
static inline int scan_builtin_1(int id, const char* s, char* out, int outCap) {
    char args[1024];
    if (scan_json_escape(s, args, sizeof(args)) <= 0) return 0;
    char buf[1200];
    int n = 0;
    buf[n++] = '[';
    int elen = scan_len(args);
    memcpy(buf + n, args, elen); n += elen;
    buf[n++] = ']';
    buf[n] = '\0';
    return scan_builtin(id, buf, out, outCap);
}

#ifdef __cplusplus
}
#endif

#endif /* SCAN_SDK_H */
