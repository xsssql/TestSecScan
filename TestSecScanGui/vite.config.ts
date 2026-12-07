import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import electron from 'vite-plugin-electron/simple'
import path from 'path'

// ── 开发期开启 Chromium DevTools 协议（CDP）端口 9222（2026-09-15）──────────────
// 用途：用脚本/自动化直接读渲染进程的 DOM、控制台与网络，做 UI 断言（元素是否存在、
// 文案是否正确），不依赖"截图后靠人/模型看图"。CDP 端口起来后可访问：
//   http://127.0.0.1:9222/json/list      → 页面列表（含 webSocketDebuggerUrl）
//   http://127.0.0.1:9222/json/version   → 浏览器版本
//
// 为什么写在这里、而不是 package.json 的 dev 脚本：
//   1. `pnpm dev` 跑的只是 `vite`，真正拉起 Electron 的是 vite-plugin-electron 插件，
//      package.json 的脚本无法把命令行参数传给 Electron；
//   2. 该插件本身支持由环境变量注入 Electron 启动参数——它会读 REMOTE_DEBUGGING_PORT
//      并拼成 `--remote-debugging-port=<值>`（见
//      vite-plugin-electron/dist/base-*.mjs 的 startupEnv 表），所以设这个变量即可；
//   3. 本项目在 Windows 下用的是 pnpm 11：脚本里写 `VAR=value vite` 会被 cmd.exe 拒绝
//      （实测报 "'REMOTE_DEBUGGING_PORT' 不是内部或外部命令"），而 pnpm 11 已不再支持
//      shell-emulator 配置项（`pnpm config get shell-emulator` 恒为 undefined），
//      因此 package.json 里没有可靠的跨平台写法（除非额外引入 cross-env 依赖）。
//
// 生效范围：仅开发模式（插件的启动逻辑挂在 configureServer，`vite build` 不会拉起 Electron）。
// 关闭方式：REMOTE_DEBUGGING_PORT=0 pnpm dev（值为 0/false 时插件不追加该参数）。
// 安全提示：该端口仅监听本机，但任何本机进程都能通过它读页面并执行脚本，勿在共享环境开启。
process.env.REMOTE_DEBUGGING_PORT ||= '9222'

export default defineConfig({
  plugins: [
    vue(),
    electron({
	  main: {
		entry: 'electron/main.ts',
		vite: {
		  build: {
			outDir: 'dist-electron',
		  }
		}
	  },
	  preload: {
		input: 'electron/preload.ts',
	  },
	}),
  ],

  resolve: {
    alias: {
		'@': path.resolve(__dirname, 'src'),
		'@electron': path.resolve(__dirname, 'electron')
	},
	extensions: ['.ts', '.js', '.vue'],
  },

  css: {
    transformer: 'lightningcss',
    lightningcss: {
      errorRecovery: true,
    },
  },
  server: {
    port: 5173,
    // 文件监听排除清单（2026-10-08 新增，CPU 优化）────────────────────────────
    // 背景：用户反馈「GUI 一启动 node.exe（=dev server）与 electron CPU 都很高」。
    // Vite 的 dev 监听器（chokidar）默认只排除 node_modules/.git，而本仓库根目录下还有
    // 约 400MB 与前端源码**无关**的目录（实测：dist_electron 221M / components-stage 85M /
    // plugins-src 79M / dist 5.9M / pkg-stage 3.4M / dist-electron 1.5M），启动时要递归
    // 遍历并逐文件注册监听，随后这些目录里任何写入（打包产物、插件对账、日志）都会产生
    // 文件事件 —— 全都要过 dev server 的事件处理，属于纯粹的无效开销。
    //
    // 注意**不能**把 GuiConfig/ 整个排掉：src/i18n/index.ts 静态 import 了
    // GuiConfig/language/*.json（译者改文件即生效是既有特性，见 App.vue 说明），
    // 只排除体积大且与前端模块图无关的子目录（certs 存私钥、plugins 是运行副本）。
    watch: {
      ignored: [
        '**/node_modules/**',
        '**/.git/**',
        '**/dist/**',
        '**/dist_electron/**',
        '**/dist-electron/**',
        '**/components-stage/**',
        '**/pkg-stage/**',
        '**/plugins-src/**',
        '**/plugins/**',
        '**/go_backend/**',
        '**/components/.build-check/**',
        '**/log/**',
        '**/certs/**',
        '**/GuiConfig/certs/**',
        '**/GuiConfig/plugins/**',
        '**/.update/**',
      ],
    },
  },
  build: {
    target: 'es2022',
  },
  optimizeDeps: {
    exclude: ['electron']
  }
})