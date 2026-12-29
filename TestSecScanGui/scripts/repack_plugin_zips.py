#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""repack_plugin_zips.py —— 刷新 GUI 侧插件包缓存（GuiConfig/plugins/<uuid>/package.zip）

为什么需要它（2026-10-13）：
    GUI 装载插件页用的是 plugins/<uuid>/（安装副本），而 GuiConfig/plugins/<uuid>/package.zip
    是「重新安装到 GUI」时解压的来源。改了插件源码/构建产物后如果只更新前者，
    用户点一次「安装到 GUI」就会用旧包把新界面覆盖回去。本脚本让两侧保持一致。

两种模式（按插件包的实际形态自动分流）：
  1. **整包重打**：控制器本地目录里有完整包结构（Plugin/** + 根级脚本）的插件
     （本仓库示例：plugin-hostsdns-0001 / plugin-tcpmon-0001）。
     条目名 = 相对插件目录的路径，与既有包布局一致；跳过依赖树/构建缓存。
  2. **原地替换**：控制器没有该插件包（GUI 侧本地插件，包来自商店下载或本地上传）的插件
     （本仓库示例：plugin-sqlmap，其包内含磁盘上并不存在的 scan 侧 wasm 与 tools/sqlmap/）。
     只替换显式列出的条目，其余条目原样保留。

用法（仓库根目录）：
    python TestSecScanGui/scripts/repack_plugin_zips.py            # 执行（旧包先留 .bak）
    python TestSecScanGui/scripts/repack_plugin_zips.py --dry-run  # 只报告，不写盘
"""
import argparse
import json
import os
import shutil
import sys
import zipfile

WS = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
CTL_PLUGINS = os.path.join(WS, 'TestSecController', 'CtlConfig', 'plugins')
GUI_CACHE = os.path.join(WS, 'TestSecScanGui', 'GuiConfig', 'plugins')
# 与控制器 dispatch/PluginMarketStore.go::pluginPackSkipDirs 一致（依赖树/版本库/构建缓存）
SKIP_DIRS = {'node_modules', '.git', '.vite-temp', '.cache', '__pycache__'}

# 模式 1：整包重打
WHOLE = ['plugin-hostsdns-0001', 'plugin-tcpmon-0001']
# 模式 2：包内条目 -> 磁盘源文件（相对 GuiConfig/plugins/<uuid>/）
PATCH = {
    'plugin-sqlmap': {
        'Plugin/gui/plugin-sqlmap/build/app.js': 'app.js',
        'Plugin/gui/plugin-sqlmap/build/index.html': 'index.html',
        'Plugin/gui/plugin-sqlmap/build/style.css': 'style.css',
    },
}


def read_top_author(doc):
    """从 info.yaml 文本里取顶层 author（行首无缩进的 `author: xxx`）。

    与 GUI 安装器 electron/eleMain/plugin/guiPluginInstaller.ts::extractPluginAuthor 同一口径：
    只认顶层 author（languages 块内的 author 是漏洞作者，不是插件作者）；值去引号后为空则返回 ""。
    """
    for raw in doc.replace('\r\n', '\n').split('\n'):
        if not raw.strip() or raw.lstrip().startswith('#'):
            continue
        if raw != raw.lstrip():
            continue  # 有缩进 = 非顶层
        if raw.startswith('author:'):
            val = raw[len('author:'):].strip()
            if len(val) >= 2 and val[0] == val[-1] and val[0] in '"' + "'":
                val = val[1:-1]
            return val.strip()
    return ''


def extract_author(info_path):
    """读取插件 info.yaml 的 author；文件缺失时回退默认作者（与安装器 fill 口径一致）。"""
    try:
        with open(info_path, 'r', encoding='utf-8', errors='replace') as f:
            doc = f.read()
    except OSError:
        return 'TestSecScan Plugin Store'
    return read_top_author(doc) or 'TestSecScan Plugin Store'


def walk_files(root):
    out = []
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in SKIP_DIRS]
        for fn in filenames:
            full = os.path.join(dirpath, fn)
            out.append(os.path.relpath(full, root).replace(os.sep, '/'))
    return sorted(out)


def repack_whole(uuid, dry):
    root = os.path.join(CTL_PLUGINS, uuid)
    zip_path = os.path.join(GUI_CACHE, uuid, 'package.zip')
    if not os.path.isdir(root) or not os.path.isfile(zip_path):
        print('- %s: 跳过（缺控制器目录或包缓存）' % uuid)
        return
    files = walk_files(root)
    print('- %s: 重打包 %d 个文件 ← %s' % (uuid, len(files), os.path.relpath(root, WS)))
    if dry:
        return
    shutil.copyfile(zip_path, zip_path + '.bak')
    info_path = os.path.join(root, 'Plugin', 'Controller', uuid, 'info.yaml')
    author = extract_author(info_path)
    with zipfile.ZipFile(zip_path, 'w', zipfile.ZIP_DEFLATED) as z:
        for rel in files:
            full = os.path.join(root, rel)
            if rel == 'plugin.json':
                # 包内 manifest 的作者必须与 info.yaml 一致（安装器 manifest.author 取 info.yaml）
                with open(full, 'r', encoding='utf-8') as f:
                    meta = json.load(f)
                meta['author'] = author
                z.writestr(rel, json.dumps(meta, ensure_ascii=False, indent=2))
                continue
            z.write(full, rel)
    print('    已写入 %s（%.0f KB，旧包留 .bak）' % (os.path.relpath(zip_path, WS), os.path.getsize(zip_path) / 1024.0))


def patch_entries(uuid, mapping, dry):
    zip_path = os.path.join(GUI_CACHE, uuid, 'package.zip')
    src_root = os.path.join(GUI_CACHE, uuid)
    if not os.path.isfile(zip_path):
        print('- %s: 跳过（无包缓存）' % uuid)
        return
    with zipfile.ZipFile(zip_path) as z:
        items = z.infolist()
        data = {i.filename: z.read(i.filename) for i in items}
    changed = []
    for entry, src in mapping.items():
        src_path = os.path.join(src_root, src)
        if not os.path.isfile(src_path):
            print('    ! %s: 源文件缺失，跳过条目 %s' % (uuid, entry))
            continue
        with open(src_path, 'rb') as f:
            new = f.read()
        if data.get(entry) == new:
            continue
        data[entry] = new
        changed.append(entry)
    if not changed:
        print('- %s: 包内条目已是最新，无需改动' % uuid)
        return
    print('- %s: 替换 %d 个条目（%s）' % (uuid, len(changed), ', '.join(changed)))
    if dry:
        return
    shutil.copyfile(zip_path, zip_path + '.bak')
    # 保持既有条目顺序（含中央目录外的原始顺序），只换内容
    with zipfile.ZipFile(zip_path, 'w', zipfile.ZIP_DEFLATED) as z:
        for i in items:
            z.writestr(i.filename, data[i.filename])
    print('    已写入 %s（%.0f KB，旧包留 .bak）' % (os.path.relpath(zip_path, WS), os.path.getsize(zip_path) / 1024.0))


def main():
    ap = argparse.ArgumentParser(description='刷新 GUI 侧插件包缓存')
    ap.add_argument('--dry-run', action='store_true', help='只报告要改的条目，不写盘')
    args = ap.parse_args()
    dry = args.dry_run
    for uuid in WHOLE:
        repack_whole(uuid, dry)
    for uuid, mapping in PATCH.items():
        patch_entries(uuid, mapping, dry)
    print('dry-run 结束（未写盘）' if dry else '完成：插件包缓存已刷新')


if __name__ == '__main__':
    sys.exit(main())
