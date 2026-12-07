package nodelog

// inventory.go —— 本地日志文件清单 / 快照读取 / 哈希 / 级别归并（四端共用）
//
// 各端（控制器、扫描节点、AiAgent、GUI 的 TS 侧另写镜像）都用这套逻辑回答"我有哪些日志文件"、
// "把某天的内容给我"、"删之前先校验哈希"。

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// fileNameRegex 日志文件名契约：`<端>-<种类>-<日期>.log`
//
// 例：ctl-system-2026-09-21.log / scan-audit-2026-09-21.log
// 端标识与种类都用白名单钉死，避免把别的文件（如 task-xxx.log）误当系统日志收走。
//
// 2026-10-13 扩展（**可选**的节点标识后缀）：控制器把收集到的文件落盘时会加节点标识，
// 形如 `scan-system-2026-10-12.a1b2c3d4.log` —— 同一端的多台机器文件名完全一样
// （都叫 `scan-system-<日期>.log`），用户明确要求"各节点在文件名上打标识"：
// 下载解压/平铺查看时不必依赖目录层级也能一眼看出是哪台机器来的。
// 后缀放在扩展名前（`.` 分隔）而不是用 `-` 追加，是为了让 `<端>-<种类>-<日期>` 三段
// 在两种形态下都能被同一份正则解析（各端本机文件名不带后缀，向后兼容）。
var fileNameRegex = regexp.MustCompile(`^(ctl|scan|aiagent|gui)-(system|audit|crash)-(\d{4}-\d{2}-\d{2})(?:\.([A-Za-z0-9]{1,16}))?\.log$`)

// ParseLogFileName 解析日志文件名；不是本约定的文件返回 ok=false。
func ParseLogFileName(name string) (end, kind, date string, ok bool) {
	m := fileNameRegex.FindStringSubmatch(name)
	if m == nil {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

// ParseLogRelPath 解析**相对日志目录**的日志文件名（清单 ListLocalLogFiles 的 Name 口径：
// 相对路径，子目录文件带一层 `system/` 前缀）。
//
// 返回 base = 去掉子目录前缀的**纯文件名**（落盘/索引/展示用它），end/kind/date 同
// ParseLogFileName。带 `..` 穿越、绝对路径、超过一层子目录的一律 ok=false——
// 这个名字会参与拼接落盘/删除路径，必须按不可信输入处理。
//
// 为什么必须有它（2026-11-12 用户报障：扫描节点 log/system/ 的系统日志永远收集不到）：
// 节点 NodeLogRead 返回的 Name 带 `system/` 前缀，控制器落盘前的白名单校验
// （ParseLogFileName）只认裸文件名 ⇒ 带前缀的文件**全部被判非法静默丢弃**——
// 清单里有、读取有、偏偏在最后落盘那一步被扔掉；删除侧（NodeLogDelete）同病：
// 带前缀的名字过不了校验 ⇒ system/ 下的文件**永远删不掉**（收集→重收死循环）。
func ParseLogRelPath(name string) (base, end, kind, date string, ok bool) {
	name = filepath.Clean(strings.TrimSpace(name))
	if name == "" || name == "." || filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
		return "", "", "", "", false
	}
	base = filepath.Base(name)
	end, kind, date, ok = ParseLogFileName(base)
	if !ok {
		return "", "", "", "", false
	}
	// 子目录深度 ≤ 1（与 ListLocalLogFiles 的枚举口径一致；Clean 已把内部 .. 折叠，
	// 以 .. 开头的名字在上面被拒）
	if dir := filepath.ToSlash(filepath.Dir(name)); dir != "." && strings.Contains(dir, "/") {
		return "", "", "", "", false
	}
	return base, end, kind, date, true
}

// NodeMark 由节点 UUID 生成**文件名里的节点标识**（最多 8 位，仅字母数字）。
//
// 取 UUID 里的字母数字（去掉 `-` 等分隔符，如 `GUI-a6e7a5aa` → `GUIa6e7a5aa`）后截前 8 位；
// 更短时原样返回（宁可短也不补假字符——标识只用于人眼分辨，不是主键）。
func NodeMark(nodeUUID string) string {
	var b strings.Builder
	b.Grow(len(nodeUUID))
	for _, r := range nodeUUID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > 8 {
		s = s[:8]
	}
	return s
}

// StoredLogName 控制器收集落盘时使用的文件名：原名 + `.节点标识`（见 fileNameRegex 注释）。
//
// 各端本地文件名**不变**（节点侧读/删都按本机原名），只有控制器侧副本带标识；
// 因此"按名字删对端文件"时用的永远是原名（DeleteItem.Name 取自清单里的 Name）。
// 非约定文件名**原样返回**：不归我们管的文件（task-* 等）不该被改成"看起来像日志"的名字。
func StoredLogName(name, nodeUUID string) string {
	mark := NodeMark(nodeUUID)
	end, kind, date, ok := ParseLogFileName(name)
	if mark == "" || !ok {
		return name
	}
	// 已是带标识形态（重复写盘/重算路径）时先归一成原名，避免叠成 `...a1b2.c3d4.log`
	return end + "-" + kind + "-" + date + "." + mark + ".log"
}

// ListLocalLogFiles 枚举目录下符合命名约定的日志文件（系统日志 + 审计日志 + 崩溃日志）。
//
//   - dir 传各端自己的日志目录（如 `<运行目录>/log`）；
//   - **同时枚举一层子目录**（2026-09-25 修复）：扫描节点/AiAgent 的系统日志落在这层的
//     `system/` 子目录里（如 `log/system/scan-system-<日期>.log`），此前只枚举本层导致
//     两端的系统日志永远收集不到；子目录深度限定一层，`task/` 下的任务日志文件名
//     （`<端>-task-…`）不匹配契约正则，天然被过滤，不会误收；
//   - 返回按 (日期升序, 端, 种类) 排序，便于稳定比对与展示；
//   - 只做一次 Stat 拿大小，**不算哈希**（清单阶段要轻；哈希在读取阶段算）。
//
// 返回的 Name 是**相对 dir 的路径**（子目录文件带 `子目录/` 前缀），读取方拼 dir 即得全路径；
// 同机多端共享运行目录时可能看到别的端的文件，由文件名里的端标识区分，属正常现象。
func ListLocalLogFiles(dir string) []FileInfo {
	type found struct {
		rel  string
		size int64
	}
	var founds []found
	walk := func(base string, relPrefix string) {
		entries, err := os.ReadDir(base)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			fi, ferr := e.Info()
			if ferr != nil {
				continue
			}
			founds = append(founds, found{rel: relPrefix + e.Name(), size: fi.Size()})
		}
	}
	walk(dir, "")
	// 一层子目录（system/ 等）：只有存在该目录时才有开销
	subs, err := os.ReadDir(dir)
	if err == nil {
		for _, sub := range subs {
			if !sub.IsDir() {
				continue
			}
			walk(filepath.Join(dir, sub.Name()), sub.Name()+"/")
		}
	}
	out := make([]FileInfo, 0, len(founds))
	for _, f := range founds {
		// 2026-11-12 修复（用户报障：扫描节点 log/system/ 的系统日志永远收集不到——
		// 本函数 2026-09-25 加了子目录遍历，但随后用**相对路径**过文件名正则：
		// `system/scan-system-….log` 永不匹配裸名契约 ⇒ 子目录文件在清单阶段就被丢弃，
		// "遍历到了却永远列不出来"。此处按**裸名**解析契约、Name 保留相对路径
		// （读取/删除按相对路径拼 dir；落盘/索引用 ParseLogRelPath 的裸名口径）。
		_, end, kind, date, ok := ParseLogRelPath(f.rel)
		if !ok {
			continue
		}
		out = append(out, FileInfo{
			End:  end,
			Kind: kind,
			Date: date,
			Name: f.rel,
			Size: f.size,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		if out[i].End != out[j].End {
			return out[i].End < out[j].End
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

// FilterFiles 按日期/种类过滤（Dates/Kinds 为空表示不过滤）。供 ReadRequest 使用。
func FilterFiles(files []FileInfo, dates, kinds []string) []FileInfo {
	if len(dates) == 0 && len(kinds) == 0 {
		return files
	}
	dateSet := make(map[string]bool, len(dates))
	for _, d := range dates {
		if d = strings.TrimSpace(d); d != "" {
			dateSet[d] = true
		}
	}
	kindSet := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		if k = strings.TrimSpace(k); k != "" {
			kindSet[k] = true
		}
	}
	out := make([]FileInfo, 0, len(files))
	for _, f := range files {
		if len(dateSet) > 0 && !dateSet[f.Date] {
			continue
		}
		if len(kindSet) > 0 && !kindSet[f.Kind] {
			continue
		}
		out = append(out, f)
	}
	return out
}

// Snapshot 读取日志文件**全部**内容。
//
// 为什么强调"全部/快照"：当天日志正被本进程**追加写**（句柄一直开着），直接拷贝文件在某些
// 平台上可能失败或只拿到半截。这里的做法是**按需重新打开读全文**（Go 在 Windows 上以
// `FILE_SHARE_READ|WRITE|DELETE` 打开，读一个正被追加写的文件是安全的），调用方在此之前
// 应先 Flush 自己的日志队列（见各端 `FlushLogs`），否则队列里未落盘的行不在快照里。
//
// 注意：当天文件的快照天然是"某一时刻"的内容，之后还会增长 —— 这正是"当天日志只能在下载时
// 临时收集、且**不允许据此删除**（哈希必然变化）"的原因。
func Snapshot(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// HashBytes 内容 SHA-256（hex）
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashFile 文件内容 SHA-256（hex）。用于"删除前校验一致"。
func HashFile(path string) (string, error) {
	data, err := Snapshot(path)
	if err != nil {
		return "", err
	}
	return HashBytes(data), nil
}

// ============================================================================
// 级别归并（供 GUI 列表的"级别"列显示有意义的值）
// ============================================================================

// 日志级别（由轻到重），与四端日志行里的 `[ERROR]` 等标签对应
const (
	LevelEmpty   = "EMPTY"
	LevelDebug   = "DEBUG"
	LevelInfo    = "INFO"
	LevelWarn    = "WARN"
	LevelError   = "ERROR"
	levelUnknown = "UNKNOWN"
)

// levelRank 数值越大越严重（用于取"最严重"）
func levelRank(level string) int {
	switch level {
	case LevelError:
		return 4
	case LevelWarn:
		return 3
	case LevelInfo:
		return 2
	case LevelDebug:
		return 1
	default:
		return 0
	}
}

// DetectLevel 从日志全文里推断最严重级别。
//
// 为什么这么算：收集时顺手扫一遍（内容已经在手里，成本可忽略），GUI 列表就能显示
// "这天有没有报错"，而不是显示一个恒定值。
// 识别四端共有的行格式 `[ERROR]` / `[WARN]` / `[INFO]` / `[DEBUG]`（大小写不敏感）。
func DetectLevel(data []byte) string {
	if len(data) == 0 {
		return LevelEmpty
	}
	text := strings.ToUpper(string(data))
	worst := levelUnknown
	for _, lv := range []string{LevelError, LevelWarn, LevelInfo, LevelDebug} {
		if strings.Contains(text, "["+lv) {
			if levelRank(lv) > levelRank(worst) {
				worst = lv
			}
		}
	}
	return worst
}

// MergeLevel 归并两个级别，取更严重的那个（空/未知不覆盖已有值）。
func MergeLevel(a, b string) string {
	if levelRank(b) > levelRank(a) {
		return b
	}
	if a == "" {
		return b
	}
	return a
}

// ============================================================================
// 存储布局（控制器侧）：log/NodeLog/<日期>/<文件>
// ============================================================================

// ============================================================================
// 存储布局（控制器侧）
// ============================================================================
//
//	log/NodeLog/system/<日期>/<节点UUID>/<文件名>   系统日志（按天，可主动收集/收集后可删）
//	log/NodeLog/system/<日期>/index.json            该天系统日志的索引（清单+级别+收集时间）
//	log/NodeLog/Task/<日期>/<TaskIde>/<runKey>.log  任务日志（完成即上报，只增不改）
//	log/NodeLog/Task/<日期>/<TaskIde>/<runKey>.json 该次扫描的元信息（列表直接枚举它）
//	log/NodeLog/temp/                               当天系统日志下载用的临时目录
//
// 为什么系统日志要单独一层 `system/`：任务日志与系统日志的**生命周期完全不同**
// （前者"完成即上报、只增不改"，后者"按天收集、收集后可删"），混在同一层目录里
// 既难清理也容易误删。任务日志按 `<日期>/<TaskIde>/` 分层，同一天多次扫描靠 `runKey` 区分。

// SystemRoot 系统日志根目录
func SystemRoot(root string) string { return filepath.Join(root, "system") }

// TaskRoot 任务日志根目录
func TaskRoot(root string) string { return filepath.Join(root, "Task") }

// SystemDayDir 控制器某天的系统日志目录
func SystemDayDir(root, date string) string {
	return filepath.Join(SystemRoot(root), date)
}

// TaskDayDir 控制器某天的任务日志目录（下面按 TaskIde 再分一层）
func TaskDayDir(root, date string) string {
	return filepath.Join(TaskRoot(root), date)
}

// TaskDir 某天某任务的目录。
//
// **注意 root 传的是 `log/NodeLog` 根**（不是 Task 根）：`TaskRoot`/`TaskDayDir`/`TaskDir`
// 三者都会自己补上 `Task` 那一层，传 Task 根会拼出 `Task/Task/...`（2026-09-22 实测踩过）。
func TaskDir(root, date, taskIde string) string {
	return filepath.Join(TaskDayDir(root, date), safePathSegment(taskIde))
}

// TaskRunKey 生成一次扫描的唯一键：`<端>-<开始时间>`。
//
// 为什么需要：同一天同一任务可能被发起多次扫描，只用 TaskIde 会互相覆盖。
// 开始时间取不到时用上报时间兜底（仍能区分同一天的多次）。
func TaskRunKey(end, startTime string) string {
	key := strings.TrimSpace(startTime)
	key = strings.NewReplacer(":", "", "-", "", " ", "-").Replace(key)
	if key == "" {
		key = time.Now().Format("20060102-150405")
	}
	return safePathSegment(end + "-" + key)
}

// safePathSegment 路径片段安全化（任务号来自控制器下发，仍按不可信处理防穿越）
func safePathSegment(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if v := strings.Trim(b.String(), "."); v != "" {
		return v
	}
	return "invalid"
}

// DayDir 控制器某天的收集目录（**已废弃**：系统日志改用 SystemDayDir，
// 保留此函数只为兼容旧调用点，新代码不要用）

// TempDir 当天日志的临时收集目录（收集前会被清空）
func TempDir(root string) string {
	return filepath.Join(root, "temp")
}

// ============================================================================
// 打包（控制器把某天的日志打成 zip 下发给 GUI）
// ============================================================================

// BuildZip 把"zip 内路径 → 内容"打成 zip 字节。
//
// 用 zip 而不是 tar.gz：Windows 资源管理器原生能打开 zip（用户拿到就能看），
// 而 tar.gz 需要额外工具；日志都是文本，压缩率差异不大。
func BuildZip(entries map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	// 排序键，保证同样输入产出稳定顺序（便于人工核对与测试）
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write(entries[name]); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
