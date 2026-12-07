// ============================================================
// pageEncoding.ts 全局页面编码 store（2026-09-10 新增）
// ============================================================
// 设置 > 基础设置 > 页面编码 选中后【立即生效】，作用于全 GUI 的报文高亮编辑框
// （扫描结果 请求/响应、重放、测试验证、Hook 数据包、新建任务抓包列表等）。
//
// 用途：目标网站实际编码（如 GBK）自动识别失败时，用户手动指定页面编码，
// 报文原始字节按该编码解码为编辑器可显示的文本（UTF-8）；'Auto' 保持自动检测行为。
//
// 持久化：localStorage（本 GUI 即时可用）+ 控制器 GuiConfig（ScanSetting 切换时自动
// 调用既有 setGuiConfig 保存，跨 GUI/重启一致）。
//
// 2026-09-11 修复：decodePacketB64 支持「原文自适应」——漏洞数据包的
// RequestData/ResponseData 是原文文本（节点 buildRawRequestText 直接拼报文，非 base64），
// 旧实现 atob(原文) 失败走 catch 原样返回，页面编码选择被完全跳过（选 GBK 看不到
// 强制转码效果）。现检测非 base64 时把原文按 UTF-8（TextEncoder）还原为原始字节，
// 再走 IPC 解码链，用户选择的编码（GBK 等）对原文数据包同样强制生效。
// 当日二次修复（回归）：首版误用 latin1 截断还原字节，砍掉中文高字节导致
// UTF-8 页面在 Auto/UTF-8 下也乱码（ubå）——已改 TextEncoder 并加单元验证。
import { ref } from 'vue'
import { base64ToDisplay, AutoToDecode } from '@/components/js/tools'
import {
  decodePacketToText,
  getDomainCharset,
  learnCharsetFromPacket,
  normalizeCharset,
  type PacketDecodeResult,
} from '@/components/js/utils/packetCharset'

const KEY = 'tss.pageEncoding'

export const pageEncoding = ref<string>(localStorage.getItem(KEY) || 'Auto')

export function setPageEncoding(v: string): void {
  pageEncoding.value = v || 'Auto'
  try {
    localStorage.setItem(KEY, pageEncoding.value)
  } catch { /* 存储失败不影响显示 */ }
}

// 判断是否合法 base64（允许换行；正文含 '?' ':' ' ' 等字符即非 base64）
const B64_RE = /^[A-Za-z0-9+/\r\n]+={0,2}$/
function looksLikeBase64(s: string): boolean {
  if (!s) return false
  const compact = s.replace(/[\r\n]/g, '')
  if (!compact || compact.length < 8) return false
  return B64_RE.test(compact)
}

// 原文文本 → 原始字节（2026-09-11 修复回归）。
// 数据链路：Go string（合法 UTF-8）→ json.Marshal → JS 字符串（正确的 UTF-16），
// 因此必须用 TextEncoder 按 UTF-8 还原——与 Go 侧原始字节一致。
// ⚠️ 上一版用 charCodeAt & 0xFF（latin1）截断了中文的高字节（'你'0x4F60 → 0x60），
// 导致 UTF-8 页面在 Auto/UTF-8 下也显示乱码（如 ubå）——已废弃。
// ⚠️ 已知边界：若原始响应体本身是 GBK 等非 UTF-8 字节，Go json.Marshal 会把无效
// UTF-8 字节替换为 U+FFFD（信息在 JSON 传输时已丢失，原文路径无法恢复）——此场景
// 请用漏洞详情「原始」视图（requestB64 为真 base64，字节无损，编码选择可正常生效）。
function plainTextToBytes(s: string): Uint8Array {
  return new TextEncoder().encode(s)
}

// 拆分 HTTP 报文 头/体（与 tools.ts base64ToDisplay 同款逻辑，但输入为字节）
function splitHttpBytes(bytes: Uint8Array): { headerText: string, separator: string, bodyBytes: Uint8Array, found: boolean } {
  let sepIdx = -1
  let sepLen = 4
  for (let i = 0; i < bytes.length - 3; i++) {
    if (bytes[i] === 0x0d && bytes[i + 1] === 0x0a && bytes[i + 2] === 0x0d && bytes[i + 3] === 0x0a) {
      sepIdx = i; sepLen = 4; break
    }
  }
  if (sepIdx === -1) {
    for (let i = 0; i < bytes.length - 1; i++) {
      if (bytes[i] === 0x0a && bytes[i + 1] === 0x0a) {
        sepIdx = i; sepLen = 2; break
      }
    }
  }
  if (sepIdx === -1) {
    return { headerText: '', separator: '', bodyBytes: bytes, found: false }
  }
  const headerText = new TextDecoder('latin1').decode(bytes.slice(0, sepIdx))
  const separator = sepLen === 4 ? '\r\n\r\n' : '\n\n'
  return { headerText, separator, bodyBytes: bytes.slice(sepIdx + sepLen), found: true }
}

// 报文 base64/原文 → 显示文本（按全局页面编码；主进程 iconv 转换，Auto=自动检测）。
// 2026-09-11：非 base64 输入（漏洞数据包原文）按 latin1 还原字节后走同一条 IPC 解码链，
// 保证用户显式选择的编码对原文数据包同样强制生效（GBK 解 UTF-8 内容 → 应见乱码）。
//
// 2026-10-15：兼容「解码元信息返回裸字符串」——`decodePacketB64Meta` 的原文分支曾直接
// `return AutoToDecode(...)`（string），此时 `.text` 为 undefined，调用方 setValue 后整框空白。
// 契约已在源头修正；这里再兜一层：宁可原样用这个字符串，也不要把用户的报文清成空白。
export async function decodePacketB64(b64: string, opts?: { host?: string }): Promise<string> {
  const meta = await decodePacketB64Meta(b64, opts)
  return typeof meta === 'string' ? meta : (meta?.text ?? '')
}

// 带元信息版:charset=实际使用的解码编码(徽章显示用,'AUTO'=主进程评分),binary=二进制包
// (latin1 直显,发送侧须按 latin1 逐字节还原)。逻辑与拦截数据包 tab 同一条共享链。
//
// ⚠️ 返回类型契约（2026-10-15 修）：**任何分支都必须返回 PacketDecodeResult 对象**。
// `decodePacketB64` 取的是 `.text`；原文分支若直接 `return AutoToDecode(...)`（它返回 string），
// `.text` 就是 `undefined` ⇒ 组件 `editor.setValue(undefined)` ⇒ **编辑器整框空白**。
// 这正是「扫描结果 > 漏洞详情 > 请求/响应 一直空白」的根因：base64 路径返回对象（正常），
// 而扫描结果的数据包是**原文文本**（节点 buildRawRequestText 直接拼报文），恰好全走原文分支。
// TS 不在 vite build 里做类型检查，所以这个类型违约编译期完全静默。
// 护栏：tests/vulnPacketDecode.test.ts。
export async function decodePacketB64Meta(b64: string, opts?: { host?: string }): Promise<PacketDecodeResult> {
  if (!b64) return { text: '', charset: '', binary: false }
  // 原文分支统一出口：文本包恒为 binary=false；charset 口径与 decodePacketToText 一致（Auto → 'AUTO'）
  const asTextResult = (text: string, enc: string): PacketDecodeResult => ({
    text: text || '',
    charset: (!enc || enc === 'Auto' || enc === 'auto') ? 'AUTO' : normalizeCharset(enc),
    binary: false,
  })
  try {
    if (looksLikeBase64(b64)) {
      return await decodePacketToText(b64, { host: opts?.host || '' })
    }
    // 原文路径：还原字节 → 拆头/体 → 体按选定编码解码（头恒为 ASCII 不转换）
    const bytes = plainTextToBytes(b64)
    const { headerText, separator, bodyBytes, found } = splitHttpBytes(bytes)
    // 无论用户是否显式指定编码，都把本包声明登记进全局域名表（供同域无声明报文兜底）。
    const host = opts?.host || ''
    const declared = learnCharsetFromPacket({ host, headerText, raw: b64 })
    const explicit = pageEncoding.value
    // 优先级：用户显式设置 > 本包声明 > 同域名其它报文声明（域名表）> 主进程自动检测
    const enc = (explicit && explicit !== 'Auto') ? explicit : (declared || getDomainCharset(host) || 'Auto')
    if (enc === 'Auto') {
      // Auto：整体交给主进程自动检测（头部文本辅助 charset 识别），头体合并返回
      const r = await AutoToDecode({ rawBytes: bytes, encoding: 'Auto', header: '' })
      return asTextResult(r, 'Auto')
    }
    if (!found || bodyBytes.length === 0) {
      // 无头体结构（纯文本）：整体按选定编码解码
      return asTextResult(await AutoToDecode({ rawBytes: bytes, encoding: enc, header: '' }), enc)
    }
    const bodyText = await AutoToDecode({ rawBytes: bodyBytes, encoding: enc, header: headerText })
    return asTextResult(headerText + separator + bodyText.replace(/\uFFFD/g, '.'), enc)
  } catch {
    try { return { text: atob(b64), charset: '', binary: true } } catch { return { text: b64, charset: '', binary: false } }
  }
}
