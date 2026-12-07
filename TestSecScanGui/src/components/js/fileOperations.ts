/**
 * @file fileOperations.ts
 * @description 文件操作模块 - 封装所有 Electron 文件系统相关操作
 *
 * 依赖 window.api?.electronAPI.fs（通过 preload.js 暴露的 Node.js fs 接口）
 * 以及 window.api?.electronAPI.crypto（Node.js crypto 接口，用于大文件哈希）
 *
 * 对外暴露：
 *   - readFileBytes(filePath)                        → Promise<{ bytes, size, ctime, mtime }>
 *   - writeFileWithBackup(filePath, data)            → Promise<{ success, filePath, backupPath? }>
 *   - writeFileDirect(filePath, data)                → Promise<void>
 *   - calculateFileHash(filePath, method, fileSize)  → Promise<string>
 *   - parseFilePath(rawPath)                         → string
 *   - isFileUrl(text)                                → boolean
 */

import { sha3_256, sha3_512, SHA3_MAX_BYTES } from './encodingTool'

// ─────────────────────────────────────────────────────────────────
// 内部：获取 Electron API 句柄
// ─────────────────────────────────────────────────────────────────

/**
 * 获取 Electron preload 暴露的文件系统 API。
 * @returns {object|null}
 */
function getFs(): any {
    return window.api?.electronAPI?.fs ?? null
}

/**
 * 获取 Electron preload 暴露的 Node.js crypto API。
 * @returns {object|null}
 */
function getCrypto(): any {
    return window.api?.electronAPI?.crypto ?? null
}

// ─────────────────────────────────────────────────────────────────
// 路径处理工具
// ─────────────────────────────────────────────────────────────────

/**
 * 将 file:// URL 或普通路径统一转为操作系统绝对路径。
 *
 * @param {string} rawPath - 可能含 file:///C:/... 前缀的路径
 * @returns {string} 干净的绝对路径
 *
 * @example
 * parseFilePath('file:///C:/test.txt') // → 'C:/test.txt'
 * parseFilePath('/home/user/test.txt') // → '/home/user/test.txt'
 */
export function parseFilePath(rawPath: string): string {
    if (!rawPath) return ''
    return rawPath.replace(/^file:\/\/\//, '').replace(/^file:\/\//, '')
}

/**
 * 判断给定字符串是否为 file:// URL。
 *
 * @param {string} text
 * @returns {boolean}
 */
export function isFileUrl(text: string): boolean {
    return typeof text === 'string' && text.startsWith('file://')
}

/**
 * 从路径中提取文件名（不含目录）。
 *
 * @param {string} filePath
 * @returns {string}
 */
export function getFileName(filePath: string): string {
    if (!filePath) return ''
    return filePath.split(/[/\\]/).pop() ?? ''
}

// ─────────────────────────────────────────────────────────────────
// 文件读取
// ─────────────────────────────────────────────────────────────────

const CHUNK_SIZE = 10 * 1024 * 1024   // 10 MB，大文件分块大小
const LARGE_FILE_LIMIT = 100 * 1024 * 1024  // 100 MB，超过此值启用分块读取

/**
 * 读取文件全部内容为 Uint8Array，支持大文件分块读取。
 *
 * @param {string} rawPath - file:// URL 或绝对路径
 * @param {Function} [onProgress] - 进度回调 (percent: number) => void
 * @returns {Promise<{ bytes: Uint8Array, size: number, ctime: Date|string, mtime: Date|string }>}
 * @throws {Error} 文件系统 API 未暴露 / 文件不存在 / 读取失败
 */
export async function readFileBytes(
    rawPath: string,
    onProgress?: (percent: number) => void
): Promise<{
    bytes: Uint8Array,
    size: number,
    ctime: any,
    mtime: any
}> {

    const fs = getFs()
    if (!fs) throw new Error('文件系统 API 未暴露，请检查 preload.js 配置')

const cleanPath = parseFilePath(rawPath)

try {
    const stats = await fs.stat(cleanPath)

    // ── 小文件：直接读取 ──
    if (stats.size < LARGE_FILE_LIMIT) {
        const buffer = await fs.readFile(cleanPath)
        onProgress?.(100)
        return {
            bytes: new Uint8Array(buffer),
            size: stats.size,
            ctime: stats.birthtime || stats.ctime,
            mtime: stats.mtime,
        }
    }

    // ── 大文件：分块读取并合并 ──
    const chunks: any[] = []
    let offset = 0

    while (offset < stats.size) {
        const length = Math.min(CHUNK_SIZE, stats.size - offset)
        const chunk = await fs.readFile(cleanPath, { start: offset, end: offset + length })
        chunks.push(new Uint8Array(chunk))
        offset += length
        onProgress?.(Math.floor((offset / stats.size) * 100))
    }

    const totalLength = chunks.reduce((sum, c) => sum + c.length, 0)
    const result = new Uint8Array(totalLength)
    let pos = 0

    for (const chunk of chunks) {
        result.set(chunk, pos)
        pos += chunk.length
    }

    return {
        bytes: result,
        size: stats.size,
        ctime: stats.birthtime || stats.ctime,
        mtime: stats.mtime,
    }

} catch (err: any) {
    throw new Error(`读取文件失败: ${err.message}`)
}
}

// ─────────────────────────────────────────────────────────────────
// 文件写入
// ─────────────────────────────────────────────────────────────────

export async function writeFileWithBackup(
    rawPath: string,
    data: Uint8Array | Buffer
): Promise<{
    success: boolean,
    filePath?: string,    // 可选
    backupPath?: string,
    error?: string
}> {

    const fs = getFs()
    if (!fs) throw new Error('文件系统 API 未暴露')

    const cleanPath = parseFilePath(rawPath)

    try {

        if (window.api?.saveFileWithBackup) {
            const result = await window.api?.saveFileWithBackup(cleanPath, data)
            if (!result.success) throw new Error(result.error || '保存失败')
            return result
        }

        let backupPath = `${cleanPath}.bak`
        let counter = 1

        while (window.api?.fileExists?.(backupPath)) {
            backupPath = `${cleanPath}.bak${counter++}`
        }

        try {
            const original = await fs.readFile(cleanPath)
            await fs.writeFile(backupPath, original)
            console.log(`[FileOps] 备份已创建: ${backupPath}`)
        } catch (e) {
            // ignore
        }

        await fs.writeFile(cleanPath, data)

        return {
            success: true,
            filePath: cleanPath,
            backupPath
        }

    } catch (err: any) {
        throw new Error(`写入文件失败: ${err.message}`)
    }
}

/**
 * 追加写入文件（不备份）。大文件流式导出用：分块 append 的峰值内存只有一块的大小。
 */
export async function appendFileDirect(
    rawPath: string,
    data: Uint8Array | Buffer
): Promise<void> {

    const fs = getFs()
    if (!fs) throw new Error('文件系统 API 未暴露')
    if (typeof fs.appendFile !== 'function') throw new Error('文件系统 API 不支持追加写')

    try {
        await fs.appendFile(parseFilePath(rawPath), data)
    } catch (err: any) {
        throw new Error(`追加写入失败: ${err.message}`)
    }
}

/**
 * 直接写入文件（不备份）。
 */
export async function writeFileDirect(
    rawPath: string,
    data: Uint8Array | Buffer
): Promise<void> {

    const fs = getFs()
    if (!fs) throw new Error('文件系统 API 未暴露')

    try {
        await fs.writeFile(parseFilePath(rawPath), data)
    } catch (err: any) {
        throw new Error(`写入文件失败: ${err.message}`)
    }
}

// ─────────────────────────────────────────────────────────────────
// 大文件哈希计算
// ─────────────────────────────────────────────────────────────────

const HASH_ALGO_MAP: any = {
    md5_32: 'md5',
    md5_16: 'md5',
    sha1: 'sha1',
    sha256: 'sha256',
    sha384: 'sha384',
    sha512: 'sha512',
    sha3_256: 'sha3-256',
    sha3_512: 'sha3-512',
}

export async function calculateFileHash(
    rawPath: string,
    method: string,
    fileSize: number,
    onProgress?: (percent: number, label: string) => void
): Promise<string> {

    const fs = getFs()

    if (!fs) throw new Error('文件系统 API 未暴露')

const cleanPath = parseFilePath(rawPath)
const algoName = HASH_ALGO_MAP[method]
if (!algoName) throw new Error(`不支持的哈希方法: ${method}`)

    try {

        // SHA3 使用纯 JS 实现，规避某些 Electron 运行时 OpenSSL 不支持 sha3 的问题
        if (method === 'sha3_256' || method === 'sha3_512') {
            if (fileSize > SHA3_MAX_BYTES) {
                throw new Error('文件过大，SHA3 纯 JS 计算较慢，建议使用 SHA256 / SHA512')
            }
            const buffer = await fs.readFile(cleanPath)
            const bytes = new Uint8Array(buffer)
            const hex = method === 'sha3_256' ? sha3_256(bytes) : sha3_512(bytes)
            onProgress?.(100, `${method.toUpperCase()} 完成`)
            return hex
        }

        // 普通哈希：主进程流式读取文件计算，避免整个文件读入内存导致卡死
        const requestId = `${Date.now()}-${Math.random().toString(36).slice(2)}`
        const offProgress = window.api?.electronAPI?.crypto?.onHashProgress?.((data: any) => {
            if (data?.requestId === requestId) {
                onProgress?.(data.percent, `计算 ${algoName.toUpperCase()} 中... ${data.percent}%`)
            }
        })
        const result = await window.api?.electronAPI?.crypto?.hashFile?.(cleanPath, algoName, 'hex', requestId)
        offProgress?.()
        if (!result?.success) throw new Error(result?.error || '哈希计算失败')
        onProgress?.(100, `${algoName.toUpperCase()} 完成`)

        let hashHex = result.hash

        if (method === 'md5_16') {
            hashHex = hashHex.substring(8, 24)
        }

        return hashHex

    } catch (err: any) {
        throw new Error(`计算哈希失败: ${err.message}`)
    }
}
