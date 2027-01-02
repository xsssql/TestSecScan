# TestSecScan 控制器 POC 漏洞模板解析与使用规范

> 适用范围：控制器（TestSecController）侧 POC 漏洞模板的**解析、加载、校验、下发的口径**，
> 以及三种模板形态（YAML / Go 热加载 / WASM）各自的编写要求、内置函数、多数据包请求与取值链路、SDK 位置与用法。
>
> 相关工程：`TestSecController`（控制器）、`TestSecScanClient`（扫描节点，模板真正执行的地方）、
> `TestSecVulnService`（WASM 构建服务 + POC 商店）。
>
> 本文以**代码为准**写成（2026-09-28 校对），所有结论都标注了源文件与函数名，便于回溯。

---

## 目录

- [0. 关键源文件索引](#0-关键源文件索引)
- [1. 三种 POC 形态与统一数据结构](#1-三种-poc-形态与统一数据结构)
- [2. 控制器怎样解析 YAML 漏洞模板](#2-控制器怎样解析-yaml-漏洞模板)
- [3. 模板必须是中英文：多语言规范（硬性要求）](#3-模板必须是中英文多语言规范硬性要求)
- [4. YAML 模板字段完整参考](#4-yaml-模板字段完整参考)
- [5. 内置函数总表与用法](#5-内置函数总表与用法)
- [6. 一个模板里多个数据包怎么请求](#6-一个模板里多个数据包怎么请求)
- [7. 步骤间取值：后一个请求怎么用前一个请求的响应](#7-步骤间取值后一个请求怎么用前一个请求的响应)
- [8. 匹配规则详解](#8-匹配规则详解)
- [9. Go 模板热加载：解析 / 加载 / 执行](#9-go-模板热加载解析--加载--执行)
- [10. WASM 模板要求](#10-wasm-模板要求)
- [11. SDK 在哪里看、怎么用](#11-sdk-在哪里看怎么用)
- [12. 常见坑与护栏清单](#12-常见坑与护栏清单)
- [附录 A：18 种检测模式速查（YAML 写法映射）](#附录-a18-种检测模式速查yaml-写法映射)

---

## 0. 关键源文件索引

| 功能 | 文件 | 说明 |
|---|---|---|
| 控制器 YAML 读写引擎 | `TestSecController/config/yamlPocEngine.go` | `YamlPocRead` / `YamlPocReadFromString` / `YamlPocSave` |
| 控制器模板数据结构 | `TestSecController/config/VulnListType.go` | `VulnFormYaml` / `RequestConfig` / `MatchRule` / `VulnLangText` / `TestConfig` |
| 控制器启动加载 | `TestSecController/dispatch/InitStart.go` → `GetAllVulnYaml()` | 递归加载 `poc/yaml` + `poc/go` + `poc/wasm` |
| 控制器保存模板 | `TestSecController/DBSQL/DbService/VulnList.go` | `AddVuln`（yaml / go / wasm 三路落盘） |
| 控制器 POC 指纹 | `TestSecController/config/PocFingerprint.go` | 内容指纹（同步用） |
| 控制器 Go POC 元数据 | `TestSecController/config/GoPocMeta.go` | `// @meta:` 注释头解析 |
| 控制器 WASM 管理 | `TestSecController/config/WasmPoc.go` | 密钥、签名校验、目录读写、`WasmMeta` |
| AI 派单临时模板 | `TestSecController/dispatch/AiYamlPocRun.go`、`dispatch/AiPoc.go` | `vulnForm`/`formYaml` 解析与校验、下发节点 |
| **模板渲染引擎** | `TestSecScanClient/scanVuln/template.go` | `TemplateEngine` / `TemplateContext` / 渲染三步 |
| **内置函数注册表** | `TestSecScanClient/scanVuln/template_funcs.go` | **169 个** `builtinFuncs` 显式注册（+18 个系列） |
| **多步执行 / 取值** | `TestSecScanClient/scanVuln/scanner.go` | `Run` / `runOnePass` / `executeRequest` / `storeResponseInContext` |
| **匹配引擎** | `TestSecScanClient/scanVuln/matcher.go` | MatchType / Target / Condition / Logic |
| 执行条件 | `TestSecScanClient/scanVuln/execCondition.go` | `ExecuteCondition` 语法与 `condFuncs` |
| expr 表达式求值 | `TestSecScanClient/scanVuln/expr_eval.go` | `EvalExpr` |
| 耗时基线 | `TestSecScanClient/scanVuln/matcher.go` `matchTimeBaseline` | 时间盲注 |
| 反连（OOB） | `TestSecScanClient/scanVuln/oobTemplate.go` | `MatchType: oob` |
| 节点 YAML 读写（含解密） | `TestSecScanClient/confType/yamlPocEngine.go` | 与控制器逐字镜像 + AES-GCM 解密 |
| 节点模板落盘 | `TestSecScanClient/scanFun/VulnList.go` | AES-GCM 加密后写 `scan-poc/<lang>/yaml/` |
| **Go POC 解释执行** | `TestSecScanClient/scanVuln/gopoc/` | `engine.go`(yaegi) / `runner.go` / `scanapi.go` / `loader.go` |
| **WASM POC 运行时** | `TestSecScanClient/scanVuln/wasmScan/` | `loader.go` / `api.go` / `batch.go` / `builtin.go` |
| **WASM/插件 SDK** | `TestSecScanClient/scanVuln/wasmScan/sdk/` | `scan.go`、`scan_sdk.{h,hpp,rs}`、`app.go`、`app_sdk.*` |
| 控制器插件 SDK | `TestSecController/wasmPlugin/sdk/go/` | `ctl.go`、`ctl_sdk.*` |
| 内置模板目录 | `TestSecController/poc/yaml/` | 顶层=特权模版，`cve/`、`common/`、`imported/`=普通模版 |
| 模版生成器 | `TestSecController/poc/cn/gen_yaml_poc.py` | 18 种检测模式 → YAML（写法参考） |

---

## 1. 三种 POC 形态与统一数据结构

### 1.1 形态判定：`VulnFormYaml.PocType`

所有 POC（不管哪种形态）都以同一个结构体 `VulnFormYaml` 在**控制器 ↔ GUI ↔ 扫描节点**之间流转：

| `PocType` | 含义 | 数据存放位置（控制器侧） | 执行方式（节点侧） |
|---|---|---|---|
| `yaml`（默认） | YAML 模板 | `poc/yaml/**/<VulnIde>.yaml` | `scanVuln.Scanner`（原生 Go 引擎，**不走解释器**） |
| `go` | Go 热加载 POC | `poc/go/<VulnIde>.go` | `gopoc.RunGoPoc` → **yaegi 解释器** |
| `wasm` | WASM 模板 | `poc/wasm/<VulnIde>/{source,output.wasm,meta.yaml,sig.json}` | `wasmScan` → **wazero** 运行时（须签名通过） |
| `Plugin` | 插件商店（应用插件） | 见 `wasmPlugin` / `poc/plugin/<uuid>/` | 应用插件钩子（非漏洞 POC） |

分派点（扫描节点）：`TestSecScanClient/scanVuln/scanInit.go` `executeSinglePocScan()`：

```go
if onePoc.PocType == "go"   { return executeGoPocScan(...) }    // yaegi
if onePoc.PocType == "wasm" { return executeWasmScan(...) }     // wazero（仅 verified）
// 其余走 yaml 引擎
scanner, _ := NewScanner(ScannerOption{ VulnForm: &onePoc, Flow: &httpPack, ... })
packageNum, _, _ := scanner.Run()
```

另有一条**更高优先级**的分支：`VulnFormYaml.PrivilegeVuln == 1`（特权漏洞）时，
即使 `PocType: yaml` 也**不发请求**，直接走节点内置检测器（`scanner.Run()` 首行的
`runPrivilegeVulnScan()`）。这类模版（`poc/yaml/` 顶层的 `vuln-0000xx.yaml`）只承载
元数据 + 中英文文案，请求/匹配字段留空即可。

### 1.2 统一结构 `VulnFormYaml`（`config/VulnListType.go`）

顶层字段分四组：**标识与元数据**、**多语言文本**、**检测逻辑**（`RequestConfigs` + `MatchRules`）、
**运行为字段**（`yaml:"-"`，只在内存/协议里传，不落盘）。完整表见 [第 4 章](#4-yaml-模板字段完整参考)。

### 1.3 控制器加载链路

`dispatch/InitStart.go` `GetAllVulnYaml()`（启动时执行一次）：

```
conf.GConf.POC.AllVulnIde = map[VulnIde]PocMap{}
  │
  ├─ PocYamlDirs() = [{ "<运行目录>/poc/yaml", "poc" }]        ← 唯一 yaml 根目录
  │    T.ListAllFilesByModTime(dir, []string{".yaml"})          ← filepath.WalkDir，**递归**任意深度子目录
  │      for each file:
  │        conf.YamlPocRead(file, &onePoc)                      ← yaml.v3 Unmarshal
  │        onePoc.NormalizeMultiLang()                          ← 多语言规范化（见第 3 章）
  │        onePoc.SearchText = lower(common.SearchVulnText(onePoc))
  │        AllVulnIde[onePoc.VulnIde] = PocMap{VulnType:0, FilePath, VulnPoc}
  │
  ├─ poc/go/*.go → conf.ReadGoPocDir() → PocMap{VulnType:1, GoFilePath}
  │
  └─ poc/wasm/<VulnIde>/ → conf.ListWasmPocDirs() → conf.LoadWasmPoc()
       PocMap{VulnType:2, FilePath: wasm 根目录, VulnPoc: form(含 SignStatus/SignSource)}
```

要点：

1. **子目录只是组织方式**，不是权限分级。`cve/`、`common/`、`imported/` 都会被递归加载；
   同一 `VulnIde` 后加载者覆盖先加载者，顺序由文件修改时间决定（`ListAllFilesByModTime`）。
2. **同名 `VulnIde` 是唯一键**，请务必全局唯一（内置 CVE 模版的护栏会检查 `VulnIde` 与 `CVEId` 一致）。
3. 目录约定：`poc/yaml/*.yaml`（顶层）= 特权模版（`PrivilegeVuln=1`）；
   `poc/yaml/cve/` = 内置 CVE 探测模版；`common/`、`imported/` = 通用/导入模版。

---

## 2. 控制器怎样解析 YAML 漏洞模板

### 2.1 解析器：`gopkg.in/yaml.v3`，三处同一口径

| 入口 | 位置 | 数据来源 | 额外处理 |
|---|---|---|---|
| `YamlPocRead(path, out)` | 控制器 `config/yamlPocEngine.go` | 磁盘文件 | 无（明文） |
| `YamlPocReadFromString(text, out)` | 控制器 `config/yamlPocEngine.go` | 内存字符串 | 无（AI 下发前校验用） |
| `YamlPocRead(path, out, aesKey)` | 节点 `confType/yamlPocEngine.go` | 磁盘文件 | **先 `AesDecryptGCM` 解密再 Unmarshal** |

三者共用同一套 `yaml.Unmarshal` 口径 —— 这是**刻意设计**：如果控制器用 A 口径、节点用 B 口径，
就会出现"AI 写的模板在控制器能解析、到节点却失败"这类极难排查的问题（源码注释里明确写了这一点）。

读写都用包级读写锁保护，避免并发读写同一文件：

```go
var yamlLock sync.RWMutex
// 读：yamlLock.RLock()；写：yamlLock.Lock()
```

### 2.2 Struct 映射规则

- 字段名与 YAML 键**逐字对应**（`yaml:"RequestConfigs"` 等，大小写敏感）。
- `yaml:"-"` 的字段（`GoSource` / `WasmDirPath` / `SignStatus` / `SignSource` / `SourceFiles` 等）
  **只走 JSON 协议传输，不落盘**。
- `omitempty` 只用在平面文本字段与可选扩展字段上（`Name` / `Description` / `Solution` /
  `AffectedProducts` / `Payloads` / `PayloadVar` / `PayloadNoStop` / `AdditionalParams` /
  `BaselineIndex` / `DeltaMs` / `OobWaitMs`）。
- 顶层 `Id` 字段在磁盘上是 `Id: null`（`int` 零值），无实际语义。
- `AddTime` 是 `time.Time`，YAML 里写 RFC3339：`AddTime: 2026-09-20T00:00:00+08:00`。

### 2.3 写回时保留注释（`YamlPocSave`）

`YamlPocSave(path, data, defaultComments)` 的流程：

1. `yaml.Node.Encode(data)` 把结构体编码成节点树；
2. `applyCommentsRecursive` 按 `key.path` 形式（如 `RequestConfigs.Method`）写入默认注释
   （**只填空缺的 HeadComment**，不覆盖已有注释）；
3. 若文件已存在，读旧文件并用 `overrideComments` 把**旧注释覆盖到新节点树**上；
4. `yaml.NewEncoder` + `SetIndent(2)` 输出（**缩进固定 2 空格**）。

保存前必须调用 `StripResolvedTextForSave()`（见 3.3），把运行时回填的平面文本字段清空：

```go
// DBSQL/DbService/VulnList.go  AddVuln
outPath := common.GetDIr() + "poc/yaml/" + vulnData.VulnIde + ".yaml"
err = conf.YamlPocSave(outPath, vulnData.StripResolvedTextForSave(), nil)
```

### 2.4 节点侧的解析与落盘（加密）

节点收到的 POC 是**控制器下发的明文 JSON**，落盘时加密：

```
控制器 poc/yaml/x.yaml            ──(读明文, 下发 JSON)──▶  节点 scanFun.AddVuln
                                                              │
                                      isGoPocSource ?  ──┬─▶  scan-poc/<lang>/go/<VulnIde>.gopoc   (AES-GCM 密文)
                                                         └─▶  scan-poc/<lang>/yaml/<VulnIde>.yaml   (AES-GCM 密文)
```

- 扩展名区分：Go POC 密文用 `.gopoc`（**不能用 `.go`** —— 密文会被 Go 工具链当源码编译，
  报 `illegal character`，历史事故见 CLAUDE.md 3.37）；历史 `.go` 密文由
  `gopoc.MigrateLegacyStore` 自动改名。
- 节点重新加载时：`conf.YamlPocRead(path, &onePoc, []byte(key))` → AES-GCM 解密 → Unmarshal →
  `NormalizeMultiLang()` → 写 `YamlHashes[VulnIde] = PocFingerprintOf(onePoc)`（用于增量同步）。

### 2.5 校验发生的四道关口

| 关口 | 位置 | 校验内容 |
|---|---|---|
| ① 加载期 | `GetAllVulnYaml` | Unmarshal 成功、`VulnIde` 非空；失败仅记日志、跳过该文件 |
| ② 保存期 | `AddVuln`（GUI 保存模板） | 由 GUI 侧表单校验；控制器落盘 |
| ③ AI 下发前 | `dispatch/AiYamlPocRun.go` `aiYamlRunValidateForm` | 非空、步骤数 ≤ 50、payload 只允许一步且总数 ≤ 200、必须有 `MatchRules` |
| ④ 节点执行前 | `scanVuln/scanner.go` `Run()` / `scanFun/VerifyVuln.go` | `Run()` 对 `RequestConfigs` 为空且非特权漏洞的模板直接报 `POC [x] 没有配置请求步骤`；GUI 复验路径对 `PrivilegeVuln != 1` 且无请求步骤的模板判为"未命中/已修复" |
| ⑤ 内置模版护栏（测试） | `dispatch/builtinCveTemplates_test.go` 等 | 字段完备性、`PocNum == len(RequestConfigs)`、`Level` 合法、规则完备性等 |

AI 下发前的校验逻辑（可作为模板检查清单）：

```go
func aiYamlRunValidateForm(form *conf.VulnFormYaml) error {
    if len(form.RequestConfigs) == 0           { return errors.New("模板没有请求步骤…") }
    if len(form.RequestConfigs) > 50           { return fmt.Errorf("请求步骤过多…") }
    // payload：只允许一步声明，累计 ≤ 200
    if len(form.MatchRules) == 0               { return errors.New("模板没有匹配规则…") }
    return nil
}
```

---

## 3. 模板必须是中英文：多语言规范（硬性要求）

### 3.1 设计：单文件多语言，`Languages` 是唯一事实源

**2026-09-27 起**，一个 POC 的**全部语言文本放在同一个 YAML 文件里**（不再"一语言一文件"）：

```yaml
Languages:
  cn:
    Name: Apache Struts2 S2-045 Content-Type OGNL 注入远程代码执行 (CVE-2017-5638)
    Description: |-
      …中文描述…
    Solution: |-
      …中文修复建议…
    AffectedProducts: Apache Struts 2.3.5-2.3.31、2.5-2.5.10
  en:
    Name: Apache Struts2 S2-045 Content-Type OGNL Injection Remote Code Execution (CVE-2017-5638)
    Description: |-
      …English description…
    Solution: |-
      …English remediation…
    AffectedProducts: Apache Struts 2.3.5-2.3.31 and 2.5-2.5.10
DefaultLanguage: cn
```

- `Languages` 的键 = 语言码（`cn` / `en` / 其它）；值 = `VulnLangText{Name, Description, Solution, AffectedProducts}`。
- `DefaultLanguage` = 基准语言（**为空按 `cn` 处理**，常量 `PocLangFallback = "cn"`）。
- **语言无关字段**（`Level` / `CVEId` / `RequestConfigs` / `MatchRules` / `TestDepth` …）
  留在顶层，**不进** `Languages`。

### 3.2 取文本：一律走 `LangText(lang)` 的回退链

```go
func (f *VulnFormYaml) LangText(lang string) VulnLangText
// 回退链：指定语言 → DefaultLanguage → 任一非空语言（按语言码排序）→ 最后回退运行时平面字段
```

**语言缺失不是报错，而是静默降级** —— 这正是"英文模式下仍显示中文"这类问题的根因。
所以**新模板必须同时提供 `cn` 与 `en` 两个块**（与 `AGENTS.md` 四端语言包约定同源的硬要求）。

### 3.3 平面字段：运行时解析字段，保存时必须剥离

`VulnFormYaml` 顶层的 `Name` / `Description` / `Solution` / `AffectedProducts` 是
**运行时解析字段**（= `DefaultLanguage` 语言的文本），供搜索拼接、数据库列、日志等旧消费路径直接使用。

- **加载 / 接收协议数据后**：调用 `NormalizeMultiLang()` 一次性规范化：
  1. `DefaultLanguage` 为空 → `cn`；
  2. `Languages` 为空但有平面字段 → 旧版单语言模板兼容迁移（平面字段搬进 `Languages[DefaultLanguage]`）；
  3. 平面字段统一回填为 `DefaultLanguage` 语言的文本。
- **保存前**：`StripResolvedTextForSave()` 把 4 个平面字段清空 → 磁盘文件只有一份文本，避免
  "改了 `Languages` 忘了平面字段"的漂移。

> **口径一致性警报**：`NormalizeMultiLang` / `LangText` / `SortedLangCodes` / `PocFingerprintOf`
> 在控制器与扫描节点是**逐字镜像**的两份实现（跨端协议结构体规则）。改任何一处必须同步另一处，
> 否则指纹永远对不上、POC 同步会无限重复下发。

### 3.4 指纹与同步

```go
// config/PocFingerprint.go
func PocFingerprintOf(form VulnFormYaml) string   // 规范化字段串的 SHA-256，64 位小写 hex
```

指纹计入 `DefaultLanguage` + **全部语言块**（语言码排序后逐条计入）—— 任一语言的翻译变化
都会改变指纹，保证翻译更新能同步到扫描节点。因此**改译文 = 改指纹 = 会触发一次 POC 重下发**，这是预期行为。

`SearchText` 同样把全部语言块拼接进搜索文本（按语言码排序保证确定性），所以中文关键词与英文
关键词都能搜到同一个 POC。

### 3.5 硬性要求清单

1. **必须同时有 `cn` 与 `en` 语言块**，且 `DefaultLanguage` 指向其中之一（内置库统一 `cn`）。
2. **英文块里不得残留中文**（与四端语言包的护栏精神一致；`poc/yaml` 目录的模版由
   `builtinCveTemplates_test.go` 等护栏与人工评审共同保证）。
3. `Name` 必须在两个语言块里都非空（护栏断言 `form.Name != ""`，其值来自 `DefaultLanguage`）。
4. `CveId` / `CvssScore` / `AffectedProducts` / `Description` / `Solution` / `References`
   为**必填**（内置 CVE 模版护栏逐个断言非空）。
5. 本章约定只约束 **POC 模板文案**；它与「四端语言包（控制器/节点/AiAgent/GUI 的 cn.json/en.json）」
   是两套独立机制，不要混用、不要互相"翻译"。

---

## 4. YAML 模板字段完整参考

### 4.1 顶层字段（`VulnFormYaml`）

| 字段 | 类型 | 说明 |
|---|---|---|
| `Checked` | bool | 勾选状态（GUI 运行时） |
| `Id` | int | 数字编号（临时，磁盘上为 `null`） |
| `VulnIde` | string | **内部唯一 ID**（= 文件名，如 `vuln-cve-2017-5638`） |
| `Name` | string | 漏洞名称（**运行时解析字段**，load 后由 `Languages` 回填） |
| `CVEId` | string | CVE 编号或自定义编号（内置 CVE 模版必须与 `VulnIde` 同一个 CVE） |
| `PrivilegeVuln` | int | `1`=特权漏洞（走节点内置检测器，不写请求）；`0`=普通漏洞（走 YAML 引擎真实发请求） |
| `Enabled` | bool | 是否启用 |
| `Level` | string | `low` / `medium` / `high` / `critical` |
| `RequestConfigs` | []RequestConfig | **请求包序列**（有序探测步骤） |
| `MatchRules` | []MatchRule | **匹配规则链** |
| `TestDepth` | string | `single-domain`（域名扫描）/ `single-dir`（目录扫描）/ `pack`（完整包参数替换） |
| `Verification` | string | `unverified` / `verified` |
| `Confidence` | int | 置信度 1–100 |
| `Author` | string | 规则编写者 |
| `CweId` | string | CWE 编号 |
| `CvssScore` | string | CVSS 评分（字符串，如 `'9.8'`） |
| `Fingerprint` | string | 关联指纹（组件名，自由文本；展示/搜索用，**不参与过滤**） |
| `Lang` | []string | 适用语言（2026-10-22）：`php` / `asp` / `aspx` / `java` / `nodejs` / `python` / `ruby` / `go` / `perl` / `all`；空=未限制 |
| `Tech` | []string | 适用框架/组件/服务器（2026-10-22）：如 `wordpress` / `thinkphp` / `spring` / `nginx`；按词表 `app` / `server` 分类比较；空=未限制 |
| `Tags` | []string | 自由标签（如 `sqli` / `rce`）；只用于搜索/展示，不参与过滤 |
| `TagStatus` | string | 标注状态：`untagged`（未标注，默认所有站点都跑）/ `auto` / `ai` / `manual` / `reviewed` |
| `TagSource` | string | 标注来源（`fingerprint` / `url` / `ai` / `manual` 等，排障用） |
| `CvssVector` | string | CVSS 向量字符串 |
| `AffectedProducts` / `Description` / `Solution` | string | **运行时解析字段**（唯一事实源在 `Languages`） |
| `DefaultLanguage` | string | 基准语言（空→`cn`） |
| `Languages` | map[string]VulnLangText | **多语言文本块（唯一事实源）** |
| `PocType` | string | `yaml` / `go` / `wasm` / `Plugin` |
| `GoSource` | string | Go POC 源码（`yaml:"-"`，仅传输） |
| `WasmDirPath` / `WasmSourceDir` / `SignStatus` / `SignSource` / `WasmSourceLang` / `SourceFiles` | string/[]string | WASM 运行时字段（`yaml:"-"`） |
| `AddTime` | time.Time | 添加时间（RFC3339） |
| `References` | string | 参考链接 |
| `TestConfig` | TestConfig | 验证调试配置（测试界面用） |
| `PocNum` | int | **POC 数量（= 请求步骤数，护栏断言 `PocNum == len(RequestConfigs)`）** |
| `SearchText` | string | 搜索拼接文本（**不写入 YAML**） |
| `Hash` | string | 内容 hash 字段（当前模版一般为空串） |
| `Vip` | int | `1`=VIP 专属 POC；`0`=免费 |
| `VipLocked` | bool | VIP 本地锁定（`yaml:"-"`，运行时计算） |

#### 4.1.1 `TestDepth` 选择口径（2026-10-21 立规）

`TestDepth` 直接决定请求量，写错不会报错，只会让任务从"几分钟"变成"十几小时"：

| 值 | 执行口径 | 适用场景 |
|---|---|---|
| `single-domain`（**默认**） | 每个域名的流量包裁剪为 `scheme://host/`，**只打站点根** | 固定 CMS / 框架 / 服务端的绝对路径管理端点（`/actuator`、`/nacos/`、`/console/`、`/api/v1/...`）；不常见的服务/数据平台接口；绝大多数未授权/暴露面 POC |
| `single-dir`（目录扫描） | 每个选中 URL 展开为「域名根 + 每一段目录」，**每一层都重跑全部请求步骤** | 仅当产物可能落在**任意子目录**：`.git` / `.svn`、`.env` / 备份 / 配置文件、目录列表、Swagger/OpenAPI 文档、调试/堆栈页、Django Debug / Laravel Ignition / ASP.NET 错误页、应用内后台（`/admin/`、`/graphql`、`/monitoring`、`/jolokia`） |
| `pack`（完整包参数替换） | 按原始报文的 Method/URL/协议头/Body 原样执行 | 注入类 / 参数替换类 POC（`$payload`、SQLi、命令注入、文件读取等） |

**成本公式**：`single-dir` 的实际请求量 ≈ `请求步骤数 × DirScanLevels(URL)`；
`single-domain` ≈ `请求步骤数 × 1`（同域名包还可按目标 Hash 去重）。例如 `/a/b/c.jsp` 有 3 层，
一份 5 步的 POC 从 5 次请求变成 15 次；100 个 URL 就是 500 次 → 1500 次。

**判定口诀**：路径是**产品固定的绝对路径** ⇒ `single-domain`；路径是**相对当前目录找文件/目录** ⇒ `single-dir`。
拿不准时选 `single-domain`（用户可以按目标手动改回来）。

**护栏**：`TestSecController/dispatch/builtinUnauthTemplates_test.go` 的
`TestBuiltinUnauthTemplatesTestDepth` 规定 unauth 批次默认只能 `single-domain`；
`single-dir` 必须命中 `unauthSingleDirAllowed` 白名单（新增需写清"为什么依赖目录语义"）。

#### 4.1.2 POC 适用性标签口径（2026-10-22）

`Lang` / `Tech` 描述的是**该 POC 依赖的运行环境/组件**，不是“样本 URL 的扩展名”：

| 场景 | 写法 |
|---|---|
| 通用 SQLi/XSS/SSRF/上传/路径穿越，任何语言都适用 | `Lang: [all]`、`Tech: []` |
| 仅 PHP（不限定框架） | `Lang: [php]`、`Tech: []` |
| ThinkPHP 专用 | `Lang: [php]`、`Tech: [thinkphp]` |
| WordPress 插件专用 | `Lang: [php]`、`Tech: [wordpress,woocommerce]` |
| Spring/Struts2/Shiro 等 Java 框架 | `Lang: [java]`、`Tech: [spring]` 等 |
| Apache/nginx 等服务器漏洞，与语言无关 | `Lang: [all]`、`Tech: [apache]` / `[nginx]` |
| 未标注（迁移前/判断不了） | `Lang: []`、`Tech: []`、`TagStatus: untagged` |

判定规则：

1. **同维度 OR、跨维度 AND**：`Lang: [php, aspx]` 表示两种语言都行；`Lang: [php] + Tech: [thinkphp]` 表示既要 PHP 又要 ThinkPHP。
2. **Tech 按词表分类比较**：`app`（框架/CMS/OA/产品）与 `server`（nginx/Apache/IIS/Tomcat/WebLogic 等）分开；`nginx + WordPress` 站点不会因为 `Server: nginx` 把 WordPress POC 判成“框架不匹配”。
3. **父子关系**：`woocommerce → wordpress → php`、`spring-boot → spring → java`、`tongda → php`。站点识别出子技术时，自动补齐父技术。
4. **只跳过“确认是另一种语言/框架”**：站点未识别、证据不足、POC 未标注时一律照跑；不会用“没有 PHP 证据”直接排除（除非显式开启激进负证据策略）。
5. **`all` 只用于 `Lang`**；`Tech: [all]` 不允许，通用 POC 直接留空。
6. **空标签 ≠ 不适用**：`Lang`/`Tech` 都为空时按“所有站点都跑”处理，并在统计中单独计为 `untagged`。新增/编辑 POC 时若确实通用，请显式选择「全部语言」，便于与“忘记标注”区分。

示例：

```yaml
# 通用 SQL 注入
Lang: [all]
Tech: []
Tags: [sqli, generic]
TagStatus: reviewed

# ThinkPHP 专用
Lang: [php]
Tech: [thinkphp]
Tags: [rce, cve-2018-20062]
TagStatus: reviewed

# Apache 路径穿越（与语言无关）
Lang: [all]
Tech: [apache]
Tags: [path-traversal]
TagStatus: reviewed
```

**校验**：`TagStatus` 为空按 `untagged` 处理；`Lang`/`Tech` 词表见 `TestSecTcpSec/webfingerprint/vocab.json`；自动标注工具为 `TestSecController/tools/autotagpoc`（默认只生成报告，`-write` 才写回；写回按行插入 5 个顶层键，不重排模板）。

**运行口径**：节点 `ScanConfig.yaml` 的 `scan.WebFingerprintMode` 默认 `dry-run`（只记录“本应跳过”）；设为 `on` 后按域名画像真实跳过，跳过的 POC 不写入增量扫描历史；`scan.WebFingerprintActiveProbe` 控制是否对被动证据不足的域名补首页/favicon/robots 探测。

### 4.2 `RequestConfig`（单个请求包）

| 字段 | 类型 | 说明 |
|---|---|---|
| `Method` | string | `GET` / `POST` / `PUT` / `DELETE` / … |
| `Url` | string | 请求路径，**支持变量**：`{{BaseURL}}`、`$payload`、绝对 URL 亦可 |
| `Headers` | string | 附加请求头（多行文本，`\|` 块） |
| `PostData` | string | 请求体 |
| `AdditionalParams` | string | **本步骤的变量定义区**（先渲染，供 URL/Headers/Body 引用），格式 `$var=表达式` 一行一条 |
| `Remark` | string | 此请求包的用途备注（**内置模版护栏要求非空** —— 取证时要能看出这步在干什么） |
| `ExecuteCondition` | string | **本步骤执行前**的条件；不满足则终止整个 POC |
| `Payloads` | []string | **payload 枚举列表**（本步骤按每个 payload 各跑一趟） |
| `PayloadVar` | string | payload 绑定到的变量名（默认 `payload`，模板里写 `$payload`） |
| `PayloadNoStop` | bool | `true`=命中后仍跑完所有 payload（默认命中即停） |

> 以上字段（含 `Payloads` / `PayloadVar` / `PayloadNoStop`）均可在 GUI「请求包配置」页编辑；
> `Payloads` 按**一行一条**维护。若 URL/请求体里写了 `$payload` 却没有任何步骤声明 `Payloads`、
> 也没有在 `AdditionalParams` 定义该变量，GUI 会给出红色告警——此时引擎会把 `$payload` 原样发给目标。

### 4.3 `MatchRule`（匹配规则）

| 字段 | 类型 | 说明 |
|---|---|---|
| `MatchType` | string | `text` / `regex` / `hex` / `status` / `expr` / `time` / `oob`（默认 `text`） |
| `ResponseIndex` | int | 目标包索引：`-100`=所有包任一命中即可；`-1`=最后一个；`0..n`=指定第几个（越界→最后一个） |
| `Target` | string | 匹配部位：`body` / `header` / `status` / `cookie` / `all` / `title` / `raw_resp` / `req_url` |
| `Condition` | string | 判定条件（见 8.3） |
| `Content` | string | 对比值/表达式（**支持模板函数与变量**，匹配前先渲染） |
| `Logic` | string | 与**上一条规则**结果的组合方式：`and`（默认）/ `or`；第一条规则该字段无效 |
| `AdditionalParams` | string | 规则级变量定义（在匹配阶段渲染，可 `$v=jsonGet(...)`） |
| `BaselineIndex` | int | `MatchType=time` 时的基线步骤索引 |
| `DeltaMs` | int | `MatchType=time` 时允许的额外耗时（毫秒） |
| `OobWaitMs` | int | `MatchType=oob` 时等待回连的毫秒数（0=默认 5000） |
| `SpecialRules` | []SpecialRule | 专项漏洞规则（键值对，`SpecialRule = map[string]string`） |

> `AdditionalParams` / `BaselineIndex` / `DeltaMs` / `OobWaitMs` 均可在 GUI「匹配结果」页编辑；
> `SpecialRules` 在 `PrivilegeVuln=1` 的模板里由「专项规则」页签维护。

### 4.4 `TestConfig`（验证调试器用，可不落盘）

`RequestSource`（`original`/`custom`）、`ForceHttps`、`EngineNode`、`RequestData`、`ResponseData`。

### 4.5 最小可用模板骨架（可直接复制改写）

```yaml
Id: null
VulnIde: vuln-user-0001
CVEId: CVE-2024-0001
PrivilegeVuln: 0
Enabled: true
Level: high
RequestConfigs:
- Method: GET
  Url: /api/version
  Headers: |
    User-Agent: {{randUserAgent}}
  Remark: 读取版本接口，判断是否落在受影响区间
MatchRules:
- MatchType: expr
  ResponseIndex: 0
  Content: $hit == true
  AdditionalParams: |-
    $v=jsonGet(GetRespBody(0), version)
    $hit=versionInRange($v, 1.0.0, 2.4.1)
TestDepth: single-domain
Verification: unverified
Confidence: 80
Author: TestSecScan
CweId: CWE-200
CvssScore: '7.5'
CvssVector: ''
Fingerprint: ExampleProduct
AddTime: 2026-09-28T00:00:00+08:00
References: https://example.com/advisory
PocType: yaml
PocNum: 1
Hash: ''
Languages:
  cn:
    Name: 示例产品版本信息泄露
    Description: |-
      通过 /api/version 读取版本号并与受影响区间比对。
      【判定依据】版本落在 [1.0.0, 2.4.1) 区间内即判定。
    Solution: 升级到 2.4.1 或更高版本。
    AffectedProducts: 示例产品 1.0.0 - 2.4.0
  en:
    Name: Example Product Version Disclosure
    Description: |-
      Reads the version from /api/version and compares it against the affected range.
      [Judgment basis] Flagged when the version falls within [1.0.0, 2.4.1).
    Solution: Upgrade to 2.4.1 or later.
    AffectedProducts: Example Product 1.0.0 - 2.4.0
DefaultLanguage: cn
```

---

## 5. 内置函数总表与用法

### 5.1 两种等价调用语法

模板引擎（`scanVuln/template.go`）**同时支持**两套写法，可混用：

| 语法 | 形态 | 示例 |
|---|---|---|
| 冒号/逗号语法（旧，nuclei 风格） | `{{fn:arg1:arg2}}` | `{{regexExtract:$body:\d+\.\d+\.\d+\.\d+:0}}` |
| 裸函数调用（新，编程语言风格） | `fn(arg1, arg2)` | `regexExtract(GetRespBody(0), "ver=([\d.]+)")` |

裸调用支持**多层括号嵌套**：`$v=jsonGet(GetRespBody(0), data)`；
引号字符串字面量会被去壳（`"abc"` → `abc`）；`$var` 从上下文取值。

### 5.2 渲染三步与"哨兵转义"（理解渲染行为的关键）

`Render(tpl, ctx)` 固定按三步走：

```
第 1 步  裸函数调用 fn(...)  求值（跳过 {{...}} 块；结果里的 {{ }} 做哨兵转义）
第 2 步  替换 {{...}} 块**外部**的 $varName（替换进来的值同样做哨兵转义）
第 3 步  替换 {{fn}} / {{fn:args}}（此时只剩模板作者自己写的块）
```

**哨兵转义**（`protectBraces` / `restoreBraces`）用 `\x01\x02` 临时替换 `{{`/`}}`：
这样"从响应里提取到的、恰好含 `{{7*7}}` 的值"不会被第 3 步当成模板函数求值而报错。
**参数解析路径不转义**（参数要原样交给函数处理器）。

**payload 专用宽松模式**：`RenderPayload()` 对**未注册**的 `{{...}}` 按字面量保留
（SSTI 的 `{{7*7}}`、`${...}`、`#{...}` 都是合法载荷）；已注册函数的**参数错误仍报错**。

**裸调用参数以顶层逗号切分**，因此正则里**不要写逗号**（要么用 `{{fn:src:pat}}` 冒号语法，
要么把逗号写进字符类 `[,]`）。

### 5.3 函数分类总表（169 个显式注册 + 18 个系列名）

#### 随机 / 时间 / 唯一值

| 函数 | 说明 |
|---|---|
| `randNum` / `randNum1/2/3/4/5/6/8/10/16` | 随机数字串（`randNum` 默认 6 位，可 `{{randNum:8}}`） |
| `randAlpha` / `randAlpha4/6/8/16` | 随机小写字母串（默认 6 位） |
| `randAlphaNum` / `randAlphaNum4/6/8/16/32` | 随机字母数字串（默认 8 位） |
| `randInt:min:max` / `randInt(min, max)` | 区间随机整数 `[min, max)` |
| `randChoice:v1:v2:v3` | 从候选值里随机取一个 |
| `randUserAgent` | 随机常见浏览器 UA |
| `uuid` | UUID v4 |
| `timestamp` / `timestampMs` / `timestampNs` | Unix 秒 / 毫秒 / 纳秒 |
| `date:2006-01-02` | 当前时间按 Go layout 格式化 |

#### 编码 / 解码

| 函数 | 说明 |
|---|---|
| `base64` / `base64Decode` | 标准 Base64 编/解码（解码多档兜底：Std → URL → Raw → RawURL，**JWT 段也能解**） |
| `base64URL` / `base64URLDecode` | Base64 URL 安全变体 |
| `base32` / `base32Decode` | Base32 编/解码 |
| `hexEncode` / `hexDecode` | 十六进制编/解码（解码宽松：容忍空白、`0x`/`\x` 前缀、`:`/`-`/`,` 分隔） |
| `urlEncode` / `urlDecode` | URL 编/解码 |
| `urlPathEncode` | 路径段编码 |
| `doubleUrlEncode` | 双重 URL 编码（绕 WAF） |
| `htmlEncode` / `htmlDecode` / `htmlStrip` | HTML 实体编/解码、去标签 |
| `jsonEscape` | JSON 字符串转义 |
| `unicodeEncode` | Unicode 转义（`\uXXXX`） |
| `unquote` | 去掉字符串两端的引号并还原转义 |

#### 哈希 / 摘要

| 函数 | 说明 |
|---|---|
| `md5` / `sha1` / `sha256` / `sha384` / `sha512` | 十六进制摘要 |
| `sha3_256` / `sha3_512` | SHA-3 |
| `hmacMD5` / `hmacSHA1` / `hmacSHA256` / `hmacSHA512` | HMAC（`{{hmacSHA256:key:data}}`） |
| `crc32` / `crc32Hex` | CRC32 |

#### 字符串

| 函数 | 说明 |
|---|---|
| `toLower` / `toUpper` / `trim` / `trimLeft` / `trimRight` | 基础变换（trimLeft/Right 可带字符集） |
| `trimPrefix` / `trimSuffix` | 去前后缀 |
| `len` / `runeLen` | 字节长度 / 字符（rune）长度 |
| `repeat:s:n` | 重复 n 次 |
| `replace:s:old:new` | 全量替换 |
| `substr:s:start:end` | 子串（越界自动裁剪） |
| `indexOf` / `lastIndexOf` / `countOf` | 查找位置 / 出现次数 |
| `reverse` | 反转 |
| `padLeft` / `padRight` | 左右填充 |
| `lineCount` / `wordCount` | 行数 / 词数 |
| `splitIndex:s:sep:i` | 按分隔符切分后取第 i 段 |
| `contains:s:sub` | 是否包含（返回 `true`/`false`） |
| `startsWith` / `endsWith` | 前后缀判断（返回 `true`/`false`） |
| `hasSubstr` | 子串包含（bool 串） |

#### 正则

| 函数 | 说明 |
|---|---|
| `regexExtract:src:pattern:groupN` | 提取**首个**匹配（含捕获组时默认第 1 组；`groupN` 可指定，`0`=整个匹配） |
| `regexExtractAll:src:pattern:sep` | 提取**全部**匹配，用 `sep` 连接（默认逗号） |
| `regexReplace:src:pattern:replacement` | 正则替换 |
| `matchRegex:text:pattern` | 是否匹配（返回 `true`/`false`） |

#### 类型 / 格式校验判定（返回 `true`/`false`）

| 函数 | 说明 |
|---|---|
| `isIP` / `isIPv4` / `isIPv6` / `isPrivateIP` / `isLoopbackIP` / `ipVersion` | IP 判定 |
| `cidrContains:cidr:ip` | IP 是否落在 CIDR 内 |
| `extractIP` / `extractAllIPs` | 从文本抽取 IP |
| `isDomain` / `isURL` / `isEmail` / `isPort` | 格式判定 |
| `isJSON` / `isJson` | 是否合法 JSON（`isJson()` 无参时判定**被动流量请求体**） |
| `isBase64` / `isHex` / `isNumeric` | 编码/数字形态判定 |
| `isEmpty` / `isNotEmpty` | 空串判定 |
| `isLinuxUname` / `isWindowsVer` | 命令回显形态判定（`uname`/`ver` 输出特征） |
| `extractUnameOS` / `extractUnameKernel` / `extractUnameArch` | 从 `uname -a` 输出提取 OS/内核/架构 |

#### 数值 / 逻辑 / 版本

| 函数 | 说明 |
|---|---|
| `toInt` / `toFloat` | 类型转换 |
| `add` / `sub` / `mul` / `div` / `mod` / `abs` | 算术 |
| `minNum` / `maxNum` | 取最小/最大 |
| `gt` / `lt` / `gte` / `lte` / `eq` / `neq` | 比较（返回 `true`/`false`） |
| `versionCompare:a:b` | 版本比较（返回 `-1`/`0`/`1`） |
| `versionLt` / `versionLte` / `versionGt` / `versionGte` / `versionEq` | 版本比较（bool 串；**任一侧解析失败一律判 false**） |
| `versionInRange:ver:min:max` | `min ≤ ver < max`（左闭右开；`2.4 == 2.4.0`，段缺失按 0 补齐） |
| `ifEmpty:v:fallback` | 空则取 fallback |
| `coalesce:a:b:c` | 取第一个非空值 |
| `ternary:cond:a:b` | 三目 |

#### 路径 / URL

| 函数 | 说明 |
|---|---|
| `pathBase` / `pathExt` / `pathDir` / `pathJoin` | 路径处理 |
| `urlPath` / `urlHost` / `urlPort` / `urlScheme` / `urlQuery` | URL 拆解 |
| `extractDomain` / `extractURL` | 从文本抽取域名 / 第一个 URL |

#### 上下文变量快捷读取

| 函数 | 等价的变量 | 说明 |
|---|---|---|
| `BaseURL` | `$BaseURL` / `{{BaseURL}}` | 目标根地址（`scheme://host[:port]`） |
| `Host` | `$Host` | 目标主机（含端口） |
| `Scheme` | `$Scheme` | `http` / `https` |
| `resp:N:field` | — | 第 N 个响应：`{{resp:0:body}}`、`{{resp:0:status}}`、`{{resp:last:headers}}`、`{{resp:0:cookie}}`、`{{resp:0:raw}}`、`{{resp:0:header:Content-Type}}` |
| `req:N:field` | — | 第 N 个请求：`{{req:0:url}}`、`{{req:last:method}}` |

#### 被动流量 / 请求内容（无参判定当前流量包）

| 函数 | 说明 |
|---|---|
| `GetBody` / `GetMethod` / `GetUrl` / `GetHost` / `GetScheme` | 被动流量的请求信息 |
| `GetHeader:name` / `GetCookie:name` | 请求头 / Cookie 取值 |
| `GetJson:path` | 请求体 JSON 按点路径取值（支持 `a.b.c`、`items.0.name`） |
| `isXml` / `isForm` / `isUpload` / `hasParams` | 请求体形态判定 |
| `isPost` / `isGet` / `isPut` / `isDelete` | 请求方法判定 |
| `isPhp` / `isJsp` / `isAsp` / `isAspx` / `isHtml` | URL 后缀判定 |

#### 响应引用（按步骤索引）

| 函数 | 说明 |
|---|---|
| `GetRespStatus:idx` | 第 idx 步响应状态码（取不到返回 `"0"`） |
| `GetRespBody:idx` | 第 idx 步响应体 |
| `GetRespHeader:idx:name` | 第 idx 步响应头（`name` 为空则返回原始头文本） |
| `GetRespTime:idx` | ⚠️ **当前为占位实现，恒返回 `"0"`**；判定耗时请用 `MatchType: time` + `BaselineIndex`/`DeltaMs` |

> `GetResp*` 系列索引语义：**从 0 起，对应 `RequestConfigs` 的下标**；
> 取不到（该步未执行 / 请求失败 / 越界）时返回空串或 `"0"`，**不报错**。

#### JSON

| 函数 | 说明 |
|---|---|
| `jsonGet:json:key` | 从 JSON 对象取**顶层** key 的值（非字符串值会被 `json.Marshal` 成 JSON 文本；解析失败返回空串） |
| `jsonKeys:json` | 返回全部顶层键（逗号分隔） |

> 需要**深路径**取值用裸调用 + 多处链式，或直接用 `GetJson(path)`（被动流量）；
> 也可用 `regexExtract` + `jsonGet` 组合。

#### 反连 / OOB（无需回显的漏洞判定）

| 函数 | 说明 |
|---|---|
| `oobToken` / `oobDomain` / `oobURL` | 本次模板执行的 token / 反连域名 / 反连 URL（由引擎在 `Run()` 时注入，等价 `$oobToken` / `$oobDomain` / `$oobURL`） |
| `interactsh` | 兼容旧写法，等价 `oobDomain` |

---

## 6. 一个模板里多个数据包怎么请求

### 6.1 执行模型：`趟次（pass） → 步骤（step） → 匹配`

`Scanner.Run()`（`scanVuln/scanner.go`）的骨架：

```
Run()
 ├─ PrivilegeVuln == 1 ? → runPrivilegeVulnScan()   （内置检测器，不发 yaml 请求）
 ├─ 校验 RequestConfigs 非空
 ├─ buildPayloadPasses()      解析执行趟次：单趟 or 每个 payload 一趟
 ├─ initOobForRun()            为整次 Run() 生成一个 OOB token
 └─ for pass in passes:
       runOnePass(pass)         ← 每趟：重置状态 → 顺序执行全部请求步骤 → evalMatchRules
       命中即 found=true（除非 PayloadNoStop）
     found → onVulnFound()      ← 生成漏洞明细（含证据报文）
```

**关键语义**：

1. **顺序、串行、不可并发**：`RequestConfigs` 按下标 `0,1,2…` 依次发送。
2. **每趟从干净状态开始**（`runOnePass` 首行 `s.lastSnapshots = nil`，并新建 `TemplateContext`）：
   上一趟的响应、快照、变量、会话 Cookie **都不会**泄漏到下一趟。
3. **请求数 = 趟数 × 步骤数**。payload 枚举会让整条序列重跑，故有 payload 上限：
   - 节点默认 `MaxPayloads = 0`（不限）；GUI 手工验证可传 `MaxPayloads`；
   - AI 派单固定收紧为 **200**（`aiYamlRunMaxPayloadsAI`），且**只允许一个步骤**声明 `Payloads`；
   - 步骤数上限 **50**（`aiYamlRunMaxSteps`）。
4. **某步请求失败**：记一条 `TaskError`，把该步响应置为 `nil` 并**保持索引对齐**，继续跑后续步骤。
5. **每个请求默认重试** `MaxRetry` 次（指数退避，1s/2s/4s 上限 4s）。

### 6.2 上下文对象 `TemplateContext`

| 成员 | 作用 | 生命周期 |
|---|---|---|
| `vars map[string]string` | `AdditionalParams` 定义的变量、`$payload`、`$oob*`、`BaseURL/Host/Scheme` | 一趟 |
| `cookieJar map[string]string` | **会话 Cookie**（自动吸收 `Set-Cookie`） | **一趟**（刻意不跨趟，避免"凭旧会话命中"） |
| `flow` | 被动流量引用（`GetBody/GetJson/isJson` 等用） | 整个扫描 |
| `snapshots []RequestResponseSnapshot` | 已完成步骤的请求/响应快照（`GetResp*` 用） | 一趟，随步骤增长 |

### 6.3 单步请求的执行顺序（`executeRequest`）

```
0. ctx.setSnapshots(lastSnapshots)                    ← 让取值函数看到已完成的步骤
1. 解析本步 AdditionalParams（$var=表达式 一行一条）  ← 变量最先渲染
2. 渲染 Url      （Render，替换 {{fn}} 与 $var）
3. 渲染 Headers
4. 合并被动流量请求头（POC 里的头优先级最高）
5. 渲染 PostData
6. Cookie = mergeSessionCookie(趟次会话 Cookie, 显式 Cookie 头)   ← 显式值优先
7. 记录请求到上下文（_req_N_url / _req_N_method）
7.1 若反连域名出现在本次请求里 → 标记"已发出"（避免白等回连窗口）
8. 组装请求参数
8.1 全局扫描过滤规则门禁（命中则【不发送】，本 POC 按未命中结束）
9. 发送（含重试）
10. 记录 RequestResponseSnapshot（含 ElapsedMs，供 time 规则使用）
11. absorbSetCookie(ctx, resp)   ← 吸收 Set-Cookie 到趟次会话，供后续步骤携带
```

**会话自动携带**：`Set-Cookie` 会被 `absorbSetCookie` 收进 `ctx.cookieJar`，后续步骤
`mergeSessionCookie` 自动带上 —— **模板里不必手写 Cookie**（这是"先登录、再访问受保护接口"
两步模板能成立的关键；同名时模板里显式写的值优先）。

### 6.4 payload 枚举写法

```yaml
RequestConfigs:
- Method: GET
  Url: /search?q=$payload          # $payload 默认变量名
  Payloads:
  - <script>alert('tss2701q')</script>
  - '"><script>alert(''tss2701q'')</script>'
  Remark: 对 query 参数 q 枚举 XSS payload（每条一趟），检查标记串是否原样反射
MatchRules:
- MatchType: text
  ResponseIndex: -1
  Target: body
  Condition: contains
  Content: tss2701q
```

- 自定义变量名：`PayloadVar: pwn` → 模板里写 `$pwn`。
- `PayloadNoStop: true` → 命中后继续跑完所有 payload（默认命中即停，省请求）。
- payload 文本走 `RenderPayload`：`{{randStr}}` 这类**已注册**函数照常求值，
  `{{7*7}}` 这类**未注册**的按字面量保留。

---

## 7. 步骤间取值：后一个请求怎么用前一个请求的响应

这是 YAML 引擎最核心的能力。共 **5 条等价路径**，可以混用。

### 7.1 每完成一步，引擎自动写入这些上下文键

`storeResponseInContext(ctx, i, resp)`（`i` 从 0 起）：

| 键 | 内容 |
|---|---|
| `_resp_{i}_body` | 响应体文本 |
| `_resp_{i}_status` | 状态码字符串 |
| `_resp_{i}_headers` | 原始响应头文本 |
| `_resp_{i}_cookie` | Cookie 头值 |
| `_resp_{i}_raw` | 完整原始响应（StatusLine + Headers + Body） |
| `_resp_last_*` | 同上，始终指向**最新**一个响应 |

请求侧 `storeRequestInContext(ctx, i, method, url)`：

| 键 | 内容 |
|---|---|
| `_req_{i}_url` / `_req_{i}_method` | 第 i 步的 URL / 方法 |
| `_req_last_url` / `_req_last_method` | 最新一步 |

**索引必须与 `RequestConfigs` 对齐**：第 1 个请求（下标 0）→ `_resp_0_*`。

### 7.2 路径 A：模板函数 `{{resp:N:field}}` / `{{req:N:field}}`

```yaml
- Method: POST
  Url: /submit
  PostData: token={{resp:0:header:X-CSRF-Token}}&action=change
```

支持字段：`body` / `status` / `headers` / `cookie` / `raw` / `header:<头名>`；
`N` 可以是数字，也可以是 `last`。

### 7.3 路径 B：裸函数 `GetRespBody(0)` / `GetRespStatus(0)` / `GetRespHeader(0, X)`

```yaml
MatchRules:
- MatchType: expr
  ResponseIndex: 0
  Content: $hit == true
  AdditionalParams: |-
    $v=jsonGet(GetRespBody(0), token)
    $hit=isNotEmpty($v)
```

### 7.4 路径 C：`AdditionalParams` 定义变量 → 后续步骤用 `$var` 引用（**最常用的方式**）

`AdditionalParams` 的格式是**一行一个 `$变量名=表达式`**：

```yaml
RequestConfigs:
- Method: GET
  Url: /form.php
  Remark: 第一步：请求页面并用正则提取隐藏 token/CSRF
- Method: POST
  Url: /submit.php
  Headers: 'Content-Type: application/x-www-form-urlencoded'
  PostData: token=$token&action=change                    # ← 引用上一步提取的值
  AdditionalParams: $token=regexExtract(GetRespBody(0), name="token" value="(\w+)")
  Remark: 第二步：携带提取到的 token 提交表单
MatchRules:
- MatchType: text
  ResponseIndex: 1
  Target: body
  Condition: contains
  Content: success
```

**执行时序保证**：第 2 步的 `AdditionalParams` 在第 2 步的 `Url/Headers/PostData`
渲染**之前**执行（`executeRequest` 第 1 步），所以 `$token` 一定已经就绪。

常见取值组合：

```yaml
# 响应体里取 JSON 字段
AdditionalParams: |-
  $v=jsonGet(GetRespBody(0), data)
  $hit=contains($v, admin)

# JWT 载荷解码后找敏感字段
AdditionalParams: |-
  $jwt=regexExtract(GetRespBody(0), (eyJ[\w-]+\.eyJ[\w-]+\.))
  $payload=base64Decode(regexExtract($jwt, \.([\w-]+)\.))

# 从响应头取 Location
AdditionalParams: $loc={{resp:0:header:Location}}
```

### 7.5 路径 D：`ExecuteCondition` 守卫（取值失败就不发后续请求）

`ExecuteCondition` 在**每一步执行前**判断，不满足则**终止整个 POC**（按未命中收尾）。
语法：编程语言风格裸函数 + 布尔表达式，支持 `AND`/`OR`/`!`/括号：

```
isNotEmpty($val1)                               # 上一步提取成功才继续
isJson() == true AND GetJson(user) != null
isPost() == true OR GetRespStatus(0) == 302
matchRegex(GetBody(), "admin") == true AND (isJson() == true OR isForm() == true)
```

兼容旧写法：`{isJson}==true`、`{{isPost}}==true`、`{{GetRespStatus:0}}==302`。

**为什么必须加守卫**：正则没提取到时 `$val1` 是空串，第二步会退化成请求 `?x=` —— 既浪费请求，
又可能把无意义请求打成"命中"。多值提取组合利用（P15）模式标准写法：

```yaml
- Method: GET
  Url: /a
  AdditionalParams: $val1=regexExtract(GetRespBody(0), xxx=([\w-]+))
- Method: GET
  Url: /b?x=$val1
  ExecuteCondition: isNotEmpty($val1)           # ← 守卫
  AdditionalParams: $val2=regexExtract(GetRespBody(1), yyy=([\w-]+))
- Method: GET
  Url: /c?y=$val2
  ExecuteCondition: isNotEmpty($val2)
```

### 7.6 路径 E：会话 Cookie（隐式链路）

```yaml
RequestConfigs:
- Method: POST
  Url: /manager/html
  Headers: 'Content-Type: application/x-www-form-urlencoded'
  PostData: j_username=tomcat&j_password=tomcat
  Remark: 第一步：提交登录表单，服务端下发的会话 Cookie 由引擎在本趟次内自动携带
- Method: GET
  Url: /manager/html
  Remark: 第二步：携带上一步建立的会话访问受保护接口（模版无需显式写 Cookie）
```

引擎自动吸收 `Set-Cookie` 并在后续步骤携带；**模板里不写 Cookie**。

### 7.7 匹配阶段怎么用取值结果

匹配阶段（`evalMatchRules`）会**新建**一个 `TemplateContext`，并：

1. 注入 `BaseURL/Host/Scheme`、被动流量（`flow`）、请求快照（`snapshots`）、`$oob*`；
2. 把所有响应重新写入上下文（`storeResponseInContext`）→ 所以 `{{resp:N:body}}` 在 `Content` 里可用；
3. **逐条规则**先解析该规则的 `AdditionalParams`（定义变量），再 `Render(rule.Content)`。

因此 `Content` 里既能写 `$var`，也能写 `{{resp:0:status}}`、`GetRespBody(0)`。

---

## 8. 匹配规则详解

### 8.1 `MatchType`

| 值 | 判定方式 | 看响应内容？ |
|---|---|---|
| `text`（默认） | 文本比对（按 `Condition`） | ✅ |
| `regex` | 正则匹配（`Condition: not_match`/`not_contains` 取反） | ✅ |
| `hex` | 十六进制字节序列匹配（`Content` 如 `deadbeef`，容忍空格/换行/`-`/`:`） | ✅ |
| `status` | 状态码字符串比对 | ✅（用 `resp.StatusCode`） |
| `expr` | 对渲染后的 `Content` 做表达式求值（`EvalExpr`），**不取响应内容** | ❌（但可用 `GetResp*` 自行取值） |
| `time` | 耗时基线比对（时间盲注） | ❌（用快照里的实测耗时） |
| `oob` | 是否收到反连（无回显漏洞） | ❌（用反连平台命中记录） |

### 8.2 `Target`（可匹配部位）

| 值 | 内容 |
|---|---|
| `body`（默认） | 响应体 |
| `header` | 原始响应头文本 |
| `status` | 状态码字符串 |
| `cookie` | `Set-Cookie` 头值 |
| `all` | 响应头 + `\r\n` + 响应体 |
| `title` | HTML `<title>` 内容（正则提取） |
| `raw_resp` | StatusLine + Headers + Body |
| `req_url` | ⚠️ **常量已声明但 `extractTarget` 未实现该分支**，会落到 `default` → 实际取的是**响应体**。当前**不要使用** `req_url`（需要请求 URL 时请在 `Content`/`AdditionalParams` 里用 `{{req:N:url}}` 或 `GetUrl()`） |
| 其他/未知值 | 同 `default` → 响应体 |

> 匹配**响应头名**时注意大小写：`Target: header` + `Content: "(?i)x-owa-version"`（护栏明确要求）。
>
> **GUI 下拉框只提供上表这些取值**（2026-10-16 起；此前 GUI 列过 `res_all` / `res_line` / `req_body` /
> `req_header` / `req_line` 五个引擎不认识的取值，一律被当成响应体处理，已移除）。两侧一致性由
> `TestSecScanGui/tests/vulnMatchOptions.test.ts` 直接比对 `matcher.go` 的 `matchTarget` 常量表守住。

### 8.3 `Condition`

| 适用 MatchType | 值 | 语义 |
|---|---|---|
| text | `contains`（默认） | 包含 |
| text | `not_contains` | 不包含 |
| text | `equals` / `not_equals` | 全等 / 不等 |
| text | `starts_with` / `ends_with` | 前缀 / 后缀 |
| text | `contains_all` | `Content` 按 `\n` 分割，**全部**子串都要出现 |
| text | `contains_any` | `Content` 按 `\n` 分割，**任一**子串出现即可 |
| text | `length_gt` / `length_lt` / `length_gte` / `length_lte` | 长度比较（`Content` 为整数） |
| regex | `not_match` / `not_contains` | 取反 |
| hex | `not_contains` | 取反 |
| time | `gt_baseline`（默认） | `目标耗时 ≥ 基线耗时 + 阈值`（阈值见 8.7） |
| time | `lt_baseline` | 反向（耗时反而更短）：`目标耗时 + 阈值 ≤ 基线耗时` |
| time | `gt_ms` | 绝对阈值：`目标耗时 ≥ 阈值`（不看基线；单步 POC、或没有"正常请求"可当基线时用） |
| time | `lt_ms` | 绝对阈值：`目标耗时 ≤ 阈值` |
| oob | `gt_baseline`（默认） | 收到回连即命中（Condition 不参与判定） |

### 8.4 `ResponseIndex`

| 值 | 语义 |
|---|---|
| `-100`（`respIndexAll`） | 匹配**所有**数据包，任一命中即命中 |
| `-1`（`respIndexLast`） | 只匹配最后一个数据包 |
| `0..n` | 只匹配指定下标的包 |
| 越界或缺失 | 退化为**最后一个**包（time 规则下视为"数据缺失"，直接判否） |

### 8.5 `Logic`：规则链

```
finalResult = result(rule[0])
for i := 1..n:
    Logic == "or"  → finalResult = finalResult || result(rule[i])
    其他（含 "and"）→ finalResult = finalResult && result(rule[i])
```

- 第一条规则的 `Logic` **无效**（规则链起点）。
- nuclei 导入时 `matchers-condition` 映射为这里的 `and`/`or`。

### 8.6 `MatchType: expr` —— 表达式语法（`expr_eval.go`）

支持：布尔字面量、数值/字符串比较、`&&`、`||`、`!`、括号分组。
**不支持**任意函数调用（函数要在 `Content` 渲染阶段就求值掉）。

```yaml
Content: $hit == true
Content: "{{isIP:$extracted}} == true && {{len:$body}} > 100"
Content: "{{resp:0:status}} == 200 || {{resp:0:status}} == 302"
Content: "{{versionInRange:$v:1.0.0:2.4.1}} == true"
```

真值判定：`true`/`1`/`yes` 为真；`false`/`0`/`no`/空串为假；其他非空串为真。
`expr` 的 `Content` **必须含比较运算或函数调用**（护栏会检查 `=<>!`）。

### 8.7 `MatchType: time` —— 耗时基线（时间盲注）

```yaml
RequestConfigs:
- Method: GET
  Url: /api/item?id=1
  Remark: 基线步骤（不注入）
- Method: GET
  Url: /api/item?id=1
  Payloads: ["1' AND SLEEP(5)-- -"]
  Remark: 注入步骤
MatchRules:
- MatchType: time
  ResponseIndex: 1        # 目标步骤
  BaselineIndex: 0        # 基线步骤
  DeltaMs: 3000           # 允许额外耗时
  Condition: gt_baseline  # 默认
```

**阈值写在哪儿（2026-10-16 起）**：阈值（毫秒）**优先取 `Content`（即 GUI 的"对比值"）**，
`Content` 为空或非数字时回退 `DeltaMs`（存量模版把阈值写在 `DeltaMs` 里，两种写法都支持）：

```yaml
- MatchType: time
  ResponseIndex: 1
  BaselineIndex: 0
  Content: "3000"         # 等价于 DeltaMs: 3000（GUI 里"对比值"填 3000）
  Condition: gt_baseline
```

`Content` 会先经模版渲染，所以阈值也可以用变量/函数（如 `$delay`）。绝对阈值同理：

```yaml
- MatchType: time
  ResponseIndex: 0
  Condition: gt_ms        # 单步 POC：这一步耗时 ≥ 5000ms 即命中（不看基线）
  Content: "5000"
```

**为什么用基线不用绝对阈值**：绝对阈值（如"耗时 > 3000ms"）慢网络必误报、快网络易漏报。
用**同一次扫描里"未注入请求"的实测耗时**作基线，自动适应目标性能/网络路径/节点负载。
绝对阈值（`gt_ms`/`lt_ms`）留给"目标本身就有稳定慢接口"或单步 POC 的场景。
快照缺失（该步未执行/失败）时**不判命中**（宁可不报，也不用不可靠数据下结论）。

### 8.8 `MatchType: oob` —— 反连（无回显漏洞）

```yaml
RequestConfigs:
- Method: GET
  Url: /api?url=http://$oobDomain/
  Remark: 注入反连域名
MatchRules:
- MatchType: oob
  OobWaitMs: 8000
- MatchType: time          # 内网拿不到回连时由延时判定兜底
  Logic: or
  ResponseIndex: 0
  BaselineIndex: 0
  DeltaMs: 3000
```

引擎三种判定形态（按顺序）：

1. **平台可达**：按 token 查全局反连命中记录（控制器 WS 实时推送，通常 3–5 秒到达）；
2. **平台不可达/内网/离线**：走 `v{token}.{root}` 的 A 记录 oracle 校验（应答 `10.10.10.2`
   表示服务端 2 分钟内见过该 token）；
3. 两者都不成立 → 判否，由模板里 `MatchType: time` 的延时规则兜底。

token 约定：**整次 `Run()` 共用一个 token**（不是每 payload 一个，因为 DNS 回连有 3–5 秒延迟）；
10 位 DNS 友好随机串且不以 `v` 开头；注入为 `$oobToken` / `$oobDomain` / `$oobURL`，
**请求渲染阶段与匹配阶段都会注入**（所以能把"回连命中"关联回这一次模板执行）。

平台未配置时 `$oobDomain` 渲染为空串 → 模板应用 `ExecuteCondition` 跳过该步骤。

### 8.9 `SpecialRules`（专项漏洞）

键值对形式，`{{key}}:{{value}}` 以英文逗号分隔组成一行，多行多条：

```yaml
SpecialRules:
- "{{match}}:{{keyword}},{{location}}:{{body}},{{keyword}}:{{pass\\r\\nemail}}"
```

值的转义约定：`\r`=回车、`\n`=换行、`0x` 开头=十六进制字节（用于包含英文逗号等特殊字符的数据）。
用于全局敏感信息检测（`vuln-000007`）等需要自定义字段的专项漏洞。

### 8.10 判据强度：**禁止"只凭状态码""空关键字"与"路径回显关键字"**（2026-10-15 立规 / 2026-10-21 扩充，有构建期护栏）

写模版时最容易犯、也最容易被误报淹没的三个错（用户实机报障：一个任务 40 条漏洞里多份是这么来的）：

| 禁止写法 | 为什么 | 正确写法 |
|---|---|---|
| 整个 `MatchRules` 只有一条 `status == 200`，或把 2xx 的 status 规则用 `Logic: or` 串进链里 | 任何返回 200 的页面都算命中。探测路径写 `/`、`/#/xxx`（前端 hash 路由，实际请求打到首页）时 100% 误报 | **状态码 AND 响应特征**：`status==200` + `Target: header`/`body` 的关键字（取该产品**真正会返回**的字面量：JSON 字段名、静态资源路径、固定标题、响应头） |
| `Content: ''`（文本/正则规则空串）、`contains($v, )`（关键字为空串） | "任何字符串都包含空串" ⇒ **恒为真** | 字段存在即判定用 `isNotEmpty($v)`；"非登录页"这类否定语义用 `Condition: not_contains` |
| 文本判据把**探测路径本身**当关键字（`domain` / `clusters` / `silences` / `applications` / `metrics.k8s.io` …），或只有一个通用词 | 目标对任意路径都返回 200、并把**请求 URL 回显**到响应体时，关键字必然出现 ⇒ 100% 误报（2026-10-21 用户报障：`poc/yaml/unauth/` 批次 97 份模版中招） | 关键字必须来自**响应体独有**的产品特征（JSON 字段名、固定标题、版本串、响应头），且**至少两个特征同时命中**（`contains_all`）；JSON 字段尽量带引号（`"clusters"`），URL 回显里不会出现引号 |

**判据来源要有出处**（三档，优先用前者）：①上游 nuclei 模板的 `matchers`（逐条还原它的 `condition: and`；导入时把所有 matcher 压成一条全 `or` 链是最典型的退化）；②厂商源码里写死的字符串；③公开复现文章的抓包。
**查不到就写"结构级护栏"并在 `Description` 里注明【已知欠债】**（如"正文不是登录页""是 JSON 而非整页 HTML"），不要凭想象编关键字，也不要用"用户名/密码"这类任何页面都有的通用词。

**差分状态码是允许的**（仅此一类）：两处响应必须"一个是一个不是"的判据，如 `status@1 == 400` **AND** `status@0 != 400`（Spring4Shell）、`status@1 == 200` **AND** `status@0 != 200`（GPON）——它要求的不是"某个状态码出现"，而是响应之间的差异。

护栏（构建期拦截，改完模版跑 `cd TestSecScanClient && GOWORK=off go test ./scanVuln/ -run 'TestBuiltinTemplateNo|TestUnauthTemplates' -count=1`）：
- `TestBuiltinTemplateNoStatusOnlyDetection` / `TestBuiltinTemplateNoEmptyMatchKeyword`（`TestSecScanClient/scanVuln/builtinTemplateMatchStrength_test.go`）——上表前两类写法直接失败；
- `TestUnauthTemplatesDoNotHitOnRequestURLEcho`（`TestSecScanClient/scanVuln/builtinUnauthEcho_test.go`）——把 unauth 模版的全部探测路径拼成"回显页"，用真实 `matchText`/`matchRegex` 跑一遍，任何正向判据命中即失败；
- `TestUnauthTemplatesPositiveSamples`（同文件）——15 组真实产品响应必须仍命中，防止"为了压误报把判据改死"；
- `TestBuiltinUnauthTemplatesMatchStrength`（`TestSecController/dispatch/builtinUnauthTemplates_test.go`）——文本判据至少 2 个关键字，且任一关键字不得是探测路径的子串；
- 带 `SpecialRules` 的特权模版（`vuln-000007`、`vuln-svc-*`、`vuln-000016/000017`）不在此列：判据在专用检测器里，YAML 里的空 `Content` 是约定。

> 实践参考：见 `TestSecVulnService/md/CLAUDE.md` 3.663——63 份"只要 200 就报"模版的改写全过程（新判据 + 出处 + 已知欠债），可作为取证范例；3.712——unauth 批次 97 份"路径回显关键字"模版的批量加固与两道回归护栏。

---

## 9. Go 模板热加载：解析 / 加载 / 执行

### 9.1 形态

- 文件：`poc/go/<VulnIde>.go`（控制器侧明文；节点侧为 AES 密文 `.gopoc`）。
- 入口：标准 Go 代码，`package main` + `func main()`（yaegi 会自动执行 `main`）。
- 元数据：文件顶部 `// @meta:Key=Value` 注释头（**不是** YAML）。
- 语言：**纯 Go**，全部能力通过 `import "scan"` 访问（宿主注入的符号包），
  也可 `import` Go 标准库（yaegi 已注册 `stdlib.Symbols`）。

### 9.2 `@meta` 注释头解析

正则（控制器 `config/GoPocMeta.go` 与节点 `scanVuln/gopoc/loader.go` **同一套**）：

```go
var metaLinePattern = regexp.MustCompile(
  `(?m)^\s*//\s*@meta:([A-Za-z]\w*)(?:\.([A-Za-z0-9_-]{1,16}))?(\+)?\s*=\s*(.*?)\s*$`)
```

支持的写法：

| 写法 | 含义 |
|---|---|
| `// @meta:Name=SQL 注入检测` | 普通键值 |
| `// @meta:Description+=第二行` | **多行续写**（以 `\n` 追加到已有值） |
| `// @meta:Name.en=SQL Injection Detection` | **多语言后缀**（仅语言相关键识别：`Name`/`Description`/`Solution`/`AffectedProducts`） |
| `// @meta:DefaultLanguage=cn` | 基准语言 |

识别的键（→ `VulnFormYaml`）：`Name`(或 `VulnName`)、`CVEId`、`CweId`、`CvssScore`、`CvssVector`、
`Level`、`Description`、`Solution`、`Author`、`References`、`Fingerprint`、`AffectedProducts`、
`Verification`、`TestDepth`（默认 `pack`）、`Confidence`（默认 80）、`Enabled`、`DefaultLanguage`。

**多语言聚合规则**：无后缀键 → 进 `meta`，随后作为 `DefaultLanguage` 语言的文本放进
`Languages[DefaultLanguage]`；带语言后缀键 → 进 `langs[语言码]`，各自成块；最后
`NormalizeMultiLang()` 回填平面字段（口径与 YAML POC 完全一致）。

示例：

```go
//go:build ignore

// @meta:Name=SQL 注入检测
// @meta:Name.en=SQL Injection Detection
// @meta:Level=high
// @meta:CVEId=CVE-2024-0001
// @meta:Description=检测 SQL 报错特征
// @meta:Description+=支持 GET/POST 注入点
// @meta:Solution=使用参数化查询
// @meta:Confidence=85
// @meta:TestDepth=pack
// @meta:DefaultLanguage=cn

package main

import (
	"scan"
	"strings"
)

func main() {
	scan.Log("开始检测: " + scan.Flow.URL)
	if strings.Contains(scan.Flow.Body, "admin") {
		scan.Report(scan.VulnFinding{
			Name:     "SQL 注入检测",
			Detail:   "命中特征 admin",
			Evidence: scan.Flow.Body,
			Level:    "high",
			URL:      scan.Flow.URL,
		})
	}
}
```

> `//go:build ignore` 的作用：让源码树里的模板文件被 `go build ./...` 跳过（yaegi 仍可解释执行）。
> 由 `BuildGoPocSource` 生成的骨架会自动带上。

### 9.3 加载链路

**控制器侧**（`config/GoPocMeta.go`）：

```
ReadGoPocDir(dir)
  filepath.Glob(dir/*.go)
  → 读源码 → goPackagePattern 必须匹配（有 package 声明）
  → MetaToGoVulnForm(source, VulnIde)   ← VulnIde = 文件名去扩展名
  → GetAllVulnYaml(): form.WasmSourceLang = "go"; NormalizeMultiLang(); SearchText 拼接
```

**节点侧**（`scanVuln/gopoc/loader.go`）：

```
MigrateLegacyStore(dir)              ← 历史 .go 密文改名 .gopoc（best-effort）
LoadGoPocDir(dir, aesKey)
  glob *.gopoc（并兼容历史 *.go）
  → ReadGoPocSource(path, aesKey)    ← 先尝试 AES-GCM 解密，失败回退明文
  → ExtractPackage(source) 非空才受理
  → MetaToVulnForm(source, vulnIde)  ← 按 VulnIde 去重（新扩展名优先）
```

**节点收到新 Go POC**（`scanFun/VulnList.go` `AddVuln`）：
以 `package` 声明或 `@meta:` 判定是否为 Go POC → 写 `scan-poc/<lang>/go/<VulnIde>.gopoc`（AES-GCM）→
内存注册 + 从 `YamlHashes` 移除（**Go POC 不参与 yaml 指纹同步**）。

### 9.4 执行：yaegi 进程内解释（无外部 Go 工具链）

```go
// scanVuln/gopoc/engine.go
i := interp.New(interp.Options{})
i.Use(stdlib.Symbols)                                  // fmt/strings/regexp/net/http/encoding/json…
i.Use(map[string]map[string]reflect.Value{"scan/scan": scanSymbols(env)})
i.ImportUsed()
```

```go
// scanVuln/gopoc/runner.go
RunGoPoc(source, flow, opts):
  env = newPocEnv(flow, opts)          // 共享 http.Client + cookiejar（两步"登录后再请求"）
  interp = newInterpreter(scanSymbols(env))
  go interp.Eval(source)               // 超时保护（默认 30s，超时后 goroutine 留后台结束）
  return env.findings, env.logs, env.httpCount, err
```

**安全/稳定性**：默认超时 30s（`opts.Timeout`，扫描任务传 `Timeout` 秒）；响应体读取上限 1MB；
`IgnoreCertErrs` / `AllowRedirects` 跟随任务；代理走 `opts.Proxy`；
POC 只允许调用白名单符号（`scan` 包），不能直接做危险操作。

### 9.5 `scan` 命名空间 API（`gopoc/scanapi.go`）

| 分类 | 符号 |
|---|---|
| 数据 | `scan.Flow`（`URL/Method/Host/Scheme/Path/Query/Body/RawHeaders/Headers`）、`scan.Config`（`timeout/proxy/seed/taskIde`） |
| 类型 | `scan.VulnFinding`、`scan.HTTPResponse` |
| 核心 | `scan.Log(msg)`、`scan.Report(VulnFinding)`、`scan.HTTP(method, url, headers, body)` |
| 便捷 HTTP | `scan.HTTPGet(url)`、`scan.HTTPPost(url, body)`、`scan.HTTPJSONPost(url, jsonBody)`、`scan.HTTPHeader`（= `HTTP`） |
| 字符串 | `ToLower` `ToUpper` `Trim` `TrimCut` `Replace` `Split` `Join` `Contains` `HasPrefix` `HasSuffix` `Index` `Substr` `Len` `Repeat` |
| 编解码/哈希 | `Base64Encode` `Base64Decode` `URLEncode` `URLDecode` `HexEncode` `HexDecode` `MD5` `SHA1` `SHA256` |
| 正则 | `RegexMatch` `RegexExtract` `RegexExtractAll` |
| JSON | `JSONGet` `JSONValid` `JSONDump` |
| 随机/时间 | `RandInt` `RandString` `RandAlpha` `RandNum` `UUID` `Timestamp` `TimestampMs` `Sleep` |
| URL 解析 | `URLHost` `URLPath` `URLQuery` `URLScheme` |

HTTP 走共享 `http.Client` + `cookiejar` → **Cookie 会话自动维持**，多步"登录→访问"天然成立。

### 9.6 YAML 引擎 vs Go 热加载（选型建议）

| 维度 | YAML 模板 | Go 热加载 |
|---|---|---|
| 加载/执行 | 原生 Go 引擎（只 Unmarshal 一次） | 每次执行过 **yaegi**（编译 + 反射），**慢一个量级** |
| 表达能力 | 声明式：请求序列 + 函数/正则/表达式/耗时/反连 | 图灵完备，可写任意逻辑 |
| 维护成本 | 低（结构化、可护栏校验） | 高 |
| 建议 | **能用 YAML 实现的全部用 YAML** | 只在 YAML 表达不了的复杂算法场景使用 |

（内置 200 个通用漏洞已从 Go POC 迁移为 YAML，见 `poc/cn/gen_yaml_poc.py` 文件头说明。）

---

## 10. WASM 模板要求

### 10.1 目录结构

```
poc/wasm/<VulnIde>/
├── source/         # 编译前源码（多文件，含 SDK 文件）
├── output.wasm     # 编译产物（WASI 模块，导出 _start）
├── meta.yaml       # 漏洞元数据（多语言，替代 @meta 注释）
├── sig.json        # 签名信息 {userPubkey, userSignature, serverPubkey, serverSignature, wasmHash, signStatus, updateTime}
└── build_history.json   # 构建/签名历史（最多 100 条）
```

`meta.yaml` 结构 = `WasmMeta`（`config/WasmPoc.go`）：与 YAML POC 同一套多语言约定
（`Languages` + `DefaultLanguage` 为唯一事实源，平面字段为运行时解析字段），
额外有 `CVEId`/`CweId`/`CvssScore`/`SourceLanguage` 等字段，通过 `MetaToVulnForm()` 转成
`VulnFormYaml{PocType:"wasm"}`。

### 10.2 签名要求（**硬门槛：无签名不执行**）

| 状态常量 | 值 | 含义 |
|---|---|---|
| `WasmSignVerified` | `verified` | 签名验证通过（可被扫描节点加载执行） |
| `WasmSignFailed` | `verify_failed` | 验证不通过（视为被篡改，禁止加载） |
| `WasmSignUnsigned` | `unsigned` | 无签名（来源不可验证，禁止加载） |
| `WasmSignNoNeed` | `no_signature` | 免签名（非 wasm 类型 POC，前端展示用） |
| `WasmSignOfficial` | `official` | 签名来源：POC 市场公钥 `TestSecScanPoc.pub` 验证通过 |
| `WasmSignPrivate` | `private` | 签名来源：控制器本地公钥 `controller_ed25519.pub` 验证通过 |

验证逻辑（`VerifyWasmSignature`）：**官方优先于私有**。

```
marketPub 验证 sig.ServerSignature 通过 → (verified, official)
localPub  验证 sig.UserSignature   通过 → (verified, private)
两个签名都不存在                          → (unsigned, "")
有签名但均未通过                          → (verify_failed, "")
```

密钥：

- 控制器本地密钥对 `<运行目录>/certs/wasm/controller_ed25519.{key,pub}`（base64，首次自动生成；
  历史目录 `CtlConfig/wasm` 会自动迁移）。
- POC 市场公钥 `<运行目录>/certs/wasm/TestSecScanPoc.pub`（启动时从 TestSecVulnService 拉取）。

**签名方式**：控制器本地签名（`wasmLocalSign`，不算远端服务，单文件/批量/上传三类入口）
或走 TestSecVulnService 构建/独立签名（构建成功后服务端会用上传的控制器私钥追加 `userSignature`）。

### 10.3 加载与执行的安全策略（`wasmScan/README.md`）

1. **只加载 `SignStatus == "verified"` 的 WASM**，其余一律跳过并记录日志。
2. **防 RCE**：主机函数白名单，**不暴露**文件读写、进程/系统命令、DNS/任意网络。
3. **崩溃保护**：执行出错以 error 返回 + `recover` 兜底，trap/panic 不拖垮扫描进程。
4. **超时**：默认 **30s**；插件内可 `scan.SetTimeout(ms)` 动态延长；超时终止该插件并继续下一个。

### 10.4 宿主导入函数（`env` 命名空间）

所有参数均为 i32（指针/长度）：

| 函数 | 参数 | 返回 | 说明 |
|---|---|---|---|
| `scan_http` | `method*, method_len, url*, url_len, body*, body_len, out*, out_cap` | 写入字节数 | 发起 HTTP（自动 Cookie 会话），响应 JSON 写入 out |
| `scan_log` | `msg*, len` | — | 调试日志（GUI 调试面板可见） |
| `scan_report` | `finding*, len` | — | 上报漏洞（`VulnFinding` JSON） |
| `scan_call` | `funcID, args*, len, out*, out_cap` | 写入字节数 | 调用宿主内置工具函数（参数为 JSON 数组，返回 JSON 字符串） |
| `scan_set_timeout` | `ms` | — | 设置本插件执行超时（默认 30s） |
| `scan_t` | `key*, out*, cap` | 写入字节数 | 当前语言下本插件的语言包文本 |
| `scan_config` | `key*, out*, cap` | 写入字节数 | 当前插件配置值 |

### 10.5 内置工具函数（`scan_call` 函数 ID 表）

| ID | 函数 | 参数 | 返回 |
|---|---|---|---|
| 10 / 11 | `base64_encode` / `base64_decode` | data | 字符串 |
| 12 / 13 | `bytes_to_hex` / `hex_to_bytes` | data / hex | 字符串 |
| 14 / 15 | `url_encode` / `url_decode` | input | 字符串 |
| 16 / 17 | `html_encode` / `html_decode` | data | 字符串 |
| 18 | `charset_convert` | data, targetEncoding, autoDetect | 字符串 |
| 20–27 | `md5` `sha1` `sha224` `sha256` `sha384` `sha512` `crc32` `crc64` | data | 十六进制字符串 |
| 30 | `rand_str` | mode, length | 随机字符串（mode 位标志 1小写/2数字/4大写/8特殊，可组合） |
| 40 / 41 / 42 | `left_of` / `right_of` / `middle_of` | s, sep / s, l, r | 字符串 |
| 43 | `text_between` | source, start, end, startPosition, offset, fallback | `{"pos":n,"text":""}` |
| 50 / 51 | `json_get` / `json_get_raw` | jsonData, path | 字符串 |
| 60 / 61 / 62 | `timestamp` / `timestamp_str` / `format_time` | 见各语言 SDK | 字符串 |

> 内置函数由**扫描节点主程序**实现（`github.com/xsssql/tools/tools` 安全子集），
> 插件只传参数 —— 好处是**插件编译体积更小、行为一致**；不公开的能力：文件读写、DNS/网络、
> HTTP 直连（走 `scan_http`）、并发池等。

### 10.6 输出协议

`scan_report` 是推荐方式；同时兼容 stdout 行协议（旧版）：

```
[LOG]  <消息>          → 调试日志
[FIND] <VulnFinding JSON>   → 漏洞发现
```

### 10.7 构建方式

控制器侧通过 `tools/buildWasmPoc` 或 GUI 上传构建（经 TestSecVulnService），
构建产物回写 `output.wasm` + `sig.json` + `meta.yaml`。

**应用插件**（`wasmApp`，与漏洞 POC 不同）必须用 **c-shared 库模式**，宿主才能 `_initialize` + 直调导出函数：

```bash
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o scan.wasm .
```

普通漏洞 WASM POC 走 `_start`（main 入口，处理单个流量包）。

### 10.8 批量流式执行模型（内存可控）

任务可能有几百个去重流量包、几千个 WASM 插件（每个 2–3MB）。为控制内存：

```
ForTaskStart（扫描节点）
  ├─ 去重流量包：T.CalcRequestPackHash 按包 Hash 去重
  └─ WASM POC 批处理（runWasmBatchScan）：
       加载/编译一个插件 ──▶ 依次扫描全部去重流量包 ──▶ 卸载该插件 ──▶ 下一个插件
```

- 同一时刻内存中只有一个插件的编译产物；
- 每个插件只加载/编译一次；流量包经 stdin JSON 注入（等价 `scan.Flow`），环境变量 `SCAN_*` 兜底。

### 10.9 应用插件 vs 漏洞 WASM POC

| 维度 | WASM POC（`wasmScan`） | 应用插件（`wasmApp`） |
|---|---|---|
| 目录 | `poc/wasm/<VulnIde>/` | `poc/plugin/<uuid>/` |
| 入口 | `_start`（main，处理单个流量包） | `应用_` 前缀**导出函数**（按需调用） |
| 能力声明 | 固定（stdin JSON + `_start`） | **导出表检测**：宿主只调用已导出的钩子 |
| 场景 | 漏洞检测 | 任务预处理 / 流量处理 / TCP 指令扩展 |
| 配置 | `plugin.config.json`（Key/Value） | 同左 |

应用插件钩子（导出名 = `应用_` + 业务点）：`应用_OnTcpDataReceived`、`应用_OnTcpDataSend`、
`应用_OnTaskStart`、`应用_OnTaskFilterVulns`、`应用_OnTaskFilterFlows`、
`应用_OnMitmHttpRequest`、`应用_OnMitmHttpResponse`、`应用_OnMitmWsMessage`、`应用_OnMitmSseEvent`。
未导出的钩子**一律不会被调用**。默认 30s 超时（硬上限 5 分钟），超时标记 `poisoned` 后自动重建。

---

## 11. SDK 在哪里看、怎么用

### 11.1 SDK 位置总表

| SDK | 路径 | 用途 | 语言 |
|---|---|---|---|
| **WASM 漏洞 POC SDK** | `TestSecScanClient/scanVuln/wasmScan/sdk/` | 编写漏洞 WASM POC | Go `scan.go`、C `scan_sdk.h`、C++ `scan_sdk.hpp`、Rust `scan_sdk.rs` |
| **WASM 应用插件 SDK** | 同目录 | 编写应用插件（钩子型） | Go `app.go`、C `app_sdk.h`、C++ `app_sdk.hpp`、Rust `app_sdk.rs` |
| **控制器 WASM 插件 SDK** | `TestSecController/wasmPlugin/sdk/go/` | 控制器侧插件（订阅 TCP 消息） | Go `ctl.go`、C `ctl_sdk.h`、C++ `ctl_sdk.hpp`、Rust `ctl_sdk.rs` |
| **Go 热加载 POC 的 `scan` 包** | 由宿主注入：`TestSecScanClient/scanVuln/gopoc/scanapi.go` | Go POC 脚本 `import "scan"` | Go（无独立文件，见符号表） |
| **官方说明文档** | `TestSecScanClient/scanVuln/wasmScan/README.md`、`TestSecController/wasmPlugin/README.md` | 内置函数表 / 钩子清单 / 构建方式 | — |

### 11.2 WASM 漏洞 POC SDK 用法（Go）

```go
package main

import "scan"

func main() {
    scan.SetTimeout(60000)  // 本插件最多运行 60s（不调用则默认 30s）
    scan.LoadFlow()         // 必须先调用：从 stdin 读取当前流量包到 scan.Flow

    scan.Log("目标: " + scan.Flow.URL)

    resp := scan.HTTP("GET", scan.Flow.URL, "")   // 自动 Cookie 会话
    if resp.StatusCode == 200 {
        scan.Report(scan.VulnFinding{
            Name:     "检测",
            Detail:   "命中特征",
            Level:    "medium",
            URL:      scan.Flow.URL,
            Evidence: resp.Body,
        })
    }
}
```

**SDK 提供的 API 分组**（`sdk/scan.go`）：

| 分组 | 函数 |
|---|---|
| 主机 API | `SetTimeout(ms)`、`T(key)`、`ConfigGet(key)`、`HTTP(method,url,body)`、`HTTPGet`、`HTTPPost`、`HTTPJSONPost`、`Log`、`Report` |
| 编解码 | `Base64Encode/Decode`、`HexEncode/Decode`、`URLEncode/Decode`、`HTMLEncode/Decode`、`CharsetConvert` |
| 哈希 | `MD5`、`SHA1`、`SHA224`、`SHA256`、`SHA384`、`SHA512`、`CRC32`、`CRC64` |
| 随机/字符串 | `RandStr(mode, length)`、`LeftOf`、`RightOf`、`MiddleOf`、`TextBetween` |
| JSON | `JSONGet(data, path)`、`JSONGetRaw` |
| 时间 | `TimeToTimestamp`、`TimestampToStr`、`FormatTime` |
| 数据结构 | `Flow{URL, Method, Host, Scheme, Path, Query, Headers, Body, RawHeaders}`、`HTTPResponse{...}`、`VulnFinding{...}` |

**引入方式**：把 `sdk/scan.go` 复制到插件工程的目录（如 `scan/`），
`go.mod` 里加 `replace scan => ./scan`，然后 `import "scan"` 即可。

### 11.3 WASM 应用插件 SDK 用法（Go）

```go
package main

import "app"

//go:wasmexport 应用_OnTcpDataReceived
func OnTcpDataReceived() {
    var req app.TcpDataRequest
    app.LoadRequest(&req)
    app.Log("收到 TCP 数据: " + req.Command2)
    // 修改数据后返回，主程序用新数据重新解析后再分发
    app.WriteResp(app.TcpDataResponse{Data: req.Data + "_processed"})
}

func main() {}  // c-shared 模式下 main 为空即可
```

引入方式同 WASM POC SDK。宿主注入能力：`app_send_tcp`、`app_send_tcp_json`、
`app_tcp_received_data`（重注入，深度限 5 层）、`app_call`、`app_log`、`app_t`、`app_config`、
`app_node_info`、`app_set_timeout`。

### 11.4 Go 热加载 POC 的 `scan` 包用法

见 [9.5 节](#95-scan-命名空间-api-gopocscanapigo)；完整符号表在 `scanVuln/gopoc/scanapi.go`，
类型定义在 `TestSecScanClient/confType/GoPocType.go` 与控制器 `config/AiYamlPocTest.go`。

### 11.5 三种 POC 的"SDK 选择"决策树

```
需要写 POC？
├─ 能用 YAML 声明式表达（请求+匹配+正则+耗时+反连）  → YAML 模板（首选，无需 SDK）
├─ 需要复杂算法/循环/自有解析                        → Go 热加载 POC（import "scan"）
└─ 需要跨语言实现、需要二进制分发、需要强签名管控     → WASM POC（SDK 见 11.2）
```

---

## 12. 常见坑与护栏清单

### 12.1 YAML 模板编写

| 坑 | 表现 | 规避 |
|---|---|---|
| `VulnIde` 重复 | 后加载覆盖前者，静默丢模板 | 全局唯一；内置 CVE 模版护栏查重 |
| `PocNum != len(RequestConfigs)` | 护栏直接 fail | 保持一致 |
| 两个步骤同时声明 `Payloads` | 引擎直接返回错误（组合语义含糊） | 只允许一步；多变体组合用 AI 的 `batch_request` |
| 正则里写逗号 + 裸调用 | 参数被逗号切分错位 | 用 `{{fn:src:pat}}` 冒号语法，或 `[,]` |
| `Content` 里写函数但未渲染 | `MatchType: text` 不渲染函数？——**其实会渲染**（`evalMatchRules` 先 Render）；但 `MatchType: expr` 的 `Content` **必须有比较运算** | 用 `$hit == true` 之类的显式表达式 |
| 忘记 `Remark` | 内置模版护栏 fail（取证困难） | 每步都写 |
| 英文块缺失 | 英文环境下显示中文（静默降级，不报错） | **必须同时写 `cn` 与 `en`** |
| 平面字段与 `Languages` 双写不一致 | 漂移；保存时被 `StripResolvedTextForSave` 剥离 | 只维护 `Languages` |
| 改译文后节点未更新 | 指纹变了会触发重下发，属预期 | 若未更新，查 POC 同步链路 |

### 12.2 多步 / 取值

| 坑 | 表现 | 规避 |
|---|---|---|
| 索引对不齐 | `GetRespBody(0)` 取的是第 1 步（0 起），写 `1` 就取第 2 步 | 牢记 **0 起**；`-1`/`last` 指最后一个 |
| 取值失败但无守卫 | 第二步退化成空参数请求，浪费请求甚至误报 | 加 `ExecuteCondition: isNotEmpty($var)` |
| 期望跨趟复用会话 | payload 枚举时每趟会话隔离（**刻意设计**） | 需要会话的链路放在同一趟内 |
| 手写 Cookie 想覆盖会话 | 显式 Cookie 优先，会话里同名的被顶掉 | 正常行为；要"先登录"就别手写同名 Cookie |
| 以为 `GetRespTime` 能拿到耗时 | **恒返回 `"0"`**（占位实现） | 耗时判定统一用 `MatchType: time` + `BaselineIndex`/`DeltaMs` |
| 模板里写 `$var` 但没定义 | `$var` 原样保留（不报错），请求带上了字面 `$var` | 先 `AdditionalParams` 定义，或确认是内建变量 |

### 12.3 Go 热加载

| 坑 | 表现 | 规避 |
|---|---|---|
| 缺 `package` 声明 | 加载时被跳过（不报错） | 必须有 `package main` |
| 密文写成 `.go` | 节点 `go build ./...` 报 `illegal character` | 节点本地用 `.gopoc`（引擎自动迁移历史 `.go`） |
| `@meta` 未生效 | 元数据为空、名为空 | `// @meta:Key=Value` 必须**行首**（可带缩进），拼写精确 |
| 期望 yaml 级性能 | 每次执行都过 yaegi，慢一个量级 | 能用 YAML 就用 YAML |
| 直接做危险操作 | `scan` 包白名单里没有（无文件/进程能力） | 走 `scan.HTTP`/`scan.Report`/`scan.Log` |

### 12.4 WASM

| 坑 | 表现 | 规避 |
|---|---|---|
| 未签名 / 签名失败 | **节点完全跳过，不执行**（不崩节点） | 必须签名；控制器本地签名或走 VulnService |
| 换了密钥重新生成 | 全部旧签名失效 | `certs/wasm/controller_ed25519.*` 与 `CtlConfig/wasm` 搬迁机制要保留 |
| 应用插件用错构建模式 | 宿主 `_initialize` 失败 | 应用插件必须 `-buildmode=c-shared`；漏洞 POC 用 `_start` |
| 插件超时 | 默认 30s 后终止 | `scan.SetTimeout(ms)` / `app_set_timeout(ms)` |
| 新增宿主导入函数 | 旧节点加载期解析失败 → 该插件在旧节点**完全不工作** | 三端二进制与插件包**同版本发布**（`info.yaml.minScanVersion` 平台不强制校验） |

### 12.5 跨端一致性红线（改代码前必读）

1. **协议结构体镜像**：`VulnFormYaml` / `RequestConfig` / `MatchRule` / `VulnLangText` /
   `PocTestRequest` 等在控制器与扫描节点是**逐字镜像**的两份；字段名、`json` tag、
   `omitempty`、`yaml` tag、以及 `NormalizeMultiLang`/`LangText`/`SortedLangCodes`/`PocFingerprintOf`
   的**实现逻辑**都必须一致，否则表现为"值恒空"或"指纹永远对不上"。
2. **语言相关文本的键名是跨语言契约**：Go 结构体 `json:"X"` ↔ GUI `app.js` 键名 ↔
   占位符表 ↔ `info.yaml`/`engine.json`。漏改**不报错、只是值恒空**。
3. **不要在代码里内联展示用文案**（Go 走 `LangStr(key, "中文默认")`，GUI 走 `t('Key')`）——
   这条针对的是四端语言包；POC 模板文案则走本章的 `Languages` 机制。**两者不要混用。**
4. **改动后必须跑的四端语言包检查**（仓库根目录）：`langpack-check.bat`。

---

## 附录 A：18 种检测模式速查（YAML 写法映射）

来源：`TestSecController/poc/cn/gen_yaml_poc.py` 文件头（内置 200 个通用漏洞的生成映射表）。
可作为"这类漏洞怎么写 YAML"的速查。

| 模式 | 场景 | YAML 写法要点 |
|---|---|---|
| P1 | 单步 GET + 特征匹配 | `MatchType: text` / `contains_any` |
| P2 | JSON 按路径取值判断 | 规则级 `AdditionalParams` + `MatchType: expr`（`jsonGet`） |
| P3 | 登录 + 会话访问受保护接口 | 两步；会话 Cookie 由引擎在趟次内自动携带（**模板不写 Cookie**） |
| P4 | 提取 token/CSRF 再提交 | 两步；`regexExtract` 取 token，第二步拼进表单 |
| P5 | 字典遍历敏感路径/备份文件 | 单步 + `Payloads` 枚举；状态码或特征命中 |
| P6 | payload 枚举注入 | 单步 + `Payloads` + `contains_any` 报错特征 |
| P7 | 时间盲注（sleep） | 两步；`MatchType: time` + `BaselineIndex`/`DeltaMs`（基线步骤不声明 Payloads） |
| P8 | 编码/绕过 payload 回显 | 单步；命中回显特征 |
| P9 | 伪造请求头绕过 | 单步 + `Headers`；命中受保护页面特征 |
| P10 | 开放重定向 | 单步；`Location` 头含标记域名（正则） |
| P11 | JSON/GraphQL 接口 | 单步 POST JSON；命中响应字段 |
| P12 | 弱口令字典 | 单步 + `Payloads`（`user\|pass`）+ 成功特征 |
| P13 | XXE | 单步 POST XML；命中被读文件内容 |
| P14 | 安全响应头缺失 | 单步；每条头一条 `not_match` 规则（全部缺失才报，`Logic: and`） |
| P15 | 多值提取组合利用 | 两步；`ExecuteCondition` 保证提取成功才继续 |
| P16 | 布尔盲注（真假条件对比） | 两步；`expr` 比较两次响应体长度差 |
| P17 | JWT 弱算法/信息泄露 | 单步；`expr` 解码 JWT 载荷查敏感字段 + `alg=none` 编码特征 |
| P18 | 反射型 XSS | 单步 + `Payloads`；命中回显的标记串 |

**为什么 payload 一律走 `Payloads` 而不是直接拼进 `Url`**：
① payload 是**数据**不是模板语法，不该被模板引擎二次解释；
② 与 P5/P6/P12 写法统一，用户改 payload 只需改 `Payloads` 列表；
③ 基线步骤不声明 `Payloads`，因此"只有一步声明 Payloads"的引擎约束仍然满足。

---

*本文档基于 2026-09-28 的代码状态编写。若引擎（`scanVuln`）、结构体（`VulnListType.go`）
或 SDK（`wasmScan/sdk/`）发生变更，请同步更新本文对应章节，并按 `AGENTS.md` 约定同步
`TestSecVulnService/md/` 下的实现台账。*
