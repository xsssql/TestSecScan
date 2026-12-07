/**
 * 用户中心 · 注册邮箱字段 / 找回密码（2026-11-03）
 *
 * 钉住这些**坏了也不报错**的形态：
 *   ① 平台配置好 SMTP（= 启用邮箱验证码注册）后，GUI 打开用户中心必须主动刷新
 *      VulnAuthOptions，而不是等用户先点一次注册/找回密码 tab —— 否则登录页的
 *      「忘记密码？」与注册页的邮箱字段会因旧缓存一直不显示；
 *   ② 「忘记密码？」必须用系统浏览器打开会员中心的找回页（?mode=reset），
 *      不再只切到应用内表单；控制器未下发 resetURL 时回退应用内表单（入口不能变死链）；
 *   ③ 控制器 VulnAuthOptionsResult 必须下发 resetURL，地址与网站登录页路由逐字一致。
 *
 * 跑法：
 *   cd TestSecScanGui && node --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/userCenterResetSource.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vueRaw = read('../src/components/UserCenter.vue')
const ctlRaw = read('../../TestSecController/dispatch/PocMarketProxy.go')

/** 剥掉 JS/HTML 注释（等长空白替换，避免偏移），防止注释里的关键字让断言假绿。 */
function stripComments(src: string): string {
  return src
    .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
}

const vue = stripComments(vueRaw)
const ctl = stripComments(ctlRaw)

/** 从 anchor 起按括号配平取函数体。 */
function funcBody(src: string, anchor: string): string {
  const at = src.indexOf(anchor)
  assert.ok(at >= 0, `源码中应存在 ${anchor}`)
  const open = src.indexOf('{', at)
  assert.ok(open >= 0, `${anchor} 后应有函数体`)
  let depth = 0
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++
    else if (src[i] === '}') {
      if (--depth === 0) return src.slice(at, i + 1)
    }
  }
  throw new Error(`${anchor} 括号不配平`)
}

test('① 打开用户中心即刷新平台能力（不等点击注册 tab）', () => {
  const toggle = funcBody(vue, 'function toggleOpen(')
  assert.match(toggle, /refreshAuthOptions\(\)/,
    'toggleOpen 打开面板时必须刷新 VulnAuthOptions（否则 SMTP 配好后邮箱字段仍不显示）')

  const onOpen = vue.slice(vue.indexOf("eventBus.on('open-user-center'"))
  assert.match(onOpen.slice(0, 600), /refreshAuthOptions\(\)/,
    "open-user-center 事件打开面板时也必须刷新 VulnAuthOptions")
})

test('② 登录页「忘记密码？」改用浏览器打开找回页，失败回退应用内表单', () => {
  assert.match(vue, /<a @click="openResetPage">\{\{ \$t\('UserCenter\.Action\.ForgotPassword'\) \}\}<\/a>/,
    '忘记密码入口必须绑定 openResetPage（不能只切应用内 forgot tab）')

  const fn = funcBody(vue, 'function openResetPage(')
  assert.match(fn, /resetURL\.value/, 'openResetPage 必须读取控制器下发的 resetURL')
  assert.match(fn, /openExternal\(url\)/, 'openResetPage 必须调用系统浏览器 openExternal')
  assert.match(fn, /switchTab\('forgot'\)/, '没有 resetURL 时必须回退应用内找回表单（不能是死链）')
})

test('③ VulnAuthOptionsResult 必须接收 resetURL', () => {
  const handler = vue.slice(vue.indexOf("m.CommandA === 'VulnAuthOptionsResult'"))
  assert.match(handler.slice(0, 400), /d\.resetURL/,
    'GUI 必须从 VulnAuthOptionsResult 读取 resetURL，否则浏览器入口永远拿不到地址')
})

test('⑤ 验证码有效期跟随平台配置（不写死 5 分钟）', () => {
  const handler = vue.slice(vue.indexOf("m.CommandA === 'VulnAuthOptionsResult'"))
  assert.match(handler.slice(0, 400), /d\.codeTTL/,
    'GUI 必须从 VulnAuthOptionsResult 读取 codeTTL，否则有效期改了界面仍显示 5 分钟')
  assert.match(vue, /UserCenter\.Hint\.EmailCodeRule', \{ minutes: codeTTLMinutes \}/,
    '验证码提示必须用 codeTTLMinutes 插值（写死 5 分钟会在后台改有效期后显示错误）')
})

test('④ 控制器 VulnAuthOptions 下发与会员中心路由一致的 resetURL', () => {
  const fn = funcBody(ctl, 'func (fun *ScanFunService) VulnAuthOptions(')
  assert.match(fn, /"resetURL"/, 'VulnAuthOptionsResult 必须带 resetURL')
  assert.match(fn, /\/user\/login\?mode=reset/, 'resetURL 必须指向会员中心找回密码页（?mode=reset）')
})
