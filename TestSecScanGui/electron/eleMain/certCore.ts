// 文件路径 ./eleMain/certCore.ts
// 证书工具核心（纯 Node crypto + 手写 ASN.1/DER 编码，不依赖 openssl 等外部工具）
//
// 能力：
//   1. 生成"自签根证书（Root CA）+ 域名证书"（RSA 2048 + SHA-256，含 SAN 域名/IP）；
//   2. 供 certGen.ts 注册 IPC 给 GUI 调用。

import crypto from 'crypto';

// ─────────────────────────────────────────────────────────────────
// DER 编码基础工具
// ─────────────────────────────────────────────────────────────────

/** DER 长度字段 */
function derLen(len: number): Buffer {
    if (len < 0x80) return Buffer.from([len])
    if (len < 0x100) return Buffer.from([0x81, len])
    if (len < 0x10000) return Buffer.from([0x82, (len >> 8) & 0xff, len & 0xff])
    return Buffer.from([0x83, (len >> 16) & 0xff, (len >> 8) & 0xff, len & 0xff])
}

/** DER TLV 编码 */
function derTlv(tag: number, content: Buffer): Buffer {
    return Buffer.concat([Buffer.from([tag]), derLen(content.length), content])
}

/** DER SEQUENCE（0x30） */
function derSeq(...items: Buffer[]): Buffer {
    return derTlv(0x30, Buffer.concat(items))
}

/** DER SET（0x31） */
function derSet(...items: Buffer[]): Buffer {
    return derTlv(0x31, Buffer.concat(items))
}

/** DER INTEGER（0x02）：正数，去掉前导 0，首位 ≥0x80 时补 0x00 */
function derInt(buf: Buffer): Buffer {
    let b = buf
    while (b.length > 1 && b[0] === 0) b = b.subarray(1)
    if (b[0] & 0x80) b = Buffer.concat([Buffer.from([0x00]), b])
    return derTlv(0x02, b)
}

/** DER BOOLEAN（0x01） */
function derBool(v: boolean): Buffer {
    return Buffer.from([0x01, 0x01, v ? 0xff : 0x00])
}

/** DER NULL（0x05） */
function derNull(): Buffer {
    return Buffer.from([0x05, 0x00])
}

/** DER OCTET STRING（0x04） */
function derOctet(content: Buffer): Buffer {
    return derTlv(0x04, content)
}

/** DER BIT STRING（0x03），unusedBits 为末尾未用比特数（通常 0） */
function derBitString(content: Buffer, unusedBits = 0): Buffer {
    return derTlv(0x03, Buffer.concat([Buffer.from([unusedBits]), content]))
}

/** DER UTCTime（0x17）：YYMMDDHHMMSSZ（2050 年前适用） */
function derUtcTime(d: Date): Buffer {
    const p = (n: number) => String(n).padStart(2, '0')
    const s = `${p(d.getUTCFullYear() % 100)}${p(d.getUTCMonth() + 1)}${p(d.getUTCDate())}` +
        `${p(d.getUTCHours())}${p(d.getUTCMinutes())}${p(d.getUTCSeconds())}Z`
    return derTlv(0x17, Buffer.from(s, 'ascii'))
}

/** OID 文本 → DER 内容字节（如 "1.2.840.113549.1.1.1"） */
function oidBytes(oid: string): Buffer {
    const parts = oid.split('.').map(Number)
    const out: number[] = [parts[0] * 40 + parts[1]]
    for (const n of parts.slice(2)) {
        const tmp: number[] = [n & 0x7f]
        let v = n >> 7
        while (v > 0) {
            tmp.push((v & 0x7f) | 0x80)
            v >>= 7
        }
        out.push(...tmp.reverse())
    }
    return Buffer.from(out)
}

/** DN 名称：SEQUENCE OF SET OF (OID + UTF8String) */
function derName(attrs: Array<[string, string]>): Buffer {
    const rdns = attrs.map(([oid, value]) =>
        derSet(derSeq(
            derTlv(0x06, oidBytes(oid)),
            derTlv(0x0c, Buffer.from(value, 'utf8')), // UTF8String
        ))
    )
    return derSeq(...rdns)
}

/** RSA 算法标识 */
function rsaAlgId(): Buffer {
    return derSeq(derTlv(0x06, oidBytes('1.2.840.113549.1.1.1')), derNull())
}

/** sha256WithRSAEncryption 算法标识 */
function sha256RsaAlgId(): Buffer {
    return derSeq(derTlv(0x06, oidBytes('1.2.840.113549.1.1.11')), derNull())
}

// ─────────────────────────────────────────────────────────────────
// 简单 DER 读取（单字节短标签，覆盖证书所需全部标签）
// ─────────────────────────────────────────────────────────────────

interface Tlv {
    tag: number
    contentStart: number // 内容起始绝对偏移
    contentEnd: number   // 内容结束绝对偏移
    end: number          // 整个 TLV 结束
}

function readTlv(bytes: Buffer, off: number): Tlv {
    const tag = bytes[off]
    let i = off + 1
    let len = bytes[i]
    let lenBytes = 0 // 短格式长度没有"长度字节数"字段
    if (len & 0x80) {
        lenBytes = len & 0x7f
        len = 0
        for (let j = 0; j < lenBytes; j++) len = len * 256 + bytes[i + 1 + j]
    }
    const contentStart = i + 1 + lenBytes
    return { tag, contentStart, contentEnd: contentStart + len, end: contentStart + len }
}

// ─────────────────────────────────────────────────────────────────
// X.509 扩展构造
// ─────────────────────────────────────────────────────────────────

/** BasicConstraints：CA 证书 cA=TRUE；叶子证书空序列（cA 缺省 FALSE） */
function extBasicConstraints(ca: boolean): Buffer {
    const value = ca ? derSeq(derBool(true)) : derSeq()
    return derSeq(
        derTlv(0x06, oidBytes('2.5.29.19')),
        derBool(true), // critical
        derOctet(value),
    )
}

/** KeyUsage：CA = keyCertSign+cRLSign；叶子 = digitalSignature+keyEncipherment */
function extKeyUsage(ca: boolean): Buffer {
    const bits = ca ? Buffer.from([0x06]) : Buffer.from([0xa0])
    return derSeq(
        derTlv(0x06, oidBytes('2.5.29.15')),
        derBool(true),
        derOctet(derBitString(bits)),
    )
}

/** SubjectAltName：dNSName（0x82）/ iPAddress（0x87） */
function extSan(domains: string[]): Buffer {
    const gns: Buffer[] = []
    for (const d of domains) {
        if (isIPv4(d)) {
            gns.push(derTlv(0x87, ipv4Bytes(d)))
        } else if (isIPv6(d)) {
            gns.push(derTlv(0x87, ipv6Bytes(d)))
        } else {
            gns.push(derTlv(0x82, Buffer.from(d, 'ascii')))
        }
    }
    return derSeq(
        derTlv(0x06, oidBytes('2.5.29.17')),
        derBool(false),
        derOctet(derSeq(...gns)),
    )
}

/** ExtendedKeyUsage：serverAuth */
function extEku(): Buffer {
    return derSeq(
        derTlv(0x06, oidBytes('2.5.29.37')),
        derBool(false),
        derOctet(derSeq(derTlv(0x06, oidBytes('1.3.6.1.5.5.7.3.1')))),
    )
}

/** SubjectKeyIdentifier：SHA-1(subjectPublicKey BIT STRING 内容) */
function extSki(spkiDer: Buffer): Buffer {
    const spki = readTlv(spkiDer, 0)              // SPKI 整体
    const alg = readTlv(spkiDer, spki.contentStart) // 第一个子项：算法
    const bit = readTlv(spkiDer, alg.end)          // 第二个子项：BIT STRING
    const ski = crypto.createHash('sha1').update(spkiDer.subarray(bit.contentStart, bit.end)).digest()
    return derSeq(
        derTlv(0x06, oidBytes('2.5.29.14')),
        derBool(false),
        derOctet(derOctet(ski)),
    )
}

// ─────────────────────────────────────────────────────────────────
// 证书组装
// ─────────────────────────────────────────────────────────────────

interface TbsOptions {
    serial: Buffer
    issuer: Buffer
    subject: Buffer
    notBefore: Date
    notAfter: Date
    spki: Buffer
    extensions: Buffer[]
}

/** 构造 TBSCertificate（v3） */
function buildTbs(o: TbsOptions): Buffer {
    const validity = derSeq(derUtcTime(o.notBefore), derUtcTime(o.notAfter))
    return derSeq(
        derTlv(0xa0, derInt(Buffer.from([2]))),        // [0] EXPLICIT version=2（v3）
        derInt(o.serial),                               // 序列号
        sha256RsaAlgId(),                               // 签名算法（与外部一致）
        o.issuer,                                       // 颁发者
        validity,                                       // 有效期
        o.subject,                                      // 主体
        o.spki,                                         // SubjectPublicKeyInfo
        derTlv(0xa3, derSeq(...o.extensions)),          // [3] EXPLICIT Extensions
    )
}

/** 构造 Certificate：tbs + 签名算法 + 签名 */
function buildCert(tbs: Buffer, signKey: crypto.KeyObject): Buffer {
    const sign = crypto.createSign('RSA-SHA256')
    sign.update(tbs)
    sign.end()
    const sig = sign.sign(signKey)
    return derSeq(tbs, sha256RsaAlgId(), derBitString(sig))
}

/** DER 字节 → PEM 文本（64 字符换行） */
function derToPem(der: Buffer, label: string): string {
    const b64 = der.toString('base64')
    const lines = b64.match(/.{1,64}/g) || []
    return `-----BEGIN ${label}-----\n${lines.join('\n')}\n-----END ${label}-----\n`
}

// ─────────────────────────────────────────────────────────────────
// 域名/IP 校验
// ─────────────────────────────────────────────────────────────────

function isIPv4(s: string): boolean {
    const p = s.split('.')
    return p.length === 4 && p.every(x => /^\d{1,3}$/.test(x) && Number(x) <= 255)
}

function isIPv6(s: string): boolean {
    return s.includes(':') && /^[0-9a-fA-F:]+$/.test(s)
}

function ipv4Bytes(s: string): Buffer {
    return Buffer.from(s.split('.').map(x => Number(x)))
}

/** IPv6 文本 → 16 字节（支持 :: 压缩） */
function ipv6Bytes(addr: string): Buffer {
    const [headPart, tailPart] = addr.split('::')
    const hasDouble = addr.includes('::')
    const head = hasDouble ? headPart : addr
    const tail = hasDouble ? tailPart : ''
    const headParts = head ? head.split(':') : []
    const tailParts = tail ? tail.split(':') : []
    const missing = 8 - headParts.length - tailParts.length
    const parts = [...headParts, ...Array(Math.max(0, missing)).fill('0'), ...tailParts]
    const out = Buffer.alloc(16)
    parts.forEach((p, i) => {
        const n = parseInt(p, 16) || 0
        out[i * 2] = (n >> 8) & 0xff
        out[i * 2 + 1] = n & 0xff
    })
    return out
}

/** 校验单个域名/IP（支持 *.example.com 通配） */
export function isValidCertDomain(d: string): boolean {
    if (isIPv4(d) || isIPv6(d)) return true
    return /^(\*\.)?[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?)*$/.test(d)
}

/** 拆分并规范化域名列表（支持英文/中文逗号、空格、换行） */
export function normalizeDomains(input: string[] | string): string[] {
    const raw = Array.isArray(input) ? input.join(',') : String(input || '')
    const list = raw.split(/[,，\s]+/).map(s => s.trim()).filter(Boolean)
    const bad = list.filter(d => !isValidCertDomain(d))
    if (bad.length) throw new Error(`包含无效的域名/IP: ${bad.join(', ')}`)
    return list
}

// ─────────────────────────────────────────────────────────────────
// 对外：生成自签根证书 + 域名证书
// ─────────────────────────────────────────────────────────────────

export interface SelfSignedResult {
    caCert: string
    caKey: string
    leafCert: string
    leafKey: string
}

/**
 * 生成"自签根证书（Root CA）+ 域名证书"。
 * 根证书有效期 10 年、叶子证书 825 天（约 2.26 年，符合主流 CA 限制）。
 *
 * @param domains 域名/IP 列表（可为空 → 默认 localhost；为空时叶子证书 CN=localhost）
 * @returns PEM 文本：根证书/根私钥/域名证书/域名私钥
 */
export function generateSelfSignedDomains(domains: string[]): SelfSignedResult {
    const caKeys = crypto.generateKeyPairSync('rsa', { modulusLength: 2048 })
    const leafKeys = crypto.generateKeyPairSync('rsa', { modulusLength: 2048 })
    const caSpki = caKeys.publicKey.export({ type: 'spki', format: 'der' })
    const leafSpki = leafKeys.publicKey.export({ type: 'spki', format: 'der' })

    const now = new Date()
    const caNotAfter = new Date(now.getTime() + 3650 * 24 * 3600 * 1000)   // 10 年
    const leafNotAfter = new Date(now.getTime() + 825 * 24 * 3600 * 1000)  // 825 天

    const caName = derName([
        ['2.5.4.10', 'TestSecScan'],
        ['2.5.4.3', 'TestSecScan Self-Signed Root CA'],
    ])
    const leafSubjectCn = domains[0] || 'localhost'
    const leafName = derName([
        ['2.5.4.10', 'TestSecScan'],
        ['2.5.4.3', leafSubjectCn],
    ])

    const randomSerial = () => crypto.randomBytes(16)

    // 1) 自签根证书
    const caTbs = buildTbs({
        serial: randomSerial(),
        issuer: caName,
        subject: caName,
        notBefore: now,
        notAfter: caNotAfter,
        spki: caSpki,
        extensions: [
            extBasicConstraints(true),
            extKeyUsage(true),
            extSki(caSpki),
        ],
    })
    const caCert = derToPem(buildCert(caTbs, caKeys.privateKey), 'CERTIFICATE')

    // 2) 域名证书（由根证书签发，SAN 含全部域名/IP）
    const leafTbs = buildTbs({
        serial: randomSerial(),
        issuer: caName,
        subject: leafName,
        notBefore: now,
        notAfter: leafNotAfter,
        spki: leafSpki,
        extensions: [
            extBasicConstraints(false),
            extKeyUsage(false),
            extEku(),
            extSan(domains.length ? domains : ['localhost']),
            extSki(leafSpki),
        ],
    })
    const leafCert = derToPem(buildCert(leafTbs, caKeys.privateKey), 'CERTIFICATE')

    return {
        caCert,
        caKey: caKeys.privateKey.export({ type: 'pkcs8', format: 'pem' }),
        leafCert,
        leafKey: leafKeys.privateKey.export({ type: 'pkcs8', format: 'pem' }),
    }
}
