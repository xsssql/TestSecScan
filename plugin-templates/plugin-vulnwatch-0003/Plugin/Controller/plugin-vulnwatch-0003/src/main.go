//go:build ignore

package main

func init() {
	SetInfo("漏洞关键字监控", "1.0.0")
	Subscribe("", "", "VulnWatch")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "VulnWatch" {
			res := Command("GetVulnList", `{"page":1,"pageSize":100}`)
			Log("VulnWatch 查询完成，响应长度: " + itoa(len(res)))
			SendTCP("MainGui", "VulnWatchResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
