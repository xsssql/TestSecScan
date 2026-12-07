package scanVuln

import (
	"strings"
	"time"
)

// ============================================================
// SQL 注入检测共享基础设施（2026-09-09 拆分）
// ============================================================
// 原 vuln-000001（SQL注入综合检测）拆分为四个独立特权漏洞，各自一个文件：
//   - privilegeVulnSQLiError.go  ：vuln-000009 SQL注入-报错注入
//   - privilegeVulnSQLiBoolean.go：vuln-000010 SQL注入-布尔盲注
//   - privilegeVulnSQLiUnion.go  ：vuln-000011 SQL注入-联合注入
//   - privilegeVulnSQLiTime.go   ：vuln-000012 SQL注入-时间盲注
// 本文件只保留四种检测共用的：payload 分级配置、数据库报错签名表、命中子串提取。

// sqliPayloadSet 按 ScanSeed 分级的检测配置
type sqliPayloadSet struct {
	errorPayloads []string      // 错误型注入 payload
	boolRounds    int           // 布尔盲注随机数对比轮数（每轮含字符串型+数字型两组对比）
	confirmDelay  time.Duration // 时间盲注延时复测等待时长
}

// sqliPayloadSet 根据 ScanSeed（扫描速度/深度）返回对应分级的检测配置
// ScanSeed 越大，检测的 payload 越多、扫描越慢、检出率越高。
func (s *Scanner) sqliPayloadSet() *sqliPayloadSet {
	seed := s.opt.ScanSeed
	if seed <= 0 {
		seed = 2 // 默认中等
	}

	ps := &sqliPayloadSet{confirmDelay: 10 * time.Second}
	ps.errorPayloads = sqliErrorPayloadsForSeed(seed)
	ps.boolRounds = sqliBoolRoundsForSeed(seed)

	// 追加用户在 VulnForm.RequestConfigs 中自定义的检测 payload（渲染模板后，自动去重）
	ps.errorPayloads = dedupeStrings(append(ps.errorPayloads, s.userDefinedPayloads()...))
	// 追加调用方（AI 派发内置检测）提供的 payload（2026-09-17）：
	// AI 判断"内置 payload 不够用"时补充，与内置/用户模板 payload 同一条合并链路。
	ps.errorPayloads = dedupeStrings(append(ps.errorPayloads, s.opt.ExtraPayloads...))
	return ps
}

// sqliErrorPayloadsForSeed 报错型 SQLi 的内置 payload（按扫描深度分级）。
//
// **纯函数**（不依赖 Scanner）：实际检测与"告诉 AI 内置了哪些 payload"的清单
// （BuiltinPayloadCatalog）共用同一份——否则会出现"清单说 17 条、实际只跑 4 条"这类
// 让 AI 误判"够不够用"的不一致。
func sqliErrorPayloadsForSeed(seed int64) []string {
	switch {
	case seed >= 5:
		// 穷尽模式：尽可能多的 payload
		return []string{
			"'", "\"", "1'", "1\"", "')", "1')", "\\'", "`", "''\"",
			"' AND", "1' AND", "1';", "' OR", "1' OR '1",
			"'-- -", "'#", "1'-- -",
		}
	case seed >= 3:
		return []string{
			"'", "\"", "1'", "1\"", "')", "\\'", "'-- -", "' OR '1'='1",
		}
	default:
		// 快速模式：基础 payload
		return []string{"'", "\"", "1'", "1\""}
	}
}

// sqliBoolRoundsForSeed 布尔盲注的真假对轮数（越大越准、越慢）
func sqliBoolRoundsForSeed(seed int64) int {
	if seed >= 5 {
		return 3
	}
	return 2
}

// sqlErrorSignature 一条数据库报错特征
//
// 2026-10-30 分级（用户报障：响应里出现 "db2" 就判报错注入，误报严重）：
//   - 强特征（Weak=false）：多词组合的报错报文原文（如 "db2 sql error"、"incorrect syntax near"），
//     正常页面里基本不可能原样出现，单独命中即可作为注入证据；
//   - 弱特征（Weak=true）：品牌名/通用单词（如 "db2"、"jdbc"、"sql server"、"syntax error"），
//     产品文档、连接串、前端 JS 报错里本身就可能出现，必须同时存在数据库错误上下文才算命中。
type sqlErrorSignature struct {
	Pattern string // 小写特征串（响应体按小写匹配）
	Weak    bool   // 弱特征：需要数据库错误上下文支撑
}

// sqlErrorContextTokens 弱特征必须伴随的"数据库错误上下文"词（小写）。
//
// 选词口径：只收**数据库/错误语义**的词，且不能与弱特征自身重叠——
// 上下文检查会先把弱特征从文本里抹掉（见 hasSQLContextForWeakSig），
// 否则 "sql server" 会命中自己包含的 "sql"、"syntax error" 会命中自己包含的 "error"。
// 刻意**不收** "sql"：连接串 "jdbc:mysql://…" 里的 "mysql" 含 "sql"，
// 收进来会让一个普通 JDBC 连接示例直接过闸。
var sqlErrorContextTokens = []string{
	"database", "dbms", "query", "error", "exception",
	"failed", "failure", "warning", "sqlstate", "sqlcode",
	// "near"：SQLite/PG 的 "near \"…\": syntax error" 位置提示——
	// 弱特征本身被抹掉后，就靠它区分"SQL 报错"与"前端 SyntaxError"
	"near",
}

// sqlErrorSignatures 常见数据库报错特征（大小写不敏感匹配，统一小写存储）
var sqlErrorSignatures = []sqlErrorSignature{
	// MySQL
	{Pattern: "you have an error in your sql syntax"},
	{Pattern: "sql syntax"},
	{Pattern: "unclosed quotation mark"},
	{Pattern: "unterminated quoted string"},
	{Pattern: "mysql_fetch"},
	{Pattern: "mysql_query"},
	{Pattern: "mysql_num_rows"},
	{Pattern: "mysql_result"},
	{Pattern: "supplied argument is not a valid mysql"},
	{Pattern: "warning: mysql"},
	{Pattern: "mysqli"},
	// Oracle
	{Pattern: "ora-"},
	{Pattern: "oracle error"},
	{Pattern: "oracle driver"},
	// PostgreSQL
	{Pattern: "postgresql"},
	{Pattern: "pg_query"},
	{Pattern: "pg_exec"},
	{Pattern: "pg_", Weak: true},
	{Pattern: "psql"},
	{Pattern: "syntax error at or near"}, // PG "ERROR: syntax error at or near ..."
	// H2 / HSQLDB
	{Pattern: "syntax error in sql"}, // "Syntax error in SQL statement ..."
	// SQLite
	{Pattern: "sqlite3"},
	{Pattern: "sqlite_error"},
	{Pattern: "sqlite syntax"},
	// MSSQL / ODBC / JDBC
	{Pattern: "microsoft oledb"},
	{Pattern: "microsoft jdbc"},
	{Pattern: "microsoft odbc"},
	{Pattern: "odbc sql server driver"},
	{Pattern: "sqlserver", Weak: true},
	{Pattern: "sql server", Weak: true},
	{Pattern: "incorrect syntax near"},
	{Pattern: "conversion failed when converting"},
	// DB2（2026-10-30 细化：单独 "db2" 在正常页面里就有——产品文档、连接串、静态资源名，
	// 必须命中 DB2 报错报文本身才算；裸关键字的说明见 sqlErrorSignature.Weak）
	{Pattern: "db2 sql error"},
	{Pattern: "com.ibm.db2"},
	{Pattern: "ibm data server driver"},
	{Pattern: "[db2"},
	{Pattern: "sqlcode"},
	{Pattern: "db2", Weak: true},
	// 通用
	{Pattern: "sqlstate"},
	{Pattern: "syntax error", Weak: true}, // 跨数据库（SQLite "near …: syntax error" 等），需上下文
	{Pattern: "jdbc", Weak: true},
	{Pattern: "odbc", Weak: true},
	{Pattern: "sybase", Weak: true},
	{Pattern: "invalid query"},
	{Pattern: "query failed"},
	{Pattern: "database error"},
	{Pattern: "db error"},
	{Pattern: "sqlalchemy"},
	{Pattern: "django.db.utils"},
	{Pattern: "django database"},
	{Pattern: "operationalerror"},
	{Pattern: "syntaxerror", Weak: true},
	{Pattern: "pdoexception"},
	{Pattern: "unknown column"},
}

// sqlErrorMatch 一条命中的数据库报错特征
type sqlErrorMatch struct {
	Pattern string // 命中的特征串（小写，用于与基线响应比对去重）
	Text    string // 响应原文中的实际子串（保留原大小写，供 GUI 金黄高亮）
}

// matchSQLErrorDetails 返回响应体中实际命中的数据库报错特征（含特征串与原文子串，按签名表顺序去重）
// 命中判定口径：大小写不敏感包含匹配（与拆分前 hasSQLErrorSignature 一致）+ 弱特征上下文校验。
// 返回原文子串而非签名本身：签名表统一小写，页面原文可能含大写（如 "You have an error..."），
// GUI 金黄高亮按原文子串精确匹配命中位置（关键字与响应内容逐字一致才能标上）。
func matchSQLErrorDetails(body string) []sqlErrorMatch {
	if body == "" {
		return nil
	}
	lower := strings.ToLower(body)
	var hits []sqlErrorMatch
	seen := make(map[string]bool, 8)
	for _, sig := range sqlErrorSignatures {
		if seen[sig.Pattern] {
			continue
		}
		idx := strings.Index(lower, sig.Pattern)
		if idx < 0 {
			continue
		}
		// 弱特征：只有伴随数据库错误上下文才算命中（单独 "db2"/"jdbc"/"syntax error" 不算）
		if sig.Weak && !hasSQLContextForWeakSig(lower, sig.Pattern) {
			continue
		}
		seen[sig.Pattern] = true
		hits = append(hits, sqlErrorMatch{Pattern: sig.Pattern, Text: body[idx : idx+len(sig.Pattern)]})
	}
	return hits
}

// hasSQLContextForWeakSig 判断弱特征是否被数据库错误上下文支撑。
// 先把弱特征本身从文本里抹掉再找上下文词：否则弱特征会命中自己包含的上下文词
// （"sql server"→"sql"、"syntax error"→"error"），弱特征退化成单关键字匹配。
func hasSQLContextForWeakSig(lower, pattern string) bool {
	rest := strings.ReplaceAll(lower, pattern, " ")
	for _, tok := range sqlErrorContextTokens {
		if strings.Contains(rest, tok) {
			return true
		}
	}
	return false
}

// matchSQLErrorSignatures 返回响应体中实际命中的报错特征子串（保留原文大小写，去重）。
// 兼容包装：只关心"命中哪些原文子串"的调用方使用；需要与基线比对（按特征串去重）时
// 用 matchSQLErrorDetails 取 sqlErrorMatch.Pattern。
func matchSQLErrorSignatures(body string) []string {
	details := matchSQLErrorDetails(body)
	if len(details) == 0 {
		return nil
	}
	hits := make([]string, 0, len(details))
	for _, d := range details {
		hits = appendUniqueStr(hits, d.Text)
	}
	return hits
}
