#!/usr/bin/env python
# -*- coding: utf-8 -*-
"""TssLauncher MCP 端到端联调：对 --port 指定的【测试】启动器逐个顺序调用工具（一问一答）。

用法：python -I -X utf8 mcp_e2e_test.py <TssLauncherConsole.exe 路径> <测试启动器端口>
前提：另已用同版本 exe 以 `-no-browser -port <端口>` 起了一个测试实例（配置落在该 exe 目录）。
拒绝 18799：那是正式实例的默认端口，联调不得写入。
注意：桥是并发处理请求的，而各工具之间有依赖（先 upsert 才能 start），
     所以这里必须一问一答；一次把消息全灌进去会乱序。
"""
import json
import os
import subprocess
import sys
import time

exe, port = sys.argv[1], sys.argv[2]
assert port != "18799", "联调只允许打测试实例，禁止打默认端口（正式实例）"

comp_id = "mcp-e2e"
SystemRoot = os.environ.get("SystemRoot", r"C:\Windows")
workdir = os.path.join(SystemRoot, "Temp")
BASE = "http://127.0.0.1:" + port
MCP_HEADER = {"X-Tss-Client": "mcp"}  # 桥的身份标记（与 mcpgate.go 镜像）


def rest(path, body=None, headers=None):
    """不经桥、直接打启动器 REST（浏览器路径：不带 MCP 标记）。返回 (状态码, 正文)。"""
    import urllib.error
    import urllib.request
    req = urllib.request.Request(BASE + path, data=None if body is None else json.dumps(body).encode("utf-8"),
                                 headers={"Content-Type": "application/json", **(headers or {})})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8")


def save_settings(enabled, api_key, port_=None):
    code, body = rest("/api/settings", {"port": int(port_ or port), "mcp": {"enabled": enabled, "apiKey": api_key}})
    assert code == 200, "保存设置失败：%s %s" % (code, body)
    return json.loads(body)


# 桥的请求受闸门约束：测试实例默认「未启用」，先经浏览器路径打开，下面主流程的桥才连得上。
saved = save_settings(True, "")
assert saved["mcp"]["enabled"] and saved["currentPort"] == int(port), saved

p = subprocess.Popen([exe, "mcp", "--port", port], stdin=subprocess.PIPE,
                     stdout=subprocess.PIPE, stderr=subprocess.PIPE)


def rpc(m):
    p.stdin.write((json.dumps(m, ensure_ascii=False) + "\n").encode("utf-8"))
    p.stdin.flush()
    line = p.stdout.readline()
    assert line, "桥提前退出"
    return json.loads(line)


n = 0
fails = []
expected_errors = set()


def step(title, method, params=None, want_error=False):
    """发一个请求并打印。want_error=True 表示这一步预期就是失败（isError / RPC error）。"""
    global n
    n += 1
    m = {"jsonrpc": "2.0", "id": n, "method": method}
    if params is not None:
        m["params"] = params
    r = rpc(m)
    print(f"--- #{n} {title}")
    if "error" in r:
        print("   RPC-ERROR", r["error"])
        if not want_error:
            fails.append(title)
        return None
    res = r["result"]
    if "content" in res:
        txt = res["content"][0]["text"].rstrip("\n")
        txt = "\n".join("   " + l for l in txt.split("\n"))
        if len(txt) > 900:
            txt = txt[:900] + " …"
        bad = bool(res.get("isError"))
        print(f"   [{'IS-ERROR' if bad else 'ok'}] {txt}")
        if bad != want_error:
            fails.append(title)
            expected_errors.add(title)
    else:
        if want_error:
            fails.append(title)
        print("   " + json.dumps(res, ensure_ascii=False)[:300])
    return res


def tool(name, args=None, title=None, want_error=False):
    # 标题里的「(说明)」不属于工具名
    return step(title or name, "tools/call", {"name": name.split("(")[0], "arguments": args or {}},
                want_error=want_error)


def text(r):
    return r["content"][0]["text"]


def expect(cond, what):
    if not cond:
        fails.append(what)
        print("   !!! 断言失败：" + what)


def hello_lines(got):
    """日志里"进程真正输出的那行 mcp-hello"的个数（启动器自己写的 ▶ 启动行也含该字样，要按整行精确匹配）。"""
    import re
    return len(re.findall(r"(?m)^\d\d:\d\d:\d\d\.\d\d\d mcp-hello$", got))


def next_seq(r):
    import re
    return int(re.search(r"next_seq=(\d+)", text(r)).group(1))


def tail_until(id_, needle, start_after=0, rounds=12):
    """长轮询一有新行就返回；进程还在跑时一次读不全，按 next_seq 续读到出现 needle 为止。"""
    global n
    after, got = start_after, ""
    for _ in range(rounds):
        n += 1
        r = rpc({"jsonrpc": "2.0", "id": n, "method": "tools/call",
                 "params": {"name": "log_tail", "arguments": {"id": id_, "after_seq": after, "wait_ms": 2000}}})
        # 每段以换行分隔：工具输出的页脚（--- N 行，next_seq=…）结尾没有换行，
        # 直接拼接会把下一段的首行粘到页脚后面
        got += text(r["result"]).rstrip("\n") + "\n"
        after = next_seq(r["result"])
        if needle in got:
            break
    return got, after


def dump_terminals(note):
    """诊断：列出测试实例下所有终端 shell 进程及其子进程（排查会话意外退出）。"""
    import subprocess
    try:
        out = subprocess.run(
            ["powershell", "-NoProfile", "-Command",
             "Get-CimInstance Win32_Process | Where-Object { $_.Name -eq 'cmd.exe' -and "
             "$_.CommandLine -like '* /Q /K*' -and $_.ParentProcessId -ne 72772 } | ForEach-Object { "
             "$s = $_.ProcessId; $k = @(Get-CimInstance Win32_Process -Filter ('ParentProcessId=' + $s) "
             "| ForEach-Object { $_.Name }); \"$s[$($k -join ',')]\" }"],
            capture_output=True, text=True, encoding="gbk", errors="replace", timeout=60).stdout
    except Exception as e:  # 诊断失败不影响主流程
        out = "(诊断失败 %s)" % e
    print("   [诊断：%s] 测试实例终端 shell → %s" % (note, " ".join(out.split()) or "(无)"))


def sleep_after_ctrlc():
    time.sleep(1.5)  # Ctrl+C 是异步杀子进程树，等它收尾


# ---------- 协议层 ----------
step("initialize", "initialize", {"protocolVersion": "2025-06-18", "capabilities": {}})
p.stdin.write(b'{"jsonrpc":"2.0","method":"notifications/initialized"}\n{"jsonrpc not json"\n')
p.stdin.flush()
print("--- 畸形消息 →", json.loads(p.stdout.readline()).get("error"))
step("ping", "ping")
r = step("tools/list", "tools/list")
print("   工具数：", len(r["tools"]))
step("未知方法（应 -32601）", "bogum/method", want_error=True)
step("launcher_info", "tools/call", {"name": "launcher_info"})
step("未知工具（应 -32602）", "tools/call", {"name": "no_such_tool"}, want_error=True)

# ---------- 配置增删改 + 进程控制 + 日志 ----------
# 清场：上一轮中途崩溃会留下同 id 的配置、旧日志和终端会话
tool("terminal_stop", {"id": comp_id}, title="terminal_stop(清场)")
if comp_id in text(tool("config_get", title="config_get(清场前)")):
    tool("config_remove", {"id": comp_id}, title="config_remove(清场)")
r = tool("config_upsert", {"component": {
    "id": comp_id, "name": "MCP 联调", "group": "联调", "enabled": False,
    "exe": "cmd", "args": "/c echo mcp-hello", "workDir": workdir, "shell": "cmd"}},
    title="config_upsert(新增)")
expect("已新增" in text(r) and '"id": "mcp-e2e"' in text(r), "config_upsert 新增")
r = tool("start", {"id": comp_id})
expect(not r.get("isError") and "pid=" in text(r), "start")
got, seq = tail_until(comp_id, "进程正常退出", start_after=2)  # 跳过启动器自己写的两行"▶ 启动 / ✓ 进程已拉起"（清场后日志序号从 1 开始）
expect(hello_lines(got) == 1, "log_tail 续读到进程输出且不重复")
r = tool("log_tail", {"id": comp_id, "after_seq": seq, "wait_ms": 400}, title="log_tail(已读完，应无新日志)")
expect("无新日志" in text(r), "log_tail 增量不重复")
r = tool("status")
expect("mcp-e2e" in text(r) and "exited" in text(r), "status 列出全部配置")
r = tool("status", {"id": comp_id}, title="status(单个)")
r = tool("restart", {"id": comp_id})
expect(not r.get("isError") and "pid=" in text(r), "restart")
got, _ = tail_until(comp_id, "进程正常退出", start_after=seq)
expect(hello_lines(got) == 1, "restart 后增量读到且只读到新输出")
r = tool("log_tail", {"id": comp_id, "follow_ms": 1200, "wait_ms": 1000}, title="log_tail(follow 1.2s)")
r = tool("log_tail", {"id": "no-such-id", "wait_ms": 300}, title="log_tail(不存在 id，空)", want_error=False)
expect("无新日志" in text(r), "不存在的 id 返回空而不是报错")
r = tool("stop", {"id": comp_id})
r = tool("start", {"id": "no-such-id"}, title="start(不存在，应报错)", want_error=True)

# ---------- 终端 ----------
r = tool("terminal_run", {"id": comp_id, "command": "echo 中文输出 & ver"}, title="terminal_run(中文)")
expect("中文输出" in text(r) and "Microsoft Windows" in text(r), "terminal_run 中文输出")
r = tool("terminal_run", {"id": comp_id, "command": "cd"}, title="terminal_run(cd 状态保留)")
expect(workdir.lower() in text(r).lower(), "终端工作目录 = 配置的项目目录")
expect(not text(r).rstrip().endswith(">"), "输出尾部不带下一帧提示符")
r = tool("terminal_run", {"id": comp_id, "command": "echo line1\necho line2"}, title="terminal_run(多行)")
expect("line1" in text(r) and "line2" in text(r), "terminal_run 多行")
r = tool("terminal_run", {"id": comp_id, "command": "ping -n 3 127.0.0.1"},
         title="terminal_run(慢命令，两次回复间隔 1s > 静默阈值)")
expect("已发送 = 3" in text(r), "输出间歇 > 静默阈值时仍等到命令结束")
r = tool("terminal_run", {"id": comp_id, "command": "ping -n 2 127.0.0.1 | findstr TTL"},
         title="terminal_run(管道)")
expect(text(r).count("TTL=128") == 2, "管道命令输出完整")
r = tool("terminal_run", {"id": comp_id, "command": "ping -n 3 127.0.0.1 >nul && echo done"},
         title="terminal_run(先静默再输出)")
expect(text(r).strip() == "done", "先静默后输出的命令拿到完整输出")
t_mark = time.time()
r = tool("terminal_run", {"id": comp_id, "command": "ping -t 127.0.0.1", "timeout_ms": 2500},
         title="terminal_run(常驻程序)")
expect("截断" in text(r), "常驻程序被超时截断并标记")
expect(2.0 < time.time() - t_mark < 6.0, "timeout_ms=2500 生效（不被服务端忽略成默认 20 秒）")
r = tool("terminal_run", {"id": comp_id, "command": "echo queued"}, title="terminal_run(忙时应拒绝)",
         want_error=True)
expect("还有程序在运行" in text(r), "上一条未结束时拒绝执行")
dump_terminals("Ctrl+C 前")
r = tool("terminal_write", {"id": comp_id, "data": "\u0003"}, title="terminal_write(Ctrl+C 结束常驻程序)")
sleep_after_ctrlc()
dump_terminals("Ctrl+C 后 1.5s")
r = tool("terminal_run", {"id": comp_id, "command": "ping -n 2 127.0.0.1"},
         title="terminal_run(Ctrl+C 之后外部命令应可用)")
expect("已发送 = 2" in text(r), "Ctrl+C 后会话仍可执行外部程序")
r = tool("terminal_write", {"id": comp_id, "data": "echo via-write\r"}, title="terminal_write(回车执行)")
time.sleep(1)
r = tool("terminal_read", {"id": comp_id})
expect("via-write" in text(r), "terminal_write 的输出可从 terminal_read 看到")
tool("terminal_stop", {"id": comp_id})
r = tool("terminal_write", {"id": comp_id, "data": "echo x\r"}, title="terminal_write(会话已关，应报错)",
         want_error=True)
r = tool("terminal_run", {"id": "no-such-id", "command": "echo x"}, title="terminal_run(不存在 id，应报错)",
         want_error=True)
r = tool("terminal_run", {"id": comp_id, "command": "echo 复活"}, title="terminal_run(stop 后自动新建会话)")
expect("复活" in text(r), "terminal_stop 后 terminal_run 自动重建会话")

# ---------- PowerShell 作为终端 shell（配置的 shell=powershell） ----------
ps_id = "ps-e2e"
tool("config_upsert", {"component": {"id": ps_id, "name": "PS 联调", "exe": "cmd", "args": "/c echo x",
                                     "workDir": workdir, "shell": "powershell", "enabled": False}},
     title="config_upsert(新增 PowerShell 配置)")
r = tool("terminal_run", {"id": ps_id, "command": "Get-Location | Select-Object -ExpandProperty Path"},
         title="terminal_run(PowerShell)")
expect(text(r).strip() == workdir, "PowerShell 输出干净：无命令回显、无提示符")
r = tool("terminal_run", {"id": ps_id, "command": 'Write-Output "中文输出"'}, title="terminal_run(PowerShell 中文)")
expect(text(r).strip() == "中文输出", "PowerShell 中文输出")
r = tool("terminal_run", {"id": ps_id, "command": "ping -n 2 127.0.0.1 | Select-String TTL"},
         title="terminal_run(PowerShell 管道)")
expect("TTL=128" in text(r) and "Select-String" not in text(r), "PowerShell 管道输出且不带回显")
tool("config_remove", {"id": ps_id})

# ---------- 目录浏览 / 配置收尾 ----------
tool("fs_list_dirs", {"path": SystemRoot})
tool("fs_list_entries", {"path": os.path.dirname(exe), "ext": ".exe"})
r = tool("config_upsert", {"component": {"id": comp_id, "name": "MCP 联调(改名)"}},
         title="config_upsert(只改名，其它字段应保留)")
expect("已修改" in text(r) and "MCP 联调(改名)" in text(r), "config_upsert 修改（含改名生效）")
r = tool("config_upsert", {"component": {"id": comp_id, "enabled": True, "autoRestart": True}}, title="config_upsert(只改开关)")
r = tool("config_upsert", {"component": {"id": comp_id, "group": "联调2"}}, title="config_upsert(只改分组，开关应保持)")
expect('"enabled": true' in text(r) and '"autoRestart": true' in text(r), "局部更新不改动没传的 enabled / autoRestart")
r = tool("config_upsert", {"component": {"id": comp_id, "enabled": False, "autoRestart": False}}, title="config_upsert(显式关闭)")
saved = {c["id"]: c for c in json.loads(text(tool("config_get")))}
expect(saved[comp_id]["args"] == "/c echo mcp-hello" and saved[comp_id]["workDir"] == workdir
       and saved[comp_id]["env"] is None, "改名不抹掉其它字段")
expect(saved[comp_id]["name"] == "MCP 联调(改名)" and saved[comp_id]["group"] == "联调2", "改名 / 改分组最终落盘")
expect(saved[comp_id]["enabled"] is False and saved[comp_id]["autoRestart"] is False, "显式关闭最终落盘")
tool("config_upsert", {"component": {"name": "缺 exe"}}, title="config_upsert(缺 exe，应报错)", want_error=True)
tool("config_remove", {"id": comp_id})
tool("config_remove", {"id": comp_id}, title="config_remove(已删，应报错)", want_error=True)
tool("config_save", {"components": [
    {"id": "e2e-a", "name": "联调A", "exe": "cmd", "args": "/c echo A", "workDir": workdir, "enabled": True},
    {"id": "e2e-b", "name": "联调B", "exe": "cmd", "args": "/c echo B", "workDir": workdir, "enabled": False},
    {"id": "e2e-c", "name": "联调C", "exe": "cmd", "args": "/c echo C", "workDir": workdir, "enabled": True}]},
    title="config_save(整表)")
r = tool("start_all")
expect("联调A" in text(r) and "联调C" in text(r) and "联调B" not in text(r), "start_all 只起 enabled 的")
time.sleep(1.5)
r = tool("status")
expect(text(r).count("exited") >= 2, "start_all 起的进程跑完")
r = tool("stop_all")
# 收尾：把测试实例的配置恢复成默认预设（它只是临时目录里的测试实例）
tool("config_save", {"components": [
    {"id": "controller", "name": "控制器 (go run)", "group": "核心服务", "enabled": True, "kind": "go",
     "target": "./cmd/TestSecController", "exe": "cmd", "args": "/c go run ./cmd/TestSecController"},
    {"id": "scanner", "name": "扫描节点 (go run)", "group": "核心服务", "enabled": True, "kind": "go",
     "target": "./cmd", "exe": "cmd", "args": "/c go run ./cmd"},
    {"id": "aiagent", "name": "AiAgent (go run)", "group": "核心服务", "enabled": True, "kind": "go",
     "target": "./cmd", "exe": "cmd", "args": "/c go run ./cmd"},
    {"id": "gui", "name": "GUI (vite dev)", "group": "前端", "enabled": False, "kind": "node",
     "script": "pnpm run dev", "exe": "cmd", "args": "/c pnpm run dev", "env": ["ELECTRON_RUN_AS_NODE="]},
    {"id": "custom-1", "name": "自定义运行配置", "group": "自定义", "enabled": False}]},
    title="config_save(恢复默认预设)")

# ---------- MCP 闸门（mcpgate.go）：开关 / Key / 设置接口自我保护 ----------


def bridge_status(args, env_key=None):
    """另起一个桥进程调一次 status，返回 (是否 isError, 文本)。"""
    import subprocess
    env = dict(os.environ)
    env.pop("TSSLAUNCHER_API_KEY", None)
    if env_key is not None:
        env["TSSLAUNCHER_API_KEY"] = env_key
    q = subprocess.Popen([exe, "mcp", "--port", port] + args, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                         stderr=subprocess.PIPE, env=env)
    q.stdin.write((json.dumps({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {}}) + "\n").encode())
    q.stdin.flush(); q.stdout.readline()
    q.stdin.write((json.dumps({"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params":
                               {"name": "status", "arguments": {}}}) + "\n").encode())
    q.stdin.flush()
    res = json.loads(q.stdout.readline())["result"]
    q.stdin.close(); q.wait(timeout=20)
    return bool(res.get("isError")), res["content"][0]["text"]


def check(cond, what):
    expect(cond, what)
    print("   [闸门] %s -> %s" % (what, "通过" if cond else "失败"))


def subprocess_run_config():
    """跑一次 mcp-config，返回它打印的客户端配置 JSON（读的是测试实例的当前设置）。"""
    env = dict(os.environ)
    env.pop("TSSLAUNCHER_API_KEY", None)
    out = subprocess.run([exe, "mcp-config", "--port", port], capture_output=True, timeout=20, env=env).stdout
    return json.loads(out.decode("utf-8", "replace"))


KEY = "K-e2e-0123456789abcdef0123456789abcdef"
save_settings(True, "")  # 先不设 Key：主流程的桥没带 Key，设了会被 401
tool("config_upsert", {"component": {"id": "gate-c", "name": "闸门", "exe": "cmd", "args": "/c echo g"}},
     title="config_upsert(验证保存运行配置不会冲掉 MCP 设置)")
cur = json.loads(rest("/api/settings")[1])
check(cur["mcp"]["enabled"] and not cur["mcp"].get("apiKey") and cur["port"] == int(port),  # 空 Key 时服务端省略该字段
      "/api/save 保留端口与 MCP 设置")
tool("config_remove", {"id": "gate-c"})
save_settings(True, KEY)
p.stdin.close()  # 主流程的桥到这里收工；下面各闸门用例各自起桥
p.wait(timeout=30)

err, txt = bridge_status([])
check(err and "API Key 不正确" in txt, "设了 Key：不带 Key 的桥被 401")
err, txt = bridge_status(["--key", "wrong-key"])
check(err and "API Key 不正确" in txt, "设了 Key：错 Key 的桥被 401")
err, txt = bridge_status(["--key", KEY])
check(not err, "设了 Key：--key 传对 Key 放行")
err, txt = bridge_status([], env_key=KEY)
check(not err, "设了 Key：环境变量 TSSLAUNCHER_API_KEY 传 Key 放行")

code, _ = rest("/api/settings", headers=MCP_HEADER)
check(code == 403, "MCP 身份读 /api/settings 被拒（读不到 Key）")
code, _ = rest("/api/settings", {"port": int(port), "mcp": {"enabled": False, "apiKey": ""}}, headers=MCP_HEADER)
check(code == 403, "MCP 身份写 /api/settings 被拒（不能自己开关）")
code, _ = rest("/api/status")
check(code == 200, "不带标记的浏览器路径不受闸门影响")

code, body = rest("/api/settings", {"port": int(port), "mcp": {"enabled": True, "apiKey": "has space"}})
check(code == 400, "含空白的 Key 被拒绝保存")
code, body = rest("/api/settings", {"port": 99999, "mcp": {"enabled": True, "apiKey": ""}})
check(code == 400, "越界端口被拒绝保存")

# ---------- MCP 的 HTTP 直连（mcphttp.go）：type:"http" 的客户端不经桥直接连启动器 ----------


def http_rpc(msgs, path="/mcp", headers=None, accept="application/json, text/event-stream", raw=None):
    """直接 POST 到启动器，返回 (状态码, 解析后的 JSON 或原文)。msgs 可为单条、批量列表或 None。"""
    import urllib.request
    data = raw.encode() if raw is not None else json.dumps(msgs).encode()
    req = urllib.request.Request(BASE + path, data=data, method="POST")
    req.add_header("Content-Type", "application/json")
    req.add_header("Accept", accept)
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            text = resp.read().decode("utf-8", "replace")
            try:
                return resp.status, json.loads(text)
            except ValueError:
                return resp.status, text
    except urllib.error.HTTPError as e:
        text = e.read().decode("utf-8", "replace")
        try:
            return e.code, json.loads(text)
        except ValueError:
            return e.code, text


def simple(method, path="/mcp", headers=None):
    import urllib.request
    req = urllib.request.Request(BASE + path, method=method)
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            return resp.status
    except urllib.error.HTTPError as e:
        return e.code


INIT = {"jsonrpc": "2.0", "id": 1, "method": "initialize",
        "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "e2e", "version": "1"}}}
BEARER = {"Authorization": "Bearer " + KEY}

code, body = http_rpc(INIT, headers=BEARER)
check(code == 200 and body.get("result", {}).get("protocolVersion") == "2025-06-18"
      and body["result"]["serverInfo"]["name"] == "tss-launcher",
      "POST /mcp：initialize 握手成功，协议版本回显")
code, body = http_rpc(INIT, path="/", headers=BEARER)
check(code == 200 and "result" in body, "地址写成站点根（不带 /mcp）：同样握手成功")
code, body = http_rpc(INIT, path="/whatever", headers={"X-API-Key": KEY})
check(code == 200 and "result" in body, "X-API-Key 头传 Key 放行")
code, body = http_rpc(INIT, path="/", headers={"TSSLAUNCHER_API_KEY": KEY})
check(code == 200 and "result" in body, "TSSLAUNCHER_API_KEY 头传 Key 放行（兼容自定义头写法）")
code, body = http_rpc(INIT, path="/", headers={"Authorization": "Bearer wrong"})
check(code == 401 and "API Key 不正确" in body, "HTTP 直连：错 Key 被 401")
code, body = http_rpc(INIT, path="/")
check(code == 401 and "API Key 不正确" in body, "HTTP 直连：不带 Key 被 401")

code, body = http_rpc({"jsonrpc": "2.0", "id": 2, "method": "tools/call",
                       "params": {"name": "status", "arguments": {}}}, path="/", headers=BEARER)
check(code == 200 and isinstance(body["result"]["content"], list) and "isError" not in body["result"],
      "HTTP 直连：tools/call status 返回正常")
code, body = http_rpc({"jsonrpc": "2.0", "id": 3, "method": "tools/list"}, headers=BEARER)
check(code == 200 and len(body["result"]["tools"]) == 19, "HTTP 直连：tools/list 返回 19 个工具")
code, body = http_rpc([{"jsonrpc": "2.0", "id": 4, "method": "ping"},
                       {"jsonrpc": "2.0", "id": 5, "method": "tools/call",
                        "params": {"name": "launcher_info", "arguments": {}}}], headers=BEARER)
check(code == 200 and isinstance(body, list) and [b["id"] for b in body] == [4, 5], "HTTP 直连：批量请求按序返回数组")
code, body = http_rpc({"jsonrpc": "2.0", "method": "notifications/initialized"}, headers=BEARER)
check(code == 202, "HTTP 直连：通知回 202 无正文")
code, body = http_rpc(INIT, headers=BEARER, accept="text/event-stream")
check(code == 200 and isinstance(body, str) and body.startswith("event: message") and "serverInfo" in body,
      "客户端只接受 SSE 时按 event 流回")
code, body = http_rpc(None, raw="{not json", headers=BEARER)
check(code == 400 and body.get("error", {}).get("code") == -32700, "非法 JSON 回 400 / -32700")
code, body = http_rpc({"jsonrpc": "1.0", "id": 9, "method": "ping"}, path="/mcp", headers=BEARER)
check(code == 200 and body.get("error", {}).get("code") < 0, "jsonrpc 版本不对回协议错误")
check(simple("GET") == 405, "GET /mcp（SSE 推送流）回 405")
check(simple("DELETE", headers=BEARER) == 200, "DELETE /mcp 回 200（无状态）")
code, _ = rest("/api/status", headers=MCP_HEADER)
check(code == 401, "桥标记的 /api 请求仍走闸门（HTTP 直连不影响）")

cfg = subprocess_run_config()
check(cfg and "tss-launcher-http" in cfg["mcpServers"]
      and cfg["mcpServers"]["tss-launcher-http"]["url"].endswith("/mcp")
      and cfg["mcpServers"]["tss-launcher-http"]["headers"]["Authorization"] == "Bearer " + KEY,
      "mcp-config 同时给出 stdio 与 HTTP 两种客户端配置")
cur = save_settings(True, "", port_=18999)
check(cur["restartNeed"] is True and cur["currentPort"] == int(port) and cur["port"] == 18999,
      "改端口：记为待重启，当前端口不变")
save_settings(False, "")  # 收尾：端口恢复为测试实例的实际端口，MCP 关回默认的「未启用」
err, txt = bridge_status([])
check(err and "MCP 服务未启用" in txt, "关闭开关：桥被 403")
code, body = http_rpc(INIT, headers=BEARER)
check(code == 403 and "MCP 服务未启用" in body, "关闭开关：HTTP 直连被 403")
code, _ = rest("/api/settings", {"port": int(port), "mcp": {"enabled": False, "apiKey": ""}})
check(code == 200, "收尾：清掉联调用的 Key")
code, _ = rest("/api/status")
check(code == 200, "关闭开关：浏览器路径照常可用")

print("共 %d 步；失败项： %s" % (n, sorted(set(fails)) or "无"))
sys.exit(1 if fails else 0)
