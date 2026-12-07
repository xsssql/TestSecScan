//文件名 /electron/eleMain/alertService.ts
import { BrowserWindow } from 'electron'
// 统一安全通道（2026-10-14）：渲染帧失效时裸 send 会被 Electron 内部刷屏
import { canSendTo, sendToWindow } from './windowSend'

export interface GlobalAlertPayload {
    type: 'info' | 'success' | 'warning' | 'error'
    title: string
    message: string
    duration?: number
}

class AlertService {
    private getWin: () => BrowserWindow | null

    constructor(getWin: () => BrowserWindow | null) {
        this.getWin = getWin
    }

    private send(payload: GlobalAlertPayload) {
        const win = this.getWin()
        if (!canSendTo(win)) return

        sendToWindow(win, 'globalAlert', payload)
    }

    info(title: string, message: string, duration = 3000) {
        this.send({ type: 'info', title, message, duration })
    }

    persistent(title: string, message: string) {
        this.send({
            type: 'warning',
            title,
            message,
            duration: 0   // 👈 0 = 不自动消失
        })
    }

    success(title: string, message: string, duration = 3000) {
        this.send({ type: 'success', title, message, duration })
    }

    warning(title: string, message: string, duration = 5000) {
        this.send({ type: 'warning', title, message, duration })
    }

    error(title: string, message: string, duration = 8000) {
        this.send({ type: 'error', title, message, duration })
    }

    clear() {
        console.log('进入函数clearGlobalAlert')
        const win = this.getWin()
        if (!canSendTo(win)) return

        sendToWindow(win, 'clearGlobalAlert')
    }

    // 通用方法（完全自由）
    custom(payload: GlobalAlertPayload) {
        this.send(payload)
    }
}

export default AlertService