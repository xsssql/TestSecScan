package aiAgent

// ============================================================================
// framework_sources —— 主流 Web 框架污染源签名库（2026-09-14 新增）
// ============================================================================
// 定位：代码审计粗筛的污点分析（taintflow.go）此前只认规则里配置的 TaintSource
// （如 PHP 的 $_GET、Java 的 request.getParameter），框架封装的取值入口（Laravel 的
// Input::get、Spring 的 @RequestParam、Express 的 req.query、Gin 的 c.Query 等）
// 不在规则里 → 框架项目的污点链常常"断在入口"。
//
// 做法：按"语言 → 框架标记 → 污染源签名"表驱动；只有当文件里出现该框架的标记
// （import / require / 注解 / 特征符号）时才启用对应签名，避免无关文件全量扫描带来的
// 误报与开销。签名只覆盖**入口取值**，sink 仍由规则库负责。
//
// 注意：这不是真实调用图/跨框架语义解析，只按文本特征近似（与 taintflow.go 的既有
// 边界一致）；标记命中即视为该框架，理论上存在极小概率的误判。
// ============================================================================

import (
	"regexp"
	"strings"
)

// fwRule 一组框架污染源：marker 命中文件内容即启用 patterns
type fwRule struct {
	marker   *regexp.Regexp
	patterns []string
}

var fwReCache = map[string]*regexp.Regexp{}

// fwRe 带缓存的框架正则编译
func fwRe(key, pattern string) *regexp.Regexp {
	if re, ok := fwReCache[key]; ok {
		return re
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		re = nil
	}
	fwReCache[key] = re
	return re
}

// fwRules 语言 → 框架规则表
var fwRules = map[string][]fwRule{
	"java": {
		{
			marker: fwRe("jvm-spring-mk", `org\.springframework|@RestController|@Controller|@RequestMapping|@GetMapping|@PostMapping|@RequestBody`),
			patterns: []string{
				`@RequestParam`, `@PathVariable`, `@RequestBody`, `@RequestHeader`, `@CookieValue`,
				`request\.getParameter`, `request\.getHeader`, `request\.getQueryString`, `request\.getCookies`,
			},
		},
		{
			marker:   fwRe("jvm-struts-mk", `org\.apache\.struts|ActionForm|ActionSupport|struts\.xml`),
			patterns: []string{`getParameter\(`, `getRequest\(\)\.getParameter`},
		},
	},
	"php": {
		{
			marker:   fwRe("php-laravel-mk", `Illuminate|Laravel|laravel/framework`),
			patterns: []string{`Input::get`, `Input::all`, `request\(\)->input`, `request\(\)->get`, `request\(\)->all`, `\$request->input`, `\$request->get`, `\$request->all`},
		},
		{
			marker:   fwRe("php-think-mk", `thinkphp|ThinkPHP|think\\|think\b`),
			patterns: []string{`input\(`, `Request::param`, `Request::get`, `Request::post`},
		},
		{
			marker:   fwRe("php-symfony-mk", `Symfony|symfony/|use\s+Symfony`),
			patterns: []string{`\$request->query->get`, `\$request->request->get`, `\$request->getContent`, `\$request->headers->get`},
		},
		{
			marker:   fwRe("php-yii-mk", `Yii::|yii\\web`),
			patterns: []string{`Yii::\$app->request->get`, `Yii::\$app->request->post`, `Yii::\$app->request->getBodyParams`},
		},
	},
	"python": {
		{
			marker:   fwRe("py-django-mk", `from\s+django|import\s+django|django\.`),
			patterns: []string{`request\.GET`, `request\.POST`, `request\.body`, `request\.data`, `request\.COOKIES`, `request\.META`},
		},
		{
			marker:   fwRe("py-flask-mk", `from\s+flask|import\s+flask`),
			patterns: []string{`request\.args`, `request\.form`, `request\.values`, `request\.json`, `request\.get_json`, `request\.cookies`},
		},
		{
			marker:   fwRe("py-fastapi-mk", `from\s+fastapi|import\s+fastapi`),
			patterns: []string{`Query\(`, `Body\(`, `Path\(`, `Header\(`, `Cookie\(`},
		},
		{
			marker:   fwRe("py-tornado-mk", `tornado\.web|from\s+tornado`),
			patterns: []string{`self\.get_argument`, `self\.get_body_argument`, `self\.request\.body`},
		},
	},
	"js-ts": {
		{
			marker:   fwRe("js-express-mk", `require\(['"]express|from\s+['"]express|express\(\)`),
			patterns: []string{`req\.query`, `req\.body`, `req\.params`, `req\.headers`, `request\.query`, `request\.body`, `request\.params`},
		},
		{
			marker:   fwRe("js-koa-mk", `require\(['"]koa|from\s+['"]koa`),
			patterns: []string{`ctx\.query`, `ctx\.request\.body`, `ctx\.params`, `ctx\.headers`},
		},
		{
			marker:   fwRe("js-nest-mk", `@nestjs|nestjs/`),
			patterns: []string{`@Query\(`, `@Body\(`, `@Param\(`, `@Headers\(`},
		},
	},
	"go": {
		{
			marker:   fwRe("go-gin-mk", `gin-gonic|gin\.Context|gin\.Default\(|gin\.New\(`),
			patterns: []string{`c\.Query\(`, `c\.Param\(`, `c\.PostForm\(`, `c\.GetHeader\(`, `c\.DefaultQuery\(`},
		},
		{
			marker:   fwRe("go-echo-mk", `labstack/echo`),
			patterns: []string{`c\.QueryParam\(`, `c\.FormValue\(`, `c\.Param\(`},
		},
		{
			marker:   fwRe("go-beego-mk", `beego|astaxie`),
			patterns: []string{`this\.GetString\(`, `this\.GetInt\(`, `this\.Input\(`, `this\.Ctx\.Input`},
		},
		{
			marker:   fwRe("go-nethttp-mk", `net/http|http\.Request|http\.HandlerFunc`),
			patterns: []string{`r\.URL\.Query\(\)`, `r\.FormValue\(`, `r\.PostFormValue\(`, `r\.Header\.Get\(`},
		},
		{
			marker:   fwRe("go-fiber-mk", `gofiber/fiber`),
			patterns: []string{`c\.Query\(`, `c\.Params\(`, `c\.FormValue\(`, `c\.Get\(`},
		},
	},
	"csharp": {
		{
			marker: fwRe("cs-aspnet-mk", `Microsoft\.AspNetCore|\[ApiController\]|\[FromQuery\]|\[FromBody\]|HttpContext|System\.Web`),
			patterns: []string{
				`Request\.QueryString`, `Request\.Form`, `Request\.Query`, `Request\.Headers`,
				`\[FromQuery\]`, `\[FromBody\]`, `\[FromRoute\]`, `\[FromHeader\]`,
			},
		},
	},
	"ruby": {
		{
			marker:   fwRe("rb-rails-mk", `Rails|ActionController|ApplicationController|rails`),
			patterns: []string{`params\[`, `request\.parameters`, `request\.query_parameters`, `request\.request_parameters`},
		},
	},
}

// 框架标记检测的最大扫描窗口：标记通常在 import/头部，无需全文件扫描（大包性能）
const fwMarkerScanBytes = 200 * 1024

// frameworkSourcesFor 返回该语言下"检测到框架标记"才启用的污染源正则集合。
// lines 为文件内容按行切分（与 taintflow 的行空间一致）。无框架标记时返回 nil。
func frameworkSourcesFor(lang string, lines []string) []*regexp.Regexp {
	rules, ok := fwRules[lang]
	if !ok || len(rules) == 0 || len(lines) == 0 {
		return nil
	}
	content := strings.Join(lines, "\n")
	if len(content) > fwMarkerScanBytes {
		content = content[:fwMarkerScanBytes]
	}
	var out []*regexp.Regexp
	for _, r := range rules {
		if r.marker == nil || !r.marker.MatchString(content) {
			continue
		}
		for _, p := range r.patterns {
			if re := fwRe(lang+"\x00"+p, p); re != nil {
				out = append(out, re)
			}
		}
	}
	return out
}

// mergeTaintSources 合并两组污染源正则（去重由调用方语义决定，此处仅拼接）
func mergeTaintSources(a, b []*regexp.Regexp) []*regexp.Regexp {
	if len(b) == 0 {
		return a
	}
	out := make([]*regexp.Regexp, 0, len(a)+len(b))
	out = append(out, a...)
	out = append(out, b...)
	return out
}
