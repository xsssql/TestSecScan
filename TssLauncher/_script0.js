
"use strict";
// ---- 生命线埋点（第一执行语句）：区分「JS 没执行」vs「后续逻辑挂」----
try {
  window.go.main.App.LogDebug("js-main-start: bindings OK");
} catch (e1) {
  try { window.go.main.App.LogDebug("js-main-start: binding FAIL: " + e1); } catch (e2) {}
}
// ---- Wails 绑定 ----
const call = (m, ...args) => window.go.main.App[m](...args);
// ★$ 必须最先定义：后面所有顶层 addEventListener 都用它
// （曾因 const TDZ —— $ 在语言按钮注册之后才定义 —— 整个脚本顶层炸死，
//   表现为"界面能显示但任何按钮都没反应、无任何报错"）
const $ = (id) => document.getElementById(id);
const cardsEl = $("cards"), tabsEl = $("tabs"), logEl = $("log");

// ---- i18n ----
const I18N = {
  zh: {
    title: "TSS 开发启动器", add: "＋ 新增运行配置", startall: "▶ 全部启动",
    stopall: "■ 全部停止", autoscroll: "自动滚动", clear: "清屏",
    loghint: "当前配置的运行输出（最近 2000 行 + 实时推送）",
    editTitle: "编辑运行配置", fName: "名称", fGroup: "分组",
    fGroupHint: "相同分组名的配置会折叠在同一分区下。",
    fExe: "程序路径（exe / cmd / go / python 等）",
    fExeHint: "★ cmd 转发必须在参数最前面带 /c；go/python 等可直接作为程序路径（依赖 PATH）。",
    fArgs: "参数", fWorkdir: "工作目录（终端与程序都从这里启动）",
    fEnv: "额外环境变量（每行一条 KEY=VALUE）",
    fEnabled: "启用（参与「全部启动」）", fAuto: "崩溃后自动重启",
    delBtn: "删除配置", cancel: "取消", save: "保存并写入配置",
    confirmTitle: "确认操作", ok: "确定",
    start: "▶ 启动", stop: "■ 停止", terminal: "⌨ 终端",
    modeTerm: "终端", modeLog: "运行输出",
    started: "已停止", statusRunning: "运行中", exited: "已退出",
    crashed: "已崩溃", failed: "启动失败",
    untitled: "未分组", items: "项", runningN: "运行中",
    cfgSaved: "配置已保存", delAsk1: "确定删除运行配置「",
    delAsk2: "」？\n（仅删配置条目，不影响正在运行的进程）",
    addNew: "新运行配置", startingAll: "正在按顺序启动全部启用的配置...",
    opFail: "操作失败", saveFail: "保存失败", readFail: "读取配置失败",
    restartTip: "重启（先停进程树再启动）",
    termTip: "在工作目录打开 cmd 窗口（含该配置的环境变量）",
    editTip: "编辑配置", delTip: "删除该运行配置",
    enabledTag: " 启用", cfgPrefix: "配置: ",
  },
  en: {
    title: "TSS Dev Launcher", add: "＋ New Config", startall: "▶ Start All",
    stopall: "■ Stop All", autoscroll: "Auto scroll", clear: "Clear",
    loghint: "Live output (last 2000 lines + realtime stream)",
    editTitle: "Edit Run Configuration", fName: "Name", fGroup: "Group",
    fGroupHint: "Configs sharing the same group name collapse into one section.",
    fExe: "Executable (exe / cmd / go / python ...)",
    fExeHint: "★ cmd wrappers need /c as first arg; go/python can be used directly (PATH).",
    fArgs: "Arguments", fWorkdir: "Working directory (terminal & process start here)",
    fEnv: "Extra env vars (one KEY=VALUE per line)",
    fEnabled: "Enabled (included in Start All)", fAuto: "Auto restart on crash",
    delBtn: "Delete", cancel: "Cancel", save: "Save to config",
    confirmTitle: "Confirm", ok: "OK",
    start: "▶ Start", stop: "■ Stop", terminal: "⌨ Terminal",
    modeTerm: "Terminal", modeLog: "Output",
    started: "Stopped", statusRunning: "Running", exited: "Exited",
    crashed: "Crashed", failed: "Failed",
    untitled: "Ungrouped", items: "items", runningN: "running",
    cfgSaved: "Config saved", delAsk1: "Delete run configuration \"",
    delAsk2: "\"?\n(removes the config entry only, running processes are kept)",
    addNew: "New config", startingAll: "Starting all enabled configs...",
    opFail: "Operation failed", saveFail: "Save failed", readFail: "Read failed",
    restartTip: "Restart (kill process tree first)",
    termTip: "Open cmd at working directory (with this config's env)",
    editTip: "Edit config", delTip: "Delete this config",
    enabledTag: " Enabled", cfgPrefix: "Config: ",
  }
};
let lang = localStorage.getItem("tss-lang") || "zh";
const t = (k) => (I18N[lang] && I18N[lang][k]) || I18N.zh[k] || k;

function applyI18n() {
  document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";
  document.querySelectorAll("[data-i18n]").forEach(el => { el.textContent = t(el.dataset.i18n); });
  $("lang-zh").classList.toggle("active", lang === "zh");
  $("lang-en").classList.toggle("active", lang === "en");
  renderCards(); renderTabs();
  $("loghint").textContent = t("loghint");
}
function setLang(l) {
  lang = l;
  localStorage.setItem("tss-lang", l);
  applyI18n();
}
$("lang-zh").addEventListener("click", () => setLang("zh"));
$("lang-en").addEventListener("click", () => setLang("en"));

// ---- 全局状态 ----
let comps = [];
let states = {};
let activeId = null;
let editingId = null;
let cfgReady = false;
let collapsedGroups = new Set(JSON.parse(localStorage.getItem("tss-groups-closed") || "[]"));
let confirmResolve = null;
let draftNew = null;              // 「新增」的草稿对象（保存时才真正入库）
let modeMap = {};                 // id -> "term" | "log"（默认终端）
const termMap = {};               // id -> {term, fit}

const statusText = (s) => ({ stopped: t("started"), running: t("statusRunning"),
  exited: t("exited"), crashed: t("crashed"), failed: t("failed") }[s] || s);
const statusColor = (s) => ({ running: "var(--green)", crashed: "var(--red)",
  failed: "var(--red)", exited: "var(--amber)", stopped: "var(--gray)" }[s] || "var(--gray)");

// ---- 工具 ----
let toastTimer = null;
function toast(msg, isErr) {
  const el = $("toast");
  el.textContent = msg;
  el.className = isErr ? "show err" : "show";
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.className = ""; }, 3500);
}
async function safe(fn, errPrefix) {
  try { return await fn(); }
  catch (e) { toast((errPrefix ? t(errPrefix) : "") + ": " + e, true); return null; }
}
// 自绘确认框（★WebView2 下 JS 原生 confirm 不可靠）
function askConfirm(msg) {
  return new Promise((resolve) => {
    confirmResolve = resolve;
    $("cmsg").textContent = msg;
    $("cmodal").classList.add("show");
  });
}
$("c-yes").addEventListener("click", () => { $("cmodal").classList.remove("show"); if (confirmResolve) confirmResolve(true); confirmResolve = null; });
$("c-no").addEventListener("click", () => { $("cmodal").classList.remove("show"); if (confirmResolve) confirmResolve(false); confirmResolve = null; });

// 隐藏的 JS 异常也弹出来 + 写入后端 debug.log（在线联调）
function dbg(msg) { try { call("LogDebug", msg); } catch {} }
window.addEventListener("error", (e) => { dbg("JS-ERROR: " + e.message + " @" + e.filename + ":" + e.lineno); toast("JS: " + e.message, true); });
window.addEventListener("unhandledrejection", (e) => { dbg("JS-REJECT: " + e.reason); toast("JS: " + e.reason, true); });

// ---- 渲染：按分组折叠分区 ----
function renderCards() {
  cardsEl.textContent = "";
  const groups = [];
  const byGroup = {};
  for (const c of comps) {
    const g = (c.group || "").trim() || t("untitled");
    if (!byGroup[g]) { byGroup[g] = []; groups.push(g); }
    byGroup[g].push(c);
  }
  const dl = $("grouplist"); dl.textContent = "";
  for (const g of groups) {
    const opt = document.createElement("option"); opt.value = g; dl.append(opt);
  }
  for (const g of groups) {
    const sec = document.createElement("div");
    sec.className = "group" + (collapsedGroups.has(g) ? " closed" : "");
    const head = document.createElement("div"); head.className = "ghead";
    const caret = document.createElement("span"); caret.className = "caret"; caret.textContent = "▼";
    const nm = document.createElement("span"); nm.className = "gname"; nm.textContent = g;
    const runN = byGroup[g].filter(c => (states[c.id] || {}).status === "running").length;
    const ct = document.createElement("span"); ct.className = "gcount";
    ct.textContent = byGroup[g].length + " " + t("items");
    const rn = document.createElement("span"); rn.className = "grun";
    rn.textContent = runN > 0 ? "● " + runN + " " + t("runningN") : "";
    head.append(caret, nm, ct, rn);
    head.addEventListener("click", () => {
      if (collapsedGroups.has(g)) collapsedGroups.delete(g); else collapsedGroups.add(g);
      localStorage.setItem("tss-groups-closed", JSON.stringify([...collapsedGroups]));
      renderCards();
    });
    const body = document.createElement("div"); body.className = "gbody";
    for (const c of byGroup[g]) body.append(renderCard(c));
    sec.append(head, body);
    cardsEl.append(sec);
  }
}

function renderCard(c) {
  const st = states[c.id] || { status: "stopped" };
  const running = st.status === "running";
  const card = document.createElement("div");
  card.className = "card " + st.status + (c.enabled ? "" : " off");

  const row1 = document.createElement("div"); row1.className = "row1";
  const name = document.createElement("span"); name.className = "name";
  name.textContent = c.name || c.id;
  const badge = document.createElement("span");
  badge.className = "badge " + st.status;
  badge.textContent = statusText(st.status);
  row1.append(name, badge);

  const info = document.createElement("div"); info.className = "info";
  const bits = [];
  if (st.pid > 0) bits.push("pid=" + st.pid);
  if (st.exitInfo) bits.push(st.exitInfo);
  if (st.restarts > 0) bits.push("⟳ " + st.restarts);
  info.textContent = bits.join(" · ") || "—";

  const btns = document.createElement("div"); btns.className = "btns";
  const mk = (label, cls, fn, title) => {
    const b = document.createElement("button");
    b.textContent = label; if (cls) b.className = cls;
    b.addEventListener("click", fn);
    if (title) b.title = t(title);
    return b;
  };
  // ★启动/停止同一个按钮：按状态切换文字与配色
  const bToggle = mk(running ? t("stop") : t("start"),
    running ? "stopbtn" : "primary",
    () => act(running ? "StopComponent" : "StartComponent", c.id));
  const bRe    = mk("⟳", "", () => act("RestartComponent", c.id), "restartTip");
  const bTerm  = mk(t("terminal"), "", () => act("OpenTerminal", c.id), "termTip");
  const bEdit  = mk("✎", "", () => openModal(c.id), "editTip");
  const bDel   = mk("✕", "danger", async () => {
    if (!await askConfirm(t("delAsk1") + (c.name || c.id) + t("delAsk2"))) return;
    comps = comps.filter(x => x.id !== c.id);
    call("StopTerminal", c.id).catch(() => {});
    delete termMap[c.id];
    if (activeId === c.id) { activeId = comps.length ? comps[0].id : null; switchTab(activeId); }
    await saveAllConfig();
  }, "delTip");
  btns.append(bToggle, bRe, bTerm, bEdit, bDel);

  const en = document.createElement("label"); en.className = "chk";
  const enCk = document.createElement("input"); enCk.type = "checkbox";
  enCk.checked = !!c.enabled;
  enCk.addEventListener("change", () => {
    c.enabled = enCk.checked;
    saveAllConfig().then(ok => { if (!ok) c.enabled = !enCk.checked; renderCards(); });
  });
  en.append(enCk, document.createTextNode(t("enabledTag")));
  btns.append(en);

  card.append(row1, info, btns);
  return card;
}

function renderTabs() {
  tabsEl.textContent = "";
  for (const c of comps) {
    const st = states[c.id] || { status: "stopped" };
    const b = document.createElement("button");
    const dot = document.createElement("span"); dot.className = "dot";
    dot.style.background = statusColor(st.status);
    b.append(dot, document.createTextNode(c.name || c.id));
    if (c.id === activeId) b.classList.add("active");
    b.addEventListener("click", () => switchTab(c.id));
    tabsEl.append(b);
  }
}

// ---- 日志 / 内嵌终端 ----
function getMode(id) { return modeMap[id] || "term"; }

function applyMode() {
  const m = getMode(activeId);
  $("log").style.display = (m === "log") ? "block" : "none";
  $("termwrap").classList.toggle("show", m === "term");
  $("mode-term").classList.toggle("active", m === "term");
  $("mode-log").classList.toggle("active", m === "log");
  $("autoscroll-wrap").style.visibility = (m === "log") ? "visible" : "hidden";
  $("btn-clear").style.visibility = (m === "log") ? "visible" : "hidden";
  $("loghint").textContent = (m === "term")
    ? (lang === "en" ? "Interactive cmd terminal (type commands here)" : "交互式 cmd 终端（可直接敲命令）")
    : t("loghint");
  if (m === "term" && activeId) showTerm(activeId);
}

function showTerm(id) {
  if (!termMap[id]) {
    const term = new window.Terminal({
      cursorBlink: true, fontSize: 13, fontFamily: 'Consolas, "Cascadia Mono", monospace',
      theme: { background: "#0f172a", foreground: "#e2e8f0", cursor: "#38bdf8" },
      scrollback: 5000,
    });
    const fit = new window.FitAddon.FitAddon();
    term.loadAddon(fit);
    term.open($("term"));
    term.onData((d) => call("WriteTerminal", id, d).catch(err => toast(t("opFail") + ": " + err, true)));
    term.onResize(({ cols, rows }) => { call("ResizeTerminal", id, cols, rows).catch(() => {}); });
    termMap[id] = { term, fit };
    safe(async () => {
      const backlog = await call("EnsureTerminal", id);
      if (backlog) term.write(backlog);
      term.focus();
      setTimeout(() => { try { fit.fit(); } catch {} }, 50);
    }, "opFail");
  } else {
    try { termMap[id].fit.fit(); } catch {}
    termMap[id].term.focus();
  }
}

$("mode-term").addEventListener("click", () => { modeMap[activeId] = "term"; applyMode(); });
$("mode-log").addEventListener("click", () => { modeMap[activeId] = "log"; applyMode(); });
window.addEventListener("resize", () => {
  if (activeId && getMode(activeId) === "term" && termMap[activeId]) {
    try { termMap[activeId].fit.fit(); } catch {}
  }
});

function switchTab(id) {
  activeId = id;
  renderTabs();
  logEl.textContent = "";
  if (!id) { applyMode(); return; }
  if (getMode(id) === "log") {
    safe(async () => {
      const backlog = await call("GetLogBacklog", id);
      for (const line of backlog) appendLog(line.ts, line.text);
    }, "readFail");
  }
  applyMode();
}
function appendLog(ts, text) {
  const line = document.createElement("span");
  const tsEl = document.createElement("span"); tsEl.className = "ts"; tsEl.textContent = ts;
  const body = document.createElement("span"); body.textContent = text;
  line.append(tsEl, body, document.createTextNode("\n"));
  logEl.append(line);
  while (logEl.childNodes.length > 5000) logEl.removeChild(logEl.firstChild);
  if ($("autoscroll").checked) logEl.scrollTop = logEl.scrollHeight;
}

// ---- 动作 ----
async function act(method, id) {
  const r = await safe(() => call(method, id), "opFail");
  if (r !== null) toast(typeof r === "string" ? r : "OK");
  pollStatus();
}

// ---- 状态轮询（事件推送为主，轮询兜底） ----
async function pollStatus() {
  try {
    const rows = await call("GetStatus");
    states = {};
    for (const row of rows) states[row.id] = row;
    if (cfgReady) { renderCards(); renderTabs(); }
  } catch { /* 未就绪时静默 */ }
}

// ---- 编辑弹窗（★新增流程：先弹窗、保存时才入库，杜绝"点了没反应"） ----
function openModal(id) {
  editingId = id;
  const c = comps.find(x => x.id === id) || draftNew;
  if (!c) return;
  $("f-name").value = c.name || "";
  $("f-group").value = c.group || "";
  $("f-shell").value = (c.shell || "cmd").toLowerCase();
  $("f-exe").value = c.exe || "";
  $("f-args").value = c.args || "";
  $("f-workdir").value = c.workDir || "";
  $("f-env").value = (c.env || []).join("\n");
  $("f-enabled").checked = !!c.enabled;
  $("f-autorestart").checked = !!c.autoRestart;
  $("f-del").style.display = comps.some(x => x.id === id) ? "" : "none"; // 草稿没有"删除"
  $("modal").classList.add("show");
}
function closeModal() { $("modal").classList.remove("show"); editingId = null; }

async function saveAllConfig() {
  const r = await safe(() => call("SaveConfig", { components: comps }), "saveFail");
  if (r === null) return false;
  toast(r || t("cfgSaved"));
  const cfg = await safe(() => call("GetConfig"), "readFail");
  if (cfg) {
    comps = cfg.components || [];
    if (!comps.some(c => c.id === activeId)) {
      activeId = comps.length ? comps[0].id : null;
      switchTab(activeId);
    }
    renderCards(); renderTabs();
  }
  return true;
}

// ---- 事件绑定 ----
$("f-cancel").addEventListener("click", closeModal);
$("f-save").addEventListener("click", async () => {
  let c = comps.find(x => x.id === editingId) || draftNew;
  if (!c) { closeModal(); return; }
  c.name = $("f-name").value.trim() || c.id;
  c.group = $("f-group").value.trim();
  c.shell = $("f-shell").value;
  c.exe = $("f-exe").value.trim();
  c.args = $("f-args").value;
  c.workDir = $("f-workdir").value.trim();
  c.env = $("f-env").value.split("\n").map(s => s.trim()).filter(s => s && s.includes("="));
  c.enabled = $("f-enabled").checked;
  c.autoRestart = $("f-autorestart").checked;
  if (!comps.some(x => x.id === c.id)) comps.push(c); // 新配置入库
  draftNew = null;
  closeModal();
  await saveAllConfig();
});
$("f-del").addEventListener("click", async () => {
  const c = comps.find(x => x.id === editingId);
  if (!c) { draftNew = null; closeModal(); return; }
  if (!await askConfirm(t("delAsk1") + (c.name || c.id) + t("delAsk2"))) return;
  comps = comps.filter(x => x.id !== editingId);
  call("StopTerminal", editingId).catch(() => {});
  delete termMap[editingId];
  if (activeId === editingId) { activeId = comps.length ? comps[0].id : null; switchTab(activeId); }
  closeModal();
  await saveAllConfig();
});
$("btn-add").addEventListener("click", () => {
  dbg("btn-add clicked, draftNew created");
  // ★不再预保存：直接弹出编辑窗，点「保存」才创建（点取消则丢弃）
  draftNew = { id: "comp-" + Date.now(), name: t("addNew"), group: "Custom",
               enabled: false, exe: "", args: "", workDir: "", env: [], shell: "cmd" };
  openModal(draftNew.id);
  dbg("edit modal shown");
});
$("btn-startall").addEventListener("click", async () => {
  toast(t("startingAll"));
  const r = await safe(() => call("StartAll"), "opFail");
  if (r !== null) toast(r);
  pollStatus();
});
$("btn-stopall").addEventListener("click", async () => {
  const r = await safe(() => call("StopAll"), "opFail");
  if (r !== null) toast(r);
  pollStatus();
});
$("btn-clear").addEventListener("click", () => { logEl.textContent = ""; });

// ---- 启动 ----
(async () => {
  const cfg = await safe(() => call("GetConfig"), "readFail");
  if (!cfg) return;
  comps = cfg.components || [];
  cfgReady = true;
  dbg("init: config loaded, " + comps.length + " comps, lang=" + lang);
  applyI18n();
  const p = await safe(() => call("GetConfigPath"), "");
  const bi = await safe(() => call("GetBuildInfo"), "");
  if (p) $("cfgpath").textContent = t("cfgPrefix") + p + (bi ? "  ·  build " + bi : "");
  if (!activeId && comps.length) activeId = comps[0].id;
  switchTab(activeId);
  await pollStatus();
  setInterval(pollStatus, 2000);

  dbg("init: UI ready, events bound");
  window.runtime.EventsOn("comp:log", (id, line) => {
    if (id === activeId) appendLog(line.ts, line.text);
  });
  window.runtime.EventsOn("comp:status", (row) => {
    states[row.id] = row;
    renderCards(); renderTabs();
  });
})();
