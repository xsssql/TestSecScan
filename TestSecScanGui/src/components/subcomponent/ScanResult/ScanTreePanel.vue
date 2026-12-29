<!--文件名:ScanTreePanel.vue-->
<template>
  <div class="scan-tree-panel">
    <div class="panel-header">
      <svg class="header-icon-bg" width="32" height="32" viewBox="0 0 24 24" fill="none">
        <rect width="24" height="24" rx="7" fill="url(#shield-grad)"/>
        <path d="M12 3l6 3.5v5.2c0 3.8-2.5 7.3-6 8.3-3.5-1-6-4.5-6-8.3V6.5L12 3z" stroke="#fff" stroke-width="1.3" fill="none"/>
        <path d="M9 11.5l2 2 4-4" stroke="#fff" stroke-width="1.5" fill="none" stroke-linecap="round" stroke-linejoin="round"/>
        <defs>
          <linearGradient id="shield-grad" x1="0" y1="0" x2="24" y2="24">
            <stop stop-color="#0ea5e9"/><stop offset="1" stop-color="#0369a1"/>
          </linearGradient>
        </defs>
      </svg>
      <h3 class="header-title">{{ $t('GuiHtml.Tree.ScanResults') }}</h3>
      <span class="header-count">{{ totalCount }}</span>
    </div>

    <!-- 过滤器：状态由父组件持有（父组件的上一个/下一个漏洞导航要复用同一份过滤口径） -->
    <FilterBar
        :active-filters="activeFilters"
        @update:active-filters="emit('update:active-filters', $event)"
        @remove-filter="handleRemoveFilter"
        @clear-filters="handleClearFilters"
    />

    <div class="tree-container">
      <div class="tree-root">
        <div class="tree-node root-node" @click="emit('toggle-node', 'ScanRoot')">
          <div class="node-content">
            <svg class="expand-icon" :class="{ expanded: expandedNodes.ScanRoot }" width="14" height="14" viewBox="0 0 20 20" fill="currentColor">
              <path d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z"/>
            </svg>
            <div class="node-icon node-icon-root">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>
              </svg>
            </div>
            <span class="node-label">{{ $t('ScanTree.Root.AllResults') }}</span>
            <span class="node-count">{{ totalCount }}</span>
          </div>
        </div>

        <div v-if="expandedNodes.ScanRoot" class="tree-children">
          <div v-for="result in filteredResults" :key="result.domain" class="domain-section">
            <div class="tree-node domain-node" @click="emit('toggle-node', result.domain)">
              <div class="node-content">
                <!-- 域名图标（本地生成，不依赖外部） -->
                <div class="domain-icon-wrapper" :class="getDomainColorClass(result.domain)">
                  <span class="domain-letter">{{ getDomainLetter(result.domain) }}</span>
                </div>
<!--                <svg class="expand-icon" :class="{ expanded: expandedNodes[result.domain] }" width="14" height="14" viewBox="0 0 20 20" fill="currentColor">
                  <path d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z"/>
                </svg>
                &lt;!&ndash; 域名 favicon / 默认图标 &ndash;&gt;
                <img
                    class="domain-favicon"
                    :src="getFaviconUrl(result.domain)"
                    @error="onFaviconError($event, result.domain)"
                    width="16"
                    height="16"
                />-->

                <span class="node-label">{{ result.domain }}</span>
                <span class="node-count">{{ result.vulnCount }}</span>
              </div>
            </div>

            <div v-if="expandedNodes[result.domain]" class="tree-children">
              <div v-for="vuln in result.vulnerabilities" :key="vuln.name">
                <div
                    class="tree-node vuln-node"
                    :class="[getRankIconClass(vuln.currentRank || vuln.rank), { 'vuln-node-active': isVulnSelected(vuln) }]"
                    @click="onVulnNodeClick(vuln)"
                    @contextmenu.stop.prevent="onVulnRightClick($event, vuln)"
                >
                  <div class="node-content">
                    <div class="vuln-node-left">
                      <svg class="expand-icon" :class="{ expanded: vulnerabilityExpanded[vuln.name] }" width="14" height="14" viewBox="0 0 20 20" fill="currentColor">
                        <path d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z"/>
                      </svg>

                      <div class="vuln-icon-wrapper" :title="vulnIconTitle(vuln)">
                        <!-- 2026-12-22：图标按发现来源/类型区分（AI / 版本匹配 / 主机扫描 / POC扫描），
                             等级仍由 .icon-critical/.icon-high/... 的左侧色条与图标底色表达 -->
                        <!-- AI 渗透代理 / MCP 上报：星火图标 -->
                        <svg v-if="vulnIconKindOf(vuln) === 'ai'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                          <path d="M12 3l1.7 4.3L18 9l-4.3 1.7L12 15l-1.7-4.3L6 9l4.3-1.7L12 3z"/>
                          <path d="M18.5 15.5l.8 2 2 .8-2 .8-.8 2-.8-2-2-.8 2-.8.8-2z"/>
                        </svg>
                        <!-- 版本匹配：标签/版本徽章图标 -->
                        <svg v-else-if="vulnIconKindOf(vuln) === 'cvelib'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                          <path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/>
                          <circle cx="7" cy="7" r="1.5"/>
                        </svg>
                        <!-- 主机扫描：服务器图标 -->
                        <svg v-else-if="vulnIconKindOf(vuln) === 'host'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                          <rect x="3" y="4" width="18" height="7" rx="2"/>
                          <rect x="3" y="13" width="18" height="7" rx="2"/>
                          <line x1="7" y1="7.5" x2="7.01" y2="7.5"/>
                          <line x1="7" y1="16.5" x2="7.01" y2="16.5"/>
                        </svg>
                        <!-- POC 扫描：准星/靶心图标 -->
                        <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
                          <circle cx="12" cy="12" r="8"/>
                          <circle cx="12" cy="12" r="3"/>
                          <line x1="12" y1="2" x2="12" y2="5"/>
                          <line x1="12" y1="19" x2="12" y2="22"/>
                          <line x1="2" y1="12" x2="5" y2="12"/>
                          <line x1="19" y1="12" x2="22" y2="12"/>
                        </svg>
                      </div>
                    </div>

                    <div class="vuln-node-texts">
                      <div class="vuln-line">
                        <span class="node-label font-bold-title">{{ vuln.name }}</span>
                        <!-- 扫描来源标签（2026-10-31）：主机扫描 / Web扫描（按漏洞条目判定，
                             新建Web任务勾选主机扫描的混合任务里两类标签会同时出现）；
                             CVE漏洞库版本匹配命中（VulnID=vuln-cvelib）在其上叠加「版本匹配」 -->
                        <span v-if="vuln.scanKind === 'host'" class="vuln-kind-tag kind-host">{{ $t('ScanResult.Tag.HostScan') }}</span>
                        <span v-else-if="vuln.scanKind === 'web'" class="vuln-kind-tag kind-web">{{ $t('ScanResult.Tag.WebScan') }}</span>
                        <span v-if="vuln.cveLibMatch" class="vuln-kind-tag kind-cvelib">{{ $t('ScanResult.Tag.CveLibMatch') }}</span>
                        <!-- 发现来源胶囊（2026-11-08）：漏洞级节点直接显示来源（POC扫描/AI代码审计POC/
                             SCA组件扫描…），与 URL 级 src-badge 同一套短代码与配色（SRC_I18N_KEY/SRC_CLASS）。
                             此前来源只在 URL 层显示，SCA 依赖漏洞在漏洞级节点上无从辨认 -->
                        <span v-if="vuln.sourceTag" class="src-badge" :class="urlSourceTagClass(vuln.sourceTag)"
                              :title="urlSrcTitle(vuln.sourceTag)">{{ srcTagText(vuln.sourceTag) }}</span>
                        <!-- 实时敏感信息（2026-10-09）：节点直推的**临时**命中（不入库、GUI 重启清空），
                             与常规任务结果同树展示但必须能一眼分开 —— 否则用户会以为它已入库。 -->
                        <span
                            v-if="vuln.realtime"
                            :title="$t('ScanResult.Tag.TagRealtime')"
                            style="margin-left:6px;padding:1px 6px;border-radius:9px;font-size:11px;line-height:16px;color:#b45309;background:#fef3c7;border:1px solid #fde68a;flex:0 0 auto"
                        >{{ $t('ScanResult.Tag.TagRealtime') }}</span>
                        <span v-if="vuln.textsLive" class="vuln-live-tag"
                              :title="$t('ScanResult.Tag.LiveTemplateTip')">{{ $t('ScanResult.Tag.LiveTemplate') }}</span>
                        <!-- 主机扫描组件聚合节点（2026-10-31 运维口径）：组件内全部漏洞的修复版本
                             自动汇总取**最大**——升级到该版本这一批漏洞全部消除，一次升级即可，
                             不需要按漏洞逐条升级；悬浮说明汇总语义与涉及条数 -->
                        <span v-if="vuln.isComponent && vuln.fixVersion" class="vuln-live-tag"
                              :title="$t('ScanResult.Tag.FixVersionAggregateTip', { n: vuln.cveLibCount || 0, ver: prettyFixVersion(vuln.fixVersion) })"
                        >{{ $t('ScanResult.Tag.FixVersion') }} {{ prettyFixVersion(vuln.fixVersion) }}</span>
                        <span class="node-count">{{ visibleCountFor(vuln) }}</span>
                      </div>
                    </div>
                  </div>
                </div>

                <!-- URL 列表（2026-09-11 v4：两行单视觉元素——第一行 链接图标+URL，第二行 缩进来源徽标，
                     同一 node-content 容器（同一 hover 框/背景/选中态），左侧图标区拉高覆盖两行；
                     徽标样式对齐 AI 渗透面板 ai-task-tag；逐 URL 标注支持同一漏洞多来源场景） -->
                <div v-if="vulnerabilityExpanded[vuln.name]" class="tree-children">
                  <div
                      v-for="urlData in visibleUrlsFor(vuln)"
                      :key="urlData._nodeKey || urlData.url"
                      class="tree-node url-node"
                      :class="{ active: isUrlSelected(urlData, vuln) }"
                      @click.stop="emit('select-url', urlData, vuln)"
                      @contextmenu.stop.prevent="emit('context-menu', $event, urlData, vuln)"
                  >
                    <div class="node-content url-node-content">
                      <div class="url-node-left">
                        <!-- URL 血条用 URL 自己的状态（2026-10-21）：同一漏洞下一条 URL 可能已修复、
                             另一条仍是危/高。原先取 vuln.currentRank，会让「已修复」胶囊旁边挂着红色血条。 -->
                        <div class="rank-bar" :class="getUrlRankBarClass(urlData.currentRank || urlData.rank || vuln.currentRank || vuln.rank)"></div>
                        <div class="node-icon node-icon-url" :class="'node-icon-' + urlIconKindOf(urlData, vuln)" :title="urlIconTitle(urlData, vuln)">
                          <!-- 2026-12-22：URL 级图标同样按来源/类型区分 -->
                          <svg v-if="urlIconKindOf(urlData, vuln) === 'ai'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                            <path d="M12 3l1.7 4.3L18 9l-4.3 1.7L12 15l-1.7-4.3L6 9l4.3-1.7L12 3z"/>
                            <path d="M18.5 15.5l.8 2 2 .8-2 .8-.8 2-.8-2-2-.8 2-.8.8-2z"/>
                          </svg>
                          <svg v-else-if="urlIconKindOf(urlData, vuln) === 'cvelib'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                            <path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/>
                            <circle cx="7" cy="7" r="1.5"/>
                          </svg>
                          <svg v-else-if="urlIconKindOf(urlData, vuln) === 'host'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                            <rect x="3" y="4" width="18" height="7" rx="2"/>
                            <rect x="3" y="13" width="18" height="7" rx="2"/>
                            <line x1="7" y1="7.5" x2="7.01" y2="7.5"/>
                            <line x1="7" y1="16.5" x2="7.01" y2="16.5"/>
                          </svg>
                          <svg v-else width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                            <circle cx="12" cy="12" r="8"/>
                            <circle cx="12" cy="12" r="3"/>
                            <line x1="12" y1="2" x2="12" y2="5"/>
                            <line x1="12" y1="19" x2="12" y2="22"/>
                            <line x1="2" y1="12" x2="5" y2="12"/>
                            <line x1="19" y1="12" x2="22" y2="12"/>
                          </svg>
                        </div>
                      </div>
                      <div class="url-node-texts">
                        <div class="url-line">
                          <!-- 2026-10-31 组件归组：主机漏洞的 URL 级条目展示漏洞标题（label），
                               tcp://host:port 原文保留在 title；常规漏洞 label 为空仍展示 URL -->
                          <span class="node-label url-text" :title="urlData.label || urlData.url">{{ urlData.label || urlData.url }}</span>
                        </div>
                        <!-- URL 级多标签（2026-09-11）：来源标签（POC扫描/AI自动渗透/AI代码审计POC）
                             与 AI 验证标签（AI验证成功/误报/失败）并列——一个 URL 可同时挂多个标签 -->
                        <div class="url-src-line">
                          <span class="src-badge" :class="urlSourceTagClass(urlData.sourceTag)" :title="urlSrcTitle(urlData.sourceTag)">{{ srcTagText(urlData.sourceTag) }}</span>
                          <!-- 2026-10-31 CVE库版本匹配：主机组件归组下单条 CVE 的判定来源徽标 -->
                          <span v-if="urlData.cveLibMatch" class="src-badge src-cvelib"
                                :title="$t('ScanResult.Tag.CveLibMatch')">{{ $t('ScanResult.Tag.CveLibMatch') }}</span>
                          <!-- 2026-10-15：已修复胶囊 —— 重扫未命中的记录（CurrentRank 归一为 fixed）紧跟在来源标签**之后**直示状态。
                               用户口径："如果是已修复那种漏洞，需要在 POC扫描 胶囊后面添加一个已修复胶囊"：
                               此前只能靠左侧血条颜色（绿色 bar-fixed）或展开详情看状态，一眼扫不出来。 -->
                          <span v-if="isFixedUrl(urlData)" class="src-badge src-fixed" :title="fixedTagTitle()">{{ srcTagText('fixed') }}</span>
                          <span v-if="urlData.aiVerifyTag" class="src-badge" :class="aiVerifyTagClass(urlData.aiVerifyTag)" :title="aiVerifyTagTitle(urlData)">{{ srcTagText(urlData.aiVerifyTag) }}</span>
                          <!-- 2026-09-13：AI 测试策略标签（禁止AI测试项）：AI 受禁止技能限制未实测但已构建 POC 并上报 -->
                          <span v-if="urlData.aiTestTag" class="src-badge" :class="aiTestTagClass(urlData.aiTestTag)" :title="aiTestTagTitle(urlData)">{{ srcTagText(urlData.aiTestTag) }}</span>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- 空结果 -->
          <div v-if="filteredResults.length === 0" class="empty-filter">
            <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="#cbd5e1" stroke-width="1.5">
              <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
            </svg>
            <p>{{ $t('ScanTree.Empty.NoMatch') }}</p>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FilterBar from './FilterBar.vue'
import { normAiVerifyTag } from '@/components/js/utils/aiVerifyTag'
import { isUrlNodeActive, isVulnNodeActive } from '@/components/js/utils/vulnTreeSelection'
import {
  buildScanTreeFilterIndex,
  isVulnVisible,
  visibleUrlsOf,
  visibleUrlCount,
  urlSourceIconKind,
  vulnSourceIconKind,
  type SourceIconKind,
} from '@/components/js/utils/scanTreeFilter'

const props = defineProps<{
  scanResults: any[]
  expandedNodes: any
  vulnerabilityExpanded: any
  selectedUrl: any
  selectedVulnerability: any
  // 选中的是"漏洞节点"还是"URL 节点"（2026-10-21）：两类高亮互斥，
  // 点 URL 不再连带高亮父漏洞，点漏洞也不会把某个 URL 一起点亮。
  selectionKind: 'vuln' | 'url'
  // 状态过滤条件（2026-10-21 上移到父组件）：父组件的「上一个/下一个漏洞」
  // 导航也要按同一份过滤结果取序列，否则会切到左侧树里已被过滤掉的漏洞。
  activeFilters: string[]
  // 标签过滤条件（2026-11-12）：与等级过滤同一份状态口径（右键「过滤 → 标签过滤」维护）
  activeTagFilters?: string[]
}>()

const { t } = useI18n()

// 选中态：唯一节点键优先（树重建/同名漏洞/同 URL 多实例都靠它区分），
// kind 决定高亮哪一层：'vuln' 只亮漏洞节点，'url' 只亮被点的 URL 节点。
const isVulnSelected = (vuln: any): boolean =>
    isVulnNodeActive(vuln, props.selectedVulnerability, props.selectionKind)
const isUrlSelected = (urlData: any, vuln: any): boolean =>
    isUrlNodeActive(urlData, vuln, props.selectedUrl, props.selectedVulnerability, props.selectionKind)

// 点击漏洞节点：展开/收起 + 把选中态切到"这个漏洞节点"。
// 右侧要显示内容，仍由父组件在该漏洞下挑一条 URL 选中；但左侧只高亮漏洞节点本身。
// 2026-10-21：把**过滤后仍可见**的 URL 一起传出去 —— 否则过滤掉的 URL 可能被父组件
// 当成"该漏洞第一条"选中，右侧会显示一条左侧树里根本看不到的记录。
const onVulnNodeClick = (vuln: any): void => {
  emit('select-vuln', vuln, visibleUrlsFor(vuln))
  emit('toggle-vuln', vuln.name)
}

const emit = defineEmits<{
  'toggle-node': [node: string]
  'toggle-vuln': [name: string]
  'select-vuln': [vulnerability: any, visibleUrls?: any[]]
  'select-url': [urlData: any, vulnerability: any]
  'context-menu': [event: MouseEvent, urlData: any, vulnerability: any]
  'vuln-context-menu': [event: MouseEvent, vulnerability: any]  // ← 新增
  'batch-update-rank': [payload: { vulnerabilityName: string, targetRank: any, urls: any[] }]
  'update:active-filters': [filters: string[]]
}>()


const onVulnRightClick = (e: MouseEvent, vuln: any) => {
  console.log('[ScanTreePanel] 漏洞右键触发:', vuln.name)
  emit('vuln-context-menu', e, vuln)
}
// 默认过滤条件由父组件维护（2026-10-21 上移）：
// 选中 严重/高危/中危/低危/已修复，默认不显示 误报 和 已忽略
// （已修复是有意义的实时状态，默认显示便于查看；误报/已忽略为人工标记，默认隐藏）
// 存 FilterBar 的 option.value（英文枚举），筛选直接用它比对 rank。

// 等级图标样式映射
const getRankIconClass = (rank: any) => {
  if (rank === 'ignore') return 'icon-ignore'
  if (rank === 'false') return 'icon-false'
  if (rank === 'fixed') return 'icon-fixed'
  return { 4: 'icon-critical', 3: 'icon-high', 2: 'icon-medium', 1: 'icon-low', 5: 'icon-info' }[rank] || 'icon-low'
}

// 2026-12-22 节点图标来源类型（AI / 版本匹配 / 主机扫描 / POC扫描）
const vulnIconKindOf = (vuln: any): SourceIconKind => vulnSourceIconKind(vuln)
const urlIconKindOf = (urlData: any, vuln: any): SourceIconKind => urlSourceIconKind(urlData, vuln)
const sourceIconTitle = (kind: SourceIconKind): string => {
  switch (kind) {
    case 'ai': return t('WebScanResult.SrcTagAiPentest')
    case 'cvelib': return t('ScanResult.Tag.CveLibMatch')
    case 'host': return t('ScanResult.Tag.HostScan')
    default: return t('WebScanResult.SrcTagPoc')
  }
}
const vulnIconTitle = (vuln: any): string => sourceIconTitle(vulnIconKindOf(vuln))
const urlIconTitle = (urlData: any, vuln: any): string => sourceIconTitle(urlIconKindOf(urlData, vuln))

// 推荐版本展示美化（2026-10-31）：存储口径 ">="（升级到 X 及以上）/">"（需高于 X），
// 徽标里以 ≥ 呈现更紧凑；原始字符串仍随 tooltip 语义说明
const prettyFixVersion = (s: any): string => String(s || '').replace(/^>=/, '≥')

// ===== 2026-09-11 漏洞来源/验证标签（多语言版）=====
// SourceTag/AiVerifyTag 存**语言无关短代码**（节点上报 poc / 控制器回写 ai-confirmed 等），
// 渲染时经 vue-i18n 映射为当前语言文案（WebScanResult.SrcTag*，cn/en 已配）；
// 旧数据兼容：历史落库的中文值（"扫描节点POC"/"POC漏洞"/"AI自动渗透"…）按原文映射回短代码样式与文案。
// 短代码语义：poc=扫描节点 POC 扫描 / ai-pentest=AI自动渗透 / ai-audit=AI代码审计POC /
//   ai-confirmed=AI验证成功 / ai-false=AI验证误报 / ai-failed=AI验证失败
const SRC_CODE_ALIAS: Record<string, string> = {
  // 历史中文值 → 短代码
  '扫描节点POC': 'poc', 'POC漏洞': 'poc', 'POC扫描': 'poc',
  'AI自动渗透': 'ai-pentest', 'AI代码审计POC': 'ai-audit',
  'AI验证成功': 'ai-confirmed', 'AI验证误报': 'ai-false', 'AI验证失败': 'ai-failed',
  '禁止AI测试项': 'ai-not-tested',
}
const normSrcCode = (v?: string): string => {
  const raw = (v || '').trim()
  if (!raw) return 'poc' // 空值兜底：绝大多数 URL 由扫描节点发现
  return SRC_CODE_ALIAS[raw] || raw
}
// 短代码 → i18n key
const SRC_I18N_KEY: Record<string, string> = {
  poc: 'WebScanResult.SrcTagPoc',
  'ai-pentest': 'WebScanResult.SrcTagAiPentest',
  'ai-audit': 'WebScanResult.SrcTagAiAudit',
  // 2026-11-07：SCA 依赖漏洞（控制器确定性推送，SourceTag="sca"）
  sca: 'WebScanResult.SrcTagSca',
  'ai-confirmed': 'WebScanResult.SrcTagAiConfirmed',
  'ai-false': 'WebScanResult.SrcTagAiFalse',
  'ai-failed': 'WebScanResult.SrcTagAiFailed',
  'ai-not-tested': 'WebScanResult.SrcTagAiNotTested',
  // 2026-10-15：漏洞**状态**标签（不是发现来源）——"已修复"，与来源标签同排显示
  fixed: 'WebScanResult.SrcTagFixed',
}
const srcTagText = (v?: string): string => {
  const code = normSrcCode(v)
  const key = SRC_I18N_KEY[code]
  if (key) return t(key)
  return v || '' // 未知值原样显示（不吞数据）
}
// 短代码 → 色值 class（配色对齐 AI 面板 trg-*）
const SRC_CLASS: Record<string, string> = {
  poc: 'src-scan',
  'ai-pentest': 'src-ai-pentest',
  'ai-audit': 'src-ai-audit',
  sca: 'src-sca',
  'ai-confirmed': 'src-ai-confirmed',
  'ai-false': 'src-ai-false',
  'ai-failed': 'src-ai-failed',
  'ai-not-tested': 'src-ai-not-tested',
  fixed: 'src-fixed',
}
// 记录是否已修复（重扫未再命中）——取值口径与血条/等级统计**同源**：
// 控制器侧 CurrentRank（`ScanResult.go` 的 AddRank 取值全集：4/3/2/1/false/ignore/fixed），
// 树构建时 URL 条目带 `currentRank: v.CurrentRank || v.Rank`（见 ScanResult.vue），
// 故这里只做归一（去空白 + 小写，兼容历史中文值），**不在 GUI 侧另行推导状态**。
const isFixedUrl = (urlData: any): boolean => {
  const code = String(urlData?.currentRank ?? urlData?.rank ?? '').trim().toLowerCase()
  return code === 'fixed' || code === '已修复'
}
// 已修复胶囊的悬停提示（文案走 i18n，双语；不硬编码中文）
const fixedTagTitle = (): string => t('WebScanResult.SrcTagFixedTip')
// AI 验证标签的归一化统一走 @/components/js/utils/aiVerifyTag（与漏洞详情面板**同源**）。
// 2026-09-16：此前两处各写一套别名表，详情面板还只认中文值 → 落库的短代码在详情里
// 显示成 "ai-confirmed" 原样字符串、且被当成"无标签"退回会话状态兜底。
const aiVerifyTagClass = (tag: string): string => {
  const code = normAiVerifyTag(tag)
  return code ? (SRC_CLASS[code] || 'src-scan') : 'src-scan'
}
// 2026-09-13：AI 测试策略标签（禁止AI测试项）——AI 受禁止技能/无害化策略限制未实测但已上报。
// 文案与提示一律走 i18n 词条（WebScanResult.SrcTagAiNotTested*），不硬编码，保证多语言一致。
const aiTestTagClass = (tag: string): string => SRC_CLASS[normSrcCode(tag)] || 'src-ai-not-tested'
const aiTestTagTitle = (vuln: any): string => {
  // 局部变量勿命名为 t：会遮蔽 vue-i18n 的 t 函数并触发 TDZ 报错
  let tip = t('WebScanResult.SrcTagAiNotTestedTip')
  if (vuln?.aiTestTagReason) tip += ` ${t('WebScanResult.SrcTagAiNotTestedReason')}：${vuln.aiTestTagReason}`
  return tip
}
const urlSourceTagClass = (tag?: string): string => SRC_CLASS[normSrcCode(tag)] || 'src-scan' 
// URL 来源提示（含历史中文值兼容）；文案走 i18n 词条，不硬编码
const urlSrcTitle = (tag?: string): string => t('WebScanResult.SrcTagSourceTip', { tag: srcTagText(tag) })
// AI 验证标签提示（2026-09-13 修正 + i18n）：
// 原实现用**中文**键查表，而控制器回写的是**短代码**（ai-confirmed/ai-false/ai-failed），
// 导致该提示一直落兜底文案、从未生效。现改为按短代码判定 + 词条输出（中英双语）。
const aiVerifyTagTitle = (vuln: any): string => {
  const code = normAiVerifyTag(vuln?.aiVerifyTag)
  const tipKey: Record<string, string> = {
    'ai-confirmed': 'WebScanResult.SrcTagAiConfirmedTip',
    'ai-false': 'WebScanResult.SrcTagAiFalseTip',
    'ai-failed': 'WebScanResult.SrcTagAiFailedTip',
  }
  let tip = tipKey[code] ? t(tipKey[code]) : t('WebScanResult.SrcTagPocTip')
  if (vuln?.aiVerifySessionId) {
    tip += t('WebScanResult.SrcTagSessionSuffix', { id: String(vuln.aiVerifySessionId).slice(0, 16) })
  }
  return tip
}

// 获取 URL 节点的等级血条颜色（接收 rank 值）
const getUrlRankBarClass = (rank: any): string => {
  if (rank === 'false') return 'bar-false'
  if (rank === 'ignore') return 'bar-ignore'
  if (rank === 'fixed') return 'bar-fixed'
  const r = Number(rank)
  return { 4: 'bar-critical', 3: 'bar-high', 2: 'bar-medium', 1: 'bar-low', 5: 'bar-info' }[r] || 'bar-low'
}



// favicon 获取
// 获取域名首字母
const getDomainLetter = (domain: string): string => {
  const clean = domain.replace(/^https?:\/\//, '').replace(/^www\./, '')
  return clean.charAt(0).toUpperCase()
}
// 根据域名为图标分配颜色
const getDomainColorClass = (domain: string): string => {
  const colors = [
    'dc-blue', 'dc-green', 'dc-purple', 'dc-orange',
    'dc-red', 'dc-teal', 'dc-pink', 'dc-indigo'
  ]
  let hash = 0
  for (let i = 0; i < domain.length; i++) {
    hash = domain.charCodeAt(i) + ((hash << 5) - hash)
  }
  return colors[Math.abs(hash) % colors.length]
}

const getFaviconUrl = (domain: string) => {
  // 清理域名，确保格式正确
  const cleanDomain = domain.replace(/^https?:\/\//, '').split('/')[0]
  // 使用多个备用 favicon 源（按优先级）
  // 方案1: DuckDuckGo（国内可用）
  return `https://icons.duckduckgo.com/ip3/${cleanDomain}.ico`
}

const onFaviconError = (e: Event, domain: string) => {
  const img = e.target as HTMLImageElement
  img.style.display = 'none'
  // 显示 fallback 图标
  const parent = img.parentElement
  if (parent) {
    const fallback = parent.querySelector('.domain-favicon-fallback') as HTMLElement
    if (fallback) {
      fallback.style.display = 'flex'
      fallback.style.width = '16px'
      fallback.style.height = '16px'
      fallback.style.alignItems = 'center'
      fallback.style.justifyContent = 'center'
      fallback.style.flexShrink = '0'
      fallback.style.color = '#94a3b8'
    }
  }
}

// 过滤后的结果
// 2026-10-21：过滤粒度从「漏洞节点」下移到「URL 节点」——状态（含已修复）是每条
// scan_vuln_result 明细（= 一个 URL）自己的 currentRank；同一漏洞下不同 URL 可以
// 分别是 4/3/2/1/fixed。旧实现只看漏洞节点第一条明细的状态，导致关闭「已修复」后
// 「POC扫描 + 已修复」的 URL 仍被带出来。索引构建见 js/utils/scanTreeFilter.ts。
const filterIndex = computed(() =>
    buildScanTreeFilterIndex(props.scanResults, props.activeFilters, props.activeTagFilters)
)
const visibleUrlsFor = (vuln: any): any[] => visibleUrlsOf(filterIndex.value, vuln)
const visibleCountFor = (vuln: any): number => visibleUrlCount(filterIndex.value, vuln)

const filteredResults = computed(() => {
  const idx = filterIndex.value
  return (props.scanResults || [])
      .map((r: any) => {
        const vulnerabilities = (r.vulnerabilities || []).filter((v: any) => isVulnVisible(idx, v))
        return {
          ...r,
          vulnerabilities,
          vulnCount: vulnerabilities.reduce((s: number, v: any) => s + visibleUrlCount(idx, v), 0)
        }
      })
      .filter((r: any) => r.vulnerabilities.length > 0)
})

const totalCount = computed(() =>
    filteredResults.value.reduce((sum, r) => sum + r.vulnCount, 0)
)

const handleRemoveFilter = (filter: string) => {
  emit('update:active-filters', props.activeFilters.filter(f => f !== filter))
}

const handleClearFilters = () => {
  emit('update:active-filters', [])
}
</script>

<style scoped>
.scan-tree-panel {
  background: #fff;
  display: flex;
  flex-direction: column;
  height: 100%;
  width: 100%;
  min-width: 0;
  overflow: hidden;
}
.panel-header {
  padding: 12px 14px;
  display: flex;
  align-items: center;
  gap: 8px;
  border-bottom: 1px solid #f1f5f9;
  flex-shrink: 0;
}
.header-title {
  font-size: 13px;
  font-weight: 700;
  color: #1e293b;
  flex: 1;
}
.header-count {
  font-size: 11px;
  font-weight: 600;
  color: #fff;
  background: #6366f1;
  padding: 2px 8px;
  border-radius: 10px;
}
.tree-container {
  flex: 1;
  overflow-y: auto;
  padding: 6px;
}
.node-content {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 6px;
  cursor: pointer;
  transition: all 0.12s;
  border: 1px solid transparent;
  position: relative;
}
.node-content:hover {
  background: #f8fafc;
  border-color: #e2e8f0;
}
.expand-icon {
  width: 13px;
  height: 13px;
  color: #94a3b8;
  transition: transform 0.2s;
  flex-shrink: 0;
}
.expand-icon.expanded {
  transform: rotate(90deg);
  color: #6366f1;
}
.node-icon {
  width: 20px;
  height: 20px;
  border-radius: 5px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.node-icon-root {
  background: linear-gradient(135deg, #6366f1, #4f46e5);
}
.node-icon-url {
  background: linear-gradient(135deg, #10b981, #059669);
  width: 18px;
  height: 18px;
  border-radius: 4px;
}
/* 2026-12-22：URL 级来源图标配色（AI=紫、版本匹配=靛蓝、主机=蓝、POC扫描=绿） */
.node-icon-url.node-icon-ai     { background: linear-gradient(135deg, #8b5cf6, #7c3aed); }
.node-icon-url.node-icon-cvelib { background: linear-gradient(135deg, #6366f1, #4338ca); }
.node-icon-url.node-icon-host   { background: linear-gradient(135deg, #3b82f6, #2563eb); }
.node-icon-url.node-icon-poc    { background: linear-gradient(135deg, #10b981, #059669); }

.domain-favicon {
  width: 16px;
  height: 16px;
  border-radius: 2px;
  flex-shrink: 0;
}

/* ====================================================
   🔥 漏洞等级外观重塑：更大图标、高饱和度左侧高亮、危险警告感拉满
   ==================================================== */
.vuln-icon-wrapper {
  /* 图标从20px扩大到24px，内部图形加粗 */
  width: 24px;
  height: 24px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  font-weight: bold;
  box-shadow: 0 1px 2px rgba(0,0,0,0.05);
}


/* 严重：冷峻深红 #c0392b */
.icon-critical .node-content { border-left: 3px solid #c0392b !important; }
.icon-critical .vuln-icon-wrapper { background-color: #fdedec; color: #c0392b; border: 1px solid #f5b7b1; }
/* 高危：亮粉红 #ef5176 */
.icon-high .node-content { border-left: 3px solid #ef5176 !important; }
.icon-high .vuln-icon-wrapper { background-color: #fef2f5; color: #ef5176; border: 1px solid #fbc3d2; }

/* 中危：活力琥珀橙 #f39c12 */
.icon-medium .node-content { border-left: 3px solid #f39c12 !important; }
.icon-medium .vuln-icon-wrapper { background-color: #fef9f0; color: #f39c12; border: 1px solid #fde3b8; }

/* 低危：安全翡翠绿 #27ae60 */
.icon-low .node-content { border-left: 3px solid #27ae60 !important; }
.icon-low .vuln-icon-wrapper { background-color: #edfaf3; color: #27ae60; border: 1px solid #a9dfbf; }

/* 信息级：清爽青蓝（2026-10-28）——主机扫描端口/指纹等资产信息派生条目，
   语义是"发现的信息"而非风险，用与低危绿/误报蓝都有区分度的青色 */
.icon-info .node-content { border-left: 3px solid #0dcaf0 !important; }
.icon-info .vuln-icon-wrapper { background-color: #e7f9fd; color: #0aa2c0; border: 1px solid #b8ecf7; }

/* 误报：温和蓝 */
.icon-fixed .node-content { border-left: 3px solid #10b981 !important; }
.icon-fixed .vuln-icon-wrapper { background-color: #ecfdf5; color: #059669; border: 1px solid #a7f3d0; }
.icon-false .node-content { border-left: 3px solid #3b82f6 !important; }
.icon-false .vuln-icon-wrapper { background-color: #eff6ff; color: #2563eb; border: 1px solid #dbeafe; }

/* 已忽略：中性灰 */
.icon-ignore .node-content { border-left: 3px solid #94a3b8 !important; }
.icon-ignore .vuln-icon-wrapper { background-color: #f8fafc; color: #64748b; border: 1px solid #e2e8f0; }

.font-bold-title {
  font-weight: 600 !important;
  color: #1e293b !important;
}

/* 鼠标移入漏洞节点行时，展现批量操作按钮 */
.vuln-node:hover .bulk-action-area {
  opacity: 1;
}



/* ==================================================== */

.node-label {
  flex: 1;
  font-size: 12px;
  font-weight: 500;
  color: #334155;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.url-text {
  font-size: 12px !important;
  color: #475569 !important;
  font-weight: 500 !important;
}
.node-count {
  padding: 1px 6px;
  border-radius: 8px;
  font-size: 10px;
  font-weight: 600;
  background: #f1f5f9;
  color: #64748b;
  flex-shrink: 0;
}
/* 「模板实时」标签（2026-09-27）：TextsSource=template 的漏洞（文本展示时实时回库取最新，
   用户改 POC 模板/审计规则后历史结果自动更新）；青绿系与来源徽标区分 */
.vuln-live-tag {
  padding: 1px 6px;
  border-radius: 8px;
  font-size: 10px;
  font-weight: 600;
  background: #ccfbf1;
  color: #0f766e;
  flex-shrink: 0;
}
/* 扫描来源标签（2026-10-31）：主机扫描=蓝（同来源徽标 #e0ecff/#2563eb 系）、
   Web扫描=绿（#dcfce7/#16a34a 同 AI验证成功系）、版本匹配=靛蓝（与 .src-fixver 同族，
   两处徽标同色呼应——URL 级 src-cvelib 与漏洞级 kind-cvelib 是同一条数据的两个视角） */
.vuln-kind-tag {
  display: inline-block;
  padding: 1px 6px;
  border-radius: 8px;
  font-size: 10px;
  font-weight: 600;
  line-height: 14px;
  flex-shrink: 0;
  white-space: nowrap;
}
.kind-host   { background: #e0ecff; color: #2563eb; }
.kind-web    { background: #dcfce7; color: #16a34a; }
.kind-cvelib { background: #eef2ff; color: #4338ca; }
/* ===== 来源/验证徽标（2026-09-11 v5 配色定稿：完全对齐 AI 渗透面板 ai-task-tag / trg-*）=====
   轻底色 + 深文字（trg-auto 同款观感：#ede9fe 底 #7c3aed 字），8px 圆角、无阴影无边框；
   漏洞/URL 节点均为「两行单视觉元素」——第一行 名称/URL，第二行 缩进徽标，
   同一 node-content 容器（同一 hover 框），左侧图标区拉高覆盖两行 */
.src-badge {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  padding: 0 7px;
  border-radius: 8px;
  font-size: 10px;
  font-weight: 500;
  line-height: 16px;
  white-space: nowrap;
  cursor: default;
}
/* 配色（色值直接取自 AiAgentPanel trg-verify/trg-auto/trg-audit；绿/红同款轻底深字观感） */
.src-scan        { background: #e0ecff; color: #2563eb; }  /* 扫描节点POC：trg-verify 同款蓝 */
.src-ai-confirmed{ background: #dcfce7; color: #16a34a; }  /* AI验证成功：绿（trg 同款轻底深字） */
.src-ai-false    { background: #fef3c7; color: #b45309; }  /* AI验证误报：trg-audit 同款琥珀 */
.src-ai-failed   { background: #fee2e2; color: #dc2626; }  /* AI验证失败：红 */
.src-ai-pentest  { background: #ede9fe; color: #7c3aed; }  /* AI自动渗透：trg-auto 同款紫 */
.src-ai-audit    { background: #ede9fe; color: #7c3aed; }  /* AI代码审计POC：trg-auto 同款紫 */
/* 2026-09-13 禁止AI测试项：深青底深字，与"已验证/误报/失败"明确区分（表示"未实测"这一状态） */
.src-ai-not-tested { background: #cffafe; color: #0e7490; border: 1px solid #a5f3fc; }
/* 2026-10-15 已修复：绿（与 FilterBar tag-fixed / 血条 bar-fixed 同系 #ecfdf5/#059669），
   加 1px 描边与 AI验证成功（.src-ai-confirmed）区分——两者可能在同一条 URL 上同时出现 */
.src-fixed { background: #ecfdf5; color: #059669; border: 1px solid #a7f3d0; }
/* 2026-10-31 CVE库版本匹配：与漏洞级 kind-cvelib 同族靛蓝（同一条数据的两个视角） */
.src-cvelib { background: #eef2ff; color: #4338ca; border: 1px solid #e0e7ff; }
/* 2026-11-07 SCA组件扫描：依赖清单比对发现，青绿底深字（与 AI 系紫/验证绿区分） */
.src-sca { background: #ccfbf1; color: #0f766e; border: 1px solid #99f6e4; }

/* ===== 两行单元素节点布局（2026-09-11 v4）===== */
/* 漏洞节点：左侧（展开箭头+等级图标）拉高居中覆盖两行；右侧两行文字 */
.vuln-node-left {
  display: flex; align-items: center; gap: 6px;
  align-self: stretch;               /* 随两行内容拉高 */
  padding-right: 2px;
}
.vuln-node-texts { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
.vuln-line { display: flex; align-items: center; gap: 6px; min-width: 0; }
.vuln-src-line { display: flex; }
/* URL 节点：左侧（血条+链接图标）拉高居中；右侧两行 URL+徽标 */
.url-node-left {
  display: flex; align-items: center; gap: 5px;
  align-self: stretch;
}
.url-node-texts { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
.url-line { display: flex; align-items: center; min-width: 0; }
/* 2026-09-11：URL 标签行允许多标签换行（来源+AI验证 多个胶囊），间距 4px */
.url-src-line { display: flex; flex-wrap: wrap; gap: 4px; padding-left: 2px; }
/* 覆盖旧单行布局的 padding（url-node-content 原 5px 8px 5px 4px） */
.url-node-content { padding: 6px 8px !important; gap: 6px !important; }
.url-node .rank-bar { height: 100%; min-height: 30px; }   /* 血条拉高覆盖两行 */
.url-node .node-icon-url { width: 28px; height: 28px; border-radius: 5px; }   /* 链接图标放大覆盖两行（对齐 .node-icon 基准） */
.tree-children {
  margin-left: 16px;
  border-left: 1px solid #f1f5f9;
}
.empty-filter {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 24px;
  color: #94a3b8;
  font-size: 12px;
  gap: 8px;
}
/* 域名图标 */
.domain-icon-wrapper {
  width: 22px;
  height: 22px;
  border-radius: 5px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.domain-letter {
  font-size: 11px;
  font-weight: 700;
  color: #fff;
  line-height: 1;
}

/* 域名图标颜色方案 */
.dc-blue { background: #3b82f6; }
.dc-green { background: #10b981; }
.dc-purple { background: #8b5cf6; }
.dc-orange { background: #f59e0b; }
.dc-red { background: #ef4444; }
.dc-teal { background: #14b8a6; }
.dc-pink { background: #ec4899; }
.dc-indigo { background: #6366f1; }

.domain-node .node-label {
  font-size: 13px !important;
  font-weight: 600 !important;
}
/* ===== URL 节点样式 ===== */
.url-node-content {
  padding: 5px 8px 5px 4px !important;
  gap: 6px !important;
}
/* 等级血条 */
.rank-bar {
  width: 3px;
  height: 20px;
  border-radius: 2px;
  flex-shrink: 0;
  transition: all 0.2s;
}
.url-node:hover .rank-bar {
  width: 4px;
}
/* 血条颜色 */
.bar-critical { background: #c0392b; }
.bar-high { background: #ef5176; }
.bar-medium { background: #f39c12; }
.bar-low { background: #27ae60; }
.bar-info { background: #0dcaf0; }
.bar-fixed { background: #10b981; }
.bar-false { background: #3b82f6; }
.bar-ignore { background: #94a3b8; }
/* URL 节点选中/悬停时的左边框覆盖 */
.url-node.active .url-node-content {
  background: #eef2ff;
  border-left: none !important; /* 用血条代替边框 */
  box-shadow: inset 0 0 0 1px #c7d2fe;
}
.url-node.active .url-text { color: #3730a3 !important; font-weight: 600 !important; }

/* 漏洞节点选中态（2026-10-21）：整行淡紫底 + 内描边 + 标题加深。
   用户口径：左侧必须始终能看出"右侧正在查看哪一条漏洞"，不能只靠 URL 节点那一点浅灰底。 */
.vuln-node.vuln-node-active > .node-content {
  background: #eef2ff;
  box-shadow: inset 0 0 0 1px #c7d2fe;
}
.vuln-node.vuln-node-active .node-label { color: #3730a3 !important; }

/* URL 节点整行无额外边框 */
.url-node .node-content {
  border-left: none !important;
}
</style>