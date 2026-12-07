/**
 * 首次使用指引的本地状态（2026-10-20）。
 *
 * 只在**首次安装/首次启动**自动弹出一次：用户走完或中途跳过都记为已看过；
 * 之后仍可从「关于 → 使用指引」手动重新打开（手动打开不会再改这个标记）。
 *
 * 用 localStorage 而不是配置文件：这是纯界面偏好，不属于任务/系统配置；
 * 存储不可用（隐私模式/主进程异常）时按“已看过”处理，宁可少弹也不阻塞启动。
 */
export const ONBOARDING_SEEN_KEY = 'tss.onboarding.seen.v1'

interface ReadableStore {
  getItem(key: string): string | null
}
interface WritableStore {
  setItem(key: string, value: string): void
}

function defaultStore<T>(): T | null {
  try {
    return typeof localStorage === 'undefined' ? null : (localStorage as unknown as T)
  } catch {
    return null
  }
}

/** 是否已看过首次使用指引（存储不可用时视为已看过，避免每次启动都弹） */
export function hasSeenOnboarding(store?: ReadableStore | null): boolean {
  const s = store === undefined ? defaultStore<ReadableStore>() : store
  if (!s) return true
  try {
    return s.getItem(ONBOARDING_SEEN_KEY) === '1'
  } catch {
    return true
  }
}

/** 标记已看过（走完最后一步或任意一步跳过时调用） */
export function markOnboardingSeen(store?: WritableStore | null): void {
  const s = store === undefined ? defaultStore<WritableStore>() : store
  if (!s) return
  try {
    s.setItem(ONBOARDING_SEEN_KEY, '1')
  } catch {
    /* 存储不可用：忽略，最多下次启动再弹一次 */
  }
}
