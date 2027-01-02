/** Hosts/DNS 管理工具的共享类型 */

/** 编辑态网卡（DnsText=每行一个 DNS 的文本框内容；Name=__global__ 为全局兜底条目） */
export interface AdapterEdit {
  Name: string
  Index: number
  DnsText: string
}

/** GetSetConfig 推送收集的节点实例（多实例按唯一 UUID 各占一项） */
export interface NodeEntry {
  uuid: string
  name: string
  hostname: string
}
