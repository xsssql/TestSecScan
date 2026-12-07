// ============================================================================
// packetLoading.ts —— 报文框「请求/响应」两侧各自的装载状态（2026-10-21 新增）
// ============================================================================
//
// 背景（用户 2026-10-21 反馈）：
//   高亮报文框（请求内容/响应内容）在 Worker/主进程异步解码、或分块插入大文本时，
//   编辑器会先空白一段时间；此前只有「数据包重放」有大报文进度条，其它模块没有任何
//   提示，用户无法区分「正在加载」还是「程序坏了 / 读取失败」。
//
// 用法（每侧一个实例，模板里绑定 `:loading="reqLoading"`）：
//   const { loading: reqLoading, begin: beginReq } = usePacketSideLoading()
//   async function loadRequest() {
//     const done = beginReq()
//     try { ... await decode ... } finally { done() }
//   }
//
// 竞态：用户快速切行/切包时，较早的装载可能后完成；`begin()` 返回的 done 只会关闭
// **最新一次**装载的 loading（内部序号），不会把新一轮的进度条提前关掉。
// ============================================================================
import { ref, type Ref } from 'vue'

export interface PacketSideLoading {
  /** 是否正在装载（直接绑定 PacketLoadingBar / :loading） */
  loading: Ref<boolean>
  /** 开始一次装载；返回结束函数（幂等，只有最新一次生效） */
  begin(): () => void
  /** 立即结束（卸载/清空时用，会让在途结果不再影响界面） */
  reset(): void
}

export function usePacketSideLoading(): PacketSideLoading {
  const loading = ref(false)
  let seq = 0

  return {
    loading,
    begin(): () => void {
      const current = ++seq
      loading.value = true
      return () => {
        if (current === seq) loading.value = false
      }
    },
    reset(): void {
      seq++
      loading.value = false
    },
  }
}
