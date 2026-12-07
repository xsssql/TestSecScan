<!--
  文件名: BruteForce/BruteResponseTab.vue
  功能: 爆破列表「返回包处理」主页签（2026-10-06，3.500 用户需求）

  内容（自②Payload 设置页签整体迁入）：
    · 返回匹配字符（3.503 重做；3.519 逐行独立选项；2026-10-31 表格重设计）：
      左侧关键字表格（id + 勾选启用 + 匹配字符 + 文本/正则 + 排除协议头 + 忽略大小写 +
      成功认定 + 匹配位置下拉 + 删除）—— 2026-10-31（用户需求）：原 状态码/协议头 两布尔列
      合并为「匹配位置」下拉列（响应包/返回协议头/状态码/完整包，默认响应包），并修复
      双横向滚动条下列头错位（表头与行体并入同一滚动容器 + 表头 sticky 吸顶）；
      右侧「匹配位置」下拉框 + 输入框 + 添加按钮 + **新关键字默认选项**（文本字符/正则
      互斥、排除协议头、不区分大小写、成功认定标记符 —— 3.519 从卡片底部移到右侧添加框
      下方，作为新行的初始选项；每个开关的 ⓘ 紧跟开关文字）。默认关键字：状态码 200
      （默认启用成功认定，2026-10-31 用户需求）+ error / access / syntax / Login / Not Found
      （3.503）。每个关键字在④爆破列表里是一列勾选框（命中勾上），见 BruteResultTab。
    · 其他设置：扫描节点 / 攻击模式 / HTTPS + 基础设置（线程/重试/延时/重定向/URL编码/请求体编码/结果上限）
      + 负载均衡设置（命中状态码 / 响应字符 → 重新请求）。
      （原「成功判定 > 成功状态码」小节已删，2026-10-31 用户需求：成功判定唯一取决于
      返回匹配字符勾了「成功认定」的行。）
-->
<template>
  <div class="bfs-root">
    <div class="bfs-scroll">
      <!-- ══════════ 返回匹配字符（3.503 重做；3.519 逐行独立选项） ══════════ -->
      <div class="bfs-card">
        <div class="bfs-card-head">{{ $t('Brute.Set.MatchTitle') }}</div>
        <div class="bfs-card-body">
          <!-- 3.518 关键字匹配范围（多步任务）：选择哪些步骤的响应参与命中判定；不勾 = 仅判定步。
               2026-10-08：勾选框统一为开关皮肤（原 3.522 的胶囊样式改由 .bf-switch.sm 承担，
               全模块只保留"开关"一种勾选范式）。2026-10-31：说明长文本并入标题旁气泡 -->
          <div class="brk-scope-row" v-if="(steps?.length || 0) > 1">
            <span class="bfs-sub" style="font-weight:600">{{ $t('Brute.Set.MatchScope') }}</span>
            <HintIcon :text="$t('Brute.Set.MatchScopeTip')" />
            <label v-for="(st, i) in steps" :key="st.id" class="bf-switch sm">
              <input
                  type="checkbox"
                  :checked="(settings.matchSteps || []).includes(i)"
                  @change="toggleMatchStep(i, ($event.target as HTMLInputElement).checked)"
              />
              <span class="bf-switch-track"></span>
              <span class="bf-switch-label">{{ $t('Brute.Step.Tab', { n: i + 1 }) }}</span>
            </label>
          </div>

          <div class="brk-match-layout">
            <!-- 左：已添加的匹配字符表格（id 从 0 起，与节点命中下标同口径；3.519 起每行独立勾选各选项；
                 3.522 起列宽可拖拽调整，匹配字符列保持弹性吸收剩余空间；
                 2026-10-30 起新增 成功 列与匹配域；2026-10-31（用户需求）：状态码/协议头两列合并为
                 「匹配位置」下拉列（''=响应包/'headers'/'status'/'full'），并新增「完整包」域 -->
            <div class="brk-match-table">
              <!-- 2026-10-31：列头说明改为 TipBubble 悬停气泡（列头窄，直接包裹列名文字，不占宽）；
                   表头与行体同进同一个横向滚动容器（修复双滚动条下列头错位），纵向滚动时表头 sticky 吸顶 -->
              <div class="brk-match-scroll">
                <div class="brk-match-head" :style="gridStyle">
                  <div class="brk-col">{{ $t('Brute.Set.ThId') }}</div>
                  <div class="brk-col">
                    <TipBubble :content="$t('Brute.Set.ColEnableTip')"><span>{{ $t('Brute.Set.ColEnable') }}</span></TipBubble>
                    <span class="brk-resizer" @mousedown="startResize(1, $event)"></span>
                  </div>
                  <div class="brk-col">
                    <TipBubble :content="$t('Brute.Set.Tip.MatchCol')"><span>{{ $t('Brute.Set.ThMatch') }}</span></TipBubble>
                  </div>
                  <div class="brk-col">
                    <TipBubble :content="$t('Brute.Set.Tip.TextCol')"><span>{{ $t('Brute.Set.ColText') }}</span></TipBubble>
                    <span class="brk-resizer" @mousedown="startResize(3, $event)"></span>
                  </div>
                  <div class="brk-col">
                    <TipBubble :content="$t('Brute.Set.Tip.RegexCol')"><span>{{ $t('Brute.Set.ColRegex') }}</span></TipBubble>
                    <span class="brk-resizer" @mousedown="startResize(4, $event)"></span>
                  </div>
                  <div class="brk-col">
                    <TipBubble :content="$t('Brute.Set.ExcludeHeadersHint')"><span>{{ $t('Brute.Set.ExcludeHeaders') }}</span></TipBubble>
                    <span class="brk-resizer" @mousedown="startResize(5, $event)"></span>
                  </div>
                  <div class="brk-col">
                    <TipBubble :content="$t('Brute.Set.Tip.CaseInsensitive')"><span>{{ $t('Brute.Set.CaseInsensitive') }}</span></TipBubble>
                    <span class="brk-resizer" @mousedown="startResize(6, $event)"></span>
                  </div>
                  <div class="brk-col">
                    <TipBubble :content="$t('Brute.Set.ColSuccessTip')"><span>{{ $t('Brute.Set.ColSuccess') }}</span></TipBubble>
                    <span class="brk-resizer" @mousedown="startResize(7, $event)"></span>
                  </div>
                  <div class="brk-col">
                    <TipBubble :content="$t('Brute.Set.Tip.Target')"><span>{{ $t('Brute.Set.ColTarget') }}</span></TipBubble>
                  </div>
                  <div class="brk-col"></div>
                </div>
                <div v-if="matchList.length === 0" class="bfs-proc-empty" style="padding:8px">{{ $t('Brute.Set.MatchEmpty') }}</div>
                <div v-for="(kw, i) in matchList" :key="i" class="brk-match-row" :class="{ 'brk-match-off': !kw.enabled }" :style="gridStyle">
                  <div class="brk-match-id">{{ i }}</div>
                  <!-- 行内选项统一为**紧凑开关**（.sm，28×16）：列宽 48px 级别也放得下；
                       文本字符/正则两列仍是各自独立的布尔列（互斥由 setMode 保证），
                       不做分段控件 —— 那样会破坏"一列一个布尔值 + 列宽可拖"的表格模型。 -->
                  <div :title="$t('Brute.Set.ColEnableTip')">
                    <label class="bf-switch sm">
                      <input type="checkbox" :checked="kw.enabled" @change="setEnabled(i, ($event.target as HTMLInputElement).checked)" />
                      <span class="bf-switch-track"></span>
                    </label>
                  </div>
                  <div :title="kw.text">{{ kw.text }}</div>
                  <div :title="$t('Brute.Set.ColText')">
                    <label class="bf-switch sm">
                      <input type="checkbox" :checked="!kw.useRegex" @change="setMode(i, false)" />
                      <span class="bf-switch-track"></span>
                    </label>
                  </div>
                  <div :title="$t('Brute.Set.ColRegex')">
                    <label class="bf-switch sm">
                      <input type="checkbox" :checked="kw.useRegex" @change="setMode(i, true)" />
                      <span class="bf-switch-track"></span>
                    </label>
                  </div>
                  <div :title="$t('Brute.Set.ExcludeHeadersHint')">
                    <label class="bf-switch sm">
                      <input type="checkbox" :checked="kw.excludeHeaders" @change="setOpt(i, 'excludeHeaders', ($event.target as HTMLInputElement).checked)" />
                      <span class="bf-switch-track"></span>
                    </label>
                  </div>
                  <div :title="$t('Brute.Set.CaseInsensitive')">
                    <label class="bf-switch sm">
                      <input type="checkbox" :checked="kw.caseInsensitive" @change="setOpt(i, 'caseInsensitive', ($event.target as HTMLInputElement).checked)" />
                      <span class="bf-switch-track"></span>
                    </label>
                  </div>
                  <div :title="$t('Brute.Set.ColSuccessTip')">
                    <label class="bf-switch sm">
                      <input type="checkbox" :checked="kw.markSuccess" @change="setOpt(i, 'markSuccess', ($event.target as HTMLInputElement).checked)" />
                      <span class="bf-switch-track"></span>
                    </label>
                  </div>
                  <div class="brk-match-target" :title="$t('Brute.Set.Tip.Target')">
                    <select class="bfs-select brk-target-select"
                            :value="kw.target || ''"
                            @change="setTarget(i, ($event.target as HTMLSelectElement).value as KeywordTarget)">
                      <option value="">{{ $t('Brute.Set.TargetBody') }}</option>
                      <option value="headers">{{ $t('Brute.Set.TargetHeaders') }}</option>
                      <option value="status">{{ $t('Brute.Set.TargetStatus') }}</option>
                      <option value="full">{{ $t('Brute.Set.TargetFull') }}</option>
                    </select>
                  </div>
                  <div><button class="bfs-btn sm danger" @click="removeMatch(i)">×</button></div>
                </div>
              </div>
            </div>

            <!-- 右：添加区 + 新关键字默认选项（3.519 从卡片底部移入此处）；
                 2026-10-31 添加按钮与各选项配气泡，说明长文本并入气泡；
                 2026-10-31（用户需求）：输入框前加「匹配位置」下拉框（默认响应包），
                 默认选项里新增「成功认定标记符」开关；每个开关的 ⓘ 气泡紧跟开关文字
                 （2026-10-31 修复：原来 ⓘ 独占 newopts 网格单元格掉到每行行首） -->
            <div class="brk-match-side">
              <div class="bfs-row">
                <select class="bfs-select brk-target-select" v-model="settings.keywordTarget"
                        :title="$t('Brute.Set.Tip.Target')">
                  <option value="">{{ $t('Brute.Set.TargetBody') }}</option>
                  <option value="headers">{{ $t('Brute.Set.TargetHeaders') }}</option>
                  <option value="status">{{ $t('Brute.Set.TargetStatus') }}</option>
                  <option value="full">{{ $t('Brute.Set.TargetFull') }}</option>
                </select>
                <input class="bfs-input flex" v-model="newKeyword" :placeholder="$t('Brute.Set.MatchPh')" @keyup.enter="addMatch" />
                <TipBubble :content="$t('Brute.Set.Tip.AddMatch')">
                  <button class="bfs-btn primary" @click="addMatch">{{ $t('Brute.Processing.Add') }}</button>
                </TipBubble>
              </div>
              <!-- 新关键字按这些开关添加；表格里可逐行再改（互斥：文本字符/正则表达式）。
                   每组开关+ⓘ 包一层 .brk-opt（inline-flex），保证 ⓘ 紧跟开关文字不换行到行首 -->
              <div class="brk-match-newopts">
                <span class="brk-opt">
                  <label class="bf-switch">
                    <input type="checkbox" :checked="!settings.keywordUseRegex" @change="setUseRegex(false)" />
                    <span class="bf-switch-track"></span>
                    <span class="bf-switch-label">{{ $t('Brute.Set.TextChars') }}</span>
                  </label>
                  <HintIcon :text="$t('Brute.Set.Tip.Mode')" />
                </span>
                <span class="brk-opt">
                  <label class="bf-switch">
                    <input type="checkbox" :checked="settings.keywordUseRegex" @change="setUseRegex(true)" />
                    <span class="bf-switch-track"></span>
                    <span class="bf-switch-label">{{ $t('Brute.Set.KeywordRegex') }}</span>
                  </label>
                </span>
                <span class="brk-opt">
                  <label class="bf-switch">
                    <input type="checkbox" v-model="settings.keywordExcludeHeaders" />
                    <span class="bf-switch-track"></span>
                    <span class="bf-switch-label">{{ $t('Brute.Set.ExcludeHeaders') }}</span>
                  </label>
                  <HintIcon :text="$t('Brute.Set.ExcludeHeadersHint')" />
                </span>
                <span class="brk-opt">
                  <label class="bf-switch">
                    <input type="checkbox" v-model="settings.keywordCaseInsensitive" />
                    <span class="bf-switch-track"></span>
                    <span class="bf-switch-label">{{ $t('Brute.Set.CaseInsensitive') }}</span>
                  </label>
                  <HintIcon :text="$t('Brute.Set.Tip.CaseInsensitive')" />
                </span>
                <span class="brk-opt">
                  <label class="bf-switch">
                    <input type="checkbox" v-model="settings.keywordMarkSuccess" />
                    <span class="bf-switch-track"></span>
                    <span class="bf-switch-label">{{ $t('Brute.Set.SuccessMarker') }}</span>
                  </label>
                  <HintIcon :text="$t('Brute.Set.Tip.SuccessMarker')" />
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- ══════════ 其他设置 ══════════ -->
      <div class="bfs-card">
        <div class="bfs-card-head">{{ $t('Brute.Set.Title') }}</div>
        <div class="bfs-card-body">
          <!-- 扫描节点 / 攻击模式 / HTTPS 已删除（3.504 用户需求）：①数据包页签的执行栏里已有，不再重复 -->

          <!-- 基础设置（请求体编码已删，3.504：统一取 设置>其他设置>页面编码，见 BruteForceModule 的 BodyCharset 组装）；
               2026-10-31 每个字段配 HintIcon 气泡 -->
          <div class="bfs-card-head" style="background:transparent;border:none;padding:2px 0">{{ $t('Brute.Set.Basic') }}</div>
          <div class="bfs-grid">
            <div class="bfs-field">
              <!-- 2026-11-01（用户需求）：压测模式下线程数不参与（压测并发 = ②并发数 VU），置灰防误解 -->
              <span>{{ $t('Brute.Set.Threads') }}<HintIcon :text="$t(stressOn ? 'Brute.Set.Tip.ThreadsStressOn' : 'Brute.Set.Tip.Threads')" /></span>
              <input class="bfs-input" type="number" min="1" max="200" v-model.number="settings.threads" :disabled="stressOn" />
            </div>
            <div class="bfs-field">
              <span>{{ $t('Brute.Set.RetryCount') }}<HintIcon :text="$t('Brute.Set.Tip.RetryCount')" /></span>
              <input class="bfs-input" type="number" min="0" max="20" v-model.number="settings.retryCount" />
            </div>
            <div class="bfs-field">
              <span>{{ $t('Brute.Set.RetryPause') }}<HintIcon :text="$t('Brute.Set.Tip.RetryPause')" /></span>
              <input class="bfs-input" type="number" min="0" v-model.number="settings.retryPauseMs" />
            </div>
            <div class="bfs-field">
              <span>{{ $t('Brute.Set.Delay') }}<HintIcon :text="$t('Brute.Set.Tip.Delay')" /></span>
              <input class="bfs-input" type="number" min="0" v-model.number="settings.delayMs" />
            </div>
            <div class="bfs-field">
              <span>{{ $t('Brute.Set.MaxRows') }}<HintIcon :text="$t('Brute.Set.MaxRowsHint')" /></span>
              <input class="bfs-input mid" type="number" min="1000" max="10000000" step="100000" v-model.number="settings.maxRows" />
            </div>
          </div>

          <!-- 自动重定向 / URL编码（3.504：从基础设置网格移到负载均衡设置上方） -->
          <div class="bfs-row">
            <label class="bf-switch">
              <input type="checkbox" v-model="settings.followRedirect" />
              <span class="bf-switch-track"></span>
              <span class="bf-switch-label">{{ $t('Brute.Set.FollowRedirect') }}</span>
            </label>
            <HintIcon :text="$t('Brute.Set.Tip.FollowRedirect')" />
            <label class="bf-switch">
              <input type="checkbox" v-model="settings.urlEncodePayload" />
              <span class="bf-switch-track"></span>
              <span class="bf-switch-label">{{ $t('Brute.Set.UrlEncode') }}</span>
            </label>
            <HintIcon :text="$t('Brute.Set.Tip.UrlEncode')" />
          </div>

          <!-- 负载均衡设置（2026-10-31：用法说明并入小标题旁气泡，不再平铺） -->
          <div class="bfs-card-head" style="background:transparent;border:none;padding:2px 0">
            {{ $t('Brute.Set.Balance') }}
            <HintIcon :text="$t('Brute.Set.BalanceHint')" />
          </div>
          <div class="bfs-grid">
            <div class="bfs-field">
              <span>{{ $t('Brute.Set.RetryStatus') }}<HintIcon :text="$t('Brute.Set.Tip.RetryStatus')" /></span>
              <input class="bfs-input mid" v-model="settings.retryStatusCodes" :placeholder="$t('Brute.Ph.RetryStatus')" />
            </div>
            <div class="bfs-field">
              <span>{{ $t('Brute.Set.RetryBody') }}<HintIcon :text="$t('Brute.Set.Tip.RetryBody')" /></span>
              <input class="bfs-input mid" v-model="settings.retryBodyKeywords" :placeholder="$t('Brute.Ph.RetryBody')" />
            </div>
          </div>

          <!-- 成功判定（2026-10-30 压测并入爆破列表时引入的「成功状态码」输入框）已删除
               （2026-10-31 用户需求）：成功判定唯一取决于上方返回匹配字符里勾了
               「成功认定」（markSuccess）的启用行 —— 压测按行 target 域拆成 SuccessRules 下发，
               爆破报告以「命中成功认定行」统计成果（见 BruteForceModule.startStressFlow /
               beginBruteRecording）。 -->
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import type { BruteKeywordItem, BruteSettings, BruteStep, KeywordTarget } from '@/components/js/utils/bruteForce/bruteTypes.ts'
import { itemsToKeywordText } from '@/components/js/utils/bruteForce/bruteTemplate.ts'
// 2026-10-31（用户需求）：全功能气泡提示 —— HintIcon=标签旁 ⓘ，TipBubble=表头/按钮悬停气泡
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'

const props = defineProps<{
  settings: BruteSettings
  /** 全部步骤（3.518：多步时显示"关键字匹配范围"勾选） */
  steps: BruteStep[]
  /** 压测模式开关（2026-11-01 用户需求）：开启时「立即执行」走压测链路，
   *  并发由 ②「并发数（VU）」控制 —— 本页「线程数」置灰不生效（气泡提示口径切换） */
  stressOn?: boolean
}>()

/** 切换某一步骤是否参与关键字命中判定（不勾任何步骤 = 仅判定步，兼容缺省语义） */
function toggleMatchStep(stepIdx: number, on: boolean) {
  const cur = new Set(props.settings.matchSteps || [])
  if (on) cur.add(stepIdx)
  else cur.delete(stepIdx)
  props.settings.matchSteps = [...cur].sort((a, b) => a - b)
}

// ───────────────────────── 表格列宽（3.522：表头可拖拽调宽） ─────────────────────────
// 10 列 = id｜勾选｜匹配字符｜文本｜正则｜排除协议头｜不区分大小写｜成功认定｜匹配位置｜删除。
// 「匹配字符」列保持 minmax(90px,1fr) 弹性吸收剩余空间（拖宽其它列它会自动让位）；
// 其余可调列拖右缘改 px，记进 localStorage（会话间保留；想恢复默认清掉该键即可）。
// 2026-10-31（用户需求）：原 状态码/协议头 两布尔列合并为「匹配位置」下拉列（固定宽，
// 不参与拖拽 —— 下拉框压太窄会截断选项），并新增「完整包」域；旧会话保存的 11 列数组
// 长度不匹配 → 自动回落默认。
const COLS_STORE_KEY = 'bruteMatchColWidths'
const DEFAULT_COLS = ['34px', '48px', 'minmax(90px, 1fr)', '56px', '56px', '84px', '96px', '64px', '104px', '30px']
const RESIZABLE = [1, 3, 4, 5, 6, 7] // 可拖拽列的下标（id/匹配字符/匹配位置/删除列除外）
/**
 * 含开关的列宽下限（2026-10-08）：紧凑开关 28px + 单元格左右内边距 16px + 余量。
 * 为什么不能再小：单元格是 `overflow:hidden`，塞不下时会把开关**裁掉半边**（看起来像坏了）。
 * 窄容器只能"降级内容"，不能"压扁控件"——与插件页 `nowrap` 重叠事故同一教训。
 */
const MIN_SWITCH_COL = 48

/** 把 localStorage 里的列宽抬到开关下限（旧会话存的是勾选框时代的 36px 级宽度） */
function clampColWidth(text: string): string {
  const w = parseFloat(text)
  return Number.isFinite(w) && w < MIN_SWITCH_COL ? MIN_SWITCH_COL + 'px' : text
}

const cols = ref<string[]>((() => {
  try {
    const saved = JSON.parse(localStorage.getItem(COLS_STORE_KEY) || 'null')
    if (Array.isArray(saved) && saved.length === DEFAULT_COLS.length) {
      return (saved as string[]).map((c, k) => (RESIZABLE.includes(k) ? clampColWidth(c) : c))
    }
  } catch { /* 忽略损坏数据走默认 */ }
  return [...DEFAULT_COLS]
})())
const gridStyle = computed(() => ({ gridTemplateColumns: cols.value.join(' ') }))

function startResize(colIdx: number, e: MouseEvent) {
  if (!RESIZABLE.includes(colIdx)) return
  e.preventDefault()
  e.stopPropagation()
  const startX = e.clientX
  const startW = parseFloat(cols.value[colIdx]) || 40
  const onMove = (ev: MouseEvent) => {
    const w = Math.max(MIN_SWITCH_COL, Math.round(startW + ev.clientX - startX))
    cols.value = cols.value.map((c, k) => (k === colIdx ? w + 'px' : c))
  }
  const onUp = () => {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    try { localStorage.setItem(COLS_STORE_KEY, JSON.stringify(cols.value)) } catch { /* 忽略 */ }
  }
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

// ───────────────────────── 返回匹配字符（3.503；3.519 逐行独立选项） ─────────────────────────
// keywordItems 是唯一事实来源（每行 enabled/useRegex/excludeHeaders/caseInsensitive），
// settings.keywords 是其派生文本（itemsToKeywordText 每次同步回写）——列头/节点命中下标同口径。

/** 已添加的匹配字符（表格行，id 即下标；含未勾选行 —— 未勾选仍占下标但不参与匹配） */
const matchList = computed<BruteKeywordItem[]>(() => props.settings.keywordItems || [])

const newKeyword = ref('')

/** 写回 items 并同步派生文本（数组整体替换保证响应式） */
function writeItems(list: BruteKeywordItem[]) {
  props.settings.keywordItems = list
  props.settings.keywords = itemsToKeywordText(list)
}

function addMatch() {
  const kw = newKeyword.value.trim()
  if (!kw) return
  const s = props.settings
  // 新行按右侧下拉框（匹配位置）+ 勾选框（新关键字默认选项）生成初始配置；表格里可逐行再改
  writeItems([...(s.keywordItems || []), {
    text: kw,
    enabled: true,
    useRegex: !!s.keywordUseRegex,
    excludeHeaders: !!s.keywordExcludeHeaders,
    caseInsensitive: !!s.keywordCaseInsensitive,
    markSuccess: !!s.keywordMarkSuccess,
    target: (s.keywordTarget || '') as KeywordTarget,
  }])
  newKeyword.value = ''
}

function removeMatch(i: number) {
  const list = (props.settings.keywordItems || []).slice()
  list.splice(i, 1)
  writeItems(list)
}

/** 行内改单个选项（enabled / useRegex / excludeHeaders / caseInsensitive / markSuccess） */
function updateItem(i: number, patch: Partial<BruteKeywordItem>) {
  const list = (props.settings.keywordItems || []).slice()
  if (!list[i]) return
  list[i] = { ...list[i], ...patch }
  writeItems(list)
}

function setEnabled(i: number, on: boolean) { updateItem(i, { enabled: on }) }

/** 文本字符 / 正则表达式 互斥（数据层是每行的 useRegex 布尔） */
function setMode(i: number, useRegex: boolean) { updateItem(i, { useRegex }) }

function setOpt(i: number, key: 'excludeHeaders' | 'caseInsensitive' | 'markSuccess', v: boolean) {
  updateItem(i, { [key]: v } as Partial<BruteKeywordItem>)
}

/**
 * 匹配位置（2026-10-30 引入匹配域；2026-10-31 用户需求改为下拉单选）：
 * ''=响应包（旧口径）/ 'headers'=返回协议头区 / 'status'=状态行 / 'full'=完整包。
 * 数据层是每行一个 target 字段；target='status' 的行文本按状态码规格解析（节点侧）。
 */
function setTarget(i: number, target: KeywordTarget) {
  updateItem(i, { target })
}

/** 右侧勾选框：新关键字的默认选项（文本字符 / 正则表达式互斥） */
function setUseRegex(v: boolean) { props.settings.keywordUseRegex = v }
</script>

<style src="@/components/css/BruteForce/BrutePayloadTab.css" scoped></style>
<style src="@/components/css/BruteForce/BruteSwitch.css" scoped></style>
