// ============================================================
// 漏洞详情右侧 Tab 记忆（2026-09-09）
// ============================================================
// 记录用户在漏洞详情面板（VulnDetailPanel）中最后选中的 Tab
// （description=问题描述 / plaintext=纯文本 / request=请求 / response=响应），
// 切换漏洞/URL/数据包时恢复该 Tab，避免每查看一个漏洞都要重新点击一次。
// 模块级变量：同一页面的多个扫描结果面板实例共享同一份用户偏好。

let rememberedDetailTab = 'description'

export function getRememberedDetailTab(): string {
  return rememberedDetailTab
}

export function setRememberedDetailTab(tab: string): void {
  if (tab) {
    rememberedDetailTab = tab
  }
}
