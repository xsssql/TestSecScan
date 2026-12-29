// envutil.go —— 环境变量合并。
package main

import "strings"

// mergeEnv 把 extra 合并进 base：同名键（不区分大小写，Windows 语义）原位替换而不是追加。
// ★extra 里 "KEY="（值为空）表示从环境里删除该变量，而不是"设为空串"。
// 起因：launcher 配置曾用 "ELECTRON_RUN_AS_NODE=" 想取消该变量，但 Windows 上空值条目
// 等于"变量存在且为空"，Electron 据此把自己当 Node 跑 ⇒ GUI 一启动就退出 1（ELIFECYCLE）。
func mergeEnv(base, extra []string) []string {
	type ent struct{ text string }
	out := make([]ent, 0, len(base)+len(extra))
	idx := make(map[string]int, len(base)+len(extra))
	keyOf := func(kv string) string {
		if i := strings.IndexByte(kv, '='); i > 0 {
			return strings.ToUpper(kv[:i])
		}
		return kv // 形如 "=C:=C:\\dir" 的驱动器当前目录条目，原样保留
	}
	for _, kv := range base {
		k := keyOf(kv)
		if i, ok := idx[k]; ok {
			out[i].text = kv
			continue
		}
		idx[k] = len(out)
		out = append(out, ent{kv})
	}
	for _, kv := range extra {
		i := strings.IndexByte(kv, '=')
		if i <= 0 {
			continue
		}
		k := strings.ToUpper(kv[:i])
		if i == len(kv)-1 { // KEY= ⇒ 删除
			if j, ok := idx[k]; ok {
				out[j].text = ""
			}
			continue
		}
		if j, ok := idx[k]; ok {
			out[j].text = kv
			continue
		}
		idx[k] = len(out)
		out = append(out, ent{kv})
	}
	res := make([]string, 0, len(out))
	for _, e := range out {
		if e.text != "" {
			res = append(res, e.text)
		}
	}
	return res
}
