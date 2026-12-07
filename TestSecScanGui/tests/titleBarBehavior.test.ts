/**
 * 自绘标题栏「下拉菜单开合」行为护栏（2026-09-24）
 *
 * 为什么需要这个文件（而不是继续只做源码形态断言）：
 *   `tests/titleBar.test.ts` 断的是"代码里有没有写这句话"，挡得住"忘了接",
 *   挡不住"接了但逻辑是错的"。而这里要防的事故恰恰是**逻辑错但没有任何报错**：
 *   主进程根菜单项漏了 `id` → 序列化出 `id: ''`；渲染层当时用空串表示"全部收起"
 *   → `'' === ''` 恒真 → 「关于」的下拉**开机即展开、怎么点都收不起来**（用户实测发现）。
 *   源码断言无法复现这种"值相等"的语义错误，只能真跑一次组件。
 *
 * 做法（不依赖 Electron / 不依赖 DOM / 不引新依赖）：
 *   用 `@vue/compiler-sfc`（项目既有 devDependency）把真实的 `TitleBar.vue`
 *   编译成模块，只替换两处**与本次行为无关的**导入（图标资源、i18n 取文案），
 *   然后直接调用其 `setup()` —— 拿到的是组件**真实的状态与函数**（ref / computed / 事件回调），
 *   再用真实定时器驱动"悬停 → 展开 → 离开 → 收起"的完整时序。
 *
 * 注意：
 *   · 生成物写在 `tests/.gen-titlebar/`（必须在项目内，裸包名 `vue` 才解析得到），跑完即删；
 *   · 需要 `--experimental-strip-types`（生成的模块含 TS 接口，与仓库其它测试同一跑法）。
 */
import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { parse, compileScript } from '@vue/compiler-sfc';

const GUI_ROOT = join(new URL('.', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'), '..');
const SFC_PATH = join(GUI_ROOT, 'src/components/TitleBar.vue');
const GEN_DIR = join(GUI_ROOT, 'tests', '.gen-titlebar');

/** 编译真实 SFC → 可导入模块（裸包名解析依赖生成物位于项目内） */
function buildComponentModule(): string {
  const source = readFileSync(SFC_PATH, 'utf8');
  const { descriptor } = parse(source, { filename: 'TitleBar.vue' });
  const script = compileScript(descriptor, { id: 'titlebar', genDefaultAs: '__sfc__' });
  const code = script.content
    // 图标只是 brandIcon 常量，行为无关
    .replace(/import brandIcon from '[^']+';?/, "const brandIcon = '';")
    // i18n 只用于"当前语言打勾"，用桩替掉（避免在无组件实例的环境里报错）
    .replace(/import \{ useI18n \} from 'vue-i18n';?/, "const useI18n = () => ({ locale: { value: 'cn' } });")
    + '\nexport default __sfc__;\n';
  mkdirSync(GEN_DIR, { recursive: true });
  const file = join(GEN_DIR, 'TitleBar.gen.mts');
  writeFileSync(file, code, 'utf8');
  return file;
}

const genFile = buildComponentModule();
after(() => rmSync(GEN_DIR, { recursive: true, force: true }));

type Inst = Record<string, any>;

/** 每次调用都得到一份**全新的**组件状态（与真实挂载等价：setup 会新建全部 ref） */
async function createTitleBar(): Promise<Inst> {
  const mod: any = await import(pathToFileURL(genFile).href);
  return mod.default.setup({}, { expose() {}, emit() {}, attrs: {}, slots: {}, props: {} });
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** 主进程 serializeMenu 的正常产出（根 + 可点击项 + 语言子菜单 + 分隔线 + 退出） */
const TREE = [
  {
    id: 'menu.about', type: 'submenu', label: '关于', enabled: true, children: [
      { id: 'menu.about_app', type: 'normal', label: '关于 TestSecScan', enabled: true, children: [] },
      {
        id: 'menu.language', type: 'submenu', label: '软件语言', enabled: true, children: [
          { id: 'menu.language.cn', type: 'normal', label: '中文', enabled: true, children: [] },
          { id: 'menu.language.en', type: 'normal', label: 'English', enabled: true, children: [] },
        ],
      },
      { id: 'auto.sep.2', type: 'separator', label: '', enabled: true, children: [] },
      { id: 'menu.quit', type: 'normal', label: '退出', enabled: true, children: [] },
    ],
  },
];

/** 历史缺陷形态：根菜单项漏 id（主进程那时下发的是空串） */
const TREE_LEGACY_NO_ID = [
  { id: '', type: 'submenu', label: '关于', enabled: true, children: [{ id: '', type: 'normal', label: '退出', enabled: true }] },
];

// ───────────────── ① 启动即收起 ─────────────────

test('启动时全部收起（历史事故：下拉开机即展开）', async () => {
  const tb = await createTitleBar();
  assert.equal(tb.openRootKey.value, null, 'openRootKey 初始必须是 null（收起态）');
  assert.equal(tb.openSubKey.value, null, 'openSubKey 初始必须是 null');
  assert.equal(tb.pinnedKey.value, null, 'pinnedKey 初始必须是 null');
  // 模板里 `v-if="openRootKey === root.key"`：初始值必须与任何真实 key 都不相等
  tb.rawMenuTree.value = TREE;
  for (const root of tb.menuTree.value) {
    assert.notEqual(tb.openRootKey.value, root.key,
      `收起态与根菜单 key 相等（${root.key}）→ 该下拉会被永久渲染`);
  }
  // 挂载时会再显式收起一次（防"将来有人给了非 null 初值"）
  tb.closeMenus();
  assert.equal(tb.openRootKey.value, null);
});

// ───────────────── ② key 归一化（空 id 不再等于"收起"）─────────────────

test('空 id 被兜成索引路径，绝不会等于收起态', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = TREE_LEGACY_NO_ID;
  const root = tb.menuTree.value[0];
  assert.equal(root.key, 'path:0', '漏 id 的节点应兜成索引路径 key');
  assert.notEqual(root.key, '', 'key 不得为空串');
  assert.notEqual(root.key, tb.openRootKey.value, '空 id 节点的 key 不得与收起态相等');
  assert.equal(root.children[0].key, 'path:0-0', '子节点用嵌套索引路径兜底');
  assert.equal(root.type, 'submenu', 'type 缺失时应按 children/子菜单语义补判');
});

test('正常 id 原样作为 key，分隔线也有非空 key，勾选项逻辑不变', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = TREE;
  const [about] = tb.menuTree.value;
  assert.equal(about.key, 'menu.about');
  assert.equal(about.children.find((c: any) => c.type === 'separator').key, 'sep:0-2',
    '分隔线也要有稳定非空 key（v-for 的 :key 不能为空）');
  assert.equal(about.children.length, 4);
  // 语言打勾：key 改造后仍要能命中 menu.language.<当前语言>
  assert.equal(tb.isChecked('menu.language.cn'), true, '当前语言的勾选项未命中');
  assert.equal(tb.isChecked('menu.language.en'), false);
  assert.equal(tb.isChecked(''), false, '空 key 不得被当成勾选（防御性）');
});

// ───────────────── ③ 悬停展开 / 离开收起 ─────────────────

test('鼠标靠近才展开：悬停有防误触延时，横穿标题栏不会弹菜单', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = TREE;
  const root = tb.menuTree.value[0];

  tb.hoverRoot(root);
  assert.equal(tb.openRootKey.value, null, '悬停瞬间不应立刻展开（防误触延时内）');
  await sleep(tb.HOVER_OPEN_DELAY_MS - 40);
  assert.equal(tb.openRootKey.value, null, '延时未到不应展开');
  await sleep(80);
  assert.equal(tb.openRootKey.value, 'menu.about', '悬停到时应展开');

  // 指针在延时内离开 → 撤销展开
  const tb2 = await createTitleBar();
  tb2.rawMenuTree.value = TREE;
  tb2.hoverRoot(tb2.menuTree.value[0]);
  tb2.cancelOpen();                       // 根按钮的 @mouseleave
  await sleep(tb2.HOVER_OPEN_DELAY_MS + 60);
  assert.equal(tb2.openRootKey.value, null, '指针已离开却仍然展开（横穿标题栏会弹菜单）');
});

test('鼠标离开菜单区域后自动收起（用户要求：离开必须自动隐藏）', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = TREE;
  tb.hoverRoot(tb.menuTree.value[0]);
  await sleep(tb.HOVER_OPEN_DELAY_MS + 60);
  assert.equal(tb.openRootKey.value, 'menu.about');

  tb.onMenuLeave();
  assert.equal(tb.openRootKey.value, 'menu.about', '离开瞬间不应立即收起（要留出跨越 6px 间隙的时间）');
  await sleep(tb.CLOSE_DELAY_MS + 60);
  assert.equal(tb.openRootKey.value, null, '离开超时后仍未收起（下拉会一直挂在屏幕上）');

  // 回到菜单区域（面板是 nav 的后代，mouseenter 会在 nav 上重新触发）→ 撤销收起
  const tb2 = await createTitleBar();
  tb2.rawMenuTree.value = TREE;
  tb2.hoverRoot(tb2.menuTree.value[0]);
  await sleep(tb2.HOVER_OPEN_DELAY_MS + 60);
  tb2.onMenuLeave();
  tb2.cancelClose();                       // 指针落进面板
  await sleep(tb2.CLOSE_DELAY_MS + 60);
  assert.equal(tb2.openRootKey.value, 'menu.about', '已进入菜单区域却被收起（面板会闪一下消失）');
});

test('已有菜单展开时，悬停另一个根菜单即时切换（不再等防误触延时）', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = [
    ...TREE,
    { id: 'menu.help', type: 'submenu', label: '帮助', enabled: true, children: [] },
  ];
  const [about, help] = tb.menuTree.value;
  tb.openRootKey.value = about.key;
  tb.hoverRoot(help);
  assert.equal(tb.openRootKey.value, 'menu.help', '已展开时切换根菜单必须即时');
});

test('点击根按钮：首次展开并固定，已固定的再点一次收起', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = TREE;
  const root = tb.menuTree.value[0];

  tb.pinRoot(root);
  assert.equal(tb.openRootKey.value, 'menu.about', '点击应展开（用户要求：点『关于』也要能显示）');
  assert.equal(tb.pinnedKey.value, 'menu.about', '点击应置为固定态');
  tb.pinRoot(root);
  assert.equal(tb.openRootKey.value, null, '已固定的根菜单再点一次应收起（给出明确的手动关闭手势）');

  // 悬停展开（未固定）时点一下：不得表现成"点一下就关掉"
  const tb2 = await createTitleBar();
  tb2.rawMenuTree.value = TREE;
  tb2.hoverRoot(tb2.menuTree.value[0]);
  await sleep(tb2.HOVER_OPEN_DELAY_MS + 60);
  tb2.pinRoot(tb2.menuTree.value[0]);
  assert.equal(tb2.openRootKey.value, 'menu.about', '悬停已展开时点击反而关掉了（用户会认为"点了关于就没了"）');
});

// ───────────────── ④ 二级飞出面板（含其子级）离开即收 ─────────────────

test('二级菜单：悬停展开，离开分组后自动收起，穿过 4px 间隙不误收', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = TREE;
  const language = tb.menuTree.value[0].children.find((c: any) => c.type === 'submenu');

  tb.hoverSub(language);
  assert.equal(tb.openSubKey.value, 'menu.language', '悬停二级分组应即时展开飞出面板');

  // 指针穿过分组与飞出面板之间的 4px 间隙
  tb.scheduleSubClose();
  tb.cancelSubClose();
  await sleep(tb.SUB_CLOSE_DELAY_MS + 60);
  assert.equal(tb.openSubKey.value, 'menu.language', '已进入飞出面板却被收起（二级菜单会闪一下消失）');

  // 真正离开分组
  tb.scheduleSubClose();
  assert.equal(tb.openSubKey.value, 'menu.language', '离开瞬间不应立即收起（要留出跨越间隙的时间）');
  await sleep(tb.SUB_CLOSE_DELAY_MS + 60);
  assert.equal(tb.openSubKey.value, null, '离开二级分组后飞出面板未收起');

  // 移到同级菜单项（如"开源许可清单"）也要收起飞出面板
  tb.hoverSub(language);
  tb.closeSub();
  assert.equal(tb.openSubKey.value, null, '鼠标移到同级菜单项时飞出面板应收起');
});

test('指针移到飞出面板内的「中文 / English」上，面板必须保持展开（用户实测事故）', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = TREE;
  const language = tb.menuTree.value[0].children.find((c: any) => c.type === 'submenu');

  tb.hoverSub(language);
  assert.equal(tb.openSubKey.value, 'menu.language');

  // 从「软件语言」平移到面板内的语言项：先穿过 4px 间隙（分组 mouseleave → 预约收起），
  // 随即进入面板（面板自身 / 面板内菜单项的 mouseenter → 撤销收起）
  tb.scheduleSubClose();
  tb.cancelSubClose();
  await sleep(tb.SUB_CLOSE_DELAY_MS + 80);
  assert.equal(tb.openSubKey.value, 'menu.language',
    '指针落到「中文 / English」后飞出面板被收起 —— 用户根本没机会点（真实事故）');

  // 反证 closeSub 的语义：它一被调到面板就立刻消失，所以**不能**绑在面板内部的项上
  // （模板方位约束见 tests/titleBar.test.ts「不得绑收起动作」一条）
  tb.closeSub();
  assert.equal(tb.openSubKey.value, null, 'closeSub 应立即收起面板（它只属于面板之外的同级菜单项）');
});

// ───────────────── ⑤ 收起动作必须清空全部子状态 ─────────────────

test('收起（Esc / 点击外部 / 窗口失焦）会同时清掉飞出面板与固定态', async () => {
  const tb = await createTitleBar();
  tb.rawMenuTree.value = TREE;
  const root = tb.menuTree.value[0];
  tb.pinRoot(root);
  tb.hoverSub(root.children.find((c: any) => c.type === 'submenu'));
  assert.equal(tb.openSubKey.value, 'menu.language');

  tb.closeMenus();
  assert.equal(tb.openRootKey.value, null, '收起后根下拉必须关掉');
  assert.equal(tb.openSubKey.value, null, '收起后飞出面板必须关掉（否则会留下一个悬空的二级面板）');
  assert.equal(tb.pinnedKey.value, null, '收起后固定态必须清掉（否则下次悬停的手感会错）');
  // 撤销所有待触发的定时器：收起后不应再被"迟到"的定时器展开
  await sleep(Math.max(tb.CLOSE_DELAY_MS, tb.SUB_CLOSE_DELAY_MS, tb.HOVER_OPEN_DELAY_MS) + 60);
  assert.equal(tb.openRootKey.value, null, '收起后被遗留的定时器重新展开');

  // 键盘 Esc / 窗口失焦的入口都走 closeMenus
  tb.pinRoot(root);
  tb.onKeydown({ key: 'Escape' } as any);
  assert.equal(tb.openRootKey.value, null, 'Esc 未收起菜单');
  tb.pinRoot(root);
  tb.onWindowBlur();
  assert.equal(tb.openRootKey.value, null, '窗口失焦未收起菜单');
});
