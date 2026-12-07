/**
 * eleMain/components/deployMode.ts —— 部署模式口径的本地镜像（2026-10-19 新增）
 *
 * 「设置 > 运行配置 > 部署模式」的互联网/内网选择，控制器侧落在全局键
 * `ctl.intranetDeploy`（config/DeployMode.go）。GUI **主进程**有两个定时任务会周期性
 * 访问用户中心（升级检查 `update/ipcUpdate.ts`、三端一致性核对 `selfpush/scheduler.ts`），
 * 而它们都在渲染层拿到控制器配置**之前**就可能启动（升级检查还有 startupDelay 的定时器），
 * 所以渲染层在配置同步与保存设置时把该开关镜像落盘到本端 config.yaml
 * （键 `config.IntranetDeploy`，与 runMode.ts 同一套做法），主进程启动时读这个镜像，
 * 内网部署下**整块停掉**这两个定时任务 —— 否则重启 GUI 后仍会周期性访问 www.xsssql.com。
 *
 * 本文件**不得 import electron**（单测在纯 Node 下跑，同 runMode.ts / release.ts 约定）。
 */

/** 本地镜像使用的配置键（configManager 的 getYaml/setYaml 口径） */
export const INTRANET_DEPLOY_KEY = 'config.IntranetDeploy'

/**
 * 归一化取值：**只有显式真值**才算内网部署；缺失/脏值/异常一律按默认的「互联网部署」处理。
 * 与控制器侧默认值（ctl.intranetDeploy=false）保持同口径：全新安装零配置即可连平台。
 */
export function normalizeIntranetDeploy(v: unknown): boolean {
  return v === true || v === 'true' || v === 1 || v === '1'
}

/** 从配置读取部署模式（get 形如 configManager.getYaml；读失败按互联网部署放行） */
export function readIntranetDeploy(get: (key: string, def: unknown) => unknown): boolean {
  try {
    return normalizeIntranetDeploy(get(INTRANET_DEPLOY_KEY, false))
  } catch {
    return false
  }
}
