/**
 * 文件名: bruteForce/bruteSamples.ts
 * 功能: 「载入示例」用的多格式报文样例（2026-10-08，用户需求：每点一次换一种，循环）
 *
 * 用户的原始诉求："载入示例那个按钮，每点击一次自动换一种示例，比如说有表单提交、json、
 * 上传数据包等多种示例，每点一次就换一种格式的数据包示例一直循环。"
 *
 * 为什么单独放一个 `.ts` 模块（而不是内联在 .vue 里）：
 *   ① 样例是**协议文本**不是界面文案（不进语言包），但它的正确性必须能被单测验证 ——
 *      内联在组件里就只能测源码字符串；
 *   ② `Content-Length` 手写极易与实际体不一致：示例是给用户抄格式用的，抄出来的第一份就报错，
 *      比没有示例更糟。所以这里**由体的字节数自动算出**，并有护栏钉住"与线上口径一致"
 *      （发送前 `toCrlf` 会把换行统一成 CRLF，故长度按 CRLF 形态算）。
 */

/** 一行一个示例的稳定标识（给测试与 :key 用；界面不显示，故不进语言包） */
export type BruteSampleId = 'form' | 'json' | 'multipart' | 'query' | 'xml'

export interface BruteSample {
    id: BruteSampleId
    /** 完整报文（CRLF；发送前 toCrlf 也是同一形态，故 Content-Length 直接按它算就是对的） */
    text: string
}

/** multipart 的 boundary（出现在分隔行与 Content-Type 两处，必须同一份） */
export const MULTIPART_BOUNDARY = '----TestSecScanBoundary7MA4YWxkTrZu0gW'

/** UTF-8 字节数（Content-Length 口径；示例含中文时按字节而不是字符数） */
export function utf8ByteLength(text: string): number {
    return new TextEncoder().encode(String(text ?? '')).length
}

/** 拼一条报文：起始行 + 头 + 空行 + 体；有体时自动补 `Content-Length`（放在头末尾，紧邻空行） */
function packet(method: string, target: string, headers: string[], body = ''): string {
    const lines = [`${method} ${target} HTTP/1.1`, ...headers]
    if (body) lines.push(`Content-Length: ${utf8ByteLength(body)}`)
    lines.push('Connection: close')
    if (body) lines.push('', body)
    return lines.join('\r\n')
}

const UA = 'User-Agent: Mozilla/5.0 (TestSecScan)'

/** 表单提交（application/x-www-form-urlencoded）—— 最常见的登录包 */
const SAMPLE_FORM = packet('POST', '/login', [
    'Host: example.com',
    UA,
    'Content-Type: application/x-www-form-urlencoded',
], 'username=admin&password=123456')

/** JSON 体（application/json）—— 把某个值设为变量时，「JSON 转义」正是为它准备的 */
const SAMPLE_JSON = packet('POST', '/api/login', [
    'Host: example.com',
    UA,
    'Content-Type: application/json; charset=UTF-8',
    'Accept: application/json',
], '{"username":"admin","password":"123456"}')

/** 文件上传（multipart/form-data）—— 体是多行且必须与 boundary 完全对应 */
const SAMPLE_MULTIPART = packet('POST', '/upload.php', [
    'Host: example.com',
    UA,
    `Content-Type: multipart/form-data; boundary=${MULTIPART_BOUNDARY}`,
], [
    `--${MULTIPART_BOUNDARY}`,
    'Content-Disposition: form-data; name="file"; filename="1.php"',
    'Content-Type: application/octet-stream',
    '',
    '<?php echo 1; ?>',
    `--${MULTIPART_BOUNDARY}`,
    'Content-Disposition: form-data; name="submit"',
    '',
    'Upload',
    `--${MULTIPART_BOUNDARY}--`,
].join('\r\n'))

/** GET 查询串（爆破查询参数时用；无体故无 Content-Length） */
const SAMPLE_QUERY = packet('GET', '/search?q=admin&page=1', [
    'Host: example.com',
    UA,
    'Accept: text/html,application/xhtml+xml',
])

/** XML 体（部分老接口 / SOAP 用） */
const SAMPLE_XML = packet('POST', '/api/user', [
    'Host: example.com',
    UA,
    'Content-Type: text/xml; charset=UTF-8',
], [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<user><name>admin</name><pass>123456</pass></user>',
].join('\r\n'))

/** 全部示例（顺序 = 点击顺序；常用格式在前） */
export const BRUTE_SAMPLES: BruteSample[] = [
    { id: 'form', text: SAMPLE_FORM },
    { id: 'json', text: SAMPLE_JSON },
    { id: 'multipart', text: SAMPLE_MULTIPART },
    { id: 'query', text: SAMPLE_QUERY },
    { id: 'xml', text: SAMPLE_XML },
]

/**
 * 取第 `index` 个示例并给出**下一次**该用的下标（越界自动取模 → 一直循环）。
 * 抽成纯函数是为了让"每点一次换一种、点满一圈回到第一个"这条行为可被单测钉住。
 */
export function nextSample(index: number): { text: string; index: number; id: BruteSampleId } {
    const n = BRUTE_SAMPLES.length
    const i = ((Math.trunc(index) % n) + n) % n
    const cur = BRUTE_SAMPLES[i]
    return { text: cur.text, index: (i + 1) % n, id: cur.id }
}
