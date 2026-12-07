// bwip-js 的 exports 映射未在默认条件下暴露 types，这里补充本项目使用到的最小类型
declare module 'bwip-js' {
  interface BwipJsRenderOptions {
    bcid: string          // 条码类型（code128 / ean13 / qrcode 等）
    text: string          // 条码内容
    scale?: number        // 缩放倍数
    height?: number       // 条高度（不含文字）
    includetext?: boolean // 是否在条码下方显示文字
    textxalign?: string
    backgroundcolor?: string
    padding?: number
    paddingwidth?: number
    paddingheight?: number
    [key: string]: any
  }

  function toCanvas(canvas: HTMLCanvasElement, opts: BwipJsRenderOptions): Promise<HTMLCanvasElement>
  function toSVG(opts: BwipJsRenderOptions): string

  const bwipjs: {
    toCanvas: typeof toCanvas
    toSVG: typeof toSVG
  }

  export default bwipjs
}
