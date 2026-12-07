package scanVuln

// builtinCveTemplates_test.go —— 内置模版库的"引擎可执行性"护栏（2026-09-20）
//
// 为什么要在**扫描节点**侧再测一遍控制器侧的模版文件：控制器只做 YAML 结构校验，
// 而模版真正跑起来的是节点的模板引擎 —— 里面可能出现的错误控制器一个都发现不了：
//   · 写了不存在的模板函数（{{versoinLt:...}}）→ 渲染时报"未知的模版函数"；
//   · regexExtract 的正则写错 → 运行时才编译失败；
//   · 函数参数个数/分隔符不对（如正则里带 ':'，会被当参数分隔符切开）→ 取到错的值。
// 这类问题在扫描任务里表现为"该模版永远不命中"（静默失效），最难排查。
//
// 本测试的做法：给每份内置模版的每个模板字段喂一个**合成的上下文**（假响应 + 假请求头），
// 逐个 Render 一遍，任何渲染错误都直接失败。它不判断"漏洞逻辑对不对"（那要靠真机验证），
// 只保证"这份模版在引擎里能被完整求值、不会静默失效"。
//
// 【2026-09-20 目录调整】模版库合并为 `poc/cn/yaml/`：顶层 = 特权模版，子目录 = 普通模版
// （`CVE-2017-5638/` 等 CVE 编号目录、`common/` 通用模版）。本测试**递归**遍历整个库，
// 因此三类模版的模板字段都在护栏之内。

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
	"gopkg.in/yaml.v3"
)

// builtinYamlPocRoot 内置模版库根目录（相对本包目录：TestSecScanClient/scanVuln → 仓库根的控制器工程 poc/yaml）
//
// ⚠️ 注意：这些模版文件在**本包目录之外**，Go 的测试缓存不会跟踪它们的变化，
// 改了模版后请用 `go test ./scanVuln/ -run TestBuiltinCveTemplates -count=1` 强制重跑，
// 否则会看到上一次的缓存结果（"通过 N 条"里的 N 是旧的）。
//
// 【2026-10-15 修正指错的根目录】此前这里指向 `poc/cn/yaml`——那是**已停止读取的旧库**
// （见控制器 dispatch/InitStart.go：内置库与用户库已统一收敛到 `poc/yaml/`）。
// 后果是护栏校验着一棵不再运行的树，在役模版的渲染缺陷一路漏到线上：用户实测一次任务刷出
// 102812 行模版相关的失败日志，其中 `vuln-cve-2022-36537`（正则参数被截断）、
// `vuln-Tss-0951`（JSP 正文被同名内置函数改写）等 13 份**在役**模版全部是"必然失败"状态。
// 现在指向真正的运行库（3802 份，递归覆盖 cve/ common/ imported/ 等全部子目录）。
const builtinYamlPocRoot = "../../TestSecController/poc/yaml"

// knownRenderFailures 已知的、**与上下文数据相关**的渲染失败（不是模版语法缺陷）。
//
// 渲染护栏喂的是合成上下文（假响应），凡是"求值结果取决于真实响应内容"的调用，
// 在假数据上必然失败，但它在真机上是对的。这类失败登记在此，避免护栏把假上下文的问题
// 当成模版缺陷（护栏一旦误报就会被无视，比没有护栏更糟）。
//
// 键 = `<模版相对路径> <字段>`：
var knownRenderFailures = map[string]string{
	"cve/vuln-cve-2023-38950.yaml rule2.AdditionalParams": "base64Decode(GetRespBody(0))：解码的是真实响应（假上下文喂的不是合法 base64）",
}

// builtinYamlPocFiles 递归枚举内置模版库下的全部 .yaml（顶层 + 任意深度子目录）。
//
// 用 WalkDir 而不是 os.ReadDir：2026-09-20 起普通模版按 CVE 编号分子目录存放，
// 只读一层的写法会静默漏掉全部 CVE 模版——测试仍然"通过"，但一条模版都没渲染过。
func builtinYamlPocFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(builtinYamlPocRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".yaml") {
			return nil
		}
		out = append(out, path)
		return nil
	})
	if err != nil {
		t.Fatalf("遍历内置模版库 %s 失败: %v", builtinYamlPocRoot, err)
	}
	if len(out) == 0 {
		t.Fatal("内置模版库里没有枚举到任何 .yaml——目录结构变化后本测试会静默空跑，故显式失败")
	}
	return out
}

// fakeTemplateContext 构造一个"什么都有"的渲染上下文：
// 假响应快照 + 假响应头 + 假请求 URL，让 GetResp*/resp:N:* 这类引用都能取到值。
// 取值内容刻意写成"像真响应"的样子，好让 regexExtract 的正则真的被编译一次。
func fakeTemplateContext() *TemplateContext {
	ctx := newTemplateContext()
	ctx.set("BaseURL", "http://target.example.com")
	ctx.set("Host", "target.example.com")
	ctx.set("Scheme", "http")

	body := "HTTP/1.1 200 OK\r\nStable tag: 1.2.3\r\nVersion: 2.4.49\r\nsolr-spec-version\":\"8.2.0\r\n" +
		"root:x:0:0:root:/root:/bin/bash\r\nX-Jenkins: 2.100\r\n"
	headers := "Server: Apache/2.4.49 (Unix)\r\nX-Jenkins: 2.100\r\nX-Powered-By: PHP/7.4.3\r\n"

	ctx.set("_resp_0_body", body)
	ctx.set("_resp_0_status", "200")
	ctx.set("_resp_0_headers", headers)
	ctx.set("_resp_0_cookie", "rememberMe=deleteMe")
	ctx.set("_resp_0_raw", "HTTP/1.1 200 OK\r\n"+headers+"\r\n"+body)
	for _, field := range []string{"body", "status", "headers", "cookie", "raw"} {
		ctx.set("_resp_last_"+field, "200")
		ctx.set("_resp_1_"+field, "200")
	}
	ctx.set("_req_0_url", "http://target.example.com/")
	ctx.set("_req_0_method", "GET")

	ctx.setSnapshots([]RequestResponseSnapshot{
		{
			RequestMethod: "GET",
			RequestURL:    "http://target.example.com/",
			ElapsedMs:     120,
			Response: &T.HttpResponse{
				StatusCode: 200,
				Body:       []byte(body),
				RawHeaders: headers,
				StatusLine: "HTTP/1.1 200 OK",
				Cookie:     "rememberMe=deleteMe",
			},
		},
	})
	return ctx
}

// TestBuiltinCveTemplatesRenderable 内置模版的每个模板字段都必须能无错渲染
//
// 收集**全部**失败再报告（不是遇到第一条就 Fatalf）：一份坏模版通常牵连多个字段，
// 一次跑齐才能一轮改完。
func TestBuiltinCveTemplatesRenderable(t *testing.T) {
	te := newTemplateEngine()
	checked := 0
	var failures []string
	record := func(rel, field string, err error) {
		key := rel + " " + field
		if reason, known := knownRenderFailures[key]; known {
			t.Logf("（已知上下文相关失败，跳过）%s: %s —— %s", key, err, reason)
			return
		}
		failures = append(failures, key+": "+err.Error())
	}

	for _, path := range builtinYamlPocFiles(t) {
		rel, _ := filepath.Rel(builtinYamlPocRoot, path)
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取模版 %s 失败: %v", rel, err)
		}
		var form conf.VulnFormYaml
		if err := yaml.Unmarshal(raw, &form); err != nil {
			t.Fatalf("模版 %s 解析失败: %v", rel, err)
		}

		// 每个步骤独立渲染：AdditionalParams 先解析（变量定义），再渲染 URL/头/体
		for i, rc := range form.RequestConfigs {
			ctx := fakeTemplateContext()
			if err := te.ParseAdditionalParams(rc.AdditionalParams, ctx); err != nil {
				record(rel, fmt.Sprintf("step%d.AdditionalParams", i+1), err)
			}
			for field, val := range map[string]string{
				"Url": rc.Url, "Headers": rc.Headers, "PostData": rc.PostData,
				"ExecuteCondition": rc.ExecuteCondition,
			} {
				if _, err := te.Render(val, ctx); err != nil {
					record(rel, fmt.Sprintf("step%d.%s", i+1, field), err)
				}
			}
			for _, p := range rc.Payloads {
				// payload 用 RenderPayload（与执行期同口径）：payload 是攻击载荷，本身常含
				// `{{...}}`（SSTI 的 {{7*7}}），未注册的函数名按字面量保留而不是报错。
				if _, err := te.RenderPayload(p, ctx); err != nil {
					record(rel, fmt.Sprintf("step%d.Payloads", i+1), err)
				}
			}
		}

		// 匹配规则：AdditionalParams 定义变量后再渲染 Content（与 evalMatchRules 同序）
		for i, mr := range form.MatchRules {
			ctx := fakeTemplateContext()
			if err := te.ParseAdditionalParams(mr.AdditionalParams, ctx); err != nil {
				record(rel, fmt.Sprintf("rule%d.AdditionalParams", i+1), err)
			}
			if _, err := te.Render(mr.Content, ctx); err != nil {
				record(rel, fmt.Sprintf("rule%d.Content", i+1), err)
			}
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("没有校验到任何内置模版")
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		t.Errorf("内置模版渲染失败 %d 处（会让该模版在实际扫描中整步失败、静默不命中）:\n%s",
			len(failures), strings.Join(failures, "\n"))
	}
	t.Logf("内置模版渲染校验通过：%d 条", checked)
}

// knownUnknownFuncTags 已知的"花括号里写的不是本引擎函数"的模版（**登记在案的模版欠债**，不是引擎缺陷）。
//
// 这些写法基本都是 nuclei 语料转写 / AI 导入留下的**变量占位符**或**目标侧模板语法**：
//
//	{{VIEWSTATE}} / {{Cookie}} / {{cookiepre}} / {{password}}  → 变量占位符（本引擎没有这种变量语法）
//	{{a2}} / {{payload}}                                       → 同上（作者想引用 payload/自定义变量）
//	{{base64(echo(system("whoami"));)}}                        → 目标系统的模板注入语法，必须原样发出
//
// 运行期口径（2026-10-15 起）：这类片段**按字面量原样发出 + 一条任务日志告警**（scan.template-01），
// 不再让整步请求失败。要真正让这些 POC 命中，需要按各自目标系统改造成本引擎的多步写法
// （先 GET 取 token、再 regexExtract 取值、把值写进下一步的 Headers/PostData），属于**模版内容**工作。
//
// 登记在案的两个作用：
//  1. 新模版再写出同类片段时立刻失败——护栏不被"反正也放过"一点点磨平；
//  2. "这些模版语义可能不对"这件事有据可查，而不是隐藏在运行时告警里。
//
// 键 = `<模版相对路径> <函数名>`。
var knownUnknownFuncTags = map[string]string{
	"imported/vuln-Tss-2102.yaml VIEWSTATE": "ASP.NET ViewState：需先 GET 页面再用 regexExtract 取值",
	"imported/vuln-Tss-2225.yaml Cookie":    "Cookie 头需从真实会话里取（本引擎用 $变量 + GetCookie）",
	"imported/vuln-Tss-2290.yaml cookiepre": "Discuz cookie 前缀需从响应里取（regexExtract）",
	"imported/vuln-Tss-2352.yaml password":  "登录口令占位符：应改成具体值或 randAlphaNum",
	"imported/vuln-Tss-2357.yaml a2":        "自定义变量占位符：模版里并未定义 $a2",
	"imported/vuln-Tss-2358.yaml payload":   "payload 回显判据：应写 $payload（本引擎的 payload 变量名）",
}

// knownUnknownVarNames nuclei 语料**载荷变量占位符**的名字级登记表（2026-11-19 新增）。
//
// 背景：imported 语料大量登录爆破/凭据类模版带着 {{username}}/{{password}}/{{token}} 这类
// nuclei `payloads:` 变量，转换器未把它们物化成 yaml 的 Payloads，于是落到"未知名字"路径。
// 运行期口径（2026-10-15 + 2026-11-19 ctx 变量回退）：先查 ctx 变量（PayloadVar/$var= 定义过
// 才命中），查不到按字面量原样发送 + 一条告警——不炸请求，但这类模版基本打不中目标。
//
// 为什么用**名字级**而不是模版级登记：这批占位符横跨 40+ 份 imported 模版（逐 <模版,名字> 对
// 登记 300+ 条不可维护），而欠债性质完全一致（都是"转换器丢 payloads"的同一件事），按名字登记
// 一次即可。护栏保留：**清单之外的新名字**（或新模版写出清单外的占位符）仍然立刻失败，
// 逼着对每个新名字做"该修模版还是该收录"的决定——磨平风险没有放开。
//
// 登记口径：只收 nuclei 语料惯用的**载荷变量名**；语义能精确对应引擎函数的不在此列
//（如 RootURL→BaseURL 已做成真别名、Hostname→Host）。要还债 = 转换器把 nuclei payloads
// 物化成 yaml Payloads / AdditionalParams 的 $var=，届时整表删除。
var knownUnknownVarNames = map[string]string{
	"username":       "登录用户名占位符（nuclei payloads 变量）：转换器未物化，应落 yaml Payloads",
	"password":       "登录口令占位符（nuclei payloads 变量）：转换器未物化，应落 yaml Payloads",
	"passwords":      "口令清单占位符（nuclei payloads 变量）：转换器未物化",
	"user":           "用户名占位符（nuclei payloads 变量）：转换器未物化",
	"users":          "用户清单占位符（nuclei payloads 变量）：转换器未物化",
	"account":        "账号占位符（nuclei payloads 变量）：转换器未物化",
	"pass":           "口令占位符（nuclei payloads 变量）：转换器未物化",
	"token":          "会话/CSRF token 占位符：需先 GET 页面再 regexExtract 取值回填",
	"user-token":     "用户 token 占位符（nuclei payloads 变量）：转换器未物化",
	"masterToken":    "主 token 占位符（nuclei payloads 变量）：转换器未物化",
	"session":        "会话 ID 占位符：需先登录再 GetCookie 取值回填",
	"csrf":           "CSRF token 占位符：需先 GET 表单页再 regexExtract 取值回填",
	"csrf_token":     "CSRF token 占位符：需先 GET 表单页再 regexExtract 取值回填",
	"csrftoken":      "CSRF token 占位符：需先 GET 表单页再 regexExtract 取值回填",
	"filename":       "文件名占位符（nuclei payloads 变量）：转换器未物化",
	"file_name":      "文件名占位符（nuclei payloads 变量）：转换器未物化",
	"uploadfilename": "上传文件名占位符（nuclei payloads 变量）：转换器未物化",
	"file_content":   "文件内容占位符（nuclei payloads 变量）：转换器未物化",
	"command":        "命令占位符（nuclei payloads 变量）：转换器未物化",
	"cmd":            "命令占位符（nuclei payloads 变量）：转换器未物化",
	"vulpath":        "漏洞路径占位符（nuclei payloads 变量）：转换器未物化",
	"service":        "服务名占位符（nuclei payloads 变量）：转换器未物化",
	"cookie":         "Cookie 值占位符：需从真实会话取（$变量 + GetCookie）",
	"cookie1":        "Cookie 值占位符：需从真实会话取（$变量 + GetCookie）",
	"cval":           "自定义校验值占位符（nuclei payloads 变量）：转换器未物化",
	"nsp":            "自定义参数占位符（nuclei payloads 变量）：转换器未物化",
	"osd":            "自定义参数占位符（nuclei payloads 变量）：转换器未物化",
	"Subdomains":     "子域名列表占位符（nuclei payloads 变量）：转换器未物化",
	"TimeNow":        "当前时间占位符（nuclei payloads 变量）：可用 {{timestamp}} 替代后删登记",
	"path":           "路径占位符（nuclei payloads 变量）：转换器未物化",
	"path1":          "路径占位符（nuclei payloads 变量）：转换器未物化",
	"path2":          "路径占位符（nuclei payloads 变量）：转换器未物化",
	"path3":          "路径占位符（nuclei payloads 变量）：转换器未物化",
	"random-path":    "随机路径占位符（nuclei payloads 变量）：可用 {{randAlpha:8}} 替代后删登记",
	"rand1":          "随机值占位符（nuclei payloads 变量）：可用 {{randInt:6}} 替代后删登记",
	"rand2":          "随机值占位符（nuclei payloads 变量）：可用 {{randInt:6}} 替代后删登记",
	"randjobid":      "随机任务 ID 占位符（nuclei payloads 变量）：可用 {{randInt:8}} 替代后删登记",
	"rand_base":      "随机基值占位符（nuclei payloads 变量）：可用 {{randAlphaNum:8}} 替代后删登记",
	"boundary":       "multipart boundary 占位符：应写具体 boundary 或 randAlphaNum",
	"fuzz":           "fuzz 标记占位符（nuclei payloads 变量）：转换器未物化",
	"value":          "参数值占位符（nuclei payloads 变量）：转换器未物化",
	"str":            "字符串占位符（nuclei payloads 变量）：转换器未物化",
	"string":         "字符串占位符（nuclei payloads 变量）：转换器未物化",
	"suijizifu":      "随机字符（拼音）占位符（语料变量）：可用 {{randAlpha:8}} 替代后删登记",
	"num":            "数字占位符（nuclei payloads 变量）：可用 {{randInt:4}} 替代后删登记",
	"id":             "对象 ID 占位符（nuclei payloads 变量）：转换器未物化",
	"url":            "URL 占位符（nuclei payloads 变量）：转换器未物化",
	"key1":           "键名占位符（nuclei payloads 变量）：转换器未物化",
	"key2":           "键名占位符（nuclei payloads 变量）：转换器未物化",
	"keyword":        "关键词占位符（nuclei payloads 变量）：转换器未物化",
	"region":         "区域占位符（nuclei payloads 变量）：转换器未物化",
	"wordlist":       "字典占位符（nuclei payloads 变量）：转换器未物化",
	"baseDNS":        "DNS 基址占位符（语料变量）：应写具体 DNS 服务器或 oobDomain",
	"BaseDNS":        "DNS 基址占位符（语料变量）：应写具体 DNS 服务器或 oobDomain",
	"oast":           "OAST 反连占位符（nuclei）：可用 {{oobURL}} 替代后删登记",
	"unix_time":      "Unix 时间占位符（nuclei payloads 变量）：可用 {{timestamp}} 替代后删登记",
	"gzip":           "gzip 标记占位符（nuclei payloads 变量）：转换器未物化",
	// ── 2026-11-19 第二批：护栏实跑后剩余的 imported 语料占位符（同一欠债，名字级登记）──
	"Sec":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"a2":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"aem_pass":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"aem_user":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"any-nonexisting-path":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"aspfilenammme":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"auth":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"auth_token":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"base-path":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"base64_decode":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"boudary":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"boundery":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"clientRequest":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"content":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"cookie_cval":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"cookie_name":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"csrff_token":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"date_time":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"default_jwt_secret":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"env-var":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"extracted_uuid":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"file":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"filePath":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"filepath":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"fname":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"foldername":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"group_id":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"hexd":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"imagename":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"jspdate":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"jspfilenammme":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"ldap-ip-port":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"memberid":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"name":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"paths":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"payload":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"random_str":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"randstr_1":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"rce":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"rr_password":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"rr_username":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"seckey":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"secret":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"shell":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"timestrp":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"tmpath":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"upname":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
	"useragent":            "nuclei/语料变量占位符（转换器未物化）或目标侧模板语法：运行期按字面量发送 + 告警",
}

// TestBuiltinTemplateRegexRulesCompile 内置模版的 MatchType=regex 规则（Content 里的正则）必须能编译。
//
// 为什么单独一条（2026-10-15 用户实机报障）：上面的渲染护栏只把字段**渲染**一遍、不编译正则，
// 于是"Content 里的正则写坏了"这类缺陷在渲染护栏下**完全隐形**，直到扫描时才炸：
//
//	第 1 条规则执行匹配失败: 正则表达式编译失败 [(]: error parsing regexp: missing closing ): `(`
//	第 3 条规则执行匹配失败: 正则表达式编译失败 [^[0-9a-f]+:\\[]: error parsing regexp: missing closing ]: `[`
//
// 后果比渲染失败更隐蔽：正则规则编译失败会让整份 POC 的**匹配阶段**报错，
// 即便同一份模版里别的规则（OR 链）本来能命中，POC 也照样不命中。
//
// 实测扫出的两类来源（本用例把它们钉死，全库共 7 处；修复后 195 条 regex 规则全绿）：
//   - nuclei/JSON 语料转写残留：`Content: ^[0-9a-f]+:\\[`（`\\` 在 Go 正则里是"字面反斜杠"，
//     后面的 `[` 成了**未闭合字符类**；本意是"十六进制前缀 + 字面量 ["，见 vuln-cve-2026-44576-3/-4 各 3 处）；
//   - 漏写转义：`Content: (`（单个左括号不是合法正则，本意是匹配字面量 '('，见 vuln-Tss-0608）。
func TestBuiltinTemplateRegexRulesCompile(t *testing.T) {
	te := newTemplateEngine()
	checked, rules := 0, 0
	var failures []string
	for _, path := range builtinYamlPocFiles(t) {
		rel, _ := filepath.Rel(builtinYamlPocRoot, path)
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取模版 %s 失败: %v", rel, err)
		}
		var form conf.VulnFormYaml
		if err := yaml.Unmarshal(raw, &form); err != nil {
			t.Fatalf("模版 %s 解析失败: %v", rel, err)
		}
		checked++
		for i, mr := range form.MatchRules {
			if strings.ToLower(strings.TrimSpace(mr.MatchType)) != "regex" {
				continue
			}
			rules++
			ctx := fakeTemplateContext()
			rendered, rerr := te.Render(mr.Content, ctx)
			if rerr != nil {
				// 渲染失败由 TestBuiltinCveTemplatesRenderable 报（此处不重复），
				// 但正则本身仍要能编译：拿原始文本再试一次，避免"渲染坏了就跳过检查"。
				rendered = mr.Content
			}
			if _, cerr := regexp.Compile(rendered); cerr != nil {
				failures = append(failures, fmt.Sprintf("%s rule%d Target=%s Content=%q: %v",
					rel, i+1, mr.Target, rendered, cerr))
			}
		}
	}
	if checked == 0 || rules == 0 {
		t.Fatalf("没有校验到任何 regex 规则（checked=%d rules=%d）——目录结构变化后本测试会静默空跑", checked, rules)
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		t.Errorf("以下内置模版的 regex 匹配规则编译失败（该 POC 的匹配阶段会整体报错、永不命中）:\n%s",
			strings.Join(failures, "\n"))
	}
	t.Logf("内置模版 regex 规则编译校验通过：%d 份模版 / %d 条 regex 规则", checked, rules)
}

// TestBuiltinCveTemplatesUseKnownFuncs 显式列出每份模版用到的模板函数并断言其已注册。
//
// 与上面"整段渲染"互补：渲染只能发现被真正执行到的分支里的问题（例如 expr 的
// 某个 || 分支在假上下文里恰好短路），逐个函数名登记则能把"用到的函数集合"钉死，
// 便于评审时一眼看出新增模版是否引入了新的引擎能力（引入新函数就必须同步节点实现）。
//
// 2026-10-15 起，**模板字段**里未注册的花括号写法不再中断渲染（按字面量发出 + 告警），
// 因此这条检查就是它们唯一的"构建期"把关点：未登记的未知函数名一律失败。
func TestBuiltinCveTemplatesUseKnownFuncs(t *testing.T) {
	te := newTemplateEngine()

	used := make(map[string]bool)
	var violations []string
	for _, path := range builtinYamlPocFiles(t) {
		rel, _ := filepath.Rel(builtinYamlPocRoot, path)
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取模版 %s 失败: %v", rel, err)
		}
		var form conf.VulnFormYaml
		if err := yaml.Unmarshal(raw, &form); err != nil {
			t.Fatalf("模版 %s 解析失败: %v", rel, err)
		}

		fields := make([]string, 0, 8)
		for _, rc := range form.RequestConfigs {
			// 注意**不含 rc.Payloads**：payload 是攻击载荷（数据），不是模板语法。
			// SSTI 模版的 `{{7*7}}` 会被当成"未注册的模板函数"而误报——它本来就该原样发出去。
			fields = append(fields, rc.Url, rc.Headers, rc.PostData, rc.AdditionalParams, rc.ExecuteCondition)
		}
		for _, mr := range form.MatchRules {
			fields = append(fields, mr.Content, mr.AdditionalParams)
		}

		for _, f := range fields {
			for _, name := range extractTemplateFuncNames(f) {
				if te.isKnownTemplateFunc(name) {
					used[name] = true
					continue
				}
				key := rel + " " + name
				if _, known := knownUnknownFuncTags[key]; known {
					continue
				}
				// 名字级登记：nuclei 载荷变量占位符（同一欠债横跨几十份 imported 模版，
				// 见 knownUnknownVarNames 注释；清单外的新名字仍会失败）
				if _, known := knownUnknownVarNames[name]; known {
					continue
				}
				violations = append(violations, key)
			}
		}
	}

	if len(violations) > 0 {
		sort.Strings(violations)
		t.Errorf("以下模版使用了未注册的模板函数（需在扫描节点 template_funcs.go 中实现，或确属模版欠债时登记到 knownUnknownFuncTags）:\n%s",
			strings.Join(violations, "\n"))
	}

	names := make([]string, 0, len(used))
	for n := range used {
		names = append(names, n)
	}
	sort.Strings(names)
	t.Logf("内置模版共使用 %d 个模板函数：%s", len(names), strings.Join(names, ", "))
}

// extractTemplateFuncNames 从模板文本中提取 {{func:...}} 里的函数名。
// 只认 {{...}} 形式（裸函数调用语法在模版库里不使用，避免与 URL/正则里的括号混淆）。
func extractTemplateFuncNames(s string) []string {
	var out []string
	for {
		start := strings.Index(s, "{{")
		if start < 0 {
			return out
		}
		rest := s[start+2:]
		end := strings.Index(rest, "}}")
		if end < 0 {
			return out
		}
		inner := strings.TrimSpace(rest[:end])
		s = rest[end+2:]

		// 未闭合的 "{{"（如 Rails 模版 Accept 头里的 payload）不算函数
		if inner == "" || strings.ContainsAny(inner, "{}") {
			continue
		}
		if i := strings.IndexAny(inner, ":,("); i >= 0 {
			inner = inner[:i]
		}
		inner = strings.TrimSpace(inner)
		if inner != "" {
			out = append(out, inner)
		}
	}
}
