package tcpsec

// frame.go —— v2 帧编解码（2026-09-19 新增）
//
// ============================================================================
// 帧格式（v2.1，跑在 TLS 之上）
// ============================================================================
//
//	[8 字节大端长度][1 字节 flags][body]
//	  · 长度 = 1 + len(body)（即长度字段之后的所有字节数，含 flags）
//	  · flags bit0 = body 为 zlib(deflate) 压缩体
//
// ============================================================================
// 为什么压缩算法是 zlib(deflate) 而不是 zstd（2026-09-19 更正）
// ============================================================================
// 原实现用 zstd（`klauspost/compress/zstd`），Go 侧没问题，但 **GUI 侧根本没有这个编解码器**：
// GUI 跑在 Electron 里，Electron 22 的 Node 是 **16.17.1**，而 `zlib.zstdCompressSync` /
// `zlib.zstdDecompressSync` 是 **Node 22.15 / 23.8 才加入**的。后果是**单向静默损坏**：
//
//   · GUI→控制器：发送侧 `zstdCompressSync` 抛错被 `catch` 吞掉 → 降级为**不压缩**，
//     控制器照样收得到（所以注册、上行看起来一切正常）；
//   · 控制器→GUI：控制器压缩后置了 bit0，GUI **没有可用的解压器**，
//     每帧都 `解帧失败: node_zlib.zstdDecompressSync is not a function` → 界面永远拿不到数据
//     （表现为「引擎节点管理看不到节点」，而三端日志都显示注册成功）。
//
// 换成 **zlib(deflate)** 的理由：Go 标准库 `compress/zlib` 与 Node 标准库 `zlib` 都有，
// **零第三方依赖、两侧都是原生实现**，Node 16 起即可用，因此不可能再出现"某个运行时没有这个编解码器"。
// 代价是压缩比略低于 zstd，用等级 1（BestSpeed）换速度——GUI 侧压缩是**同步**调用，
// 会阻塞 Electron 主进程，大载荷下必须优先保证延迟。
//
// 为什么要压缩：① 消掉 base64 的 33% 膨胀（业务层大量 `[]byte` 经 JSON 序列化仍是 base64）；
// ② 扫描结果/漏洞列表/AI 事件这类文本 JSON 压缩比很高。
//
// 安全性：**必须防解压炸弹**。一个几百字节的压缩帧可以解出几十 GB，
// 因此解压侧用 `io.LimitReader` 卡住实际解出字节数（见 decodeFrameBody）。
//
// 兼容性：四端（控制器 / 扫描节点 / AiAgent / GUI）共用本口径；GUI 侧镜像实现在
// `TestSecScanGui/electron/eleMain/tcpSecFrame.ts`，两侧由跨语言一致性测试钉死，
// 并由 `TestSecScanGui/tests/tcpSecElectronTls.test.ts` 在 **Electron 运行时**下验证压缩帧往返。

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// MaxFrameSize 单帧上限。
//
// 取值依据：当前最大的合法指令是 GUI 批量导入 URL（AntiDoS 上限 260MB），
// 且审计包仍以 base64 内嵌在任务 JSON 里。等大负载改走独立流（提案 P2 剩余项）后，
// 这个值应下调到 8~64MB。
const MaxFrameSize = 300 * 1024 * 1024

// FrameHeaderSize 帧头长度：8 字节长度 + 1 字节 flags。
const FrameHeaderSize = 9

// frameFlagCompressed flags 的 bit0：body 是 zlib(deflate) 压缩体。
const frameFlagCompressed byte = 0x01

// CompressThreshold 低于该长度不压缩（小帧压缩后往往更大，且省不了多少）。
const CompressThreshold = 1024

// compressLevel 压缩等级：**BestSpeed**。
//
// 为什么不用默认等级：GUI 侧压缩是同步调用（`zlib.deflateSync`），会阻塞 Electron 主进程；
// 大载荷（200MB 审计包）用默认等级会卡住界面数秒。等级 1 对 base64 与文本 JSON 已能收回大部分膨胀。
const compressLevel = zlib.BestSpeed

// compressPayload 压缩载荷；返回 nil 表示"不值得压缩"（压缩后没有更小）。
func compressPayload(payload []byte) []byte {
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, compressLevel)
	if err != nil {
		return nil
	}
	if _, err := zw.Write(payload); err != nil {
		_ = zw.Close()
		return nil
	}
	if err := zw.Close(); err != nil {
		return nil
	}
	if buf.Len() >= len(payload) {
		return nil
	}
	return buf.Bytes()
}

// errFrameTooLarge 帧超限（编解码两侧共用）。
var errFrameTooLarge = fmt.Errorf("帧超过上限 %d 字节", MaxFrameSize)

// EncodeFrame 把载荷编成帧：`[8B 长度][1B flags][body]`。
//
// 压缩策略：长度 ≥ CompressThreshold 且**压缩后确实更小**才压缩，否则原样发送
// （对已压缩数据如 zip，压缩几乎无收益，不值得付 CPU）。
func EncodeFrame(payload []byte) ([]byte, error) {
	if len(payload) > MaxFrameSize {
		return nil, errFrameTooLarge
	}
	var flags byte
	body := payload
	if len(payload) >= CompressThreshold {
		if compressed := compressPayload(payload); compressed != nil {
			flags |= frameFlagCompressed
			body = compressed
		}
	}
	frame := make([]byte, FrameHeaderSize+len(body))
	binary.BigEndian.PutUint64(frame[:8], uint64(1+len(body)))
	frame[8] = flags
	copy(frame[FrameHeaderSize:], body)
	return frame, nil
}

// ReadFrame 从流里读一帧并解压（如需）。
//
// **先校验声明长度、再按实际到达的数据增长缓冲**，绝不按声明长度一次性分配：
// v1 的 `make([]byte, dataLen)` + 2GB 上限意味着对端一句声明就能逼出 2GB 分配。
func ReadFrame(r io.Reader) ([]byte, error) {
	var hdr [FrameHeaderSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint64(hdr[:8])
	if n == 0 {
		return nil, errors.New("收到空帧")
	}
	if n > uint64(1+MaxFrameSize) {
		return nil, fmt.Errorf("帧长度 %d 超过上限（%d）", n, 1+MaxFrameSize)
	}
	bodyLen := int(n) - 1
	capHint := bodyLen
	if capHint > 64*1024 {
		capHint = 64 * 1024
	}
	buf := bytes.NewBuffer(make([]byte, 0, capHint))
	if _, err := io.CopyN(buf, r, int64(bodyLen)); err != nil {
		return nil, err
	}
	return decodeFrameBody(hdr[8], buf.Bytes())
}

// decodeFrameBody 按 flags 解压 body。**解压炸弹防护**在这里：
// 用 LimitReader 卡住实际解出的字节数，一旦超过 MaxFrameSize 立即失败，不把内存交给对端支配。
func decodeFrameBody(flags byte, body []byte) ([]byte, error) {
	if flags&frameFlagCompressed == 0 {
		return body, nil
	}
	zr, err := zlib.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("解压帧失败: %w", err)
	}
	defer func() { _ = zr.Close() }()
	// 多读 1 字节：用于区分"正好到上限"与"超过上限"
	out, err := io.ReadAll(io.LimitReader(zr, MaxFrameSize+1))
	if err != nil {
		return nil, fmt.Errorf("解压帧失败: %w", err)
	}
	if len(out) > MaxFrameSize {
		return nil, fmt.Errorf("解压后帧大小超过上限 %d（疑似解压炸弹）", MaxFrameSize)
	}
	return out, nil
}

// DecompressFrameBody 解压一个压缩帧体（供测试与需要手工解帧的调用方复用，
// 避免各处自己 new 解码器）。输入是**帧体**（不含长度与 flags）。
func DecompressFrameBody(body []byte) ([]byte, error) {
	return decodeFrameBody(frameFlagCompressed, body)
}
