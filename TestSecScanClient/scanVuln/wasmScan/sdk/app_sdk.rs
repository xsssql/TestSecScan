//! app_sdk.rs —— 应用插件开发 SDK（Rust 语言版）
//!
//! 应用插件通过「应用_」前缀导出函数钩住扫描节点业务点；宿主只调用实际导出的钩子。
//! 数据通道：请求 JSON 写 stdin → 宿主调用导出函数 → 插件把 [LOG]/[RESP] 写到 stdout。
//!
//! 构建（wasm32-wasi）示例：
//!   cargo build --release --target wasm32-wasi
//!
//! 导出函数示例（Rust 中导出「应用_OnTcpDataReceived」）：
//! ```ignore
//! #[unsafe(no_mangle)]
//! pub extern "C" fn 应用_OnTcpDataReceived() {
//!     let req = app_sdk::load_request();
//!     app_sdk::log(&format!("got: {}", req));
//!     app_sdk::write_resp(r#"{"handled":false}"#);
//! }
//! ```

use std::io::Read;

// ============================================================
// 宿主主机函数（env 命名空间，由扫描节点实现）
// ============================================================

#[link(wasm_import_module = "env")]
unsafe extern "C" {
    fn app_log(ptr: *const u8, len: usize);
    fn app_send_tcp(c1: *const u8, c1l: usize, c2: *const u8, c2l: usize,
                    c3: *const u8, c3l: usize, c4: *const u8, c4l: usize,
                    data: *const u8, dl: usize);
    fn app_send_tcp_json(c1: *const u8, c1l: usize, c2: *const u8, c2l: usize,
                         c3: *const u8, c3l: usize, c4: *const u8, c4l: usize,
                         command_a: *const u8, al: usize, data_json: *const u8, dl: usize);
    fn app_tcp_received_data(json: *const u8, len: usize);
    fn app_call(func_id: u32, args: *const u8, al: usize, out: *mut u8, out_cap: usize) -> u32;
    fn app_t(key: *const u8, kl: usize, out: *mut u8, out_cap: usize) -> u32;
    fn app_config(key: *const u8, kl: usize, out: *mut u8, out_cap: usize) -> u32;
    fn app_node_info(out: *mut u8, out_cap: usize) -> u32;
    fn app_set_timeout(ms: u32);
}

// ============================================================
// 便捷辅助
// ============================================================

/// 读取 stdin 中的请求 JSON（每个钩子执行时调用一次）
pub fn load_request() -> String {
    let mut buf = String::new();
    let _ = std::io::stdin().read_to_string(&mut buf);
    buf
}

/// 输出调试日志（走宿主收集）
pub fn log(msg: &str) {
    unsafe { app_log(msg.as_ptr(), msg.len()) }
}

/// 输出 [LOG] 行（stdout 兜底）
pub fn write_log(msg: &str) {
    print!("[LOG] {}\n", msg);
}

/// 输出 [RESP] 结果行
pub fn write_resp(json: &str) {
    print!("[RESP] {}\n", json);
}

/// 输出 [INIT] 能力声明行（与控制器 wasmPlugin 机制一致）。
/// capabilities 逗号分隔（如 "应用_OnTcpDataReceived"；无能力传 ""）。
/// 在任意钩子函数开头调用一次即可，宿主每次执行后解析刷新。
pub fn write_init(capabilities: &str) {
    let caps: Vec<&str> = capabilities.split(',').filter(|s| !s.is_empty()).collect();
    let caps_json = caps.iter().map(|c| format!("\"{}\"", c)).collect::<Vec<_>>().join(",");
    println!("[INIT] {{\"capabilities\":[{}]}}", caps_json);
}

/// 发送 TCP 数据（对应 conf.Call.SendTcpData）
pub fn send_tcp(c1: &str, c2: &str, c3: &str, c4: &str, data: &str) {
    unsafe {
        app_send_tcp(c1.as_ptr(), c1.len(), c2.as_ptr(), c2.len(),
                     c3.as_ptr(), c3.len(), c4.as_ptr(), c4.len(),
                     data.as_ptr(), data.len());
    }
}

/// 发送 TCP JSON 数据（对应 conf.Call.SendTcpDataJson）
pub fn send_tcp_json(c1: &str, c2: &str, c3: &str, c4: &str, command_a: &str, data_json: &str) {
    unsafe {
        app_send_tcp_json(c1.as_ptr(), c1.len(), c2.as_ptr(), c2.len(),
                          c3.as_ptr(), c3.len(), c4.as_ptr(), c4.len(),
                          command_a.as_ptr(), command_a.len(), data_json.as_ptr(), data_json.len());
    }
}

/// 重注入一条 TCP 数据（TcpDataRequest JSON）
pub fn reinject_tcp_data(json: &str) {
    unsafe { app_tcp_received_data(json.as_ptr(), json.len()) }
}

/// 调用宿主内置工具函数，返回结果 JSON 字符串
pub fn call_builtin(func_id: u32, args_json: &str) -> String {
    let mut out = vec![0u8; 65536];
    let n = unsafe { app_call(func_id, args_json.as_ptr(), args_json.len(), out.as_mut_ptr(), out.len()) };
    String::from_utf8_lossy(&out[..n as usize]).into_owned()
}

/// 读取插件配置
pub fn config_get(key: &str) -> String {
    let mut out = vec![0u8; 4096];
    let n = unsafe { app_config(key.as_ptr(), key.len(), out.as_mut_ptr(), out.len()) };
    String::from_utf8_lossy(&out[..n as usize]).into_owned()
}

/// 读取语言包文本
pub fn t(key: &str) -> String {
    let mut out = vec![0u8; 4096];
    let n = unsafe { app_t(key.as_ptr(), key.len(), out.as_mut_ptr(), out.len()) };
    String::from_utf8_lossy(&out[..n as usize]).into_owned()
}

/// 设置单次执行超时（毫秒，不调用默认 30s）
pub fn set_timeout(ms: u32) {
    unsafe { app_set_timeout(ms) }
}
