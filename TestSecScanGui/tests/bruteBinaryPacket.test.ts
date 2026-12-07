/**
 * 爆破列表「二进制数据包」字节保真单测（2026-10-09）
 *
 * 背景（用户需求）：
 *   「爆破列表 / 数据包重放 要像 新建Web任务 > 拦截数据包 一样支持二进制数据包；
 *     上传文件的数据包在文件尾部加入文字后，图片仍能正常显示」
 *
 * 报文编辑器是 CodeMirror，它按 `/\r\n?|\n/` 切行、再按 `\n` 拼回 ⇒ **整包 CRLF 归一化**。
 * 文本包无所谓（发送前 toCrlf 还原），但二进制报文体里的 0x0D/0x0A 是**数据**：
 * 归一化 = multipart 边界失效、上传的图片损坏。本文件锁住"字节保真"这条链：
 *   ① reconstructPacketBytes —— 原始字节 + 编辑器行级改动 → 重建字节（CRLF 逐字节保留）；
 *   ② binaryTemplateBytes   —— 下发字节：只有 §变量§ 界符写 UTF-8 双字节，其余字节原样；
 *   ③ latin1Bytes/latin1Text —— 0x00-0xFF 全字节往返无损（UTF-8 通道会改写 0x80-0xFF）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/bruteBinaryPacket.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  reconstructPacketBytes, binaryTemplateBytes, bytesToBase64, latin1Bytes, latin1Text, toLf,
} from '../src/components/js/utils/bruteForce/bruteTemplate.ts'

const enc = new TextEncoder()

/** 造一个真实形状的 multipart 上传报文（PNG 体里含 0x0D/0x0A/0xA7，专治各种"顺手归一化"） */
function buildUploadPacket(): Uint8Array {
  const png = new Uint8Array([
    0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, // PNG 签名（含 \r\n 与孤立 \n）
    0xA7, 0xA7, 0x00, 0xFF, 0x1A, 0x0A, 0x0D, 0x0A, // 含孤立 LF/CR、0xA7、NUL、0xFF
    0x00, 0x01, 0x02, 0x80, 0x90, 0xA0, 0xB0, 0xC0,
  ])
  const head = 'POST /upload.php HTTP/1.1\r\n' +
    'Host: t.example.com\r\n' +
    'Content-Type: multipart/form-data; boundary=----X\r\n' +
    'Content-Length: 999\r\n\r\n'
  const body = '------X\r\n' +
    'Content-Disposition: form-data; name="file"; filename="a.png"\r\n' +
    'Content-Type: image/png\r\n\r\n'
  const tail = '\r\n------X--\r\n'
  const out = new Uint8Array(enc.encode(head).length + enc.encode(body).length + png.length + enc.encode(tail).length)
  let o = 0
  for (const part of [enc.encode(head), enc.encode(body), png, enc.encode(tail)]) { out.set(part, o); o += part.length }
  return out
}

/** 还原原始包的 latin1 文本（编辑器装载后的形态） */
function editorTextOf(bytes: Uint8Array): string {
  return toLf(latin1Text(bytes))
}

test('latin1Bytes/latin1Text：0x00-0xFF 全字节往返无损（UTF-8 通道做不到）', () => {
  const all = new Uint8Array(256)
  for (let i = 0; i < 256; i++) all[i] = i
  const round = latin1Bytes(latin1Text(all))
  assert.deepEqual(Array.from(round), Array.from(all))

  // 反例留证：UTF-8 通道会把 0x80-0xFF 变 2 字节 —— 这正是"必须走 latin1"的原因
  assert.equal(enc.encode(latin1Text(all)).length, 256 + 128)
})

test('reconstructPacketBytes：未编辑 ⇒ 原字节原样返回（连引用都不换）', () => {
  const pkt = buildUploadPacket()
  const edit = editorTextOf(pkt)
  const out = reconstructPacketBytes(pkt, edit)
  assert.equal(out, pkt)                       // 同一引用 = 零拷贝零改动
  assert.deepEqual(Array.from(out), Array.from(pkt))
})

test('reconstructPacketBytes：文件尾部追加文字 ⇒ 图片字节与 multipart 边界逐字节不变', () => {
  const pkt = buildUploadPacket()
  const edit = editorTextOf(pkt)
  // 用户操作：在报文**尾部**（闭合边界之后）追加一行内容
  const edited = edit + '<?php system($_GET[1]); ?>'
  const out = reconstructPacketBytes(pkt, edited)
  const text = latin1Text(out)

  // ① 原报文整体仍是前缀（含 PNG 体里的 0x0D/0x0A/0xA7/NUL 全部原样）
  const origText = latin1Text(pkt)
  assert.equal(text.slice(0, origText.length), origText)
  // ② 追加内容在尾部
  assert.equal(text.slice(origText.length), '<?php system($_GET[1]); ?>')
  // ③ multipart 边界仍是 CRLF（这是"服务端还能解析出图片"的前提）
  assert.ok(text.includes('\r\n------X--\r\n'))
  assert.ok(!text.includes('\n------X--\n'))
  // ④ PNG 签名里的孤立 \n 没被改成 \r\n
  assert.ok(text.includes('\x89PNG\r\n\x1a\n'))
  // ⑤ 长度只多了追加的那串（说明没有别的字节被"顺手改写"）
  assert.equal(out.length, pkt.length + '<?php system($_GET[1]); ?>'.length)
})

test('reconstructPacketBytes：在文件体内部插入字节 ⇒ 头尾原字节切片不变', () => {
  const pkt = buildUploadPacket()
  const edit = editorTextOf(pkt)
  // 用户操作：在 PNG 签名那一行之后（行首）插入一行 marker
  const at = edit.indexOf('\x89PNG')
  const nl = edit.indexOf('\n', at)
  const inserted = 'MARKER\r\n'
  const edited = edit.slice(0, nl + 1) + inserted + edit.slice(nl + 1)
  const out = reconstructPacketBytes(pkt, edited)
  const text = latin1Text(out)
  const origText = latin1Text(pkt)

  assert.ok(text.includes('MARKER\r\n'))
  // 插入点之前的头段逐字节等于原文（跨索引空间比较一律用**唯一锚点**，避免 LF/CRLF 索引混淆）
  const headAnchor = '\x89PNG\r\n'
  const hn = origText.indexOf(headAnchor) + headAnchor.length
  assert.equal(text.slice(0, text.indexOf(headAnchor) + headAnchor.length), origText.slice(0, hn))
  // 插入点之后的尾段逐字节等于原文
  const tailAnchor = '\r\n------X--\r\n'
  assert.equal(text.slice(text.indexOf(tailAnchor)), origText.slice(origText.indexOf(tailAnchor)))
  // 只有插入的那串是新增字节
  assert.equal(out.length, pkt.length + inserted.length)
})

test('reconstructPacketBytes：删掉中间一行 ⇒ 头尾相接、其余字节不变', () => {
  const pkt = buildUploadPacket()
  const edit = editorTextOf(pkt)
  const lines = edit.split('\n')
  const gone = 'Host: t.example.com'
  const idx = lines.indexOf(gone)
  assert.ok(idx >= 1)
  const edited = lines.filter((_, i) => i !== idx).join('\n')
  const out = reconstructPacketBytes(pkt, edited)
  const text = latin1Text(out)
  assert.ok(!text.includes(gone))
  // 其余行仍带 CRLF（删除不会把邻居的分隔符一起吃掉）
  assert.ok(text.includes('POST /upload.php HTTP/1.1\r\n'))
  assert.ok(text.includes('Content-Type: multipart/form-data; boundary=----X\r\n'))
})

test('reconstructPacketBytes：替换载荷 token ⇒ 只动那一段，文件字节不受影响', () => {
  const pkt = buildUploadPacket()
  const asText = latin1Text(pkt)
  // 模拟"把 filename 改成 §f§"：在原文里替换一段 ASCII
  const marker = 'filename="a.png"'
  const editedRaw = asText.replace(marker, 'filename="§f§"')
  const edited = toLf(editedRaw)
  const out = reconstructPacketBytes(pkt, edited)
  const text = latin1Text(out)
  assert.ok(text.includes('filename="§f§"'))
  // § 在字节层是**单字节 0xA7**（下发时才由 binaryTemplateBytes 补成 C2 A7）
  assert.equal(text.charCodeAt(text.indexOf('§')), 0xA7)
  // PNG 体仍是原字节
  assert.ok(text.includes('\x89PNG\r\n\x1a\n'))
})

test('binaryTemplateBytes：只有 §变量§ 界符写 UTF-8 双字节，其余 0xA7 字节原样', () => {
  // 文本里有一个真实 0xA7 字节（不构成 token）+ 一个 §var§ token
  const text = '\xA7KeepMe\xA7' // 注意：中间无第二个 §，整体恰好是一个 token
  const bytes = binaryTemplateBytes(text)
  // '\xA7KeepMe\xA7' 是合法 token（§KeepMe§）→ 两个界符各 2 字节
  assert.deepEqual(Array.from(bytes), [0xC2, 0xA7, ...Array.from(enc.encode('KeepMe')), 0xC2, 0xA7])

  // 真实的孤立 0xA7 字节（前后不是 § 配对）必须原样保留，否则图片会被改写
  const bin = latin1Text(new Uint8Array([0x89, 0x50, 0xA7, 0x0D, 0x0A, 0xA7, 0x00]))
  const out = binaryTemplateBytes(bin)
  // 该文本里没有 §[^§\r\n]{1,200}§ 形状（含 \r\n）→ 全字节 1:1
  assert.equal(out.length, bin.length)
  assert.deepEqual(Array.from(out), Array.from(latin1Bytes(bin)))

  // 真正的上传包 + 一个 token：只有 token 的两个界符各多 1 字节，其余字节 1:1
  const pkt = buildUploadPacket()
  const withTok = latin1Text(pkt).replace('filename="a.png"', 'filename="§f§"')
  const total = binaryTemplateBytes(withTok)
  assert.equal(total.length, withTok.length + 2)
  // 把 token 换成原文的 "a.png" 后，字节应当与原始包**完全一致**（证明没有别的字节被动过）
  const rebased = latin1Text(total)
    .replace('\xC2\xA7f\xC2\xA7', 'a.png')
  assert.equal(rebased, latin1Text(pkt))
})

test('bytesToBase64：与 latin1 通道一致，交给节点解码后仍是原字节', () => {
  const pkt = buildUploadPacket()
  const b64 = bytesToBase64(pkt)
  // 与 Node 的标准 base64 完全一致 ⇒ Go 侧 base64.StdEncoding.DecodeString 能原样还原
  assert.equal(b64, Buffer.from(pkt).toString('base64'))
  const back = Buffer.from(b64, 'base64')
  assert.deepEqual(Array.from(back), Array.from(pkt))
})

test('端到端：装载 → 编辑器显示 → 追加文字 → 下发字节（模板部分逐字节等于原包）', () => {
  const pkt = buildUploadPacket()
  // ① 装载：显示文本 = latin1 直显（LF 归一，与编辑器口径一致）
  const display = editorTextOf(pkt)
  assert.ok(!display.includes('\r'))           // 编辑器里没有 CR（CodeMirror 归一）
  // ② 追加文字
  const edited = display + 'XYZ'
  // ③ 重建 → 再按二进制模板编码（不变量：token 之外 1:1）
  const rebuilt = reconstructPacketBytes(pkt, edited)
  const wire = binaryTemplateBytes(latin1Text(rebuilt))
  assert.equal(wire.length, rebuilt.length)
  assert.deepEqual(Array.from(wire.subarray(0, pkt.length)), Array.from(pkt))
  assert.equal(latin1Text(wire.subarray(pkt.length)), 'XYZ')
})
