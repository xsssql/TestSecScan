//go:build windows

// 孤儿 WebView2 进程清理：应用崩溃/被强杀时，msedgewebview2 子进程（browser/
// renderer）可能成为孤儿继续存活，占着用户数据目录的锁 ⇒ 下次启动
// CreateCoreWebView2Controller 报 0x800700AA "The requested resource is in use"。
//
// 判定规则：msedgewebview2.exe 的父进程已不存在（PID 不在当前进程表内）⇒ 孤儿，
// 杀整树。父进程还活着的不碰（别的 WebView2 应用的子进程、我们自己正在跑的实例）。
package main

import (
	"syscall"
	"unsafe"
)

const (
	_TH32CS_SNAPPROCESS = 0x2
	_INVALID_HANDLE     = ^uintptr(0)
)

type _pe32 struct {
	dwSize              uint32
	cntUsage            uint32
	th32ProcessID       uint32
	th32DefaultHeapID   uintptr
	th32ModuleID        uint32
	cntThreads          uint32
	th32ParentProcessID uint32
	pcPriClassBase      int32
	dwFlags             uint32
	szExeFile           [260]uint16
}

// cleanupOrphanWebviews 启动期调用一次（此时我们自己还没有任何 webview 子进程）。
func cleanupOrphanWebviews() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	createSnap := k32.NewProc("CreateToolhelp32Snapshot")
	first := k32.NewProc("Process32FirstW")
	next := k32.NewProc("Process32NextW")

	snap, _, _ := createSnap.Call(_TH32CS_SNAPPROCESS, 0)
	if snap == _INVALID_HANDLE {
		return
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(snap)) }()

	type procInfo struct {
		pid, ppid uint32
		name      string
	}
	procs := map[uint32]procInfo{}

	entry := _pe32{dwSize: uint32(unsafe.Sizeof(_pe32{}))}
	pEntry := uintptr(unsafe.Pointer(&entry))

	ret, _, _ := first.Call(snap, pEntry)
	for ret != 0 {
		procs[entry.th32ProcessID] = procInfo{
			pid:  entry.th32ProcessID,
			ppid: entry.th32ParentProcessID,
			name: syscall.UTF16ToString(entry.szExeFile[:]),
		}
		entry = _pe32{dwSize: uint32(unsafe.Sizeof(_pe32{}))}
		ret, _, _ = next.Call(snap, pEntry)
	}

	for _, p := range procs {
		if p.name != "msedgewebview2.exe" {
			continue
		}
		if _, alive := procs[p.ppid]; !alive {
			// 父进程已死 ⇒ 孤儿 webview，占着数据目录锁，杀整树
			killTree(int(p.pid))
		}
	}
}
