<!-- Overview.vue -->
<template>
  <div class="dashboard-container" @contextmenu.prevent="showPluginCtxMenu($event)">
    <!-- 头部标题栏 -->
    <div class="dashboard-header">
      <span class="dashboard-icon"><OverviewIcon name="shieldCheck" /></span>
      <span class="dashboard-title">{{ $t('Overview.Title') }}</span>
      <div class="dashboard-time">{{ currentTime }}</div>
      <!-- 白天/黑夜主题切换（2026-09-26 主题插件）：全局主题，入口固定在总览顶部右上角 -->
      <button
          class="theme-toggle-btn"
          :title="isDark ? $t('Theme.SwitchToLight') : $t('Theme.SwitchToDark')"
          @click="onToggleTheme"
      >
        <svg v-if="isDark" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>
        </svg>
        <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>
        </svg>
      </button>
    </div>

    <!-- 主要内容区域 -->
    <div class="dashboard-main">
      <!-- 顶部统计卡片区域 -->
      <div class="stats-section">
        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number primary-color">{{ stats.totalVulns }}</div>
            <div class="stat-label">{{ $t('Overview.Card.VulnTotal') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number critical-color">{{ stats.criticalVulns }}</div>
            <div class="stat-label">{{ $t('Overview.Card.CriticalVuln') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number high-color">{{ stats.highVulns }}</div>
            <div class="stat-label">{{ $t('Overview.Card.HighVuln') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number medium-color">{{ stats.mediumVulns }}</div>
            <div class="stat-label">{{ $t('Overview.Card.MediumVuln') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number low-color">{{ stats.lowVulns }}</div>
            <div class="stat-label">{{ $t('Overview.Card.LowVuln') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number warning-color">{{ stats.pendingFix }}</div>
            <div class="stat-label">{{ $t('Overview.Status.ToFix') }}</div>
          </div>
        </div>
      </div>

      <!-- 第二行统计卡片 -->
      <div class="stats-section">
        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number success-color">+{{ stats.todayNew }}</div>
            <div class="stat-label">{{ $t('Overview.Card.TodayNew') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number info-color">+{{ stats.weekNew }}</div>
            <div class="stat-label">{{ $t('Overview.Card.WeekNew') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number secondary-color">+{{ stats.monthNew }}</div>
            <div class="stat-label">{{ $t('Overview.Card.MonthNew') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number primary-color">{{ stats.totalTasks }}</div>
            <div class="stat-label">{{ $t('Overview.Card.TaskTotal') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number processing-color">{{ stats.runningTasks }}</div>
            <div class="stat-label">{{ $t('Overview.Status.Scanning') }}</div>
          </div>
        </div>

        <div class="stat-card">
          <div class="stat-content">
            <div class="stat-number completed-color">{{ stats.completedTasks }}</div>
            <div class="stat-label">{{ $t('Overview.Status.Completed') }}</div>
          </div>
        </div>
      </div>

      <!-- 选项卡区域 -->
      <div class="tabs-section">
        <!-- 选项卡导航 -->
        <div class="tabs-nav">
          <button
              :class="['tab-button', { active: activeTab === 'charts' }]"
              @click="switchTab('charts')"
          >
            <div class="tab-icon"><OverviewIcon name="chartColumn" /></div>
            <span>{{ $t('Overview.Section.Charts') }}</span>
          </button>
          <button
              :class="['tab-button', { active: activeTab === 'trend' }]"
              @click="switchTab('trend')"
          >
            <div class="tab-icon"><OverviewIcon name="trendingUp" /></div>
            <span>{{ $t('Overview.Section.TrendChart') }}</span>
          </button>
        </div>

        <!-- 选项卡内容 -->
        <div class="tabs-content">
          <!-- 选项卡A：图表分析（漏洞等级占比、任务状态分布、热门漏洞排行） -->
          <div v-show="activeTab === 'charts'" class="tab-panel">
            <div class="charts-row-1">
              <!-- 漏洞等级占比饼图 -->
              <div class="chart-card">
                <div class="chart-header">
                  <h3><span class="ch-icon"><OverviewIcon name="chartPie" /></span><span>{{ $t('Overview.Chart.VulnLevelRatio') }}</span></h3>
                </div>
                <div class="chart-content">
                  <div class="pie-chart">
                    <svg width="180" height="180" viewBox="0 0 180 180" class="pie-svg">
                      <!-- 每段一个同色渐变，让环形更有层次 -->
                      <defs>
                        <linearGradient
                            v-for="(item, index) in vulnerabilityStats"
                            :key="`grad-${index}`"
                            :id="`pieGrad-${index}`"
                            x1="0%" y1="0%" x2="100%" y2="100%"
                        >
                          <stop offset="0%" :stop-color="item.color" stop-opacity="0.62" />
                          <stop offset="100%" :stop-color="item.color" />
                        </linearGradient>
                      </defs>

                      <!-- 背环：无数据时也能看出这是环形图 -->
                      <circle class="pie-track" cx="90" cy="90" r="50" fill="none" stroke-width="16" />

                      <g transform="rotate(-90 90 90)">
                        <circle
                            v-for="(segment, index) in pieSegments"
                            :key="index"
                            cx="90"
                            cy="90"
                            r="50"
                            fill="none"
                            :stroke="`url(#pieGrad-${index})`"
                            :stroke-dasharray="`${segment.length} ${314 - segment.length}`"
                            :stroke-dashoffset="`-${segment.offset}`"
                            :style="pieSegmentStyle(index)"
                            class="pie-segment"
                            @mouseenter="hoveredSegment = index"
                            @mouseleave="hoveredSegment = null"
                        />
                      </g>
                    </svg>
                    <!-- 中心：默认显示总计，悬停某段时切换为该等级的数量与占比 -->
                    <div class="pie-center" :class="{ 'is-hovering': hoveredStat !== null }">
                      <template v-if="hoveredStat">
                        <div class="pie-total" :style="{ color: hoveredStat.color }">{{ hoveredStat.value }}</div>
                        <div class="pie-label">{{ hoveredStat.label }} · {{ hoveredStat.percent }}%</div>
                      </template>
                      <template v-else>
                        <div class="pie-total">{{ stats.totalVulns }}</div>
                        <div class="pie-label">{{ $t('common.total') }}</div>
                      </template>
                    </div>
                  </div>
                  <div class="pie-legend">
                    <div
                        v-for="(item, index) in vulnerabilityStats"
                        :key="index"
                        class="legend-item"
                        :class="{ 'is-active': hoveredSegment === index, 'is-dim': hoveredSegment !== null && hoveredSegment !== index }"
                        @mouseenter="hoveredSegment = index"
                        @mouseleave="hoveredSegment = null"
                    >
                      <div class="legend-color" :style="{ backgroundColor: item.color }"></div>
                      <span class="legend-text">{{ item.label }}: {{ item.value }} ({{ item.percent }}%)</span>
                    </div>
                  </div>
                </div>
              </div>

              <!-- 任务状态分布 -->
              <div class="task-progress-column">
                <div class="chart-card">
                  <div class="chart-header">
                    <h3><span class="ch-icon"><OverviewIcon name="chartColumn" /></span><span>{{ $t('Overview.Chart.TaskStatus') }}</span></h3>
                  </div>
                  <div class="chart-content">
                    <div class="bar-chart">
                      <div v-for="(task, index) in taskStats" :key="index" class="bar-item">
                        <div class="bar-label">{{ task.label }}</div>
                        <div class="bar-container">
                          <div
                              :class="`bar-fill bar-${task.class}`"
                              :style="{ width: `${(task.value / Math.max(...taskStats.map(t => t.value))) * 100}%` }"
                          ></div>
                          <span class="bar-value">{{ task.value }}</span>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>

              <!-- 热门漏洞排行 -->
              <div class="left-column">
                <div class="chart-card large-card">
                  <div class="chart-header">
                    <h3><span class="ch-icon ch-icon-hot"><OverviewIcon name="flame" /></span><span>{{ $t('Overview.Chart.TopVulns') }}</span></h3>
                  </div>
                  <div class="chart-content">
                    <div class="ranking-list-dual">
                      <div class="ranking-column">
                        <div v-for="(vuln, index) in topVulnerabilities.slice(0, 4)" :key="index" class="ranking-item" :title="$t('Overview.Chart.TopVulnTip', { name: vulnDisplayName(vuln), level: vuln.levelText, count: vuln.count })">
                          <div class="ranking-number">{{ index + 1 }}</div>
                          <div class="ranking-content">
                            <div class="ranking-name">{{ vulnDisplayName(vuln) }}</div>
                            <div class="ranking-info">
                              <span :class="`level-tag level-${vuln.level}`">
                                {{ vuln.levelText }}
                              </span>
                              <span :class="`ranking-count count-${vuln.level}`">
                                {{ $t('Overview.Chart.CountTimes', { n: vuln.count }) }}
                              </span>
                            </div>
                          </div>
                        </div>
                      </div>
                      <div class="ranking-column">
                        <div v-for="(vuln, index) in topVulnerabilities.slice(4, 8)" :key="index + 4" class="ranking-item" :title="$t('Overview.Chart.TopVulnTip', { name: vulnDisplayName(vuln), level: vuln.levelText, count: vuln.count })">
                          <div class="ranking-number">{{ index + 5 }}</div>
                          <div class="ranking-content">
                            <div class="ranking-name">{{ vulnDisplayName(vuln) }}</div>
                            <div class="ranking-info">
                              <span :class="`level-tag level-${vuln.level}`">
                                {{ vuln.levelText }}
                              </span>
                              <span :class="`ranking-count count-${vuln.level}`">
                                {{ $t('Overview.Chart.CountTimes', { n: vuln.count }) }}
                              </span>
                            </div>
                          </div>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- 选项卡B：趋势图表（漏洞变化趋势） -->
          <div v-show="activeTab === 'trend'" class="tab-panel">
            <div class="trend-section">
              <div class="chart-card-line-chart trend-card">
                <div class="chart-header">
                  <h3><span class="ch-icon"><OverviewIcon name="trendingUp" /></span><span>{{ $t('Overview.Chart.VulnTrend') }}</span></h3>
                  <select v-model="trendPeriod" class="dashboard-select">
                    <option value="7">{{ $t('Overview.Range.D7') }}</option>
                    <option value="30">{{ $t('Overview.Range.D30') }}</option>
                    <option value="90">{{ $t('Overview.Range.D90') }}</option>
                  </select>
                </div>
                <div class="chart-content">
                  <!-- 每日变化指示器 -->
                  <div class="daily-changes">
                    <div v-for="(item, index) in trendData" :key="index" class="daily-change-item">
                      <div class="change-date">{{ item.date }}</div>
                      <div :class="['change-value', item.change > 0 ? 'positive' : item.change < 0 ? 'negative' : 'neutral']">
                        {{ item.change > 0 ? '+' : '' }}{{ item.change }}
                      </div>
                    </div>
                  </div>

                  <svg :width="trendDimensions.width" :height="trendDimensions.height" class="trend-svg" ref="trendSvg">
                    <!-- 网格线 -->
                    <defs>
                      <pattern id="grid" width="40" height="40" patternUnits="userSpaceOnUse">
                        <path d="M 40 0 L 0 0 0 40" fill="none" stroke="#f0f0f0" stroke-width="1" />
                      </pattern>
                      <linearGradient id="trendGradient" x1="0%" y1="0%" x2="100%" y2="0%">
                        <stop offset="0%" stop-color="#1478c8" />
                        <stop offset="100%" stop-color="#17a2b8" />
                      </linearGradient>
                    </defs>
                    <rect width="100%" height="100%" fill="url(#grid)" />

                    <!-- 趋势线 -->
                    <path
                        :d="trendPath"
                        fill="none"
                        stroke="url(#trendGradient)"
                        stroke-width="2"
                        class="trend-line"
                    />

                    <!-- 数据点 -->
                    <circle
                        v-for="(point, index) in trendPoints"
                        :key="index"
                        :cx="point.x"
                        :cy="point.y"
                        r="4"
                        fill="#007bff"
                        stroke="white"
                        stroke-width="2"
                        class="trend-point"
                        :title="$t('Overview.Chart.DayCount', { date: point.date, n: point.value })"
                    />
                  </svg>

                  <div class="trend-legend">
                    <div class="trend-item">
                      <div class="trend-dot" style="background: #007bff;"></div>
                      <span>{{ $t('Overview.Field.VulnCount') }}</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 第二行图表区域：最新任务、最新发现漏洞、风险资产排名 -->
      <div class="charts-row-2">
        <!-- 最新任务 -->
        <div class="chart-card large-card">
          <div class="chart-header">
            <h3><span class="ch-icon"><OverviewIcon name="clipboardList" /></span><span>{{ $t('Overview.Section.LatestTasks') }}</span></h3>
          </div>
          <div class="chart-content">
            <div class="task-recent-list">
              <div v-for="(task, index) in recentTasks" :key="index" class="task-recent-item" :title="$t('Overview.Task.TypeTip')">
                <div :class="`task-recent-icon task-${task.status}`" :title="task.statusText">
                  <OverviewIcon :name="task.icon" />
                </div>
                <div class="task-recent-content">
                  <div class="task-recent-name">{{ task.name }}</div>
                  <div class="task-recent-info">
                    <span class="task-recent-target">{{ task.target }}</span>
                    <span class="task-recent-time">{{ task.time }}</span>
                  </div>
                </div>
                <div :class="`task-recent-status status-${task.status}`">
                  {{ task.statusText }}
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 最新发现漏洞 -->
        <div class="chart-card large-card">
          <div class="chart-header">
            <h3><span class="ch-icon ch-icon-new"><OverviewIcon name="sparkles" /></span><span>{{ $t('Overview.Section.LatestVulns') }}</span></h3>
          </div>
          <div class="chart-content">
            <div class="recent-list">
              <div v-for="(vuln, index) in recentVulnerabilities" :key="index" class="recent-item" :title="$t('Overview.Section.LatestVulnTip', { name: vulnDisplayName(vuln), target: vuln.target })">
                <div :class="`recent-dot level-${vuln.level}`"></div>
                <div class="recent-content">
                  <div class="recent-name">{{ vulnDisplayName(vuln) }}</div>
                  <div class="recent-info">
                    <span class="recent-target">{{ vuln.target }}</span>
                    <span class="recent-time">{{ vuln.time }}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 风险资产排名 -->
        <div class="chart-card large-card">
          <div class="chart-header">
            <h3><span class="ch-icon ch-icon-warn"><OverviewIcon name="triangleAlert" /></span><span>{{ $t('Overview.Chart.RiskAssets') }}</span></h3>
          </div>
          <div class="chart-content">
            <div class="asset-list">
              <div v-for="(asset, index) in riskAssets" :key="index" class="asset-item" :title="$t('Overview.Asset.RiskScoreTip', { ip: asset.ip, score: asset.score })">
                <div class="asset-rank">{{ index + 1 }}</div>
                <div class="asset-content">
                  <div class="asset-ip">{{ asset.ip }}</div>
                  <div class="asset-info">
                    <span class="asset-type">{{ $t('Overview.Asset.VulnCount', { n: asset.vulnCount }) }}</span>
                    <div class="asset-score-bar">
                      <div
                          :class="`asset-score-fill risk-${asset.riskLevel}`"
                          :style="{ width: `${asset.score}%` }"
                      ></div>
                      <span class="asset-score-text">{{ asset.score }}</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
    <!-- 插件右键菜单扩展点（overview）：系统总览空白处右键可触发插件菜单 -->
    <PluginContextMenu
        :visible="pluginCtx.visible"
        :x="pluginCtx.x"
        :y="pluginCtx.y"
        target="overview"
        :context="{}"
        @close="pluginCtx.visible = false"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, onMounted, onUnmounted, nextTick, watch, h } from 'vue'
// 可见性守卫（2026-10-08）：本面板用 v-show 常驻，切走后仍在后台空转 1s 时钟 ⇒ 隐藏期间跳过
import { useVisibleGuard } from '@/composables/useVisibleGuard'
// 守卫工厂必须在 setup 同步期创建（watch/异步回调里 getCurrentInstance() 恒为 null）
const guardVisible = useVisibleGuard()
import tcpBus from "@/components/js/utils/tcpBus";
import { $alert } from '@/components/js/utils/alert';//全局弹窗
import PluginContextMenu from '@/plugin/PluginContextMenu.vue'
import { getTheme, cycleTheme } from '@/theme/themeManager'// 白天/黑夜主题切换（2026-09-26 主题插件）
import { resolveVulnText } from '@/utils/vulnLang'// 漏洞多语言取值（热门排行/最新漏洞按界面语言解析名称）

// ==================================================================
// 现代化线性图标集（2026-09-17）
//
// 背景：系统总览原先用 emoji 当图标（🛡️📊📈⚙️🔥📋🆕⚠️ + 任务状态 ⏹️⏳🌐⏸️✅🕒❌🚫）。
// emoji 的观感随系统字体/版本漂移，同一页面里粗细与配色不可控，在深色渐变头部上还会
// 被渲染成彩色贴图。这里统一改为 24×24 网格的 stroke 线性图标（Lucide 风格路径），
// 一律 `stroke="currentColor"`，颜色/尺寸由外层容器控制，与全站蓝色主题保持一致。
//
// 用法：<span class="ch-icon"><OverviewIcon name="chartPie" /></span>
// 新增图标只需在 ICONS 里加一个「语义名 → path d 列表」的键，模板无需改动。
// ==================================================================

const { t, locale } = useI18n()
const ICONS: Record<string, string[]> = {
  // 大屏标题：盾牌 + 对勾
  shieldCheck: [
    'M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z',
    'm9 12 2 2 4-4'
  ],
  // 漏洞等级占比 / 图表分析：环形图
  chartPie: [
    'M21 12c.552 0 1.005-.449.95-.998a10 10 0 0 0-8.953-8.951c-.55-.055-.998.398-.998.95v8a1 1 0 0 0 1 1z',
    'M21.21 15.89A10 10 0 1 1 8 2.83'
  ],
  // 任务状态分布 / 图表分析：柱状图
  chartColumn: [
    'M3 3v16a2 2 0 0 0 2 2h16',
    'M18 17V9',
    'M13 17V5',
    'M8 17v-3'
  ],
  // 趋势图表 / 漏洞变化趋势：上行折线
  trendingUp: [
    'M16 7h6v6',
    'm22 7-8.5 8.5-5-5L2 17'
  ],
  // 热门漏洞排行：火焰
  flame: [
    'M8.5 14.5A2.5 2.5 0 0 0 11 12c0-1.38-.5-2-1-3-1.072-2.143-.224-4.054 2-6 .5 2.5 2 4.9 4 6.5 2 1.6 3 3.5 3 5.5a7 7 0 1 1-14 0c0-1.153.433-2.294 1-3a2.5 2.5 0 0 0 2.5 2.5z'
  ],
  // 最新任务：清单板
  clipboardList: [
    'M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2',
    'M15 2H9a1 1 0 0 0-1 1v2a1 1 0 0 0 1 1h6a1 1 0 0 0 1-1V3a1 1 0 0 0-1-1z',
    'M12 11h4',
    'M12 16h4',
    'M8 11h.01',
    'M8 16h.01'
  ],
  // 最新发现漏洞：星芒（新发现）
  sparkles: [
    'M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z',
    'M20 2v4',
    'M22 4h-4'
  ],
  // 风险资产排名：警示三角
  triangleAlert: [
    'm21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3',
    'M12 9v4',
    'M12 17h.01'
  ],
  // ---- 任务状态图标（与控制器 TaskStatus 0~7 一一对应）----
  stop: ['M9 5h6a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2z'],       // 0 已停止
  hourglass: [                                                                                     // 1 等待调度
    'M5 22h14',
    'M5 2h14',
    'M17 22v-4.172a2 2 0 0 0-.586-1.414L12 12l-4.414 4.414A2 2 0 0 0 7 17.828V22',
    'M7 2v4.172a2 2 0 0 0 .586 1.414L12 12l4.414-4.414A2 2 0 0 0 17 6.172V2'
  ],
  globe: [                                                                                          // 2 执行中
    'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20z',
    'M2 12h20',
    'M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z'
  ],
  pause: ['M10 4v16', 'M14 4v16'],                                                                  // 3 已暂停
  check: ['M20 6 9 17l-5-5'],                                                                       // 4 已完成
  clock: ['M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20z', 'M12 6v6l4 2'],                                // 5 排队中
  x: ['M18 6 6 18', 'm6 6 12 12'],                                                                  // 6 异常
  ban: ['M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20z', 'm4.9 4.9 14.2 14.2']                            // 7 已取消
}

// OverviewIcon 极简内联图标组件（函数式，无状态）：
// 尺寸走容器（width/height = 100%），颜色走 currentColor，故不依赖 scoped 样式的选择器匹配
const OverviewIcon = (props: { name: string }) =>
    h(
        'svg',
        {
          viewBox: '0 0 24 24',
          width: '100%',
          height: '100%',
          fill: 'none',
          stroke: 'currentColor',
          'stroke-width': 1.8,
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
          class: 'ov-icon'
        },
        (ICONS[props.name] || []).map((d: string) => h('path', { d }))
    )

// 组件属性：selectedTab 为 App.vue 当前选中的左侧树功能 tab 序号。
// 系统总览固定为 tab 0；监听该值变化，用户每次点击左侧树"系统总览"时重新拉取一次统计数据。
const props = defineProps<{ selectedTab?: number }>()

// 保存取消订阅函数，组件销毁时调用
let unsubscribeTcp: null | (() => void) = null;

// 插件右键菜单扩展点（overview）：悬浮菜单状态与打开逻辑
const pluginCtx = reactive({ visible: false, x: 0, y: 0 })
function showPluginCtxMenu(e: MouseEvent): void {
  pluginCtx.visible = true
  pluginCtx.x = e.clientX
  pluginCtx.y = e.clientY
}

// 响应式数据
const currentTime = ref<string>('')
const trendPeriod = ref<string>('7')
const trendSvg = ref<SVGSVGElement | null>(null)
const trendDimensions = reactive<{ width: number, height: number }>({ width: 800, height: 170 }) // 设置一个合理的初始宽度
const activeTab = ref<string>('charts') // 默认显示图表分析选项卡

// ── 白天/黑夜主题切换（2026-09-26 主题插件）────────────────────
// 全局主题由 src/theme/themeManager 管理（data-theme + localStorage 持久化），
// data-theme 变化会自动把 --tss-* 变量以 theme:changed 事件推给所有插件页。
const isDark = ref<boolean>(getTheme() !== 'light')
function onToggleTheme(): void {
  // 2026-09-27 主题框架：按钮在全部已注册主题（light/dark/各插件主题）中循环
  const next = cycleTheme()
  isDark.value = next !== 'light'
}

// ==================================================================
// 以下统计数据全部来自控制器 GetOverviewData 指令返回的真实扫描数据：
//   - 扫描节点上报新漏洞时，控制器在 overview_daily_stat 表累加当日各等级新增计数
//   - 最后一个扫描节点上报任务完成时，控制器累加当日完成任务数
//   - GUI 点击左侧树"系统总览"时发送 GetOverviewData 请求，控制器实时聚合后整批返回
// 页面首 mounts 时拉取一次；此后每次点击左侧树"系统总览"都刷新一次（见底部 watch）。
// ==================================================================

// 顶部两行统计卡片（漏洞总数/各等级数量/待修复/今日/本周/本月新增/任务状态数字）
const stats = reactive({
  totalVulns: 0,        // 漏洞总数（不含误报/忽略）
  criticalVulns: 0,     // 严重漏洞数量(CurrentRank=4)
  highVulns: 0,         // 高危漏洞数量(CurrentRank=3)
  mediumVulns: 0,       // 中危漏洞数量(CurrentRank=2)
  lowVulns: 0,          // 低危漏洞数量(CurrentRank=1)
  pendingFix: 0,        // 待修复数量（未修复的活跃漏洞之和）
  todayNew: 0,          // 今日新增漏洞数
  weekNew: 0,           // 本周新增漏洞数（自然周）
  monthNew: 0,          // 本月新增漏洞数（自然月）
  totalTasks: 0,        // 任务总数
  pendingTasks: 0,      // 待执行的任务数（等待调度+排队中）
  runningTasks: 0,      // 正在扫描的任务数(TaskStatus=2)
  completedTasks: 0,    // 已完成的任务数(TaskStatus=4)
  failedTasks: 0        // 失败的任务数(扫描异常 TaskStatus=6)
})

// 控制器返回的每日新增原始序列（[{Date:'yyyy-MM-dd', Count:n}]），用于生成趋势图数据点
const trendRawItems = ref<Array<{ Date: string, Count: number }>>([])

// 趋势图数据：按当前选择周期(7/30/90天)切片原始序列，
// date 显示为 MM/dd，change 为当日相对前一日的增量（正=增加 绿色，负=减少 红色）
const trendData = computed<Array<{ day: string, date: string, value: number, change: number }>>(() => {
  const days: number = parseInt(trendPeriod.value, 10) || 7
  // 取最后 N 天的序列（序列本身已按日期升序）
  const sliced: Array<{ Date: string, Count: number }> = trendRawItems.value.slice(-days)
  return sliced.map((item, index) => {
    // yyyy-MM-dd → MM/dd（带前导零）
    const parts: Array<string> = (item.Date || '').split('-')
    const showDate: string = parts.length >= 3 ? `${parts[1]}/${parts[2]}` : item.Date
    // 与前一天比较得出变化量：第一天没有前一天数据记为 0
    const prevValue: number = index > 0 ? sliced[index - 1].Count : sliced[0].Count
    return {
      day: String(index + 1),
      date: showDate,
      value: item.Count,
      change: index > 0 ? item.Count - prevValue : 0
    }
  })
})

// 漏洞等级统计（饼图）：从统计卡片实时派生，等级颜色与卡片配色一致
// percent 供图例与悬停时中心文本使用（总数为 0 时统一按 0%，避免 NaN）
const vulnerabilityStats = computed<Array<{ label: string, value: number, color: string, percent: number }>>(() => {
  const total: number = stats.totalVulns
  const raw: Array<{ label: string, value: number, color: string }> = [
    { label: t('common.levelCritical'), value: stats.criticalVulns, color: '#dc3545' },
    { label: t('common.levelHighFull'), value: stats.highVulns, color: '#fd7e14' },
    { label: t('common.levelMediumFull'), value: stats.mediumVulns, color: '#ffc107' },
    { label: t('common.levelLowFull'), value: stats.lowVulns, color: '#28a745' }
  ]
  return raw.map(item => ({
    ...item,
    percent: total > 0 ? Math.round((item.value / total) * 100) : 0
  }))
})

// 任务统计（柱状图）：待执行=等待调度+排队中，执行中=正在扫描，已完成=扫描完成，已失败=扫描异常
const taskStats = computed<Array<{ label: string, value: number, class: string }>>(() => [
  { label: t('Overview.Status.Pending'), value: stats.pendingTasks, class: 'pending' },
  { label: t('Overview.Status.Running'), value: stats.runningTasks, class: 'running' },
  { label: t('Overview.Status.Completed'), value: stats.completedTasks, class: 'completed' },
  { label: t('Overview.Status.Failed'), value: stats.failedTasks, class: 'failed' }
])

// 最新任务列表（控制器按任务活动时间倒序返回前 8 条，字段由服务端数据映射而来）
const recentTasks = reactive<Array<any>>([])

// 风险资产数据（控制器按域名加权评分返回前 8 名）；vulnCount=漏洞数量（模板按界面语言拼文案）
const riskAssets = reactive<Array<{ ip: string, vulnCount: number, score: number, riskLevel: string }>>([])

// 热门漏洞排行（同名漏洞跨任务聚合计数，前 8 条）；raw=控制器原条目（含 Languages 多语言名称块）
const topVulnerabilities = reactive<Array<{ name: string, level: string, levelText: string, count: number, raw?: any }>>([])

// 最新发现漏洞（按入库时间倒序，前 20 条）；raw 语义同上
const recentVulnerabilities = reactive<Array<{ name: string, level: string, target: string, time: string, raw?: any }>>([])

// 漏洞名称按界面语言显示（2026-09-28）：控制器已按名称回查模板库/规则库装配 Languages
// （conf.OverviewTopVuln/OverviewRecentVuln），这里 resolveVulnText 按当前语言解析（回退链
// 指定语言 → DefaultLanguage → 任一非空 → 顶层平面字段）。函数内读 locale → 切语言自动重译；
// 无 Languages（AI 发现/旧控制器）时回落原始平面名称，行为与旧版一致。
const vulnDisplayName = (vuln: { name?: string, raw?: any }): string => {
  const raw = vuln?.raw
  if (!raw) return vuln?.name || ''
  const resolved = resolveVulnText(raw, locale.value)
  return resolved.Name || vuln.name || ''
}

// 环形图几何常量：r=50 → 周长 314；悬停时扇区沿半径方向外移距离（px，SVG 用户单位）
const PIE_CIRCUMFERENCE = 314
const PIE_POP_OUT = 5

// 环形图悬停态：null=未悬停（中心显示总计），数字=当前悬停的等级下标
// 由扇区与图例共同驱动，两个方向都能联动画
const hoveredSegment = ref<number | null>(null)

// 悬停中的等级项（含占比），未悬停时为 null
const hoveredStat = computed(() => {
  const index = hoveredSegment.value
  if (index === null) return null
  return vulnerabilityStats.value[index] || null
})

// 饼图分段计算
// popX/popY：悬停"弹出"方向——先在未旋转的圆上算出扇区中点方位角 φ，
// 该方向向量在 rotate(-90 90 90) 之后正好指向扇区外侧（已按屏幕坐标推导并核对）
const pieSegments = computed<Array<{ length: number, offset: number, color: string, popX: number, popY: number }>>(() => {
  const total: number = stats.totalVulns
  const circumference: number = PIE_CIRCUMFERENCE
  let offset: number = 0

  return vulnerabilityStats.value.map(stat => {
    const length: number = total > 0 ? (stat.value / total) * circumference : 0
    const midAngle: number = ((offset + length / 2) / circumference) * Math.PI * 2
    const segment = {
      length,
      offset,
      color: stat.color,
      popX: Number((PIE_POP_OUT * Math.cos(midAngle)).toFixed(2)),
      popY: Number((PIE_POP_OUT * Math.sin(midAngle)).toFixed(2))
    }
    offset += length
    return segment
  })
})

// 单个扇区的悬停样式：加粗 + 外移 + 同色发光；未悬停的其余扇区压暗
// 用内联 style（而非属性）是为了让 CSS transition 真的能补间（属性变化不参与过渡）
const pieSegmentStyle = (index: number): Record<string, string | number> => {
  const segment = pieSegments.value[index]
  const isHovered = hoveredSegment.value === index
  const isDimmed = hoveredSegment.value !== null && !isHovered
  return {
    strokeWidth: isHovered ? 22 : 16,
    opacity: isDimmed ? 0.28 : 1,
    transform: isHovered && segment
        ? `translate(${segment.popX}px, ${segment.popY}px)`
        : 'translate(0px, 0px)',
    filter: isHovered ? `drop-shadow(0 1px 6px ${vulnerabilityStats.value[index].color}80)` : 'none'
  }
}

// 趋势图点坐标计算
const calculateTrendPoints = (width: number, height: number): Array<any> => {
  // 无数据时返回空数组，避免 Math.max 对空数组产生 -Infinity 坐标
  if (!trendData.value.length) return []

  const maxValue: number = Math.max(...trendData.value.map(d => d.value))
  const minValue: number = Math.min(...trendData.value.map(d => d.value))
  const range: number = maxValue - minValue || 1
  const padding: number = 40

  return trendData.value.map((d, index) => ({
    // 只有一个数据点时除数为 0，直接居中显示；否则按索引均匀分布
    x: trendData.value.length === 1
        ? width / 2
        : padding + (index * (width - padding * 2)) / (trendData.value.length - 1),
    y: padding + ((maxValue - d.value) / range) * (height - padding * 2),
    value: d.value,
    date: d.date,
    change: d.change
  }))
}

const trendPoints = computed(() => calculateTrendPoints(trendDimensions.width, trendDimensions.height))
const trendPath = computed<string>(() => {
  const pts = trendPoints.value
  if (!pts.length) return ''
  return `M ${pts.map(p => `${p.x},${p.y}`).join(' L ')}`
})

// 更新时间
const updateTime = (): void => {
  const now: Date = new Date()
  currentTime.value = now.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit'
  })
}

// 更新趋势图尺寸
const updateTrendDimensions = (): void => {
  nextTick(() => {
    if (trendSvg.value && trendSvg.value.parentElement) {
      const rect: DOMRect = trendSvg.value.parentElement.getBoundingClientRect()
      // 确保宽度不为负值，设置最小宽度
      trendDimensions.width = Math.max(rect.width - 32, 400)
      trendDimensions.height = 170
    }
  })
}

// 选项卡切换函数
const switchTab = (tabName: string): void => {
  activeTab.value = tabName
  // 如果切换到趋势图，需要重新计算SVG尺寸
  if (tabName === 'trend') {
    setTimeout((): void => {
      updateTrendDimensions()
    }, 100) // 给一个小延迟确保DOM已更新
  }
}

// ==================================================================
// 系统总览真实数据接入（控制器 GetOverviewData 指令）
// 数据流：
//   点击左侧树"系统总览"/组件首次挂载 → TcpSend(MainGui, GetOverviewData)
//   → 控制器实时聚合(scan_vuln_result 当前状态 + overview_daily_stat 每日增量 + 任务分布)
//   → ToGuiVueData/GetOverviewData 通道回包 → tcpBus 命中本组件订阅 → applyOverviewData 填充页面
// ==================================================================

// 等级值 → 展示文案/CSS后缀 映射（等级口径与漏洞列表一致：4严重 3高危 2中危 1低危 5信息）
const RANK_META = computed<Record<string, { text: string, cls: string }>>(() => ({
  '4': { text: t('common.levelCritical'), cls: 'critical' },
  '3': { text: t('common.levelHighFull'), cls: 'high' },
  '2': { text: t('common.levelMediumFull'), cls: 'medium' },
  '1': { text: t('common.levelLowFull'), cls: 'low' },
  // 信息级（2026-10-28）：主机扫描端口/指纹等资产信息派生条目
  '5': { text: t('common.levelInfo'), cls: 'info' }
}))
// 等级元信息读取（含误报/忽略/已修复等非标准等级的兜底文案）
const rankMeta = (rank?: string): { text: string, cls: string } => {
  if (rank && RANK_META.value[rank]) return RANK_META.value[rank]
  if (rank === 'fixed') return { text: t('common.statusFixed'), cls: 'low' }
  if (rank === 'false') return { text: t('common.statusFalsePositive'), cls: 'low' }
  if (rank === 'ignore') return { text: t('Overview.Status.Ignored'), cls: 'low' }
  return { text: t('common.levelLowFull'), cls: 'low' }
}

// 任务状态值 → 图标名/状态文案/CSS后缀 映射（与控制器 TaskStatus 注释一一对应：
// 0已停止 1等待调度 2正在扫描 3暂停扫描 4扫描完成 5正在排队 6扫描异常 7已取消 8已挂起）
// 2026-09-17：icon 由 emoji 改为 ICONS 里的语义名，模板用 <OverviewIcon :name="task.icon" /> 渲染
const TASK_STATUS_META = computed<Record<number, { icon: string, statusText: string, css: string }>>(() => ({
  0: { icon: 'stop', statusText: t('Overview.Status.Stopped'), css: 'stopped' },
  1: { icon: 'hourglass', statusText: t('Overview.Status.Scheduling'), css: 'pending' },
  2: { icon: 'globe', statusText: t('Overview.Status.Running'), css: 'running' },
  3: { icon: 'pause', statusText: t('Overview.Status.Paused'), css: 'paused' },
  4: { icon: 'check', statusText: t('Overview.Status.Completed'), css: 'completed' },
  5: { icon: 'clock', statusText: t('Overview.Status.Queued'), css: 'pending' },
  6: { icon: 'x', statusText: t('Overview.Status.Error'), css: 'failed' },
  7: { icon: 'ban', statusText: t('Overview.Status.Canceled'), css: 'stopped' },
  8: { icon: 'hourglass', statusText: t('Overview.Status.Suspended'), css: 'paused' }
}))

// formatRelativeTime 把 ISO 时间字符串格式化为"x分钟前"式相对时间（无法解析时原样返回）
const formatRelativeTime = (input?: string): string => {
  if (!input) return '-'
  const dt: Date = new Date(input)
  if (isNaN(dt.getTime())) return input
  const diffMs: number = Date.now() - dt.getTime()
  const minute = 60 * 1000, hour = 60 * minute, day = 24 * hour
  if (diffMs < minute) return t('Overview.Time.JustNow')
  if (diffMs < hour) return `${Math.floor(diffMs / minute)}分钟前`
  if (diffMs < day) return `${Math.floor(diffMs / hour)}小时前`
  if (diffMs < 30 * day) return `${Math.floor(diffMs / day)}天前`
  // 超过 30 天直接显示日期
  return dt.toLocaleDateString('zh-CN')
}

// toInt 安全取整（服务端字段缺失/类型异常时返回 0）
const toInt = (v: any): number => {
  const n = parseInt(v, 10)
  return isNaN(n) ? 0 : n
}

// 整体清空并填充 reactive 数组（保持数组引用不变，模板 v-for 无需重新挂载）
const fillReactiveArray = (target: Array<any>, items: Array<any>): void => {
  target.splice(0, target.length, ...items)
}

// applyOverviewData 把控制器返回的总览数据包(conf.OverviewData JSON)映射到页面各响应式结构
const applyOverviewData = (d: any): void => {
  if (!d || typeof d !== 'object') return

  // ---- 1. 顶部统计卡片 ----
  const s = d.Stats || {}
  stats.totalVulns = toInt(s.TotalVulns)
  stats.criticalVulns = toInt(s.Critical)
  stats.highVulns = toInt(s.High)
  stats.mediumVulns = toInt(s.Medium)
  stats.lowVulns = toInt(s.Low)
  stats.pendingFix = toInt(s.PendingFix)
  stats.todayNew = toInt(s.TodayNew)
  stats.weekNew = toInt(s.WeekNew)
  stats.monthNew = toInt(s.MonthNew)

  // ---- 2. 每日新增序列（趋势图原始数据，computed 按周期切片） ----
  trendRawItems.value = Array.isArray(d.Daily)
      ? d.Daily.map((x: any) => ({ Date: x.Date || '', Count: toInt(x.Count) }))
      : []

  // ---- 3. 任务状态数字 ----
  const ts = d.TaskStats || {}
  stats.totalTasks = toInt(ts.Total)
  stats.pendingTasks = toInt(ts.Pending)
  stats.runningTasks = toInt(ts.Running)
  stats.completedTasks = toInt(ts.Completed)
  stats.failedTasks = toInt(ts.Failed)

  // ---- 4. 最新任务列表（映射为模板需要的展示字段） ----
  const taskList: Array<any> = []
  if (Array.isArray(d.RecentTasks)) {
    for (const row of d.RecentTasks) {
      const meta = TASK_STATUS_META.value[toInt(row.Status)] || TASK_STATUS_META.value[0]
      taskList.push({
        name: row.TaskName || t('Overview.Default.UnnamedTask'),
        target: row.Target || '-',                                  // 扫描域名，多域名逗号分隔由 CSS 截断
        time: formatRelativeTime(row.Time),                         // 相对时间展示
        status: meta.css,
        statusText: meta.statusText,
        icon: meta.icon
      })
    }
  }
  fillReactiveArray(recentTasks, taskList)

  // ---- 5. 热门漏洞排行 ----
  const topList: Array<{ name: string, level: string, levelText: string, count: number, raw?: any }> = []
  if (Array.isArray(d.TopVulns)) {
    for (const v of d.TopVulns) {
      const meta = rankMeta(v.Rank)
      topList.push({
        name: v.Name || '',
        level: meta.cls,
        levelText: meta.text,
        count: toInt(v.Count),
        raw: { ...v, Name: v.Name || '' }   // 原始条目（VulnIde/Languages/DefaultLanguage），Name 归一供回退链兜底
      })
    }
  }
  fillReactiveArray(topVulnerabilities, topList)

  // ---- 6. 最新发现漏洞列表 ----
  const recentList: Array<{ name: string, level: string, target: string, time: string, raw?: any }> = []
  if (Array.isArray(d.RecentVulns)) {
    for (const v of d.RecentVulns) {
      const meta = rankMeta(v.Rank)
      recentList.push({
        name: v.VulnName || '',
        level: meta.cls,
        target: v.URL || v.DomainName || '-',                      // 优先显示具体 URL，退而求其次显示域名
        time: formatRelativeTime(v.Time),
        raw: { ...v, Name: v.VulnName || '' }                      // 同上：顶层字段名 VulnName → 归一为 Name
      })
    }
  }
  fillReactiveArray(recentVulnerabilities, recentList)

  // ---- 7. 风险资产排名 ----
  const assetList: Array<{ ip: string, vulnCount: number, score: number, riskLevel: string }> = []
  if (Array.isArray(d.RiskAssets)) {
    for (const a of d.RiskAssets) {
      const meta = rankMeta(a.Rank)
      assetList.push({
        ip: a.AssetName || '-',
        vulnCount: toInt(a.VulnCount),                             // 漏洞数量（模板按界面语言拼文案）
        score: Math.min(Math.max(toInt(a.Score), 0), 100),
        riskLevel: meta.cls
      })
    }
  }
  fillReactiveArray(riskAssets, assetList)
}

// handleOverviewTcp 处理控制器返回的 GetOverviewData 数据包
// 与 ScanResult.vue 同款解码流程：通道守卫 → 字节解码 → JSON 解析 → 应用数据
const handleOverviewTcp = (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any): void => {
  try {
    // 通道守卫：tcpBus 历史回放会重放所有缓存消息，必须按通道名过滤
    if (commStr2 !== 'GetOverviewData') return
    if (!data) return

    // 将 TCP 字节数据解码为文本
    let strData: string
    if (typeof data === 'string') {
      strData = data
    } else if (data instanceof Uint8Array || Array.isArray(data)) {
      strData = new TextDecoder('utf-8').decode(new Uint8Array(data))
    } else {
      return
    }

    // 解析消息包：{ CommandA: 'GetOverviewData', TaskIde: '', Data: OverviewData }
    let msg: any
    try {
      msg = JSON.parse(strData)
    } catch {
      return
    }
    applyOverviewData(msg.Data)
  } catch (err: any) {
    console.error('[overview] 处理总览统计数据失败:', err)
  }
}

// loadOverviewData 向控制器发起一次总览统计数据请求
// 触发时机：组件首次挂载（初始页面就是系统总览 tab 0）+ 用户每次点击左侧树"系统总览"
const loadOverviewData = (): void => {
  try {
    if (!window.api || typeof window.api?.TcpSend !== 'function') return
    // 数据必须按 {CommandA, Data} 包裹，控制器才会正确解析
    const payload = JSON.stringify({ CommandA: 'GetOverviewData', Data: {} })
    window.api?.TcpSend('MainGui', 'GetOverviewData', '', '', payload)
        .catch((err: any) => console.error('[overview] 请求总览数据失败:', err))
  } catch (err: any) {
    console.error('[overview] 请求总览数据异常:', err)
  }
}

function overview_TcpOnReceiveGoData(): void {
  console.log('[overview] 监听TCP任务数据初始化');
  // 改为订阅总线，不再直接调用 window.api?.onReceiveGoData
  // 'overview' 是模块名不是 commStr2，改用通配 '*'
  unsubscribeTcp = tcpBus.on('*', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      const uint8: Uint8Array = new Uint8Array(data);
      const decoder: TextDecoder = new TextDecoder('utf-8');
      // console.log('[debug_go_tcp]收到 Go 数据:', strData);
      //serverResponse.value = decoder.decode(uint8);
    } catch (err: any) {
      console.error('❌ [overview]handleReceivedData 异常:', err.stack); // 堆栈完整
    }
  });

  // 订阅控制器返回的系统总览统计数据通道（每次点击左侧树"系统总览"都会收到新的整批数据）
  unsubscribeOverviewTcp = tcpBus.on('GetOverviewData', handleOverviewTcp)
}


let timeInterval: ReturnType<typeof setInterval> | null = null
// 总览统计数据通道的取消订阅函数（组件销毁时调用）
let unsubscribeOverviewTcp: null | (() => void) = null


onMounted((): void => {
  overview_TcpOnReceiveGoData();
  updateTime();
  timeInterval = setInterval(guardVisible(updateTime), 1000);
  updateTrendDimensions();
  window.addEventListener('resize', updateTrendDimensions);
  // 首次挂载即拉取一次真实统计数据（selectedTab 初始值就是 0=系统总览页）
  loadOverviewData();
})

// 用户每次点击左侧树"系统总览"（selectedTab 变为 0）时刷新一次统计数据；
// 已在系统总览页时不重复触发（旧值也必须是其他 tab）
watch(() => props.selectedTab, (newVal, oldVal) => {
  if (newVal === 0 && oldVal !== 0) {
    loadOverviewData()
  }
})

onUnmounted(() => {
  if (unsubscribeTcp) {
    unsubscribeTcp();
    unsubscribeTcp = null;
  }
  if (unsubscribeOverviewTcp) {
    unsubscribeOverviewTcp();
    unsubscribeOverviewTcp = null;
  }

  if (timeInterval) {
    clearInterval(timeInterval);
    timeInterval = null;
  }

  window.removeEventListener('resize', updateTrendDimensions);
});
</script>

<style scoped>
/* 主容器缩放优化 */
.dashboard-container {
  height: 100%;
  width: 100%;
  display: flex;
  flex-direction: column;
  background: #f8f9fa;
  overflow: hidden;
}
/* 头部样式 - 防止换行 */
/* 2026-09-17：原来的 #667eea → #764ba2 是紫色系，按用户要求换成与全站一致的深蓝→亮蓝→青，
   并在右侧叠一层径向高光做出大屏质感（不引入紫/品红色相） */
.dashboard-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 24px;
  background:
      radial-gradient(120% 180% at 88% 12%, rgba(23, 162, 184, 0.55) 0%, rgba(23, 162, 184, 0) 60%),
      linear-gradient(135deg, #0b3d6b 0%, #1478c8 52%, #17a2b8 100%);
  color: white;
  flex-shrink: 0;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
  white-space: nowrap;
  overflow: hidden;
  min-height: 44px;
  position: relative;
  gap: 12px;
}

/* 白天/黑夜主题切换按钮（2026-09-26 主题插件）：header 最右侧，半透明白圆角 */
.theme-toggle-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  border: 1px solid rgba(255, 255, 255, .35);
  background: rgba(255, 255, 255, .12);
  color: #fff;
  cursor: pointer;
  transition: background .15s, transform .15s;
  flex-shrink: 0;
}
.theme-toggle-btn:hover {
  background: rgba(255, 255, 255, .25);
  transform: rotate(15deg);
}

/* 底部一条细高光，弱化"色块感" */
.dashboard-header::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 1px;
  background: linear-gradient(90deg, rgba(255, 255, 255, 0) 0%, rgba(255, 255, 255, 0.45) 50%, rgba(255, 255, 255, 0) 100%);
}

/* 图标容器：svg 走 width/height:100%，故尺寸/颜色由这里控制 */
.dashboard-icon {
  width: 22px;
  height: 22px;
  margin-right: 8px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #ffffff;
}

.dashboard-title {
  font-size: 18px;
  font-weight: 600;
  flex: 1;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}

.dashboard-time {
  font-size: 14px;
  font-weight: 500;
  color: rgba(255, 255, 255, 0.9);
  white-space: nowrap;
  flex-shrink: 0;
}

/* 主内容区域 - 优化滚动和布局 */
.dashboard-main {
  flex: 1;
  overflow-y: auto;
  overflow-x: hidden;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
/* 统计卡片区域 - 防止换行 */
.stats-section {
  display: grid;
  grid-template-columns: repeat(6, 1fr);
  gap: 12px;
  min-width: 1200px;
  flex-shrink: 0;
  overflow: hidden;
}

.stat-card {
  background: white;
  border-radius: 6px;
  padding: 6px;
  box-shadow: 0 2px 4px rgba(0, 0, 0, 0.08);
  display: flex;
  align-items: center;
  justify-content: center;
  transition: transform 0.2s ease, box-shadow 0.2s ease;
  overflow: hidden;
  white-space: nowrap;
  min-width: 0;
}

.stat-card:hover {
  transform: translateY(-1px);
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.12);
}

.stat-content {
  text-align: center;
  width: 100%;
  overflow: hidden;
}

.stat-number {
  font-size: 24px;
  font-weight: 700;
  line-height: 1;
  margin-bottom: 4px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-label {
  font-size: 12px;
  color: #6c757d;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 颜色主题 */
.primary-color { color: #007bff; }
.critical-color { color: #dc3545; }
.high-color { color: #fd7e14; }
.medium-color { color: #ffc107; }
.low-color { color: #28a745; }
.warning-color { color: #f39c12; }
.success-color { color: #28a745; }
.info-color { color: #17a2b8; }
.secondary-color { color: #6c757d; }
.processing-color { color: #e74c3c; }
.completed-color { color: #2ecc71; }
.active-color { color: #28a745; }
.paused-color { color: #ffc107; }

/* 选项卡样式 */
.tabs-section {
  flex-shrink: 0;
  overflow: hidden;
  background: white;
  border-radius: 8px;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.1);
  min-width: 1200px;
  max-width: 100%;
}

.tabs-nav {
  display: flex;
  gap: 8px;
  padding: 4px;
  background: linear-gradient(135deg, #f8f9fa 0%, #e9ecef 100%);
  border-radius: 8px 8px 0 0;
  overflow: hidden;
}

.tab-button {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 12px 24px;
  border: none;
  background: white;
  color: #6c757d;
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.3s ease;
  border-radius: 6px;
  box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  position: relative;
}

.tab-button:hover {
  background: linear-gradient(135deg, #f8f9fa 0%, #ffffff 100%);
  color: #495057;
  transform: translateY(-1px);
  box-shadow: 0 4px 8px rgba(0, 0, 0, 0.15);
}

.tab-button.active {
  background: linear-gradient(135deg, #007bff 0%, #0056b3 100%);
  color: white;
  transform: translateY(-2px);
  box-shadow: 0 6px 16px rgba(0, 123, 255, 0.3);
}

.tab-button.active:hover {
  background: linear-gradient(135deg, #0056b3 0%, #004085 100%);
  transform: translateY(-2px);
}

.tab-icon {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  /* 图标随 tab 文本色（默认灰 → 激活白），悬停时轻微上浮做出"活"的感觉 */
  color: inherit;
  transition: transform 0.3s ease;
}

.tab-button:hover .tab-icon {
  transform: translateY(-1px) scale(1.06);
}

.tabs-content {
  padding: 16px;
  overflow: hidden;
}

.tab-panel {
  width: 100%;
  overflow: hidden;
}

/* 趋势图区域 - 缩小高度 */
.trend-section {
  width: 100%;
  overflow: hidden;
}

.trend-card {
  /* 高度随内容自适应（2026-11-01）：原先固定 300px 比实际内容（约 340px）矮，
     底部图例被 overflow:hidden 裁掉；SVG 高度同步从 200 收紧到 170 让面板更紧凑 */
  height: auto;
  overflow: hidden;
}

/* 每日变化指示器 - 防止换行，调整空间分配 */
.daily-changes {
  display: flex;
  justify-content: space-between;
  margin-bottom: 8px;
  padding: 0 40px;
  overflow: hidden;
  white-space: nowrap;
  min-height: 32px;
  align-items: flex-start;
}

.daily-change-item {
  text-align: center;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  justify-content: flex-start;
}

.change-date {
  font-size: 10px;
  color: #6c757d;
  margin-bottom: 3px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.2;
}

.change-value {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 4px;
  border-radius: 3px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.2;
}

.change-value.positive {
  color: #28a745;
  background: rgba(40, 167, 69, 0.1);
}

.change-value.negative {
  color: #dc3545;
  background: rgba(220, 53, 69, 0.1);
}

.change-value.neutral {
  color: #6c757d;
  background: rgba(108, 117, 125, 0.1);
}

/* 趋势图样式 - SVG优化，确保折线完整显示 */
.trend-svg {
  width: 100%;
  height: 170px;
  overflow: visible;
  padding: 0;
  box-sizing: border-box;
}

.chart-content .trend-svg {
  margin: 10px;
  width: calc(100% - 20px);
  height: 170px;
}

.trend-line {
  transition: stroke-width 0.3s ease;
}

.trend-line:hover {
  stroke-width: 3;
}

.trend-point {
  transition: r 0.3s ease;
  cursor: pointer;
}

.trend-point:hover {
  r: 6;
}

.trend-legend {
  display: flex;
  justify-content: center;
  gap: 16px;
  margin-top: 12px;
  overflow: hidden;
  white-space: nowrap;
}

.trend-item {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: #495057;
  white-space: nowrap;
}

.trend-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

/* 第一行图表区域 - 高度随内容自适应（2026-11-01 修复：
   原先固定 height:350px + align-items:start，三张卡片自然内容只有约 275px，
   行底部常驻约 88px 空白；改为默认 stretch 等高，行高由最高的饼图列内容收敛） */
.charts-row-1 {
  display: grid;
  grid-template-columns: 300px 300px 1fr;
  gap: 16px;
  min-width: 1200px;
  max-width: 100%;
  align-items: stretch;
  overflow: hidden;
}

/* 任务和进度列 */
.task-progress-column {
  display: flex;
  flex-direction: column;
  gap: 16px;
  overflow: hidden;
  height: 100%;
}

.task-progress-column .chart-card {
  flex: 1;
  overflow: hidden;
}

/* 第二行图表区域 - 固定布局 */
.charts-row-2 {
  display: grid;
  grid-template-columns: 400px 1fr 400px;
  gap: 16px;
  min-width: 1200px;
  max-width: 100%;
  height: 300px;
  flex-shrink: 0;
  overflow: hidden;
}

.left-column {
  display: flex;
  flex-direction: column;
  gap: 16px;
  height: 100%;
  overflow: hidden;
}

.left-column .chart-card {
  min-height: 0;
  overflow: hidden;
  height: 100%;
}

/* 通用图表卡片 - 防止溢出 */
.chart-card {
  background: white;
  border-radius: 6px;
  box-shadow: 0 2px 4px rgba(0, 0, 0, 0.08);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.chart-card-line-chart {
  background: white;
  border-radius: 6px;
  box-shadow: 0 2px 4px rgba(0, 0, 0, 0.08);
  overflow: hidden;
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.large-card {
  height: 100%;
  overflow: hidden;
}

.chart-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  background: #f8f9fa;
  border-bottom: 1px solid #dee2e6;
  flex-shrink: 0;
  white-space: nowrap;
  overflow: hidden;
}

.chart-header h3 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: #495057;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  flex: 1;
  /* 2026-09-17：标题改为「图标 + 文本」，图标块由 .ch-icon 统一尺寸，文本仍可省略号截断 */
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

/* 卡片标题图标：默认主题蓝，按语义给不同色调（均为低饱和，避免花哨） */
.ch-icon {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: #1478c8;
}

.ch-icon-hot { color: #f97316; }
.ch-icon-new { color: #12a594; }
.ch-icon-warn { color: #e5484d; }

.dashboard-select {
  padding: 4px 8px;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  font-size: 12px;
  background: white;
  white-space: nowrap;
  flex-shrink: 0;
}

.chart-content {
  flex: 1;
  padding: 8px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  min-height: 0;
}

/* 饼图样式 - 新的图例布局 */
.pie-chart {
  position: relative;
  display: flex;
  justify-content: center;
  align-items: center;
  margin-bottom: 12px;
  overflow: hidden;
}

.pie-center {
  position: absolute;
  text-align: center;
  /* 中心文字不参与命中测试：悬停必须落在扇区/背环上，否则会挡住鼠标进出扇区 */
  pointer-events: none;
  transition: transform 0.25s ease;
}

/* 悬停某段时中心文字轻微放大，配合扇区外移形成"聚焦"感 */
.pie-center.is-hovering {
  transform: scale(1.06);
}

/* 环形图底环：数据为 0 时也能看出这是环形图，并给悬停一个稳定命中面 */
.pie-track {
  stroke: #eef1f5;
}

/* 扇区：悬停动态效果全部走内联 style（strokeWidth/opacity/transform/filter），
   这里只负责过渡曲线 —— 属性变化不会触发 CSS 过渡，故必须用内联 style 驱动 */
.pie-segment {
  transition: transform 0.28s cubic-bezier(0.34, 1.4, 0.64, 1),
              stroke-width 0.22s ease,
              opacity 0.22s ease,
              filter 0.22s ease;
  cursor: pointer;
}

/* 图例与扇区双向联动：命中项高亮加粗，其余项压暗 */
.legend-item {
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.legend-item.is-active {
  opacity: 1;
  transform: translateX(2px);
}

.legend-item.is-active .legend-text {
  color: #212529;
  font-weight: 600;
}

.legend-item.is-dim {
  opacity: 0.5;
}

.pie-total {
  font-size: 20px;
  font-weight: 700;
  color: #495057;
  white-space: nowrap;
}

.pie-label {
  font-size: 11px;
  color: #6c757d;
  white-space: nowrap;
}

/* 饼图图例 - 2行2列布局 */
.pie-legend {
  display: grid;
  grid-template-columns: 1fr 1fr;
  grid-template-rows: 1fr 1fr;
  gap: 3px 8px;
  overflow: hidden;
  max-width: 100%;
}

.legend-item {
  display: flex;
  align-items: center;
  gap: 4px;
  overflow: hidden;
  white-space: nowrap;
  min-width: 0;
}

.legend-color {
  width: 8px;
  height: 8px;
  border-radius: 2px;
  flex-shrink: 0;
}

.legend-text {
  font-size: 10px;
  color: #495057;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}

/* 柱状图样式 - 防止换行 */
.bar-chart {
  display: flex;
  flex-direction: column;
  gap: 10px;
  overflow: hidden;
  /* 行高等高后本卡片内容偏少，纵向均匀分布避免"上密下空"（2026-11-01） */
  flex: 1;
  justify-content: space-evenly;
}

.bar-item {
  display: flex;
  align-items: center;
  gap: 10px;
  overflow: hidden;
  white-space: nowrap;
}

.bar-label {
  font-size: 12px;
  color: #495057;
  min-width: 50px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  flex-shrink: 0;
}

.bar-container {
  flex: 1;
  height: 20px;
  background: #f8f9fa;
  border-radius: 10px;
  position: relative;
  overflow: hidden;
  min-width: 50px;
}

.bar-fill {
  height: 100%;
  border-radius: 10px;
  transition: width 0.3s ease;
}

.bar-pending { background: #ffc107; }
.bar-running { background: #17a2b8; }
.bar-completed { background: #28a745; }
.bar-failed { background: #dc3545; }

.bar-value {
  position: absolute;
  right: 6px;
  top: 50%;
  transform: translateY(-50%);
  font-size: 11px;
  font-weight: 600;
  color: #495057;
  white-space: nowrap;
}

/* 最新任务样式（2026-11-01 重做：图标改"柔和色调徽标"——状态色低透明度底 + 同色线性图标，
   替代原先实色块+白色图标的生硬观感；行高压缩、hover 用底色+描边替代位移，滚动由列表自身承载） */
.task-recent-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding-right: 2px;
}

.task-recent-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 8px;
  background: #f8f9fa;
  border: 1px solid transparent;
  border-radius: 8px;
  transition: background 0.2s ease, border-color 0.2s ease;
  cursor: pointer;
  overflow: hidden;
  white-space: nowrap;
  flex-shrink: 0;
}

.task-recent-item:hover {
  background: #eef4fb;
  border-color: #d8e6f7;
}

.task-recent-icon {
  width: 26px;
  height: 26px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.task-recent-icon .ov-icon {
  width: 14px;
  height: 14px;
}

/* 状态色只染图标底与描边，不再整块铺实色 */
.task-running { background: rgba(23, 162, 184, 0.14); color: #1296a8; }
.task-completed { background: rgba(40, 167, 69, 0.14); color: #1f9d47; }
.task-failed { background: rgba(220, 53, 69, 0.14); color: #d3354a; }
/* 以下为接入真实任务状态后的状态徽标配色（等待调度/排队中、已停止/已取消、暂停扫描/挂起） */
.task-pending { background: rgba(255, 193, 7, 0.18); color: #a87b00; }
.task-stopped { background: rgba(108, 117, 125, 0.14); color: #6c757d; }
.task-paused { background: rgba(173, 181, 189, 0.22); color: #818b94; }

.task-recent-content {
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.task-recent-name {
  font-size: 11px;
  font-weight: 600;
  color: #495057;
  margin-bottom: 1px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.task-recent-info {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 6px;
  overflow: hidden;
}

.task-recent-target {
  font-size: 10px;
  color: #6c757d;
  font-family: 'JetBrains Mono', monospace;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  flex: 1;
}

.task-recent-time {
  font-size: 9px;
  color: #adb5bd;
  white-space: nowrap;
  flex-shrink: 0;
}

.task-recent-status {
  font-size: 9px;
  font-weight: 600;
  padding: 3px 8px;
  border-radius: 999px;
  white-space: nowrap;
  flex-shrink: 0;
}

.status-running {
  background: #d1ecf1;
  color: #0c5460;
}

.status-completed {
  background: #d4edda;
  color: #155724;
}

.status-failed {
  background: #f8d7da;
  color: #721c24;
}

/* 接入真实任务状态后新增：等待调度/排队中、已停止/已取消、暂停扫描 的状态胶囊配色 */
.status-pending {
  background: #fff3cd;
  color: #856404;
}

.status-stopped {
  background: #e2e3e5;
  color: #383d41;
}

.status-paused {
  background: #e9ecef;
  color: #495057;
}

/* 双列排行榜样式 - 防止溢出 */
.ranking-list-dual {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
  flex: 1;
  overflow: hidden;
}

.ranking-column {
  display: flex;
  flex-direction: column;
  gap: 8px;
  overflow: hidden;
  /* 等高后内容略少于卡片高度，均匀分布消化底部余量（2026-11-01） */
  justify-content: space-evenly;
}

.ranking-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px;
  background: #f8f9fa;
  border-radius: 4px;
  transition: all 0.2s ease;
  cursor: pointer;
  overflow: hidden;
  white-space: nowrap;
}

.ranking-item:hover {
  background: #e9ecef;
  transform: translateY(-1px);
}

.ranking-number {
  width: 18px;
  height: 18px;
  background: #007bff;
  color: white;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 10px;
  font-weight: 600;
  flex-shrink: 0;
}

.ranking-content {
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.ranking-name {
  font-size: 11px;
  font-weight: 500;
  color: #495057;
  margin-bottom: 2px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ranking-info {
  display: flex;
  align-items: center;
  gap: 4px;
  overflow: hidden;
  white-space: nowrap;
}

.level-tag {
  display: inline-block;
  padding: 1px 3px;
  border-radius: 2px;
  font-size: 8px;
  font-weight: 500;
  border: 1px solid;
  background: white;
  white-space: nowrap;
  flex-shrink: 0;
}

.level-critical {
  border-color: #dc3545;
  color: #dc3545;
}

.level-high {
  border-color: #fd7e14;
  color: #fd7e14;
}

.level-medium {
  border-color: #ffc107;
  color: #ffc107;
}

.level-low {
  border-color: #28a745;
  color: #28a745;
}

.level-info {
  border-color: #0dcaf0;
  color: #0aa2c0;
}

.ranking-count {
  display: inline-block;
  padding: 1px 3px;
  border-radius: 2px;
  font-size: 8px;
  font-weight: 500;
  color: white;
  white-space: nowrap;
  flex-shrink: 0;
}

.count-critical { background: #dc3545; }
.count-high { background: #fd7e14; }
.count-medium { background: #ffc107; }
.count-low { background: #28a745; }
.count-info { background: #0dcaf0; }

/* 最新漏洞样式 - 文本省略 */
/* 2026-09-17 行高修复：三个列表（最新任务/最新发现漏洞/风险资产排名）都是
   「固定高度卡片 + flex 纵向列表」。列表项自带 overflow:hidden，而 flex 项的
   `min-height:auto`（内容最小高度）在 overflow 非 visible 时会退化成 0 →
   项目可被压缩到比内容还矮，两行文字只剩一半（用户报障"文字只能看到一半"）。
   这里显式 flex-shrink:0 锁住每行自然高度，改由列表自身滚动承载超出的行。 */
.recent-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
}

.recent-item {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px;
  background: #f8f9fa;
  border-radius: 4px;
  transition: all 0.2s ease;
  cursor: pointer;
  overflow: hidden;
  flex-shrink: 0;
}

.recent-item:hover {
  background: #e9ecef;
  transform: translateY(-1px);
}

.recent-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  margin-top: 4px;
  flex-shrink: 0;
}

.recent-content {
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.recent-name {
  font-size: 11px;
  font-weight: 500;
  color: #495057;
  margin-bottom: 2px;
  line-height: 1.3;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.recent-info {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 6px;
  overflow: hidden;
  white-space: nowrap;
}

.recent-target {
  font-size: 10px;
  color: #6c757d;
  font-family: 'JetBrains Mono', monospace;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  flex: 1;
}

.recent-time {
  font-size: 9px;
  color: #adb5bd;
  white-space: nowrap;
  flex-shrink: 0;
}

/* 风险资产样式 - 防止换行 */
/* 行高同「最新发现漏洞」：项目不许被压缩，超出由列表滚动（见 .recent-list 处说明） */
.asset-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
}

.asset-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px;
  background: #f8f9fa;
  border-radius: 4px;
  transition: all 0.2s ease;
  cursor: pointer;
  overflow: hidden;
  white-space: nowrap;
  flex-shrink: 0;
}

.asset-item:hover {
  background: #e9ecef;
  transform: translateY(-1px);
}

.asset-rank {
  width: 18px;
  height: 18px;
  background: #6c757d;
  color: white;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 10px;
  font-weight: 600;
  flex-shrink: 0;
}

.asset-content {
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.asset-ip {
  font-size: 11px;
  font-weight: 500;
  color: #495057;
  margin-bottom: 2px;
  font-family: 'JetBrains Mono', monospace;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.asset-info {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  overflow: hidden;
  white-space: nowrap;
}

.asset-type {
  font-size: 9px;
  color: #6c757d;
  flex-shrink: 0;
  white-space: nowrap;
}

.asset-score-bar {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 1;
  min-width: 40px;
  overflow: hidden;
}

.asset-score-fill {
  height: 6px;
  border-radius: 3px;
  transition: width 0.3s ease;
  flex: 1;
  min-width: 10px;
}

.risk-critical { background: #dc3545; }
.risk-high { background: #fd7e14; }
.risk-medium { background: #ffc107; }
.risk-low { background: #28a745; }

.asset-score-text {
  font-size: 9px;
  font-weight: 600;
  color: #495057;
  min-width: 20px;
  text-align: right;
  white-space: nowrap;
  flex-shrink: 0;
}


/* 滚动条美化 */
::-webkit-scrollbar {
  width: 4px;
  height: 4px;
}

::-webkit-scrollbar-track {
  background: #f1f3f4;
}

::-webkit-scrollbar-thumb {
  background: linear-gradient(135deg, #1478c8, #17a2b8);
  border-radius: 2px;
}

::-webkit-scrollbar-thumb:hover {
  background: linear-gradient(135deg, #0b5fa5, #12939f);
}

/* 防止内容超出边界 */
.chart-card .chart-content > * {
  max-width: 100%;
  overflow: hidden;
}

/* 三个纵向列表自身承载滚动（2026-11-01）：上面的 .chart-card .chart-content > * 通配规则
   特异性(0,2,0)更高且靠后，会把 .task-recent-list / .recent-list / .asset-list 自身声明的
   overflow-y:auto 压成 hidden（实测 computed overflowY=hidden，超出内容被静默裁剪、没有滚动条）。
   这里用更高特异性在其后恢复纵向滚动。 */
.chart-card .chart-content > .task-recent-list,
.chart-card .chart-content > .recent-list,
.chart-card .chart-content > .asset-list {
  overflow-x: hidden;
  overflow-y: auto;
}

/* SVG元素特殊处理 */
svg {
  overflow: visible !important;
}

/* 文本截断全局应用 */
.dashboard-container * {
  max-width: 100%;
  box-sizing: border-box;
}

/* 确保flex容器内的文本正确截断 */
.dashboard-container div,
.dashboard-container span,
.dashboard-container p,
.dashboard-container h1,
.dashboard-container h2,
.dashboard-container h3,
.dashboard-container h4,
.dashboard-container h5,
.dashboard-container h6 {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 允许某些特殊元素正常显示 */
.chart-content svg,
.pie-chart svg,
.trend-svg,
.bar-fill,
.asset-score-fill {
  white-space: normal;
  text-overflow: unset;
  overflow: visible;
}
</style>
