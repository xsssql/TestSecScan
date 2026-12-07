package engine

// models.go —— 主流框架的 AST 原生 Source/Sink/Sanitizer 模型（2026-09-14）
//
// 与"文本签名"的本质区别：这里的声明交给 dataflow 引擎在 **AST** 上求值——
// 源按表达式路径（req.query）或正则（@RequestParam 这类注解）匹配，命中即成为污点起点；
// 汇按被调路径/正则匹配具体调用；净化器命中即截断该路径。
// 覆盖：Spring/Struts、Laravel/ThinkPHP/Symfony/Yii、Django/Flask/FastAPI/Tornado、
// Express/Koa/Nest、Gin/Echo/Beego/net-http/Fiber、ASP.NET、Rails。

import (
	"regexp"

	"github.com/AiAgent/aiAgent/codeaudit/dataflow"
)

// jsLangs js-ts 展开（javascript/typescript/tsx 三种具体语言）
var jsLangs = map[string]bool{"javascript": true, "typescript": true, "tsx": true}

func langs(l ...string) map[string]bool {
	m := make(map[string]bool, len(l))
	for _, x := range l {
		m[x] = true
	}
	return m
}

// re 编译正则（失败返回 nil；该声明的正则形态失效但不会影响其它声明）
func re(pat string) *regexp.Regexp {
	r, err := regexp.Compile(pat)
	if err != nil {
		return nil
	}
	return r
}

// FrameworkSources 框架入口（污染源）模型
func FrameworkSources() []dataflow.Source {
	out := []dataflow.Source{
		// ---- Java：Spring / Struts 注解与请求对象 ----
		{Langs: langs("java"), Path: `@RequestParam|@PathVariable|@RequestBody|@RequestHeader|@CookieValue`, Re: re(`@RequestParam|@PathVariable|@RequestBody|@RequestHeader|@CookieValue`)},
		{Langs: langs("java"), Path: `request\.getParameter|request\.getHeader|request\.getQueryString|request\.getCookies`, Re: re(`request\.getParameter|request\.getHeader|request\.getQueryString|request\.getCookies`)},
		// ---- PHP：Laravel / ThinkPHP / Symfony / Yii ----
		{Langs: langs("php"), Path: `Input::get|Input::all|request\(\)->input|request\(\)->get|request\(\)->all|\$request->input|\$request->get|\$request->all`, Re: re(`Input::get|Input::all|request\(\)->input|request\(\)->get|request\(\)->all|[$]request->input|[$]request->get|[$]request->all`)},
		{Langs: langs("php"), Path: `\binput\s*\(|Request::param|Request::get|Request::post`, Re: re(`\binput\s*\(|Request::param|Request::get|Request::post`)},
		{Langs: langs("php"), Path: `\$request->query->get|\$request->request->get|\$request->getContent`, Re: re(`[$]request->query->get|[$]request->request->get|[$]request->getContent`)},
		// ---- Python：Django / Flask / FastAPI / Tornado ----
		{Langs: langs("python"), Path: `request.GET|request.POST|request.body|request.data|request.COOKIES`, Re: re(`request\.(GET|POST|body|data|COOKIES|META)`)},
		{Langs: langs("python"), Path: `request.args|request.form|request.values|request.json|request.get_json`, Re: re(`request\.(args|form|values|json|get_json|cookies)`)},
		{Langs: langs("python"), Path: `Query\(|Body\(|Path\(|Header\(|Cookie\(`, Re: re(`\b(Query|Body|Path|Header|Cookie)\s*\(`)},
		{Langs: langs("python"), Path: `self.get_argument|self.get_body_argument`, Re: re(`self\.get_argument|self\.get_body_argument`)},
		// ---- JS/TS：Express / Koa / Nest ----
		{Langs: jsLangs, Path: `req.query|req.body|req.params|req.headers`, Re: re(`\b(req|request)\.(query|body|params|headers)`)},
		{Langs: jsLangs, Path: `ctx.query|ctx.request.body|ctx.params`, Re: re(`ctx\.(query|params|request\.body)`)},
		{Langs: jsLangs, Path: `@Query\(|@Body\(|@Param\(|@Headers\(`, Re: re(`@(Query|Body|Param|Headers)\s*\(`)},
		// ---- Go：Gin / Echo / Beego / net-http / Fiber ----
		{Langs: langs("go"), Path: `c.Query|c.Param|c.PostForm|c.GetHeader|c.DefaultQuery`, Re: re(`c\.(Query|Param|PostForm|GetHeader|DefaultQuery)\s*\(`)},
		{Langs: langs("go"), Path: `c.QueryParam|c.FormValue`, Re: re(`c\.(QueryParam|FormValue)\s*\(`)},
		{Langs: langs("go"), Path: `this.GetString|this.GetInt|this.Input`, Re: re(`this\.(GetString|GetInt|Input)\s*\(`)},
		{Langs: langs("go"), Path: `r.URL.Query|r.FormValue|r.PostFormValue|r.Header.Get`, Re: re(`r\.(URL\.Query|FormValue|PostFormValue|Header\.Get)\s*\(?`)},
		// ---- C#：ASP.NET ----
		{Langs: langs("csharp"), Path: `Request.QueryString|Request.Form|Request.Query|Request.Headers`, Re: re(`Request\.(QueryString|Form|Query|Headers)`)},
		{Langs: langs("csharp"), Path: `\[FromQuery\]|\[FromBody\]|\[FromRoute\]|\[FromHeader\]`, Re: re(`\[From(Query|Body|Route|Header)\]`)},
		// ---- Ruby：Rails ----
		{Langs: langs("ruby"), Path: `params|request.parameters|request.query_parameters`, Re: re(`\bparams\b|request\.(parameters|query_parameters)`)},
	}
	return out
}

// FrameworkSinks 高置信危险点（与规则库互补：规则库面更广，这里语义更准）
func FrameworkSinks() []dataflow.Sink {
	out := []dataflow.Sink{
		// Java
		{Langs: langs("java"), Path: `Runtime.getRuntime.exec`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-java-runtime-exec"},
		{Langs: langs("java"), Path: `ProcessBuilder`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-java-processbuilder"},
		{Langs: langs("java"), Path: `Statement.execute`, ArgIndex: -1, RiskLevel: 4, Name: "SQL注入", RuleIde: "ast-java-stmt-exec"},
		{Langs: langs("java"), Path: `Statement.executeQuery`, ArgIndex: -1, RiskLevel: 4, Name: "SQL注入", RuleIde: "ast-java-stmt-query"},
		// PHP
		{Langs: langs("php"), Path: `include`, ArgIndex: -1, RiskLevel: 4, Name: "路径遍历", RuleIde: "ast-php-include"},
		{Langs: langs("php"), Path: `include_once`, ArgIndex: -1, RiskLevel: 4, Name: "路径遍历", RuleIde: "ast-php-include-once"},
		{Langs: langs("php"), Path: `require`, ArgIndex: -1, RiskLevel: 4, Name: "路径遍历", RuleIde: "ast-php-require"},
		{Langs: langs("php"), Path: `require_once`, ArgIndex: -1, RiskLevel: 4, Name: "路径遍历", RuleIde: "ast-php-require-once"},
		{Langs: langs("php"), Path: `system`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-php-system"},
		{Langs: langs("php"), Path: `exec`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-php-exec"},
		{Langs: langs("php"), Path: `shell_exec`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-php-shell-exec"},
		{Langs: langs("php"), Path: `mysqli_query`, ArgIndex: -1, RiskLevel: 4, Name: "SQL注入", RuleIde: "ast-php-mysqli-query"},
		{Langs: langs("php"), Path: `unserialize`, ArgIndex: -1, RiskLevel: 4, Name: "反序列化", RuleIde: "ast-php-unserialize"},
		// Python
		{Langs: langs("python"), Path: `os.system`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-py-os-system"},
		{Langs: langs("python"), Path: `subprocess`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-py-subprocess"},
		{Langs: langs("python"), Path: `eval`, ArgIndex: -1, RiskLevel: 4, Name: "代码执行", RuleIde: "ast-py-eval"},
		{Langs: langs("python"), Path: `pickle.loads`, ArgIndex: -1, RiskLevel: 4, Name: "反序列化", RuleIde: "ast-py-pickle-loads"},
		// JS/TS
		{Langs: jsLangs, Path: `child_process`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-js-child-process"},
		{Langs: jsLangs, Path: `eval`, ArgIndex: -1, RiskLevel: 4, Name: "代码执行", RuleIde: "ast-js-eval"},
		// Go
		{Langs: langs("go"), Path: `exec.Command`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-go-exec-command"},
		{Langs: langs("go"), Path: `db.Query`, ArgIndex: -1, RiskLevel: 4, Name: "SQL注入", RuleIde: "ast-go-db-query"},
		{Langs: langs("go"), Path: `db.Exec`, ArgIndex: -1, RiskLevel: 4, Name: "SQL注入", RuleIde: "ast-go-db-exec"},
		// C#
		{Langs: langs("csharp"), Path: `Process.Start`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-cs-process-start"},
		{Langs: langs("csharp"), Path: `BinaryFormatter.Deserialize`, ArgIndex: -1, RiskLevel: 4, Name: "反序列化", RuleIde: "ast-cs-binaryformatter"},
		// C/C++
		{Langs: langs("c", "cpp"), Path: `system`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-c-system"},
		{Langs: langs("c", "cpp"), Path: `strcpy`, ArgIndex: -1, RiskLevel: 3, Name: "缓冲区溢出", RuleIde: "ast-c-strcpy"},
		// Ruby
		{Langs: langs("ruby"), Path: `system`, ArgIndex: -1, RiskLevel: 4, Name: "命令执行", RuleIde: "ast-rb-system"},
		{Langs: langs("ruby"), Path: `YAML.load`, ArgIndex: -1, RiskLevel: 4, Name: "反序列化", RuleIde: "ast-rb-yaml-load"},
	}
	return out
}

// FrameworkSanitizers 常见净化函数
func FrameworkSanitizers() []dataflow.Sanitizer {
	return []dataflow.Sanitizer{
		{Langs: langs("php"), Path: `escapeshellarg`, Exact: true},
		{Langs: langs("php"), Path: `escapeshellcmd`, Exact: true},
		{Langs: langs("php"), Path: `htmlspecialchars`, Exact: true},
		{Langs: langs("php"), Path: `intval`, Exact: true},
		{Langs: langs("php"), Path: `mysqli_real_escape_string`, Exact: true},
		{Langs: langs("python"), Path: `shlex.quote`, Exact: true},
		{Langs: langs("python"), Path: `html.escape`, Exact: true},
		{Langs: langs("python"), Path: `markupsafe.escape`, Exact: true},
		{Langs: jsLangs, Path: `escapeHtml`, Exact: true},
		{Langs: langs("java"), Path: `ESAPI.encoder`, Exact: false},
		{Langs: langs("go"), Path: `template.HTMLEscapeString`, Exact: true},
	}
}
