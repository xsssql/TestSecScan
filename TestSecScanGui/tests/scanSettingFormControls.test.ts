/**
 * tests/scanSettingFormControls.test.ts —— 设置页表单控件与「保存入口」护栏（2026-09-20）
 *
 * 由来（用户实测，两条独立问题）：
 *
 * ①「SQLite、Mysql、PostSql、单机模式、分布式模式 这些选项现在直接没有任何样式了，
 *    根本看不出来选中的是哪个」——
 *    真因不是样式丢了，而是**被 Bootstrap 残留规则裁掉**：
 *    `ScanSetting.css` 自行实现了 form-check/form-switch，并声明"已移除对 bootstrap 的依赖"，
 *    但 `main.ts` 仍全局 import bootstrap.min.css（其它 19 个组件在用），打包后 bootstrap 在后，
 *    于是 `.form-check .form-check-input{float:left;margin-left:-1.5em}`（特异性 0,2,0）
 *    压过本文件的 `.form-check-input`（0,1,0），把控件推到父容器左边之外，
 *    再被 `.form-check-inline{overflow:hidden}` 整块裁掉（Chrome 实测 rect.x = -24）。
 *    修法：用**带祖先选择器**的规则（scoped 会再追加属性选择器 → 0,3,0）压过 bootstrap。
 *
 * ②「专项设置里的 当前生效 应该随 高级设置>保存配置 一起保存，无需单独的保存/重新读取/恢复默认值」
 *    —— 改动集中在「保存入口只能有一个」与「没读到过真实值就绝不回写」这两条约束上。
 *
 * 为什么用源码级护栏：这两条都是**布局/接线**，纯函数单测证明不了；
 * 而它们的失效方式都是静默的 —— 控件被裁掉不报错、保存入口漏接线也不报错，
 * 只有人眼看界面才会发现（本轮的 ① 就是这么漏出去的）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

const css = readFileSync(p('../src/components/css/ScanSetting.css'), 'utf8');
const vue = readFileSync(p('../src/components/ScanSetting.vue'), 'utf8');
const template = vue.slice(vue.indexOf('<template>'), vue.lastIndexOf('</template>'));

// ───────────────── ① 表单控件外观（Bootstrap 已整体移除，见 noBootstrap.test.ts） ─────────────────

test('本文件自行实现的 form-check 仍然存在（抵消规则不是替代品）', () => {
  // 抵消规则只做"归零"，控件外观仍靠这一段；删掉它控件会变成裸的浏览器默认样式
  assert.ok(/\.form-check-input\s*\{[^}]*appearance:\s*none/.test(css),
    '缺少 .form-check-input{appearance:none} 的基础实现');
  assert.ok(/\.form-check-input\[type="radio"\]\s*\{/.test(css), '缺少单选框圆形外观');
  assert.ok(/\.form-check-input\[type="radio"\]:checked::after/.test(css), '缺少单选框选中圆点');
  assert.ok(/\.form-check-input\[type="checkbox"\]:checked::after/.test(css), '缺少复选框选中勾');
});

// ───────────────── ② 数据库密码：不回显、不提供眼睛、有气泡提示 ─────────────────

test('密码框不再提供"眼睛"显隐按钮（密码不回传，框里没有明文可看）', () => {
  assert.ok(!/showDBPassword/.test(vue),
    '仍残留 showDBPassword —— 数据库密码的显隐切换应已随"去掉眼睛图标"一并移除');
  assert.ok(!/toggleDBPasswordVisibility/.test(vue), '仍残留 toggleDBPasswordVisibility');
  // 2026-10-09（3.560）：通信密钥卡片经用户明确确认"已无用处，可直接删除"后**整块下线**，
  // 它的眼睛按钮（`othSet.showKey` / `toggleKeyVisibility`）随之消失 —— 这条断言已从
  // "必须保留"翻转为"必须不存在"。
  // ★ 反向断言只对**模板**做：脚本里那条"解释为何删除"的注释本身含 `toggleKeyVisibility` 字样，
  //   对整份源文件做 `!/toggleKeyVisibility/` 会**自我误伤**（与陷阱 20.13 / 21 同源，本项目第 4 次踩）。
  assert.ok(!/othSet\.showKey/.test(template), '通信密钥卡片已删除，模板里不应再有 showKey');
  assert.ok(!/toggleKeyVisibility/.test(template), '通信密钥卡片已删除，模板里不应再有 toggleKeyVisibility');
});

test('密码框带"未变更无需填写"的气泡提示', () => {
  const i = template.indexOf('common.passwordLabel');
  assert.ok(i >= 0, '模板里找不到密码标签');
  const block = template.slice(i, i + 900);
  assert.ok(/HintIcon/.test(block), '密码框缺少 HintIcon 气泡提示');
  assert.ok(/ScanSetting\.Hint\.DbPasswordUnchanged/.test(block),
    '密码框未引用 DbPasswordUnchanged 文案键');
});

test('密码提示文案在 cn/en 两包都有，英文无中文、都提到"未变更/留空"', () => {
  const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
  const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));
  const cnTxt = cn?.ScanSetting?.Hint?.DbPasswordUnchanged;
  const enTxt = en?.ScanSetting?.Hint?.DbPasswordUnchanged;
  assert.ok(typeof cnTxt === 'string' && cnTxt.length > 0, 'cn 包缺少 DbPasswordUnchanged');
  assert.ok(typeof enTxt === 'string' && enTxt.length > 0, 'en 包缺少 DbPasswordUnchanged');
  assert.ok(!/[\u4e00-\u9fff]/.test(enTxt), `en 包残留中文: ${enTxt}`);
  assert.ok(/未变更/.test(cnTxt) && /留空/.test(cnTxt), '中文提示应说明"未变更无需填写 / 留空沿用"');
  assert.ok(/blank|unchanged/i.test(enTxt), '英文提示应说明留空即未变更');
});

// ───────────────── ③ 专项设置：保存入口并入「高级设置 > 保存配置」 ─────────────────

test('「当前生效」卡片不再自带 保存配置 / 重新读取 / 恢复默认值 三个按钮', () => {
  const i = template.indexOf('common.currentlyActive');
  assert.ok(i >= 0, '模板里找不到「当前生效」卡片');
  const block = template.slice(i, i + 1200);
  for (const fn of ['saveSpecialConfig', 'resetSpecialConfig']) {
    assert.ok(!new RegExp(fn).test(block), `「当前生效」卡片仍调用 ${fn} —— 保存入口应只有一个`);
  }
  assert.ok(!/@click="loadSpecialConfig"/.test(block), '「当前生效」卡片仍有"重新读取"按钮');
  // 状态展示要保留（用户要的是去掉按钮，不是去掉卡片）
  assert.ok(/engineText\(specialForm\)/.test(block) && /scaText\(specialForm\)/.test(block),
    '「当前生效」的状态行被误删');
});

test('高级设置的「保存配置」显式带上 includeSpecial', () => {
  assert.ok(/saveNodeConfig\(\{\s*includeSpecial:\s*true\s*\}\)/.test(template),
    '「保存配置」按钮未传 includeSpecial —— 专项设置不会被一起保存');
  // 2026-10-15：saveNodeConfig 签名扩展为 `{ includeSpecial?, silent? }`（新增 silent 供隐式保存用），
  // 断言改为"接受 includeSpecial"而非逐字钉住整段签名，避免每次加选项都要改护栏。
  assert.ok(/async function saveNodeConfig\(opts:\s*\{[^}]*includeSpecial\?:\s*boolean[^}]*\}\s*=\s*\{\}\)/.test(vue),
    'saveNodeConfig 未接受 includeSpecial 参数');
});

test('隐式保存路径（页面编码即时生效）**不**提交专项设置', () => {
  // onEncodingChange 会自动调 saveNodeConfig()：那只是"改了个编码"，
  // 若也提交专项表单，就会把用户没打算动的专项配置一起写回。
  // 2026-10-15：调用形态带上 `{ silent: true }`（隐式保存不弹"保存成功"），
  // 判据核心是"**不带** includeSpecial"——必须继续按此断言。
  const i = vue.indexOf('function onEncodingChange')
  assert.ok(i >= 0, '缺少 onEncodingChange')
  const body = vue.slice(i, i + 500)
  const m = body.match(/void saveNodeConfig\(([^)]*)\)/)
  assert.ok(m, 'onEncodingChange 的隐式保存应调用 saveNodeConfig(...)')
  assert.ok(!/includeSpecial/.test(m![1]),
    `隐式保存不得带 includeSpecial（实际参数: ${m![1].trim()}）`);
});

test('未读到过真实值就绝不回写（防默认值覆盖用户真实配置）', () => {
  assert.ok(/const specialLoaded = ref\(false\)/.test(vue), '缺少 specialLoaded 守卫标记');
  assert.ok(/specialLoaded\.value = true/.test(vue), 'loadSpecialConfig 成功后未置 specialLoaded');
  const i = vue.indexOf('async function persistSpecialConfig');
  assert.ok(i >= 0, '缺少 persistSpecialConfig');
  const body = vue.slice(i, i + 700);
  assert.ok(/if \(!specialLoaded\.value\) return true/.test(body),
    'persistSpecialConfig 未在回写前检查 specialLoaded —— 用户没打开过专项设置 tab 时，' +
    '一次「保存配置」就会把真实的专项配置覆盖成默认值');
});

test('专项保存失败时不继续提交 GUI 配置（避免"一半保存成功"）', () => {
  const i = vue.indexOf('async function saveNodeConfig');
  const body = vue.slice(i, i + 2000);
  assert.ok(/await persistSpecialConfig\(\)/.test(body), 'saveNodeConfig 未调用 persistSpecialConfig');
  // 2026-10-15：失败分支除 `return false` 外还要**显式提示**"本次什么都没保存"
  // （原来只 return、配合 Log 字段名错位 ⇒ 用户完全不知道保存被中止）。
  assert.ok(/if \(!ok\)[\s\S]{0,400}?return false;/.test(body),
    '专项保存失败后应直接 return false，不应继续提交 GUI 配置');
  assert.ok(/ScanSetting\.Page\.SaveAborted/.test(body),
    '专项保存失败必须提示"本次保存已中止"（否则用户以为已保存）');
});

test('「当前生效」卡片给出"去顶部操作栏保存"的提示（避免用户找不到保存入口）', () => {
  // 2026-10-19（用户要求）：保存/撤销从「高级设置」页底部**上移到页面顶部的常驻操作栏**
  // （每个 tab 都有），因此提示文案里的落点从"高级设置页底部"改成"页面顶部"。
  assert.ok(/ScanSetting\.Hint\.SpecialSavedByAdvanced/.test(template),
    '「当前生效」卡片未提示保存入口在页面顶部操作栏');
  const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
  const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));
  const cnTxt = cn?.ScanSetting?.Hint?.SpecialSavedByAdvanced;
  const enTxt = en?.ScanSetting?.Hint?.SpecialSavedByAdvanced;
  assert.ok(typeof cnTxt === 'string' && cnTxt.length > 0, 'cn 包缺少 SpecialSavedByAdvanced');
  assert.ok(typeof enTxt === 'string' && enTxt.length > 0, 'en 包缺少 SpecialSavedByAdvanced');
  // 只有英文包不得残留中文（中文包本来就该是中文）
  assert.ok(!/[\u4e00-\u9fff]/.test(enTxt), `en 包的 SpecialSavedByAdvanced 残留中文: ${enTxt}`);
  // 提示必须点明"顶部"与"保存配置"，否则用户不知道该去哪
  assert.ok(/顶部/.test(cnTxt) && /保存配置/.test(cnTxt),
    `中文提示应点明「页面顶部的保存配置」，实际: ${cnTxt}`);
  assert.ok(/top/i.test(enTxt) && /Save configuration/i.test(enTxt),
    `英文提示应点明 Save configuration at the top，实际: ${enTxt}`);
});

test('保存/撤销入口常驻页面顶部（每个 tab 都能看到，不再只在高级设置页底部）', () => {
  // 2026-10-19 用户反馈："重置配置、保存配置 用户很难看到具体的配置按钮"。
  // 现改为 .settings-content 顶部的 sticky 操作栏：任意 tab 可见 + 吸附顶部（长页面滚动时也不消失）。
  const barIdx = template.indexOf('settings-action-bar');
  assert.ok(barIdx >= 0, '模板里缺少常驻操作栏 .settings-action-bar');
  assert.ok(/ScanSetting\.Page\.UnsavedChanges/.test(template) &&
            /ScanSetting\.Page\.ConfigInSync/.test(template),
    '操作栏未展示"有未保存的修改 / 已与控制器同步"状态');
  assert.ok(/ScanSetting\.Page\.RevertChanges/.test(template), '操作栏缺少「撤销修改」按钮');
  // 操作栏必须在**第一个 tab 面板之前**（即切到任意 tab 都看得见），且吸附顶部
  const firstPane = template.indexOf('settings-tab-pane');
  assert.ok(firstPane > barIdx, '操作栏应在各 tab 面板之前（否则切 tab 后就看不到了）');
  assert.ok(/\.settings-action-bar\s*\{[^}]*position:\s*sticky/.test(css),
    '.settings-action-bar 必须 position: sticky（长页面滚动时保存按钮不能跟着划走）');
  // 底部那一套按钮必须已移除（两个保存入口会让人怀疑"上面存了下面没存"）：
  // 整个模板里 `saveNodeConfig({ includeSpecial: true })` 只应出现一次，且在操作栏里。
  const saveCalls = template.match(/saveNodeConfig\(\{\s*includeSpecial:\s*true\s*\}\)/g) || [];
  assert.equal(saveCalls.length, 1,
    `「保存配置」按钮应只在顶部操作栏出现一次，实际 ${saveCalls.length} 处（底部旧按钮未删？）`);
  assert.ok(/settings-action-bar[\s\S]{0,600}?saveNodeConfig\(\{\s*includeSpecial:\s*true\s*\}\)/.test(template),
    '顶部操作栏里的保存按钮必须提交整份配置（includeSpecial）');
});

test('窗口过小时不再裁切内容（滚动权已在 ScanSetting.css 拿回）', () => {
  // 2026-10-19 实测：760×470 的窗口里 .settings-main-container 的 scrollWidth(468) >
  // clientWidth(404)，而 App.vue 的 `.app-content-panel > *` 是 overflow:hidden
  // ⇒ 64px 内容被静默裁掉、连横向滚动条都没有。这里用源码级护栏钉住补救规则。
  assert.ok(/\.app-content-panel\s*>\s*\.settings-main-container\s*\{[^}]*overflow:\s*auto/.test(css),
    '缺少"夺回滚动权"规则（App.vue 的 overflow:hidden 会把窄窗口下的设置内容裁掉）');
  assert.ok(/\.settings-sidebar\s*\{[^}]*overflow-y:\s*auto/.test(css),
    '侧边栏缺 overflow-y:auto（矮窗口下最后一个 tab 按钮够不着）');
  assert.ok(/\.settings-row-fixed\s*\{[^}]*flex-wrap:\s*wrap/.test(css),
    '固定并排行缺 flex-wrap（窄窗口下右列会被裁掉而不是换行）');
});

test('默认白/黑名单域名不得在前端硬编码默认值（内置默认由控制器一次性种入）', () => {
  // 2026-10-19 用户需求：默认黑名单域名（Google/Chrome 后台请求等）只在**首次安装/启动**出现，
  // 用户删空后必须保持空。因此默认值只能由控制器按"持久化标记"种入一次
  // （service/DefaultBlackWhiteDomains.go），前端**不得**自带一份默认域名 ——
  // 前端硬编码会造成两种坏结果：① 被第一次配置下发覆盖、纯摆设；
  // ② 若被当成兜底，用户删空后又会"长回来"（正是用户明确禁止的）。
  // 注意：文件里 `DefDomainListBlackWhite:` 先后出现在 SetState 接口声明与初始值两处，
  // 这里要盯的是**初始值**（`DefDomainListBlackWhite: []`），故直接按该形态定位。
  const i = vue.indexOf('DefDomainListBlackWhite: [],');
  assert.ok(i >= 0,
    '默认白/黑名单域名的初始值必须是空数组 `[]`（默认值由控制器按标记一次性种入，前端不得自带一份）');
  // 盯住这一行的中括号内容必须为空（不能只看"后面 200 字符里没有域名"——
  // 紧随其后的 `newDomain` 初始化里本来就有 BlackWhiteDomain 字段）
  const open = i + 'DefDomainListBlackWhite: ['.length;
  const close = vue.indexOf(']', open);
  assert.ok(close >= open, '找不到数组结束括号');
  assert.equal(vue.slice(open, close).trim(), '',
    '默认白/黑名单域名的初始数组必须为空（旧实现在这里塞了 example.com / malicious.com）');
});
