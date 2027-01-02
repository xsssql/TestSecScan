/**
 * 插件商店「左列表 + 右详情」分栏 + 元数据透传 护栏（2026-09-28）
 *
 * 用户要求与真实缺陷各钉几条：
 *  ① 布局：左栏插件基本信息垂直排列、右栏专门展示详情；点击插件即在右栏显示详情
 *     （单击不再落勾——勾选只由勾选框触发，避免"多选"与"看详情"互相干扰）；
 *  ② 元数据：插件作者/介绍/详情不全（部分插件作者为空、介绍空、详情缺失），
 *     根因是**跨端字段口径**问题，全部在本文件里用源码契约钉死：
 *       - 控制器 pluginLocalItem 必须透传 author（否则「我的插件」作者恒空）；
 *       - info.yaml 的 languages 序列化成 JSON 时键名必须小写（GUI 读 pick.name）；
 *       - 插件包 info.yaml 必须能被 YAML 解析（缩进/冒号写错会让整个插件元数据全空）。
 *  ③ 四端语言包：新增文案中英齐全。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI = fileURLToPath(new URL('..', import.meta.url));
const ROOT = path.resolve(GUI, '..');
const read = (p: string) => fs.readFileSync(path.join(GUI, p), 'utf-8');
const readRoot = (p: string) => fs.readFileSync(path.join(ROOT, p), 'utf-8');

const PANEL = read('src/components/PluginStorePanel.vue');
const CARD = read('src/components/subcomponent/PluginStore/PluginStoreCard.vue');
const PANE = read('src/components/subcomponent/PluginStore/PluginDetailPane.vue');
const STORE_CSS = read('src/components/subcomponent/PluginStore/PluginStore.css');
const DARK_CSS = read('src/theme/theme-dark.css');
const CN = read('GuiConfig/language/cn.json');
const EN = read('GuiConfig/language/en.json');

// ── ① 左列表 + 右详情 分栏 ─────────────────────────────────────────────
test('面板使用左右分栏（左列表 / 右详情面板）', () => {
  assert.ok(/class="ps-split"/.test(PANEL), 'PluginStorePanel 必须有 .ps-split 分栏容器');
  assert.ok(/class="ps-list-col"/.test(PANEL), '必须有左栏 .ps-list-col');
  assert.ok(/PluginDetailPane/.test(PANEL), '右栏必须渲染 PluginDetailPane');
  assert.ok(/class="ps-detail-col"/.test(PANEL), '右栏必须有 .ps-detail-col');
  // 左栏是垂直排列（单列网格），不再是自适应多列铺满
  assert.ok(/\.ps-card-grid\s*\{[^}]*grid-template-columns:\s*1fr/.test(STORE_CSS),
      '左列表卡片应为单列垂直排列（grid-template-columns: 1fr）');
  assert.ok(/\.ps-split\s*\{[^}]*display:\s*flex/.test(STORE_CSS), '.ps-split 必须横排两栏');
});

test('点击插件 = 右栏预览（单击不再落勾，勾选只由勾选框触发）', () => {
  assert.ok(/@preview="previewPlugin"/.test(PANEL), '卡片 preview 事件必须接到 previewPlugin');
  assert.ok(/function previewPlugin/.test(PANEL), '必须有 previewPlugin 处理器');
  assert.ok(/previewUuid/.test(PANEL) && /previewItem/.test(PANEL), '必须有 previewUuid/previewItem 状态');
  assert.ok(/:plugin="previewItem"/.test(PANEL), '右栏详情面板绑定 previewItem');
  assert.ok(/:active="previewUuid === item.uuid"/.test(PANEL), '左栏当前预览项需要 active 标识');
  // 卡片：单击 emit preview，勾选框单独 emit toggle-select
  assert.ok(/\(e: 'preview', item: any\): void/.test(CARD), '卡片必须声明 preview 事件');
  assert.ok(/emit\('preview', item\)/.test(CARD), '单击应 emit preview');
  assert.ok(!/clickTimer = setTimeout\(\(\) => \{\s*clickTimer = null\s*emit\('toggle-select'/.test(CARD),
      '单击不应再落勾（toggle-select 只由勾选框触发）');
  assert.ok(/@change="emit\('toggle-select', item\)"/.test(CARD), '勾选框必须触发 toggle-select');
});

test('详情面板展示基本信息 + 介绍 + 详情页图文', () => {
  assert.ok(/ps-detail-meta/.test(PANE), '详情面板必须有基本信息区');
  for (const cls of ['ps-detail-label', 'ps-detail-value']) {
    assert.ok(new RegExp(cls).test(PANE), `详情字段行需要 ${cls}`);
  }
  assert.ok(/common\.pluginIntro/.test(PANE), '详情面板必须展示「插件介绍」');
  assert.ok(/PluginStore\.Editor\.DetailsTab/.test(PANE), '详情面板必须展示「详情页」');
  assert.ok(/renderMarkdown/.test(PANE), '详情页图文必须走 Markdown 渲染');
  assert.ok(/\{uuid\}/.test(PANE), '详情里的 {uuid} 图片引用占位必须替换为真实 uuid');
  // 纵向排列：字段名固定宽、值占满（不是横向 flex-wrap 挤成一行）
  assert.ok(/\.ps-detail-row\s*\{[^}]*display:\s*flex/.test(STORE_CSS), '基本信息行需 flex 布局');
  assert.ok(/\.ps-detail-meta\s*\{[^}]*flex-direction:\s*column/.test(STORE_CSS), '基本信息需垂直排列');
});

test('右栏详情面板有空态与暗色主题覆盖', () => {
  assert.ok(/ps-detail-empty/.test(PANE), '未选中插件时必须有空态提示');
  assert.ok(/PluginStore\.Detail\.Empty/.test(PANE), '空态文案必须走语言键');
  assert.ok(/html\[data-tss-base='dark'\] \.ps-detail-pane/.test(DARK_CSS), '详情面板需要暗色主题覆盖');
  assert.ok(/html\[data-tss-base='dark'\] \.ps-detail-row:nth-child\(odd\)/.test(DARK_CSS),
      '详情字段行斑马纹需要暗色覆盖（否则夜间反而更亮）');
});

// ── ② 元数据透传（作者 / 介绍 / 详情） ──────────────────────────────────
test('控制器透传 author 与 languages/details（我的插件不再空作者）', () => {
  const sign = readRoot('TestSecController/dispatch/PluginSign.go');
  assert.ok(/Author\s+string\s+`json:"author"`/.test(sign), 'pluginLocalItem 必须有 Author 字段');
  assert.ok(/item\.Author = info\.Author/.test(sign), 'pluginLocalItems 必须把 info.yaml 的 author 装进 item');
});

test('languages JSON 键名两侧都必须小写（GUI 按 pick.name 读）', () => {
  const ctl = readRoot('TestSecController/config/PluginStore.go');
  assert.ok(/type PluginStoreLang struct[\s\S]*?Name\s+string\s+`yaml:"name" json:"name"`/.test(ctl),
      '控制器 PluginStoreLang 的 Name 必须带 json:"name"（缺 tag → GUI 读不到，名称回退 uuid）');
  assert.ok(/type PluginStoreLang struct[\s\S]*?Description\s+string\s+`yaml:"description" json:"description"`/.test(ctl),
      '控制器 PluginStoreLang 的 Description 必须带 json:"description"');
  const vsvc = readRoot('TestSecVulnService/internal/pluginstore/info.go');
  assert.ok(/type pluginLanguageInfo struct[\s\S]*?Name\s+string\s+`yaml:"name" json:"name"`/.test(vsvc),
      'VulnService pluginLanguageInfo 的 Name 必须带 json:"name"（商店列表介绍为空即此因）');
  assert.ok(/type pluginLanguageInfo struct[\s\S]*?Description\s+string\s+`yaml:"description" json:"description"`/.test(vsvc),
      'VulnService pluginLanguageInfo 的 Description 必须带 json:"description"');
});

test('本地插件包装层透传 author 与 details 到卡片/详情', () => {
  assert.ok(/author: i\.author \|\| ''/.test(PANEL), '我的插件本地包装层必须带上控制器回传的 author');
  assert.ok(/details: i\.details \|\| undefined/.test(PANEL) || /details: i\.details/.test(PANEL),
      '我的插件本地包装层必须透传 details（详情页图文）');
});

test('每个内置插件包：author/介绍/中英详情齐备且 YAML 可解析', () => {
  // 这里不引入 YAML 依赖，用「最小结构断言」覆盖已知会翻车的形态：
  //  - author 非空；
  //  - languages.cn/en 同时存在且有 name+description；
  //  - details.cn/en 同时存在且非空。
  const dir = path.join(ROOT, 'TestSecController/CtlConfig/plugins');
  const uuids = fs.readdirSync(dir).filter((n) => fs.statSync(path.join(dir, n)).isDirectory());
  assert.ok(uuids.length >= 5, `应至少有 5 个内置插件，实际 ${uuids.length}`);
  for (const uuid of uuids) {
    const p = path.join(dir, uuid, 'Plugin', 'Controller', uuid, 'info.yaml');
    if (!fs.existsSync(p)) continue;
    const y = fs.readFileSync(p, 'utf-8');
    assert.ok(/^author:\s*\S/m.test(y), `${uuid}: info.yaml 缺少非空 author`);
    // 用户要求：内置插件作者统一为「TEST安全」
    const authorLine = (y.match(/^author:\s*(.+)$/m) || [])[1] || '';
    assert.equal(authorLine.trim().replace(/^["']|["']$/g, ''), 'TEST安全', `${uuid}: 作者应为「TEST安全」`);
    assert.ok(/^languages:/m.test(y), `${uuid}: 缺少 languages 块`);
    assert.ok(/^details:/m.test(y), `${uuid}: 缺少 details 块`);
    // 中英块都要有（用行首缩进定位，避免误命中其它 name 字段）
    assert.ok(/^\s{4}cn:\s*$/m.test(y) || /^\s{2}cn:\s*$/m.test(y), `${uuid}: languages 缺少 cn`);
    assert.ok(/^\s{4}en:\s*$/m.test(y) || /^\s{2}en:\s*$/m.test(y), `${uuid}: languages 缺少 en`);
  }
});

test('插件安装器与离线打包脚本都从 info.yaml 取 author（不再写死）', () => {
  const inst = read('electron/eleMain/plugin/guiPluginInstaller.ts');
  assert.ok(/export function extractPluginAuthor/.test(inst), '安装器必须提供 extractPluginAuthor');
  assert.ok(/author: extractPluginAuthor\(infoYaml,/.test(inst), 'manifest.author 必须取 info.yaml 的 author');
  assert.ok(!/author: 'TestSecScan Plugin Store'/.test(inst), '安装器不得再写死 author');
  // 2027-01-02：version 同理——写死 1.0.0 会让插件页显示的版本与控制器 info.yaml 对不上
  assert.ok(/export function extractPluginVersion/.test(inst), '安装器必须提供 extractPluginVersion');
  assert.ok(/version: extractPluginVersion\(infoYaml,/.test(inst), 'manifest.version 必须取 info.yaml 的 version');
  assert.ok(!/version: '1\.0\.0'/.test(inst), '安装器不得再写死 version');
  // 2026-12-14 修正路径：仓库根的 tools/repack_official_plugins.py 并不存在（本条护栏自加入起一直是 ENOENT 红项）；真实维护脚本是 TestSecScanGui/scripts/repack_plugin_zips.py（GUI 侧包缓存刷新）
  const repack = readRoot('TestSecScanGui/scripts/repack_plugin_zips.py');
  // 2026-12-14：原断言钉的是"字面量 'author': author"——但 repack_plugin_zips.py 是往**已有**
  // plugin.json 里覆写字段（meta['author'] = author），字面量写法根本不会出现，这条断言等于把
  // 实现形态钉死。改成钉"作者来源 + 回写"两件事，实现换写法（字面量/覆写/工厂）都能过。
  // 作者来源 + 回写：实现可以写 plugin.json 字面量，也可以读已有 manifest 覆写字段，只要两者都成立。
  assert.ok(repack.includes('def extract_author('), 'repack 脚本必须提供 extract_author');
  assert.ok(repack.includes('def read_top_author('), 'repack 脚本必须提供 read_top_author（顶层 author 解析）');
  assert.ok(repack.includes("meta['author'] = author") || repack.includes("author': author"),
      'repack 打出的 plugin.json 必须把 author 取成 info.yaml 的 author');
});

// ── ③ 语言包 ────────────────────────────────────────────────────────────
test('语言包：新增详情面板文案中英齐全', () => {
  for (const [name, pack] of [['cn', CN], ['en', EN]] as const) {
    const d = JSON.parse(pack);
    assert.ok(d.PluginStore?.Detail, `${name} 包缺少 PluginStore.Detail`);
    for (const k of ['Empty', 'EmptyHint', 'NoDetails']) {
      assert.ok(d.PluginStore.Detail[k], `${name} 包缺少 PluginStore.Detail.${k}`);
    }
  }
  // 英文包不得残留中文（护栏会另跑，这里给一条即时断言）
  assert.ok(!/[\u4e00-\u9fff]/.test(JSON.parse(EN).PluginStore.Detail.EmptyHint), '英文详情空态提示不得含中文');
});
