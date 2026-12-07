/* renderRoute.ts —— 「渲染」入口 base64/明文路由判别（2026-11-08）
 *
 * 背景（用户报障）：数据包重放「渲染」经常空白，JSON 数据尤甚。根因是重放内存里
 * pkt.requestText/responseText 的口径不统一——Go TCP 回包存 base64，本地直发/
 * 远程节点/Hex 编辑过的包存**明文**；旧渲染入口一律按 base64 传 Worker，明文报文
 * 在 atob 处抛 InvalidCharacterError → 上层 catch{} 静默置空 → iframe 空白。
 *
 * 本模块只做**纯判别**（依赖 base64Text.isBase64Text 唯一口径），不碰 Worker——
 * 独立成文件是为了让单测（tests/renderBlankGuard.test.ts）能直接 import：
 * packetCodecClient.ts 带 `?worker` 导入，Node 测试进程解析不了。
 */
import { isBase64Text } from './base64Text.ts'

/** 两侧文本的存储口径：'b64'=两侧都是 base64；'text'=两侧都是明文；'mixed'=混合 */
export function routeRenderSides(requestText?: string, responseText?: string): 'b64' | 'text' | 'mixed' {
  const reqB64 = !!requestText && isBase64Text(requestText)
  const resB64 = !!responseText && isBase64Text(responseText)
  if (reqB64 && resB64) return 'b64'
  if (!reqB64 && !resB64) return 'text'
  return 'mixed'
}
