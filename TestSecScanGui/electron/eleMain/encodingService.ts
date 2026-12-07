// 文件路径 ./eleMain/encodingService.js
'use strict';

const { ipcMain }: any = require('electron');
const iconv: any = require('iconv-lite');
const zlib: any = require('zlib');
const path: any    = require('path')
const fs: any      = require('fs')
const fsp: any     = fs.promises
const chardet: any = require('chardet')

//防止重复注册
const alreadyLoaded: any = global.__encodingServiceLoaded
global.__encodingServiceLoaded = true

// ─────────────────────────────────────────────────────────────────
// 1. 完整编码配置表
// ─────────────────────────────────────────────────────────────────
const ENCODING_CONFIG: any = [
    {
        group: 'Special',
        types: ['Auto', 'None', 'Uint8Array', 'Hex', 'UTF-8', 'ISO-8859-1(Raw)']
    },
    {
        group: 'ASCII / Latin',
        types: [
            'ASCII', 'Latin1',
            'ISO-8859-2', 'ISO-8859-3', 'ISO-8859-4', 'ISO-8859-5',
            'ISO-8859-6', 'ISO-8859-7', 'ISO-8859-8', 'ISO-8859-9',
            'ISO-8859-10', 'ISO-8859-13', 'ISO-8859-14', 'ISO-8859-15',
            'Windows-1250', 'Windows-1251', 'Windows-1252',
            'Windows-1253', 'Windows-1254', 'Windows-1255',
            'Windows-1256', 'Windows-1257', 'Windows-1258'
        ]
    },
    {
        group: 'Unicode',
        types: ['UTF-16', 'UTF-16LE', 'UTF-16BE', 'UTF-32', 'UTF-32LE', 'UTF-32BE']
    },
    {
        group: 'Chinese',
        types: ['GB2312', 'GBK', 'GB18030', 'Big5', 'Big5-HKSCS']
    },
    {
        group: 'Japanese',
        types: ['Shift_JIS', 'EUC-JP', 'ISO-2022-JP']
    },
    {
        group: 'Korean',
        types: ['EUC-KR', 'ISO-2022-KR']
    },
    {
        group: 'Other',
        types: ['KOI8-R', 'KOI8-U', 'IBM866', 'TIS-620', 'UTF-7']
    }
]

// ─────────────────────────────────────────────────────────────────
// 2. 编码别名映射表
//
//    key   → UI 上显示的编码名称（来自 ENCODING_CONFIG）
//    value → iconv-lite 实际接受的编码字符串
//            特殊标记：
//              '__PASSTHROUGH__'  → None / Uint8Array，不做任何转换
//              '__HEX__'          → Hex，手动实现
//              '__UTF8__'         → Auto，检测后统一转 UTF-8
//              '__auto__'       → Auto 解码时：先检测再解码
//
//    iconv-lite 已知问题汇总：
//      • GB2312  → 实际需传 'gbk'（iconv-lite 把 GB2312 当 gbk 处理，
//                  但直接传 'GB2312' 在某些版本会报 unknown encoding）
//      • Latin1  → iconv-lite 内部名是 'binary' 或 'latin1'，
//                  直接传 'Latin1'（大写L）会找不到
//      • ASCII   → iconv-lite 接受 'ascii'（小写），大写会报错
//      • ISO-8859-1(Raw) → 自定义展示名，需映射到 'binary'
//      • UTF-16  → 无 BOM 时 iconv-lite 默认按 BE 处理，
//                  建议明确用 UTF-16LE 或 UTF-16BE
//      • UTF-32  → iconv-lite 支持，但需要传 'utf32' 而非 'UTF-32'
//      • UTF-32LE/BE → 同上，传 'utf32le' / 'utf32be'
//      • Big5-HKSCS → iconv-lite 里是 'big5-hkscs'（全小写+连字符）
//      • ISO-2022-KR → iconv-lite 支持度有限，部分版本会抛异常，
//                      做了 try/catch 兜底
//      • UTF-7   → iconv-lite 支持，但编码 UTF-7 输出可能不完整，
//                  建议仅用于解码场景
//      • Shift_JIS → iconv-lite 接受 'shiftjis' 或 'shift_jis'，
//                    下划线和大小写都可以，但为保险起见统一映射
//      • TIS-620 → iconv-lite 接受 'tis620'（无连字符）
//      • IBM866  → iconv-lite 接受 'ibm866'（全小写）
// ─────────────────────────────────────────────────────────────────
const ENCODING_ALIAS: Record<string, string> = {
    // ── Special ──
    'auto':             '__auto__',       // 解码：自动检测；编码：统一输出 UTF-8
    'none':             '__PASSTHROUGH__',  // 完全不处理，原始字节直传
    'uint8array':       '__PASSTHROUGH__',  // 同 None
    'hex':              '__HEX__',          // 手动实现 Hex 编解码
    'utf-8':            'utf8',
    'iso-8859-1(raw)':  'binary',           // iconv-lite 用 binary 表示 latin1/iso-8859-1

    // ── ASCII / Latin ──
    'ascii':            'ascii',            // 注意：iconv-lite 只接受小写
    'latin1':           'binary',           // latin1 = iso-8859-1 = binary in iconv-lite
    'iso-8859-2':       'iso88592',
    'iso-8859-3':       'iso88593',
    'iso-8859-4':       'iso88594',
    'iso-8859-5':       'iso88595',
    'iso-8859-6':       'iso88596',
    'iso-8859-7':       'iso88597',
    'iso-8859-8':       'iso88598',
    'iso-8859-9':       'iso88599',
    'iso-8859-10':      'iso885910',
    'iso-8859-13':      'iso885913',
    'iso-8859-14':      'iso885914',
    'iso-8859-15':      'iso885915',
    'windows-1250':     'win1250',
    'windows-1251':     'win1251',
    'windows-1252':     'win1252',
    'windows-1253':     'win1253',
    'windows-1254':     'win1254',
    'windows-1255':     'win1255',
    'windows-1256':     'win1256',
    'windows-1257':     'win1257',
    'windows-1258':     'win1258',

    // ── Unicode ──
    // UTF-16 无 BOM → iconv-lite 按 BE 处理，明确告知用户建议选 LE/BE
    'utf-16':           'utf16',            // iconv-lite 会尝试读 BOM，无 BOM 则 BE
    'utf-16le':         'utf16le',
    'utf-16be':         'utf16be',
    'utf-32':           'utf32',            // iconv-lite 传 'utf32'，不是 'UTF-32'
    'utf-32le':         'utf32le',
    'utf-32be':         'utf32be',

    // ── Chinese ──
    // GB2312 直接传给 iconv-lite 在某些版本会报 unknown encoding
    // gbk 是 GB2312 的超集，解码 GB2312 文件完全没问题
    'gb2312':           'gbk',
    'gbk':              'gbk',
    'gb18030':          'gb18030',
    'big5':             'big5',
    'big5-hkscs':       'big5-hkscs',

    // ── Japanese ──
    'shift_jis':        'shiftjis',         // iconv-lite 的内部名
    'euc-jp':           'eucjp',
    'iso-2022-jp':      'iso2022jp',

    // ── Korean ──
    'euc-kr':           'euckr',
    // ISO-2022-KR：iconv-lite 支持有限，部分版本抛异常，已在 safeIconvDecode/Encode 里兜底
    'iso-2022-kr':      'iso2022kr',

    // ── Other ──
    'koi8-r':           'koi8r',
    'koi8-u':           'koi8u',
    'ibm866':           'ibm866',
    'tis-620':          'tis620',           // iconv-lite 接受 'tis620'（无连字符）
    'utf-7':            'utf7',             // 建议仅用于解码，编码输出可能不完整
};

// ─────────────────────────────────────────────────────────────────
// 3. 核心：根据展示名解析出 iconv-lite 实际编码，处理所有特殊情况
// ─────────────────────────────────────────────────────────────────

/**
 * 将 UI 展示名称解析为 iconv-lite 实际编码字符串
 * @param {string} displayName  ENCODING_CONFIG 里的名称，如 'GB2312'、'Auto'
 * @returns {string}  iconv-lite 接受的编码名，或特殊标记 __PASSTHROUGH__ / __HEX__ / __auto__
 */
function resolveAlias(displayName: string): string {
    if (!displayName) return '__PASSTHROUGH__'
    const key: string = displayName.toLowerCase().trim()
    return ENCODING_ALIAS[key] ?? displayName  // 找不到映射时原样返回，让 iconv-lite 自己处理
}

/**
 * 安全解码：bytes → string，失败时兜底 UTF-8 宽松模式
 * @param {Buffer|Uint8Array} bytes
 * @param {string} icovEncoding  iconv-lite 实际编码名
 * @returns {string}
 */
function safeIconvDecode(bytes: Buffer | Uint8Array, icovEncoding: string): string {
    try {
        if (!iconv.encodingExists(icovEncoding)) {
            console.warn(`[Encoding] iconv-lite 不支持 "${icovEncoding}"，降级 UTF-8`)
            return new TextDecoder('utf-8', { fatal: false }).decode(bytes)
        }
        return iconv.decode(Buffer.from(bytes), icovEncoding)
    } catch (e: any) {
        console.warn(`[Encoding] 解码失败 "${icovEncoding}":`, e.message, '→ 降级 UTF-8')
        return new TextDecoder('utf-8', { fatal: false }).decode(bytes)
    }
}

/**
 * 安全编码：string → Buffer，失败时兜底 UTF-8
 * @param {string} text
 * @param {string} icovEncoding
 * @returns {Buffer}
 */
function safeIconvEncode(text: string, icovEncoding: string): Buffer {
    try {
        if (!iconv.encodingExists(icovEncoding)) {
            console.warn(`[Encoding] iconv-lite 不支持 "${icovEncoding}"，降级 UTF-8`)
            return Buffer.from(text, 'utf8')
        }
        return iconv.encode(text, icovEncoding)
    } catch (e: any) {
        console.warn(`[Encoding] 编码失败 "${icovEncoding}":`, e.message, '→ 降级 UTF-8')
        return Buffer.from(text, 'utf8')
    }
}

// ─────────────────────────────────────────────────────────────────
// 8. IPC：encodeFile — 文件编码自动转换（支持超大文件）
// ─────────────────────────────────────────────────────────────────
const CHUNK_SIZE: number   = 4 * 1024 * 1024   // 4 MB
const STREAM_LIMIT: number = 50 * 1024 * 1024  // 50 MB 以上走流式

if (!alreadyLoaded) {
// ─────────────────────────────────────────────────────────────────
// 4. IPC：getEncodingType — 支持 excludes 过滤
// ─────────────────────────────────────────────────────────────────
    ipcMain.handle('encoding:getEncodingType', (_event: any, excludes: string[] = []) => {
        if (!excludes || excludes.length === 0) return ENCODING_CONFIG

        const excSet: Set<string> = new Set(excludes.map((s: string) => s.toLowerCase()))

        return ENCODING_CONFIG
            .filter((group: any) => !excSet.has(group.group.toLowerCase()))
            .map((group: any) => ({
                group: group.group,
                types: group.types.filter((t: string) => !excSet.has(t.toLowerCase()))
            }))
            .filter((group: any) => group.types.length > 0)
    })

// ─────────────────────────────────────────────────────────────────
// 5. IPC：decode — bytes → string（对应原来的 AutoToDecode）
//    参数 currentEncoding 使用 UI 展示名，内部自动映射
// ─────────────────────────────────────────────────────────────────
    ipcMain.handle('encoding:decode', async (_event: any, rawBytes: any, encoding: string, header: any) => {
        try {
            return decode(rawBytes, encoding, header)
        } catch (e: any) {
            return { type: 'text', data: '', error: e.message }
        }
    })

// ─────────────────────────────────────────────────────────────────
// 5.1 IPC：packet:decodeBase64 — 大报文后台兜底（Worker 不可用时）
//     在 Electron 主进程完成 base64→Buffer→iconv 解码，渲染线程不做 20MB JS 循环。
// ─────────────────────────────────────────────────────────────────
    ipcMain.handle('packet:decodeBase64', async (_event: any, b64: any, encoding: any, header: any) => {
        try {
            const buf: Buffer = Buffer.from(String(b64 || ''), 'base64')
            const totalBytes: number = buf.length
            const headerText: string = header ? String(header) : buf.subarray(0, 65536).toString('latin1')
            const ct: string = (headerText.match(/^Content-Type:\s*([^\r\n]+)/im)?.[1] || '').toLowerCase()
            let binary = /(image|audio|video|octet-stream|font|zip|gzip|pdf|wasm|binary|7z|rar)/i.test(ct)
            if (!binary && !/^(text\/|application\/(json|xml|javascript|x-www-form-urlencoded|soap|sql))/i.test(ct)) {
                const n: number = Math.min(buf.length, 4096)
                let ctrl = 0
                for (let i = 0; i < n; i++) {
                    const b = buf[i]
                    if (b === 0) { binary = true; break }
                    if (b < 9 || (b > 13 && b < 32)) ctrl++
                }
                if (!binary && n > 0) binary = ctrl / n > 0.1
            }
            if (binary) {
                // latin1 完整直显，不截断
                return { ok: true, text: buf.toString('latin1'), binary: true, charset: '', totalBytes }
            }
            const r: any = decode(buf, encoding || 'Auto', headerText)
            const text: string = r?.type === 'bytes' ? Buffer.from(r.data).toString('latin1') : String(r?.data || '')
            const rawEnc: string = String(encoding || 'Auto')
            return {
                ok: true,
                text,
                binary: false,
                charset: /^auto$/i.test(rawEnc) ? 'AUTO' : rawEnc.toUpperCase(),
                totalBytes,
            }
        } catch (e: any) {
            return { ok: false, error: e?.message || String(e) }
        }
    })

// ─────────────────────────────────────────────────────────────────
// 6. IPC：encode — string → bytes（对应原来的 AutoToEncode）
// ─────────────────────────────────────────────────────────────────
    ipcMain.handle('encoding:encode', async (_event: any, input: string, encoding: string, header: any) => {
        try {
            return encode(input, encoding, header)
        } catch (e: any) {
            return {
                type: 'bytes',
                data: Buffer.alloc(0),
                error: e.message
            }
        }
    })
// ─────────────────────────────────────────────────────────────────
// 7. IPC：DetectEncoding — 识别字节流的编码
// ─────────────────────────────────────────────────────────────────
    ipcMain.handle('encoding:detectEncoding', async (_event: any, header: any, rawBytes: any) => {
        return detectEncoding(header, rawBytes)
    })

    // ─────────────────────────────────────────────────────────────────
    // 7.1 IPC：compress / decompress — 网页常见压缩算法（node:zlib）
    //     供编码/解码工具的"压缩编码"方法使用：
    //       编码 = 文本按输入编码转字节 → 压缩 → Base64 文本
    //       解码 = Base64 还原压缩字节 → 解压 → 原始字节
    // ─────────────────────────────────────────────────────────────────
    const COMPRESS_FN: any = {
        // zlib：RFC1950（带头部与校验），对应 zlib.deflate/inflate
        zlib:    { c: zlib.deflateSync,    d: zlib.inflateSync },
        // gzip：RFC1952
        gzip:    { c: zlib.gzipSync,       d: zlib.gunzipSync },
        // deflate：RFC1951 原始 deflate（HTTP 场景常称 deflate-raw）
        deflate: { c: zlib.deflateRawSync, d: zlib.inflateRawSync },
        // brotli：Google 压缩算法（Node 16+ 内置）
        brotli:  {
            c: (buf: any) => zlib.brotliCompressSync(buf, {
                params: { [zlib.constants.BROTLI_PARAM_QUALITY]: 6 },
            }),
            d: zlib.brotliDecompressSync,
        },
    }

    ipcMain.handle('encoding:compress', (_event: any, data: any, format: string) => {
        try {
            const fn = COMPRESS_FN[format]
            if (!fn) throw new Error(`不支持的压缩格式: ${format}`)
            return { type: 'bytes', data: fn.c(Buffer.from(data || [])) }
        } catch (e: any) {
            return { type: 'bytes', data: Buffer.alloc(0), error: e.message }
        }
    })

    ipcMain.handle('encoding:decompress', (_event: any, data: any, format: string) => {
        try {
            const fn = COMPRESS_FN[format]
            if (!fn) throw new Error(`不支持的压缩格式: ${format}`)
            return { type: 'bytes', data: fn.d(Buffer.from(data || [])) }
        } catch (e: any) {
            return { type: 'bytes', data: Buffer.alloc(0), error: e.message }
        }
    })


    // ─── 大文件：流式分块处理 ───
    async function encodeFileStreaming(absPath: string, dstAlias: string) {
        // 读头部检测编码
        const fd = await fsp.open(absPath, 'r')
        const stat = await fd.stat()

        const headLen: number = Math.min(8192, stat.size)
        const headBuf: Buffer = Buffer.alloc(headLen)

        await fd.read(headBuf, 0, headLen, 0)
        await fd.close()

        const srcEncName: string = detectEncoding(null, headBuf)
        const srcAlias: string   = resolveAlias(srcEncName)

        const realSrc: string = (srcAlias === '__auto__' || srcAlias === '__PASSTHROUGH__')
            ? 'utf8'
            : srcAlias

        const realDst: string = dstAlias === '__auto__'
            ? 'utf8'
            : dstAlias

        const tmpPath: string = absPath + '.tmp'

        await new Promise<void>((resolve, reject) => {
            const readStream: any  = fs.createReadStream(absPath, { highWaterMark: CHUNK_SIZE })
            const writeStream: any = fs.createWriteStream(tmpPath)

            const decoder = iconv.decodeStream(realSrc)
            const encoder = iconv.encodeStream(realDst)

            readStream
                .pipe(decoder)
                .pipe(encoder)
                .pipe(writeStream)

            writeStream.on('finish', resolve)
            readStream.on('error', reject)
            writeStream.on('error', reject)
        })

        await fsp.rename(tmpPath, absPath)
    }

    async function encodeFileInMemory(absPath: string, alias: string): Promise<void> {
        const raw: Buffer = await fsp.readFile(absPath)

        const detectedEnc: string = detectEncoding(null, raw)

        const text: string = smartDecode(
            raw,
            resolveAlias(detectedEnc)
        )

        const encoded: Buffer = iconv.encode(
            text,
            alias === '__auto__' ? 'utf8' : alias
        )

        await fsp.writeFile(absPath, encoded)
    }

    ipcMain.handle('encoding:encodeFile', async (_event: any, filePath: string, targetEncoding: string) => {
        try {
            const absPath: string    = fileUrlToPath(filePath)
            const backupPath: string = absPath + '.bak'

            await fsp.access(absPath, fs.constants.F_OK)
            const stat = await fsp.stat(absPath)

            // 备份
            await fsp.copyFile(absPath, backupPath)

            const alias: string = resolveAlias(targetEncoding)

            if (alias === '__PASSTHROUGH__') {
                // None / Uint8Array → 不做任何处理
                return { ok: true, backupPath, skipped: true }
            }

            if (stat.size < STREAM_LIMIT) {
                await encodeFileInMemory(absPath, alias)
            } else {
                await encodeFileStreaming(absPath, alias)
            }

            return { ok: true, backupPath }
        } catch (err: any) {
            return { ok: false, error: err.message || String(err) }
        }
    })

    // 爆破字典文件读取（3.504）：自动识别编码（BOM / charset 声明 / chardet 置信度）
    // → smartDecode 评分挑最佳解码，**转成 UTF-8 文本**返回（后续 payload 处理/节点编码都基于它）。
    // recognizable=false = 解码结果替换符/控制符过多（编码无法识别），GUI 侧提示"推荐使用 UTF-8 编码"。
    ipcMain.handle('brute:readDictFile', async (_event: any, filePath: string) => {
        try {
            const absPath: string = fileUrlToPath(filePath)
            const raw: Buffer = await fsp.readFile(absPath)
            const detectedEnc: string = detectEncoding(null, raw)
            const text: string = smartDecode(raw, detectedEnc)
            return { ok: true, charset: detectedEnc, recognizable: scoreText(text) > 0, text }
        } catch (err: any) {
            return { ok: false, error: err.message || String(err) }
        }
    })

}

// ─────────────────────────────────────────────────────────────────
// 工具函数
// ─────────────────────────────────────────────────────────────────

/** chardet 检测编码，返回展示名（与 ENCODING_CONFIG 一致） */
function detectEncoding(header: any, buf: Buffer | Uint8Array): string {
    if (!buf || buf.length === 0) return 'utf8';
    const realBuf: Buffer = Buffer.from(buf);


    // ─────────────────────────
    //BOM（最高优先级）
    // ─────────────────────────
    if (realBuf.slice(0,3).equals(Buffer.from([0xEF,0xBB,0xBF]))) return 'utf8';

    if (realBuf.slice(0,2).equals(Buffer.from([0xFF,0xFE]))) return 'utf16le';

    if (realBuf.slice(0,2).equals(Buffer.from([0xFE,0xFF]))) return 'utf16be';


    // ─────────────────────────
    // HTTP Header
    // ─────────────────────────
    let effectiveHeader: any = header;
    if (!effectiveHeader) {
        effectiveHeader = realBuf.subarray(0, 81920).toString('latin1');
    }

    if (effectiveHeader) {
        const match = effectiveHeader.match(/charset=([\w-]+)/i);
        if (match) {
            const raw: string = match[1]
            const enc: string = resolveAlias(raw);
            if (iconv.encodingExists(enc)) {
                return chardetNameToDisplay(raw);
            }
        }
    }

    // ─────────────────────────
    // HTML Meta
    // ─────────────────────────
    const htmlHead: string =  realBuf.subarray(0, 40960).toString('latin1');
    const metaMatch = htmlHead.match(/<meta.*charset=["']?([\w-]+)/i);
    if (metaMatch) {
        const raw: string = metaMatch[1]
        const enc: string = resolveAlias(raw);
        if (iconv.encodingExists(enc)) {
            return chardetNameToDisplay(raw)
        }
    }

    // ─────────────────────────
    // chardet（带置信度）
    // ─────────────────────────
    try {
        const result: any = chardet.analyse(realBuf.subarray(0, 65536));
        if (result && result.length > 0) {
            const best: any = result[0];
            if (best.confidence > 0.6) {
                const enc: string = resolveAlias(best.name);
                if (iconv.encodingExists(enc)) {
                    return chardetNameToDisplay(best.name)
                }
            }
        }
    } catch {}

    // ─────────────────────────
    //  fallback
    // ─────────────────────────
    return 'UTF-8';
}

function scoreText(text: string): number {
    if (!text) return -Infinity;

    const bad: number = (text.match(/\uFFFD/g) || []).length;
    const control: number = (text.match(/[\x00-\x08\x0B\x0C\x0E-\x1F]/g) || []).length;
    const readable: number = (text.match(/[\u4e00-\u9fffA-Za-z0-9]/g) || []).length;

    return readable * 2 - bad * 20 - control * 5;
}

function smartDecode(buf: Buffer, detectedEnc: string): string {
    const candidates: string[] = [...new Set([
        detectedEnc,
        'utf8',
        'gbk',
        'gb18030',
        'shiftjis',
        'big5',
        'windows-1252',
        'iso-8859-1'
    ])];

    let best: any = null;

    for (let enc of candidates) {
        try {
            if (!iconv.encodingExists(enc)) continue;

            const text: string = iconv.decode(buf, enc);
            let score: number = scoreText(text);

            if (enc === detectedEnc) score += 20;

            if (!best || score > best.score) {
                best = { enc, score, text };
            }
        } catch {}
    }

    if (best && best.score > 0) return best.text;

    return new TextDecoder('utf-8', { fatal: false }).decode(buf);
}

/*解码入口*/
function decode(rawBytes: Buffer | Uint8Array, encoding: string = 'Auto', header: string = ''): any {
    if (!rawBytes || rawBytes.length === 0) {
        return {
            type: 'text',
            data: ''
        }
    }

    const buf: Buffer = Buffer.from(rawBytes)
    const norm: string = encoding.toLowerCase().trim()
    const alias: string = resolveAlias(encoding)

    //  passthrough：直接返回 bytes
    if (alias === '__PASSTHROUGH__') {
        return {
            type: 'bytes',
            data: buf
        }
    }

    // HEX
    if (alias === '__HEX__') {
        return {
            type: 'text',
            data: buf.toString('hex').toUpperCase().match(/.{1,2}/g).join(' ')
        }
    }

    // Auto：直接返回，不走后面逻辑（关键优化点）
    if (norm === 'auto') {
        const detected: string = resolveAlias(detectEncoding(header, buf))
        return {
            type: 'text',
            data: smartDecode(buf, detected)
        }
    }

    // 👉 普通编码
    const targetEnc: string = resolveAlias(encoding)
    try {
        if (iconv.encodingExists(targetEnc)) {
            // ★ 2026-10-21：绝不把整包内容打进日志（20MB 报文会把主进程卡住，且泄露原始数据）
            return {
                type: 'text',
                data: iconv.decode(buf, targetEnc)
            }
        }

        return {
            type: 'text',
            data: buf.toString('utf8')
        }

    } catch {
        return {
            type: 'text',
            data: iconv.decode(buf, 'iso-8859-1')
        }
    }
}

/*编码入口*/
function encode(input: any, encoding: string = 'utf8', header: string = '' ): any {
    let alias: string = resolveAlias(encoding)

    // ─────────────────────────
    // Auto：优先从 header 推断目标编码
    // ─────────────────────────
    if (alias === '__auto__') {
        if (Buffer.isBuffer(input) || input instanceof Uint8Array) {
            const detectedName: string = detectEncoding(header, input)
            const detectedAlias: string = resolveAlias(detectedName)
            //  用评分选最佳解码
            const text: string = smartDecode(Buffer.from(input), detectedAlias)

            //  再用 detectedEnc 重新编码（而不是 utf8）
            return {
                type: 'bytes',
                data: iconv.encode(text, detectedAlias)
            }
        }
    }

    // ─────────────────────────
    // HEX（优先）
    // ─────────────────────────
    if (alias === '__HEX__') {
        if (typeof input === 'string') {
            const clean: string = input.replace(/\s+/g, '')
            //  HEX 合法性校验（加在这里）
            if (!/^[0-9a-fA-F]*$/.test(clean)) {
                return { type:'bytes', data: Buffer.alloc(0), error:'Invalid HEX' }
            }

            if (clean.length % 2 !== 0) {
                return { type:'bytes', data: Buffer.alloc(0), error:'HEX length must be even' }
            }

            return {
                type: 'bytes',
                data: Buffer.from(clean, 'hex')
            }
        }
        if (Buffer.isBuffer(input) || input instanceof Uint8Array) {
            return {
                type: 'bytes',
                data: Buffer.from(input)
            }
        }
        return {
            type: 'bytes',
            data: Buffer.alloc(0)
        }
    }

    // ─────────────────────────
    // PASSTHROUGH
    // ─────────────────────────
    if (alias === '__PASSTHROUGH__') {
        return {
            type: 'bytes',
            data: Buffer.isBuffer(input) ? input : Buffer.from(input || '')
        }
    }

    // ─────────────────────────
    // ⭐ 核心：统一转 string 再编码
    // ─────────────────────────
    let text: string = ''

    // 👉 bytes → string（强制 UTF-8 解码）
    if (Buffer.isBuffer(input) || input instanceof Uint8Array) {
        const detectedEnc: string = detectEncoding(header, input)
        text = smartDecode(Buffer.from(input), detectedEnc)
    }
    // 👉 string 直接用
    else if (typeof input === 'string') {
        text = input
    }
    else {
        return {
            type: 'bytes',
            data: Buffer.alloc(0)
        }
    }

    // ─────────────────────────
    // string → bytes
    // ─────────────────────────
    const enc: string = alias || 'utf8'

    try {
        if (iconv.encodingExists(enc)) {
            return {
                type: 'bytes',
                data: iconv.encode(text, enc)
            }
        }
    } catch {}

    // fallback
    return {
        type: 'bytes',
        data: Buffer.from(text, 'utf8')
    }
}

/**
 * chardet 返回的编码名 → ENCODING_CONFIG 展示名
 * chardet 常见输出：'UTF-8', 'windows-1252', 'Shift_JIS', 'EUC-KR' 等
 * 大部分和我们的展示名一致，只需处理少数差异
 */
function chardetNameToDisplay(chardetName: string): string {
    const map: Record<string, string> = {
        'windows-1250': 'Windows-1250',
        'windows-1251': 'Windows-1251',
        'windows-1252': 'Windows-1252',
        'windows-1253': 'Windows-1253',
        'windows-1254': 'Windows-1254',
        'windows-1255': 'Windows-1255',
        'windows-1256': 'Windows-1256',
        'windows-1257': 'Windows-1257',
        'windows-1258': 'Windows-1258',
        'iso-8859-1':   'Latin1',
        'iso-8859-2':   'ISO-8859-2',
        'gbk':          'GBK',
        'gb2312':       'GB2312',
        'gb18030':      'GB18030',
        'big5':         'Big5',
        'euc-jp':       'EUC-JP',
        'euc-kr':       'EUC-KR',
        'shift_jis':    'Shift_JIS',
        'koi8-r':       'KOI8-R',
        'koi8-u':       'KOI8-U',
        'ibm866':       'IBM866',
        'tis-620':      'TIS-620',
    }
    const key: string = chardetName.toLowerCase()
    return map[key] ?? chardetName  // 找不到就原样返回（UTF-8、UTF-16LE 等本来就对）
}

/** file:// 路径 → 系统绝对路径 */
function fileUrlToPath(filePath: string): string {
    if (!filePath) throw new Error('文件路径为空')
    if (filePath.startsWith('file://')) {
        return decodeURIComponent(new URL(filePath).pathname)
            .replace(/^\/([A-Za-z]:)/, '$1')  // 修复 Windows 路径
    }
    return filePath
}

export {  ENCODING_CONFIG,
    ENCODING_ALIAS,
    resolveAlias
};
/*
module.exports = {
    ENCODING_CONFIG,
    ENCODING_ALIAS,
    resolveAlias
};

export {};*/
