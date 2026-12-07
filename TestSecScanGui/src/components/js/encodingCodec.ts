/**
 * @file encodingCodec.ts
 * @description 条码/二维码工具模块（生成 + 识别）
 *
 * 依赖：
 *   - qrcode        → 二维码生成（纯 JS，浏览器/Node 通用）
 *   - bwip-js       → 一维条码生成（CODE128 等，浏览器 canvas 渲染）
 *   - @zxing/library→ 条码/二维码识别（从 ImageData 解码，支持 QR/CODE128/EAN13 等）
 *
 * 说明：
 *   - 生成：文本 → PNG dataURL（供弹窗展示 / 保存图片）
 *   - 识别：图片字节 → ImageData → zxing 解码 → 文本
 */

import QRCode from 'qrcode'
import bwipjs from 'bwip-js'
import {
  MultiFormatReader,
  BinaryBitmap,
  HybridBinarizer,
  RGBLuminanceSource,
  DecodeHintType,
  BarcodeFormat,
} from '@zxing/library'

// ── 类型 ──────────────────────────────────────────────────────────
export type BarcodeKind = 'qr' | 'barcode'

/**
 * 生成二维码 PNG dataURL。
 * @param {string} text - 二维码内容
 * @returns {Promise<string>} data:image/png;base64,...
 */
export async function generateQrDataUrl(text: string): Promise<string> {
  if (!text.trim()) throw new Error('二维码内容不能为空')
  return await QRCode.toDataURL(text, {
    errorCorrectionLevel: 'M',
    margin: 2,
    width: 320,
    color: { dark: '#000000', light: '#ffffff' },
  })
}

/**
 * 生成一维条码（默认 CODE128，支持全部 ASCII）PNG dataURL。
 * @param {string} text - 条码内容
 * @returns {Promise<string>} data:image/png;base64,...
 */
export async function generateBarcodeDataUrl(text: string): Promise<string> {
  if (!text.trim()) throw new Error('条码内容不能为空')
  const canvas = document.createElement('canvas')
  await bwipjs.toCanvas(canvas, {
    bcid: 'code128',          // CODE128：支持全部 ASCII 字符
    text,
    scale: 3,
    height: 10,
    includetext: true,
    textxalign: 'center',
    backgroundcolor: 'FFFFFF',
  })
  return canvas.toDataURL('image/png')
}

/**
 * 图片字节 → ImageData（绘制到离屏 canvas 后取像素）。
 * @param {Uint8Array} bytes - 图片文件字节（PNG/JPEG 等）
 * @returns {Promise<ImageData>}
 */
export async function loadImageData(bytes: Uint8Array): Promise<ImageData> {
  const blob = new Blob([bytes as BlobPart], { type: 'image/png' })
  const url = URL.createObjectURL(blob)
  try {
    const img = new Image()
    await new Promise<void>((resolve, reject) => {
      img.onload = () => resolve()
      img.onerror = () => reject(new Error('无法解析图片文件（可能不是有效的图片）'))
      img.src = url
    })
    const canvas = document.createElement('canvas')
    canvas.width = img.naturalWidth || 1
    canvas.height = img.naturalHeight || 1
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('无法创建画布上下文')
    ctx.drawImage(img, 0, 0)
    return ctx.getImageData(0, 0, canvas.width, canvas.height)
  } finally {
    URL.revokeObjectURL(url)
  }
}

/**
 * 识别图片中的条码/二维码。
 * @param {ImageData} imageData - 图片像素数据
 * @returns {Promise<string>} 识别出的文本内容
 */
export async function decodeBarcodeImage(imageData: ImageData): Promise<string> {
  // zxing RGBLuminanceSource 直接接受 canvas 的 RGBA 像素数组
  const source = new RGBLuminanceSource(
      imageData.data as Uint8ClampedArray,
      imageData.width,
      imageData.height
  )
  const bitmap = new BinaryBitmap(new HybridBinarizer(source))
  const reader = new MultiFormatReader()

  const hints = new Map<any, any>()
  hints.set(DecodeHintType.POSSIBLE_FORMATS, [
    BarcodeFormat.QR_CODE,
    BarcodeFormat.CODE_128,
    BarcodeFormat.CODE_39,
    BarcodeFormat.EAN_13,
    BarcodeFormat.EAN_8,
    BarcodeFormat.UPC_A,
    BarcodeFormat.UPC_E,
    BarcodeFormat.ITF,
    BarcodeFormat.CODABAR,
  ])
  hints.set(DecodeHintType.TRY_HARDER, true)

  try {
    const result = reader.decode(bitmap, hints)
    return result.getText()
  } catch (err: any) {
    throw new Error(`未能识别出条码/二维码：${err?.message || '图片中未找到有效条码'}`)
  }
}

/**
 * 判断文本是否为图片 Base64（dataURL 前缀或纯 Base64 且长度合理）。
 * @param {string} text
 * @returns {boolean}
 */
export function isImageBase64Text(text: string): boolean {
  const t = text.trim()
  if (/^data:image\//i.test(t)) return true
  const clean = t.replace(/\s+/g, '')
  return clean.length >= 16
      && clean.length % 4 === 0
      && /^[A-Za-z0-9+/]+=*$/.test(clean)
}

/**
 * 提取图片 Base64 字节（兼容 dataURL 前缀）。
 * @param {string} text
 * @returns {Uint8Array}
 */
export function imageBase64ToBytes(text: string): Uint8Array {
  const clean = text.trim().replace(/^data:image\/[a-zA-Z0-9.+-]+;base64,/i, '').replace(/\s+/g, '')
  const binary = atob(clean)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
  return bytes
}
