/**
 * 插件商店「我的插件」删除/徽标/右键菜单 接线护栏（2026-09-27 用户反馈批次）
 *
 * 覆盖四件事与它们的**跨语言镜像**（同类护栏见 jumpToPocTemplateWiring / selfPushWiring）：
 *  ① 删除本地插件：内置 $alert 确认框（不再是 window.confirm）+ 处理 DeletePluginLocalResult；
 *  ② 已安装徽标：CSS 里必须有白天模式胶囊（此前只有暗色规则 → 白天渲染成裸文字）；
 *  ③ 纯 GUI 插件（installTargets 只有 gui）不显示 已签名/未签名 标识；
 *  ④ 右键菜单夹进视口（上翻 + max-height 滚动兜底）。
 *  ⑤ 删除要同步清各端副本：三端都能识别 DeletePluginPackage 指令（控制器广播 / 节点 / AiAgent）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI = fileURLToPath(new URL('..', import.meta.url));
const ROOT = path.resolve(GUI, '..');
const read = (p: string) => fs.readFileSync(path.join(GUI, p), 'utf-8');

const PANEL = read('src/components/PluginStorePanel.vue');
const CARD = read('src/components/subcomponent/PluginStore/PluginStoreCard.vue');
const STORE_CSS = read('src/components/subcomponent/PluginStore/PluginStore.css');
const CN = read('GuiConfig/language/cn.json');
const EN = read('GuiConfig/language/en.json');

test('删除本地插件改用内置 $alert 确认框（不再用 window.confirm）', () => {
  assert.ok(/\$alert\.confirm\(/.test(PANEL), '删除流程必须走 $alert.confirm');
  assert.ok(!/window\.confirm\(/.test(PANEL), '不得再出现 window.confirm（观感/主题与程序其余部分不一致）');
  // 确认框的按钮文案走语言键（中英都有）
  assert.ok(/\$t\('common\.delete'\)|t\('common\.delete'\)/.test(PANEL), '确认按钮文案应走语言键');
});

test('删除本地插件有回包处理（成功提示 + 刷新列表 + 清 GUI 安装副本）', () => {
  assert.ok(/on\('DeletePluginLocalResult'/.test(PANEL), '必须订阅 DeletePluginLocalResult（此前无回包 ⇒ 删完无反馈）');
  assert.ok(/pluginUninstallGui\(installId\)/.test(PANEL), 'GUI 自己也装了该插件时应按安装 UUID 清掉安装副本');
  assert.ok(/PluginStore\.Hint\.DeletedSync/.test(PANEL), '成功提示应使用带数量的语言键');
});

test('已安装徽标有白天胶囊样式（此前只有暗色规则）', () => {
  const m = STORE_CSS.match(/\.ps-badge-installed\s*\{([^}]*)\}/);
  assert.ok(m, 'PluginStore.css 必须定义 .ps-badge-installed');
  assert.ok(/background\s*:/.test(m![1]), '.ps-badge-installed 必须给底色（否则白天模式渲染成裸文字）');
  assert.ok(/border-radius\s*:\s*999px/.test(STORE_CSS), '徽标基类应保持胶囊圆角');
});

test('纯 GUI 插件不显示签名标识', () => {
  assert.ok(/function isGuiOnly/.test(PANEL), '必须有 isGuiOnly 判定');
  assert.ok(/every\(\(x: string\) => String\(x\)\.toLowerCase\(\) === 'gui'\)/.test(PANEL), 'isGuiOnly 应按 installTargets 全为 gui 判定');
  // 2026-11-08 对齐重构：卡片绑定改为三态 signBadgeOf(item)，其内部仍经 showSignBadge（纯 GUI 判定）
  assert.ok(/:sign-state="signBadgeOf\(item\)/.test(PANEL), '卡片 sign-state 必须经 signBadgeOf（内部含 showSignBadge 纯 GUI 判定）');
  assert.ok(/function showSignBadge/.test(PANEL), '必须有 showSignBadge');
  // 卡片组件保持"空值不渲染"约定（2026-11-08 对齐三态重构：ok/none/mismatch 三分支，'' 时三分支都不命中）
  assert.ok(/v-if="signState === 'ok'"/.test(CARD), '卡片按三态渲染签名徽标（signState 为空时三分支都不命中）');
  assert.ok(!/v-if="signState"\s*"/.test(CARD), '不得再有未判三态的裸 signState 渲染');
});

test('右键菜单夹进视口（上翻 + 滚动兜底）', () => {
  assert.ok(/nextTick\(\(\) => clampSignMenu\(\)\)/.test(PANEL), '打开菜单后必须测量并夹紧位置');
  assert.ok(/function clampSignMenu/.test(PANEL), '必须有 clampSignMenu');
  assert.ok(/signMenu\.y - h - gap/.test(PANEL), '下方放不下时必须以鼠标为基准上翻');
  assert.ok(/max-height:\s*calc\(100vh - 16px\)/.test(STORE_CSS), '菜单必须有视口高度上限（超高时滚动，不被裁掉）');
});

test('删除各端副本：三端都识别 DeletePluginPackage 指令', () => {
  const goRead = (p: string) => fs.readFileSync(path.join(ROOT, p), 'utf-8');
  const ctlDist = goRead('TestSecController/dispatch/PluginDistribute.go');
  const ctlStore = goRead('TestSecController/dispatch/PluginMarketStore.go');
  const ctlHash = goRead('TestSecController/dispatch/PluginHashSync.go');
  const ctlAi = goRead('TestSecController/dispatch/AiAgent.go');
  const node = goRead('TestSecScanClient/scanFun/TCPData.go');
  const nodeImpl = goRead('TestSecScanClient/scanFun/PluginPackage.go');
  const ai = goRead('TestSecScanAiAgent/aiFun/TCPData.go');
  const aiImpl = goRead('TestSecScanAiAgent/aiFun/PluginPackage.go');

  // 控制器：删除本地插件时广播 + 墓碑 + 指纹对账补删 + AiAgent 注册补发
  assert.ok(/pushPluginDeleteToScan/.test(ctlDist), '控制器需有向扫描节点下发删除的能力');
  assert.ok(/pushPluginDeleteToAiAgent/.test(ctlDist), '控制器需有向 AiAgent 下发删除的能力');
  assert.ok(/pluginDeletedFile\s*=\s*"\.deleted\.json"/.test(ctlDist), '删除墓碑必须落盘（离线端上线补删的依据）');
  assert.ok(/cleanupPluginCopies\(localUUID\)/.test(ctlStore), 'DeletePluginLocal 必须按安装 UUID 调用各端副本清理');
  assert.ok(/pluginResolveLocalUUIDAt\(root, req\.UUID\)/.test(ctlStore), 'DeletePluginLocal 必须支持商店记录 UUID → 本地安装 UUID');
  assert.ok(/pendingPluginDeletes\(\)/.test(ctlHash), '扫描节点指纹对账必须补删残留插件');
  assert.ok(/pushPendingPluginDeletesToAgent\(tcpData\.UUID\)/.test(ctlAi), 'AiAgent 注册时必须补发待删除清单');

  // 节点 / AiAgent：命令名逐字一致
  assert.ok(/case "DeletePluginPackage"/.test(node), '扫描节点分发器需注册 DeletePluginPackage');
  assert.ok(/func \(fun \*ScanFunClient\) DeletePluginPackage/.test(nodeImpl), '扫描节点需实现 DeletePluginPackage');
  assert.ok(/case "DeletePluginPackage"/.test(ai), 'AiAgent 分发器需注册 DeletePluginPackage');
  assert.ok(/func DeletePluginPackage/.test(aiImpl), 'AiAgent 需实现 DeletePluginPackage');
  // 两端实现都用同一指令名与同一载荷字段
  for (const [name, src] of [['node', nodeImpl], ['aiagent', aiImpl]] as const) {
    assert.ok(/"uuid"/.test(src), `${name} 侧删除实现需读取 uuid 载荷`);
    assert.ok(/RemoveAll/.test(src), `${name} 侧删除实现需真正删除目录`);
  }
  // 控制器回包字段与 GUI 消费字段一致（scan/ai 数量）
  assert.ok(/"scan": scanPushed, "ai": aiPushed/.test(ctlStore), '控制器回包需带 scan/ai 通知数量');
  assert.ok(/Number\(d\.scan\)/.test(PANEL) && /Number\(d\.ai\)/.test(PANEL), 'GUI 需消费 scan/ai 数量');
});

test('语言包：删除相关文案中英齐全且不再声称"副本需另行清理"', () => {
  for (const [name, pack] of [['cn', CN], ['en', EN]] as const) {
    assert.ok(/"DeletedSync"/.test(pack), `${name} 包缺 DeletedSync`);
    assert.ok(/"DeleteLocalConfirm"/.test(pack), `${name} 包缺 DeleteLocalConfirm`);
  }
  const pick = (pack: string) => (JSON.parse(pack).PluginStore.Hint as Record<string, string>);
  const cnHint = pick(CN);
  const enHint = pick(EN);
  assert.ok(!/副本需另行清理/.test(cnHint.DeleteLocalConfirm), '中文确认文案已过时：删除会同步清理各端副本');
  assert.ok(!/cleaned up separately/.test(enHint.DeleteLocalConfirm), '英文确认文案已过时');
  // 占位符序列一致（{scan} 在前、{ai} 在后）
  assert.ok(cnHint.DeletedSync.includes('{scan}') && cnHint.DeletedSync.includes('{ai}'), 'cn 占位符缺失');
  assert.ok(enHint.DeletedSync.indexOf('{scan}') < enHint.DeletedSync.indexOf('{ai}'), 'en 占位符顺序应与 cn 一致');
});
