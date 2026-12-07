/**
 * taskProgressPush.test.ts —— 任务列表进度自动更新护栏（2026-10-21）
 *
 * 用户报障：任务列表进度不自动更新，必须点一下「搜索」才刷新。
 * 根因：列表只有 60 秒全量轮询；节点/控制器其实每 2 秒就有新进度。
 *
 * 修复分两层（本用例钉住接线）：
 *  1. 控制器每次进度落库后推 OneTaskListData 增量补丁（`_patch: true`）；
 *  2. GUI 当前页有活动任务（2/5/8）时每 5 秒短轮询，作为补丁丢包/旧控制器的兜底。
 *
 * 关键护栏：补丁在"任务不在当前页"时**不得**触发 fetchCurrentPage，
 * 否则多任务并发时 2 秒一条补丁会形成刷新风暴。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string) => readFileSync(p(rel), 'utf8')

const taskList = read('../src/components/TaskList.vue')

test('GUI：增量补丁只原地合并当前页，不触发整页重拉', () => {
    assert.ok(taskList.includes('const isPatch: boolean = msg.Data._patch === true'),
        '必须识别控制器增量补丁标记 _patch')
    assert.ok(taskList.includes('delete patch._patch'),
        '_patch 是协议控制字段，合并进任务行前必须删除')
    assert.ok(taskList.includes('tasks.value[idx] = { ...tasks.value[idx], ...patch }'),
        '命中当前页任务时必须原地合并（进度实时刷新、不闪烁）')
    assert.ok(taskList.includes('if (!isPatch && !showDeletedTasks.value && !msg.Data.IsDelete)'),
        '补丁找不到行时不得触发 fetchCurrentPage（避免多任务并发刷新风暴）')
})

test('GUI：当前页有活动任务时 5 秒短轮询（60 秒全量轮询保留兜底）', () => {
    assert.ok(taskList.includes('const ACTIVE_TASK_STATUS = new Set([2, 5, 8])'),
        '活动状态必须覆盖 正在扫描2 / 正在排队5 / 已挂起8')
    assert.ok(taskList.includes('ACTIVE_TASK_STATUS.has(Number(t.TaskStatus)) || !!t.PendingAction'),
        '暂停/停止待确认（PendingAction）期间也要短轮询')
    assert.ok(taskList.includes('const pollActiveTaskProgress = (): void =>'),
        '缺少活动任务进度轮询函数')
    assert.ok(taskList.includes('if (!hasActiveTaskOnPage()) return'),
        '当前页没有活动任务时不得发请求')
    assert.ok(taskList.includes('setInterval(guardVisible(pollActiveTaskProgress), 5000)'),
        '活动任务进度轮询必须 5 秒一次且接可见性守卫')
    assert.ok(taskList.includes('setInterval(guardVisible(fetchCurrentPage), 60000)'),
        '60 秒全量轮询必须保留（新任务/非活动状态的兜底）')
})

test('控制器：进度/完成/状态变更都推送 OneTaskListData 补丁', () => {
    const push = read('../../TestSecController/DBSQL/DbService/TaskProgressPush.go')
    assert.ok(push.includes('"OneTaskListData"'), '必须走 GUI 已支持的 OneTaskListData 指令')
    assert.ok(push.includes('"TaskIde"') && push.includes('"TaskStatus"') && push.includes('"ScanProgress"'),
        '补丁必须带任务号/状态/进度')
    assert.ok(push.includes('"HttpReqPackNum"'), '补丁必须带实时 HTTP 请求数')
    assert.ok(push.includes('"CurrentConcurrency"'), '补丁必须带当前生效并发（降级后）')
    // gofmt 会随字段名长度重排冒号后的空格数，断言必须空白不敏感（2026-10-25 踩坑：
    // "TaskIde" 加长后 "_patch" 对齐空格变化，写死空格数的 includes 断言误报失败）
    assert.ok(/"_patch":\s*true/.test(push),
        '补丁必须带 _patch 标记，避免 GUI 误判为新任务')

    const dbTaskList = read('../../TestSecController/DBSQL/DbService/TaskList.go')
    assert.ok(dbTaskList.includes('go PushTaskProgressPatch(scanQueueTask)'),
        'ProgressIncrementReport / NodeTaskScanCompleted 落库后必须推送')
    assert.ok(dbTaskList.includes('go PushTaskProgressPatch(task)'),
        'TaskThrottleReport（挂起/恢复）落库后必须推送')
    assert.ok(dbTaskList.includes('go PushTaskProgressPatch(*newWebTask)'),
        'DBEditTaskStatus 立即状态变更后必须推送')
})

test('任务列表新增「并发数 / Http请求数」列，且默认显示', () => {
    assert.ok(taskList.includes("key: 'CurrentConcurrency'"), '缺少「并发数」列定义')
    assert.ok(taskList.includes("labelKey: 'TaskList.Page.Col.Concurrency'"), '并发数列表头未接语言键')
    assert.ok(taskList.includes("key: 'HttpReqPackNum'"), '缺少「Http请求数」列定义')
    assert.ok(taskList.includes("'CurrentConcurrency','HttpReqPackNum'"),
        '两列必须加入默认显示字段（用户要求一眼可见）')
    assert.ok(taskList.includes('isConcurrencyDegraded(task)'), '缺少"是否被降级"判定')
    assert.ok(taskList.includes('concurrencyText(task)'), '缺少并发数展示（当前/配置）')
    assert.ok(taskList.includes("TaskList.Page.Concurrency.Degraded"), '缺少降级提示文案键')

    // 中英语言包齐备
    for (const f of ['../GuiConfig/language/cn.json', '../GuiConfig/language/en.json']) {
        const pack = JSON.parse(read(f))
        const page = pack?.TaskList?.Page
        assert.equal(typeof page?.Col?.Concurrency, 'string', `${f} 缺 TaskList.Page.Col.Concurrency`)
        assert.equal(typeof page?.Concurrency?.Tip, 'string', `${f} 缺 TaskList.Page.Concurrency.Tip`)
        assert.equal(typeof page?.Concurrency?.Degraded, 'string', `${f} 缺 TaskList.Page.Concurrency.Degraded`)
    }
})
