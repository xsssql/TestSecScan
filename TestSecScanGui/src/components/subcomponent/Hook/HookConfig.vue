<template>
  <div class="hook-config">
    <!-- 添加控件 - 强制一行 -->
    <div class="hook-controls-row">
      <select v-model="hookType" class="hook-form-select" @change="onTypeChange">
        <option value="all">All</option>
        <option value="vuln">{{ $t('Tree_Menu.Tree_Menu_vulnerabilityList') }}</option>
        <!-- AI 请求 Hook（2026-09-20）：按 AiAgent 内置工具名捕获该工具发出的请求，
             与漏洞 Hook 落同一份列表（见 docs 3.208）。放在漏洞之后，便于"漏洞 → AI 请求"的阅读顺序 -->
        <option value="ai">{{ $t('Hook.Type.AiRequest') }}</option>
        <option value="request">{{ $t('Hook.Field.RequestFull') }}</option>
        <option value="response">{{ $t('Hook.Field.ResponseFull') }}</option>
        <option value="url">{{ $t('Hook.Field.RequestUrl') }}</option>
      </select>

      <div class="search-container">
        <input
            type="text"
            v-model="hookKeyword"
            class="hook-form-input"
            :placeholder="hookType === 'ai' ? $t('Hook.Ph.AiTool') : $t('Hook.Ph.Keyword')"
            @input="onInput"
            @focus="onFocus"
            @blur="onBlur"
            @keydown.enter="searchHook"
        />
        <ul v-if="showDropdown && dropdownList.length > 0" class="search-dropdown">
          <li
              v-for="(item, index) in dropdownList"
              :key="index"
              @mousedown="selectDropdownItem(item)"
          >
            {{ item.CVEId ? `${item.Name}(${item.CVEId})` : item.Name }}
          </li>
        </ul>
      </div>
      <button class="hook-btn hook-btn-primary" @click="addHook">{{ $t('common.add') }}</button>
      <button class="hook-btn" @click="searchHook">{{ $t('common.search') }}</button>
    </div>

    <div class="hook-table-wrapper">
      <table class="hook-table">
        <thead>
        <tr>
          <th class="hook-th-checkbox">
            <input type="checkbox" @change="toggleAll" :checked="isAllSelected" />
          </th>
          <th>{{ $t('Hook.Field.Type') }}</th>
          <th>{{ $t('Hook.Field.VulnIde') }}</th>
          <th>{{ $t('CaAudit.Field.Keyword') }}</th>
          <th class="hook-th-enable">{{ $t('common.enabled') }}</th>
          <th class="hook-th-action">{{ $t('common.actions') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr
            v-for="(hook, idx) in filteredHookList"
            :key="idx"
            :class="{ 'hook-row-selected': hook.Selected }"
        >
          <td class="hook-td-checkbox">
            <input
                type="checkbox"
                v-model="hook.Selected"
                @change="syncEnableStatus(idx)"
            />
          </td>
          <td>
          <span class="hook-type-badge" :class="`hook-type-${hook.HookType}`">
            {{ getHookTypeLabel(hook.HookType) }}
          </span>
          </td>
          <td class="hook-keyword-td">{{ hook.VulnIde }}</td>
          <td class="hook-keyword-td">{{ hook.Keyword }}</td>
          <td class="hook-td-enable">
            <label class="hook-switch">
              <input
                  type="checkbox"
                  :checked="hook.Enabled"
                  @change="hook.Enabled = !hook.Enabled; SyncAllHooksToBackend()"
              />
              <span class="hook-slider round"></span>
            </label>
          </td>
          <td class="hook-td-action">
            <button class="hook-btn-link hook-btn-delete" @click="removeHook(idx)">{{ $t('common.delete') }}</button>
          </td>
        </tr>
        <tr v-if="filteredHookList.length === 0">
          <td colspan="6" class="hook-empty-cell">
            <div class="hook-empty-state">
              <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="#adb5bd" stroke-width="1.5"><circle cx="12" cy="12" r="10"/><line x1="8" y1="12" x2="16" y2="12"/></svg>
              <p>{{ $t('Hook.Empty.NoRules') }}</p>
            </div>
          </td>
        </tr>
        </tbody>
      </table>
    </div>

  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed,onMounted, onUnmounted } from 'vue'
import { $alert } from '@/components/js/utils/alert'
import tcpBus from "@/components/js/utils/tcpBus";
import {safeParseMessage} from "@/components/js/tools";

// ========================= TCP 取消订阅函数 =========================
// 保存 tcpBus.on 返回的取消订阅函数
// 在组件销毁时调用，防止事件重复监听导致内存泄漏

const { t } = useI18n()
let unsubscribeTcp: any = null


interface HookItem {
  HookType: string
  VulnIde: string
  Keyword: string
  Enabled: boolean
  Selected: boolean
}
// 定义漏洞对象的接口类型
interface VulnSearchItem {
  CVEId: string
  Name: string
  VulnIde: string
}

// 默认选中 'all'
const hookType = ref('all')
const hookKeyword = ref('')
const searchKeyword = ref('')
// 定义一个用于全量同步的定时器变量（放在函数外部或 script setup 顶层）
let syncDebounceTimer: ReturnType<typeof setTimeout> | null = null

const typeLabelMap = computed<Record<string, string>>(() => ({
  all: 'All',
  vuln: t('Tree_Menu.Tree_Menu_vulnerabilityList'),
  // AI 请求 Hook（2026-09-20）：按 AiAgent 内置工具名捕获请求
  ai: t('Hook.Type.AiRequest'),
  request: t('Hook.Field.RequestFull'),
  response: t('Hook.Field.ResponseFull'),
  url: t('Hook.Field.RequestUrl')
}))

const hookList = reactive<HookItem[]>([])
/**
 * 将 hook.HookType 转换为文本形式
 * @param type 后端返回的 HookType 字符串
 * @returns 对应的中文文本，如果匹配不到则返回原始字符串
 */
function getHookTypeLabel(type: string): string {
  if (!type) return ''

  // 统一转为小写处理，防止后端大小写不一致导致匹配失败
  const lowerType = type.toLowerCase()

  // 如果映射表里有就返回文本，没有就兜底返回原始类型
  return typeLabelMap.value[lowerType] || type
}

const filteredHookList = computed(() => {
  const query = searchKeyword.value.trim().toLowerCase() // 转为小写，实现不区分大小写搜索
  if (!query) return hookList

  return hookList.filter(h => {
    return (
        //支持中文类型标签 (如 "请求拦截") 或 英文原始类型 (如 "request")
        getHookTypeLabel(h.HookType) ||
        h.HookType.toLowerCase().includes(query) ||

        //  支持关键字搜索 (如 Name)
        h.Keyword.toLowerCase().includes(query) ||

        // 【新增】支持漏洞唯一标识符搜索 (如 "vuln-019ec...")
        (h.VulnIde && h.VulnIde.toLowerCase().includes(query))
    )
  })
})

const showDropdown = ref(false)
// 修改：类型更改为对象数组
const dropdownList = ref<VulnSearchItem[]>([])// 存储后端返回的实时数据

// 用于临时记录用户从下拉框选中的漏洞信息，点击“添加”按钮时使用
let currentSelectedVuln: VulnSearchItem | null = null

let debounceTimer: ReturnType<typeof setTimeout> | null = null

// 统一同步所有规则给后端（带 300ms 防抖处理）
function SyncAllHooksToBackend() {
  // 1. 如果在 300ms 内再次触发，清除上一次的定时器
  if (syncDebounceTimer) {
    clearTimeout(syncDebounceTimer)
  }

  // 2. 开启新的定时器，延迟 300ms 执行真正的发送逻辑
  syncDebounceTimer = setTimeout(async () => {
    try {
      // 将 Vue 的 reactive 响应式数组转为普通 JS 数组，方便序列化
      const rawList = JSON.parse(JSON.stringify(hookList))

      const result = {
        CommandA: "UpdateHookList",
        Data: {
          Total: hookList.length,
          Rules: rawList
        }
      }

      console.log('[TCP] 防抖触发：开始同步全量 Hook 规则到后端...', result)
      await window.api?.TcpSend("MainGui", result.CommandA, "scan", "", JSON.stringify(result))
    } catch (error) {
      console.error('[TCP] 同步全量 Hook 规则失败:', error)
    } finally {
      // 执行完毕后清空定时器指针
      syncDebounceTimer = null
    }
  }, 300) //  300ms 后执行
}

// 1. 发送 TCP 请求给后端获取漏洞模板列表
async function LoadVulnTemplateList(keyword = hookKeyword.value) {
  const result = { CommandA: "GetVulnKeyword", Data: { Search: keyword } }
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

// 1b. 「AI 请求 Hook」下拉候选：取**在线 AiAgent 上报的内置工具名**（2026-09-20）。
//
// 为什么不写死工具名清单：各节点工具集可能不同（技能白名单 / 外部工具），
// 写死会让用户选到一个本环境不存在的工具——配了却永远抓不到，界面还毫无提示。
// 控制器把在线 AiAgent 的工具目录当作候选源，返回结构与漏洞候选一致
// （Name=VulnIde=工具名，CVEId=权限短标签），故下拉渲染逻辑完全复用。
async function LoadAiHookToolList(keyword = hookKeyword.value) {
  const result = { CommandA: "GetAiHookToolList", Data: { Search: keyword } }
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

// 按当前类型选择候选来源：ai → AI 工具；其余（all/vuln）→ 漏洞列表
function loadHookCandidates(keyword = hookKeyword.value) {
  if (hookType.value === 'ai') return LoadAiHookToolList(keyword)
  return LoadVulnTemplateList(keyword)
}

//  发送 TCP 请求给后端获取用户设定的Hook规则
async function LoadHookRulesTemplateList(keyword = hookKeyword.value) {
  const result = { CommandA: "GetHookRulesList", Data: { Search: keyword } }
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

// 候选来源只有两类：漏洞列表（all/vuln）与 AI 工具（ai）；
// 其余类型（request/response/url）是"关键字直接匹配报文"，没有候选可提示 → 不弹下拉
function hookTypeHasCandidates(): boolean {
  return hookType.value === 'all' || hookType.value === 'vuln' || hookType.value === 'ai'
}

/**
 * 下拉是否该显示（单一判据，避免三处各写一份而互相打架）。
 *
 * 两类候选的触发条件**刻意不同**：
 *  · 漏洞（all/vuln）：必须有关键字——漏洞库很大，空输入全量列出既慢又没用；
 *  · AI 工具（ai）：**空输入也列出**——可 Hook 的工具只有几十个，用户第一次进来就得先
 *    看见"有哪些工具能被 Hook"（用户原话："主要下拉提示也需要注入"），
 *    否则他根本不知道该往里填什么。
 */
function shouldShowDropdown(): boolean {
  if (!hookTypeHasCandidates() || dropdownList.value.length === 0) return false
  if (hookType.value === 'ai') return true
  return !!hookKeyword.value.trim()
}

// 1. 监听输入框的 input 事件（防抖处理）
const onInput = () => {
  currentSelectedVuln = null

  if (!hookTypeHasCandidates()) {
    showDropdown.value = false
    return
  }
  showDropdown.value = true

  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => {
    loadHookCandidates(hookKeyword.value)
  }, 300)
}

// 选中下拉菜单中的某一项
const selectDropdownItem = (item: VulnSearchItem) => {
  // 输入框内回填 Name
  hookKeyword.value = item.Name
  // 缓存当前选中的漏洞对象
  currentSelectedVuln = item

  // 关键改动：如果当前是 'all'，用户既然选了漏洞，就把左侧下拉框自动切换为 'vuln'
  // （ai 类型下候选本就是工具名，不做任何切换，否则会把用户选的类型改掉）
  if (hookType.value === 'all') {
    hookType.value = 'vuln'
  }

  showDropdown.value = false
}
// 聚焦与失焦控制
const onFocus = () => {
  // AI 工具：聚焦时若还没候选（例如刚切到本类型），主动拉一次全量，
  // 让用户点开就能看到"有哪些工具可 Hook"
  if (hookType.value === 'ai' && dropdownList.value.length === 0) {
    loadHookCandidates('')
  }
  if (shouldShowDropdown()) {
    showDropdown.value = true
  }
}

const onBlur = () => {
  setTimeout(() => {
    showDropdown.value = false
  }, 200)
}


// 类型切换时清空
const onTypeChange = () => {
  dropdownList.value = []
  showDropdown.value = false
  currentSelectedVuln = null
  // 切到「AI 请求」时先把可 Hook 的工具全量拉一次：用户下一步就要在里面挑工具，
  // 等他在输入框里敲字才请求会显得"下拉是空的/坏了"
  if (hookType.value === 'ai') {
    loadHookCandidates('')
  }
}

const isAllSelected = computed(() =>
    filteredHookList.value.length > 0 && filteredHookList.value.every(h => h.Selected)
)

const toggleAll = () => {
  const newVal = !isAllSelected.value
  filteredHookList.value.forEach(h => {
    h.Selected = newVal
    h.Enabled = newVal
  })
  // 全选状态改变后，同步给后端
  SyncAllHooksToBackend()
}

const syncEnableStatus = (idx: number) => {
  // 勾选同步启用状态：选中即启用，取消选中即禁用
  hookList[idx].Enabled = hookList[idx].Selected

  //单行状态改变后，同步给后端
  SyncAllHooksToBackend()
}

const addHook = () => {
/*  if (!hookType.value || hookType.value === 'all') {
    $alert.warning('提示', '请选择具体的 Hook 类型')
    return
  }*/
  if (!hookKeyword.value.trim()) {
    $alert.warning(t('common.tip'), t('Hook.Alert.NeedKeyword'))
    return
  }

  let finalVulnIde = ''
  let finalKeyword = hookKeyword.value.trim()

  // 如果是漏洞列表类型
  if (hookType.value === 'vuln') {
    // 优先取下拉框中选中的信息（若用户手动修改了，看是否能和缓存对上）
    if (currentSelectedVuln && currentSelectedVuln.Name === finalKeyword) {
      finalVulnIde = currentSelectedVuln.VulnIde
      finalKeyword = currentSelectedVuln.Name
    } else {
      // 如果用户没有点下拉，而是自己手敲的，或者敲完改动了，需要判断下拉列表中有没有完全一样的 Name
      const match = dropdownList.value.find(v => v.Name === finalKeyword)
      if (match) {
        finalVulnIde = match.VulnIde
      }
    }
  }

  // AI 请求 Hook（2026-09-20）：**工具名必须落到 VulnIde**——AiAgent 侧就是按
  // VulnIde（=工具名）匹配的（见 aiAgent/aiHook.go），Keyword 只用于列表展示与搜索。
  // 与漏洞类型不同，这里不做"手敲也可"的宽松匹配：工具名必须是 AiAgent 真实存在的工具，
  // 否则规则永远匹配不到任何请求（用户会以为 Hook 坏了）。故必须从下拉候选中选。
  if (hookType.value === 'ai') {
    const name = finalKeyword
    const match = dropdownList.value.find(v => v.Name === name || v.VulnIde === name)
    if (!match) {
      $alert.warning(t('common.tip'), t('Hook.Alert.PickAiTool'))
      return
    }
    finalVulnIde = match.VulnIde || match.Name
    finalKeyword = match.Name
  }

  hookList.push({
    HookType: hookType.value,
    VulnIde: finalVulnIde, // 漏洞唯一Id / AI 工具名
    Keyword: finalKeyword, // 关键字列添加 Name
    Enabled: true,
    Selected: true
  })

  // 清空输入和缓存
  hookKeyword.value = ''
  currentSelectedVuln = null
  $alert.success(t('common.success'), t('Hook.Alert.RuleAdded'))

  // 添加成功后，同步给后端
  SyncAllHooksToBackend()
}

const removeHook = (index: number) => {
  hookList.splice(index, 1)
  //删除后，同步给后端
  SyncAllHooksToBackend()
}

const searchHook = () => {
  //const keyword = hookKeyword.value.trim()
  LoadHookRulesTemplateList(hookKeyword.value.trim())
/*  if (keyword === "") {
    // 1. 如果为空，清空前端过滤条件，让表格恢复显示全量（或等待后端加载）
    searchKeyword.value = ""
    // 2. 向后端发起请求获取最新记录

  } else {
    // 3. 如果不为空，直接触发前端本地搜索
    searchKeyword.value = keyword
  }*/
}

// 收到后端数据的处理函数
function HookSearchKeywordList(TaskIde: string, Result: any) {
  console.warn('[Result] 漏洞列表数据:', Result)
  if (Array.isArray(Result)) {
    dropdownList.value = Result

    // 关键修正：确保当前类型依旧是候选型（all/vuln/ai）时才渲染面板，
    // 防止防抖延迟期间用户切到了别的数据类型（request/response/url 没有候选）
    showDropdown.value = shouldShowDropdown()
  } else {
    dropdownList.value = []
    showDropdown.value = false
  }
}

// ===== TCP 接收端逻辑纠错 =====
function hook_config_TcpOnReceiveGoData(): void {
  unsubscribeTcp = tcpBus.on('hook_config', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      if (!data) return
      const decoder: TextDecoder = new TextDecoder('utf-8')
      let strData: string
      if (typeof data === 'string') {
        strData = data
      } else if (data instanceof Uint8Array || Array.isArray(data)) {
        strData = decoder.decode(new Uint8Array(data))
      } else {
        return
      }

      const msg = safeParseMessage(strData)
      if (!msg) return

      switch (msg.CommandA) {
        case 'HookVulnSearchList':{
          // 修正原先判断条件 !msg.Data.data 不一致的 BUG，根据实际结构判断 msg.Data.Result
          if (!msg.Data || !Array.isArray(msg.Data.Result)) {
            console.warn('[hook_config_TcpOnReceiveGoData] 漏洞列表数据格式错误:', msg.Data)
            break
          }

          // 执行解析
          HookSearchKeywordList(msg.TaskIde, msg.Data.Result)
          break
        }
        case 'ReturnHookRulesList': {
          // 不打印后端返回的原始规则数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）

          // 1. 正确的校验：msg.Data 是个对象，直接判断它里面的 Rules 是不是数组
          if (msg.Data && Array.isArray(msg.Data.Rules)) {

            // 2. 清空原有的前端表格数据
            hookList.length = 0

            // 3. 将后端最新的 Rules 规则压入响应式数组中
            hookList.push(...msg.Data.Rules)

            console.log('[TCP] 列表已成功更新，当前条数:', msg.Data.Total || msg.Data.Rules.length)
          } else {
            console.warn('[TCP] 收到数据，但 Data.Rules 结构不正确或非数组:', msg.Data)
          }
          break
        }
        default:
          break
      }
    } catch (err: any) {
      console.error('[vuln_list]❌ handleReceivedData 异常:', err.stack)
    }
  })
}


onMounted(async () => {
 hook_config_TcpOnReceiveGoData()
  await LoadHookRulesTemplateList()

})
onUnmounted((): void => {
  if (unsubscribeTcp) {
    unsubscribeTcp();
    unsubscribeTcp = null
  }
})
</script>

<style scoped>
.hook-config {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  overflow: hidden;
}

/* 控件行 - 强制一行不换行 */
.hook-controls-row {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-shrink: 0;
  flex-wrap: nowrap;
  /* overflow: hidden; */ /* 👈 把这行删掉或者注释掉，改成下面这样 */
  overflow: visible !important;
  position: relative;
}
.hook-form-select {
  padding: 7px 10px;
  border: 1px solid #ced4da;
  border-radius: 4px;
  font-size: 13px;
  background: white;
  flex-shrink: 0;
  min-width: 0;
}
.hook-form-input {
  flex: 1;
  padding: 7px 10px;
  border: 1px solid #ced4da;
  border-radius: 4px;
  font-size: 13px;
  outline: none;
  min-width: 0;
}
.hook-form-input:focus {
  border-color: #007bff;
  box-shadow: 0 0 0 2px rgba(0,123,255,0.15);
}
.hook-btn {
  padding: 7px 16px;
  border: 1px solid #ced4da;
  background: white;
  border-radius: 4px;
  cursor: pointer;
  font-size: 12px;
  color: #495057;
  white-space: nowrap;
  flex-shrink: 0;
  transition: all 0.2s;
}
.hook-btn:hover { background: #f1f3f5; }
.hook-btn-primary {
  background: #007bff;
  color: white;
  border-color: #007bff;
}
.hook-btn-primary:hover { background: #0056b3; }

/* 表格 */
.hook-table-wrapper {
  flex: 1;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  overflow: auto;
  background: white;
}
.hook-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.hook-table thead {
  position: sticky;
  top: 0;
  z-index: 5;
}
.hook-table th {
  background: #f8f9fa;
  padding: 8px 10px;
  text-align: left;
  border-bottom: 2px solid #dee2e6;
  font-weight: 600;
  color: #495057;
  white-space: nowrap;
}
.hook-th-checkbox { width: 45px; text-align: center; }
.hook-th-enable { width: 70px; text-align: center; }
.hook-th-action { width: 70px; text-align: center; }
.hook-table td {
  padding: 8px 10px;
  border-bottom: 1px solid #f1f3f4;
}
.hook-td-checkbox { text-align: center; }
.hook-td-checkbox input[type="checkbox"] {
  width: 15px;
  height: 15px;
  cursor: pointer;
  accent-color: #007bff;
}
.hook-td-enable { text-align: center; }
.hook-td-action { text-align: center; }
.hook-table tr:hover { background: #f8f9fa; }
.hook-row-selected { background: #e8f4fd !important; }

/* Hook 类型标签 */
.hook-type-badge {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 3px;
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
}
.hook-type-request { background: #d1ecf1; color: #0c5460; }
.hook-type-response { background: #d4edda; color: #155724; }
/* AI 请求 Hook（2026-09-20）：与漏洞/请求/响应等类型在列表里一眼可分 */
.hook-type-ai { background: #ede7ff; color: #4b2fa8; }
.hook-type-payload { background: #fff3cd; color: #856404; }
.hook-type-header { background: #f8d7da; color: #721c24; }
.hook-type-cookie { background: #e2d9f3; color: #4a2d7a; }

/* 关键字列 */
.hook-keyword-td {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
  color: #d9534f;
}

/* 开关 */
.hook-switch {
  position: relative;
  display: inline-block;
  width: 38px;
  height: 20px;
}
.hook-switch input {
  opacity: 0;
  width: 0;
  height: 0;
}
.hook-slider {
  position: absolute;
  cursor: pointer;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background-color: #ccc;
  transition: 0.3s;
  border-radius: 20px;
}
.hook-slider:before {
  position: absolute;
  content: "";
  height: 14px;
  width: 14px;
  left: 3px;
  bottom: 3px;
  background-color: white;
  transition: 0.3s;
  border-radius: 50%;
}
.hook-switch input:checked + .hook-slider { background-color: #28a745; }
.hook-switch input:checked + .hook-slider:before { transform: translateX(18px); }

/* 删除按钮 */
.hook-btn-link {
  background: none;
  border: none;
  color: #dc3545;
  cursor: pointer;
  font-size: 12px;
  padding: 2px 6px;
  border-radius: 3px;
}
.hook-btn-link:hover { background: #fce4e4; }

/* 空状态 */
.hook-empty-cell { text-align: center; }
.hook-empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 40px;
  color: #adb5bd;
}
.hook-empty-state p { margin-top: 12px; font-size: 13px; }

/* 滚动条 */
.hook-table-wrapper::-webkit-scrollbar {
  width: 5px;
  height: 5px;
}
.hook-table-wrapper::-webkit-scrollbar-thumb {
  background: #c1c1c1;
  border-radius: 3px;
}
/* 新增：搜索容器与下拉框样式 */
.search-container {
  position: relative;
  flex: 1;
  display: flex;
}

.search-container .hook-form-input {
  width: 100%;
}

.search-dropdown {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  right: 0;
  background: #ffffff !important;
  border: 1px solid #ced4da;
  border-radius: 4px;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
  max-height: 240px; /* 超过20个支持滚动 */
  overflow-y: auto;  /* 纵向滚动条 */
  margin: 0;
  padding: 5px 0;
  list-style: none;
  z-index: 9999 !important; /* 确保在表格和所有组件上方高亮显示 */
  text-align: left;
}

.search-dropdown li {
  padding: 8px 12px;
  font-size: 13px;
  color: #495057;
  cursor: pointer;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.search-dropdown li:hover {
  background-color: #f1f3f5;
  color: #007bff;
}

/* 滚动条美化 */
.search-dropdown::-webkit-scrollbar {
  width: 6px;
}
.search-dropdown::-webkit-scrollbar-thumb {
  background: #ced4da;
  border-radius: 3px;
}
.search-dropdown::-webkit-scrollbar-thumb:hover {
  background: #adb5bd;
}
</style>