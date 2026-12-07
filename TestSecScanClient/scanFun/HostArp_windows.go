//go:build windows

package scanFun

// HostArp_windows.go —— ARP 存活探测的 Windows 实现（2026-10-28）。
//
// 用系统 API iphlpapi!SendARP：由系统网络栈代发 ARP 请求并等待应答（无需管理员权限、
// 无需 Npcap/驱动，纯 Go 动态调用 DLL）。返回 macLen 非零且 MAC 非全零 = 目标存活；
// 目标离线时返回 ERROR_NOT_FOUND / ERROR_HOST_UNREACHABLE。
//
// 错误码口径：只有"目标无应答"映射为 (false,nil)；网络名无效/不支持等映射为 error，
// 让上层把 ARP 视为"不适用"（回退 ping 结论），避免误杀存活主机。

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	arpDLLOnce sync.Once
	arpProc    *syscall.LazyProc
	arpDLLErr  error
)

func arpProbePlatformSupported() error {
	arpDLLOnce.Do(func() {
		dll := syscall.NewLazyDLL("iphlpapi.dll")
		if err := dll.Load(); err != nil {
			arpDLLErr = fmt.Errorf("加载 iphlpapi.dll 失败: %w", err)
			return
		}
		proc := dll.NewProc("SendARP")
		if err := proc.Find(); err != nil {
			arpDLLErr = fmt.Errorf("定位 SendARP 失败: %w", err)
			return
		}
		arpProc = proc
	})
	return arpDLLErr
}

// arpProbeOnce 发一次 ARP 请求（SendARP 内部自带等待；超时由 goroutine + 外部计时兜底）。
func arpProbeOnce(ip net.IP, wait time.Duration) (bool, error) {
	if err := arpProbePlatformSupported(); err != nil {
		return false, err
	}
	v4 := ip.To4()
	if v4 == nil {
		return false, errArpNotLocal
	}
	dst := binary.BigEndian.Uint32(v4) // IPAddr 为网络字节序（与 inet_addr 一致）
	var src uint32
	if local := arpLocalIPv4(v4); local != nil {
		src = binary.BigEndian.Uint32(local) // 指定同网段源地址，避免多网卡时 SendARP 选错出口
	}

	type result struct {
		ok  bool
		err error
	}
	ch := make(chan result, 1)
	go func() {
		var mac [8]byte
		macLen := uint32(len(mac))
		code, _, _ := arpProc.Call(
			uintptr(dst), uintptr(src),
			uintptr(unsafe.Pointer(&mac[0])),
			uintptr(unsafe.Pointer(&macLen)),
		)
		switch code {
		case 0: // NO_ERROR：macLen>0 且 MAC 非全零 = 有 ARP 应答
			n := int(macLen)
			if n <= 0 || n > len(mac) {
				ch <- result{false, nil}
				return
			}
			for i := 0; i < n; i++ {
				if mac[i] != 0 {
					ch <- result{true, nil}
					return
				}
			}
			ch <- result{false, nil}
		case 1168, 1231: // ERROR_NOT_FOUND / ERROR_HOST_UNREACHABLE：目标无 ARP 应答
			ch <- result{false, nil}
		default:
			// ERROR_BAD_NET_NAME(67)/ERROR_NOT_SUPPORTED(50) 等：ARP 对该目标不适用
			ch <- result{false, fmt.Errorf("SendARP 返回错误码 %d", code)}
		}
	}()

	select {
	case r := <-ch:
		return r.ok, r.err
	case <-time.After(wait):
		// SendARP 仍在重试：按本轮无应答处理（重试由上层控制）
		return false, nil
	}
}
