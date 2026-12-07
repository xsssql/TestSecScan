/* CSS样式外部导入通用函数 */
import { onMounted, onUnmounted } from 'vue'

// ============================
// 类型补充（避免 window.api 报错）
// ============================
/*declare global {
    interface Window {
        api: {
            getSkinPath: (name: string) => string
            readFile: (filePath: string) => Promise<string>
        }
    }
}*/

// ============================
// Hook
// ============================
export function useSkinLoader(cssFile: string): void {

    let styleEl: HTMLStyleElement | null = null

    onMounted(async () => {

        const cssPath: string = window.api?.getSkinPath(cssFile)
        console.log('加载皮肤路径:', cssPath)

        const cssContent: string = await window.api?.readFile(cssPath)
        console.log('css 内容长度:', cssContent?.length)

        if (!cssContent) return

        styleEl = document.createElement('style')
        styleEl.setAttribute('data-skin', cssFile)

        console.log('注入css 样式长度:', cssContent?.length)

        styleEl.innerHTML = cssContent
        document.head.appendChild(styleEl)
    })

    onUnmounted(() => {
        if (styleEl) {
            document.head.removeChild(styleEl)
            styleEl = null
        }
    })
}