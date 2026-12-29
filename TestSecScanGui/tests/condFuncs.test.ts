/**
 * tests/condFuncs.test.ts —— 条件/模板编辑器补全 + 漏洞配置面板索引落在护栏（2026-10-16）
 *
 * 背景（用户报障两条）：
 *  1. 「附加参数 / POC执行条件 / 对比值」输入关键字时**不再弹函数列表（连带函数说明）**，
 *     只有输入 `$` 才弹变量候选 —— 触发判定此前只有 `{`/`$` 两个入口；
 *  2. 「请求包配置」「匹配规则 (POC)」后面的下拉框**没有默认选中第一个**：
 *     切 POC 时索引沿用上一个 POC 的值（面板 v-show 常驻不重建），越界后下拉框空白、
 *     请求包卡片因为有 `configs[idx] || null` 兜底为 null 被整块隐藏 = "卡片里全是空的"。
 *
 * 这两类都是"改坏了不报错、只是界面不对"的逻辑，故把触发判定、插入口径、索引收敛
 * 抽成纯函数并用本文件钉死；同时用源码级断言保证**组件真的调用它们**（否则抽出来也没用）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
    COND_FUNCS,
    COND_VARS,
    applyCondCompletion,
    computeCondCompletion,
    computeCondCompletionAll,
    stripCompletionPrefix,
    collectTplVars,
    XSS_MARK_SNIPPET,
} from '../src/components/js/utils/condFuncs.ts'
import { clampListIndex } from '../src/components/js/utils/vulnConfigIndex.ts'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')
const cnPack = JSON.parse(read('../GuiConfig/language/cn.json'))
const enPack = JSON.parse(read('../GuiConfig/language/en.json'))

const fn = (name: string) => COND_FUNCS.find((f) => f.name === name)!

// ───────────────── ① 三种触发形态 ─────────────────

test('触发：输入 `{` 之后出函数列表（保留原行为）', () => {
    const r = computeCondCompletion('{rand', 5)
    assert.ok(r && r.style === 'single' && r.partial === 'rand', JSON.stringify(r))
    assert.deepEqual(r!.list.map((i) => i.name).sort(), ['randAlpha', 'randAlphaNum', 'randChoice', 'randInt', 'randNum', 'randUserAgent', 'randstr'].sort())
})

// ───────────────── ①c 反连 / dnslog 与按用途检索（2026-12-20 用户报障） ─────────────────
// 用户在「附加参数」里按 Ctrl+Q 找不到任何 dnslog 函数：引擎早就支持 oobDomain/oobToken/oobURL，
// 是这份清单漏收。匹配规则侧有 MatchType=oob，清单里没有对应函数等于"有判定没变量"。

test('反连函数：oobDomain / oobToken / oobURL 及兼容别名都在清单里', () => {
    for (const name of ['oobDomain', 'oobToken', 'oobURL', 'interactsh', 'oast']) {
        assert.ok(fn(name), `缺反连函数 ${name}`)
        assert.equal(fn(name).ret, 'string')
        assert.equal(fn(name).args, undefined, '反连函数无参数')
    }
    // `$` 变量候选里也要有：引擎把同一组值注入成变量，请求与匹配阶段都能引用
    for (const v of ['oobDomain', 'oobToken', 'oobURL', 'payload']) assert.ok(COND_VARS.includes(v), `缺变量候选 ${v}`)
})

test('按用途检索：输入 dns / dnslog / xss 能筛出对应函数（不必记住函数名）', () => {
    const names = (text: string) => computeCondCompletion(text, text.length)!.list.map((i) => i.name)
    for (const word of ['dns', 'dnslog', 'oo']) {
        const got = names(word)
        for (const name of ['oobDomain', 'oobToken', 'oobURL']) assert.ok(got.includes(name), `${word} 应筛出 ${name}，实际 ${got}`)
    }
    assert.ok(names('xss').includes('randAlphaNum'), 'xss 应筛出随机标记函数')
    // 快捷键全量列表打开后继续输入，也按关键字过滤
    assert.ok(computeCondCompletionAll('', 0, true).list.length === COND_FUNCS.length)
    assert.ok(computeCondCompletionAll('dns', 3, true).list.map((i) => i.name).includes('oobDomain'))
    // 单个字符不触发关键字匹配（避免一个字母筛出大半个清单）
    assert.equal(computeCondCompletion('x', 1), null)
})

test('collectTplVars：从附加参数收集 $name = ... 定义的变量（匹配规则要引用请求里的随机标记）', () => {
    const vars = collectTplVars('$xssMark = randAlphaNum(8)\n$dnslog=oobDomain()', '$xssMark = randAlphaNum(8)', '', undefined)
    assert.deepEqual(vars, ['xssMark', 'dnslog'], '去重、跨段、容忍空值')
    assert.deepEqual(collectTplVars('$a == $b'), [], '比较运算不是定义')
    assert.equal(XSS_MARK_SNIPPET, '$xssMark = randAlphaNum(8)')
})

test('触发：输入 `$` 之后出变量候选（保留原行为）', () => {
    const r = computeCondCompletion('$Ba', 3)
    assert.ok(r && r.style === 'var' && r.list.map((i) => i.name).includes('BaseURL'), JSON.stringify(r))
})

test('触发（本次新增）：直接输入关键字也出函数列表，且带函数说明键', () => {
    const r = computeCondCompletion('randI', 5)
    assert.ok(r && r.style === 'word', '输入 2 个以上标识符字符应触发函数列表')
    assert.equal(r!.list.length, 1)
    assert.equal(r!.list[0].name, 'randInt')
    assert.equal(r!.list[0].descKey, 'CondFn.randInt', '函数说明（注释）随候选一起给出')
    assert.equal(r!.list[0].ret, 'number')
})

test('触发：关键字大小写不敏感，前缀无匹配时不弹（不打扰普通文字输入）', () => {
    assert.equal(computeCondCompletion('RANDI', 5)!.list[0].name, 'randInt')
    // 普通载荷文字不是任何函数前缀 → 不弹（例如 body 里的 admin / user）
    assert.equal(computeCondCompletion('admin', 5), null)
    assert.equal(computeCondCompletion('{"user":"admin"', 15), null)
})

test('触发：单个字符不弹；已写完的词（后面是词字符/}/左括号）不弹', () => {
    assert.equal(computeCondCompletion('r', 1), null, '1 个字符太泛，不弹')
    // {{BaseURL}} 里把光标停在词中间：后面是 `}` → 不弹
    const inside = '{{BaseURL}}'
    assert.equal(computeCondCompletion(inside, '{{Base'.length), null)
    assert.equal(computeCondCompletion('{GetB' + 'ody}', 5), null)
    // 已写完的调用 isJson()：光标在 `(` 之前不弹
    const call = 'isJson()'
    assert.equal(computeCondCompletion(call, 'isJson'.length), null)
})

test('触发：`{` 后已输入部分名为空且不是刚打完花括号时不弹（JSON 正文不再弹满屏函数）', () => {
    // 旧实现：这两例都会把 83 个函数全弹出来（每敲一个引号弹一次）
    assert.equal(computeCondCompletion('{"user":"admin"', 15), null, 'JSON 正文不弹函数列表')
    assert.equal(computeCondCompletion('{GetBody()', 10), null, '括号之后不弹')
    // 但"刚打完花括号"是**有意**的打开手势：仍要弹全量函数列表
    assert.equal(computeCondCompletion('{', 1)!.list.length, COND_FUNCS.length)
    assert.equal(computeCondCompletion('x={{', 4)!.list.length, COND_FUNCS.length)
})

test('触发：已被空格 / 右花括号闭合的语境不弹（保留原行为）', () => {
    assert.equal(computeCondCompletion('{a b', 4), null)
    assert.equal(computeCondCompletion('{{a}} rand', 8), null)
})

test('触发：附加参数里用户定义的 $ 变量进入变量候选', () => {
    const r = computeCondCompletion('$user', 5, ['username'])
    assert.ok(r && r.style === 'var')
    assert.deepEqual(r!.list.map((i) => i.name), ['username'])
})

// ───────────────── ①b 快捷键全量列表（2026-10-23 用户诉求） ─────────────────

test('快捷键：无条件列出全部函数（空输入 / JSON 正文 / 已闭合语境都不受防噪音规则限制）', () => {
    const cases = ['', '{"user":"admin"', '{{BaseURL}}', 'isJson()', 'x={rand', 'admin']
    for (const text of cases) {
        const r = computeCondCompletionAll(text, text.length)
        assert.equal(r.list.length, COND_FUNCS.length,
            `快捷键必须列出全部函数，实际 ${r.list.length}/${COND_FUNCS.length}：${JSON.stringify(text)}`)
    }
})

test('快捷键：按光标前语境选择替换形态；继续输入时才按前缀过滤', () => {
    // 裸标识符：首次打开给全量，继续输入（filterByPartial=true）才过滤
    const bare = computeCondCompletionAll('randI', 5)
    assert.equal(bare.style, 'word')
    assert.equal(bare.partial, 'randI')
    assert.equal(bare.list.length, COND_FUNCS.length, '刚按快捷键应看到全部函数')
    assert.deepEqual(computeCondCompletionAll('randI', 5, true).list.map((i) => i.name), ['randInt'])

    // `{` 语境：style=single，插入时会吃掉 `{rand`
    const brace = computeCondCompletionAll('x={rand', 7, true)
    assert.equal(brace.style, 'single')
    assert.equal(brace.partial, 'rand')
    assert.ok(brace.list.map((i) => i.name).includes('randInt'))

    // `$` 语境：style=var，插入时吃掉 `$Ba`（快捷键仍然给函数，变量走 `$` 自然触发）
    const dollar = computeCondCompletionAll('$Ba', 3)
    assert.equal(dollar.style, 'var')
    assert.equal(dollar.partial, 'Ba')
    assert.equal(dollar.list.length, COND_FUNCS.length)
})

// ───────────────── ② 插入口径（含本次新增的 key 前缀裁剪） ─────────────────

test('插入：关键字触发时替换掉裸前缀（不得插成 randrandInt(...)）', () => {
    const out = applyCondCompletion({ value: 'randI', caret: 5, item: { kind: 'fn', ...fn('randInt') } as any, style: 'word' })
    assert.equal(out.value, 'randInt(min, max)')
    assert.deepEqual([out.selStart, out.selEnd], [8, 11], '首个参数应被选中便于覆盖')
})

test('插入：`{` 触发时吃掉触发符（保留原行为）', () => {
    const out = applyCondCompletion({ value: 'x={randI', caret: 8, item: { kind: 'fn', ...fn('randInt') } as any, style: 'single' })
    assert.equal(out.value, 'x=randInt(min, max)')
})

test('插入：$ 触发时替换整段变量名（保留原行为）', () => {
    const out = applyCondCompletion({
        value: 'a=$Ba', caret: 5,
        item: { kind: 'var', name: 'BaseURL', sig: '', descKey: 'CondFn.Variable', ret: 'var' },
        style: 'var',
    })
    assert.equal(out.value, 'a=$BaseURL')
    assert.equal(out.selStart, out.value.length)
})

test('插入：无参函数插入 func() 且光标落在括号内', () => {
    const out = applyCondCompletion({ value: 'isJ', caret: 3, item: { kind: 'fn', ...fn('isJson') } as any, style: 'word' })
    assert.equal(out.value, 'isJson()')
    assert.equal(out.selStart, 7)
    assert.equal(out.selEnd, 7)
})

test('前缀裁剪：三种形态各只吃自己那段（前缀规则只有一份实现）', () => {
    assert.equal(stripCompletionPrefix('x={rand', 'single'), 'x=')
    assert.equal(stripCompletionPrefix('x=$var', 'var'), 'x=')
    assert.equal(stripCompletionPrefix('x=rand', 'word'), 'x=')
})

// ───────────────── ③ 候选数据的说明键必须双语齐备 ─────────────────

test('每个候选函数的说明键在 cn/en 中都存在（缺键会显示裸键）', () => {
    const leaf = (pack: any, key: string) => key.split('.').reduce((o: any, k) => (o == null ? undefined : o[k]), pack)
    const missingCn: string[] = []
    const missingEn: string[] = []
    for (const f of COND_FUNCS) {
        if (typeof leaf(cnPack, f.descKey) !== 'string') missingCn.push(f.descKey)
        if (typeof leaf(enPack, f.descKey) !== 'string') missingEn.push(f.descKey)
    }
    assert.deepEqual(missingCn, [], '缺中文说明')
    assert.deepEqual(missingEn, [], '缺英文说明')
    // 变量候选与下拉页脚/空态文案同样是新增可见文案
    for (const key of ['CondFn.Variable', 'CondFn.NoMatch', 'CondFn.AllHeader', 'CondFn.FooterAll', 'CondFn.FooterEsc', 'CondFn.FooterKeys']) {
        assert.equal(typeof leaf(cnPack, key), 'string', `缺中文 ${key}`)
        assert.equal(typeof leaf(enPack, key), 'string', `缺英文 ${key}`)
    }
    assert.ok(COND_VARS.length > 0)
})

// ───────────────── ④ 漏洞配置面板索引收敛 ─────────────────

test('clampListIndex：越界回第一项；合法索引不动；空/非法输入回 0', () => {
    assert.equal(clampListIndex(2, 1), 0, '上一个 POC 的第 3 包 → 新 POC 只有 1 包 ⇒ 回第一项')
    assert.equal(clampListIndex(1, 3), 1, '合法索引不得被改动（新增后指向新项是期望行为）')
    assert.equal(clampListIndex(2, 3), 2)
    assert.equal(clampListIndex(-1, 3), 0)
    assert.equal(clampListIndex(0, 0), 0)
    assert.equal(clampListIndex(undefined, 3), 0)
    assert.equal(clampListIndex(NaN, 3), 0)
})

test('面板接线：切 POC 回第一项 + 越界夹取（改坏不报错，只能靠源码护栏）', () => {
    const panel = read('../src/components/subcomponent/VulnList/Vuln_Config_Panel.vue')
    assert.ok(panel.includes('clampListIndex'), '面板必须用 clampListIndex 收敛索引')
    assert.ok(/ide !== prev\[0\][\s\S]{0,120}currentRequestIndex\.value = 0/.test(panel), '切 POC 必须把请求包索引复位为 0')
    assert.ok(/ide !== prev\[0\][\s\S]{0,160}currentMatchRuleIndex\.value = 0/.test(panel), '切 POC 必须把匹配规则索引复位为 0')
})

test('请求包面板：卡片兜底第一项 + 下拉框用收敛后的索引 + 选项标签走语言键', () => {
    const req = read('../src/components/subcomponent/VulnList/VulnRequestConfig.vue')
    assert.ok(req.includes('configs[props.currentIndex] || configs[0] || null'), '请求包卡片必须有第一项兜底（否则整块空白）')
    assert.ok(req.includes(':value="effectiveIndex"'), '下拉框必须绑收敛后的索引（越界时显示第一项）')
    assert.ok(req.includes("common.requestPacketN"), '选项标签必须走语言键（原先是硬编码中文）')
    assert.ok(!/请求包 \{\{/.test(req), '不得再硬编码「请求包 N」')
    assert.ok(/watch\(effectiveIndex/.test(req), '请求方式下拉必须跟随实际展示的那一项')
})

test('匹配规则面板：下拉框同样用收敛后的索引', () => {
    const match = read('../src/components/subcomponent/VulnList/VulnMatchConfig.vue')
    assert.ok(match.includes(':value="effectiveIndex"'), '下拉框必须绑收敛后的索引')
    assert.ok(match.includes("list[props.currentIndex] || list[0] || null"), '规则卡片保留第一项兜底')
})

test('编辑器接线：CondEditor 走纯函数且不再硬编码下拉页脚中文', () => {
    const cond = read('../src/components/subcomponent/VulnList/CondEditor.vue')
    assert.ok(cond.includes('computeCondCompletion') && cond.includes('applyCondCompletion'),
        '触发与插入必须走 condFuncs（两处各写一份必然漂移）')
    assert.ok(cond.includes('@/components/js/utils/condFuncs'), '必须从工具模块导入')
    assert.ok(!/无匹配函数\/变量/.test(cond) && !/按 Esc 键退出/.test(cond), '页脚/空态文案不得再硬编码中文')
    assert.ok(cond.includes("$t('CondFn.NoMatch')") && cond.includes("$t('CondFn.FooterEsc')"), '页脚/空态必须走语言键')
})

test('编辑器接线：Ctrl+Q / Alt+/ 打开全部函数（用户笔记本无 Ctrl+Space）', () => {
    const cond = read('../src/components/subcomponent/VulnList/CondEditor.vue')
    assert.ok(cond.includes('computeCondCompletionAll'), '快捷键全量列表必须走 condFuncs 的纯函数')
    assert.ok(/e\.ctrlKey\s*&&\s*\(e\.code === 'KeyQ'/.test(cond), '必须支持 Ctrl+Q 快捷键')
    assert.ok(/e\.altKey\s*&&\s*\(e\.code === 'Slash'/.test(cond), '必须保留 Alt+/ 兜底快捷键')
    assert.ok(cond.includes("$t('CondFn.AllHeader'") && cond.includes("$t('CondFn.FooterAll')"),
        '全量列表的总数标题与快捷键提示必须走语言键')
})
