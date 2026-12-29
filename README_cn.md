**简体中文** | [English](README.md) | [日本語](README_ja.md) | [한국어](README_ko.md) | [Русский](README_ru.md) | [Español](README_es.md)

<div align="center">

# TestSecScan

**分布式漏洞扫描系统**

Web / 主机漏洞扫描 · AI 渗透代理 · 代码审计 · SCA · MCP 自动化

[下载发行包](https://github.com/xsssql/TestSecScan/releases)
· [快速开始](#快速开始)
· [分布式部署](#分布式部署)
· [自动化集成](#自动化集成)
· [从源码构建](#从源码构建)

</div>

> 本工具仅可用于已获得明确书面授权的安全测试场景，使用前请阅读文末[合规声明](#合规声明)。
> 文中截图里的扫描目标均为测试环境。

## 目录

- [简介](#简介)
- [界面预览](#界面预览)
- [整体架构](#整体架构)
- [功能特性](#功能特性)
- [快速开始](#快速开始)
- [节点与组件说明](#节点与组件说明)
- [分布式部署](#分布式部署)
- [自动化集成](#自动化集成)
- [POC 模板](#poc-模板)
- [从源码构建](#从源码构建)
- [升级](#升级)
- [常见问题](#常见问题)
- [合规声明](#合规声明)

## 简介

TestSecScan 是一套分布式漏洞扫描系统，由**控制器、桌面端 GUI、扫描节点、AI 渗透代理**四部分组成。

它把 Web 资产采集、POC 漏洞扫描、主机端口与服务识别、指纹识别、代码审计、SCA 组件分析、AI 渗透验证和报告导出收拢到同一套任务体系里：GUI 负责交互与展示，控制器负责调度与数据，扫描节点和 AI 渗透代理负责执行，三者可以部署在不同机器上横向扩展。系统同时提供 HTTP API 与 MCP（Model Context Protocol）接口，便于接入 CI/CD 流水线，或交给大模型 Agent 驱动。

**主要特点**

- **分布式架构**：控制器统一调度，扫描节点与 AI 渗透代理可部署在多台机器；组件之间通过 mTLS（TLS 1.3 + HTTP/2 双向认证）通信，证书自动签发、自动续签。
- **多形态 POC**：支持 YAML、Go（热加载）、WASM（沙箱）三类模板，内置万级规模的 POC 库，可在线编辑、单发实测，并通过 POC 商店分发。
- **Web 与主机双线扫描**：Web 侧覆盖主动 POC 扫描、爬虫、被动流量代理采集、指纹识别与版本匹配；主机侧覆盖端口扫描、服务识别、组件漏洞与弱口令探测。
- **AI 渗透代理**：由大模型驱动的 ReAct 式渗透验证，把“发现漏洞”推进到“验证可利用性”，并生成任务级渗透报告。
- **代码审计与 SCA**：规则匹配 + AST 过程间污点分析 + 依赖组件漏洞（SCA）比对。
- **自动化友好**：HTTP API、CI/CD 扫描门禁、MCP 服务（200 余个工具）。
- **中英双语**：界面、日志、命令行帮助均提供中英文。

## 界面预览

| | |
|---|---|
| <img src="docs/images/overview.png" alt="系统总览"> | <img src="docs/images/task-template.png" alt="新建 Web 任务：扫描模板"> |
| 系统总览 | 新建 Web 任务：选择扫描模板 |
| <img src="docs/images/scan-result.png" alt="扫描结果"> | <img src="docs/images/vuln-detail.png" alt="漏洞详情"> |
| 扫描结果（实时匹配结果树 + 任务详情） | 漏洞详情（请求 / 响应报文） |
| <img src="docs/images/host-scan.png" alt="主机扫描"> | <img src="docs/images/ai-agent.png" alt="AI 渗透代理"> |
| 主机扫描：内置扫描模板 | AI 渗透代理：会话过程与任务历史 |

<details>
<summary>更多界面（点击展开）</summary>

| | |
|---|---|
| <img src="docs/images/task-list.png" alt="任务列表"> | <img src="docs/images/task-advanced.png" alt="高级设置"> |
| 任务列表 | 新建 Web 任务：高级设置 |
| <img src="docs/images/passive-proxy.png" alt="被动流量代理设置"> | <img src="docs/images/poc-list.png" alt="POC 模板列表"> |
| 被动流量代理、端口监听与黑白名单 | POC 模板列表 |
| <img src="docs/images/host-vuln-template.png" alt="主机漏洞模板编辑"> | <img src="docs/images/poc-store.png" alt="POC 商店"> |
| 主机漏洞模板编辑 | POC 商店 |
| <img src="docs/images/fingerprint.png" alt="指纹识别"> | <img src="docs/images/ca-rules.png" alt="代码审计规则"> |
| 指纹识别 | 代码审计规则 |
| <img src="docs/images/sca-lib.png" alt="SCA 组件库"> | <img src="docs/images/cve-lib.png" alt="CVE 漏洞库"> |
| SCA 组件库 | CVE 漏洞库 |
| <img src="docs/images/ai-prompts.png" alt="提示词组配置"> | <img src="docs/images/mcp.png" alt="MCP 接口"> |
| AI 渗透代理：提示词组配置 | MCP 接口 |
| <img src="docs/images/brute.png" alt="爆破"> | <img src="docs/images/stress-report.png" alt="压力测试报告"> |
| 爆破：数据包与变量设置 | 压力测试报告 |
| <img src="docs/images/plugin-store.png" alt="插件商店"> | <img src="docs/images/plugin-config.png" alt="内置插件配置"> |
| 插件商店 | 内置插件配置 |
| <img src="docs/images/path-scan.png" alt="目录扫描字典"> | <img src="docs/images/encoding.png" alt="编码解码"> |
| 目录扫描字典 | 编码解码 |

</details>

## 整体架构

```
桌面端 GUI   TestSecScanGui          任务编排、结果展示、系统设置；只连接控制器，不执行扫描
      │  mTLS（TLS 1.3 + HTTP/2 双向认证），默认端口 8812
      ▼
控制器       TestSecController       任务队列与调度、漏洞库与扫描结果、证书签发、HTTP API、MCP 服务
      │
      ├─ mTLS ──▶  扫描节点（TestSecScanClient，可部署多台）
      │            执行 POC / 爬虫 / 被动代理 / 主机扫描
      │
      ├─ mTLS ──▶  AI 渗透代理（TestSecScanAiAgent，可部署多台）
      │            大模型驱动的漏洞验证、代码审计、SCA
      │
      └─ HTTPS ─▶  官方云端服务（TestSecVulnService，可选）
                   POC / 插件商店、漏洞库同步、反连平台、在线升级
```

| 组件 | 工程目录 | 可执行文件 | 职责 |
|---|---|---|---|
| 桌面端 GUI | `TestSecScanGui` | `TestSecScan` | Electron + Vue 3 桌面端，负责交互与展示；单机模式下负责拉起本机的控制器、扫描节点与 AI 渗透代理 |
| 控制器 | `TestSecController` | `TestSecController` | 系统中枢：注册与证书、任务队列与调度、漏洞与结果存储、POC 库、HTTP API、MCP 服务 |
| 扫描节点 | `TestSecScanClient` | `TestSecScanClient` | 执行 Web / 主机扫描、爬虫、被动代理、爆破与压力测试等实际动作 |
| AI 渗透代理 | `TestSecScanAiAgent` | `TestSecScanAiAgent` | 执行 AI 渗透会话、代码审计与 SCA 分析 |
| 更新器 | `TestSecScanUpdater` | `TestSecScanUpdater` | 免安装版与在线升级的程序替换执行器 |

通信与安全机制：

- 控制器同时是内置 CA。节点、GUI、AI 渗透代理首次注册时自动生成密钥并申请证书，**不需要从控制器拷贝证书**；注册成功后各组件使用各自独立的证书通信。
- 证书有效期：节点证书 30 天、CA 10 年、服务端证书 5 年；剩余不足 7 天时自动续签。
- 注册口令以 `tss1_` 开头，控制器只保存其哈希；支持注册窗口（默认 2 小时，最长 24 小时）与长期注册令牌（默认 90 天，可限定 `gui` / `scan` / `ai` 角色）。
- 支持“免注册口令”窗口（固定 10 分钟）和来源 IP 白名单（`ctl.AllowSourceIPs`）。

## 功能特性

### Web 扫描

- **目标采集**：手工添加 URL（HTTP / WebSocket / SSE），或通过被动流量代理采集浏览器流量；支持在“拦截数据包”页签对被代理的请求进行拦截与修改。
- **POC 扫描**：按扫描模板或精选 POC 清单执行，支持排除指定 POC；可开启本地 CVE 库的版本匹配。
- **爬虫与增量**：自动化爬虫（深度 1–10）、增量扫描、定时任务。
- **资产识别**：网站指纹过滤与主动指纹探测、版本匹配、实时敏感信息识别。
- **范围控制**：黑白名单域名、匹配替换规则、Cookie 与自定义协议头、Hosts、限定扫描范围、跳过扫描配置。
- **调度**：多节点分布扫描、扫描优先级、并发 / 超时 / 重试控制。

### 主机扫描

- 目标支持 IP、域名、CIDR 网段与 URL，可排除目标与端口。
- TCP / SYN 端口扫描、Ping 与 ARP 存活探测、Banner 抓取与服务识别。
- 内置主机扫描模板：TOP100 快速扫描、常用端口标准扫描、全端口深度扫描、Web 服务指纹扫描、内网弱口令专项、禁 Ping 直连扫描、TOP1000 标准扫描等。
- 主机组件模板探测与 CVE 版本区间匹配；可选弱口令尝试（Redis、FTP、MongoDB、Memcached、HTTP Basic）与 UDP 组件探测（DNS、SNMP、NTP）。

### 指纹识别

独立的指纹识别任务，固定探测首页、`favicon.ico`、`robots.txt`，可选深度探测。规则库按 `lang` / `app` / `server` / `os` / `waf` / `cdn` / `device` 七个维度组织，内置约 1.2 万条规则，支持自定义规则与启停。

### POC 模板

- 模板列表、POC 商店、扫描模板管理。
- 内置 Web 模板编辑器、主机模板编辑器、Go 模板与 WASM 模板工程，以及单发“测试验证”。
- 支持漏洞等级、CVE 编号、CWE、CVSS、适用组件、多语言文案等元数据；模板可签名后进入商店分发。

### 代码审计与 SCA

- 上传源码包（`.zip` / `.rar` / `.7z` / `.tar.gz` / `.gz`），由 AI 渗透代理执行审计。
- 规则匹配（正则 / 多关键字 + 路径过滤）+ AST 过程间污点分析，支持 PHP、Python、Java、JavaScript / TypeScript、Go、C / C++、C#、Ruby 等语言。
- SCA：解析代码审计包内的依赖清单，与离线 SCA 漏洞库比对。
- 审计结果可标记等级与状态、加入豁免（抑制）、生成 AI 修复建议、批量构建 POC。

### AI 渗透代理

- **节点管理**：查看在线 AI 渗透代理的 CPU / 内存负载，自动或指定节点执行。
- **会话**：在扫描结果的漏洞上右键“AI 分析”即可发起验证会话；支持自由对话与配置自检；可查看会话过程与任务报告，结束后可继续追问。
- **可配置**：提示词组、技能库、内置工具、外部工具调用、工程流程图。
- **安全约束**：安全模式、危险动作确认、外部工具签名。
- **模型接入**：兼容 OpenAI Chat Completions、OpenAI Responses、Anthropic Messages 三类协议，支持自定义 BaseURL。

### 其他工具

- **反连平台**：DNSLog、ICMP、TCP、UDP 四类回连记录，支持临时域名与端口监听。
- **数据包重放与爆破**：Intruder 风格的 HTTP 爆破，支持笛卡尔积（cluster bomb）与平行（pitchfork）两种模式、命中关键字判定。
- **压力测试**：固定并发、固定速率、指定总量三种负载模型，输出 KPI、错误分布与逐请求明细。
- **目录扫描**：目录字典模板管理与扫描。
- **全局 Hook 配置**：按关键字配置流量捕获规则，查看命中流量。
- **动态插件**：插件商店、插件目录沙箱权限、控制器本地签名。
- **报告导出**：HTML / Markdown / Word / PDF。

## 快速开始

### 下载与安装

前往 [Releases](https://github.com/xsssql/TestSecScan/releases) 下载对应平台的发行包：

| 平台 | 发行包 | 说明 |
|---|---|---|
| Windows x64 / x86 | `TestSecScan-<版本>-x64-setup.exe`、`-ia32-setup.exe` | NSIS 向导式安装版，可选安装目录 |
| Windows | `TestSecScan-<版本>-windows-amd64-portable.zip` | 免安装版，解压即用 |
| Linux amd64 / arm64 | `TestSecScan-<版本>-linux-<架构>-portable.zip` | 免安装版，解压后运行启动器 `testsecscan.sh` |
| macOS amd64 / arm64 | `TestSecScan-<版本>-darwin-<架构>-portable.zip` | 免安装版（未签名包） |

文件名以 Releases 页面实际发布为准。发行包内已包含控制器、扫描节点、AI 渗透代理与更新器，无需另外下载。安装根目录布局：

```
<安装根>/
├─ TestSecScan                 # 桌面端 GUI
├─ Controller/                 # 控制器（CtlConfig/ 配置与数据、log/ 日志）
├─ ScanNode/                   # 扫描节点（ScanConfig/ 配置）
├─ AiAgent/                    # AI 渗透代理（AiConfig/ 配置）
└─ TestSecScanUpdater          # 更新器
```

运行环境：Windows 10 及以上，或主流 Linux / macOS 发行版；桌面端基于 Electron 42。

### 单机模式（默认）

1. 启动 GUI，阅读并同意《用户协议》与《隐私政策》。
2. 默认为单机模式，GUI 会自动拉起本机的控制器、扫描节点与 AI 渗透代理，无需手工配置。
3. 首次启动时界面会给出「快速开始」指引，之后可随时在「关于」菜单重新打开。

### 发起第一个 Web 扫描

产品内置的推荐流程如下（被动流量采集方式）：

1. **启动被动流量监听**：打开「新建Web任务」，进入「任务设置 > 被动流量端口监听设置」，点击「启动」。
2. **安装根证书**：点击「自动安装根证书」，把 MITM 根证书安装到扫描节点所在机器。这是代理 HTTPS 流量的前提。
3. **设置浏览器代理**：把浏览器代理指向监听地址，默认端口 `8890`。
4. **勾选扫描 URL**：切换到「扫描Url」页签，勾选需要扫描的 URL（也可以在这里直接手工添加 URL）。
5. **保存并开始**：在「任务设置2」选择扫描模板，进入「高级设置」填写任务名称，点击「保存并开始」。
6. **查看结果**：打开「任务列表」，在目标任务上点击鼠标右键，选择「查看扫描结果」。

如果只需要扫描已知 URL，可以跳过第 1–3 步，直接在「扫描Url」页签添加 URL 后保存并开始。

### 发起主机扫描

打开「主机、Web扫描 > 主机扫描」，填写目标（支持 IP / 网段 / 域名 / URL 混合、多行粘贴），按需选择内置主机扫描模板与扫描配置，点击「保存并开始」或「添加定时任务」。

### 使用 AI 渗透代理

1. 在「AI 渗透代理 > 设置」中配置模型服务商（兼容 OpenAI / Anthropic 协议，支持自定义 BaseURL）。
2. 确认面板顶部显示在线节点。
3. 在「扫描结果」的漏洞上右键选择“AI 分析”，即可对该漏洞发起验证会话；会话过程与报告在「AI 渗透代理」面板中查看。

## 节点与组件说明

### 控制器 `TestSecController`

控制器是系统中枢，不依赖 GUI，可以单独以命令行方式运行（适合服务器或容器部署）。

```bash
TestSecController            # 无参数启动
TestSecController --help     # 查看帮助
```

无参数启动即运行控制器；其余管理命令见下表（参数使用 `--flag value` 或 `--flag=value` 形式）。

常用管理命令：

| 命令 | 作用 |
|---|---|
| `TestSecController -reg` | 启动控制器，并开启 10 分钟“免注册口令”注册窗口（只在启动时开；控制器已在运行时直接退出） |
| `TestSecController enroll open [--hours 2] [--countdown 10] [--max-uses 0] [--no-start]` | 打开注册窗口并生成注册口令；`--hours` 最长 24，`--countdown 0` 不等待，`--max-uses` 限定可注册节点数，`--no-start` 只生成口令不启动 |
| `TestSecController enroll close` | 关闭注册窗口并吊销窗口口令（已注册节点不受影响） |
| `TestSecController token new [--role gui\|scan\|ai] [--days 90] [--countdown 10] [--max-uses 0] [--no-start]` | 生成长期注册令牌；`--role` 留空表示不限角色 |
| `TestSecController token list` | 列出令牌（不含明文） |
| `TestSecController token revoke <ID>` | 吊销令牌（已注册节点不受影响） |
| `TestSecController node list` | 查看节点台账 |
| `TestSecController node revoke <UUID>` | 吊销节点证书，该节点无法再续签 / 重连 |
| `TestSecController ca info` | 查看 CA 证书指纹与 PKI 目录 |

说明：

- `enroll open` 打印的注册口令**只显示一次**，请立即复制；默认倒计时 10 秒后继续启动控制器，控制器已在运行时热生效、无需重启。
- 命令行语言可用环境变量 `TSS_CLI_LANG=cn|en` 强制指定，默认跟随配置或系统语言。

主要配置项（`Controller/CtlConfig/CtlConfig.yaml`，首次启动自动生成，所有配置项均带中文说明；启动时只补缺失项，不覆盖已填写的值）：

| 配置键 | 默认值 | 说明 |
|---|---|---|
| `ctl.TcpSec.ListenPort` | `0.0.0.0:8812` | 节点 / GUI / AI 渗透代理接入端口（mTLS）；端口被占用时自动向上改选 |
| `ctl.api.enabled` | `false` | 是否启用 HTTP API 服务 |
| `ctl.api.listen` | `:8443` | HTTP API / MCP 监听地址 |
| `ctl.api.httpEnabled` | `false` | 是否在同一端口同时接受 HTTP 明文访问 |
| `ctl.api.mcp.enabled` | `false` | 是否启用 MCP 服务（端点默认 `/mcp`） |
| `ctl.AllowSourceIPs` | 空 | 全局来源 IP 白名单（单 IP 或 CIDR），节点接入、被动流量、API 接口共用；留空表示允许所有来源 |
| `ctl.ScanningRange` | 空 | 默认限定扫描范围，防止超范围扫描 |
| `ctl.DBConf.DatabaseType` | `sqlite` | 数据库类型：`sqlite`（默认）/ `mysql`（5.6.5+）/ `postgres`（9.6+） |
| `ctl.intranetDeploy` | `false` | `true` 为内网部署：不再连接官方云端服务，不拉取云端内容 |
| `Language` | 跟随系统 | 界面与日志语言：`cn` / `en` |

其他相关文件：提示词组 / 技能库 / 服务商组在 `CtlConfig/ai/*.json`；每个节点的个性化配置在 `CtlConfig/nodes/<节点UUID>.yaml`；内置 CA 与证书在 `certs/tcpsec`。

### 扫描节点 `TestSecScanClient`

```bash
# 写入控制器地址与注册口令后启动
TestSecScanClient -controller <控制器IP>:8812 -token <注册口令>
```

也可以把信息写进 `ScanConfig/ScanConfig.yaml` 后直接启动：`scan.ControllerAddr`（控制器地址，留空回落到 `127.0.0.1:8812`）、`scan.TcpSec.EnrollToken`（注册口令）、`scan.TcpSec.CertDir`（证书目录，默认 `certs/scannode`）。除 `-controller` 与 `-token` 外的参数会被忽略。

扫描节点承担的实际工作包括：POC 扫描、爬虫、被动代理与流量拦截、主机端口与组件探测、指纹探测、爆破与压力测试。

### AI 渗透代理 `TestSecScanAiAgent`

```bash
TestSecScanAiAgent -controller <控制器IP>:8812 -token <注册口令>
```

配置文件为 `AiConfig/AiAgent.yaml`：`ai.ControllerAddr`、`ai.TcpSec.EnrollToken`、`ai.TcpSec.CertDir`（默认 `certs/aiagent`）。AI 渗透代理为纯 Go 实现（`CGO_ENABLED=0`），可交叉编译，自身不内置模型，模型由所配置的服务商提供。

### 桌面端 GUI

GUI 有两种运行模式，由 `GuiConfig/config.yaml` 的 `config.SingleModeConfig.RunMode` 决定，模式变更下次启动生效：

| 模式 | 取值 | 行为 |
|---|---|---|
| 单机部署（默认） | `single` | 启动时拉起本机的控制器、扫描节点、AI 渗透代理 |
| 分布式 | `distributed` | 只连接远程控制器，不拉起本机组件 |

常用启动参数：`--help` 显示帮助；`--debug`（等价写法 `-d`、`--no-components`、`--skip-components`、`--skip-nodes`、`--tss-debug`）为调试模式，启动时不拉起本机的控制器、扫描节点与 AI 渗透代理，便于只调界面。全局快捷键 `Ctrl+Shift+I` 可切换开发者工具。

## 分布式部署

### 适用场景

- 扫描节点分布在不同网段，需要就近访问目标。
- 需要更多节点提升并发，或把 AI 渗透代理单独部署在能访问大模型 API 的机器上。
- 服务器上以无 GUI 方式运行控制器，多人通过 GUI 远程接入。

### 端口清单

| 端口 | 方向 | 用途 |
|---|---|---|
| 8812/TCP | 节点、GUI、AI 渗透代理 → 控制器 | 接入控制器（mTLS），对应 `ctl.TcpSec.ListenPort` |
| 8443/TCP | API / MCP 客户端 → 控制器 | HTTP API 与 MCP（默认关闭，启用后监听） |
| 8890/TCP | 浏览器 → 扫描节点 | 被动流量代理监听（任务级，可在界面修改） |
| 443/TCP | 控制器 → 官方云端服务 | 商店、库同步、在线升级（可选；内网部署模式不连） |

### 部署步骤

**第 1 步：在控制器所在机器生成注册口令**

```bash
# 方式 A：打开注册窗口并生成注册口令（默认 2 小时有效），随后启动控制器
TestSecController enroll open

# 方式 B：启动控制器，并开启 10 分钟“免注册口令”窗口（窗口期内节点只需控制器 IP + 端口即可注册）
TestSecController -reg
```

终端会先打印注册口令（`tss1_` 开头）与节点接入命令，**口令只显示一次**，请立即复制。同一个口令在有效期内可以注册多个节点。

**第 2 步：在节点机器上注册并启动**

```bash
# 扫描节点
TestSecScanClient -controller <控制器IP>:8812 -token <注册口令>

# AI 渗透代理
TestSecScanAiAgent -controller <控制器IP>:8812 -token <注册口令>
```

首次注册时节点自动生成密钥并申请证书，不需要从控制器拷贝证书；注册成功后节点使用独立证书，不再依赖口令。

**第 3 步：GUI 接入（可选）**

在 GUI 中打开「设置 > 运行配置 > 运行模式配置 > 分布式模式」，填写控制器 IP、端口与注册口令，点击「注册到控制器」。GUI 不需要命令行。

**第 4 步：验证**

```bash
TestSecController node list      # 查看节点台账
TestSecController ca info        # 查看 CA 证书指纹
```

### 日常管理

- **长期令牌**：需要频繁注册节点时，用 `token new` 生成长期注册令牌（默认 90 天），用 `token list` / `token revoke <ID>` 管理。长期令牌同样适用于 GUI 的「注册到控制器」。
- **移除节点**：`node revoke <UUID>` 吊销节点证书，该节点无法再续签或重连。
- **限制来源**：在 `ctl.AllowSourceIPs` 填入允许接入的 IP 或网段，留空表示不限制。
- **更换端口**：修改 `ctl.TcpSec.ListenPort` 后重启控制器，节点侧的 `-controller` 同步修改。

### 无 GUI 部署（服务器 / CI 场景）

控制器不依赖 GUI，可以单独部署：

1. 准备控制器二进制，直接运行 `TestSecController` 启动。
2. 在 `CtlConfig/CtlConfig.yaml` 中开启 API：`ctl.api.enabled: true`，按需设置 `ctl.api.listen`；如需 MCP 再开启 `ctl.api.mcp.enabled`。
3. API 账号：首个管理员账号为 `admin`，初始密码随机生成，仅在控制器**首次启动**时以红色 ERROR 日志输出一次（搜索“已创建初始管理员账号”）。也可以在 YAML 的 `ctl.api.auth.apiKeys` 中预置 API Key（仅在首次启动时导入）。
4. 节点注册方式同上；之后通过 HTTP API 或 MCP 创建任务、读取结果。

## 自动化集成

### HTTP API

API 服务默认关闭，开启方式：`ctl.api.enabled: true`，或在 GUI「设置 > API 设置」中启用。监听地址默认 `:8443`（HTTPS，自签证书）。

| 认证方式 | 用法 | 适用场景 |
|---|---|---|
| JWT | `Authorization: Bearer <token>`，通过 `POST /api/v1/auth/login` 获取 | 人机交互、短期脚本 |
| API Key | `X-Api-Key: tss-xxxxx`，在 GUI「设置 > API 设置 > API Key」创建，明文仅创建时返回一次 | 服务间调用、长期自动化 |

每个接口对应独立的权限码，权限码清单见 GUI 的权限组编辑界面；接口清单可通过 `GET /api/v1/apidoc` 获取，全部 MCP 工具也可以经 `POST /api/x/<工具名>` 调用。

```bash
BASE=https://127.0.0.1:8443

# 登录换取 JWT（自签证书环境可加 -k）
TOKEN=$(curl -sk $BASE/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<密码>"}' | jq -r .data.token)

# 导出 Word 报告
curl -sk "$BASE/api/report/export" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"<任务ID>","Format":"docx","Lang":"cn"}' | jq -r .data.Data.Data | base64 -d > report.docx
```

### CI/CD 门禁

面向流水线提供两个端点：`POST /api/v1/ci/scan` 创建扫描任务，`GET|POST /api/v1/ci/gate` 做门禁判定。

```bash
TSS_KEY=tss-xxxxxxxx

# 创建扫描任务（StartNow 缺省为 true，创建即排队启动）
TASK=$(curl -sk -X POST "$BASE/api/v1/ci/scan" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"Urls":["https://staging.example.com"],"TaskName":"ci-main-1234"}')
TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')

# 门禁判定：FailOn 逗号分隔 critical/high/medium/low，默认 critical,high
GATE=$(curl -sk "$BASE/api/v1/ci/gate" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"'$TASKIDE'","FailOn":"critical,high"}')
echo "$GATE" | jq -r '.data.Finished, .data.Gate, .data.Reasons[]?'
# 轮询上一步直到 .data.Finished=true；.data.Gate=pass 视为通过，否则失败
```

`Gate` 的取值为 `pass` / `fail` / `pending`：任务未结束时返回 `pending` 且 `Finished=false`，脚本稍后重试即可。完整示例见 GUI「设置 > API 设置 > CI/CD 接入」。

### MCP

MCP 服务基于 Streamable HTTP（协议版本 `2025-06-18`），把系统的绝大部分能力封装成工具，覆盖任务、漏洞、代码审计、资产测绘、AI 渗透、节点、POC、指纹、反连平台、爆破、压测、插件等 20 余个域，共 200 余个工具。

| 项 | 值 |
|---|---|
| 端点 | `https://<控制器IP>:8443/mcp`（自签证书，客户端需跳过证书校验） |
| 鉴权 | `X-Api-Key: <API Key>` 或 `Authorization: Bearer <JWT>` |
| 权限 | 调用者需持有 `mcp:read` / `mcp:write` 权限码，写工具需要 `mcp:write` |
| 传输 | 支持 SSE 下行流（服务器推送与进度通知） |

开启方式：在 GUI「MCP 接口」页打开「启用 MCP 服务」，点击「保存并重启服务」；或在配置中开启 `ctl.api.mcp.enabled`。客户端配置示例：

```json
{
  "mcpServers": {
    "testsecscan": {
      "url": "https://127.0.0.1:8443/mcp",
      "headers": { "X-Api-Key": "tss-xxxxxxxx" },
      "transport": "http"
    }
  }
}
```

## POC 模板

### 模板类型

| 类型 | 位置（控制器目录下） | 特点 |
|---|---|---|
| YAML | `poc/yaml/**/*.yaml` | 声明式，描述请求步骤与匹配规则，数量最多 |
| Go | `poc/go/<VulnIde>.go` | 以解释器热加载，适合逻辑复杂的验证 |
| WASM | `poc/wasm/` | 在沙箱中运行，需经签名后加载 |

### YAML 模板示例

以内置模板“JBoss JMX Console 未授权访问”为例（节选）：

```yaml
VulnIde: vuln-cve-2010-0738
CVEId: CVE-2010-0738
ScanCategory: web
Level: high
Enabled: true
TestDepth: single-domain
RequestConfigs:
  - Method: GET
    Url: /jmx-console/
    Remark: JBoss 4/5/6 的 JMX 管理台入口；未配置鉴权时直接可访问
  - Method: GET
    Url: /web-console/
MatchRules:
  - MatchType: text             # text / regex / hex / status / expr / time / similarity / oob
    ResponseIndex: -100         # -100 表示任意一个响应，-1 表示最后一个，0..n 表示第 n 个请求的响应
    Target: body
    Condition: contains_any     # contains / not_contains / equals / contains_any / regex 等
    Content: |-
      JMX Agent View
      JMX Management Console
      HtmlAdaptor
    Logic: and
```

`Url` 中可使用 `{{BaseURL}}`、`{{scheme}}` / `{{host}}` / `{{port}}` 等占位符；按类别分为 Web 漏洞模板与主机漏洞模板（后者由组件探针驱动，另含协议解析与 CVE 版本区间规则）。

### 推荐工作流

1. 在「POC模板列表」的编辑器中编写模板，或在「POC商店」获取现成模板。
2. 使用「测试验证」对目标单发实测。
3. 新建任务时精选若干 POC 做定向扫描（API / MCP 中对应 `PocIds` 参数），或保存为扫描模板复用。

## 从源码构建

### 仓库组成

| 目录 | 说明 | 开源仓库 |
|---|---|---|
| `TestSecScanGui` | 桌面端 GUI（Electron + Vue 3 + TypeScript） | 是 |
| `TestSecScanClient` | 扫描节点 | 是 |
| `TestSecScanAiAgent` | AI 渗透代理 | 是 |
| `TestSecTcpSec` | 公共库：mTLS 传输、证书、命令行帮助 | 是 |
| `TestSecScanUpdater` | 升级替换执行器 | 是 |
| `TestSecBuild` | 发布构建工具 | 是 |
| `TestSecController` | 控制器 | 否（随发行包以二进制提供） |
| `TestSecVulnService` | 官方云端服务 | 否 |

控制器与官方云端服务不在开源仓库内。控制器以二进制形式随官方发行包提供（GUI 安装包内已捆绑），因此**使用发行包即可获得完整功能**。从开源仓库自行构建时，构建工具会自动跳过缺失的组件：可以构建扫描节点、AI 渗透代理、更新器与 GUI，但构建出的 GUI 包不捆绑控制器——需要完整的单机体验请使用官方发行包；自行构建的扫描节点与 AI 渗透代理可以注册接入已有的控制器。

### 构建环境

| 依赖 | 版本 | 说明 |
|---|---|---|
| Go | 1.26 及以上 | 工作区 `go.work` 声明 `go 1.26.0`；全部组件为纯 Go（`CGO_ENABLED=0`），可在任意宿主交叉编译 |
| Node.js | ≥ 22.6 | 仅 GUI 构建需要 |
| pnpm | 11.22.0 | GUI 工程的包管理器 |
| Xcode Command Line Tools | — | 仅 macOS 宿主构建 GUI 时需要 |

```bash
go env -w GOPROXY=https://goproxy.cn,direct   # 按需设置模块代理
```

### 使用 TestSecBuild（推荐）

`TestSecBuild` 从当前目录向上查找 `go.work` 定位仓库根，负责控制器、扫描节点、AI 渗透代理、更新器的二进制，以及 GUI 安装版 / 免安装版的构建与产物归位。

```bash
cd TestSecBuild
go run . --version 1.4.0 --list                 # 先看本轮会构建哪些目标（不实际构建）
go run . --version 1.4.0                       # 全量：当前宿主可产出的全部目标
go run . --version 1.4.0 --skip-gui            # 只出扫描节点 / AI 渗透代理 / 更新器等 Go 二进制
go run . --version 1.4.0 --targets windows/amd64     # 只出该平台的全部产物
go run . --version 1.4.0 --targets gui/windows/amd64 # 只出 GUI（自动补齐该平台的 Go 组件）
go run . --version 1.4.0 --out D:/out          # 自定义产物根目录
```

产物布局：

```
release/<版本>/<组件>/<os>/<arch>/<form>/
  controller/windows/amd64/binary/TestSecController.exe   # 旁附 .sha256.txt
  gui/windows/amd64/portable/*.zip                         # 免安装版
  gui/windows/amd64/installer/*.exe                        # NSIS 安装版
```

Go 二进制覆盖 7 个目标：Windows amd64 / 386 / arm64、Linux amd64 / arm64、macOS amd64 / arm64。GUI 的 Windows 产物（安装版 + 免安装版）与 Linux 免安装版可在 Windows 或 Linux 宿主构建；**macOS 包只能在 macOS 宿主构建**，其余宿主上会在结尾的 SKIP 汇总中列出。

### 手动构建单个组件

```bash
# 扫描节点
cd TestSecScanClient && CGO_ENABLED=0 go build -o TestSecScanClient ./cmd

# AI 渗透代理
cd TestSecScanAiAgent && CGO_ENABLED=0 go build -o TestSecScanAiAgent ./cmd
```

### GUI 开发

```bash
cd TestSecScanGui
pnpm install
pnpm dev      # 开发态启动
pnpm build    # vite build + electron-builder
pnpm test     # 单元测试
```

开发态默认不拉起本机的控制器、扫描节点与 AI 渗透代理，并默认打开开发者工具（可在「设置 > 运行配置 > 开发者模式」中关闭）。需要调试三端联动时可用 `--components` / `--with-components` 启动参数拉起组件，或通过环境变量 `TSS_COMPONENTS_DIR` 指定组件目录。

## 升级

- **在线升级**：在 GUI「升级」页检查并应用更新。升级清单来自官方云端服务并带签名校验；控制器作为中介分发到各端，GUI 支持本机自推送替换（可用 `selfpush.enabled: false` 关闭）。
- **离线升级**：把发行包中的免安装 zip 重命名为 `TestSecScan-update.zip`，与 `.sha256.txt` 校验文件一起放到安装根目录，由更新器完成替换。
- 数据库可从 1.4.2 版本（主机扫描上线前）直接升级到当前版本。

## 常见问题

**节点提示“来源 IP 不在白名单”**
把节点所在 IP（或网段）加入 `ctl.AllowSourceIPs`。

**节点注册不上**
先看控制器日志里的“来源 IP 白名单”结论：白名单非空时只允许列表内的 IP，节点 IP 不在表里会收到 `403 ip_not_allowed`，这与 `-reg` 是否生效无关。再确认注册窗口未过期；窗口关闭或到期后重新执行 `enroll open`。

**全新部署找不到注册口令**
全新部署首次启动时，控制器会自动开放一次 2 小时注册窗口，口令随该条日志（`Ctl.TcpSec-70`）只打印一次，也可以在 GUI 设置页的“开放注册”处查看；窗口关闭或到期后重新执行 `enroll open` 即可。

**同一节点换 IP 后连不上**
控制器会拒绝“同一节点标识从不同来源 IP 接入”（`duplicate_identity`），通常出现在整份节点目录被拷贝到另一台机器，或节点出口 IP 发生变化的情况。这是防止证书被冒用的保护机制：请恢复原出口 IP，或在控制器上执行 `node revoke <UUID>` 后让节点重新注册。

**提示证书 `altnames` 不匹配**
节点首次注册时会自动学习连接地址并写入证书 SAN。若仍报错，检查中间的反向代理是否改写了 Host。

**端口被占用**
修改 `ctl.TcpSec.ListenPort` 后重启控制器；节点侧的 `-controller` 同步修改。

**API / MCP 默认访问不了**
HTTP API 与 MCP 服务默认关闭，需要先在配置或 GUI 中开启。MCP 使用自签证书，客户端需开启“忽略 TLS 校验”，或在「设置 > API 设置」中启用 HTTP 明文访问。

**切换数据库**
修改 `ctl.DBConf.DatabaseType` 为 `mysql` 或 `postgres` 并填写连接信息；数据库名不存在时会自动建库，账号需要建库权限。

**命令行输出语言**
默认跟随配置或系统语言，可用环境变量 `TSS_CLI_LANG=cn|en` 强制指定。

## 合规声明

- 本软件是专业安全测试工具，**仅可用于已获得明确书面授权的安全测试场景**（如企业内部安全评估、授权渗透测试、CTF 与教学实验）。
- 未经授权对任何计算机信息系统进行扫描、探测或渗透测试，可能违反《中华人民共和国网络安全法》《中华人民共和国数据安全法》《中华人民共和国刑法》等相关法律法规。
- 使用者应确保在授权范围内使用本工具，并对自己的使用行为负责；因不当使用产生的后果由使用者自行承担。
- 首次启动时需同意《用户协议》与《隐私政策》，协议内容见官网 <https://www.xsssql.com>。

## 许可证

<!-- 待补充：仓库当前未包含 LICENSE 文件，请按实际授权方式在此说明。 -->
