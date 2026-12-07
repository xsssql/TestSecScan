/**
 * 扫描结果「导出报告」渲染层单测（2026-09-24）
 *
 * 覆盖点（都是"错了用户直接看不出来、但结果就是错的"）：
 *   ① 语言归一：界面语言 → 报告语言（英文界面必须出英文报告）；
 *   ② 回包解析：按 TaskIde 过滤（防多结果页串包）+ 兼容 Uint8Array/字符串/已解析对象；
 *   ③ 一次性订阅不能回放历史：tcpBus 默认回放缓存，若照默认写会拿上一次导出结果"立刻成功"；
 *   ④ 错误码 → 当前语言文案；
 *   ⑤ PDF 分支：走主进程 reportHtmlToPdf，再把 PDF 字节落盘（不是把 HTML 当 PDF 存）。
 */
import { useCnTranslator } from './helpers/i18nTest.ts';
// 被测模块内的 tt() 需要中文翻译器（必须排在被测模块 import 之前）
useCnTranslator();

import { test } from 'node:test';
import assert from 'node:assert/strict';
import tcpBus from '../src/components/js/utils/tcpBus.ts';
import {
  normalizeReportLang,
  scanReportExt,
  decodeBase64ToBytes,
  parseScanReportResponse,
  reportExportErrorMessage,
  requestScanReport,
  saveScanReport,
  SCAN_REPORT_REQUEST_TIMEOUT_MS,
} from '../src/components/js/utils/scanReportExport.ts';

const b64 = (s: string): string => Buffer.from(s, 'utf8').toString('base64');

// ── ① 语言归一 ────────────────────────────────────────────────────────────
test('normalizeReportLang: 英文标识一律出英文报告，其余回落中文', () => {
  assert.equal(normalizeReportLang('en'), 'en');
  assert.equal(normalizeReportLang('en-US'), 'en');
  assert.equal(normalizeReportLang(' EN '), 'en');
  assert.equal(normalizeReportLang('cn'), 'cn');
  assert.equal(normalizeReportLang('zh-CN'), 'cn');
  assert.equal(normalizeReportLang(undefined), 'cn');
  assert.equal(normalizeReportLang(''), 'cn');
});

test('scanReportExt: 与控制器扩展名一致，未知回落 .html', () => {
  assert.equal(scanReportExt('html'), '.html');
  assert.equal(scanReportExt('md'), '.md');
  assert.equal(scanReportExt('docx'), '.docx');
  assert.equal(scanReportExt('pdf'), '.pdf');
  assert.equal(scanReportExt('weird' as any), '.html');
});

test('decodeBase64ToBytes: 中文内容按 UTF-8 还原', () => {
  const text = '漏洞扫描报告';
  const bytes = decodeBase64ToBytes(b64(text));
  assert.equal(new TextDecoder('utf-8').decode(bytes), text);
  assert.equal(decodeBase64ToBytes('').length, 0);
});

// ── ② 回包解析 ────────────────────────────────────────────────────────────
const resultPayload = (taskIde: string, extra: Record<string, unknown> = {}): any => ({
  CommandA: 'ExportScanReport',
  TaskIde: taskIde,
  Data: {
    TaskIde: taskIde,
    TaskName: '内网巡检',
    Format: 'docx',
    FileName: '内网巡检漏洞扫描报告.docx',
    Ext: '.docx',
    Size: 1234,
    VulnCount: 3,
    VulnOmit: 0,
    Truncated: false,
    PrintToPDF: false,
    Data: b64('REPORT'),
    ...extra,
  },
});

test('parseScanReportResponse: 兼容 Uint8Array / 字符串 / 已解析对象三种形态', () => {
  const payload = resultPayload('task-1');
  const asBytes = new TextEncoder().encode(JSON.stringify(payload));
  const asObj = payload;

  for (const raw of [asBytes, JSON.stringify(payload), asObj]) {
    const got = parseScanReportResponse(raw, 'task-1');
    assert.ok(got, '应解析成功');
    assert.equal(got!.FileName, '内网巡检漏洞扫描报告.docx');
    assert.equal(got!.Ext, '.docx');
  }
});

test('parseScanReportResponse: 任务不一致必须丢弃（防多结果页串包）', () => {
  const payload = resultPayload('task-2');
  assert.equal(parseScanReportResponse(payload, 'task-1'), null);
  assert.equal(parseScanReportResponse(new TextEncoder().encode(JSON.stringify(payload)), 'task-1'), null);

  // 回包**外层** TaskIde 与 Data 内一致时，任一可用即可（common.ToJson 会把任务号同时写外层）：
  // 只删 Data 内的，仍应认出任务（不能因为少一个副本就判定不匹配）
  const fallback = resultPayload('task-1');
  delete fallback.Data.TaskIde;
  assert.ok(parseScanReportResponse(fallback, 'task-1'), '外层 TaskIde 应作为回退依据');

  // 两侧都没有任务号：无法相关，按“放行”处理（否则字段一旦改名，用户会永远收不到报告）
  const noTask = resultPayload('');
  delete noTask.Data.TaskIde;
  assert.ok(parseScanReportResponse(noTask, 'task-1'));
});

test('parseScanReportResponse: 坏数据返回 null 而不是抛异常', () => {
  assert.equal(parseScanReportResponse(null, 'task-1'), null);
  assert.equal(parseScanReportResponse(new TextEncoder().encode('not-json'), 'task-1'), null);
  assert.equal(parseScanReportResponse({ CommandA: 'x' }, 'task-1'), null);
});

// ── ③ 一次性订阅（含不回放历史） ─────────────────────────────────────────
test('requestScanReport: 收到同任务回包即成功，且请求体字段与控制器约定一致', async () => {
  const sent: any[] = [];
  (globalThis as any).window = {
    api: { TcpSend: (...args: any[]) => { sent.push(args); return Promise.resolve(true); } },
  };

  const p = requestScanReport('task-1', 'docx', { lang: 'en', timeoutMs: 2000 });
  // 等一个宏任务，确保订阅已建立
  await new Promise((r) => setTimeout(r, 0));
  tcpBus.broadcast('ToGuiVueData', 'ExportScanReport', '', '', '', resultPayload('task-1'));

  const got = await p;
  assert.equal(got.ok, true);
  assert.ok(got.ok && got.result.FileName.endsWith('.docx'));

  assert.equal(sent.length, 1, '应只发一次请求');
  assert.equal(sent[0][0], 'MainGui');
  assert.equal(sent[0][1], 'ExportScanReport');
  const body = JSON.parse(sent[0][4]);
  assert.equal(body.CommandA, 'ExportScanReport');
  assert.equal(body.Data.TaskIde, 'task-1');
  assert.equal(body.Data.Format, 'docx');
  assert.equal(body.Data.Lang, 'en', '中文界面点导出不应请求英文报告，反之亦然');
});

test('requestScanReport: 别的任务的回包不能把请求"结算"掉', async () => {
  (globalThis as any).window = {
    api: { TcpSend: () => Promise.resolve(true) },
  };
  const p = requestScanReport('task-1', 'html', { timeoutMs: 1500 });
  await new Promise((r) => setTimeout(r, 0));
  tcpBus.broadcast('ToGuiVueData', 'ExportScanReport', '', '', '', resultPayload('task-9'));
  tcpBus.broadcast('ToGuiVueData', 'ExportScanReport', '', '', '', resultPayload('task-1'));
  const got = await p;
  assert.equal(got.ok, true);
});

test('requestScanReport: 控制器回错误码 → 本地化错误文案（不是 Go 的原始英文）', async () => {
  (globalThis as any).window = { api: { TcpSend: () => Promise.resolve(true) } };
  const p = requestScanReport('task-1', 'pdf', { timeoutMs: 1500 });
  await new Promise((r) => setTimeout(r, 0));
  tcpBus.broadcast('ToGuiVueData', 'ExportScanReport', '', '', '',
    resultPayload('task-1', { ErrorCode: 'render-failed', Error: 'render returned empty result', Data: '' }));
  const got = await p;
  assert.equal(got.ok, false);
  assert.ok(!got.ok && got.error.includes('控制器渲染报告失败'), `实际: ${!got.ok && got.error}`);
});

test('requestScanReport: 超时返回可读文案（不会永久挂起）', async () => {
  (globalThis as any).window = { api: { TcpSend: () => Promise.resolve(true) } };
  const got = await requestScanReport('task-1', 'md', { timeoutMs: 30 });
  assert.equal(got.ok, false);
  assert.ok(!got.ok && got.error.length > 0);
  assert.ok(SCAN_REPORT_REQUEST_TIMEOUT_MS >= 60_000, '默认超时须给大报告留足时间');
});

test('requestScanReport: 传输不可用直接报错，不发请求', async () => {
  (globalThis as any).window = {};
  const got = await requestScanReport('task-1', 'html');
  assert.equal(got.ok, false);
});

// ── ④ 错误码文案 ─────────────────────────────────────────────────────────
test('reportExportErrorMessage: 已知错误码取中文文案，未知回落原始详情', () => {
  assert.ok(reportExportErrorMessage('bad-request').includes('请求参数'));
  assert.ok(reportExportErrorMessage('query-failed').includes('漏洞明细'));
  assert.ok(reportExportErrorMessage('render-failed').includes('渲染'));
  assert.ok(reportExportErrorMessage('pdf-failed').includes('PDF'));
  assert.equal(reportExportErrorMessage('unheard-of', 'boom'), 'boom');
  assert.ok(reportExportErrorMessage(undefined).length > 0);
});

// ── ⑤ 落盘（含 PDF 分支） ────────────────────────────────────────────────
test('saveScanReport: 非 PDF 直接把控制器内容落盘（按控制器给的文件名）', async () => {
  const written: any[] = [];
  (globalThis as any).window = {
    api: {
      selectSaveFile: (name: string) => { written.push(['pick', name]); return Promise.resolve({ canceled: false, filePath: '/tmp/a.docx' }); },
      electronAPI: { fs: { writeFile: (p: string, data: Uint8Array) => { written.push([p, new TextDecoder().decode(data)]); return Promise.resolve({ success: true }); } } },
    },
  };
  const res = await saveScanReport(resultPayload('task-1').Data);
  assert.equal(res.ok, true);
  assert.equal(res.filePath, '/tmp/a.docx');
  assert.deepEqual(written[0], ['pick', '内网巡检漏洞扫描报告.docx']);
  assert.deepEqual(written[1], ['/tmp/a.docx', 'REPORT']);
});

test('saveScanReport: PDF 分支必须走主进程打印，落盘的是 PDF 字节而不是 HTML', async () => {
  const written: any[] = [];
  let htmlGiven = '';
  (globalThis as any).window = {
    api: {
      reportHtmlToPdf: (html: string) => { htmlGiven = html; return Promise.resolve({ ok: true, base64: b64('%PDF-1.7 fake') }); },
      selectSaveFile: () => Promise.resolve({ canceled: false, filePath: '/tmp/r.pdf' }),
      electronAPI: { fs: { writeFile: (p: string, data: Uint8Array) => { written.push([p, new TextDecoder().decode(data)]); return Promise.resolve({ success: true }); } } },
    },
  };
  const res = await saveScanReport(resultPayload('task-1', { PrintToPDF: true, Format: 'pdf', Data: b64('<html>报告</html>'), FileName: '内网巡检漏洞扫描报告.pdf', Ext: '.pdf' }).Data);
  assert.equal(res.ok, true);
  assert.equal(htmlGiven, '<html>报告</html>', '应把控制器给的 HTML 源交给主进程打印');
  assert.deepEqual(written[0], ['/tmp/r.pdf', '%PDF-1.7 fake']);
});

test('saveScanReport: 主进程打印失败 → 报"生成 PDF 失败"，且不写文件', async () => {
  const written: any[] = [];
  (globalThis as any).window = {
    api: {
      reportHtmlToPdf: () => Promise.resolve({ ok: false, error: 'printToPDF timeout' }),
      selectSaveFile: () => Promise.resolve({ canceled: false, filePath: '/tmp/r.pdf' }),
      electronAPI: { fs: { writeFile: (...a: any[]) => { written.push(a); return Promise.resolve({ success: true }); } } },
    },
  };
  const res = await saveScanReport(resultPayload('task-1', { PrintToPDF: true }).Data);
  assert.equal(res.ok, false);
  assert.ok(!res.ok && res.error!.includes('PDF'), `实际: ${!res.ok && res.error}`);
  assert.equal(written.length, 0, '打印失败不应写盘');
});

test('saveScanReport: 用户取消保存对话框 → canceled，不算失败', async () => {
  (globalThis as any).window = {
    api: {
      selectSaveFile: () => Promise.resolve({ canceled: true }),
      electronAPI: { fs: { writeFile: () => Promise.resolve({ success: true }) } },
    },
  };
  const res = await saveScanReport(resultPayload('task-1').Data);
  assert.equal(res.ok, false);
  assert.equal(res.canceled, true);
});

test('saveScanReport: 写盘走 electronAPI.fs（写成 window.api.fs 会 undefined 报错）', async () => {
  (globalThis as any).window = {
    api: {
      selectSaveFile: () => Promise.resolve({ canceled: false, filePath: '/tmp/a.html' }),
      // 故意只提供 electronAPI.fs
      electronAPI: { fs: { writeFile: () => Promise.resolve({ success: false, error: 'disk full' }) } },
    },
  };
  const res = await saveScanReport(resultPayload('task-1').Data);
  assert.equal(res.ok, false);
  assert.equal(res.error, 'disk full');
});
