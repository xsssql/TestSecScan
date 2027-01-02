# TestSecScan 工作区约定

本工作区是 **TestSecScan 分布式漏洞扫描系统**（控制器 + GUI + 扫描节点 + AI 渗透代理 四层架构，Go workspace：`go.work`）。

## ⚠ 注意事项（最高优先级，任何 AI 助手 / 开发者动手前必读）

> 适用对象：ZCode、WorkBuddy、Claude Code、Codex、Cursor 等所有 AI 编码助手，以及人工操作。本节规则**没有例外**。

### 1. 临时文件、调试脚本、实验构建 —— 只能放在 `_scratch/`

本仓库由 `sync.py` 整体同步到 **公开仓**（`xsssql/TestSecScan`）和 **私有仓**（`xsssql/TestSecScanAll`）。
**任何放在 `_scratch/` 之外的文件都会被同步到远程仓库**，历史上已经多次把一次性脚本、备份、调试产物推上去。

| 要做的事 | 必须放到 | 禁止放到 |
|---|---|---|
| 一次性补丁/修复/迁移脚本（`_patch*.py`、`fix_*.py`、`_scan_*.py` …） | `_scratch/scripts/<模块名>/` | 任何模块根目录（如 `TestSecController/`） |
| 调试/实验构建产物（exe、临时二进制、覆盖率、profile） | `_scratch/build/<模块名>/` | `build/`、`out/`、源码目录 |
| 临时笔记、分析结果、抓包、截图、探针输出 | `_scratch/notes/` | `docs/`、源码目录 |
| 改文件前的备份 | **不要留备份**（git 就是备份）；确需留则 `_scratch/backup/` | `xxx.go.bak`、`xxx.vue.bak-20261215` |

硬性要求：

1. **会话开始时**若需要落盘临时内容，先创建对应子目录再写；会话结束可留在原地（该目录永不入库）或自行清理。
2. **禁止**在模块目录生成 `_xxx.py` / `_dbg*.mjs` / `*.bak*` / `$null` / `test.js` 这类文件，**无论是否打算之后删除**——忘记删除就会被同步。
3. **禁止**把调试用的 `console.log` 探针脚本、`_tss_probe.txt`、截图 `1.png`、抓包结果等写进源码目录。
4. `.gitignore` 只是兜底（已忽略 `*.bak*`、`_dbg*`、`_patch*` 等），**不要依赖它**：规则覆盖不到的新形态一样会被推上去。
5. 发现模块目录里已有历史遗留的临时文件：**移入 `_scratch/legacy/<原相对路径>`**，不要原地修改或删除。

`_scratch/` 目录结构（已预建，直接用）：

```
_scratch/
├─ scripts/    临时脚本（按模块建子目录：controller/ gui/ launcher/ …）
├─ build/      调试构建产物
├─ notes/      临时笔记 / 分析 / 探针输出
├─ backup/     确需保留的改前备份
└─ legacy/     从各模块迁出的历史临时文件（保留原相对路径，便于回溯）
```

### 2. 编译产物与依赖 —— 一律不进仓库（插件除外）

- **编译出的二进制**（`*.exe / *.dll / *.so / *.dylib / *.pdb / *.o / *.a / *.pyd`，以及**无扩展名的可执行文件**如 `go build` 直接输出的 `cmd/xxx`）**公开仓、私有仓都不同步**。
- **唯一例外是 `plugins/` 目录内插件自带的产物**（`build/*.wasm` 等），它们是插件分发的一部分。
- `node_modules/`、`vendor/`（白名单部分除外）、`__pycache__/`、`*.log`、`*.db`、`*.key / *.pem / *.crt`、`.env*`、运行期配置（`CtlConfig/`、`GuiConfig/`、`AiConfig/`、`ScanConfig/`、`TssLauncher/WebView2/`）一律不入库。
- 本地 `go build` 请加 `-o _scratch/build/<模块名>/`，不要让产物落在 `cmd/` 或模块根目录。

### 3. 仓库边界 —— 私有代码绝不能进公开仓

- `TestSecController/`、`TestSecVulnService/`、`TestSecScanAll/`（私有镜像）属**私有内容**，只能进 `xsssql/TestSecScanAll`。
- 公开仓只镜像它们的派生物：`poc/`（← `TestSecController/poc`）、`plugins/`（← `CtlConfig/plugins`）、`plugin-templates/`（← `PluginTest`）。这三个目录**由 `sync.py` 自动生成，不要手工编辑**。
- `sync.py` 会在提交前硬拦截私有目录名，但**不要指望拦截**：新建目录前先想清楚它属于哪一边。

### 4. 同步操作 —— 只用 `sync.py`

- 提交/推送一律 `python sync.py`（或双击 `sync.bat`）走菜单：**1** 公开仓 / **2** 公开仓并发布 main / **3** 私有仓 / **4** 全部。
- 不要手敲 `git add -A && git push`：会绕过镜像刷新、`go.work` 精简、WebView2 清理、二进制拦截与白名单守卫。
- 不要在 `TestSecScanAll/` 镜像目录里直接改代码，它会被下一次同步覆盖。
- 提交前看一眼预览里的「疑似临时文件」「二进制」提醒，有则先处理再确认。

## 一、必须遵守：文档同步

**任何代码、协议、数据库、配置、GUI 变更，完成后必须同步到 `TestSecVulnService/md/` 下的 md 文件。**
文档体系物理位于 TestSecVulnService 工程内，但内容覆盖整个 TestSecScan 系统。

| 文件 | 定位 |
|---|---|
| `TestSecVulnService/md/CLAUDE.md` | **实现状态台账（主文档）**：工程目录 / 数据库表结构 / 已完成功能（3.x 带日期小节）/ 未完成任务与已知限制 / 注意事项 |
| `TestSecVulnService/md/ARCHITECTURE.md` | 整体架构：四层架构、TCP 协议帧与指令、各工程分层、数据流、端到端场景 |
| `TestSecVulnService/md/PROJECT.md` | 项目概述（AI 认知版）：模块职责、协议分层、设计原则、功能模块清单 |
| `TestSecVulnService/md/AI.md` | AI 渗透子系统（AiAgent）设计文档与阶段计划 |
| `TestSecVulnService/md/文档同步规则.md` | **同步约定本身（详细矩阵与规范，以此为准）** |
| `TestSecVulnService/vuln_source_service.md` | TestSecVulnService 使用文档（WASM 构建 / POC 商店 / 插件商店 / 反连平台） |

### 同步要点（详见 `文档同步规则.md`）

1. **追加式 + 带日期**：新内容以 `### 3.x 标题（YYYY-MM-DD 完成）` 追加到 `CLAUDE.md`「三、已完成功能」末尾（AI 子系统用 3.9.x 序号）；不重写历史小节。
2. **追加前先 `grep` 现有编号**——存在并发会话时极易撞号，撞号则改用未占用编号（已多次踩坑）。
3. **一律用定点 Edit 追加，不整文件重写**，避免覆盖并发会话内容。
4. **数据库以 `CtlConfig/sql/CreateTables-*.xml` 为准**：新增表/列必须同时在 `CLAUDE.md` 第二章登记。
5. **跨文件引用保持一致**：概述文件写一句话 + 指向详细章节号（如「详见 CLAUDE.md 3.71」）；章节号变化时全文搜索旧引用同步。
6. **协议结构体两侧/三端镜像**必须写进文档（控制器 ↔ AiAgent ↔ 扫描节点 ↔ GUI；如 `IsJSONBytesAntiDoS`、TOTP/哈希算法、`TaintNode.Symbol`）。
7. **3.x 小节需含**：实现要点、关键文件（含新文件 ~行数）、测试覆盖（`go test` / `npx vite build` 结果）、已知限制。
8. 文档路径写**实际目录名**（AiAgent 工程目录为 `TestSecScanAiAgent/`）。

### 关键约束（改代码前先读）

- **TCP 包裹层**：GUI→控制器、控制器→AiAgent 的指令必须走 `SendTcpDataJson(...)` 做 `{CommandA,Data}` 两层包裹；传结构体，勿自行 `json.Marshal` 成 `[]byte`（会被编成 base64 字符串）。
- **AiAgent wasm 资源**：由 `TestSecScanAiAgent/tools/build_audit_wasm.py` 生成到 `aiAgent/codeaudit/wasmassets/assets/`（`go:embed` 自动打包）；**升级 tree-sitter/语法后必须递增脚本顶部 `ASSET_VERSION`**，否则运行时不会重新释放。说明见 `TestSecScanAiAgent/tools/build_audit_wasm.md`。
- **AiAgent 保持纯 Go**（`CGO_ENABLED=0`、可交叉编译、无 CGo）。
- **数据库旧版本兼容（2026-10-29 起，控制器主库）**：必须能从 **1.4.2（主机扫描上线前）** 升级。
  新增**列**按三处同步：`CreateTables-{mysql,sqlite,pgsql}.xml`（新库）+ `SchemaHeal-*.xml`（老库）+
  `SchemaHeal.go` 的 `healColumns`（执行登记）；新增**表**登记进 `DBInit.go` 的 `initTablesEnsures`。
  护栏：`DBSQL/DbService/legacy_schema_compat_test.go`（1.4.2 基线夹具）与
  `legacy_schema_upgrade_test.go`（真实 SQLite 逆向还原升级）。跨方言注意：PG 未加引号标识符会
  折叠为小写，元数据查询必须 `lower()`；MySQL 建表必须显式 `ENGINE=InnoDB`。详见 `CLAUDE.md` 2.36 / 3.878。

### 四端语言包同步（必须；新增/修改任何文案时）

**任何新增或修改的界面/日志文案，必须同时补齐四端的语言包** —— 控制器 / 扫描节点 / AiAgent / GUI
**各自有独立的中英语言包**（它们可能部署在不同机器上，不共享文件）。**漏补的后果不是报错，而是
"英文模式下仍然显示中文"**（真实事故：任务列表漏洞徽章硬编码中文，见 `CLAUDE.md` 3.184）。

**补键位置（每个键都要"三处同改"：Go 默认值 + cn 包 + en 包）**：

| 端 | Go 默认值 | 中文包 | 英文包 | 键前缀示例 |
|---|---|---|---|---|
| 控制器 | `common/SetDefaultLang.go` | `CtlConfig/cn-ctl.json` | `CtlConfig/en-ctl.json` | `Ctl.Log.Xxx-01` |
| 扫描节点 | `confType/SetDefaultLang.go` | `ScanConfig/cn-scan.json` | `ScanConfig/en-scan.json` | `scan.Xxx-01` |
| AiAgent | `confType/SetDefaultLang.go` | `AiConfig/cn-ai.json` | `AiConfig/en-ai.json` | `ai.Xxx-01` |
| GUI | （无；文案只存在于语言文件） | `GuiConfig/language/cn.json` | `GuiConfig/language/en.json` | `TaskList.Vuln.Rank.Critical` |

**硬性要求**：

1. **不得在代码里内联展示用文案**：Go 侧走 `LangStr(key, "中文默认")` / `LogEntry{LangKey: ...}`；
   GUI 组件走 `t('Key')`，**`.ts` 工具**走 `components/js/utils/i18nText.ts` 的 `tt()`（该模块是
   `.ts` 里取文案的唯一入口，且**必须在函数内调用**，不能在模块顶层固化——否则切语言不重译）。
2. **中英占位符"序列"必须一致**（不是数量一致）：`%s %v` 译成 `%v %s` 会让日志内容串位。
3. **英文包里不得残留中文**（护栏会拦下）；英文徽章类短标签注意**宽度约束**（见 3.184）。
   3.1 **CLI 帮助正文是既有例外**：共享 `TestSecTcpSec/tcpsec/clihelp.go` 的 cn/en 静态常量
   不依赖四端语言包（CLI 必须在配置/语言包加载前可用）；其余 CLI 输出（倒计时、token 列表、
   错误提示）仍走各端语言包。详见 `TestSecVulnService/md/文档同步规则.md`「语言包」一节。
4. **改完必须跑一键检查**（在仓库根目录）：
   ```bat
   langpack-check.bat
   ```
   它把四端各自的护栏串成一条命令（键集 cn=en / en 无中文 / 占位符序列 / 代码键覆盖 / GUI 键集与接线）。
   也可单独跑：`cd TestSecController && go test ./common/`、`cd TestSecScanClient && go test ./confType/`、
   `cd TestSecScanAiAgent && go test ./confType/`、`cd TestSecScanGui && node --experimental-strip-types tests/i18nGuards.test.ts`。
5. **新增/删除文案键、或改任何一条译文/占位符，都会改变语言包的"内容指纹"**（2026-10-04 起由"键集指纹"改为
   "键+值内容指纹"）：控制器/扫描节点/AiAgent 的 `_packVersion` 由程序启动时自动合并回写更新（不用手工改）；
   **GUI 需重跑一次指纹并写入两个包**（见 `CLAUDE.md` 2.14）。
   详细规则与已知限制见 `TestSecVulnService/md/文档同步规则.md`「语言包」一节。

## 二、常用验证命令

```bash
# Go（workspace 或单模块）
go build ./... && go vet ./... && go test ./...
# 单模块离线（避免 go.work 干扰）
GOWORK=off go build ./... && GOWORK=off go test ./aiAgent/...

# GUI（Node ≥ 22.6，内置 node:test + TS strip）
cd TestSecScanGui && node --experimental-strip-types tests/<文件名>.test.ts
# GUI 全量：**必须带 ESM 解析钩子**，否则会得到 13 条假失败
# （ERR_MODULE_NOT_FOUND: .../tcpBus —— 这些用例 import 真实源码，而源码用无扩展名相对导入与 `@/` 别名，
#   生产侧由 vite/rollup 解析，Node 原生解析器不认。钩子见 tests/esmTsResolveHook.mjs 头部说明）
cd TestSecScanGui && node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs --test tests/*.test.ts
cd TestSecScanGui && npx vite build

# 四端语言包一致性（仓库根目录；新增/修改文案后必跑）
langpack-check.bat
```

## 三、输出语言约定（2026-09-21 立规）

**面向用户的一切输出一律用中文**，包括但不限于：对话回复、任务总结、进度说明、
方案与风险说明、提交信息、代码注释与文档正文。**不要输出英文段落**（专有名词、
代码标识符、命令、日志键名/键值、协议字段名保留原文即可）。

这条规则与「四端语言包」是两件事，不要混淆：

- **本约定管的是"人和 agent 看到的文字"** → 一律中文；
- **四端语言包管的是"产品界面/日志文案"** → 必须中英双语齐全（见第一节「四端语言包同步」），
  英文包**不得**因为本条约定而写成中文。

配套落点：本文件（`AGENTS.md`）为 agent 行为约定的第一入口；
`TestSecVulnService/md/文档同步规则.md` 的注意事项里有同一条的详细说明。
