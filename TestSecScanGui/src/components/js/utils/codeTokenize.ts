// ============================================================================
// codeTokenize.ts —— 代码审计结果面板：基于 CodeMirror 5 的多语言分词（2026-09-13 新增）
// ============================================================================
// 背景：面板原有的 highlightCodeLine 是手写的通用分词，只认注释/字符串/数字/一小撮关键字，
// HTML/XML/PHP 的标签、属性、CSS 选择器等完全没有覆盖 → 用户反馈「html 没有高亮效果」。
//
// 这里改用 CodeMirror 5 的 `runMode`（项目已依赖 codemirror@5 + 各语言 mode）对**整个文件**
// 分词后按行切分，可正确处理跨行的字符串/注释等；产出 CodeSeg[][] 交给纯函数
// segmentsToLineHtml 与命中区间叠加渲染。
//
// 单独成文件的原因：本模块 import 'codemirror'（依赖 navigator/document），
// 必须在 Node 单测环境之外；纯逻辑留在 codeHighlight.ts 以便 `node --experimental-strip-types` 测试。
// ============================================================================

import CodeMirror from 'codemirror'
import 'codemirror/addon/runmode/runmode.js'
// 语言模式（按需注册；php 依赖 clike/xml/htmlmixed/css/javascript）
import 'codemirror/mode/javascript/javascript.js'
import 'codemirror/mode/xml/xml.js'
import 'codemirror/mode/css/css.js'
import 'codemirror/mode/htmlmixed/htmlmixed.js'
import 'codemirror/mode/clike/clike.js'
import 'codemirror/mode/php/php.js'
import 'codemirror/mode/python/python.js'
import 'codemirror/mode/go/go.js'
import 'codemirror/mode/ruby/ruby.js'
import 'codemirror/mode/sql/sql.js'
import 'codemirror/mode/shell/shell.js'
import 'codemirror/mode/yaml/yaml.js'
import 'codemirror/mode/http/http.js'

import { cmModeForLanguage, cmStyleToClass, type CodeSeg } from './codeHighlight'

/** 超过该字节数不做语法分词（大文件分词+渲染可能卡顿；仍保留命中高亮） */
export const TOKENIZE_MAX_CHARS = 400 * 1024

/**
 * 对整份代码分词并切成「按行」的片段数组。
 * @returns 行 → 片段数组；语言无可用模式或分词失败时返回空数组（调用方回退通用分词）
 */
export function tokenizeCodeToLines(code: string, language: string): CodeSeg[][] {
  const mode = cmModeForLanguage(language)
  if (!mode) return []
  const text = String(code || '')
  if (text === '' || text.length > TOKENIZE_MAX_CHARS) return []

  const lines: CodeSeg[][] = [[]]
  const push = (chunk: string, style: string): void => {
    if (!chunk) return
    const cls = cmStyleToClass(style)
    const parts = chunk.split('\n')
    for (let i = 0; i < parts.length; i++) {
      if (i > 0) lines.push([])
      const p = parts[i]
      if (p) lines[lines.length - 1].push({ text: p, cls })
    }
  }
  try {
    // runMode 的回调 style 可能为 null（无样式）或空格分隔的多类名
    CodeMirror.runMode(text, mode as never, (chunk: string, style: string | null) => push(chunk, style || ''))
  } catch {
    return []
  }
  return lines
}
