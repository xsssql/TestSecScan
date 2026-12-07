//文件路径 ./eleMain/fontService.ts
const fontList = require("font-list")
import os from "os"

// 系统优先字体
const SYSTEM_PRIORITY: Record<string, string[]> = {
    win32: [
        "Microsoft YaHei",
        "SimSun",
        "SimHei",
        "DengXian",
        "Arial",
        "Calibri"
    ],
    darwin: [
        "PingFang SC",
        "Hiragino Sans GB",
        "Songti SC",
        "Heiti SC",
        "Helvetica",
        "Arial"
    ],
    linux: [
        "Noto Sans CJK SC",
        "Noto Sans",
        "WenQuanYi Micro Hei",
        "AR PL UKai CN",
        "Droid Sans Fallback",
        "DejaVu Sans"
    ]
}

function cleanFontName(font: string): string {

    // Linux 可能出现
    // Noto Sans CJK SC,Noto Sans CJK SC Regular
    font = font.split(",")[0].trim()

    // 去掉样式
    font = font.replace(/ (Regular|Bold|Italic|Medium|Light).*$/i, "")

    return font
}

function isChineseFont(font: string): boolean {
    return /[\u4e00-\u9fa5]/.test(font)
}

function sortFonts(fonts: string[]): string[] {

    const platform: string = os.platform()
    const priority: string[] = SYSTEM_PRIORITY[platform] || []

    fonts.sort((a: string, b: string) => {

        const pa: number = priority.indexOf(a)
        const pb: number = priority.indexOf(b)

        // 系统优先字体
        if (pa !== -1 || pb !== -1) {
            if (pa === -1) return 1
            if (pb === -1) return -1
            return pa - pb
        }

        // 中文字体优先
        const aChinese: boolean = isChineseFont(a)
        const bChinese: boolean = isChineseFont(b)

        if (aChinese !== bChinese) {
            return aChinese ? -1 : 1
        }

        // 字母排序
        return a.localeCompare(b)
    })

    return fonts
}

async function getSystemFonts(): Promise<string[]> {

    const fontsRaw: string[] = await fontList.getFonts()

    // 清理
    const fonts: string[] = fontsRaw.map((f: string) => cleanFontName(f))

    // 去重
    const uniqueFonts: string[] = [...new Set(fonts)]

    // 排序
    const sorted: string[] = sortFonts(uniqueFonts)

    return sorted
}

export {
    getSystemFonts
}