// apiAuthRetry.test.ts —— ApiAuth 读类指令自动重发 + 控制器就绪门控守护（2026-12-31）
//
// 由来（用户实测）：整个项目首次启动时控制器忙于节点注册潮分发（POC 全量 AES+zip）/目录
// 字典重建/DB 写高峰，GUI「API 设置」请求排队超过 5s 超时，重试又撞 Busy 互斥——表现为
// "新建权限组权限树根本加载不出来"。双侧修复：
//   · 控制器：就绪门控（dispatch/Readiness.go，未就绪立即回"初始化中"文案）
//     + apiAuthManage 进 TCP 快路径白名单（不被启动期重指令排队）；
//   · GUI：读类指令超时后同一在途项原地重发（最多 2 次），Busy 语义全程不变。
//
// 本测试钉住双侧接线。注意控制器侧文件按仓库布局经相对路径读取（tests/ 的上两级）。
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const VUE_PATH = path.resolve(__dirname, '../src/components/subcomponent/Setting/ApiAuthSetting.vue');
const CTL_TCP = path.resolve(__dirname, '../../TestSecController/tcp/TcpWorker.go');
const CTL_GATE = path.resolve(__dirname, '../../TestSecController/dispatch/apiAuthManage.go');

function stripComments(src: string): string {
    return src
        .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
        .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
        .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '));
}

const VUE = stripComments(readFileSync(VUE_PATH, 'utf8'));

test('重试只覆盖幂等只读指令，写操作绝不自动重发', () => {
    const m = VUE.match(/API_AUTH_READ_ONLY_ACTIONS\s*=\s*new Set\(\[([^\]]*)\]\)/);
    assert.ok(m, 'API_AUTH_READ_ONLY_ACTIONS 定义丢失');
    const actions = m![1].split(',').map((s) => s.trim().replace(/["']/g, '')).filter(Boolean);
    assert.ok(actions.length >= 5, '只读白名单应覆盖 tree.get/user.list/role.list/apikey.list/config.get');
    for (const a of ['tree.get', 'user.list', 'role.list', 'apikey.list', 'config.get']) {
        assert.ok(actions.includes(a), `只读白名单缺 ${a}`);
    }
    // 写操作不得混入（防重复创建：user.create/role.create/apikey.create/delete/update/set）
    for (const a of actions) {
        assert.ok(!/create|delete|update|reset|\.set$/.test(a), `写操作 ${a} 不得进入自动重发白名单`);
    }
    const max = VUE.match(/API_AUTH_RETRY_MAX\s*=\s*(\d+)/);
    assert.ok(max && Number(max[1]) === 2, 'API_AUTH_RETRY_MAX 应为 2');
});

test('重试是同一在途项的重发续期，不是递归新调用（防 pending 静默覆盖回归）', () => {
    // sendApiAuth 不带 attempt 参数（递归方案的特征是签名多 attempt）
    assert.match(VUE, /function sendApiAuth\(action: string, data: any = \{\}\): Promise<any>/,
        'sendApiAuth 签名被改动——若加入 attempt 递归参数，会重蹈 3.413 的 pending 静默覆盖坑');
    // 重试走 armApiAuthTimer 原地续期
    assert.match(VUE, /function armApiAuthTimer\(/, 'armApiAuthTimer 续期函数丢失');
    assert.match(VUE, /item\.attempt \+= 1/, '重试未递增在途项 attempt 计数');
    assert.doesNotMatch(VUE, /sendApiAuth\(action, data, attempt/, '定时器内不得递归调用 sendApiAuth');
});

test('Busy 互斥语义保持：在途项存在时新请求被拒', () => {
    assert.match(VUE, /if \(pending\.has\(action\)\)\s*\{\s*reject\(new Error\(t\("ScanSetting\.ApiAuth\.Busy"\)\)\)/,
        'Busy 互斥分支丢失——并发同 Action 请求将静默覆盖在途项');
});

test('控制器：apiAuthManage 入快路径白名单', () => {
    assert.ok(existsSync(CTL_TCP), '找不到控制器 TcpWorker.go（布局变化时同步更新本测试路径）');
    const src = stripComments(readFileSync(CTL_TCP, 'utf8'));
    assert.match(src, /"apiAuthManage":\s*true/, 'apiAuthManage 未入 fastPathCommands 白名单');
});

test('控制器：apiAuthManage 有就绪门控且回执带 Action 名', () => {
    assert.ok(existsSync(CTL_GATE), '找不到控制器 apiAuthManage.go');
    const src = stripComments(readFileSync(CTL_GATE, 'utf8'));
    assert.match(src, /resp\.Action\s*=\s*req\.Action/, '回执 Action 赋值丢失（GUI 靠它匹配在途项）');
    const actionIdx = src.indexOf('resp.Action = req.Action');
    const gateIdx = src.indexOf('!IsControllerReady()');
    assert.ok(gateIdx > 0, '就绪门控（IsControllerReady）丢失');
    assert.ok(gateIdx > actionIdx, '门控必须在 resp.Action 赋值之后，否则回执 Action 为空、GUI 匹配不到在途项');
});
