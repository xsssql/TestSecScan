import { createApp, type App as VueApp } from 'vue';
import App from './App.vue';
// i18n 运行时（2026-09-17 重写，见 src/i18n/index.ts）：纯 key 文案 + cn 兜底 + 磁盘热加载
import { i18n, initI18n } from './i18n';
// 自绘基础 UI 层（2026-09-20）：替代原先的 `bootstrap/dist/css/bootstrap.min.css`。
// 必须**早于组件 CSS** 加载，否则组件里对同名类的覆盖（如 ScanSetting.css 的 .btn）会被它盖掉。
// 详见 src/css/ui-base.css 头部说明（含"为什么连 reboot 一起搬"）。
import './css/ui-base.css'
import './assets/scrollbar.css'
// 全局主题（2026-09-26）：白天/黑夜切换，dark 配色见 theme-dark.css，
// 必须在挂载前 initTheme() 恢复上次选择，避免首帧闪白/闪黑
import { initTheme } from './theme/themeManager'
// 主题语义变量总表（2026-09-27）：--tss-* light 全套 + dark 补充，
// 宿主组件（自绘菜单/右键菜单）与插件 iframe 共同消费，见 theme-vars.css 头部说明
import './theme/theme-vars.css'
import './theme/theme-dark.css'
// 自动兜底层：tools_dark_theme_gen.py 扫描全部浅色背景生成（后加载，覆盖组件内残留的浅色）
import './theme/theme-dark-auto.css'
import clickOutside from '@/components/other/clickOutside'
// v-ctx-fit（2026-11-09）：自绘右键菜单视口内自动纠偏，修复"表格底部右键菜单被窗口
// 边缘截断"的全局问题。工具与实现说明见 src/components/js/utils/ctxMenuFit.ts
import { ctxFitDirective } from '@/components/js/utils/ctxMenuFit'
// 四端版本号（2026-10-12）：见文件末尾 refreshAppVersions 调用处说明
import { refreshAppVersions } from '@/components/js/utils/appVersions'

initTheme()

// ── 软件渲染降级（2026-10-23，UOS/低配机 CPU 优化）────────────────────────
// 背景：GUI 在无 GPU 加速的环境（统信 UOS 常见、虚拟机/RDP 也会）里由 Chromium 的
// SwiftShader 做软件光栅。此时任何"每帧重绘"的装饰动画（条纹位移、阴影呼吸、整行高亮）
// 都会成倍放大成持续 CPU；用户实测主窗口静置 30%~40%，最小化到托盘才归零。
// 做法：启动时探测 WebGL 的实际渲染器，命中 SwiftShader/llvmpipe/software 就给根元素
// 打上 `tss-software-rendering`，由 ui-base.css 关闭纯装饰动画（加载转圈等功能性动画保留）。
// 探测只做一次、随即释放 WebGL 上下文，避免长期占用显存/进程资源。
function detectSoftwareRendering(): boolean {
  try {
    const canvas = document.createElement('canvas')
    const gl = canvas.getContext('webgl') as WebGLRenderingContext | null
    if (!gl) return true // 连 WebGL 都拿不到：按软件渲染处理（不会比现状更差）
    const ext = gl.getExtension('WEBGL_debug_renderer_info')
    // 有 debug 扩展时取未被脱敏的渲染器名；没有时退回 RENDERER（部分环境只给 "WebKit WebGL"，
    // 此时不会误判为软件渲染——宁可少降级，也不要在有 GPU 的机器上无故关动画）。
    const renderer = ext
        ? String(gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) || '')
        : String(gl.getParameter(gl.RENDERER) || '')
    gl.getExtension('WEBGL_lose_context')?.loseContext()
    return /swiftshader|llvmpipe|softpipe|software/i.test(renderer)
  } catch {
    return false // 探测异常时保持既有行为，不误伤有 GPU 的机器
  }
}
if (detectSoftwareRendering()) {
  document.documentElement.classList.add('tss-software-rendering')
}

const app: VueApp = createApp(App);

app.use(i18n);
app.directive('click-outside', clickOutside)
app.directive('ctx-fit', ctxFitDirective)
app.mount('#app');

// 语言对齐（2026-09-17）：读 config.language 并套用磁盘语言包。
// 挂载后执行、不阻塞首屏；默认语言是中文，故中文用户无感知。
void initI18n();

// 四端版本号对齐（2026-10-12）：界面显示的版本必须等于**产物真实版本**。
// 主进程回传 GUI=app.getVersion()（electron-builder 注入）、三端=包内 manifest.json 的 version，
// 取回后就地覆盖 appVersions 的版本表（关于弹窗/启动画面/合规页都读它）。
// 同样挂载后异步执行、不阻塞首屏；取不到（开发态无清单）时保留兜底值。
void refreshAppVersions();

// 3.536：**GUI 不再探测公共服务连通性** —— GUI 常部署在无网络环境，所有对反链平台
// （TestSecVulnService）的访问都在控制器侧（含连通性探测：控制器启动时自检并经日志
// 通道告知 GUI）。此前 main.ts 直连 scan.xsssql.com 探测，既在有网环境下多余、又把
// 服务地址硬编码进了 GUI（控制器换域名后这里漏改，刷屏 ERR_CONNECTION_REFUSED）。