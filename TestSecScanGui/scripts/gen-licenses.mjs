#!/usr/bin/env node
/**
 * scripts/gen-licenses.mjs —— 开源许可清单生成器（2026-09-17 新增）
 *
 * 用途：扫描**整个 TestSecScan 系统**用到的第三方组件，生成 GUI「关于 → 开源许可清单」
 * 展示所需的数据文件 `html/licenses.data.js`。
 *
 * 扫描范围（与产品实际分发/部署形态对齐）：
 *   1. frontend —— TestSecScanGui 的 npm 依赖（含 Electron 主进程依赖）+ Electron/Chromium/Node.js 运行时；
 *   2. controller —— TestSecController 的 Go 模块（go list -m all，含 indirect）；
 *   3. scannode  —— TestSecScanClient 的 Go 模块；
 *   4. aiagent   —— TestSecScanAiAgent 的 Go 模块 + 编译进 tsaudit.wasm 的 tree-sitter 运行时/语法包；
 *   5. vulnservice —— TestSecVulnService 的 Go 模块（POC 商店/反连平台，服务端组件）。
 *
 * 为什么用"生成 + 提交产物"而不是运行时扫描：
 *   - GUI 打包后是 asar，控制器/节点的 go.mod 与 Go 模块缓存**都不在用户机器上**（它们是分别部署的
 *     独立二进制），运行时无从枚举；
 *   - 因此清单必须在**构建期**生成并随 GUI 分发（`html/**` 已在 electron-builder 的 files 白名单内）。
 *
 * 本脚本只读源码/依赖元数据，不联网（Go 模块信息取自本地模块缓存）。
 *
 * 用法：`node scripts/gen-licenses.mjs`（或 `npm run licenses:gen`）
 * 产物：`html/licenses.data.js`（`window.__LICENSE_DATA__ = {...}`）
 */

import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { execFileSync } from 'node:child_process';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const GUI_ROOT = path.resolve(__dirname, '..');
const SYS_ROOT = path.resolve(GUI_ROOT, '..'); // TestSecScan 工作区根
const OUT_FILE = path.join(GUI_ROOT, 'html', 'licenses.data.js');

// ─────────────────────────────────────────────────────────────
// 通用工具
// ─────────────────────────────────────────────────────────────
const read = (p) => {
    try { return fs.readFileSync(p, 'utf8'); } catch { return ''; }
};
const readJSON = (p) => {
    try { return JSON.parse(read(p)); } catch { return null; }
};
const exists = (p) => { try { return fs.existsSync(p); } catch { return false; } };

/** 在目录里找许可正文文件（LICENSE / LICENSE.md / COPYING / NOTICE…，取第一个命中的） */
function findLicenseFile(dir) {
    if (!exists(dir)) return '';
    let names = [];
    try { names = fs.readdirSync(dir); } catch { return ''; }
    const hit = names.find((n) => /^(LICEN[CS]E|COPYING|NOTICE)(\.(md|txt|html))?$/i.test(n));
    return hit ? path.join(dir, hit) : '';
}

/**
 * classifyLicense —— 从许可正文里识别 SPDX 标识。
 *
 * 判定顺序有两个坑（都踩过，写在这里避免复发）：
 *  1. **MPL-2.0 的正文字里会引用 GPL**（第 1.12 条定义里写着 "GNU General Public License, Version 2.0"），
 *     若先判 GPL，`go-sql-driver/mysql`、`hashicorp/golang-lru` 这类 MPL 组件会被误标成 GPL-3.0
 *     ——把 MPL 说成 GPL 是**严重的许可误述**，故 MPL 必须先判；
 *  2. 同理 LGPL/AGPL 文本里也含 "GNU General Public License"，故顺序为 AGPL → LGPL → GPL。
 * 另外 GPL 家族改用**标题行形态**匹配（`GPL` 换行后紧跟 `Version N`），以区分上述正文引用。
 */
function classifyLicense(text) {
    const t = (text || '').replace(/\r\n/g, '\n').slice(0, 8000);
    if (!t.trim()) return '';
    const head = t.slice(0, 600); // 标题区：绝大多数许可的标题行就在文件开头
    const has = (re, s = t) => re.test(s);

    // ① 标题区优先
    if (has(/Mozilla Public License,?\s*Version 2\.0/i, head)) return 'MPL-2.0';
    if (has(/GNU AFFERO GENERAL PUBLIC LICENSE/i, head) && has(/Version\s*3/i, head)) return 'AGPL-3.0';
    if (has(/GNU LESSER GENERAL PUBLIC LICENSE/i, head)) return has(/Version\s*3/i, head) ? 'LGPL-3.0' : 'LGPL-2.1';
    if (has(/GNU GENERAL PUBLIC LICENSE/i, head) && has(/Version\s*3/i, head)) return 'GPL-3.0';
    if (has(/GNU GENERAL PUBLIC LICENSE/i, head) && has(/Version\s*2/i, head)) return 'GPL-2.0';
    if (has(/Apache License/i, head) && has(/Version 2\.0/i, head)) return 'Apache-2.0';
    if (has(/ISC License/i, head)) return 'ISC';
    if (has(/Boost Software License/i, head)) return 'BSL-1.0';
    if (has(/zlib License/i, head)) return 'Zlib';

    // ② 全文兜底
    if (has(/Licensed under the Apache License, Version 2\.0/i)) return 'Apache-2.0';
    if (has(/Mozilla Public License,?\s*Version 2\.0/i)) return 'MPL-2.0';
    if (has(/GNU AFFERO GENERAL PUBLIC LICENSE\s*\n+\s*Version\s*3/i)) return 'AGPL-3.0';
    if (has(/GNU LESSER GENERAL PUBLIC LICENSE\s*\n+\s*Version\s*3/i)) return 'LGPL-3.0';
    if (has(/GNU LESSER GENERAL PUBLIC LICENSE\s*\n+\s*Version\s*2/i)) return 'LGPL-2.1';
    if (has(/GNU GENERAL PUBLIC LICENSE\s*\n+\s*Version\s*3/i)) return 'GPL-3.0';
    if (has(/GNU GENERAL PUBLIC LICENSE\s*\n+\s*Version\s*2/i)) return 'GPL-2.0';
    if (has(/Redistribution and use in source and binary forms/i)) {
        // BSD 三条款含 "Neither the name" 条款；二条款没有
        return has(/Neither the name/i) ? 'BSD-3-Clause' : 'BSD-2-Clause';
    }
    if (has(/ISC License/i) || has(/Permission to use, copy, modify, and(\/or)? distribute this software for any purpose/i)) return 'ISC';
    if (has(/Permission is hereby granted, free of charge, to any person obtaining a copy/i)) return 'MIT';
    if (has(/This is free and unencumbered software released into the public domain/i)) return 'Unlicense';
    if (has(/Creative Commons Legal Code|CC0 1\.0 Universal/i)) return 'CC0-1.0';
    if (has(/Boost Software License - Version 1\.0/i)) return 'BSL-1.0';
    if (has(/zlib License|altered source versions must be plainly marked/i)) return 'Zlib';
    if (has(/Python Software Foundation License|PSF LICENSE AGREEMENT/i)) return 'PSF-2.0';
    if (has(/The Universal Permissive License/i)) return 'UPL-1.0';
    return '';
}

/** 规范化 npm 的 license 字段：字符串 / {type} / SPDX 表达式 */
function npmLicenseField(pkg) {
    const raw = pkg?.license ?? pkg?.licenses;
    if (!raw) return '';
    if (typeof raw === 'string') return raw.trim();
    if (Array.isArray(raw)) return raw.map((x) => (typeof x === 'string' ? x : x?.type)).filter(Boolean).join(' OR ');
    if (typeof raw === 'object' && raw.type) return String(raw.type);
    return '';
}

/** 许可正文去重（同文本只保留一份，多个组件共用） */
const licenseTexts = new Map(); // spdxKey → { id, text, sha1 }
function registerLicense(id, text) {
    const norm = (text || '').replace(/\r\n/g, '\n').trim();
    if (!norm) return '';
    const key = norm.length > 4000 ? crypto.createHash('sha1').update(norm).digest('hex') : norm;
    const existing = licenseTexts.get(key);
    if (existing) return existing.id;
    let spdx = (id || '').trim();
    if (!spdx || /^see|unknown|unlicensed$/i.test(spdx)) spdx = classifyLicense(norm) || '其他（正文见下）';
    // 同一 SPDX 已有正文时不重复收录，仅返回该标识（正文只保留首个同标识样本）
    for (const v of licenseTexts.values()) if (v.id === spdx) return spdx;
    licenseTexts.set(key, { id: spdx, text: norm });
    return spdx;
}

// ─────────────────────────────────────────────────────────────
// 1. npm（前端 / Electron 主进程）
// ─────────────────────────────────────────────────────────────
/** 递归收集 node_modules 下的真实包目录（跳过 .bin / .cache 等点目录） */
function collectNpmPackages(dir, out) {
    if (!exists(dir)) return;
    let names = [];
    try { names = fs.readdirSync(dir); } catch { return; }
    for (const name of names) {
        if (name.startsWith('.')) continue;
        const full = path.join(dir, name);
        let st; try { st = fs.statSync(full); } catch { continue; }
        if (!st.isDirectory()) continue;
        if (name.startsWith('@')) {
            collectNpmPackages(full, out); // scope 目录：下钻一层
            continue;
        }
        const pkgJson = readJSON(path.join(full, 'package.json'));
        if (pkgJson && pkgJson.name) out.set(pkgJson.name, { dir: full, pkg: pkgJson });
        // 嵌套 node_modules（版本冲突时的真实依赖）
        collectNpmPackages(path.join(full, 'node_modules'), out);
    }
}

/** 从生产依赖出发做可达性分析：可达 = 随产品分发（prod），其余为构建期依赖（dev） */
function npmProdSet(rootPkg, installed) {
    const prod = new Set();
    const queue = [
        ...Object.keys(rootPkg.dependencies || {}),
        ...Object.keys(rootPkg.optionalDependencies || {}),
    ];
    while (queue.length) {
        const name = queue.shift();
        if (!name || prod.has(name)) continue;
        prod.add(name);
        const node = installed.get(name);
        const deps = {
            ...(node?.pkg?.dependencies || {}),
            ...(node?.pkg?.optionalDependencies || {}),
            ...(node?.pkg?.peerDependencies || {}),
        };
        for (const d of Object.keys(deps)) if (!prod.has(d)) queue.push(d);
    }
    return prod;
}

function scanNpm() {
    const rootPkg = readJSON(path.join(GUI_ROOT, 'package.json')) || {};
    const installed = new Map();
    collectNpmPackages(path.join(GUI_ROOT, 'node_modules'), installed);
    const prod = npmProdSet(rootPkg, installed);

    // Electron/Chromium/Node 单列（它们是随 GUI 分发的运行时，不是普通 npm 依赖）
    const runtime = [];
    const electronDir = path.join(GUI_ROOT, 'node_modules', 'electron', 'dist');
    const electronVer = read(path.join(electronDir, 'version')).trim() || (installed.get('electron')?.pkg?.version ?? '');
    if (electronVer) {
        runtime.push({
            name: 'Electron', version: electronVer, license: 'MIT',
            url: 'https://github.com/electron/electron', note: { cn: '桌面运行时（主进程/渲染进程宿主）', en: 'Desktop runtime (main/renderer host)' }, prod: true,
        });
    }
    runtime.push({
        name: 'Chromium（Electron 内置）', version: '', license: 'BSD-3-Clause 及第三方许可',
        url: 'https://www.chromium.org/', note: { cn: '完整第三方许可正文随 Electron 分发：node_modules/electron/dist/LICENSES.chromium.html', en: 'Full third-party notices ship with Electron: node_modules/electron/dist/LICENSES.chromium.html' }, prod: true,
    });
    runtime.push({
        name: 'Node.js（Electron 内置）', version: '', license: 'MIT',
        url: 'https://nodejs.org/', note: { cn: '主进程/预加载脚本运行时', en: 'Main process / preload runtime' }, prod: true,
    });

    const entries = [];
    for (const [name, { dir, pkg }] of installed) {
        const declared = npmLicenseField(pkg);
        const licFile = findLicenseFile(dir);
        const text = licFile ? read(licFile) : '';
        const id = registerLicense(declared || classifyLicense(text), text);
        entries.push({
            name,
            version: pkg.version || '',
            license: (declared || id || '未声明').trim(),
            url: typeof pkg.homepage === 'string' ? pkg.homepage : (repoUrl(pkg) || ''),
            prod: prod.has(name),
        });
    }
    entries.sort(byName);
    return { runtime, entries, prodCount: entries.filter((e) => e.prod).length };
}

function repoUrl(pkg) {
    const r = pkg?.repository;
    if (!r) return '';
    const url = typeof r === 'string' ? r : r.url || '';
    return String(url).replace(/^git\+/, '').replace(/\.git$/, '');
}
const byName = (a, b) => a.name.localeCompare(b.name);

// ─────────────────────────────────────────────────────────────
// 2. Go 模块（控制器 / 扫描节点 / AiAgent / 漏洞服务）
// ─────────────────────────────────────────────────────────────

/** 解析 `go list -m -json all` 的**连续 JSON 流**（逐对象解码，不用整体 JSON.parse） */
function parseJSONStream(s) {
    const out = [];
    let i = 0;
    while (i < s.length) {
        while (i < s.length && /\s/.test(s[i])) i++;
        if (i >= s.length) break;
        // 大括号配平（尊重字符串与转义）
        let depth = 0, inStr = false, esc = false, start = i;
        for (; i < s.length; i++) {
            const c = s[i];
            if (inStr) {
                if (esc) esc = false;
                else if (c === '\\') esc = true;
                else if (c === '"') inStr = false;
                continue;
            }
            if (c === '"') inStr = true;
            else if (c === '{') depth++;
            else if (c === '}') { depth--; if (depth === 0) { i++; break; } }
        }
        try { out.push(JSON.parse(s.slice(start, i))); } catch { /* 跳过异常片段 */ }
    }
    return out;
}

function goModules(modDir) {
    const out = execFileSync('go', ['list', '-m', '-json', 'all'], {
        cwd: modDir,
        env: { ...process.env, GOWORK: 'off' },
        encoding: 'utf8',
        maxBuffer: 128 * 1024 * 1024,
    });
    return parseJSONStream(out);
}

// GOMODCACHE：`go list -m -json all` 对**未被本次构建用到**的模块（间接依赖的测试依赖等）
// 不返回 Dir，只能按模块缓存的目录规则自己算路径（Go 的大小写转义：大写字母 → `!` + 小写）。
let _goModCache = '';
function goModCache() {
    if (_goModCache) return _goModCache;
    try {
        _goModCache = execFileSync('go', ['env', 'GOMODCACHE'], { encoding: 'utf8' }).trim();
    } catch { _goModCache = ''; }
    return _goModCache;
}
function escapeModulePath(p) {
    return String(p).replace(/[A-Z]/g, (c) => '!' + c.toLowerCase());
}
function moduleCacheDir(modPath, version) {
    const mc = goModCache();
    if (!mc || !version) return '';
    return path.join(mc, `${escapeModulePath(modPath)}@${version}`);
}

/**
 * 极少数模块既不在本地缓存、`go list` 也不给 Dir（多为"依赖的测试依赖"）。
 * 这些按**已知上游许可**补齐，避免清单里出现含糊的"未声明"误导读者；
 * 表里没有的一律标 `未识别（见上游仓库）`，宁可不写也不猜。
 */
const KNOWN_MODULE_LICENSES = {
    'github.com/yuin/goldmark': 'MIT',
    'github.com/tidwall/match': 'MIT',
    'github.com/tidwall/pretty': 'MIT',
    'github.com/samber/lo': 'MIT',
    'go.yaml.in/yaml/v3': 'MIT',
    'golang.org/x/telemetry': 'BSD-3-Clause',
    'golang.org/x/mod': 'BSD-3-Clause',
    'golang.org/x/term': 'BSD-3-Clause',
    'golang.org/x/crypto': 'BSD-3-Clause',
    'golang.org/x/sync': 'BSD-3-Clause',
    'golang.org/x/text': 'BSD-3-Clause',
    'golang.org/x/tools': 'BSD-3-Clause',
    'golang.org/x/net': 'BSD-3-Clause',
    'github.com/golang/protobuf': 'BSD-3-Clause',
    'github.com/google/go-cmp': 'BSD-3-Clause',
    'google.golang.org/protobuf': 'BSD-3-Clause',
};

function scanGoModule(dirName, labelCn, labelEn) {
    const modDir = path.join(SYS_ROOT, dirName);
    const entries = [];
    const seen = new Set();
    let err = '';
    try {
        for (const m of goModules(modDir)) {
            if (!m || !m.Path) continue;
            if (m.Main) continue; // 本项目自身不算第三方
            const target = m.Replace || m;
            const name = target.Path || m.Path;
            const version = target.Version || m.Version || '';
            const key = `${name}@${version}`;
            if (seen.has(key)) continue;
            seen.add(key);

            // 许可正文来源：① go list 给的 Dir；② 模块缓存路径（大小写转义后）
            let licFile = findLicenseFile(target.Dir || m.Dir || '');
            if (!licFile) licFile = findLicenseFile(moduleCacheDir(name, version));
            const text = licFile ? read(licFile) : '';
            let id = classifyLicense(text);
            if (!id) id = KNOWN_MODULE_LICENSES[name] || (text ? '其他（正文见下）' : '未识别（见上游仓库）');
            registerLicense(id, text);
            entries.push({
                name, version,
                license: id,
                url: name.startsWith('github.com/') || name.includes('.') ? `https://${name.split('/').slice(0, 3).join('/')}` : '',
                prod: !m.Indirect,
            });
        }
    } catch (e) {
        err = String(e.message || e);
    }
    entries.sort(byName);
    return {
        id: dirName, entries, err,
        group: { cn: labelCn, en: labelEn },
        prodCount: entries.filter((e) => e.prod).length,
    };
}

// ─────────────────────────────────────────────────────────────
// 3. AiAgent 编译进 tsaudit.wasm 的 tree-sitter（第三方源码，随 wasm 分发）
// ─────────────────────────────────────────────────────────────
function scanTreeSitter() {
    const assetsDir = path.join(SYS_ROOT, 'TestSecScanAiAgent', 'aiAgent', 'codeaudit', 'wasmassets', 'assets');
    const cacheDir = path.join(SYS_ROOT, 'TestSecScanAiAgent', 'tools', 'ts-src-cache');
    const manifest = readJSON(path.join(assetsDir, 'manifest.json')) || {};
    const entries = [];
    const seen = new Set();
    const push = (name, version, dirName) => {
        const key = `${name}@${version}`;
        if (seen.has(key)) return; // manifest 里 typescript/tsx 可能共用同一 tag，避免重复条目
        seen.add(key);
        const base = path.join(cacheDir, dirName);
        let licDir = base;
        if (!findLicenseFile(licDir) && exists(base)) {
            // 解包目录里通常还嵌一层 <repo>-<ver>
            for (const sub of fs.readdirSync(base)) {
                const cand = path.join(base, sub);
                if (exists(cand) && fs.statSync(cand).isDirectory() && findLicenseFile(cand)) { licDir = cand; break; }
            }
        }
        const licFile = findLicenseFile(licDir);
        const text = licFile ? read(licFile) : '';
        const id = classifyLicense(text) || (text ? '其他（正文见下）' : 'MIT');
        registerLicense(id, text);
        entries.push({
            name, version, license: id,
            url: `https://github.com/tree-sitter/${name}`,
            note: { cn: '编译进 tsaudit.wasm（代码审计语法解析）', en: 'Compiled into tsaudit.wasm (code-audit parsing)' },
            prod: true,
        });
    };

    const coreTag = String(manifest.treeSitterTag || '').replace(/^v/, '');
    if (coreTag) {
        let coreDir = `tree-sitter-v${coreTag}`;
        if (!exists(path.join(cacheDir, coreDir))) coreDir = 'tree-sitter';
        push('tree-sitter', coreTag, coreDir);
    }
    for (const lang of manifest.languages || []) {
        const ver = String(lang.tag || '').replace(/^v/, '');
        push(lang.repo, ver, `${lang.repo}-${lang.tag}`);
    }
    entries.sort(byName);
    return entries;
}

/** 本地时间戳 YYYY-MM-DD HH:mm:ss（清单页展示用；勿改回 toISOString——UTC 会显示成前一天） */
function localStamp(d = new Date()) {
    const pad = (n) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} `
        + `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

// ─────────────────────────────────────────────────────────────
// 主流程
// ─────────────────────────────────────────────────────────────
function main() {
    const npm = scanNpm();

    const goGroups = [
        scanGoModule('TestSecController', '控制器（TestSecController）', 'Controller (TestSecController)'),
        scanGoModule('TestSecScanClient', '扫描节点（TestSecScanClient）', 'Scan node (TestSecScanClient)'),
        scanGoModule('TestSecScanAiAgent', 'AI 渗透代理（TestSecScanAiAgent）', 'AI pentest agent (TestSecScanAiAgent)'),
        scanGoModule('TestSecVulnService', '漏洞服务（TestSecVulnService：POC 商店 / 反连平台）', 'Vuln service (TestSecVulnService: POC store / OOB platform)'),
    ];

    const groups = [
        {
            id: 'frontend',
            name: { cn: '前端（GUI）', en: 'Frontend (GUI)' },
            note: {
                cn: 'TestSecScanGui：Vue 3 渲染层 + Electron 主进程/预加载（npm 依赖与 Electron 运行时）。',
                en: 'TestSecScanGui: Vue 3 renderer + Electron main/preload (npm deps and Electron runtime).',
            },
            entries: [...npm.runtime, ...npm.entries],
        },
    ];
    for (const g of goGroups) {
        groups.push({
            id: g.id,
            name: g.group,
            note: {
                cn: `Go 模块依赖（go list -m all，含 indirect）。${g.err ? '⚠ 本次扫描失败：' + g.err : ''}`,
                en: `Go module dependencies (go list -m all, incl. indirect).${g.err ? ' ⚠ scan failed: ' + g.err : ''}`,
            },
            entries: g.entries,
        });
    }
    groups.push({
        id: 'aiagent-wasm',
        name: { cn: 'AI 代码审计 WASM（tree-sitter）', en: 'AI code-audit WASM (tree-sitter)' },
        note: {
            cn: 'tree-sitter 运行时与语法包，编译进 tsaudit.wasm 随 AiAgent 分发（源码取自 tools/ts-src-cache）。',
            en: 'tree-sitter runtime and grammars compiled into tsaudit.wasm shipped with AiAgent (sources from tools/ts-src-cache).',
        },
        entries: scanTreeSitter(),
    });
    groups.push({
        id: 'gostd',
        name: { cn: 'Go 运行库', en: 'Go runtime library' },
        note: { cn: 'Go 标准库随各 Go 二进制（控制器/节点/AiAgent/漏洞服务）静态编译分发。', en: 'The Go standard library is statically compiled into every Go binary.' },
        entries: [{ name: 'Go 标准库（stdlib）', version: '', license: 'BSD-3-Clause', url: 'https://go.dev/', prod: true }],
    });

    const licenses = [...licenseTexts.values()]
        .map((l) => ({ id: l.id, text: l.text }))
        .sort((a, b) => a.id.localeCompare(b.id));

    const data = {
        // 用**本地时间**（不是 UTC）：清单页给人看，ISO(UTC) 在 UTC+8 会显示成"昨天"（用户实测观感 bug）
        generated: localStamp(),
        appVersion: readJSON(path.join(GUI_ROOT, 'package.json'))?.version || '',
        groups,
        licenses,
        totals: {
            entries: groups.reduce((n, g) => n + g.entries.length, 0),
            prod: groups.reduce((n, g) => n + g.entries.filter((e) => e.prod).length, 0),
            licenses: licenses.length,
        },
    };

    fs.mkdirSync(path.dirname(OUT_FILE), { recursive: true });
    fs.writeFileSync(OUT_FILE,
        '// 本文件由 TestSecScanGui/scripts/gen-licenses.mjs 生成，请勿手工编辑。\n' +
        '// 重新生成：`npm run licenses:gen`（GUI 目录）\n' +
        'window.__LICENSE_DATA__ = ' + JSON.stringify(data, null, 1) + ';\n',
        'utf8');

    const kb = Math.round(fs.statSync(OUT_FILE).size / 1024);
    console.log(`[licenses] 已生成 ${path.relative(SYS_ROOT, OUT_FILE)}（${kb} KB）`);
    for (const g of groups) {
        console.log(`  - ${g.name.cn}: ${g.entries.length} 项（生产 ${g.entries.filter((e) => e.prod).length}）`);
    }
    console.log(`  - 许可正文: ${licenses.length} 份；合计 ${data.totals.entries} 项（生产 ${data.totals.prod}）`);
}

main();
