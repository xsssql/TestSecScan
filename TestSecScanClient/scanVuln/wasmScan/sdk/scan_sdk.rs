//! scan_sdk —— WASM POC 插件开发 SDK（Rust 版本）
//!
//! 用法：`use scan_sdk::*;` 或 `scan_sdk::HTTP(...)`。
//! 内置函数（编码/解码/哈希/字符串/转换等）由扫描节点主程序实现，插件编译体积更小、行为一致。
//! 安全提示：插件只能调用本模块暴露的函数，无法访问宿主文件系统/进程/任意网络；
//! HTTP 统一走 `scan::HTTP`（经扫描代理、限时、响应大小限制）。

#![no_std]

use core::ffi::c_char;
use core::slice;

// ============================================================
// 底层主机函数（env 命名空间，字符串参数为 指针(i32)+长度(i32)）
// ============================================================
#[link(wasm_import_module = "env")]
extern "C" {
    fn scan_http(mp: i32, ml: i32, up: i32, ul: i32, bp: i32, bl: i32, op: i32, oc: i32) -> i32;
    fn scan_log(p: i32, l: i32);
    fn scan_report(p: i32, l: i32);
    fn scan_call(id: i32, ap: i32, al: i32, op: i32, oc: i32) -> i32;
    fn scan_set_timeout(ms: i32);
}

/// 设置本插件执行超时（毫秒）；不调用则默认 30s
pub fn set_timeout(ms: i32) {
    unsafe { scan_set_timeout(ms) }
}

/// 发起一次 HTTP 请求（自动 Cookie 会话），返回响应 JSON 字符串
pub fn http(method: &str, url: &str, body: &str) -> String {
    let mut out = [0u8; 65536];
    let n = unsafe {
        scan_http(
            method.as_ptr() as i32,
            method.len() as i32,
            url.as_ptr() as i32,
            url.len() as i32,
            body.as_ptr() as i32,
            body.len() as i32,
            out.as_mut_ptr() as i32,
            out.len() as i32,
        )
    };
    String::from_utf8_lossy(&out[..n as usize]).into_owned()
}

/// GET 请求
pub fn http_get(url: &str) -> String { http("GET", url, "") }

/// POST 请求
pub fn http_post(url: &str, body: &str) -> String { http("POST", url, body) }

/// 输出调试日志
pub fn log(msg: &str) {
    unsafe { scan_log(msg.as_ptr() as i32, msg.len() as i32) }
}

/// 上报漏洞发现（finding 为 VulnFinding JSON 字符串）
pub fn report(finding: &str) {
    unsafe { scan_report(finding.as_ptr() as i32, finding.len() as i32) }
}

/// 调用内置函数（args_json 为参数 JSON 数组），返回结果 JSON 字符串
pub fn builtin(id: i32, args_json: &str) -> String {
    let mut out = [0u8; 65536];
    let n = unsafe {
        scan_call(id, args_json.as_ptr() as i32, args_json.len() as i32, out.as_mut_ptr() as i32, out.len() as i32)
    };
    String::from_utf8_lossy(&out[..n as usize]).into_owned()
}

// —— 常用内置函数封装（ID 与 Go/C/C++ SDK 一致） ——
fn q(s: &str) -> String {
    let mut r = String::from("\"");
    for c in s.chars() {
        if c == '"' || c == '\\' { r.push('\\'); }
        r.push(c);
    }
    r.push('"');
    r
}
fn one(id: i32, s: &str) -> String { builtin(id, &format!("[{}]", q(s))) }

pub fn base64_encode(s: &str) -> String { one(10, s) }
pub fn base64_decode(s: &str) -> String { one(11, s) }
pub fn hex_encode(s: &str) -> String { one(12, s) }
pub fn hex_decode(s: &str) -> String { one(13, s) }
pub fn url_encode(s: &str) -> String { one(14, s) }
pub fn url_decode(s: &str) -> String { one(15, s) }
pub fn html_encode(s: &str) -> String { one(16, s) }
pub fn html_decode(s: &str) -> String { one(17, s) }
pub fn md5(s: &str) -> String { one(20, s) }
pub fn sha1(s: &str) -> String { one(21, s) }
pub fn sha256(s: &str) -> String { one(23, s) }
pub fn sha512(s: &str) -> String { one(25, s) }
pub fn crc32(s: &str) -> String { one(26, s) }
pub fn crc64(s: &str) -> String { one(27, s) }
pub fn left_of(s: &str, sep: &str) -> String { builtin(40, &format!("[{},{}]", q(s), q(sep))) }
pub fn right_of(s: &str, sep: &str) -> String { builtin(41, &format!("[{},{}]", q(s), q(sep))) }
pub fn middle_of(s: &str, l: &str, r: &str) -> String { builtin(42, &format!("[{},{},{}]", q(s), q(l), q(r))) }
pub fn rand_str(mode: i32, length: i32) -> String { builtin(30, &format!("[{},{}]", mode, length)) }
pub fn json_get(data: &str, path: &str) -> String { builtin(50, &format!("[{},{}]", q(data), q(path))) }
