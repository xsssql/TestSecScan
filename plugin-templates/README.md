# TestSecScan 插件商店示例（10 个）

本目录是 **TestSecScan 插件商店示例插件**的源码包，结构与 `TestSecVulnService` 插件商店规范一致：

```
PluginTest/<uuid>/
  Plugin/
    Controller/<uuid>/info.yaml      # 必需：插件元数据（含 languages 多语言节点）
    Controller/<uuid>/src/           # 控制器 WASM 插件源码（Go，wasip1，自包含）
    Controller/<uuid>/build/controller.wasm   # 预编译产物（未签名，加载前需一键签名）
    scan/<uuid>/src/                 # 扫描节点 WASM 插件源码（Go，wasip1）
    scan/<uuid>/build/scan.wasm
    gui/<uuid>/src/                  # GUI 插件源码（Vue SFC 示例）
    gui/<uuid>/build/app.js          # 编译产物（可直接被 GUI 外部插件 SDK 加载，window.tss）
  dist/<uuid>.zip                    # 上传插件商店用 zip（顶层为 Plugin/）
```

## 十个示例一览

| uuid | 名称 | 功能（控制器 / 扫描节点 / GUI） |
| --- | --- | --- |
| plugin-ping-0001 | 连通性测试助手 | Ping→Pong 链路探测 / 数据追加标记 / 发送 Ping 按钮 |
| plugin-taskstats-0002 | 任务统计面板 | GetTaskList 统计 / 过滤钩子 / 任务统计卡片 |
| plugin-vulnwatch-0003 | 漏洞关键字监控 | GetVulnList 查询 / 过滤钩子 / 漏洞等级分布 |
| plugin-encodekit-0004 | 编码工具箱 | Base64/URL/MD5 转换 / 数据标记 / 编码请求 |
| plugin-hookaudit-0005 | Hook 流量审计 | GetHookRulesList 汇总 / MITM 请求附加审计头 / 审计面板 |
| plugin-sysinfo-0006 | 系统信息总览 | UUID/时间能力演示 / 能力声明 / tss.system 总览 |
| plugin-scheduler-0007 | 定时任务助手 | GetTaskList 调度查询 / 时间戳标记 / task:changed 订阅 |
| plugin-proxyctl-0008 | 代理控制台 | 代理指令日志演示 / MITM URL 改写 / 代理按钮 |
| plugin-dedupe-0009 | 漏洞去重助手 | GetVulnList 去重 / 过滤钩子 / 去重统计 |
| plugin-healthcheck-0010 | 健康检查 | 状态+时间返回 / 能力声明 / 一键健康检查弹窗 |

## 生成与重新构建

```powershell
powershell -ExecutionPolicy Bypass -File tools\generate-examples.ps1
```

- 控制器 / 扫描 wasm 用本地 Go 工具链编译（`GOOS=wasip1 GOARCH=wasm`，自包含无第三方依赖，
  VulnService 构建服务可原样复编）；
- 生成后自动拷贝一份到控制器插件默认加载目录 `CtlConfig/plugins/<uuid>/`；
- 编译失败时回退到样例 wasm（保证结构完整可签名加载）。

## 上传与签名

1. 上传：GUI「插件商店 → 我的插件」→ 分享（或直接调用 `SharePluginToMarket`），
   或把 `dist/<uuid>.zip` 通过 `/api/v1/plugin/submit` 提交待审核；
2. 本地加载：插件已放在控制器 `CtlConfig/plugins/<uuid>/`，初始为**未签名**状态，
   GUI「我的插件」页右键 →「一键签名」（`SignPluginLocal`，控制器本地 Ed25519 私钥签名
   Controller/scan 的 build/*.wasm 并写 sig.json），签名后控制器 wasmPlugin 自动加载；
3. GUI 目标：`Plugin/gui/<uuid>/build/app.js` 为 `window.tss` 兼容产物，
   可被 GUI 外部插件 SDK（`TestSecScanGui/plugins/`）加载。

## GUI 自动安装

从商店下载含 GUI 目标的插件后，控制器会把插件包推给 GUI（`PluginPackageGui`）；
GUI 保存到 `GuiConfig/plugins/<uuid>/package.zip` 后自动调用 `plugin:install-gui`，
把 `Plugin/gui/<uuid>/build/` 产物转换为 `plugins/<uuid>/`（index.html 包装页 + plugin.json），
插件立即出现在「插件」标签页。转换逻辑：`TestSecScanGui/electron/eleMain/plugin/`
（`zipUnpack.ts` 零依赖解压 + `guiPluginInstaller.ts` 安装器）。
