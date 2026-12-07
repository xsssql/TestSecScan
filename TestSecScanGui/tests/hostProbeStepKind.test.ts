/**
 * hostProbeStepKind.test.ts —— 主机探针 SSH 方言步骤类型护栏（2026-11-07）
 *
 * 判定收纯函数 utils/hostProbeStepKind.ts（与节点 sshStepKind 同口径），本文件既覆盖
 * 判定/切换/补默认本身，也盯住 HostVulnConfigPanel.vue 真的接上了类型下拉与 SSH 字段——
 * 否则改了函数但界面没接上，用户照样编辑不了 SSH 步骤。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

import { stepKindOf, setStepKind, normalizeStepSshFields, SSH_STEP_DEFAULTS } from '../src/components/js/utils/hostProbeStepKind.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const panel = readFileSync(p('../src/components/subcomponent/VulnList/HostVulnConfigPanel.vue'), 'utf8');

test('步骤类型判定与节点 sshStepKind 同口径', () => {
    assert.equal(stepKindOf({}), 'raw');
    assert.equal(stepKindOf({ SendHex: '2a320d0a' }), 'raw');
    assert.equal(stepKindOf(null), 'raw');
    // SSHExec 非空恒为 exec（优先于其它字段）
    assert.equal(stepKindOf({ SSHExec: 'id', SSHUser: 'root' }), 'sshexec');
    // 任一认证字段非空 = 认证步
    assert.equal(stepKindOf({ SSHUser: 'root' }), 'sshauth');
    assert.equal(stepKindOf({ SSHPassword: 'x' }), 'sshauth');
    assert.equal(stepKindOf({ SSHRepeat: 300 }), 'sshauth');
    assert.equal(stepKindOf({ SSHExpect: 'deny' }), 'sshauth');
    // 空串/0 不触发（全空 = raw）
    assert.equal(stepKindOf({ SSHUser: '', SSHPassword: '', SSHRepeat: 0, SSHExpect: '', SSHExec: '' }), 'raw');
});

test('setStepKind 写规范字段集：SSH 链清 SendHex、raw 清 SSH 字段、认证步补默认用户', () => {
    // raw：清全部 SSH 字段，SendHex 保留
    const raw: any = { SendHex: '2a320d0a', SSHUser: 'root', SSHPassword: 'A', SSHRepeat: 300, SSHExpect: 'deny' };
    setStepKind(raw, 'raw');
    assert.equal(raw.SendHex, '2a320d0a');
    assert.deepEqual({ u: raw.SSHUser, p: raw.SSHPassword, r: raw.SSHRepeat, e: raw.SSHExpect, x: raw.SSHExec },
        { u: '', p: '', r: 0, e: '', x: '' });

    // sshauth：SendHex 清空（节点拒绝混编）、SSHExec 清空、用户留空补 root、密码/重复保留
    const auth: any = { SendHex: '2a320d0a', SSHPassword: 'A', SSHRepeat: 300 };
    setStepKind(auth, 'sshauth');
    assert.equal(auth.SendHex, '');
    assert.equal(auth.SSHExec, '');
    assert.equal(auth.SSHUser, 'root');
    assert.equal(auth.SSHPassword, 'A');
    assert.equal(auth.SSHRepeat, 300);
    // 已填用户不覆盖
    const auth2: any = { SSHUser: 'deploy' };
    setStepKind(auth2, 'sshauth');
    assert.equal(auth2.SSHUser, 'deploy');

    // sshexec：清密码族、SendHex 清空、命令留空补 id、SSHUser 保留
    const exec: any = { SendHex: '414141', SSHUser: 'root', SSHPassword: 'A', SSHRepeat: 300, SSHExpect: 'accept' };
    setStepKind(exec, 'sshexec');
    assert.equal(exec.SendHex, '');
    assert.equal(exec.SSHExec, 'id');
    assert.equal(exec.SSHUser, 'root');
    assert.equal(exec.SSHPassword, '');
    assert.equal(exec.SSHRepeat, 0);
    assert.equal(exec.SSHExpect, '');
});

test('normalizeStepSshFields 只补缺失不覆盖已有', () => {
    const st: any = { SendHex: 'aa' };
    normalizeStepSshFields(st);
    assert.deepEqual({ ...st }, { SendHex: 'aa', ...SSH_STEP_DEFAULTS });
    const st2: any = { SSHUser: 'root', SSHRepeat: 300 };
    normalizeStepSshFields(st2);
    assert.equal(st2.SSHUser, 'root');
    assert.equal(st2.SSHRepeat, 300);
    assert.equal(st2.SSHExec, '');
});

test('面板接线：类型下拉 + SSH 字段绑定 + addStep 全形状默认 + HEX 面板 SSH 说明', () => {
    // 类型下拉与三个选项
    for (const needle of ['stepKindOf(st)', 'setStepKind(st', "value=\"raw\"", "value=\"sshauth\"", "value=\"sshexec\""]) {
        assert.ok(panel.includes(needle), `面板应包含 ${needle}`);
    }
    // SSH 字段输入框（v-model 接到步骤对象）
    for (const needle of ['v-model="st.SSHUser"', 'v-model="st.SSHPassword"', 'v-model.number="st.SSHRepeat"',
        'v-model="st.SSHExpect"', 'v-model="st.SSHExec"']) {
        assert.ok(panel.includes(needle), `面板应包含 ${needle}`);
    }
    // addStep 全形状默认（SSH_STEP_DEFAULTS 引入）
    assert.ok(panel.includes('...SSH_STEP_DEFAULTS'), 'addStep 应展开 SSH_STEP_DEFAULTS');
    assert.ok(panel.includes('normalizeStepSshFields(st)'), 'probe computed 应补旧模板步骤的 SSH 字段默认');
    // HEX 报文面板：SSH 步显示说明而非空发送区
    assert.ok(panel.includes('hexPanel.sshStep') && panel.includes('HostVuln.Test.HexSshSent'),
        'HEX 面板应按 sshStep 显示说明文案');
    // SSH 步隐藏 ReadTimeout/DelayMs/SendHex 编辑区（raw 才显示）
    assert.ok(panel.includes(`v-if="stepKindOf(st) === 'raw'"`), 'raw 专属字段应按类型条件渲染');
});

test('语言包接线：SSH 文案键 cn/en 齐备', () => {
    const cn = JSON.parse(readFileSync(p('../GuiConfig/language/cn.json'), 'utf8'));
    const en = JSON.parse(readFileSync(p('../GuiConfig/language/en.json'), 'utf8'));
    const keys = ['StepKind', 'StepKindHint', 'KindRaw', 'KindSshAuth', 'KindSshExec', 'SSHUser', 'SSHUserPh',
        'SSHPassword', 'SSHPasswordPh', 'SSHRepeat', 'SSHRepeatHint', 'SSHExpect', 'SSHExpectHint',
        'SSHExpectNone', 'SSHExpectDeny', 'SSHExpectAccept', 'SSHExec', 'SSHExecHint', 'SSHExecPh'];
    for (const k of keys) {
        assert.ok(cn.HostVuln?.Probe?.[k], `cn 缺 HostVuln.Probe.${k}`);
        assert.ok(en.HostVuln?.Probe?.[k], `en 缺 HostVuln.Probe.${k}`);
    }
    assert.ok(cn.HostVuln?.Test?.HexSshSent && en.HostVuln?.Test?.HexSshSent, 'cn/en 缺 HostVuln.Test.HexSshSent');
});
