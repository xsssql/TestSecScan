# -*- coding: utf-8 -*-
"""爆破列表第二轮（节点执行 + 虚表 + 差异压缩）新增文案键（2026-10-05）。

只做定点插入：往 cn.json / en.json 的 Brute 节里补键，不重排既有键。
用法：cd TestSecScanGui && python scripts/add_brute_i18n_v2.py
"""
import io
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
CN = os.path.join(ROOT, 'GuiConfig', 'language', 'cn.json')
EN = os.path.join(ROOT, 'GuiConfig', 'language', 'en.json')

CN_KEYS = {
    ('Status', 'RunningOn'): '正在{node}上爆破…',
    ('Alert', 'NodeReject'): '扫描节点拒绝本次爆破：{msg}',
    ('Set', 'MaxRows'): '结果保留上限(行)',
    ('Set', 'MaxRowsHint'): '结果按列式紧凑存储并可显示千万行；超过上限的行只统计不保留（默认 200 万行，内存约数百 MB）',
    ('Result', 'Dropped'): '超出上限丢弃 {n} 行',
    ('Result', 'Mem'): '内存约 {n}MB',
    ('Result', 'Rows'): '共 {n} 行',
    ('Result', 'AtRow'): '当前第 {n} 行',
    ('Result', 'Scaled'): '（超长列表：滚动条已按比例压缩）',
    ('Result', 'RedirectedTag'): '跟随重定向',
    ('Result', 'TruncatedTag'): '报文已截断',
}

EN_KEYS = {
    ('Status', 'RunningOn'): 'Attacking on {node}...',
    ('Alert', 'NodeReject'): 'Scan node rejected the attack: {msg}',
    ('Set', 'MaxRows'): 'Max stored rows',
    ('Set', 'MaxRowsHint'): 'Results use a compact columnar store and can render tens of millions of rows; rows beyond the limit are counted but not kept (default 2,000,000, a few hundred MB)',
    ('Result', 'Dropped'): '{n} rows dropped (over limit)',
    ('Result', 'Mem'): '~{n}MB memory',
    ('Result', 'Rows'): '{n} rows',
    ('Result', 'AtRow'): 'row {n}',
    ('Result', 'Scaled'): '(very long list: scrollbar is scaled)',
    ('Result', 'RedirectedTag'): 'redirect followed',
    ('Result', 'TruncatedTag'): 'packet truncated',
}


def apply(path, keys):
    doc = json.loads(io.open(path, encoding='utf-8').read())
    brute = doc.get('Brute')
    if not isinstance(brute, dict):
        raise SystemExit('Brute 节不存在，先跑 add_brute_i18n.py：' + path)
    for (sec, key), val in keys.items():
        node = brute.setdefault(sec, {})
        node[key] = val
    io.open(path, 'w', encoding='utf-8', newline='\n').write(
        json.dumps(doc, ensure_ascii=False, indent=2) + '\n')
    print('updated', path)


def main():
    apply(CN, CN_KEYS)
    apply(EN, EN_KEYS)


if __name__ == '__main__':
    main()
