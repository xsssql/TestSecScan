/**
 * hostProbeStepKind.ts —— 主机探针步骤类型（SSH 方言，2026-11-07）
 *
 * 与节点引擎 scanFun/HostScanProbeSSH.go 的 sshStepKind 同口径：步骤对象的
 * SSHUser/SSHPassword/SSHRepeat/SSHExpect/SSHExec 任一非空即 SSH 步——
 * SSHExec 非空 = exec 步；其余 SSH 字段非空 = 认证步；全空 = 原始字节步。
 * 判定是**派生**的（不落盘）：kind 只决定编辑器显示哪组字段与节点执行哪条协议路径。
 */

export type HostProbeStepKind = 'raw' | 'sshauth' | 'sshexec'

/** 步骤类型判定（与节点 sshStepKind 同口径；纯函数便于单测） */
export function stepKindOf(st: any): HostProbeStepKind {
    if (!st) return 'raw'
    if (String(st.SSHExec ?? '').trim() !== '') return 'sshexec'
    if (String(st.SSHUser ?? '').trim() !== '' || String(st.SSHPassword ?? '').trim() !== '' ||
        (Number(st.SSHRepeat) || 0) > 0 || String(st.SSHExpect ?? '').trim() !== '') return 'sshauth'
    return 'raw'
}

/** SSH 方言字段全集（原始字节步也补全默认值，模板 JSON 字段形状统一） */
export const SSH_STEP_DEFAULTS = {
    SSHUser: '',
    SSHPassword: '',
    SSHRepeat: 0,
    SSHExpect: '',
    SSHExec: '',
} as const

/** 补全单个步骤缺失的 SSH 字段默认值（旧模板步骤缺字段时调用，不覆盖已有值） */
export function normalizeStepSshFields(st: any): void {
    if (!st || typeof st !== 'object') return
    if (typeof st.SSHUser !== 'string') st.SSHUser = ''
    if (typeof st.SSHPassword !== 'string') st.SSHPassword = ''
    if (typeof st.SSHRepeat !== 'number') st.SSHRepeat = 0
    if (typeof st.SSHExpect !== 'string') st.SSHExpect = ''
    if (typeof st.SSHExec !== 'string') st.SSHExec = ''
}

/**
 * 切换步骤类型：按目标类型写入规范字段集（不丢用户已填的同族字段）。
 * - raw：清全部 SSH 字段（原始字节步语义）；
 * - sshauth：清 SSHExec；SendHex 非空时清空（节点拒绝 SSH 链与原始字节混编）；
 *   SSHUser 留空补 'root'（认证步必填）；
 * - sshexec：清 SSHPassword/SSHRepeat/SSHExpect；SendHex 非空时清空；
 *   SSHExec 留空补 'id'（旁证命令常用值）。
 */
export function setStepKind(st: any, kind: HostProbeStepKind): void {
    if (!st || typeof st !== 'object') return
    normalizeStepSshFields(st)
    if (kind === 'raw') {
        st.SSHUser = ''
        st.SSHPassword = ''
        st.SSHRepeat = 0
        st.SSHExpect = ''
        st.SSHExec = ''
        return
    }
    // SSH 步骤链禁止 SendHex（原始字节混编会破坏加密通道语义，节点校验直接拒绝）
    if (String(st.SendHex ?? '').trim() !== '') st.SendHex = ''
    if (kind === 'sshauth') {
        st.SSHExec = ''
        if (String(st.SSHUser).trim() === '') st.SSHUser = 'root'
        return
    }
    // sshexec
    st.SSHPassword = ''
    st.SSHRepeat = 0
    st.SSHExpect = ''
    if (String(st.SSHExec).trim() === '') st.SSHExec = 'id'
}
