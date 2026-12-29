<script setup>
import { store } from '../store'
import Icon from './Icon.vue'

defineProps({ comp: { type: Object, required: true } })

function statusIcon(s) {
  return { running: 'play', crashed: 'close', failed: 'close' }[s] || 'stop'
}
</script>

<template>
  <div class="card" :class="[store.state(comp.id).status, comp.enabled ? '' : 'off']">
    <div class="row1">
      <span class="name">{{ comp.name || comp.id }}</span>
      <span class="badge" :class="store.state(comp.id).status">
        <Icon :name="statusIcon(store.state(comp.id).status)" :size="11" /> {{ store.statusText(store.state(comp.id).status) }}
      </span>
    </div>
    <div class="info">{{ store.infoLine(comp.id) }}</div>
    <div class="btns">
      <button :class="store.state(comp.id).status === 'running' ? 'stopbtn' : 'primary'"
              @click="store.state(comp.id).status === 'running'
                ? store.doAct('StopComponent', comp.id)
                : store.doRun('StartComponent', comp.id)">
        <Icon :name="store.state(comp.id).status === 'running' ? 'stop' : 'play'" :size="13" />
        {{ store.state(comp.id).status === 'running' ? store.t('stop') : store.t('start') }}
      </button>
      <button :title="store.t('restartTip')" @click="store.doRun('RestartComponent', comp.id)"><Icon name="restart" :size="13" /></button>
      <button class="termbtn" :title="store.t('termTip')" @click="store.focusTerminal(comp.id)"><Icon name="terminal" :size="13" /> {{ store.t('terminal') }}</button>
      <button :title="store.t('editTip')" @click="store.editCfg(comp)"><Icon name="edit" :size="13" /></button>
      <button class="danger" :title="store.t('delTip')" @click="store.delCfg(comp)"><Icon name="close" :size="13" /></button>
      <label class="chk" :title="store.t('fEnabled')">
        <input type="checkbox" :checked="comp.enabled"
               @change="comp.enabled = $event.target.checked; store.saveAll()">
        <span class="chktext">{{ store.t('enabledTag') }}</span>
      </label>
    </div>
  </div>
</template>

<style scoped>
.card { background: var(--tss-card); border: 1px solid var(--tss-border); border-radius: var(--radius-md);
        padding: 10px 12px; transition: box-shadow .15s, transform .15s, border-color .15s;
        border-left: 3px solid var(--tss-neutral); }
.card.running { border-left-color: var(--tss-success); }
.card.crashed, .card.failed { border-left-color: var(--tss-danger); }
.card.exited { border-left-color: var(--tss-warning); }
.card:hover { box-shadow: var(--shadow-hover); transform: translateY(-1px); }
.card.off { opacity: .55; }
.row1 { display: flex; align-items: center; gap: 8px; }
.name { font-weight: 600; font-size: 14px; flex: 1; overflow: hidden;
        text-overflow: ellipsis; white-space: nowrap; }
.badge { display: inline-flex; align-items: center; gap: 5px; font-size: var(--fs-sm); padding: 2px 10px;
           border-radius: 999px; color: #fff; white-space: nowrap; }
.badge.stopped { background: var(--tss-neutral); }
.badge.running { background: var(--tss-success); }
.badge.exited  { background: var(--tss-warning); }
.badge.crashed, .badge.failed { background: var(--tss-danger); }
.info { color: var(--tss-fg-dim); font-size: var(--fs-sm); margin: 5px 0 9px; min-height: 16px;
        word-break: break-all; }
.btns { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; }
.chk { display: flex; align-items: center; gap: 4px; font-size: var(--fs-sm); color: var(--tss-fg-dim);
       cursor: pointer; }

/* 紧凑视图（父级 .compact）：只留名称 + 状态点 + 图标按钮，去掉信息行与按钮文字 */
.compact .card { padding: 7px 9px; border-radius: var(--radius-sm); }
.compact .info { display: none; }
.compact .badge { padding: 2px 7px; }
.compact .btns { margin-top: 6px; gap: 4px; flex-wrap: nowrap; }
.compact .btns button { padding: 4px 7px; }
.compact .termbtn { font-size: 0; gap: 0; }   /* 紧凑时「终端」只留图标 */
.compact .chk { margin-left: auto; }
.compact .chktext { display: none; }
.compact .card:hover { transform: none; }
</style>
