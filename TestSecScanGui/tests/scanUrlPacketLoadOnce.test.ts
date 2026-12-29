/**
 * tests/scanUrlPacketLoadOnce.test.ts —— 扫描URL 报文装载/切页签一次性装载护栏（2026-12-15）
 *
 * 由来（真机报障，弱机尤甚）：新建Web任务>扫描URL>HTTP协议，点击列表数据包后——
 *   ① 切「请求内容/响应内容」页签时旧实现会**完整重解码一次**（Worker 解码弱机上要数秒），
 *      期间编辑器停留在上一包内容/空白，表现为"响应内容还是上一个数据包、过一会才变"；
 *   ② CodeMirror 在 display:none 的 pane 里被 setValue 后切回来不会自动重绘，
 *      用户"必须再点一下才刷新"；
 *   ③ 切包清空后，setValue 排下的 150ms 高亮定时器仍会执行，旧包高亮标记残留
 *      （"高亮渲染层没刷新"）；
 *   ④ 渲染 iframe 不重建，新 srcdoc 加载完成前一直显示上一包的文档。
 *
 * 修复口径（本护栏钉死，防回退）：
 *   - 每侧解码结果缓存 + packetCacheKey（行/侧/原始修改/编码/页面编码/视图模式全参与）；
 *   - 切行先作废序号+缓存，再清空两侧编辑器（晚到的旧解码写不回、旧缓存命不中）；
 *   - 切页签缓存命中走同步回放 + 强制 refresh，缓存未命中才解码；
 *   - clearEditor 必须取消未决高亮定时器；
 *   - 渲染 iframe 必须带行级 :key。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const SCANURL = '../src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue';
const EDITOR = '../src/components/js/useHttpEditor.ts';

test('扫描URL：切页签必须先走已解码缓存同步回放，不得无条件重复解码', () => {
    const src = read(SCANURL);

    // ① 缓存 + 缓存键必须存在，且键覆盖全部影响解码结果的输入（逐字段等价，防止漏项后旧缓存误命中）
    assert.ok(src.includes('let decodedReqCache') && src.includes('let decodedResCache'),
        'HTTP_ScanUrl.vue 缺少两侧已解码文本缓存（切页签会退回重复解码，弱机上停留上一包内容）');
    const keyIdx = src.indexOf('function packetCacheKey(');
    assert.ok(keyIdx >= 0, 'HTTP_ScanUrl.vue 缺少 packetCacheKey 缓存键');
    // 取键函数起始的固定长度片段：模板串里含 ${}（含 '}'），不能按第一个 '}' 截断
    const keyBody = src.slice(keyIdx, keyIdx + 500);
    for (const frag of ['IdeTraffic', 'side', 'Mode', 'Charset', 'pageEncoding', 'ViewMode']) {
        assert.ok(keyBody.includes(frag),
            `packetCacheKey 缓存键缺 ${frag}（键不逐字段等价 ⇒ 编码/模式变化后旧缓存误命中，显示错包内容）`);
    }

    // ② setActiveTab：缓存命中分支必须存在，且命中时强制刷新 CodeMirror（隐藏 pane 不自动重绘）
    const tabIdx = src.indexOf("function setActiveTab(");
    assert.ok(tabIdx >= 0, 'HTTP_ScanUrl.vue 缺少 setActiveTab');
    const tabBody = src.slice(tabIdx, src.indexOf("// 2026-09-10", tabIdx));
    assert.ok(tabBody.includes("packetCacheKey(currentRow.value, 'request')") &&
              tabBody.includes("packetCacheKey(currentRow.value, 'response')"),
        'setActiveTab 未按缓存键命中判断（切页签退回重复解码）');
    assert.ok((tabBody.match(/updateHeight\(\)/g) || []).length >= 2,
        'setActiveTab 缓存回放后未强制 updateHeight/refresh（CodeMirror 隐藏 pane 不重绘 ⇒ "必须再点一下才刷新"）');

    // ③ 解码结果必须写入缓存（快照行取键，不能用 currentRow——await 期间可能已切行）
    assert.ok(src.includes('packetCacheKey(snapshotRow, side)'),
        'applyDecodedToEditor 未用行快照写缓存（用 currentRow 会在切行后把旧文本缓存到新行上）');
});

test('扫描URL：切行必须先作废序号+缓存再清空两侧编辑器（晚到的旧解码/旧缓存都失效）', () => {
    const src = read(SCANURL);
    const fnIdx = src.indexOf('function GetHttpPackSelectRow(');
    assert.ok(fnIdx >= 0, 'HTTP_ScanUrl.vue 缺少 GetHttpPackSelectRow');
    const body = src.slice(fnIdx, src.indexOf('emit(\'rowSelected\'', fnIdx));

    // 顺序语义：作废必须在清空**之前**（清空后仍在飞的旧解码可能瞬间把旧内容写回）
    const invalidate = body.indexOf('++reqLoadSeq');
    const clear = body.indexOf('editor1?.clear()');
    assert.ok(invalidate >= 0, 'GetHttpPackSelectRow 切行未作废请求侧装载序号');
    assert.ok(body.includes('++resLoadSeq'), 'GetHttpPackSelectRow 切行未作废响应侧装载序号');
    assert.ok(clear > invalidate, '切行必须先作废序号再清空编辑器（顺序反了会出现旧内容瞬间回写）');
    const cacheNull = body.indexOf('decodedReqCache = null');
    assert.ok(cacheNull >= 0 && body.includes('decodedResCache = null'),
        'GetHttpPackSelectRow 切行未作废已解码缓存（切页签会回放出上一包内容）');
    assert.ok(cacheNull > invalidate && clear > cacheNull, '作废序号→作废缓存→清空编辑器的顺序被破坏');

    // 两侧文本态同步清空（渲染 iframe/Hex 的数据源）
    assert.ok(body.includes("requestText.value = ''") && body.includes("responseText.value = ''"),
        '切行未清空 requestText/responseText（渲染层/Hex 数据源残留上一包）');
});

test('useHttpEditor：clearEditor 必须取消未决高亮定时器（旧包高亮标记残留）', () => {
    const src = read(EDITOR);
    const idx = src.indexOf('function clearEditor(');
    assert.ok(idx >= 0, 'useHttpEditor.ts 缺少 clearEditor');
    const body = src.slice(idx, src.indexOf('showMessage(', idx));
    assert.ok(body.includes('clearTimeout(highlightTimer)'),
        'clearEditor 未取消已排队的自定义高亮定时器（旧包高亮会残留到新包上）');
});

test('扫描URL：渲染 iframe 必须按行重建（新 srcdoc 加载前不得显示上一包文档）', () => {
    const src = read(SCANURL);
    assert.ok(src.includes(":key=\"(currentRow?.IdeTraffic || '') + '|req-render'\"") &&
              src.includes(":key=\"(currentRow?.IdeTraffic || '') + '|resp-render'\""),
        '请求/响应渲染 iframe 缺行级 :key（iframe 在新文档加载完成前会一直渲染上一包内容）');
});
