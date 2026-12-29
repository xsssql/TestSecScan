/**
 * tests/scanUrlImportPathOnly.test.ts —— 扫描URL URL 列纯路径护栏（2026-12-15）
 *
 * 用户口径：批量导入（拖拽文件 / 右键批量导入 / 输入框添加）的纯 URL txt，
 * 「扫描URL」表格 URL 字段**不允许包含协议(http://、https://)、域名或IP、端口**，
 * 必须是去掉协议+域名+端口后的路径；格式化后没有路径时是 "/" 或空。
 * 根路径 "/" 不得让 POC 扫描拼出 `http://10.10.10.10//thinkphp` 双斜杠
 * （节点侧由 DirScanLevels/templateBaseURL 护栏锁死，见 scanVuln/dirScanLevelsGuard_test.go；
 *  GUI 侧由 urlImport.canonicalJoin 剥重复斜杠）。
 *
 * 实现口径（本护栏钉死，防回退）：
 *   - urlImport.formatUrlParts：url 恒以 "/" 开头、不含协议与主机，根路径 → "/"；
 *   - NewWebTask.HttpAddUrl：对 UrlData 的 item.URL 做**防御性归一**——含协议/主机（含 //）
 *     的值必须拆回 Domain+路径，URL 列永不为完整地址（老控制器/第三方来源兼容）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

test('urlImport.formatUrlParts：URL 恒为纯路径、根路径归一 "/"（行为断言，非源码断言）', async () => {
    const mod = await import('../src/components/js/utils/urlImport.ts');
    const { formatUrlParts, canonicalJoin } = mod as any;

    const full = formatUrlParts('http://10.10.10.10/thinkphp?a=1');
    assert.ok(full, '完整 URL 应可解析');
    assert.equal(full!.url, '/thinkphp?a=1', 'url 必须是去掉协议+域名+端口后的路径');
    assert.equal(full!.domain, 'http://10.10.10.10', 'domain 承载 协议+域名+端口');
    assert.ok(!full!.url.includes('://'), 'url 不得含协议');

    const root = formatUrlParts('http://10.10.10.10');
    assert.ok(root, '根路径 URL 应可解析');
    assert.equal(root!.url, '/', '格式化后没有路径时 url 必须是 "/"');
    assert.equal(root!.fullUrl, 'http://10.10.10.10/', 'fullUrl = domain + "/"');

    // 带端口的域名必须留在 domain，不进 url
    const ported = formatUrlParts('https://a.com:8443/app/index.php?x=1');
    assert.equal(ported!.domain, 'https://a.com:8443');
    assert.equal(ported!.url, '/app/index.php?x=1');

    // 防双斜杠：Domain 结尾 "/" 与路径开头 "/" 的交界只留一个（GUI 侧重放/重新请求拼接口径）
    assert.equal(canonicalJoin('http://10.10.10.10/', '/thinkphp'), 'http://10.10.10.10/thinkphp');
    assert.equal(canonicalJoin('http://10.10.10.10', '/'), 'http://10.10.10.10/');
    assert.ok(!canonicalJoin('http://10.10.10.10/', '/thinkphp').includes('//') ||
        canonicalJoin('http://10.10.10.10/', '/thinkphp') === 'http://10.10.10.10/thinkphp');
});

test('NewWebTask.HttpAddUrl：对 UrlData 的 URL 做防御性归一（完整地址拆回 Domain+路径）', () => {
    const src = read('../src/components/NewWebTask.vue');

    // ① 导入 formatUrlParts（防御拆分工具）
    assert.ok(src.includes("from '@/components/js/utils/urlImport'") && src.includes('formatUrlParts'),
        'NewWebTask.vue 未导入 urlImport.formatUrlParts（防御归一缺失）');

    // ② HttpAddUrl 内必须存在"URL 含协议/主机即拆分"的守卫，且覆盖 // 开头的协议相对形态
    const fnIdx = src.indexOf('function HttpAddUrl(');
    assert.ok(fnIdx >= 0, 'NewWebTask.vue 缺少 HttpAddUrl');
    const body = src.slice(fnIdx, src.indexOf('function WebsocketForwardTraffic', fnIdx));
    assert.ok(/https\?:\\\/\\\//.test(body) || body.includes("startsWith('//')"),
        'HttpAddUrl 防御守卫未覆盖协议相对形态（//host/path）');
    assert.ok(body.includes('formatUrlParts(urlVal'),
        'HttpAddUrl 未调用 formatUrlParts 拆分完整地址（URL 列会显示协议+域名+端口）');

    // ③ 行的 URL/Domain 必须取归一后的变量，不得直接透传 item.URL/item.Domain
    assert.ok(body.includes('URL:        urlVal') && body.includes('Domain:     domainVal'),
        'HttpAddUrl 行字段未使用归一后的 urlVal/domainVal（防御形同虚设）');
    assert.ok(!/\bURL:\s*item\.URL/.test(body), 'HttpAddUrl 仍在透传 item.URL（URL 列会显示完整地址）');
    assert.ok(!/\bDomain:\s*item\.Domain\b/.test(body), 'HttpAddUrl 仍在透传 item.Domain');
});
