// zipPack.ts —— 零依赖 ZIP 打包工具（主进程）
//
// 背景：WASM 模板页「上传构建」需要把本地源码目录 + 更新后的 meta.yaml 打包为 zip 上传，
// 项目未直接依赖 archiver 等 zip 库（仅在 pnpm store 中存在），为避免新增网络依赖，
// 这里用 Node 内置 zlib（deflateRawSync）+ 手写 ZIP 文件格式实现标准 zip 打包。
// 支持多级子目录（相对路径 / 分隔）、UTF-8 文件名（bit 11）、defalte 压缩。

import zlib from 'zlib'

// CRC32 查表（ZIP 校验用，标准多项式 0xEDB88320）
const CRC_TABLE: Uint32Array = (() => {
  const table = new Uint32Array(256)
  for (let n = 0; n < 256; n++) {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    table[n] = c >>> 0
  }
  return table
})()

// crc32 计算 Buffer 的 CRC32 校验值
function crc32(buf: Buffer): number {
  let c = 0xffffffff
  for (let i = 0; i < buf.length; i++) c = CRC_TABLE[(c ^ buf[i]) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

// dosDateTime 将 JS Date 编码为 ZIP 的 DOS 时间/日期（16 位各一段）
function dosDateTime(d: Date): { time: number; date: number } {
  const time = (d.getHours() << 11) | (d.getMinutes() << 5) | (d.getSeconds() >> 1)
  const date = ((d.getFullYear() - 1980) << 9) | ((d.getMonth() + 1) << 5) | d.getDate()
  return { time, date }
}

// ZipEntry 待打包的文件项（name 为相对路径，统一用 / 分隔）
export interface ZipEntry {
  name: string
  content: Buffer
  /**
   * Unix 权限位（可含 setuid，如 0o755 / 0o4755）。
   *
   * 为什么需要（2026-10-09 实机事故）：`createZip` 原先把中央目录的"外部属性"恒写 0，
   * 于是 **Linux/macOS 解压后所有权限位全丢** —— 三端二进制没有 +x（GUI 拉不起来，
   * supervisor 报 missing）、主程序与更新器没有 +x（双击/升级都失败）、
   * `chrome-sandbox` 也没有 setuid 位（Chromium 直接 FATAL 退出）。
   * 给定时按 ZIP 惯例写入外部属性（高 16 位 = st_mode，含 S_IFREG）并把
   * "version made by" 标成 **Unix 宿主** —— unzip / Ark / Nautilus 只在这种组合下才还原权限。
   *
   * **不给定**则沿用历史行为（外部属性 0、MS-DOS 宿主）：WASM 模板上传那条路径不需要权限位，
   * 不改变其产物字节。
   */
  mode?: number
}

/** 中央目录 external attributes：高 16 位存 st_mode（S_IFREG | 权限位） */
export function zipExternalAttrs(mode: number): number {
  // 0o100000 = S_IFREG。先乘 2^16 再 >>> 0，避免 >2^31 时 writeUInt32LE 抛错
  return ((0o100000 | (mode & 0o7777)) * 0x10000) >>> 0
}

// createZip 将文件列表打包为标准 ZIP Buffer（deflate 压缩 + UTF-8 文件名）
export function createZip(files: ZipEntry[]): Buffer {
  const chunks: Buffer[] = []       // 本地文件头 + 文件名 + 压缩数据
  const central: Buffer[] = []      // 中央目录条目
  let offset = 0                    // 当前文件数据相对 zip 起始的偏移
  const { time, date } = dosDateTime(new Date())

  for (const f of files) {
    const nameBuf = Buffer.from(f.name, 'utf8')
    const data = f.content
    const comp = zlib.deflateRawSync(data) // deflate 压缩（不含 zlib 头）
    const crc = crc32(data)
    // 该条目是否携带 Unix 权限位（决定"version made by"的宿主字节）
    const hasMode = typeof f.mode === 'number' && Number.isFinite(f.mode)

    // 本地文件头（30 字节定长 + 文件名）
    const lfh = Buffer.alloc(30)
    lfh.writeUInt32LE(0x04034b50, 0)   // 本地文件头签名
    lfh.writeUInt16LE(20, 4)           // 解压所需版本
    lfh.writeUInt16LE(0x0800, 6)       // 通用标志位 bit11：UTF-8 文件名
    lfh.writeUInt16LE(8, 8)            // 压缩方式：8=deflate
    lfh.writeUInt16LE(time, 10)        // 修改时间
    lfh.writeUInt16LE(date, 12)        // 修改日期
    lfh.writeUInt32LE(crc, 14)         // CRC32
    lfh.writeUInt32LE(comp.length, 18) // 压缩后大小
    lfh.writeUInt32LE(data.length, 22) // 原始大小
    lfh.writeUInt16LE(nameBuf.length, 26)
    lfh.writeUInt16LE(0, 28)           // 扩展区长度
    chunks.push(lfh, nameBuf, comp)

    // 中央目录条目（46 字节定长 + 文件名）
    const cd = Buffer.alloc(46)
    cd.writeUInt32LE(0x02014b50, 0)    // 中央目录签名
    // 创建版本：高字节 = 宿主系统（0=MS-DOS，3=Unix）。标 Unix 才会让解压端去读外部属性位
    cd.writeUInt16LE(hasMode ? 0x0314 : 20, 4)
    cd.writeUInt16LE(20, 6)            // 解压所需版本
    cd.writeUInt16LE(0x0800, 8)        // UTF-8 文件名标志
    cd.writeUInt16LE(8, 10)            // deflate
    cd.writeUInt16LE(time, 12)
    cd.writeUInt16LE(date, 14)
    cd.writeUInt32LE(crc, 16)
    cd.writeUInt32LE(comp.length, 20)
    cd.writeUInt32LE(data.length, 24)
    cd.writeUInt16LE(nameBuf.length, 28)
    cd.writeUInt16LE(0, 30)            // 扩展长度
    cd.writeUInt16LE(0, 32)            // 注释长度
    cd.writeUInt16LE(0, 34)            // 起始磁盘号
    cd.writeUInt16LE(0, 36)            // 内部属性
    cd.writeUInt32LE(hasMode ? zipExternalAttrs(f.mode as number) : 0, 38) // 外部属性（Unix 权限位）
    cd.writeUInt32LE(offset, 42)       // 本地文件头偏移
    central.push(cd, nameBuf)

    offset += lfh.length + nameBuf.length + comp.length
  }

  // 中央目录结束记录（22 字节）
  const cdSize = central.reduce((n, b) => n + b.length, 0)
  const eocd = Buffer.alloc(22)
  eocd.writeUInt32LE(0x06054b50, 0)    // 结束记录签名
  eocd.writeUInt16LE(0, 4)             // 所在磁盘
  eocd.writeUInt16LE(0, 6)             // 中央目录起始磁盘
  eocd.writeUInt16LE(files.length, 8)  // 本磁盘目录条目数
  eocd.writeUInt16LE(files.length, 10) // 目录总条目数
  eocd.writeUInt32LE(cdSize, 12)       // 中央目录大小
  eocd.writeUInt32LE(offset, 16)       // 中央目录偏移
  eocd.writeUInt16LE(0, 20)            // 注释长度

  return Buffer.concat([...chunks, ...central, eocd])
}
