/**
 * tests/cliHelp.test.ts —— GUI 命令行帮助（2026-11-02）
 *
 * `TestSecScan.exe help|-h|-help|--help|/?` 必须在任何初始化之前被识别；
 * 帮助正文必须包含分布式注册的三个关键入口（控制器开窗口令、节点 -token、GUI 设置路径）。
 *
 * 运行：node --experimental-strip-types tests/cliHelp.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { guiHelpText, isHelpArg } from '../electron/eleMain/cliHelp.ts'

test('isHelpArg: 四端统一帮助参数', () => {
  for (const a of ['help', '-h', '-help', '--help', '/?', ' HELP ']) {
    assert.equal(isHelpArg([a]), true, `${a} 应识别为帮助`)
  }
  for (const a of ['', '-debug', '--no-components', 'helpme', 'distributed']) {
    assert.equal(isHelpArg([a]), false, `${a} 不应识别为帮助`)
  }
  assert.equal(isHelpArg(['--debug', '--', 'help']), true, '参数中间出现 help 也应识别')
})

test('guiHelpText: 包含 GUI 分布式注册路径与节点命令', () => {
  const text = guiHelpText('TestSecScan.exe')
  assert.ok(text.includes('TestSecScan.exe'))
  assert.ok(text.includes('TestSecController enroll open'))
  assert.ok(text.includes('倒计时 10 秒'))
  assert.ok(text.includes('注册到控制器'))
  assert.ok(text.includes('-controller'))
  assert.ok(text.includes('-token'))
  assert.ok(text.includes('GuiConfig/config.yaml'))
  // 中英双语：英文段落也要在（GUI 帮助不依赖语言包，双语并列输出）
  assert.ok(text.includes('Register with controller'))
  assert.ok(text.includes('waits 10 seconds'))
  assert.ok(text.includes('同一个口令在有效期内可注册多个节点'))
  assert.ok(text.includes('ctl.TcpSec.ServerNames'))
  assert.ok(text.includes('One token can register multiple nodes'))
})
