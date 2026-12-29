// src/js/utils/alert.ts
import { eventBus }  from '@/components/js/utils/eventBus';

// ============================
// 全局提示类型定义
// ============================
type AlertType = 'success' | 'error' | 'warning' | 'info'



interface AlertPayload {
    id?: string
    type: AlertType
    title: string
    message: string
    duration: number
}

function genId(): string {
    return `${Date.now()}_${Math.random().toString(16).slice(2)}`
}

/*interface AlertPayload {
    type: AlertType
    title: string
    message: string
    duration: number
}*/

interface ConfirmOptions {
    confirmText?: string
    cancelText?: string
    type?: AlertType
}

// ============================
// 弹窗去重（2026-09-01）：
// 启动时连不上公共服务会导致一波雷同 error 同时弹窗，非常不友好
// 策略 1：同 title + 消息前 60 字符 + 类型 的弹窗在 3 秒内只弹一次
// 策略 2：检测到「网络连不上公共服务」错误（connectex: No connection、network unreachable、
//        scan.xsssql.com、Connection refused、timeout）后，标记 offline 模式，
//        offline 模式下相同类型的网络错误只提示一次，5 分钟内不再弹窗
// 后续重复调用只 console.warn，不再触发 UI 弹窗
// ============================
const recentAlerts = new Map<string, number>()
const DEDUP_WINDOW_MS = 3000

// 公共服务不可达状态：标记后，所有指向该服务的网络错误弹窗去重一次
let publicServiceOffline = false
let publicServiceOfflineNotified = false
let publicServiceOfflineAt = 0
const PUBLIC_OFFLINE_NOTIFY_DEDUP_MS = 5 * 60 * 1000 // 5 分钟

// 网络不可达错误特征
const NETWORK_DOWN_PATTERNS = [
    'connectex: No connection could be made',
    'connection refused',
    'Connection refused',
    'network unreachable',
    'Network unreachable',
    'connect timed out',
    'dial tcp',
    'i/o timeout',
    'No route to host',
    'no such host',
    'EAI_AGAIN',
    'getaddrinfo',
]

function detectNetworkDown(message: string): boolean {
    if (!message) return false
    const m = String(message).toLowerCase()
    return NETWORK_DOWN_PATTERNS.some(p => m.includes(p.toLowerCase()))
}

function shouldDedup(type: AlertType, title: string, message: string): boolean {
    const now = Date.now()

    // 启动时探测：若弹出的是网络错误，自动进入 offline 模式
    const isNetworkErr = detectNetworkDown(message)
    if (isNetworkErr) {
        if (!publicServiceOffline) {
            publicServiceOffline = true
            publicServiceOfflineAt = now
            // 首次探测到网络不可达，强制弹一次
            publicServiceOfflineNotified = true
        } else if (publicServiceOfflineNotified && now - publicServiceOfflineAt < PUBLIC_OFFLINE_NOTIFY_DEDUP_MS) {
            // offline 已通知过，且还在去重窗口内 → 不弹窗
            return true
        } else if (now - publicServiceOfflineAt >= PUBLIC_OFFLINE_NOTIFY_DEDUP_MS) {
            // 5 分钟窗口过了，允许重新提示一次
            publicServiceOfflineAt = now
            publicServiceOfflineNotified = true
        }
    }

    // 通用去重：同 type+title+消息前 60 字符 3 秒内只弹一次
    const key = `${type}|${title}|${String(message || '').slice(0, 60)}`
    const last = recentAlerts.get(key) || 0
    if (now - last < DEDUP_WINDOW_MS) {
        return true
    }
    recentAlerts.set(key, now)
    // 简单 GC：清掉超过 10 倍窗口期的旧 key，防止 Map 无限增长
    if (recentAlerts.size > 200) {
        for (const [k, t] of recentAlerts.entries()) {
            if (now - t > DEDUP_WINDOW_MS * 10) recentAlerts.delete(k)
        }
    }
    return false
}

// 3.536：probePublicService / markPublicServiceOffline / resetPublicServiceOffline 已删除 ——
// GUI 常部署在无网络环境，公共服务连通性探测职责移到控制器（启动时自检 + 日志通道告知）。
// 本文件的 offline 去重仍保留：网络类错误消息出现时自动进入 5 分钟去重窗口（见 shouldDedup）。

function emit(type: AlertType, title: string, message: string, duration: number, silent: boolean = false, force: boolean = false) {
    // 2026-09-01：所有弹窗同时写入「重要日志」面板
    // 通过 eventBus 触发 ScanLog.vue 的 addLogText 处理（不依赖 ScanLog 存在与否，组件未挂载时静默丢弃）
    if (message) {
        try {
            const tag = ({ success: '✅', error: '❌', warning: '⚠️', info: 'ℹ️' } as Record<string, string>)[type] || 'ℹ️'
            const logLine = `${tag} [${title}] ${message}`
            eventBus.emit('addLogText', logLine)
        } catch { /* 静默 */ }
    }

    if (silent) {
        // 静默模式：仅写 console，不发弹窗事件
        if (type === 'error') console.warn(`[$alert] ${title}:`, message)
        else console.log(`[$alert] ${title}:`, message)
        return
    }
    // force=true（2026-12-28）：绕过 3 秒去重窗口 —— 用户主动点击触发的关键提示（如复用连接
    // 目标不一致）连续点击时也必须每次弹窗，否则第 2 次起只打 [$alert dedup] 到控制台，
    // 用户以为"点了没反应"。
    if (!force && shouldDedup(type, title, message)) {
        // 重复弹窗：仅写 console，不打扰用户
        console.log(`[$alert dedup] ${title}: ${String(message || '').slice(0, 60)}…`)
        return
    }
    eventBus.emit('globalAlert', {
        id: genId(),
        type,
        title,
        message,
        // 🔥 关键：0 => 永久
        duration: duration <= 0 ? Infinity : duration
    } as AlertPayload)
}

// ============================
// $alert 对象
// ============================
export const $alert = {
    success(title: string, message: string, duration: number = 3000) {
        emit('success', title, message, duration)
    },

    error(title: string, message: string, duration: number = 4000, silent: boolean = false) {
        // silent=true：不弹窗，仅 console.warn（用于网络错误等不应打扰用户的场景）
        emit('error', title, message, duration, silent)
    },

    warning(title: string, message: string, duration: number = 3500, force: boolean = false) {
        emit('warning', title, message, duration, false, force)
    },

    info(title: string, message: string, duration: number = 5000) {
        emit('info', title, message, duration)
    },

    /**
     * 只写「日志信息」面板（info 级），**不弹窗**。
     *
     * 用于"同一原因已经提示过一次，其余模块只留痕"的场景（如内网部署下的平台请求失败，
     * 见 utils/platformError.ts）。与 silent 模式的区别：silent 仍写 error 标记且只进 console，
     * 本方法明确进日志面板、用 ℹ️ 标记。
     */
    infoLog(title: string, message: string) {
        if (!message) return
        try {
            eventBus.emit('addLogText', `ℹ️ [${title}] ${message}`)
        } catch { /* 静默 */ }
    },

    // 清空所有弹窗
    clear: (): void => {
        eventBus.emit('clearGlobalAlert')
    },

    //  强制重置去重表（用于重连后允许再次提示）
    resetDedup: (): void => {
        recentAlerts.clear()
    },

 /*   success: (title: string, message: string, duration: number = 3000): void =>
eventBus.emit('globalAlert', {
    type: 'success',
    title,
    message,
    duration
} as AlertPayload),

error: (title: string, message: string, duration: number = 4000): void =>
eventBus.emit('globalAlert', {
    type: 'error',
    title,
    message,
    duration
} as AlertPayload),

warning: (title: string, message: string, duration: number = 3500): void =>
eventBus.emit('globalAlert', {
    type: 'warning',
    title,
    message,
    duration
} as AlertPayload),

info: (title: string, message: string, duration: number = 5000): void =>
eventBus.emit('globalAlert', {
    type: 'info',
    title,
    message,
    duration
} as AlertPayload),*/

// 确认取消信息框，必须使用 async 异步操作
confirm: (
    title: string,
    message: string,
    options: ConfirmOptions = {}
): Promise<boolean> => {

    return new Promise((resolve) => {
        eventBus.emit('globalConfirm', {
            title,
            message,
            confirmText: options.confirmText || '确定',
            cancelText: options.cancelText || '取消',
            type: options.type || 'warning',
            resolve
        })
    })
}
}
