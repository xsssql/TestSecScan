package selfpush

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"
)

// paths.go —— 文件命名约定（三端 + GUI 必须一致，GUI 侧见 electron/eleMain/selfpush/）
//
// 一个可执行文件旁边最多出现以下几种自推送文件：
//
//	<exe>                  正在运行的程序（被操作系统锁定的那个）
//	<exe>.new.part         分片接收中的半成品（推送过程中）
//	<exe>.new              已校验、待下次启动应用的完整包
//	<exe>.selfpush.json    状态记录（待应用包元数据 / 上次替换结果 / 上次失败原因）
//	<exe>.trash.<时间戳>   替换瞬间的临时名（只为让出文件名，**不是备份**，成功后立即删/下次启动清）
//	<exe>.old[.时间戳]     旧版遗留残留（2026-11-10 起不再产生，仅启动时清理）
//
// 为什么状态记录叫 .selfpush.json 而不是 .new.json：它同时承载
// 「待应用包的元数据」与「上次替换的结果/失败原因」——GUI 要读它来回答
// "为什么推了却没生效"。若按 .new.json 命名，替换成功后就没有名字可写了。

// Paths 一个可执行文件对应的全部自推送路径。
type Paths struct {
	Exe   string
	Part  string
	New   string
	State string
	Old   string
}

// PathsFor 由可执行文件路径推导全部相关路径。
func PathsFor(exe string) Paths {
	return Paths{
		Exe:   exe,
		Part:  exe + ".new.part",
		New:   exe + ".new",
		State: exe + ".selfpush.json",
		Old:   exe + ".old",
	}
}

// Meta 状态记录内容。
type Meta struct {
	Component string `json:"component"`
	Version   string `json:"version"`
	// SHA256 / Size 描述 <exe>.new（待应用）或 <exe>（已应用）—— 由 AppliedAt 是否为空区分。
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	PushedAt string `json:"pushedAt"`
	// AppliedAt 非空 = 这批包已经替换成功（此后 SHA256 指的是当前运行的文件）
	AppliedAt string `json:"appliedAt,omitempty"`
	// Error 最近一次失败原因；下次成功推送/应用时清空
	Error string `json:"error,omitempty"`
}

// SelfExePath 当前进程的可执行文件绝对路径。
//
// 为什么不用 os.Args[0]：启动方式多变（相对路径、PATH 查找、被其它程序用绝对路径拉起），
// 而 os.Executable() 是内核给出的权威路径。EvalSymlinks 是为了在 `/usr/bin/x -> /opt/x` 这类
// 部署下拿到真实文件（否则会把链接本身当成要替换的二进制）。
func SelfExePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err2 := filepath.EvalSymlinks(exe); err2 == nil && real != "" {
		exe = real
	}
	return exe, nil
}

// HashFile 流式计算文件 sha256 与大小（大文件不进内存）。
func HashFile(path string) (sha256Hex string, size int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// ReadMeta 读状态记录；不存在返回 (nil, nil)（"没有记录"不是错误）。
func ReadMeta(exe string) (*Meta, error) {
	p := PathsFor(exe)
	b, err := os.ReadFile(p.State)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var m Meta
	if err := json.Unmarshal(b, &m); err != nil {
		// 记录损坏不该让启动失败：返回空记录（调用方只看 .new 是否存在）
		return &Meta{Error: "状态记录损坏: " + err.Error()}, nil
	}
	return &m, nil
}

// writeMeta 原子写状态记录（先写临时文件再改名，避免半截 JSON）。
func writeMeta(exe string, m *Meta) error {
	p := PathsFor(exe)
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := p.State + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.State)
}

// RecordError 把失败原因写进状态记录（供 GUI/界面展示），尽量保留已有字段。
func RecordError(exe, msg string) {
	m, _ := ReadMeta(exe)
	if m == nil {
		m = &Meta{}
	}
	m.Error = msg
	_ = writeMeta(exe, m)
}

// pendingExists 待应用包是否存在。
func pendingExists(exe string) bool {
	st, err := os.Stat(PathsFor(exe).New)
	return err == nil && st.Mode().IsRegular()
}

// nowISO 统一时间格式（GUI 侧直接展示，避免两端各自格式化出现差异）。
func nowISO() string { return time.Now().Format(time.RFC3339) }
