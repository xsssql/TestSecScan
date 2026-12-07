/**
 * tests/vulnEditCapsule.test.ts —— 「POC 模版列表：编辑态页签胶囊」接线护栏（2026-10-10 新增）
 *
 * 需求原文：「当点击鼠标右键编辑漏洞的时候 也就是 漏洞配置 这个 tab 上应该有那种类似胶囊的样式
 * 显示正在编辑漏洞的标识，当保存这个漏洞的时候这个 编辑的胶囊样式应该消失，对应的 Go模版、
 * WASM模版也是要有同样的效果」。
 *
 * 为什么必须写源码级护栏：这套东西**全部是接线与方位**，任何一环失效都不报错——
 *  - 胶囊挂错页签（挂到「漏洞配置」而编辑的其实是 Go 模板）⇒ 用户看到"没在编辑"，功能白做；
 *  - 保存后忘了清 ⇒ 胶囊永久挂着，用户以为还在编辑态；
 *  - 反向：把 `editingVuln` 换成 `selectedVuln` ⇒ 用户只是**点选别的行**胶囊就跟着乱跳；
 *  - 键漏一端 ⇒ 英文模式下胶囊显示键名。
 * 以上单测、build、四端护栏**全都不会红**，只有源码级断言拦得住。
 *
 * ⚠️ 断言前先剥注释：源码里有多处"解释这套机制"的中文注释，对整份文件做通配匹配必然自我误伤
 *   （本工作区第 5 次踩，见 3.557 / 3.563 / 陷阱二十之 20.13）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

const vulnListSrc = readFileSync(p('../src/components/VulnList.vue'), 'utf8');
const vulnListCss = readFileSync(p('../src/components/css/VulnList/VulnList.css'), 'utf8');
// 暗色覆盖有**两层**：自动层（生成物，勿手改）+ 手工层 theme-dark.css。
// 语义标记类（编辑中胶囊、标记行底色）按选择器从自动层排除、由手工层负责，
// 故这里把两层拼起来检查 —— 断言的是"暗色下有覆盖"，不是"必须写在某个文件里"。
const darkCss = readFileSync(p('../src/theme/theme-dark-auto.css'), 'utf8') +
  readFileSync(p('../src/theme/theme-dark.css'), 'utf8');
const cnPack = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
const enPack = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));

// ── 剥注释（等长空白替换，保行号），再取模板 / 脚本 ──
const stripJsComments = (s: string): string =>
    s.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
        .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length));

const rawTemplate = vulnListSrc.slice(vulnListSrc.indexOf('<template>'), vulnListSrc.indexOf('</template>'));
const template = rawTemplate.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '));
const script = stripJsComments(vulnListSrc.slice(vulnListSrc.indexOf('<script'), vulnListSrc.indexOf('</script>')));

/** 从 open 处起做符号配平，切出含首尾符号的整段（陷阱十一：不能按第一个 ')' / '}' 切） */
function balancedSlice(src: string, startAt: number, open: string, close: string): string {
    assert.ok(startAt >= 0 && src[startAt] === open, `配平起点不是 '${open}'（startAt=${startAt}）`);
    let depth = 0;
    for (let i = startAt; i < src.length; i++) {
        if (src[i] === open) depth++;
        else if (src[i] === close && --depth === 0) return src.slice(startAt, i + 1);
    }
    assert.fail(`从 ${startAt} 起的 '${open}' 未配平`);
    return '';
}

/** 取 `function [async] name(...) { ... }` 的函数体 */
function fnBody(name: string): string {
    const m = new RegExp(`(?:async\\s+)?function\\s+${name}\\s*\\(`).exec(script);
    assert.ok(m, `脚本里找不到函数声明 ${name}`);
    const braceAt = script.indexOf('{', m!.index + m![0].length);
    return balancedSlice(script, braceAt, '{', '}');
}

/** 取 `const name = computed(...)` 的箭头函数体 */
function computedBody(name: string): string {
    const m = new RegExp(`const\\s+${name}\\s*=\\s*computed(?:<[^>]*>)?\\s*\\(`).exec(script);
    assert.ok(m, `脚本里找不到 computed 声明 ${name}`);
    const braceAt = script.indexOf('{', m!.index + m![0].length);
    return balancedSlice(script, braceAt, '{', '}');
}

/** 取某个主导航页签的 <button> 整段（按 :class 里的 activeMainTab 锚点切，再切到它自己的 </button>） */
function tabButtonSection(tabKey: string): string {
    const anchor = `:class="{ 'vuln-list-active': activeMainTab === '${tabKey}' }"`;
    const at = template.indexOf(anchor);
    assert.ok(at >= 0, `模板里找不到页签 ${tabKey}（锚点：${anchor}）`);
    const end = template.indexOf('</button>', at);
    assert.ok(end > at, `页签 ${tabKey} 的 </button> 缺失`);
    return template.slice(at, end);
}

/** 取某个自闭合组件的整段（`<Tag … />`）。⭐ 必须切块，不能写
 *  `<Tag[\s\S]{0,600}?@save-vuln="saveVuln"` —— 那个"600 字符窗口"会越过本组件去命中
 *  下一个组件的绑定，注入后依然全绿（本护栏写第一版时就踩了这个假绿）。 */
function componentSection(tag: string): string {
    const at = template.indexOf(`<${tag}`);
    assert.ok(at >= 0, `模板里找不到组件 <${tag}>`);
    const end = template.indexOf('/>', at);
    assert.ok(end > at, `组件 <${tag}> 未找到自闭合 "/>"`);
    return template.slice(at, end + 2);
}

// ───────────────── ① 胶囊挂在「正确的」那三个页签上 ─────────────────

const EDITABLE_TABS = [
    { key: 'config', label: 'VulnConfig' },
    { key: 'goconfig', label: 'GoTemplate' },
    { key: 'wasmconfig', label: 'WasmTemplate' },
];

test('漏洞配置 / Go模板 / WASM模板 三个页签各自带编辑态胶囊', () => {
    for (const { key, label } of EDITABLE_TABS) {
        const sec = tabButtonSection(key);
        assert.ok(sec.includes(`editingTabKey === '${key}'`),
            `页签 ${key} 缺少 v-if="editingTabKey === '${key}'" —— 胶囊不会挂到这个页签上`);
        assert.ok(sec.includes('class="vuln-list-tab-capsule"'),
            `页签 ${key} 缺少胶囊容器 .vuln-list-tab-capsule`);
        assert.ok(sec.includes("$t('VulnList.Tab.EditingBadge')"),
            `页签 ${key} 的胶囊文案未走语言键 VulnList.Tab.EditingBadge（英文模式会显示中文）`);
        assert.ok(sec.includes('VulnList.Tab.' + label + "'"),
            `页签 ${key} 似乎已不是 ${label} 页签 —— 锚点切错了（护栏会假绿）`);
    }
});

test('其余页签不得出现胶囊（避免"到处都挂着正在编辑"）', () => {
    for (const key of ['list', 'pocstore', 'template', 'testConfig']) {
        const sec = tabButtonSection(key);
        assert.ok(!sec.includes('vuln-list-tab-capsule'),
            `页签 ${key} 混入了胶囊 —— 编辑态只应出现在 漏洞配置 / Go模板 / WASM模板`);
    }
});

test('胶囊的悬浮说明绑定了 editingCapsuleTip（并在脚本里传了 {name}）', () => {
    for (const { key } of EDITABLE_TABS) {
        assert.ok(tabButtonSection(key).includes(':title="editingCapsuleTip"'),
            `页签 ${key} 的胶囊未绑定 :title="editingCapsuleTip"`);
    }
    assert.match(script, /t\('VulnList\.Tab\.EditingTip',\s*\{\s*name\s*:/,
        'editingCapsuleTip 必须给 EditingTip 传 {name}（否则提示里显示空名字）');
});

// ───────────────── ② 状态来源：必须是"编辑态"，不是"选中态" ─────────────────

test('editingTabKey 由 editingVuln 派生，且不得引用 selectedVuln', () => {
    const body = computedBody('editingTabKey');
    assert.match(body, /editingVuln\.value/, 'editingTabKey 未从 editingVuln 派生 —— 胶囊失去了唯一事实来源');
    assert.ok(!/selectedVuln/.test(body),
        'editingTabKey 引用了 selectedVuln —— selectedVuln 是"当前选中的行"，单击任意一行就会变，'
        + '胶囊会随用户纯浏览而乱跳（这正是必须另立 editingVuln 的原因）');
});

test('页签路由：editingTabKey 与 editVulnInline 的映射必须逐字一致', () => {
    const order = (body: string) => (body.match(/'(goconfig|wasmconfig|config)'/g) || []).join(',');
    const a = order(computedBody('editingTabKey'));
    const b = order(fnBody('editVulnInline'));
    assert.equal(a, "'goconfig','wasmconfig','config'", `editingTabKey 的页签映射异常：${a}`);
    assert.equal(b, "'goconfig','wasmconfig','config'", `editVulnInline 的页签映射异常：${b}`);
    assert.equal(a, b,
        '编辑态胶囊的落点与 editVulnInline 实际跳转的页签映射不一致 —— 会出现"跳到漏洞配置、胶囊却挂在 Go模板"');
});

test('右键「编辑漏洞」与列表「编辑」都走 editVulnInline（唯一入口）', () => {
    assert.match(fnBody('ctxEditVuln'), /editVulnInline\(/,
        '右键菜单「编辑漏洞」未走 editVulnInline —— 编辑态不会被登记');
    assert.match(template, /@edit-vuln-inline="editVulnInline"/,
        '列表内「编辑」入口未绑定 editVulnInline —— 从列表按钮进入编辑时胶囊不出现');
    assert.match(fnBody('editVulnInline'), /beginEditVuln\(/,
        'editVulnInline 未调用 beginEditVuln —— 进入编辑态时胶囊不会出现');
});

// ───────────────── ③ 保存后必须消失（三条路径 + 共享保存入口） ─────────────────

test('三个页签共用同一个保存入口 saveVuln（一处清除即可覆盖三端）', () => {
    for (const [comp, name] of [['VulnConfigPanel', '漏洞配置'], ['VulnGoConfig', 'Go模板'], ['VulnWasmConfig', 'WASM模板']]) {
        assert.ok(componentSection(comp).includes('@save-vuln="saveVuln"'),
            `${name}（${comp}）未绑定 @save-vuln="saveVuln" —— 清除路径覆盖不到它`);
    }
});

test('保存/更新/清空/新增/删除同条 都必须退出编辑态', () => {
    assert.match(fnBody('saveVuln'), /endEditVuln\(\)/,
        'saveVuln 未调用 endEditVuln —— 保存后胶囊不消失（需求的核心验收点）');
    assert.match(fnBody('editVuln'), /endEditVuln\(\)/,
        'editVuln（UpdateVuln 路径）未调用 endEditVuln —— 从漏洞配置改完保存，胶囊仍在');
    assert.match(fnBody('clearConfig'), /endEditVuln\(\)/,
        'clearConfig 未调用 endEditVuln —— 用户清空表单放弃编辑后，胶囊还挂着');
    assert.match(fnBody('addVuln'), /endEditVuln\(\)/,
        'addVuln 未调用 endEditVuln —— 切到"新增"时胶囊会挂在别人的表单上误导用户');
    assert.match(fnBody('deleteVuln'), /endEditVuln\(\s*VulnIde\s*\)/,
        'deleteVuln 未按 VulnIde 退出编辑态 —— 删掉正在编辑的那一条后胶囊仍然挂着');
});

test('endEditVuln 支持"只清同一条"，删别的行不该打断当前编辑', () => {
    const body = fnBody('endEditVuln');
    assert.match(body, /editingVuln\.value\s*=\s*null/, 'endEditVuln 未真正清空 editingVuln');
    assert.match(body, /vulnIde\s*&&[\s\S]*?editingVuln\.value\.VulnIde\s*!==\s*String\(vulnIde\)[\s\S]*?return/,
        'endEditVuln 缺少"传了 VulnIde 则只清同一条"的守卫 —— 删除任意一行都会打断当前编辑');
});

// ───────────────── ④ 样式：真·胶囊（圆角 999px）+ 深色主题 + 窄窗不溢出 ─────────────────

test('胶囊样式是真胶囊（border-radius:999px）并含状态圆点', () => {
    const at = vulnListCss.indexOf('.vuln-list-tab-capsule {');
    assert.ok(at >= 0, 'VulnList.css 缺少 .vuln-list-tab-capsule 样式');
    const block = vulnListCss.slice(at, vulnListCss.indexOf('}', at));
    assert.match(block, /border-radius\s*:\s*999px/, '胶囊不是全圆角 —— 看起来是个普通小标签，不像胶囊');
    assert.match(block, /inline-flex/, '胶囊应为 inline-flex（否则圆点与文字对不齐）');
    const dotAt = vulnListCss.indexOf('.vuln-list-tab-capsule-dot {');
    assert.ok(dotAt >= 0, '缺少 .vuln-list-tab-capsule-dot 圆点样式');
    assert.match(vulnListCss.slice(dotAt, vulnListCss.indexOf('}', dotAt)), /border-radius\s*:\s*50%/,
        '状态圆点应为正圆');
});

test('胶囊不得使用常驻无限动画（常驻面板里的 keyframes 会一直跑帧）', () => {
    const at = vulnListCss.indexOf('.vuln-list-tab-capsule {');
    const block = vulnListCss.slice(at, vulnListCss.indexOf('}', at));
    assert.ok(!/animation\s*:/.test(block),
        '胶囊加回了 animation —— 本工作区明确禁止在常驻界面元素上跑无限动画（持续占 CPU 帧）');
    const dotAt = vulnListCss.indexOf('.vuln-list-tab-capsule-dot {');
    assert.ok(!/animation\s*:/.test(vulnListCss.slice(dotAt, vulnListCss.indexOf('}', dotAt))),
        '状态圆点加回了 animation —— 同上');
});

test('激活页签上的胶囊有专属配色（蓝底上的琥珀胶囊会很难看）', () => {
    assert.match(vulnListCss, /\.vuln-list-nav-tab\.vuln-list-active\s+\.vuln-list-tab-capsule\s*\{[\s\S]{0,200}rgba\(255,\s*255,\s*255/,
        '缺少"激活页签下胶囊换半透明白"的覆盖规则 —— 蓝底白字页签上胶囊会看不清');
});

test('深色主题有胶囊覆盖（漏了会白底白字/琥珀底发脏）', () => {
    assert.match(darkCss, /html\[data-tss-base=['\"]?dark['\"]?\]\s+\.vuln-list-tab-capsule\s*\{/,
        'theme-dark-auto.css 缺少 .vuln-list-tab-capsule 覆盖');
    assert.match(darkCss, /html\[data-tss-base=['\"]?dark['\"]?\]\s+\.vuln-list-tab-capsule-dot\s*\{/,
        'theme-dark-auto.css 缺少 .vuln-list-tab-capsule-dot 覆盖');
});

test('导航容器允许换行（7 个页签 + 临时变宽的胶囊，窄窗口下不得溢出）', () => {
    const at = vulnListCss.indexOf('.vuln-list-nav-tabs-wrapper');
    const block = vulnListCss.slice(at, vulnListCss.indexOf('}', at));
    assert.match(block, /flex-wrap\s*:\s*wrap/,
        '.vuln-list-nav-tabs-wrapper 缺少 flex-wrap:wrap —— 胶囊出现时页签整体变宽，窄窗口会横向溢出/重叠');
});

// ───────────────── ⑤ 语言包：两包齐备、占位符序列一致 ─────────────────

test('新增两个文案键在中英两包都存在，且都带 {name}', () => {
    const get = (o: any, k: string) => k.split('.').reduce((a: any, x: string) => (a ? a[x] : undefined), o);
    for (const key of ['VulnList.Tab.EditingBadge', 'VulnList.Tab.EditingTip']) {
        assert.equal(typeof get(cnPack, key), 'string', `cn 包缺少 ${key}`);
        assert.equal(typeof get(enPack, key), 'string', `en 包缺少 ${key}`);
        // 英文包里不得残留中文（漏了会"英文模式下显示中文"，不报错）
        assert.ok(!/[\u4e00-\u9fff]/.test(String(get(enPack, key))),
            `en 包的 ${key} 残留中文：${get(enPack, key)}`);
    }
    // 占位符序列一致：EditingTip 两包都必须是 {name}；EditingBadge 两包都不得带占位符
    for (const pack of [cnPack, enPack]) {
        assert.match(String(get(pack, 'VulnList.Tab.EditingTip')), /\{name\}/, 'EditingTip 缺少 {name} 占位符');
        assert.ok(!/\{[a-zA-Z]+\}/.test(String(get(pack, 'VulnList.Tab.EditingBadge'))),
            'EditingBadge 不得带占位符（调用处不传参，会原样显示 {xxx}）');
    }
});
