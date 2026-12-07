/**
 * 插件目录内容指纹（纯逻辑，不依赖 Electron）
 *
 * 用途（2026-09-28 新增）：GUI 启动对账**不再上报"已加载插件清单"**，而是直接枚举插件
 * 目录一级子目录、按内容算指纹上报——每个子目录 = 一个插件。理由：
 *   · 已加载清单依赖 manifest 校验与渲染层加载成功；插件页白屏/加载失败时该插件**不出现在
 *     清单里**，控制器于是把它当"GUI 没有"反复重推，也对账不出"内容陈旧"；
 *   · 目录指纹不依赖任何加载结果：目录在就算存在、内容变了就算漂移，与运行状态彻底解耦。
 *
 * 算法与 Go 侧 `dispatch/PluginHashSync.go::pluginDirHash`（控制器）和
 * `TestSecScanClient/scanFun/PluginHash.go::pluginDirHash`（扫描节点）**逐字镜像**：
 *   1. 只统计普通文件（跳过符号链接等非常规条目；空目录不参与表示）；
 *   2. 每文件 sha256(内容)；
 *   3. 条目 = relPath（/ 分隔） + 0x00 + 文件hash(hex) + 0x00；
 *   4. 条目按 relPath **字节序**排序后拼接，再 sha256 取前 16 字节 hex（32 字符）。
 * 排序的初衷：同一组文件在不同文件系统/遍历顺序下指纹必须相同，否则会无限误判重发。
 * 逐字节比较（Buffer.compare）而非 JS 字符串比较：非 ASCII 路径在 UTF-16 码元序与
 * UTF-8 字节序下可能不同，跨语言对账必须按字节。
 *
 * 排除项（两侧必须一致，否则指纹永远对不上）：
 *   - 根级 plugin.json      安装器/重打包**生成**的 manifest，控制器侧 build/ 里没有对应文件；
 *   - 根级 plugin.config.json  插件自身配置，走独立下发通道，改配置不算包内容变化；
 *   - 任意层级的 sig.json      签名元数据，重签名不算内容变化（2026-11-12 三端同步）；
 *   - 根级 data/            运行时状态/日志/结果目录（GUI 侧多为节点回传的临时产物）。
 */

import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';

/** 不参与指纹的根级条目（相对路径，/ 分隔） */
const EXCLUDED_ROOT_FILES = new Set(['plugin.json', 'plugin.config.json']);
/** 不参与指纹的根级目录（前缀匹配） */
const EXCLUDED_ROOT_DIRS = ['data/'];

/** 单文件 sha256（十六进制小写） */
function fileSha256(file: string): string {
  return createHash('sha256').update(fs.readFileSync(file)).digest('hex');
}

/**
 * 计算单个插件目录的内容指纹
 * @param root 插件目录绝对路径
 * @returns 32 位 hex 指纹；目录不存在或**无有效文件**时返回 ''
 */
export function pluginDirFingerprint(root: string): string {
  if (typeof root !== 'string' || root.length === 0) return '';
  let stat: fs.Stats;
  try {
    stat = fs.statSync(root);
  } catch {
    return ''; // 目录不存在视为"无内容"（调用方按缺失处理）
  }
  if (!stat.isDirectory()) return '';

  const entries: Array<{ rel: string; sum: string }> = [];
  const walk = (dir: string, relDir: string): void => {
    let dirents: fs.Dirent[];
    try {
      dirents = fs.readdirSync(dir, { withFileTypes: true });
    } catch {
      return; // 单个子目录读不了不阻塞整体（与 Go 侧 WalkDir 的目录级错误语义对齐）
    }
    for (const d of dirents) {
      const rel = relDir ? relDir + '/' + d.name : d.name;
      if (relDir === '') {
        if (EXCLUDED_ROOT_FILES.has(rel)) continue;
        if (EXCLUDED_ROOT_DIRS.some((p) => rel === p.slice(0, -1))) continue;
      }
      const full = path.join(dir, d.name);
      if (d.isDirectory()) {
        walk(full, rel);
      } else if (d.isFile()) {
        // 签名元数据不参与指纹（2026-11-12，与控制器/节点两侧镜像同步）：一键签名重写
        // sig.json 不算"插件内容变化"（见 dispatch/PluginHashSync.go 同名排除注释）
        if (d.name.toLowerCase() === 'sig.json') continue;
        let sum = '';
        try {
          sum = fileSha256(full);
        } catch {
          continue; // 读不了的文件跳过（权限/占用），不把整轮对账拖挂
        }
        entries.push({ rel, sum });
      }
      // 符号链接等非常规条目直接跳过（与 Go 侧 !d.Type().IsRegular() 同语义）
    }
  };
  walk(root, '');

  if (entries.length === 0) return '';
  entries.sort((a, b) => Buffer.compare(Buffer.from(a.rel, 'utf-8'), Buffer.from(b.rel, 'utf-8')));
  const h = createHash('sha256');
  for (const e of entries) {
    h.update(e.rel, 'utf-8');
    h.update(Buffer.from([0]));
    h.update(e.sum, 'utf-8');
    h.update(Buffer.from([0]));
  }
  return h.digest('hex').slice(0, 32);
}

/**
 * 扫描插件根目录，返回 { uuid: 指纹 } 映射
 * @param root 插件根目录（dev = 仓库 plugins/，打包 = resources/plugins）
 */
export function scanPluginFingerprints(root: string): Record<string, string> {
  const out: Record<string, string> = {};
  if (typeof root !== 'string' || root.length === 0) return out;
  let dirents: fs.Dirent[];
  try {
    dirents = fs.readdirSync(root, { withFileTypes: true });
  } catch {
    return out;
  }
  for (const d of dirents) {
    if (!d.isDirectory()) continue;
    if (d.name.startsWith('.')) continue; // .reconcile-trash 等宿主自用目录不算插件
    const sum = pluginDirFingerprint(path.join(root, d.name));
    if (sum) out[d.name] = sum; // 空目录（无有效文件）不算插件
  }
  return out;
}
