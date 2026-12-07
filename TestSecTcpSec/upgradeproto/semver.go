package upgradeproto

import (
	"errors"
	"strconv"
	"strings"
)

// ErrInvalidVersion 版本号格式非法。
var ErrInvalidVersion = errors.New("非法的版本号")

// Version 语义化版本（MAJOR[.MINOR[.PATCH]][-prerelease][+build]）。
//
// 与 GUI 侧 electron/eleMain/update/semver.ts、TestSecVulnService/internal/upgrade 为**镜像实现**：
// 两者必须对 shared/semver-vectors.json 的全部用例给出相同结果。
//
// 宽松点（有意为之，避免真机版本号被判非法）：
//   - 允许前缀 `v` / `V`
//   - 允许省略 MINOR / PATCH（按 0 补齐）
//   - 允许数字标识符带前导零
//
// 严格点（与 semver 规范一致）：
//   - 预发布段与构建段只允许 [0-9A-Za-z-]，且以 `.` 分隔的各段不得为空
type Version struct {
	Major int
	Minor int
	Patch int
	Pre   []string // 预发布标识符；空切片 = 正式版（正式版 > 任何预发布版）
	Build string   // 构建元数据；不参与比较
	raw   string
}

// String 返回解析时的原始字符串（已去首尾空白，保留 v 前缀形态）。
func (v Version) String() string { return v.raw }

// IsPrerelease 是否为预发布版本。
func (v Version) IsPrerelease() bool { return len(v.Pre) > 0 }

// ParseVersion 解析版本号。详见 Version 的宽松/严格约定。
func ParseVersion(s string) (Version, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return Version{}, ErrInvalidVersion
	}
	body := trimmed
	if body[0] == 'v' || body[0] == 'V' {
		body = body[1:]
	}
	if body == "" {
		return Version{}, ErrInvalidVersion
	}

	// 构建元数据（+ 之后，不参与比较）
	build := ""
	if i := strings.IndexByte(body, '+'); i >= 0 {
		build = body[i+1:]
		body = body[:i]
		if !validDotSeparated(build) {
			return Version{}, ErrInvalidVersion
		}
	}

	// 预发布标识（第一个 - 之后）
	core := body
	var pre []string
	if i := strings.IndexByte(body, '-'); i >= 0 {
		core = body[:i]
		preStr := body[i+1:]
		if preStr == "" {
			return Version{}, ErrInvalidVersion
		}
		for _, part := range strings.Split(preStr, ".") {
			if part == "" || !validIdentChars(part) {
				return Version{}, ErrInvalidVersion
			}
			pre = append(pre, part)
		}
	}

	// 主版本号
	segments := strings.Split(core, ".")
	if len(segments) == 0 || len(segments) > 3 {
		return Version{}, ErrInvalidVersion
	}
	nums := make([]int, 0, 3)
	for _, seg := range segments {
		if seg == "" || !isDigits(seg) {
			return Version{}, ErrInvalidVersion
		}
		n, err := strconv.Atoi(seg)
		if err != nil {
			// 极长数字串溢出：按非法处理，避免静默截断
			return Version{}, ErrInvalidVersion
		}
		nums = append(nums, n)
	}
	for len(nums) < 3 {
		nums = append(nums, 0)
	}

	return Version{
		Major: nums[0],
		Minor: nums[1],
		Patch: nums[2],
		Pre:   pre,
		Build: build,
		raw:   trimmed,
	}, nil
}

// IsValidVersion 版本号是否可解析。
func IsValidVersion(s string) bool {
	_, err := ParseVersion(s)
	return err == nil
}

// CompareVersion 比较两个已解析版本：a<b 返回 -1，a==b 返回 0，a>b 返回 1。
// 构建元数据不参与比较（与 semver 规范一致）。
func CompareVersion(a, b Version) int {
	if c := cmpInt(a.Major, b.Major); c != 0 {
		return c
	}
	if c := cmpInt(a.Minor, b.Minor); c != 0 {
		return c
	}
	if c := cmpInt(a.Patch, b.Patch); c != 0 {
		return c
	}
	return comparePre(a.Pre, b.Pre)
}

// CompareVersionStr 解析后比较字符串版本号。任一侧非法时返回 (0, false)，
// 调用方必须显式处理非法版本，不得当作「相等」使用。
func CompareVersionStr(a, b string) (int, bool) {
	va, err := ParseVersion(a)
	if err != nil {
		return 0, false
	}
	vb, err := ParseVersion(b)
	if err != nil {
		return 0, false
	}
	return CompareVersion(va, vb), true
}

// HighestVersion 返回列表中最高的合法版本号（保留其原始字符串形态）；全部非法或列表为空时返回 ""。
func HighestVersion(list []string) string {
	best := ""
	var bestV Version
	for _, s := range list {
		v, err := ParseVersion(s)
		if err != nil {
			continue
		}
		if best == "" || CompareVersion(v, bestV) > 0 {
			best, bestV = v.String(), v
		}
	}
	return best
}

// ============================================================
// 内部工具
// ============================================================

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// comparePre 比较预发布标识符列表。
// 规则：均为空=相等；空的一方更大（正式版 > 预发布版）；逐段比较后短者更小。
func comparePre(a, b []string) int {
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return 1
	case len(b) == 0:
		return -1
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if c := comparePreIdent(a[i], b[i]); c != 0 {
			return c
		}
	}
	return cmpInt(len(a), len(b))
}

// comparePreIdent 比较单个预发布标识符：纯数字按数值比较（且数值 < 非数值），否则按 ASCII 字典序。
func comparePreIdent(x, y string) int {
	xNum, yNum := isDigits(x), isDigits(y)
	switch {
	case xNum && yNum:
		return cmpNumericIdent(x, y)
	case xNum:
		return -1
	case yNum:
		return 1
	default:
		return strings.Compare(x, y)
	}
}

// cmpNumericIdent 比较两个数字串的数值大小（去前导零后比长度，再比字典序），避免整数溢出。
func cmpNumericIdent(x, y string) int {
	x = strings.TrimLeft(x, "0")
	y = strings.TrimLeft(y, "0")
	if len(x) != len(y) {
		if len(x) < len(y) {
			return -1
		}
		return 1
	}
	return strings.Compare(x, y)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// validIdentChars 校验标识符字符合法性（[0-9A-Za-z-]）。
func validIdentChars(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'z':
		case c >= 'A' && c <= 'Z':
		case c == '-':
		default:
			return false
		}
	}
	return true
}

// validDotSeparated 校验以 `.` 分隔且每段均非空、字符合法的字符串（用于构建元数据）。
func validDotSeparated(s string) bool {
	if s == "" {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if !validIdentChars(part) {
			return false
		}
	}
	return true
}
