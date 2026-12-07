//文件名 /src/components/clickOutside.ts
//注册 click-outside 指令
import type { DirectiveBinding } from 'vue'

interface ClickOutsideEl extends HTMLElement {
    __clickOutsideHandler__?: (e: MouseEvent) => void
}

export default {
    mounted(el: ClickOutsideEl, binding: DirectiveBinding) {
        el.__clickOutsideHandler__ = (event: MouseEvent) => {
            if (!el.contains(event.target as Node)) {
                binding.value(event)
            }
        }

        document.addEventListener('click', el.__clickOutsideHandler__)
    },

    unmounted(el: ClickOutsideEl) {
        if (el.__clickOutsideHandler__) {
            document.removeEventListener(
                'click',
                el.__clickOutsideHandler__
            )
        }
    }
}