package tcpsec

import (
	"errors"
	"strings"
	"syscall"
)

// Windows 安全软件在打开/读取文件时返回的 WinError 码：
//
//	225 ERROR_VIRUS_INFECTED：文件被判为病毒/潜在 unwanted software，本次打开被拒绝；
//	226 ERROR_VIRUS_DELETED ：文件已被安全软件移入隔离区。
//
// 这里直接写常量而不引入 golang.org/x/sys/windows，避免为一个错误码扩大依赖面。
const (
	winErrorVirusInfected = syscall.Errno(225)
	winErrorVirusDeleted  = syscall.Errno(226)
)

// IsAVBlocked 判断 err 是否由安全软件拦截文件访问导致。
//
// 为什么需要单独识别：POC 模板里带 webshell/exp 载荷，安全软件会按“病毒/潜在
// unwanted software”拦截；os.ReadFile 返回的 PathError 与真正的“文件损坏 / 权限不足 /
// 解密失败”混在一起。调用方据此**保留文件**（不要当成坏模板删除），并给出“把 poc
// 目录加入白名单”的可操作提示。
func IsAVBlocked(err error) bool {
	if err == nil {
		return false
	}

	var errno syscall.Errno
	if errors.As(err, &errno) && (errno == winErrorVirusInfected || errno == winErrorVirusDeleted) {
		return true
	}

	// 兜底：个别安全软件/中间层会丢掉 WinError 码，只留下本地化文案。
	// 英文为 “... because the file contains a virus or potentially unwanted software.”，
	// 中文为 “... 因为文件包含病毒或潜在的垃圾软件。”。
	msg := strings.ToLower(err.Error())
	for _, s := range []string{
		"contains a virus",
		"potentially unwanted",
		"包含病毒",
		"潜在的垃圾软件",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}
