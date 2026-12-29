<script setup>
import { watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { store } from '../store'
import { call, openLogStream, dbg } from '../api'
import { t } from '../i18n'
import * as terminal from '../terminal'
import { ansiToHtml } from '../ansi'
import Icon from './Icon.vue'

// ★借用 store 里的同一批 ref：模板 ref="logEl"/"termWrap" 会填充当前组件
// setup 作用域的同名 ref 对象 ⇒ store.logEl/termWrap 同步被填充。
// （曾因跨组件模板 ref 未填充：store.logEl 恒为 null ⇒ switchTab 抛
//   TypeError ⇒ onMounted 中断 ⇒ 事件/轮询全没注册 ⇒ 全界面静态）
const logEl = store.logEl
const termWrap = store.termWrap
const termEl = store.termEl

// 运行日志实时流（WebSocket）：appendLogLine 追加到当前 Tab
let logWS = null
// 行内 ANSI 颜色/加粗状态的延续（程序常不在行尾复位；切 Tab/清屏时重置）
let ansiCarry = null
function logLineEl(ts, text) {
  const r = ansiToHtml(text, ansiCarry)
  ansiCarry = r.state
  const span = document.createElement('span')
  const tsEl = document.createElement('span'); tsEl.className = 'ts'; tsEl.textContent = ts
  const body = document.createElement('span'); body.innerHTML = r.html
  span.append(tsEl, body, document.createTextNode('\n'))
  return span
}
function appendLogLine(id, ts, text) {
  if (id !== store.activeId.value || !logEl.value) return
  const el = logEl.value
  el.append(logLineEl(ts, text))
  while (el.childNodes.length > 5000) el.removeChild(el.firstChild)
  if (store.autoscroll.value) el.scrollTop = el.scrollHeight
}
function closeLogWS() { if (logWS) { logWS.close(); logWS = null } }
function connectLogWS(id) {
  closeLogWS()
  logWS = openLogStream(id, (ts, text) => appendLogLine(id, ts, text))
}

// Tab / 模式变化 → 装载对应内容
async function refresh() {
  const id = store.activeId.value
  if (!id || !logEl.value) return
  if (store.mode.value === 'log') {
    logEl.value.textContent = ''
    ansiCarry = null
    // ★历史日志只由 WebSocket 连接时的服务端回放给出。曾在这里另拉一次 REST 积压再连 WS
    //   ⇒ 每行都显示两遍。
    connectLogWS(id)
  } else {
    closeLogWS()
    await nextTick()
    // 后端 WS 拒绝（如工作目录不存在）时在终端里给出可见提示，而不是一片空白
    try {
      terminal.mountTerm(id, termWrap.value)
      terminal.fitTerm(id)
    } catch (e) {
      dbg('mountTerm failed: ' + e)
      if (store.toast) store.toast(t('termFail') + ': ' + e, true)
    }
  }
}
watch(() => store.activeId.value, () => nextTick(refresh))
watch(() => store.mode.value, () => nextTick(refresh))

function clearLog() {
  if (logEl.value) logEl.value.textContent = ''
  ansiCarry = null
}

// 容器尺寸变化 → 重新 fit + 同步 ConPTY 尺寸
let ro = null
onMounted(() => {
  terminal.onTermToast(() => store.toast(t('pasteDenied'), true))
  ro = new ResizeObserver(() => {
    if (store.mode.value === 'term' && store.activeId.value) terminal.fitTerm(store.activeId.value)
  })
  if (termWrap.value) ro.observe(termWrap.value)
})
onBeforeUnmount(() => { if (ro) ro.disconnect(); closeLogWS() })
</script>

<template>
  <div class="panel">
    <div class="ptabs">
      <button v-for="c in store.comps.value" :key="c.id"
              :class="{ active: c.id === store.activeId.value }"
              @click="store.switchTab(c.id)">
        <span class="dot" :style="{ background: store.statusColor(store.state(c.id).status) }"></span>
        {{ c.name || c.id }}
      </button>
    </div>
    <div class="pbar">
      <div class="modes">
        <button class="modebtn" :class="{ active: store.mode.value === 'term' }"
                @click="store.setMode('term')"><Icon name="terminal" :size="13" /> {{ store.t('modeTerm') }}</button>
        <button class="modebtn" :class="{ active: store.mode.value === 'log' }"
                @click="store.setMode('log')"><Icon name="output" :size="13" /> {{ store.t('modeLog') }}</button>
      </div>
      <label class="chk" v-show="store.mode.value === 'log'">
        <input type="checkbox" v-model="store.autoscroll.value"> {{ store.t('autoscroll') }}
      </label>
      <button v-show="store.mode.value === 'log'" class="pbarbtn"
              @click="clearLog"><Icon name="clear" :size="13" /> {{ store.t('clear') }}</button>
      <span class="pbarhint">
        {{ store.mode.value === 'term' ? store.t('termHint') : store.t('loghint') }}
      </span>
    </div>
    <pre ref="logEl" class="plog" v-show="store.mode.value === 'log'"></pre>
    <div class="ptermwrap" v-show="store.mode.value === 'term'" ref="termWrap">
      <div ref="termEl"></div>
    </div>
  </div>
</template>

<style scoped>
/* 面板配色全部走 --tss-term-* 变量：亮色下浅底深字、暗色下深底浅字，与页面主题一致。
   xterm 的主题在 terminal.js 里按同一组变量重算。 */
/* flex:0 0 auto：面板高度只由分隔条决定，不被上方卡片区挤压（否则往上拖到头也只有 400 多像素） */
.panel { height: 100%; flex: 0 0 auto; display: flex; flex-direction: column; min-height: 0;
         background: var(--tss-term-bg); overflow: hidden;
         border: 1px solid var(--tss-term-border); border-radius: var(--radius-md); }
.ptabs { display: flex; gap: 2px; padding: 8px 10px 0; border-bottom: 1px solid var(--tss-term-border);
         overflow-x: auto; flex: 0 0 auto; background: var(--tss-term-tab); }
.ptabs button { border: 1px solid transparent; border-bottom: none; background: transparent;
                color: var(--tss-term-dim); border-radius: var(--radius-sm) var(--radius-sm) 0 0; padding: 6px 14px;
                display: inline-flex; align-items: center; box-shadow: none; }
.ptabs button.active .dot { box-shadow: 0 0 0 3px rgba(var(--tss-accent-rgb), .22); }
.ptabs button:hover { color: var(--tss-term-fg); box-shadow: none; border-color: transparent; }
.ptabs button.active { background: var(--tss-term-bg); color: var(--tss-term-accent); font-weight: 600; }
.dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%;
       margin-right: 6px; background: var(--tss-neutral); }
.pbar { display: flex; align-items: center; gap: 12px; padding: 6px 12px;
        border-bottom: 1px solid var(--tss-term-border); font-size: var(--fs-sm); color: var(--tss-term-dim); flex: 0 0 auto; }
.modes { display: flex; gap: 4px; }
.modebtn { background: transparent; border: 1px solid var(--tss-term-border); color: var(--tss-term-dim);
           font-size: var(--fs-sm); }
.modebtn.active { background: var(--tss-term-chip); color: var(--tss-term-accent); border-color: var(--tss-term-border); }
.modebtn:hover { color: var(--tss-term-accent); border-color: var(--tss-term-accent); }
.chk { display: flex; align-items: center; gap: 4px; font-size: var(--fs-sm); color: var(--tss-term-dim);
       cursor: pointer; }
.pbarbtn { background: transparent; border-color: var(--tss-term-border); color: var(--tss-term-dim); }
.pbarbtn:hover { color: var(--tss-term-accent); border-color: var(--tss-term-accent); }
.pbarhint { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plog { margin: 0; flex: 1 1 auto; min-height: 0; overflow-y: auto; padding: 10px 12px;
        color: var(--tss-term-fg); font: 12px/1.45 var(--font-mono);
        white-space: pre-wrap; word-break: break-all; }
/* 时间戳 span 由 JS 动态创建（无 scoped 属性）⇒ 必须 :deep，否则与正文贴在一起 */
.plog :deep(.ts) { color: var(--tss-term-accent); margin-right: 8px; }
.ptermwrap { flex: 1 1 auto; min-height: 0; position: relative; padding: 2px 6px 6px; }
/* ★xterm 自身不带高度：宿主 div（terminal.js 动态创建，无 scoped 属性，必须 :deep）要撑满容器。
   否则宿主高度 = 内容高度，FitAddon 按"当前行数×行高"反推行数 ⇒ 永远停在默认 24 行，终端不跟容器伸缩 */
.ptermwrap :deep(.tss-term-host) { height: 100%; width: 100%; overflow: hidden; }
</style>
