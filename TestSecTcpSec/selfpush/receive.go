package selfpush

import (
	"encoding/base64"
	"fmt"
	"os"
	"runtime"
)

// receive.go —— 分片接收与提交（三端共用）
//
// 分片的意义（为什么不做"整包一次发送"）：
//   ① **内存**：整包 base64 后要在控制器里多份拷贝（原始 + base64 + JSON），
//      几十 MB 的二进制会造成明显的内存尖峰；分片把单帧压到 ~683KiB。
//   ② **可控失败面**：某一帧丢了只影响一片，回执里带 Offset/错误原因，定位直接。
//   ③ **进度**：GUI 能画出真实进度（用户点"推送"后必须看到反馈，否则会以为卡死）。

// ReceiveChunk 落一片数据，返回回执（**不 panic、不返回 error**：
// 失败信息统一放进 ChunkResult.Error，这样调用方只需要一条编码路径，回执一定发得出去）。
func ReceiveChunk(exe string, req ChunkPush) ChunkResult {
	res := ChunkResult{Component: req.Component, Offset: req.Offset, Total: req.Size}
	p := PathsFor(exe)

	fail := func(msg string) ChunkResult {
		res.Error = msg
		RecordError(exe, fmt.Sprintf("接收分片失败（offset=%d）：%s", req.Offset, msg))
		return res
	}

	if !KnownComponent(req.Component) {
		return fail("未知组件：" + req.Component)
	}
	if req.Size <= 0 || req.Size > MaxPackageSize {
		return fail(fmt.Sprintf("整包大小不合法：%d（上限 %d）", req.Size, MaxPackageSize))
	}
	if req.Offset < 0 {
		return fail(fmt.Sprintf("偏移不合法：%d", req.Offset))
	}

	data, err := base64.StdEncoding.DecodeString(req.Base64)
	if err != nil {
		return fail("base64 解码失败：" + err.Error())
	}
	if req.Offset+int64(len(data)) > MaxPackageSize {
		return fail("写出位置超过整包上限（疑似偏移错乱）")
	}
	if req.Size > 0 && req.Offset+int64(len(data)) > req.Size {
		return fail(fmt.Sprintf("本片越界：offset=%d len=%d total=%d", req.Offset, len(data), req.Size))
	}

	// Offset==0 视为一次新推送的开始 → 截断旧的半成品（否则会把上次的尾巴留在文件里，
	// 而 sha256 又对得上"本次"内容？不会 —— 尾部残留会让哈希必然不符，反而掩盖真实原因）。
	flag := os.O_CREATE | os.O_WRONLY
	if req.Offset == 0 {
		flag |= os.O_TRUNC
	}
	f, err := os.OpenFile(p.Part, flag, 0o644)
	if err != nil {
		return fail("打开临时文件失败：" + err.Error())
	}
	if _, err := f.WriteAt(data, req.Offset); err != nil {
		f.Close()
		return fail("写入失败：" + err.Error())
	}
	// 必须落盘：更新器/新进程要读的是**磁盘上的内容**，不能只停在页缓存里就宣布成功
	if err := f.Sync(); err != nil {
		f.Close()
		return fail("刷盘失败：" + err.Error())
	}
	if err := f.Close(); err != nil {
		return fail("关闭临时文件失败：" + err.Error())
	}

	st, err := os.Stat(p.Part)
	if err != nil {
		return fail("读取临时文件状态失败：" + err.Error())
	}
	res.Written = st.Size()

	if !req.Last {
		return res
	}

	// ── 提交：尺寸 + sha256 双校验，任一不符都**不落成待应用包** ──
	if st.Size() != req.Size {
		_ = os.Remove(p.Part)
		return fail(fmt.Sprintf("收齐后大小不符：期望 %d 实际 %d", req.Size, st.Size()))
	}
	sha, _, err := HashFile(p.Part)
	if err != nil {
		return fail("计算校验值失败：" + err.Error())
	}
	if sha != req.SHA256 {
		// 不删半成品：保留现场便于排查（但改名成 .bad，避免下次推送被当成"已有半成品"续写）
		_ = os.Rename(p.Part, p.Part+".bad")
		return fail(fmt.Sprintf("校验值不符：期望 %s 实际 %s", req.SHA256, sha))
	}

	if err := os.Rename(p.Part, p.New); err != nil {
		return fail("提交待应用包失败：" + err.Error())
	}
	if err := writeMeta(exe, &Meta{
		Component: req.Component,
		Version:   req.Version,
		SHA256:    sha,
		Size:      st.Size(),
		PushedAt:  nowISO(),
	}); err != nil {
		// 状态记录写失败不算致命：包已经就位，替换流程只看 .new 是否存在
		RecordError(exe, "写入状态记录失败："+err.Error())
	}

	res.Done = true
	res.PendingPath = p.New
	res.PendingSHA256 = sha
	return res
}

// Inspect 汇总**当前进程自身**与待应用包的状态，供 HashReply 使用。
func Inspect(component, version string) HashReply {
	exe, err := SelfExePath()
	if err != nil {
		return HashReply{Component: component, Version: version, Enabled: true,
			Error: "无法定位自身可执行文件：" + err.Error()}
	}
	return InspectFor(exe, component, version)
}

// InspectFor 与 Inspect 相同，但显式指定可执行文件路径（单测用；也便于将来
// "检查同目录下另一个端"这类需求）。
//
// 任何一步失败都**不返回错误**，而是把原因放进 reply.Error：
// GUI 拿到回复就要能显示"为什么这一端读不出来"，而不是只看到空白。
func InspectFor(exe, component, version string) HashReply {
	reply := HashReply{Component: component, Version: version, Enabled: true}
	reply.GOOS = runtime.GOOS
	reply.GOARCH = runtime.GOARCH
	reply.ExePath = exe

	sha, size, err := HashFile(exe)
	if err != nil {
		reply.Error = "读取自身可执行文件失败：" + err.Error()
		return reply
	}
	reply.ExeSHA256 = sha
	reply.ExeSize = size

	meta, _ := ReadMeta(exe)
	if meta != nil {
		reply.AppliedAt = meta.AppliedAt
		reply.Error = meta.Error
	}

	p := PathsFor(exe)
	if pendingExists(exe) {
		reply.PendingPath = p.New
		if psha, psize, err := HashFile(p.New); err == nil {
			reply.PendingSHA256 = psha
			reply.PendingSize = psize
		} else {
			reply.Error = "读取待应用包失败：" + err.Error()
		}
		if meta != nil {
			reply.PendingVersion = meta.Version
			reply.PendingAt = meta.PushedAt
		}
	}
	return reply
}
