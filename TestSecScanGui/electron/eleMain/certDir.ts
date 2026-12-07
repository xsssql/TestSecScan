/**
 * certDir.ts —— GUI 证书目录归拢 + 旧目录一次性迁移（2026-09-22）
 *
 * ============================================================================
 * 与 Go 侧 `TestSecTcpSec/tcpsec/certdir.go` **同构**（四端约定必须一致）
 * ============================================================================
 * 除 mitm 代理证书外，四端证书全部归拢到 `<运行目录>/certs/<服务>/`：
 *   控制器 v2 PKI   certs/tcpsec
 *   控制器 API      certs/apiHttps
 *   签名密钥        certs/wasm
 *   扫描节点身份    certs/scannode
 *   AiAgent 身份    certs/aiagent
 *   GUI 身份        certs/gui
 *
 * 历史默认值是相对 CWD 的裸路径（GUI 为 `GuiConfig/certs`），这里做两件事：
 *   1. 把"历史默认值"识别为**未自定义** → 改用新默认目录（顺带修掉 CWD 漂移）；
 *   2. 新目录不存在而旧目录存在时，把旧目录**整体改名**过去（rename）。
 *      证书搬不过去会被当成"首次注册"重新生成，本机就要重新走注册流程。
 *
 * 绝对路径视为运维显式指定：原样使用，不迁移、不干预。
 */

import path from 'path'
import fs from 'fs'

/** 证书根目录名（相对运行目录） */
export const CERT_ROOT_REL = 'certs'

/** 某个服务在证书根下的相对目录，如 certDirRel('gui') = 'certs/gui' */
export function certDirRel(service: string): string {
  return `${CERT_ROOT_REL}/${service}`
}

/** 旧证书目录 → 新证书目录的一次性迁移（保守：新目录已存在 / 旧目录不存在 / rename 失败都不动） */
export function migrateLegacyCertDir(rootDir: string, newDir: string, legacyDefaults: string[]): void {
  try {
    if (fs.existsSync(newDir)) return // 新目录已就绪，不覆盖
    for (const rel of legacyDefaults) {
      if (!rel) continue
      const oldDir = path.isAbsolute(rel) ? rel : path.join(rootDir, rel)
      let st: fs.Stats
      try {
        st = fs.statSync(oldDir)
      } catch {
        continue
      }
      if (!st.isDirectory()) continue
      try {
        fs.mkdirSync(path.dirname(newDir), { recursive: true })
        fs.renameSync(oldDir, newDir)
      } catch {
        /* 跨盘等：保持不动，由调用方按"首次注册"重新生成 */
      }
      return
    }
  } catch {
    /* 迁移失败绝不能阻断启动 */
  }
}

/**
 * 解析证书目录：空值/历史默认值 → `<rootDir>/certs/<service>`（并迁移旧目录）；
 * 相对路径 → 相对 rootDir；绝对路径 → 原样。
 *
 * 为什么"新默认值本身"也算未自定义（2026-09-22 事故修复，与 Go 侧 `tcpsec.ResolveCertDir` 同构）：
 * 调用点写法是 `resolveCertDir(root, getYaml('config.TcpSec.CertDir', certDirRel('gui')), ...)`，
 * YAML 里没有该键时 getYaml 返回的正是**新默认值**（非空），旧实现据此当成"运维自定义的相对路径"，
 * **迁移分支永远不会执行** → 旧目录原样留着、本端重新注册（身份不连续）。
 */
export function resolveCertDir(
  rootDir: string,
  configured: string,
  service: string,
  legacyDefaults: string[] = []
): string {
  const cfg = String(configured ?? '').trim()
  const norm = (p: string): string => path.normalize(p)
  const isLegacy = cfg !== '' && legacyDefaults.some((d) => norm(d) === norm(cfg))
  const isNewDefault = cfg !== '' && norm(cfg) === norm(certDirRel(service))
  if (cfg === '' || isLegacy || isNewDefault) {
    const newDir = path.join(rootDir, certDirRel(service))
    migrateLegacyCertDir(rootDir, newDir, legacyDefaults)
    return newDir
  }
  return path.isAbsolute(cfg) ? cfg : path.join(rootDir, cfg)
}
