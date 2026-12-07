/**
 * aiReasoningBus.ts —— 「显示思考过程」开关的 GUI 侧共享状态（2026-09-17 新增）
 *
 * 为什么需要共享：这个开关由输入框里的图标切换（`InlineChatBox.vue`），但**要它的状态的地方
 * 不止输入框**——事件流（`AiAgentPanel.vue`）在"思考内容被隐藏"时需要给出可见提示
 * （用户反馈：关掉思考显示后会话过程长时间没有任何新气泡，看起来像界面卡死了）。
 * 两个组件是父子关系但事件流不是子组件渲染的，用 props/emit 传会把状态绕一大圈，
 * 故按本项目既有做法（`aiConfigBus` / `caResultTabState`）用模块级响应式单例。
 *
 * 注意：这里仅表示 **GUI 显示开关**。AiAgent 侧持有同名会话级状态（`Session.reasoningEnabled`），
 * 默认开启、随会话销毁；切换会话时本模块必须重置为默认开启，否则界面显示与实际推送不一致
 * （见 `InlineChatBox.vue` 的 sessionId watcher）。
 */
import { ref, type Ref } from 'vue'

/** 当前会话是否显示思考过程（默认开启，与 AiAgent 侧初值一致） */
export const reasoningDisplayOn: Ref<boolean> = ref(true)

/** 设置开关状态（切换会话时重置为 true） */
export function setReasoningDisplayOn(on: boolean): void {
  reasoningDisplayOn.value = on
}
