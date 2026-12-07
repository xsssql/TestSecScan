/**
 * PluginFsSandbox 总开关保存护栏（2026-10-29 用户报障）
 *
 * 报障：插件商店 > 设置 >「插件默认权限（总开关）」，下方条目列表为空时，
 * 只打开/关闭某个默认权限开关，顶部「保存」仍然禁用（点不了）。
 * 根因是保存按钮只依赖 `dirty`，而总开关的改动仅靠 `[master, entries]` 的深度 watch
 * ——列表为空时该 watch 曾被漏掉。修法：四个总开关显式 `@change="markDirty"`，
 * 直接置脏；同时给加载请求加超时兜底，避免回包丢失时 `loading` 永久为 true。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/pluginFsSandboxMasterSave.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const GUI = fileURLToPath(new URL('..', import.meta.url))
const SRC = fs.readFileSync(
  path.join(GUI, 'src/components/subcomponent/PluginStore/PluginFsSandbox.vue'),
  'utf-8'
)

test('四个总开关都必须显式 @change="markDirty"（列表为空时也能置脏）', () => {
  for (const k of ['read', 'write', 'create', 'exec']) {
    const re = new RegExp(`v-model="master\\.${k}"[^>]*@change="markDirty"`)
    assert.ok(re.test(SRC), `总开关 master.${k} 缺少 @change="markDirty"`)
  }
  assert.ok(
    /function markDirty\(\)\s*\{[\s\S]{0,80}?dirty\.value = true/.test(SRC),
    'markDirty 必须直接置 dirty（不能只依赖深度 watch）'
  )
})

test('保存按钮仍以 loading/dirty 为门槛，总开关置脏后即可点击', () => {
  assert.ok(
    /:disabled="loading \|\| !dirty"/.test(SRC),
    '保存按钮的禁用条件应保持 loading || !dirty（markDirty 负责置脏）'
  )
})

test('加载请求必须有超时兜底，且回包会清理定时器', () => {
  assert.ok(/loadTimer = window\.setTimeout/.test(SRC), 'load() 必须设置超时定时器')
  assert.ok(/function clearLoadTimer\(\)/.test(SRC), '必须有 clearLoadTimer')
  const getHandler = SRC.slice(SRC.indexOf("on('GetPluginFsSandboxResult'"))
  assert.ok(getHandler.includes('clearLoadTimer()'), 'Get 回包必须清理加载定时器')
  assert.ok(/loading\.value = false/.test(getHandler), 'Get 回包必须解除 loading')
  assert.ok(/onUnmounted\(\(\) => \{[\s\S]*?clearLoadTimer\(\)/.test(SRC), '卸载时必须清理定时器')
})
