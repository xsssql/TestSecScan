/**
 * tests/scanUrlJsonFormatFind.test.ts —— 扫描URL 报文框右键「格式化 Json / 查找」护栏（2026-12-27）
 *
 * 用户报障（新建Web任务>扫描URL>请求内容/响应内容 右键）：
 *   ① 点「格式化 Json」后 JSON 的高亮消失 —— 各菜单自己 `doc.setValue(...)`，整篇替换把
 *      自定义高亮标记清空后没人重新调度 scheduleHighlight；
 *   ② 格式化之后没法还原（压缩回去）；
 *   ③ 渲染视图里 Ctrl+F 查不了，不知道快捷键的用户也没有可见入口；
 *   ④ 「格式化 Json」要放到「全选」分隔条的下方。
 *
 * 修复口径（本护栏钉死，防回退）：
 *   - 动作与文案的唯一实现在 useHttpEditor.toggleJsonFormat / isJsonFormatted，替换后重新高亮；
 *   - 菜单组件不得再自己 `doc.setValue` / `JSON.parse` 处理报文；
 *   - 菜单顺序：… 全选 ─ 分隔线 ─ 格式化 Json ─ 查找(Ctrl+F) ─ 分隔线 ─ 发送到重放 …；
 *   - 渲染 iframe 装载后必须接管 Ctrl+F 与右键（事件不会冒泡到父文档）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { formatPacketJsonText, packetJsonAction } from '../src/components/js/utils/packetJsonFormat.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const SCANURL = '../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue';
const EDITOR = '../src/components/js/useHttpEditor.ts';
const CN = '../GuiConfig/language/cn.json';
const EN = '../GuiConfig/language/en.json';

const compact = '{"a":1,"b":[1,2,{"c":"x"}]}';
const packet = `POST /api HTTP/1.1\r\nHost: t.local\r\nContent-Type: application/json\r\n\r\n${compact}`;
const packetLf = packet.replace(/\r\n/g, '\n');

test('纯函数：packetJsonAction 与 formatPacketJsonText 同源 —— 紧凑=格式化，格式化态=还原，非 JSON=null', () => {
    const r = formatPacketJsonText(packet);
    assert.ok(r, '紧凑 JSON 报文应可格式化');
    assert.equal(r.formatted, true);
    assert.equal(r.text.startsWith('POST /api HTTP/1.1\r\nHost: t.local'), true, 'Header 原样保留');
    assert.equal(r.text.endsWith(JSON.stringify(JSON.parse(compact), null, 2)), true, 'Body 2 空格缩进');

    assert.equal(packetJsonAction(packet), 'format');
    assert.equal(packetJsonAction(r.text), 'restore');
    assert.equal(packetJsonAction('GET / HTTP/1.1\r\n\r\n<html>not json</html>'), null);
    assert.equal(packetJsonAction(''), null);

    // 格式化 → 还原 必须回到原文（逐字节）
    const back = formatPacketJsonText(r.text);
    assert.ok(back && back.formatted === false, '格式化态再处理一次应是还原');
    assert.equal(back.text, packet, '还原后必须与原文完全一致');

    // 无头体分隔符（纯 JSON 正文）同样可切换
    assert.equal(packetJsonAction(compact), 'format');
    assert.equal(packetJsonAction(JSON.stringify(JSON.parse(compact), null, 2)), 'restore');
});

test('useHttpEditor：toggleJsonFormat 是唯一实现，替换后必须重新调度高亮，换包/清空作废快照', () => {
    const src = read(EDITOR);
    const fn = src.slice(src.indexOf('function toggleJsonFormat(): PacketJsonAction {'));
    const body = fn.slice(0, fn.indexOf('\n    function jsonFormatLabelKey'));
    assert.ok(body.length > 0, '缺少 toggleJsonFormat');
    assert.ok(body.includes('formatPacketJsonText('), '切换判定必须走共享纯函数');
    assert.ok(body.includes('snap.formatted === current') && body.includes('snap.original'),
        '还原必须优先按快照精确还原格式化前的原文');
    assert.match(body, /editor\.setValue\(r\.text\)[\s\S]{0,200}?scheduleHighlight\(\)/,
        '替换后必须重新调度高亮（否则格式化后 JSON 着色消失）');
    assert.match(body, /MAX_CUSTOM_HIGHLIGHT_BYTES[\s\S]{0,120}?clearAllMarks\(\)/, '超长报文保留大内容护栏');

    // 快照作废点：普通装载 / 分块装载 / 清空
    for (const anchor of ['editor.setValue(next)', "editor.setValue('')\n            resetJsonFormatSnap()", "lastLoadedTarget = ''\n        resetJsonFormatSnap()"]) {
        assert.ok(src.includes(anchor), `快照未在该处作废：${anchor.trim()}`);
    }
    const sets = src.match(/resetJsonFormatSnap\(\)/g) || [];
    assert.ok(sets.length >= 4, 'resetJsonFormatSnap 至少被 3 处调用点 + 1 处定义引用');

    // 内置菜单同样走统一实现（文案随状态切换，不再恒为"格式化"）
    assert.ok(src.includes('{ label: tt(jsonFormatLabelKey()) }'), '内置菜单文案必须随状态切换');
    assert.ok(src.includes('() => { toggleJsonFormat() }'), '内置菜单动作必须走 toggleJsonFormat');
    assert.ok(!src.includes("const r = formatPacketJsonText(editor.getValue() || '')"), '旧的内联实现必须删除');
    assert.ok(/isJsonFormatted: \(\) => boolean/.test(src) && /toggleJsonFormat: \(\) => PacketJsonAction/.test(src),
        'HttpEditorInstance 接口必须暴露两个方法');
});

test('扫描URL：菜单组件不得自己 setValue/JSON.parse，格式化与查找都走统一入口', () => {
    const src = read(SCANURL);
    const fn = src.slice(src.indexOf('function ctxFormatJson(): void {'));
    const body = fn.slice(0, fn.indexOf('\n}\n') + 3);
    assert.ok(body.includes('toggleJsonFormat()'), 'ctxFormatJson 必须走 useHttpEditor.toggleJsonFormat');
    assert.ok(!/doc\.setValue|JSON\.parse|JSON\.stringify/.test(body), '菜单组件不得自己处理报文文本');
    assert.ok(body.includes("'Replay.Alert.InvalidJson'"), '非 JSON 报文必须给出提示');

    const find = src.slice(src.indexOf('function ctxFind(): void {'));
    const findBody = find.slice(0, find.indexOf('\n}\n') + 3);
    assert.ok(findBody.includes('toggleSearch(true)'), '报文框：查找 = 编辑器搜索面板');
    assert.ok(findBody.includes('openRenderFind(side)'), '渲染视图：查找 = 渲染查找条');
    assert.ok(src.includes("t(inst?.isJsonFormatted?.() ? 'common.restoreJson' : 'common.formatJson')"),
        '菜单文案必须随状态切换（格式化 Json ↔ 还原 Json）');
});

test('扫描URL：菜单顺序 = 全选 ─ 分隔线 ─ 格式化 Json ─ 查找(Ctrl+F) ─ 分隔线 ─ 发送到重放', () => {
    const src = read(SCANURL);
    const menuStart = src.indexOf('ref="editorCtxMenuEl"');
    const menu = src.slice(menuStart, src.indexOf('</ul>', menuStart));
    const idxSepAfterAll = menu.indexOf('</template>');
    assert.ok(idxSepAfterAll > 0, '找不到标准编辑项循环');
    const rest = menu.slice(idxSepAfterAll);
    // 逐个锚点必须按顺序出现，且「格式化 Json」紧跟在「全选」后的第一条分隔线上
    assert.match(rest,
        /^<\/template>\s*<li class="menu-sep"><\/li>\s*<!--[\s\S]*?-->\s*<li v-if="isJsonFormatVisible" class="menu-item" @click="ctxFormatJson">/,
        '「格式化 Json」必须紧跟在「全选」分隔条下方');
    const iFmt = rest.indexOf('@click="ctxFormatJson"');
    const iFind = rest.indexOf('@click="ctxFind"');
    const iReplay = rest.indexOf('@click="sendCurrentRowToReplay"');
    const iBrute = rest.indexOf('@click="sendCurrentRowToBrute"');
    assert.ok(iFmt > 0 && iFind > iFmt && iReplay > iFind && iBrute > iReplay, `顺序错误：fmt=${iFmt} find=${iFind} replay=${iReplay} brute=${iBrute}`);
    assert.ok(rest.slice(iFind, rest.indexOf('</li>', iFind)).includes('Ctrl+F'), '查找项必须带 Ctrl+F 快捷键提示');
});

test('扫描URL：渲染 iframe 装载后接管 Ctrl+F 与右键，查找条两侧都有', () => {
    const src = read(SCANURL);
    for (const side of ['request', 'response']) {
        assert.ok(src.includes(`@load="onRenderFrameLoad($event, '${side}')"`), `${side} 渲染 iframe 缺少 @load 接管`);
        assert.ok(src.includes(`v-if="renderFind.side === '${side}'" class="render-find-bar"`), `${side} 缺少渲染查找条`);
    }
    const fn = src.slice(src.indexOf('function onRenderFrameLoad('));
    const body = fn.slice(0, fn.indexOf('\nfunction '));
    assert.ok(body.includes("e.key === 'f' || e.key === 'F'"), 'iframe 内必须接走 Ctrl+F');
    assert.ok(body.includes("'contextmenu'") && body.includes("e.preventDefault()"), 'iframe 内右键必须弹出本页签菜单（不再落空）');
    assert.ok(body.includes(`ctxMenu.target = side === 'request' ? 'editor1' : 'editor2'`), 'iframe 右键必须记到对应侧编辑器');
    assert.ok(body.includes("doc.addEventListener('mousedown'"), 'iframe 内点击必须能关菜单（事件不冒泡到父文档）');
    const run = src.slice(src.indexOf('function runRenderFind('));
    assert.ok(run.includes('.find'), '渲染查找必须用 window.find 在 iframe 文档内查找');

    // 离开渲染视图必须收起查找条
    assert.match(src, /if \(mode !== 'render' && renderFind\.side === 'request'\) closeRenderFind\(\)/);
    assert.match(src, /if \(mode !== 'render' && renderFind\.side === 'response'\) closeRenderFind\(\)/);
});

test('语言包：新增的三个 common 键中英都有', () => {
    const cn = JSON.parse(read(CN));
    const en = JSON.parse(read(EN));
    for (const k of ['restoreJson', 'find', 'findNoMatch']) {
        assert.equal(typeof cn.common[k], 'string', `cn.json 缺 common.${k}`);
        assert.equal(typeof en.common[k], 'string', `en.json 缺 common.${k}`);
    }
    assert.equal(cn.common.restoreJson, '还原 Json');
    assert.equal(cn.common.formatJson, '格式化 Json');
});
