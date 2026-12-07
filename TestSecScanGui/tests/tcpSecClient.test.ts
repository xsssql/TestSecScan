/**
 * tests/tcpSecClient.test.ts —— v2 传输客户端（GUI 侧）护栏（2026-09-19 新增）
 *
 * 为什么必须有这些用例：
 *  1. **跨语言一致性**：GUI 是 TypeScript、控制器与节点是 Go。注册时的令牌证明
 *     （`HMAC(sha256("tss-enroll-proof\0" + token), nonce)`）两侧算法必须**逐字节一致**，
 *     否则 GUI 永远注册不上，且失败信息只会是"证明校验失败"——极难排查。
 *     这里用 Go 侧生成的基准向量钉死（下方 EXPECTED_* 常量来自 Go 的 tcpsec 包）。
 *  2. **分帧**：v2 是 8 字节大端长度 + 载荷（无 CRC、无 AES），长度非法必须丢弃缓冲而不是
 *     按声明长度分配内存（v1 曾在这一点上可被对端一句声明逼出 2GB 分配）。
 *  3. **身份校验**：签发回来的证书必须是本机公钥（防证书替换）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import nodeCrypto from 'node:crypto';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const src = readFileSync(p('../electron/eleMain/TcpSecClient.ts'), 'utf8');

// 与 Go 侧 tcpsec 包同口径复算（TS 版本，逻辑照抄 TcpSecClient.ts 里的 verifyProof）
function proofKey(token: string): Buffer {
    return nodeCrypto.createHash('sha256')
        .update(Buffer.concat([Buffer.from('tss-enroll-proof\u0000', 'utf8'), Buffer.from(token, 'utf8')]))
        .digest();
}
function proofOf(token: string, nonce: Buffer): Buffer {
    return nodeCrypto.createHmac('sha256', proofKey(token)).update(nonce).digest();
}

// Go 侧 tcpsec 生成（token/nonce 见用例）：proofKey=ed5f55e4… 、proof=5EQK3+QibEB3HX/bZ+qDBVSYNESxza0VqgKUO4ACh1Y=
const EXPECTED_PROOF_KEY = 'ed5f55e450627e73324928e99c002bfd01535d0b7b8afe13c122ab4c42f2b17a';
const EXPECTED_PROOF_B64 = '5EQK3+QibEB3HX/bZ+qDBVSYNESxza0VqgKUO4ACh1Y=';
const PARITY_TOKEN = 'tss1_TESTTOKEN_TESTTOKEN_TESTTOKEN_TESTTOKEN';
const PARITY_NONCE = Buffer.from('0123456789abcdef0123456789abcdef', 'utf8');

test('令牌证明密钥派生必须与 Go 侧逐字节一致（否则 GUI 永远注册不上）', () => {
    assert.equal(proofKey(PARITY_TOKEN).toString('hex'), EXPECTED_PROOF_KEY,
        'ProofKey 派生与 Go 的 tcpsec.ProofKeyHex 不一致');
});

test('令牌挑战应答的 HMAC 必须与 Go 侧逐字节一致', () => {
    assert.equal(proofOf(PARITY_TOKEN, PARITY_NONCE).toString('base64'), EXPECTED_PROOF_B64,
        'Proof 计算与 Go 的 tcpsec.EnrollToken.Proof 不一致');
});

test('令牌证明使用常量时间比较（不得用 === 比字符串）', () => {
    assert.ok(src.includes('timingSafeEqual'), 'verifyProof 必须用 timingSafeEqual');
    assert.ok(!/proof\s*===\s*want/.test(src), '不得用普通相等比较令牌证明');
});

test('分帧：8 字节大端长度 + 载荷，粘包/半包都能正确处理', async () => {
    const { parseTcpSecFrames, buildTcpSecFrame, MAX_FRAME_SIZE } =
        await import('../electron/eleMain/tcpSecFrame.ts');
    const a: Buffer = buildTcpSecFrame(Buffer.from('frame-A'));
    const b: Buffer = buildTcpSecFrame(Buffer.from('frame-B'));

    // 粘包：两帧一次到达
    const got: string[] = [];
    let rest: Buffer = parseTcpSecFrames(Buffer.concat([a, b]), (p: Buffer) => got.push(p.toString()));
    assert.deepEqual(got, ['frame-A', 'frame-B']);
    assert.equal(rest.length, 0, '完整帧消费后不应有残留');

    // 半包：先给前 5 字节，再给剩下
    got.length = 0;
    rest = parseTcpSecFrames(a.subarray(0, 5), (p: Buffer) => got.push(p.toString()));
    assert.deepEqual(got, [], '半包不应触发回调');
    rest = parseTcpSecFrames(Buffer.concat([rest, a.subarray(5)]), (p: Buffer) => got.push(p.toString()));
    assert.deepEqual(got, ['frame-A']);

    // 载荷必须被复制（不能与底层缓冲共享内存）
    const payload: Buffer = Buffer.from('copy-check');
    parseTcpSecFrames(buildTcpSecFrame(payload), (p: Buffer) => {
        payload.fill(0);            // 篡改原缓冲
        assert.equal(p.toString(), 'copy-check', '回调拿到的载荷被底层缓冲篡改，说明没有复制');
    });

    assert.equal(MAX_FRAME_SIZE, 300 * 1024 * 1024, '帧上限必须与 Go 侧一致（300MB）');
});

test('分帧：大载荷必须被压缩，且能原样还原（压缩是本次性能改造的主要手段）', async () => {
    const { buildTcpSecFrame, parseTcpSecFrames, COMPRESS_THRESHOLD, FRAME_HEADER_SIZE } =
        await import('../electron/eleMain/tcpSecFrame.ts');
    // 模拟真实的大载荷：可重复的 JSON 文本（扫描结果/漏洞列表形态）
    const text: string = JSON.stringify(
        Array.from({ length: 4000 }, (_, i) => ({ name: '漏洞标题', rank: 'high', url: `http://a.example/${i}`, body: 'A'.repeat(60) })),
    );
    const payload: Buffer = Buffer.from(text, 'utf8');
    const frame: Buffer = buildTcpSecFrame(payload);
    assert.ok(frame.length < payload.length / 5,
        `大载荷应显著压缩：原始=${payload.length} 帧=${frame.length}`);
    // 压缩标记必须置位
    assert.equal(frame[8] & 0x01, 0x01, 'flags 的压缩位应为 1');
    // 还原
    const got: Buffer[] = [];
    const rest: Buffer = parseTcpSecFrames(frame, (p: Buffer) => got.push(p));
    assert.equal(rest.length, 0);
    assert.equal(got.length, 1);
    assert.equal(got[0].toString('utf8'), text, '压缩往返必须逐字节一致');

    // 小载荷不压缩（压缩后更大，不值得付 CPU）
    const small: Buffer = Buffer.from('tiny');
    assert.ok(small.length < COMPRESS_THRESHOLD);
    const smallFrame: Buffer = buildTcpSecFrame(small);
    assert.equal(smallFrame[8] & 0x01, 0, '小载荷不应压缩');
    assert.equal(smallFrame.length, FRAME_HEADER_SIZE + small.length);
});

test('分帧：超长/零长声明必须被拒绝（不得按声明长度分配内存）', async () => {
    const { parseTcpSecFrames, MAX_FRAME_SIZE } = await import('../electron/eleMain/tcpSecFrame.ts');
    const mk = (len: bigint): Buffer => {
        const h: Buffer = Buffer.alloc(9);              // 8 字节长度 + 1 字节 flags
        h.writeBigUInt64BE(len, 0);
        return Buffer.concat([h, Buffer.alloc(16)]);   // 只给 16 字节数据
    };
    let called: number = 0;
    const onFrame = () => { called++; };
    assert.equal(parseTcpSecFrames(mk(0n), onFrame).length, 0, '零长声明必须丢弃');
    assert.equal(parseTcpSecFrames(mk(BigInt(MAX_FRAME_SIZE) + 100n), onFrame).length, 0, '超限声明必须丢弃');
    assert.equal(called, 0, '非法帧不得触发回调');
});

test('首次注册的信任引导：必须校验令牌证明与证书公钥', () => {
    assert.ok(src.includes('verifyProof(token, nonce, proof)'), '注册必须校验令牌证明（防中间人冒充控制器）');
    assert.ok(src.includes('未能证明其持有注册令牌'), '证明失败必须明确拒绝');
    assert.ok(src.includes('verifyIssuedCert'), '必须校验签发证书的公钥/身份');
    assert.ok(src.includes('公钥与本机私钥不匹配'), '证书被替换必须被拒绝');
    // 跳过服务端证书校验只允许出现在"首次注册（还没有 CA）"这一条路径
    const insecureUses = (src.match(/rejectUnauthorized\s*=\s*false|insecure\s*\?\s*true/g) || []).length;
    assert.ok(insecureUses <= 1, `InsecureSkipVerify 只允许用于首次注册，实际出现 ${insecureUses} 处`);
});

test('v2 不做应用层加解密（TLS 已提供机密性与完整性）', () => {
    assert.ok(!src.includes('aesEncryptGCM'), 'v2 客户端不得再做 AES 加密');
    assert.ok(!src.includes('crc32'), 'v2 客户端不得再做 CRC32');
});
