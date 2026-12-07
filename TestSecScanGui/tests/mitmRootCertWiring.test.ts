/**
 * 「自动安装根证书」按钮接线护栏（2026-09-23）
 *
 * 由来：这个按钮的功能**跨三端**（GUI → 控制器 → 所有扫描节点 → 各节点系统信任库），
 * 任一处指令名/通道写错都表现为**点了没反应或永远转圈**，且不会报错。故把四要点钉死：
 *
 *   A. 按钮必须存在于「被动流量端口监听设置」里，且在启动按钮之后（用户明确要求的位置）；
 *   B. 按钮必须带气球提示（说明安装范围 + tss/testsecscan 下载入口，用户明确要求）；
 *   C. 点击必须发出 installMitmRootCert（一级通道 MainGui，与控制器分发分支一致）；
 *   D. 必须处理控制器回传的 installMitmRootCertResult，且**成败都要提示用户**（用户明确要求）；
 *   E. 必须有兜底超时（否则节点全离线时按钮永久卡在"进行中"）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const GUI_ROOT = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const REPO_ROOT = join(GUI_ROOT, '..');

const readGui = (rel: string) => readFileSync(join(GUI_ROOT, rel), 'utf8');
const readRepo = (rel: string) => readFileSync(join(REPO_ROOT, rel), 'utf8');

const TAB = 'src/components/subcomponent/NewWebTask/TaskSettings1Tab.vue';
const MAIN = 'src/components/NewWebTask.vue';

test('按钮位于「被动流量端口监听设置」内、且在启动按钮之后', () => {
  const src = readGui(TAB);
  const listenCard = src.indexOf("$t('common.passiveListenLabel')");
  assert.ok(listenCard > -1, '应存在「被动流量端口监听设置」卡片');

  const startBtn = src.indexOf("emit('startListening')", listenCard);
  const installBtn = src.indexOf("emit('installRootCert')", listenCard);
  assert.ok(startBtn > -1, '启动按钮应在监听设置卡片内');
  assert.ok(installBtn > -1, '自动安装根证书按钮应在监听设置卡片内');
  assert.ok(
    installBtn > startBtn,
    '自动安装根证书按钮必须在启动按钮**之后**（用户明确要求的顺序）',
  );
});

test('安装按钮必须带 TipDot 气球提示', () => {
  const src = readGui(TAB);
  const installBtn = src.indexOf("emit('installRootCert')");
  const tipKey = src.indexOf('HintInstallRootCert', installBtn);
  assert.ok(tipKey > -1, '安装按钮后必须有 TipDot 气球提示（用户明确要求）');
  const tipDot = src.lastIndexOf('<TipDot', tipKey);
  assert.ok(
    tipDot > installBtn && tipKey - tipDot < 200,
    '提示必须是紧随按钮的 <TipDot :tip="...HintInstallRootCert" />',
  );
});

test('气球提示必须说明 tss / testsecscan 下载入口', () => {
  const tip = (lang: 'cn' | 'en') => {
    const doc = JSON.parse(readGui(`GuiConfig/language/${lang}.json`));
    return doc.TaskSettings1Tab.HintInstallRootCert as string;
  };
  for (const lang of ['cn', 'en'] as const) {
    const text = tip(lang);
    assert.ok(text, `${lang} 包缺 HintInstallRootCert`);
    assert.ok(text.includes('http://tss'), `${lang} 提示应说明 http://tss 可下载根证书`);
    assert.ok(text.includes('http://testsecscan'), `${lang} 提示应说明 http://testsecscan 可下载根证书`);
    assert.ok(text.includes('root.cer'), `${lang} 提示应给出可下载的证书文件名`);
  }
});

test('点击必须发 installMitmRootCert（MainGui 通道）', () => {
  const src = readGui(MAIN);
  assert.ok(
    src.includes("'installMitmRootCert'"),
    'NewWebTask.vue 应发送 installMitmRootCert 指令',
  );
  const call = src.match(/TcpSend\(\s*'MainGui'\s*,\s*'installMitmRootCert'/);
  assert.ok(
    call,
    "必须走 MainGui 通道：控制器侧登记在 TcpReceivedGuiData（MainGui 分支），" +
      '换成别的通道会进不了安装分支',
  );
});

test('控制器必须存在 installMitmRootCert 分发分支', () => {
  const src = readRepo('TestSecController/dispatch/TcpGuiData.go');
  assert.ok(
    src.includes('"installMitmRootCert"'),
    '控制器 TcpReceivedGuiData 必须处理 installMitmRootCert（否则点了没反应）',
  );
  const impl = readRepo('TestSecController/dispatch/MitmRootCertGui.go');
  assert.ok(
    impl.includes('func (fun *ScanFunService) installMitmRootCert'),
    '应有 installMitmRootCert 实现',
  );
  assert.ok(
    impl.includes('"installMitmRootCertResult"'),
    '必须回传 installMitmRootCertResult 给 GUI',
  );
});

test('必须处理回传结果，且成败都提示用户', () => {
  const src = readGui(MAIN);
  assert.ok(
    src.includes("'installMitmRootCertResult'"),
    'NewWebTask.vue 必须订阅 installMitmRootCertResult',
  );
  // handleInstallRootCertResult 定义在 installRootCert 之后，故从它开始截到文件末尾
  const start = src.indexOf('function handleInstallRootCertResult');
  assert.ok(start > -1, '应存在 handleInstallRootCertResult');
  const fn = src.slice(start);
  assert.ok(
    fn.includes('$alert.success') && fn.includes('$alert.error'),
    '成功与失败都必须弹提示（用户明确要求：安装无论成功与否都要提示用户）',
  );
});

test('必须有兜底超时，避免按钮永久卡在"进行中"', () => {
  const src = readGui(MAIN);
  const fn = src.slice(src.indexOf('async function installRootCert'), src.indexOf('function handleInstallRootCertResult'));
  assert.ok(
    /setTimeout\(/.test(fn),
    'installRootCert 必须有兜底定时器：节点全离线/回执丢失时不能永久禁用按钮',
  );
  assert.ok(
    /installingCert\.value\s*=\s*false/.test(fn),
    '超时回调里必须恢复 installingCert，否则按钮永久禁用',
  );
});

test('节点侧必须存在两个新指令的分发分支', () => {
  const src = readRepo('TestSecScanClient/scanFun/TCPData.go');
  for (const cmd of ['SaveMitmRootCert', 'InstallMitmRootCert']) {
    assert.ok(
      src.includes(`case "${cmd}"`),
      `扫描节点 handleCommand2 必须处理 ${cmd}（否则控制器下发的帧被静默丢弃）`,
    );
  }
});

test('节点侧证书下载页必须使用新文件名 root.cer / TestSecscan.pem', () => {
  const src = readRepo('TestSecScanClient/scanFun/CrtPem.go');
  assert.ok(src.includes('"root.cer"'), '下载文件名应为 root.cer（用户指定）');
  assert.ok(src.includes('"TestSecscan.pem"'), '下载文件名应为 TestSecscan.pem（用户指定）');
  assert.ok(
    src.includes('http://tss') && src.includes('http://testsecscan'),
    '下载页应说明 http://tss 与 http://testsecscan 两个入口',
  );
});

test('证书文件名常量集中在 mitmca（改一处即全链路生效）', () => {
  const src = readRepo('TestSecTcpSec/mitmca/ca.go');
  assert.ok(src.includes('CertFileCer = "root.cer"'), 'mitmca 应定义 root.cer');
  assert.ok(src.includes('CertFilePEM = "TestSecscan.pem"'), 'mitmca 应定义 TestSecscan.pem');
  assert.ok(src.includes('KeyFile = "TestSecscan.key"'), 'mitmca 应定义 TestSecscan.key');
});
