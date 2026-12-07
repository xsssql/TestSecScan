// qrcode 包自身未带类型声明，这里补充最小类型（仅本项目使用到的 API）
declare module 'qrcode' {
  interface QRCodeToDataURLOptions {
    errorCorrectionLevel?: 'L' | 'M' | 'Q' | 'H'
    margin?: number
    width?: number
    color?: {
      dark?: string
      light?: string
    }
  }

  function toDataURL(text: string, options?: QRCodeToDataURLOptions): Promise<string>
  function toCanvas(canvas: HTMLCanvasElement, text: string, options?: QRCodeToDataURLOptions): Promise<unknown>

  const QRCode: {
    toDataURL: typeof toDataURL
    toCanvas: typeof toCanvas
  }

  export default QRCode
}
