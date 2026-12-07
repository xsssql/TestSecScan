//go:build windows

package clilang

// detect_windows.go —— Windows 系统语言探测（2026-11-04 新增）
//
// 优先 GetUserDefaultLocaleName（返回 zh-CN / en-US 这类 BCP-47），失败再退回
// GetUserDefaultUILanguage 的主语言 ID。两者都失败才看 LANG/LC_ALL 环境变量
// （部分 CI/容器会设置，桌面 Windows 通常没有）。
//
// 为什么用 x/sys/windows 的 NewLazySystemDLL：控制器/扫描节点/AiAgent 都保持纯 Go、
// 可交叉编译；lazy 绑定只在真正调用时才解析 DLL，不会增加包初始化开销。

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32CLILang              = windows.NewLazySystemDLL("kernel32.dll")
	procGetUserDefaultLocaleName = kernel32CLILang.NewProc("GetUserDefaultLocaleName")
	procGetUserDefaultUILanguage = kernel32CLILang.NewProc("GetUserDefaultUILanguage")
	procSetConsoleOutputCP       = kernel32CLILang.NewProc("SetConsoleOutputCP")
	procSetConsoleCP             = kernel32CLILang.NewProc("SetConsoleCP")
)

// detectSystemLocale 返回 Windows 用户默认语言（如 zh-CN / en-US）。
func detectSystemLocale() string {
	// LOCALE_NAME_MAX_LENGTH = 85
	buf := make([]uint16, 85)
	if r, _, _ := procGetUserDefaultLocaleName.Call(
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
	); r != 0 {
		if s := windows.UTF16ToString(buf); s != "" {
			return s
		}
	}
	if r, _, _ := procGetUserDefaultUILanguage.Call(); r != 0 {
		// LANGID 低 10 位是主语言 ID：0x04=中文，0x09=英文
		switch uint16(r) & 0x03ff {
		case 0x04:
			return "zh-CN"
		case 0x09:
			return "en-US"
		}
	}
	return firstEnvLocale()
}

// SetupConsoleUTF8 把 Windows 控制台输入/输出代码页切到 UTF-8（65001）。
//
// 不切的话，cmd.exe 默认代码页 936（GBK）会把 Go 输出的 UTF-8 中文显示成乱码。
// 扫描节点/AiAgent 早已在 AttachConsoleOutput 里做过同样的事；控制器此前没有，
// 这次命令行本地化必须补上。非 Windows 平台为空实现。
func SetupConsoleUTF8() {
	_, _, _ = procSetConsoleOutputCP.Call(65001)
	_, _, _ = procSetConsoleCP.Call(65001)
}
