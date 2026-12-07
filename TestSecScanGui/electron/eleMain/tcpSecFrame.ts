/**
 * 文件路径 ./eleMain/tcpSecFrame.ts
 * v2 帧编解码（纯函数，无外部依赖）—— 2026-09-19 新增
 *
 * 单独成文件的原因：`tests/tcpSecClient.test.ts` 能直接 import 它做**行为测试**
 * （粘包/半包/超长声明/压缩往返），而不是只做源码字符串断言。
 *
 * 帧格式（与 Go 侧 `TestSecTcpSec/tcpsec/frame.go` **逐字节一致**）：
 *
 *   [8 字节大端长度][1 字节 flags][body]
 *     长度 = 1 + len(body)；flags bit0 = body 为 zlib(deflate) 压缩体
 *
 * **没有 CRC32、没有 AES** —— TLS 1.3 的 AEAD 已提供完整性与机密性。
 * 压缩是为了消掉 base64 的 33% 膨胀并压缩文本 JSON。
 * 解压侧有**解压炸弹防护**：解出字节数超过 MAX_FRAME_SIZE 立即失败。
 *
 * ============================================================================
 * 为什么用 zlib(deflate) 而不是 zstd（2026-09-19 更正）
 * ============================================================================
 * 这里原来调 `zlib.zstdCompressSync` / `zlib.zstdDecompressSync`，但那两个 API 是
 * **Node 22.15 / 23.8 才加入**的，而生产 GUI 跑在 **Electron 22（Node 16.17.1）**里 ——
 * 它们**根本不存在**。后果是**单向静默损坏**，而且极难从日志上看出来：
 *
 *   · 上行（GUI→控制器）：`zstdCompressSync` 抛错被 catch 吞掉 → 降级为不压缩，控制器照样收到，
 *     于是"注册成功、指令有响应"，看着一切正常；
 *   · 下行（控制器→GUI）：控制器压缩后置了 bit0，本端**没有解压器**，
 *     每一帧都 `解帧失败: node_zlib.zstdDecompressSync is not a function`，
 *     界面永远拿不到数据 —— 表现为「引擎节点管理看不到节点」而三端日志都显示注册成功。
 *
 * 改用 **zlib(deflate)**：Node 标准库 `zlib` 从 Node 16 起就有 `deflateSync`/`inflateSync`，
 * 与 Go 标准库 `compress/zlib` 天然互通，**两侧零第三方依赖、都是原生实现**，
 * 因此不会再出现"某个运行时没有这个编解码器"。
 *
 * 教训：**这里的能力差异（Node 22 有 zstd、Electron 22 没有）与 Ed25519 那次是同一类问题**，
 * 所以 `tests/tcpSecElectronTls.test.ts` 必须在 **Electron 运行时**下跑，并真的往返一个压缩帧。
 */
import * as zlib from 'node:zlib';

/** 帧上限：与 Go 侧 tcpsec.MaxFrameSize 保持一致 */
export const MAX_FRAME_SIZE: number = 300 * 1024 * 1024;

/** 帧头长度：8 字节长度 + 1 字节 flags */
export const FRAME_HEADER_SIZE: number = 9;

/** flags bit0：body 为 zlib(deflate) 压缩体 */
const FLAG_COMPRESSED: number = 0x01;

/** 低于该长度不压缩（小帧压缩后往往更大） */
export const COMPRESS_THRESHOLD: number = 1024;

/**
 * 压缩等级：Z_BEST_SPEED，与 Go 侧 `tcpsec.compressLevel` 一致。
 *
 * 为什么不用默认等级：本端压缩是**同步**调用，会阻塞 Electron 主进程；
 * 大载荷（200MB 审计包）用默认等级会卡住界面数秒。
 */
const COMPRESS_LEVEL: number = zlib.constants.Z_BEST_SPEED;

export type FrameHandler = (payload: Buffer) => void;

/** 组帧：压缩（如划算）+ 9 字节头 */
export function buildTcpSecFrame(payload: Buffer): Buffer {
    if (payload.length > MAX_FRAME_SIZE) {
        throw new Error(`帧过大: ${payload.length} 字节（上限 ${MAX_FRAME_SIZE}）`);
    }
    let flags: number = 0;
    let body: Buffer = payload;
    if (payload.length >= COMPRESS_THRESHOLD) {
        const compressed: Buffer | null = tryCompress(payload);
        if (compressed) {
            flags |= FLAG_COMPRESSED;
            body = compressed;
        }
    }
    const header: Buffer = Buffer.alloc(FRAME_HEADER_SIZE);
    header.writeBigUInt64BE(BigInt(1 + body.length), 0);
    header[8] = flags;
    return Buffer.concat([header, body]);
}

/**
 * 压缩；不值得压缩（没更小）或压缩器不可用时返回 null。
 *
 * **只在上行方向允许"降级为不压缩"** —— 发送侧降级是安全的（对端一定能收未压缩帧）。
 * 下行方向的解压**绝不能静默降级**，见 decodeBody。
 */
function tryCompress(payload: Buffer): Buffer | null {
    try {
        const out: Buffer = zlib.deflateSync(payload, { level: COMPRESS_LEVEL });
        return out.length < payload.length ? out : null;
    } catch (e: any) {
        console.error('[TcpSec] 压缩失败，本帧按未压缩发送:', e?.message || e);
        return null;
    }
}

/** 解 body：按 flags 解压，带解压炸弹防护 */
function decodeBody(flags: number, body: Buffer): Buffer {
    if ((flags & FLAG_COMPRESSED) === 0) return body;
    // 这里**不能** catch 后返回原 body：压缩体当成明文交出去只会产生垃圾帧，
    // 让问题从"解压失败"变成更难查的"数据莫名错乱"。失败就抛，由调用方记日志并丢弃该帧。
    const out: Buffer = zlib.inflateSync(body);
    if (out.length > MAX_FRAME_SIZE) {
        throw new Error(`解压后帧大小 ${out.length} 超过上限（疑似解压炸弹）`);
    }
    return out;
}

/**
 * 从缓冲里切出完整帧并回调，返回未消费完的剩余缓冲（半包留给下次）。
 *
 * 长度非法的处理：**丢弃整个缓冲**（返回空），而不是按声明长度去等/去分配内存。
 * v1 的 `make([]byte, dataLen)` + 2GB 上限意味着对端一句声明就能逼出 2GB 分配。
 */
export function parseTcpSecFrames(buf: Buffer, onFrame: FrameHandler): Buffer {
    let rest: Buffer = buf;
    while (rest.length >= FRAME_HEADER_SIZE) {
        const len: number = Number(rest.readBigUInt64BE(0));
        if (len <= 0 || len > 1 + MAX_FRAME_SIZE) {
            console.error('[TcpSec] 非法帧长度:', len);
            return Buffer.alloc(0);
        }
        const total: number = FRAME_HEADER_SIZE + (len - 1);
        if (rest.length < total) break; // 半包：等后续数据
        const flags: number = rest[8];
        const body: Buffer = rest.subarray(FRAME_HEADER_SIZE, total);
        rest = rest.subarray(total);
        let payload: Buffer;
        try {
            payload = decodeBody(flags, body);
        } catch (e: any) {
            console.error('[TcpSec] 解帧失败:', e?.message || e);
            continue; // 单帧损坏不应终止整条流
        }
        // 复制一份：subarray 与原缓冲共享底层内存，异步处理会读到后续帧的数据
        onFrame(Buffer.from(payload));
    }
    return rest;
}
