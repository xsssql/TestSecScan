<!--
  插件目录沙箱（2026-10-12 新增，同日两轮按用户反馈重写）
  ------------------------------------------------------------
  「插件商店 > 设置」下的注册表：**所有插件**要读/写/创建/执行「自身插件目录以外」的
  文件或目录，都必须先在本表登记；未登记的目标一律被宿主拒绝。

  三段模型（与控制器 dispatch/PluginFsSandbox.go 配套）：
    插件登记 → 管理员授权（本页） → 节点宿主放行

  ① 插件在**初始化时**用宿主函数自动登记（wasm SDK：app.RegisterFsEntry；
     或在插件包内放 fsaccess.json 声明，由宿主代为登记）—— 登记**不自带权限**，
     权限位按本页「默认权限」初始化，仍需管理员逐条开启；
  ② 管理员也能手工登记（source=manual）；
  ③ 登记结果落控制器数据库（两张表）：节点与 GUI 谁先启动都不影响 ——
     先启动的一方把条目写进控制器，后打开的一方从控制器读回来，**开关状态跟着走**；
  ④ 硬拒绝清单（凭据目录、私钥、文件系统根、宿主配置目录）由控制器在**登记阶段**就拒。

  字段口径（用户定）：
  · **一条 = 一个路径 + 一组平台胶囊 + 一个登记来源端**。不同平台路径不同时登记多条
    （hosts 在 linux 是 /etc/hosts、windows 是 C:\...\hosts），不横着排三列路径；
  · **按端登记**（2026-10-12 第二轮）：条目带 Host（GUI / 控制器 / 扫描节点 / AiAgent），
    各端只登记自己在自己机器上要访问的路径 —— 同一路径在不同端是两条独立记录，
    界面上用胶囊显示来源端；
  · 路径分隔符怎么写都行（`\` `\` `/` `//`），控制器统一归一后再匹配；
  · **列表只读展示**（2026-10-12 第二轮）：插件id / 类型 / 路径 都是只读文本，
    不再用输入框 —— 所有字段改动一律走右键「编辑」对话框（含保存）；
  · **不需要的权限置灰**：插件在 fsAccess[].perms 里声明该行为**需要**的权限，
    未声明的权限在界面上置灰且恒为关闭（fail-closed），避免"用不到的能力被顺手打开"。
-->
<template>
  <div class="pfs-root">
    <!-- 头部：长说明（Desc）收进气球提示，避免常驻一大段文字占掉首屏 -->
    <header class="pfs-head">
      <div class="pfs-head-l">
        <div class="pfs-title">
          <span>{{ $t('PluginStore.Fs.Title') }}</span>
          <HintIcon :text="$t('PluginStore.Fs.Desc')" :size="14" />
        </div>
      </div>
      <div class="pfs-head-r">
        <button class="pfs-btn" :disabled="loading" @click="load">
          <span class="pfs-ico pfs-ico-refresh"></span>{{ $t('common.refresh') }}
        </button>
        <button class="pfs-btn pfs-btn-primary" :disabled="loading || !dirty" @click="save">
          <span class="pfs-ico pfs-ico-save"></span>{{ $t('common.save') }}
        </button>
      </div>
    </header>

    <!-- 默认权限（总开关） -->
    <section class="pfs-card">
      <div class="pfs-card-head">
        <span class="pfs-card-title">{{ $t('PluginStore.Fs.Master.Title') }}</span>
        <HintIcon :text="$t('PluginStore.Fs.Master.Hint')" :size="13" />
      </div>
      <div class="pfs-master-grid">
        <label class="bf-switch" :title="$t('PluginStore.Fs.Perm.Read')">
          <input type="checkbox" v-model="master.read" @change="markDirty" />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('PluginStore.Fs.Perm.Read') }}</span>
        </label>
        <label class="bf-switch" :title="$t('PluginStore.Fs.Perm.Write')">
          <input type="checkbox" v-model="master.write" @change="markDirty" />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('PluginStore.Fs.Perm.Write') }}</span>
        </label>
        <label class="bf-switch" :title="$t('PluginStore.Fs.Perm.Create')">
          <input type="checkbox" v-model="master.create" @change="markDirty" />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('PluginStore.Fs.Perm.Create') }}</span>
        </label>
        <label class="bf-switch" :title="$t('PluginStore.Fs.Perm.Exec')">
          <input type="checkbox" v-model="master.exec" @change="markDirty" />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('PluginStore.Fs.Perm.Exec') }}</span>
        </label>
        <span class="pfs-spacer"></span>
        <button class="pfs-btn pfs-btn-sm" :disabled="!entries.length" @click="applyMasterToAll">
          {{ $t('PluginStore.Fs.Action.ApplyMasterAll') }}
        </button>
      </div>
    </section>

    <!-- 统计条 -->
    <div class="pfs-stats">
      <span class="pfs-stat"><b>{{ entries.length }}</b>{{ $t('PluginStore.Fs.Stat.Total') }}</span>
      <span class="pfs-stat"><b>{{ enabledCount }}</b>{{ $t('PluginStore.Fs.Stat.Enabled') }}</span>
      <span class="pfs-stat"><b>{{ pluginCount }}</b>{{ $t('PluginStore.Fs.Stat.FromPlugin') }}</span>
      <!-- 页脚说明气泡挪到「N 条手工登记」后面（用户 2026-10-12 要求）：它解释的正是
           "登记范围/危险路径"的规则，贴着"手工登记"这条统计读起来才有上下文。 -->
      <span class="pfs-stat">
        <b>{{ manualCount }}</b>{{ $t('PluginStore.Fs.Stat.Manual') }}<HintIcon
          :text="$t('PluginStore.Fs.Foot.Tip')"
          :size="13"
        />
      </span>
      <!-- 登记失败提示（2026-10-12 三修）：插件声明了却没进表时，这里必须看得见。
           点击胶囊即复制**完整**失败明细（每条含插件 id / 路径 / 控制器返回的原因），
           现场可直接粘给排查 —— 用户 2026-10-12 明确要求"点击时支持复制到剪贴板"。 -->
      <span v-if="fsRegFailed.length > 0" class="pfs-stat pfs-regfail">
        <TipBubble :content="fsRegFailTip" placement="top">
          <span
            class="pfs-regfail-text pfs-regfail-copy"
            @click="copyRegFailDetail"
          ><b>{{ fsRegFailed.length }}</b>{{ $t('PluginStore.Fs.Stat.RegFailed') }}</span>
        </TipBubble>
      </span>
      <span v-else-if="fsRegSkipped" class="pfs-stat pfs-regfail">
        <TipBubble :content="$t('PluginStore.Fs.Stat.RegSkippedTip')" placement="top">
          <span class="pfs-regfail-text">{{ $t('PluginStore.Fs.Stat.RegSkipped') }}</span>
        </TipBubble>
      </span>
      <span v-if="dirty" class="pfs-dirty">{{ $t('PluginStore.Fs.Stat.Unsaved') }}</span>
    </div>

    <!-- 工具条 -->
    <div class="pfs-toolbar">
      <input
        class="pfs-input pfs-search"
        v-model="keyword"
        :placeholder="$t('PluginStore.Fs.Ph.Search')"
      />
      <select class="pfs-input pfs-select" v-model="filterSource">
        <option value="">{{ $t('PluginStore.Fs.Filter.AllSource') }}</option>
        <option value="plugin">{{ $t('PluginStore.Fs.Source.Plugin') }}</option>
        <option value="manual">{{ $t('PluginStore.Fs.Source.Manual') }}</option>
      </select>
      <select class="pfs-input pfs-select" v-model="filterPlatform">
        <option value="">{{ $t('PluginStore.Fs.Filter.AllPlatform') }}</option>
        <option value="windows">{{ $t('PluginStore.Fs.Plat.Windows') }}</option>
        <option value="linux">{{ $t('PluginStore.Fs.Plat.Linux') }}</option>
        <option value="darwin">{{ $t('PluginStore.Fs.Plat.Mac') }}</option>
      </select>
      <span class="pfs-spacer"></span>
      <button class="pfs-btn" @click="addEntry">
        <span class="pfs-ico pfs-ico-add"></span>{{ $t('PluginStore.Fs.Action.Add') }}
      </button>
    </div>

    <!-- 表格（铺满剩余高度，内部滚动） -->
    <div class="pfs-table-card">
      <div class="pfs-table-wrap" @scroll="closeMenu">
        <table class="pfs-table">
          <thead>
            <tr>
              <th class="pfs-col-enable">
                <!-- 表头开关 = 全部条目四项一起开/关（粒度更细的用行右键菜单） -->
                <label
                  class="bf-switch sm"
                  :title="allRowsOn ? $t('PluginStore.Fs.Enable.AllOff') : $t('PluginStore.Fs.Enable.AllOn')"
                >
                  <input type="checkbox" :checked="allRowsOn" @change="toggleAllRows" />
                  <span class="bf-switch-track"></span>
                </label>
              </th>
              <th class="pfs-col-plugin-id">{{ $t('PluginStore.Fs.Col.PluginId') }}</th>
              <th class="pfs-col-plugin">{{ $t('PluginStore.Fs.Col.Plugin') }}</th>
              <th class="pfs-col-kind">{{ $t('PluginStore.Fs.Col.Kind') }}</th>
              <th class="pfs-col-path">{{ $t('PluginStore.Fs.Col.Path') }}</th>
              <th class="pfs-col-plat">{{ $t('PluginStore.Fs.Col.Platform') }}</th>
              <th class="pfs-col-host">{{ $t('PluginStore.Fs.Col.Host') }}</th>
              <th class="pfs-col-perm">{{ $t('PluginStore.Fs.Perm.Read') }}</th>
              <th class="pfs-col-perm">{{ $t('PluginStore.Fs.Perm.Write') }}</th>
              <th class="pfs-col-perm">{{ $t('PluginStore.Fs.Perm.Create') }}</th>
              <th class="pfs-col-perm">{{ $t('PluginStore.Fs.Perm.Exec') }}</th>
              <th class="pfs-col-op">{{ $t('PluginStore.Fs.Col.Op') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="e in pageRows"
              :key="e.id"
              :class="{ 'pfs-row-off': !anyPerm(e) }"
              @contextmenu.prevent="openMenu($event, e)"
            >
              <td class="pfs-col-enable">
                <!-- 启用开关：开启 = 该条目"需要"的权限全开；关闭 = 全关（不需要的权限恒关） -->
                <label
                  class="bf-switch sm"
                  :title="$t('PluginStore.Fs.Enable.RowHint')"
                >
                  <input type="checkbox" :checked="allPermsOn(e)" @change="toggleAllPerms(e)" />
                  <span class="bf-switch-track"></span>
                </label>
              </td>
              <td class="pfs-col-plugin-id">
                <!-- 只读文本：改字段一律走右键「编辑」（用户 2026-10-12：路径字段不要再有输入框） -->
                <TipBubble :content="e.plugin || e.name || '—'" :max-width="360">
                  <span class="pfs-cell-main pfs-mono">{{ e.plugin || e.name || '—' }}</span>
                </TipBubble>
                <span v-if="e.plugin && e.name" class="pfs-cell-sub">{{ e.name }}</span>
              </td>
              <td class="pfs-col-plugin">
                <span v-if="e.plugin" class="pfs-plugin-name" :title="e.pluginName || e.plugin">
                  {{ e.pluginName || e.plugin }}
                </span>
                <span v-else class="pfs-badge pfs-badge-manual">{{ $t('PluginStore.Fs.Source.Manual') }}</span>
              </td>
              <td class="pfs-col-kind">
                <span class="pfs-cell-text">
                  {{ e.kind === 'file' ? $t('PluginStore.Fs.Kind.File') : $t('PluginStore.Fs.Kind.Dir') }}
                </span>
              </td>
              <td class="pfs-col-path">
                <TipBubble :content="e.path" :max-width="440">
                  <span class="pfs-cell-main pfs-mono">{{ e.path }}</span>
                </TipBubble>
                <!-- 用途说明：列内截断显示，悬浮用气泡看全文（原生 title 慢且单行截断） -->
                <div v-if="e.reason" class="pfs-reason">
                  <TipBubble :content="e.reason" :max-width="360">
                    <span class="pfs-reason-text">{{ e.reason }}</span>
                  </TipBubble>
                </div>
              </td>
              <td class="pfs-col-plat">
                <!-- 平台胶囊 = **只读展示 + 点击筛选**（2026-10-13 用户口径）。
                     此前点它改的是该条目的平台标签 ⇒ 用户点"windows"时期待看的是
                     Windows 那条路径，结果表格纹丝不动（还是 /etc/hosts），看起来像坏了。
                     改字段一律走右键「编辑」对话框（列表本就是只读视图）。 -->
                <div class="pfs-pills">
                  <button
                    v-for="p in platformKeys"
                    :key="p"
                    type="button"
                    class="pfs-pill pfs-pill-filter"
                    :class="[ 'pfs-pill-' + p, { 'is-on': e.platforms.includes(p) } ]"
                    :title="$t('PluginStore.Fs.Plat.FilterHint')"
                    @click="filterByPlatform(p)"
                  >{{ platformLabel(p) }}</button>
                </div>
                <div v-if="!e.platforms.length" class="pfs-pill-note">{{ $t('PluginStore.Fs.Plat.AllAuto') }}</div>
              </td>
              <td class="pfs-col-host">
                <span v-if="e.host" class="pfs-host-pill" :class="'pfs-host-' + e.host">{{ hostLabel(e.host) }}</span>
                <span v-else class="pfs-muted">{{ $t('PluginStore.Fs.Host.Unknown') }}</span>
              </td>
              <td v-for="k in permKeys" :key="k" class="pfs-col-perm">
                <label
                  class="bf-switch sm"
                  :class="{ 'is-needoff': !permNeeded(e, k) }"
                  :title="permNeeded(e, k) ? permLabel(k) : $t('PluginStore.Fs.Perm.NotNeeded')"
                >
                  <input type="checkbox" v-model="e.perm[k]" :disabled="!permNeeded(e, k)" />
                  <span class="bf-switch-track"></span>
                </label>
              </td>
              <td class="pfs-col-op">
                <button class="pfs-link" @click="openEdit(e)">{{ $t('common.edit') }}</button>
                <button class="pfs-link pfs-link-danger" @click="removeEntry(e.id)">{{ $t('common.delete') }}</button>
              </td>
            </tr>
            <tr v-if="!filtered.length">
              <td :colspan="12" class="pfs-empty">
                <div class="pfs-empty-main">{{ $t('PluginStore.Fs.Empty') }}</div>
                <div class="pfs-empty-sub">{{ $t('PluginStore.Fs.EmptyHint') }}</div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 分页 -->
    <footer class="pfs-pager">
      <span class="pfs-pager-info">{{ $t('PluginStore.Fs.Pager.Total', { n: filtered.length }) }}</span>
      <span class="pfs-spacer"></span>
      <select class="pfs-input pfs-select pfs-pager-size" v-model.number="pageSize">
        <option :value="10">10 / {{ $t('PluginStore.Fs.Pager.PerPage') }}</option>
        <option :value="20">20 / {{ $t('PluginStore.Fs.Pager.PerPage') }}</option>
        <option :value="50">50 / {{ $t('PluginStore.Fs.Pager.PerPage') }}</option>
        <option :value="100">100 / {{ $t('PluginStore.Fs.Pager.PerPage') }}</option>
      </select>
      <button class="pfs-btn pfs-btn-sm" :disabled="page <= 1" @click="page = page - 1">
        {{ $t('PluginStore.Fs.Pager.Prev') }}
      </button>
      <span class="pfs-pager-num">{{ page }} / {{ totalPages }}</span>
      <button class="pfs-btn pfs-btn-sm" :disabled="page >= totalPages" @click="page = page + 1">
        {{ $t('PluginStore.Fs.Pager.Next') }}
      </button>
    </footer>

    <!-- ============ 行右键菜单 ============
         一键启用/关闭**所有条目**（二级菜单按权限细分）+ 编辑 / 删除。
         子菜单是 absolute，故父项 `.has-submenu` 必须 position: relative（见 CSS）。 -->
    <div v-if="menu.visible" class="pfs-menu-mask" @mousedown.self="closeMenu" @contextmenu.prevent="closeMenu"></div>
    <div v-if="menu.visible" class="pfs-menu" :style="{ top: menu.y + 'px', left: menu.x + 'px' }" v-ctx-fit @contextmenu.prevent>
      <div class="pfs-menu-item has-submenu">
        <span>{{ $t('PluginStore.Fs.Menu.EnableAll') }}</span>
        <span class="pfs-menu-arrow">▶</span>
        <div class="pfs-submenu">
          <div
            v-for="k in permKeys" :key="'on-' + k"
            class="pfs-menu-item"
            @click="setAllPerm(k, true)"
          >{{ permLabel(k) }}</div>
        </div>
      </div>
      <div class="pfs-menu-item has-submenu">
        <span>{{ $t('PluginStore.Fs.Menu.DisableAll') }}</span>
        <span class="pfs-menu-arrow">▶</span>
        <div class="pfs-submenu">
          <div
            v-for="k in permKeys" :key="'off-' + k"
            class="pfs-menu-item"
            @click="setAllPerm(k, false)"
          >{{ permLabel(k) }}</div>
        </div>
      </div>
      <div class="pfs-menu-sep"></div>
      <div class="pfs-menu-item" @click="openEdit(menu.entry)">{{ $t('common.edit') }}</div>
      <div class="pfs-menu-item pfs-menu-danger" @click="removeEntry(menu.entry.id)">{{ $t('common.delete') }}</div>
    </div>

    <!-- ============ 编辑对话框（含保存） ============
         列表本身只读，所有字段改动都在这里完成并直接落库。 -->
    <div v-if="edit.visible" class="pfs-modal-mask" @mousedown.self="cancelEdit">
      <div class="pfs-modal">
        <div class="pfs-modal-head">
          {{ edit.isNew ? $t('PluginStore.Fs.Edit.TitleNew') : $t('PluginStore.Fs.Edit.Title') }}
        </div>
        <div class="pfs-modal-body">
          <div class="pfs-field">
            <label>{{ $t('PluginStore.Fs.Edit.Name') }}</label>
            <input class="pfs-input" v-model="edit.name" :placeholder="$t('PluginStore.Fs.Ph.Name')" />
          </div>
          <div class="pfs-field">
            <label>{{ $t('PluginStore.Fs.Col.Kind') }}</label>
            <select class="pfs-input pfs-select" v-model="edit.kind">
              <option value="dir">{{ $t('PluginStore.Fs.Kind.Dir') }}</option>
              <option value="file">{{ $t('PluginStore.Fs.Kind.File') }}</option>
            </select>
          </div>
          <div class="pfs-field pfs-field-wide">
            <label>{{ $t('PluginStore.Fs.Col.Path') }}</label>
            <input class="pfs-input pfs-mono" v-model="edit.path" :placeholder="$t('PluginStore.Fs.Ph.Path')" />
          </div>
          <div class="pfs-field pfs-field-wide">
            <label>{{ $t('PluginStore.Fs.Col.Platform') }}</label>
            <div class="pfs-pills">
              <button
                v-for="p in platformKeys" :key="p" type="button"
                class="pfs-pill"
                :class="[ 'pfs-pill-' + p, { 'is-on': edit.platforms.includes(p) } ]"
                @click="toggleEditPlatform(p)"
              >{{ platformLabel(p) }}</button>
            </div>
          </div>
          <div class="pfs-field pfs-field-wide">
            <label>{{ $t('PluginStore.Fs.Col.Host') }}</label>
            <div class="pfs-pills">
              <button
                v-for="h in hostKeys" :key="h" type="button"
                class="pfs-pill pfs-host-opt"
                :class="[ 'pfs-host-' + h, { 'is-on': edit.host === h } ]"
                :disabled="edit.hostLocked"
                @click="edit.host = h"
              >{{ hostLabel(h) }}</button>
            </div>
            <!-- 插件自动登记的条目：来源端由插件跑在哪一端决定，管理员改不动（下一次登记会覆盖回来） -->
            <div v-if="edit.hostLocked" class="pfs-field-note">{{ $t('PluginStore.Fs.Edit.HostLocked') }}</div>
          </div>
          <div class="pfs-field pfs-field-wide">
            <label>{{ $t('PluginStore.Fs.Edit.Reason') }}</label>
            <textarea class="pfs-input pfs-textarea" v-model="edit.reason" rows="2"></textarea>
          </div>
        </div>
        <div class="pfs-modal-foot">
          <button class="pfs-btn" @click="cancelEdit">{{ $t('common.cancel') }}</button>
          <button class="pfs-btn pfs-btn-primary" @click="saveEdit">{{ $t('common.save') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
// 插件声明登记结果（含失败明细）：直接复用 pluginHost 里那份唯一的上报实现，
// 不在这里另建一套（否则"界面显示的失败"和"实际登记的失败"又会分叉）。
import { getFsRegisterReport, FS_REGISTER_REPORT_EVENT } from '@/plugin/pluginHost'
// 长文本一律走气球提示（用户 2026-10-12 要求）：HintIcon = ⓘ 图标 + 气泡，TipBubble = 任意触发元素 + 气泡
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'

const { t } = useI18n()
const emit = defineEmits<{ (e: 'changed'): void }>()

// ===== 平台标签（顺序与控制器 fsSandboxKnownPlatforms 一致） =====
const platformKeys = ['windows', 'linux', 'darwin'] as const
type PlatformKey = typeof platformKeys[number]
function platformLabel(p: string): string {
  if (p === 'windows') return t('PluginStore.Fs.Plat.Windows')
  if (p === 'linux') return t('PluginStore.Fs.Plat.Linux')
  return t('PluginStore.Fs.Plat.Mac')
}

// ===== 权限键 / 登记来源端（顺序与控制器 fsSandboxKnownPermKeys、fsSandboxKnownHosts 一致） =====
const permKeys = ['read', 'write', 'create', 'exec'] as const
type PermKey = typeof permKeys[number]
function permLabel(k: string): string {
  if (k === 'read') return t('PluginStore.Fs.Perm.Read')
  if (k === 'write') return t('PluginStore.Fs.Perm.Write')
  if (k === 'create') return t('PluginStore.Fs.Perm.Create')
  return t('PluginStore.Fs.Perm.Exec')
}

const hostKeys = ['gui', 'controller', 'scan', 'aiagent'] as const
function hostLabel(h: string): string {
  if (h === 'gui') return t('PluginStore.Fs.Host.Gui')
  if (h === 'controller') return t('PluginStore.Fs.Host.Controller')
  if (h === 'scan') return t('PluginStore.Fs.Host.Scan')
  if (h === 'aiagent') return t('PluginStore.Fs.Host.Aiagent')
  return t('PluginStore.Fs.Host.Unknown')
}

// ===== 状态 =====
const loading = ref(false)
const dirty = ref(false)
/** 加载请求的超时兜底：控制器未连接/回包丢失时，loading 不能永久为 true（否则保存按钮永远禁用）。 */
let loadTimer: number | null = null
const LOAD_TIMEOUT_MS = 15000
function clearLoadTimer() {
  if (loadTimer !== null) {
    window.clearTimeout(loadTimer)
    loadTimer = null
  }
}
// 初值取"最近一次上报结果"（本页挂载通常晚于上报完成，只靠事件会永远看不到）
const fsRegReport = ref<any>(getFsRegisterReport())
const master = reactive({ read: false, write: false, create: false, exec: false })
const entries = ref<any[]>([])
const keyword = ref('')
const filterSource = ref('')
const filterPlatform = ref('')
const page = ref(1)
const pageSize = ref(20)

// 右键菜单（行级）
const menu = reactive<{ visible: boolean; x: number; y: number; entry: any }>({
  visible: false, x: 0, y: 0, entry: null,
})

// 编辑对话框（列表只读 ⇒ 所有字段改动都在这里做）
const edit = reactive({
  visible: false,
  isNew: false,
  id: '',
  name: '',
  kind: 'dir',
  path: '',
  platforms: [] as string[],
  host: '',
  reason: '',
  source: 'manual',
  hostLocked: false,
})

// ===== 过滤 / 分页 =====
const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return entries.value.filter((e: any) => {
    if (filterSource.value && e.source !== filterSource.value) return false
    if (filterPlatform.value) {
      const plats = e.platforms || []
      // 平台表为空 = 全平台适用（登记时未标平台），按任何平台筛都该看到它
      if (plats.length > 0 && !plats.includes(filterPlatform.value)) return false
    }
    if (!kw) return true
    const hay = [e.name, e.path, e.plugin, e.pluginName, e.reason, e.host]
      .map((v) => String(v || '').toLowerCase())
    return hay.some((h) => h.includes(kw))
  })
})
const totalPages = computed(() => Math.max(1, Math.ceil(filtered.value.length / Math.max(1, pageSize.value))))
const pageRows = computed(() => {
  // 页码越界（删条目/改筛选后）时收敛，避免出现空白页
  const p = Math.min(page.value, totalPages.value)
  const start = (p - 1) * pageSize.value
  return filtered.value.slice(start, start + pageSize.value)
})
const enabledCount = computed(() => entries.value.filter((e: any) => anyPerm(e)).length)
const pluginCount = computed(() => entries.value.filter((e: any) => e.source === 'plugin').length)
const manualCount = computed(() => entries.value.filter((e: any) => e.source !== 'plugin').length)

// ===== 插件声明登记结果（2026-10-12 三修）=====
// 插件在初始化时按 plugin.json 的 fsAccess 自动登记；登记可能整轮没跑（GUI 早于控制器连接，
// 见 pluginHost 的 waitTcpReady）或被控制器逐条拒掉。此前这两种情况在界面上**完全无声**，
// 现场只能看到"注册列表是空的"。这里把 pluginHost 的上报结果订阅过来直接显示。
const fsRegFailed = computed(() => fsRegReport.value.failed || [])
const fsRegSkipped = computed(() => !!fsRegReport.value.skipped)
const fsRegFailDetail = computed(() =>
  (fsRegReport.value.failed || [])
    .map((f: any) => `${f.pluginId} → ${f.path}\n${f.error}`)
    .join('\n\n')
)
// 气泡正文 = 明细 + 一句"点击复制"（复用既有 common.clickToCopy，刻意不新增键：
// 新增键要连带改 cn/en 两份包与版本化指纹，这里没有任何新语义需要新键）。
const fsRegFailTip = computed(() =>
  fsRegFailDetail.value ? `${fsRegFailDetail.value}\n\n${t('common.clickToCopy')}` : ''
)

/**
 * 复制失败明细到剪贴板（用户 2026-10-12 要求：点「N 条登记失败」即可复制）。
 * Electron 里 navigator.clipboard 在失焦窗口上会 reject，故保留 textarea + execCommand 兜底
 * —— 与 AiAgentPanel / CodeAuditResultPanel 的既有写法一致，不另造一套。
 */
async function copyRegFailDetail() {
  const text = fsRegFailDetail.value
  if (!text) return
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.left = '-9999px'
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
    // 成功反馈只给一段预览（与 TaskList 的复制提示同款）：弹窗里再堆一整屏明细反而盖住界面
    const preview = text.length > 80 ? text.slice(0, 80) + '…' : text
    $alert.success(t('common.copied'), preview, 1800)
  } catch {
    $alert.error(t('common.copyFailed'), '')
  }
}

function onFsRegReport(ev: Event) {
  const detail = (ev as CustomEvent).detail
  if (detail) fsRegReport.value = detail
}

// 筛选条件变化后必须回到第 1 页，否则会停在一个不存在的页码上显示空白
watch([keyword, filterSource, filterPlatform, pageSize], () => { page.value = 1 })

// ===== 权限判定 =====
function anyPerm(e: any): boolean {
  const p = e.perm || {}
  return !!(p.read || p.write || p.create || p.exec)
}
/**
 * 该条目**是否需要**某项权限。
 * needs 由插件在 fsAccess[].perms 里声明（控制器已归一为 read/write/create/exec 子集）；
 * 留空 = 未声明 ⇒ 四项都可点（不替插件做假设）。
 */
function permNeeded(e: any, k: string): boolean {
  const n = e.needs
  if (!Array.isArray(n) || n.length === 0) return true
  return n.includes(k)
}
/** 该条目"需要的权限"是否全开（不需要的权限恒为关，不参与判定） */
function allPermsOn(e: any): boolean {
  const p = e.perm || {}
  const need = permKeys.filter((k: PermKey) => permNeeded(e, k))
  return need.length > 0 && need.every((k: PermKey) => !!p[k])
}
/** 行启用开关：一次开/关该条目"需要"的全部权限 */
function toggleAllPerms(e: any) {
  const on = !allPermsOn(e)
  const next: any = { ...e.perm }
  for (const k of permKeys) if (permNeeded(e, k)) next[k] = on
  e.perm = next
}
const allRowsOn = computed(() => entries.value.length > 0 && entries.value.every((e: any) => allPermsOn(e)))
/** 表头开关：一次开/关**全部条目**"需要"的全部权限 */
function toggleAllRows() {
  const on = !allRowsOn.value
  for (const e of entries.value) {
    const next: any = { ...e.perm }
    for (const k of permKeys) if (permNeeded(e, k)) next[k] = on
    e.perm = next
  }
  dirty.value = true
}
/** 右键「一键启用/关闭所有插件 > 某项权限」：作用范围为**全部条目** */
function setAllPerm(k: string, on: boolean) {
  for (const e of entries.value) {
    if (!permNeeded(e, k)) continue // 声明不需要的权限不动（恒关）
    e.perm = { ...e.perm, [k]: on }
  }
  dirty.value = true
  closeMenu()
}
/**
 * 点平台胶囊 = 按该平台筛选表格（2026-10-13 用户要求）。
 * 「一条 = 一个路径 + 一组平台」⇒ 想看 Windows 的路径就必须筛到 windows 那一条，
 * 而不是在行内改标签（改字段走右键「编辑」）。再点一次同一个平台 = 取消筛选。
 */
function filterByPlatform(p: string) {
  filterPlatform.value = filterPlatform.value === p ? '' : p
}
function toggleEditPlatform(p: string) {
  const i = edit.platforms.indexOf(p)
  if (i >= 0) edit.platforms.splice(i, 1)
  else edit.platforms.push(p)
}

// ===== 数据收发 =====
function send(commandA: string, data: any = {}) {
  window.api?.TcpSend('MainGui', commandA, '', '', JSON.stringify({ CommandA: commandA, Data: data }))
}
function load() {
  loading.value = true
  clearLoadTimer()
  loadTimer = window.setTimeout(() => {
    if (!loading.value) return
    loading.value = false
    loadTimer = null
    $alert.error(t('PluginStore.Fs.Alert.LoadFailed'), t('common.unknownReason'))
  }, LOAD_TIMEOUT_MS)
  send('GetPluginFsSandbox', {})
}
/** 总开关的改动必须直接置脏：不要只依赖下方对 [master, entries] 的深度 watch
 *  —— 列表为空时曾出现"只动总开关、保存按钮仍禁用"（用户报障）。显式 @change 是最可靠的一条路。 */
function markDirty() {
  dirty.value = true
}
function save() {
  const payload = {
    master: { ...master },
    entries: entries.value.map((e: any) => ({
      id: e.id,
      name: e.name,
      kind: e.kind,
      path: String(e.path || '').trim(),
      platforms: Array.isArray(e.platforms) ? e.platforms : [],
      host: e.host || '',
      needs: Array.isArray(e.needs) ? e.needs : [],
      perm: { ...e.perm },
      source: e.source || 'manual',
      plugin: e.plugin || '',
      pluginName: e.pluginName || '',
      reason: e.reason || '',
    })),
  }
  send('SavePluginFsSandbox', payload)
}

// ===== 条目操作 =====
let seq = 0
function removeEntry(id: string) {
  entries.value = entries.value.filter((e: any) => e.id !== id)
  dirty.value = true
  closeMenu()
}
function applyMasterToAll() {
  for (const e of entries.value) {
    const next: any = { ...e.perm }
    for (const k of permKeys) next[k] = permNeeded(e, k) ? (master as any)[k] : false
    e.perm = next
  }
  dirty.value = true
}

// ===== 右键菜单 =====
function openMenu(ev: MouseEvent, e: any) {
  const w = 210
  const h = 190
  menu.visible = true
  menu.x = Math.max(0, Math.min(ev.clientX, window.innerWidth - w))
  menu.y = Math.max(0, Math.min(ev.clientY, window.innerHeight - h))
  menu.entry = e
}
function closeMenu() {
  menu.visible = false
  menu.entry = null
}

// ===== 编辑对话框 =====
function openEdit(e: any) {
  if (!e) return
  edit.visible = true
  edit.isNew = false
  edit.id = e.id
  edit.name = e.name || ''
  edit.kind = e.kind || 'dir'
  edit.path = e.path || ''
  edit.platforms = Array.isArray(e.platforms) ? e.platforms.slice() : []
  edit.host = e.host || ''
  edit.reason = e.reason || ''
  edit.source = e.source || 'manual'
  // 插件自动登记的条目：来源端由插件运行位置决定，管理员改了也会被下次登记覆盖回去 ⇒ 直接锁住
  edit.hostLocked = edit.source === 'plugin'
  closeMenu()
}
function addEntry() {
  seq += 1
  const draft = {
    id: 'manual-' + Date.now().toString(36) + '-' + seq,
    name: '',
    kind: 'dir',
    path: '',
    platforms: [] as string[],
    host: 'gui',
    needs: [] as string[],
    perm: { ...master }, // 新条目按总开关初始化
    source: 'manual',
    plugin: '',
    pluginName: '',
    reason: '',
  }
  entries.value.push(draft)
  edit.visible = true
  edit.isNew = true
  edit.id = draft.id
  edit.name = ''
  edit.kind = 'dir'
  edit.path = ''
  edit.platforms = []
  edit.host = 'gui'
  edit.reason = ''
  edit.source = 'manual'
  edit.hostLocked = false
}
/** 取消：新条目直接撤掉（否则会在表里留一条空路径、保存必报错的残行） */
function cancelEdit() {
  if (edit.isNew) entries.value = entries.value.filter((e: any) => e.id !== edit.id)
  edit.visible = false
  edit.isNew = false
}
/** 保存：写回该行并**立即落库**（用户要求"编辑功能需要包含保存功能"） */
function saveEdit() {
  const target = entries.value.find((e: any) => e.id === edit.id)
  if (!target) { edit.visible = false; edit.isNew = false; return }
  const p = String(edit.path || '').trim()
  if (!p) {
    $alert.error(t('PluginStore.Fs.Alert.SaveFailed'), t('PluginStore.Fs.Edit.PathRequired'))
    return
  }
  target.name = String(edit.name || '').trim()
  target.kind = edit.kind
  target.path = p
  target.platforms = platformKeys.filter((k: PlatformKey) => edit.platforms.includes(k))
  if (!edit.hostLocked) target.host = edit.host
  target.reason = String(edit.reason || '').trim()
  dirty.value = true
  edit.visible = false
  edit.isNew = false
  save()
}

// 任何编辑都标记为脏：总开关、条目字段、权限位全部由深度 watch 兜住，
// 否则"改了开关但保存按钮还是禁用"（逐个 v-model 上加 @change 太容易漏）。
// applying 用于抑制「服务端回包覆盖本地」这一次误判为脏。
let applying = false
watch([master, entries], () => {
  if (applying) return
  dirty.value = true
}, { deep: true })

// ===== TCP 订阅 =====
const subscriptions: Array<{ channel: string; fn: (...a: any[]) => void }> = []
function on(channel: string, fn: (...a: any[]) => void) {
  tcpBus.on(channel, fn)
  subscriptions.push({ channel, fn })
}
function parseMsg<T>(data: any): T | null {
  let raw = ''
  if (data == null) return null
  if (typeof data === 'string') raw = data
  else if (data instanceof Uint8Array) raw = new TextDecoder().decode(data)
  else if (Array.isArray(data)) raw = new TextDecoder().decode(new Uint8Array(data))
  else raw = String(data)
  try { return JSON.parse(raw) } catch { return null }
}

on('GetPluginFsSandboxResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'GetPluginFsSandboxResult') return
  clearLoadTimer()
  loading.value = false
  const d = msg.Data || msg
  if (!d.success) { $alert.error(t('PluginStore.Fs.Alert.LoadFailed'), d.error || t('common.unknownReason')); return }
  applyConfig(d.data)
})
on('SavePluginFsSandboxResult', (_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  const msg = parseMsg<any>(data)
  if (!msg || msg.CommandA !== 'SavePluginFsSandboxResult') return
  clearLoadTimer()
  const d = msg.Data || msg
  if (!d.success) { $alert.error(t('PluginStore.Fs.Alert.SaveFailed'), d.error || t('common.unknownReason')); return }
  applyConfig(d.data)
  dirty.value = false
  emit('changed')
})

// applyConfig 用服务端返回的**归一后**配置覆盖本地（服务端可能丢弃了非法条目）
function applyConfig(cfg: any) {
  if (!cfg) return
  applying = true
  const m = cfg.master || {}
  master.read = !!m.read
  master.write = !!m.write
  master.create = !!m.create
  master.exec = !!m.exec
  entries.value = (Array.isArray(cfg.entries) ? cfg.entries : []).map((e: any) => {
    const needs = Array.isArray(e.needs) ? e.needs.map((x: any) => String(x)) : []
    const perm: any = {
      read: !!(e.perm || {}).read,
      write: !!(e.perm || {}).write,
      create: !!(e.perm || {}).create,
      exec: !!(e.perm || {}).exec,
    }
    // 插件声明"不需要"的权限统一置为关闭（fail-closed）：既不可点，落库也不该是开的。
    // 不这么做会出现"开关灰着但值是开的"——管理员既看不出来、也关不掉。
    if (needs.length > 0) {
      for (const k of permKeys) if (!needs.includes(k)) perm[k] = false
    }
    return {
      id: e.id || '',
      name: e.name || '',
      kind: e.kind || 'dir',
      path: e.path || '',
      platforms: Array.isArray(e.platforms) ? e.platforms.slice() : [],
      host: e.host || '',
      needs,
      perm,
      source: e.source || 'manual',
      plugin: e.plugin || '',
      pluginName: e.pluginName || '',
      reason: e.reason || '',
    }
  })
  page.value = 1
  // watch 是异步（post-flush）触发的，必须等这一轮结束再解除抑制，否则回包覆盖也会被判成脏
  nextTick(() => { applying = false })
}

function onKeydown(ev: KeyboardEvent) {
  if (ev.key !== 'Escape') return
  if (menu.visible) { closeMenu(); return }
  if (edit.visible) cancelEdit()
}

onMounted(() => {
  load()
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('resize', closeMenu)
  // 登记结果可能在页面打开后才出来（等控制器连接）⇒ 事件 + 初值两条路都要
  window.addEventListener(FS_REGISTER_REPORT_EVENT, onFsRegReport)
})
onUnmounted(() => {
  clearLoadTimer()
  for (const s of subscriptions) tcpBus.off(s.channel, s.fn)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('resize', closeMenu)
  window.removeEventListener(FS_REGISTER_REPORT_EVENT, onFsRegReport)
})
defineExpose({ load })
</script>

<!-- 外部样式必须用 src 引入：`<style scoped>` 内的 @import 不参与 scoped 转换。
     BruteSwitch.css 是项目统一的开关样式（34×18 / .sm 28×16），本页所有勾选框都用它。 -->
<style src="@/components/subcomponent/PluginStore/PluginFsSandbox.css" scoped></style>
<style src="@/components/css/BruteForce/BruteSwitch.css" scoped></style>
