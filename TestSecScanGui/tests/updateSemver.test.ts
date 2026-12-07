/**
 * updateSemver.test.ts —— GUI 侧语义化版本比较
 *
 * 用例全部来自工作区共享文件 `shared/semver-vectors.json`，与 Go 侧
 * TestSecVulnService/internal/upgrade/semver_test.go **读同一份数据**。
 * 因此本测试同时承担两个职责：
 *   1. 验证 GUI 侧实现正确；
 *   2. 验证两端实现没有漂移（任一侧改了算法，那一侧测试就会红）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  parseVersion, isValidVersion, compareVersions, comparableVersions, highestVersion, isPrerelease,
} from '../electron/eleMain/update/semver.ts'
import { loadSharedVectors } from './helpers/sharedVectors.ts'

interface SemverVectors {
  compare: Array<{ a: string; b: string; want: number }>
  valid: Array<{ v: string; want: boolean }>
  highest: Array<{ list: string[]; want: string }>
}

const vectors = loadSharedVectors<SemverVectors>('semver-vectors.json')

test('共享向量文件非空（防止静默读到空数组导致断言全过）', () => {
  assert.ok(vectors.compare.length >= 30, `compare 用例偏少：${vectors.compare.length}`)
  assert.ok(vectors.valid.length >= 15, `valid 用例偏少：${vectors.valid.length}`)
  assert.ok(vectors.highest.length >= 5, `highest 用例偏少：${vectors.highest.length}`)
})

test('compare 与共享向量逐条一致（含反对称性）', () => {
  for (const c of vectors.compare) {
    const got = compareVersions(c.a, c.b)
    assert.equal(got, c.want, `compareVersions(${c.a}, ${c.b}) 应为 ${c.want}，得到 ${got}`)
    // 注意：want 为 0 时 `-0` 在严格断言下 !== 0（SameValue 语义），必须先归一化
    const wantRev = c.want === 0 ? 0 : -c.want
    const rev = compareVersions(c.b, c.a)
    assert.equal(rev, wantRev, `compareVersions(${c.b}, ${c.a}) 应满足反对称性 ${wantRev}，得到 ${rev}`)
  }
})

test('isValidVersion 与共享向量逐条一致', () => {
  for (const c of vectors.valid) {
    assert.equal(isValidVersion(c.v), c.want, `isValidVersion(${JSON.stringify(c.v)}) 应为 ${c.want}`)
  }
})

test('highestVersion 与共享向量逐条一致', () => {
  for (const c of vectors.highest) {
    assert.equal(highestVersion(c.list), c.want, `highestVersion(${JSON.stringify(c.list)}) 应为 ${c.want}`)
  }
})

test('非法版本必须返回 null 而不是当作相等', () => {
  assert.equal(compareVersions('1.0.0', 'not-a-version'), null)
  assert.equal(compareVersions('not-a-version', '1.0.0'), null)
  assert.equal(compareVersions('', ''), null)
  // 非字符串输入也不能抛异常
  assert.equal(compareVersions(null as any, '1.0.0'), null)
  assert.equal(compareVersions('1.0.0', undefined as any), null)
})

test('宽松形态必须可解析（真机版本号不能因格式被判非法）', () => {
  for (const s of ['1', '1.0', '1.0.0', 'v1.0.0', '0.1.0-p4', '1.3.0-rc.1']) {
    assert.ok(isValidVersion(s), `${s} 应可解析`)
  }
})

test('解析字段与原始字符串', () => {
  const v = parseVersion(' v1.2.3-rc.1+build.7 ')!
  assert.ok(v)
  assert.equal(v.major, 1)
  assert.equal(v.minor, 2)
  assert.equal(v.patch, 3)
  assert.equal(v.build, 'build.7')
  assert.deepEqual(v.pre, ['rc', '1'])
  assert.ok(isPrerelease(v))
  assert.equal(v.raw, 'v1.2.3-rc.1+build.7')

  const formal = parseVersion('1.2.3')!
  assert.equal(isPrerelease(formal), false)
})

test('超长数字串必须判非法（不能静默截断成近似版本）', () => {
  assert.equal(isValidVersion('99999999999999999999.0.0'), false)
})

// ---------------------------------------------------------------------------
// 已知陷阱：字母+数字的预发布标识符按 ASCII 比较，p4 > p10（'4' > '1'）
//
// 本项目 AiAgent 现网版本正是 `0.1.0-p4`（aiAgent/heartbeat.go:39）。若将来有人发
// `0.1.0-p10`，按 semver 规范它反而"更旧"，升级判断不会生效。此测试把这个反直觉行为
// 固化为**已知行为**，并在 md/自动升级方案.md 记入已知限制。
// 给预发布序号做数值比较的正确写法是 `-p.4` / `-p.10`。
// ---------------------------------------------------------------------------
test('预发布段字母+数字按字典序（已知陷阱，非缺陷）', () => {
  assert.equal(compareVersions('0.1.0-p4', '0.1.0-p10'), 1)
  assert.equal(compareVersions('0.1.0-p.4', '0.1.0-p.10'), -1)
  assert.equal(compareVersions('0.1.0-p10', '0.1.0'), -1, '预发布版永远小于同号正式版')
})

// ---------------------------------------------------------------------------
// 「是否需要升级」的实际判定形态
// ---------------------------------------------------------------------------
test('升级判定：清单版本高于本地才提示', () => {
  const needUpdate = (local: string, remote: string) => {
    const c = compareVersions(remote, local)
    assert.notEqual(c, null, `版本号不可解析：local=${local} remote=${remote}`)
    return c! > 0
  }
  assert.equal(needUpdate('1.0.0', '1.3.0'), true)
  assert.equal(needUpdate('1.3.0', '1.3.0'), false)
  assert.equal(needUpdate('1.3.0', '1.2.0'), false, '服务端版本更低时不得提示降级')
  assert.equal(needUpdate('1.3.0', '1.3.0-rc.1'), false, '预发布版不算正式升级')
  assert.equal(needUpdate('1.0.0', '1.3.0-rc.1'), true)
})

test('comparableVersions 便捷判定', () => {
  assert.equal(comparableVersions('1.0.0', '1.2.0'), true)
  assert.equal(comparableVersions('1.0.0', 'oops'), false)
})
