"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
exports.$alert = void 0;
// src/js/utils/alert.ts
const eventBus_1 = __importDefault(require("@/components/js/utils/eventBus"));
// ============================
// $alert 对象
// ============================
exports.$alert = {
    success: (title, message, duration = 3000) => eventBus_1.default.emit('globalAlert', {
        type: 'success',
        title,
        message,
        duration
    }),
    error: (title, message, duration = 4000) => eventBus_1.default.emit('globalAlert', {
        type: 'error',
        title,
        message,
        duration
    }),
    warning: (title, message, duration = 3500) => eventBus_1.default.emit('globalAlert', {
        type: 'warning',
        title,
        message,
        duration
    }),
    info: (title, message, duration = 5000) => eventBus_1.default.emit('globalAlert', {
        type: 'info',
        title,
        message,
        duration
    }),
    // 确认取消信息框，必须使用 async 异步操作
    confirm: (title, message, options = {}) => {
        return new Promise((resolve) => {
            eventBus_1.default.emit('globalConfirm', {
                title,
                message,
                confirmText: options.confirmText || '确定',
                cancelText: options.cancelText || '取消',
                type: options.type || 'warning',
                resolve
            });
        });
    }
};
//# sourceMappingURL=alert.js.map