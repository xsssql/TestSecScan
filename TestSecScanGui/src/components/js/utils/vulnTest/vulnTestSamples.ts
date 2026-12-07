/**
 * 文件名: vulnTest/vulnTestSamples.ts
 * 功能: 「测试验证」载入示例用的 **POST 多格式报文样例**（2026-10-10，用户需求：每点一次换一种，循环）
 *
 * 用户原话："在 Hex 后面增加一个载入示例按钮，每点击一次支持自动显示 POST 类型的
 *           表单提交、json、上传数据包、xml 数据包轮询切换。"
 *
 * 为什么**复用** `bruteForce/bruteSamples.ts` 而不是另写一份样例：
 *   ① 报文体（尤其 `Content-Length`）手写极易与实际字节不一致 —— 示例是给用户抄格式用的，
 *      抄出来的第一份就报错比没有示例更糟；那份样例已由 `tests/bruteSamples.test.ts` 钉住
 *      "Content-Length == 体 UTF-8 字节数"、"发送前 toCrlf 是空操作"，
 *      在这里再抄一份必然漂移（同一个坑踩第二次）。
 *   ② 用户点名的是「POST 类型」四种 —— 恰好就是那份清单里除去 GET 查询串之外的四条，
 *      所以这里只做一次**筛选**，不做复制。
 *
 * 为什么单独一个 `.ts`（而不是内联在 .vue 里）：
 *   样例是**协议文本**不是界面文案（不进语言包），但"每点一次换一种、点满一圈回到第一个"
 *   是**行为**，抽成纯函数才钉得住（内联在组件里就只能测源码字符串）。
 */

import { BRUTE_SAMPLES, type BruteSample, type BruteSampleId } from '../bruteForce/bruteSamples.ts'

/**
 * 「测试验证」可用的示例 = POST 类样例（过滤掉 GET 查询串那条）。
 *
 * 判定按**报文的起始行**（`POST ` 前缀）而不是按 `id` 白名单：
 * 将来给 `bruteSamples.ts` 追加新的 GET 样例时会自动被排除，不会静默混进"POST 轮询"。
 */
export const VULN_TEST_SAMPLES: BruteSample[] = BRUTE_SAMPLES.filter((s) => s.text.startsWith('POST '))

/** 兜底 id（样例清单恒非空；仅防"有人把筛选条件改坏"时取模崩掉） */
const FALLBACK_ID: BruteSampleId = 'form'

/**
 * 取第 `index` 个示例并给出**下一次**该用的下标（越界自动取模 → 一直循环）。
 * 与 `bruteSamples.ts` 的 `nextSample` 同一套语义，只是清单换成了 POST 子集。
 */
export function nextVulnTestSample(index: number): { text: string; index: number; id: BruteSampleId } {
    const n = VULN_TEST_SAMPLES.length
    if (n === 0) return { text: '', index: 0, id: FALLBACK_ID }
    const i = ((Math.trunc(index) % n) + n) % n
    const cur = VULN_TEST_SAMPLES[i]
    return { text: cur.text, index: (i + 1) % n, id: cur.id }
}
