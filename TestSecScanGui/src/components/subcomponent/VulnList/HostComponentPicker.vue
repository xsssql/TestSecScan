<!-- HostComponentPicker.vue —— 主机漏洞模板「适用组件」多选器（2026-10-25）
     两级自绘下拉：左栏分类 → 右侧组件宫格，点选即切换选中态（多选），
     触发框内已选项为可删 chips；面板底部支持自定义组件（回车添加，小写归一）。
     数据模型 = VulnConf.Tech（string[]，三端镜像本就是数组，零协议改动）；
     分类只是选择辅助——存储值仍为小写组件 id（mysql/redis/nginx…），与匹配口径一致。
     分类与组件清单自 HOST_COMPONENT_SUGGESTIONS 重组（34 项全覆盖，无遗漏）。 -->
<template>
  <div ref="rootEl" class="hcp">
    <!-- 触发框：已选 chips / 占位 + 计数 + 箭头 -->
    <div class="hcp-trigger" :class="{ open }" @click="toggle">
      <span v-if="!modelValue.length" class="hcp-ph">{{ $t('VulnBasic.Ph.TechHost') }}</span>
      <span v-else class="hcp-chips">
        <span v-for="c in modelValue" :key="c" class="hcp-chip">
          <span class="hcp-chip-txt">{{ c }}</span>
          <i class="hcp-chip-x" @click.stop="remove(c)">×</i>
        </span>
      </span>
      <span v-if="modelValue.length" class="hcp-count">{{ $t('VulnBasic.Comp.Selected', { n: modelValue.length }) }}</span>
      <svg class="hcp-caret" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
    </div>

    <!-- 面板：左分类栏 + 右组件宫格 + 底部自定义/清空 -->
    <div v-if="open" class="hcp-panel">
      <div class="hcp-main">
        <div class="hcp-cats">
          <button v-for="cat in CATS" :key="cat.key" type="button" class="hcp-cat"
                  :class="{ active: activeCat === cat.key }" @click="activeCat = cat.key">
            <span class="hcp-cat-name">{{ $t(cat.labelKey) }}</span>
            <span v-if="catSelectedCount(cat)" class="hcp-cat-n">{{ catSelectedCount(cat) }}</span>
          </button>
        </div>
        <div class="hcp-items">
          <button v-for="c in activeCatItems" :key="c" type="button" class="hcp-item"
                  :class="{ on: has(c) }" @click="toggleComp(c)">
            <svg v-if="has(c)" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3"><polyline points="20 6 9 17 4 12"/></svg>
            <span class="hcp-item-dot" v-else></span>
            {{ c }}
          </button>
        </div>
      </div>
      <div class="hcp-foot">
        <input v-model="customText" class="hcp-custom" :placeholder="$t('VulnBasic.Comp.CustomPh')"
               @keydown.enter.prevent="addCustom" @keydown.esc.stop="close">
        <button type="button" class="hcp-clear" :disabled="!modelValue.length" @click="clearAll">
          {{ $t('VulnBasic.Comp.Clear') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'

const props = defineProps({
  modelValue: { type: Array as () => string[], default: () => [] },
})
const emit = defineEmits(['update:modelValue'])

// 分类 → 组件清单（key 对应语言键 VulnBasic.Comp.*；items 为存储用小写 id）
const CATS: { key: string; labelKey: string; items: string[] }[] = [
  { key: 'db',     labelKey: 'VulnBasic.Comp.CatDb',     items: ['mysql', 'mariadb', 'postgresql', 'oracle', 'mssql', 'mongodb'] },
  { key: 'cache',  labelKey: 'VulnBasic.Comp.CatCache',  items: ['redis', 'memcached', 'rabbitmq', 'kafka'] },
  { key: 'web',    labelKey: 'VulnBasic.Comp.CatWeb',    items: ['nginx', 'apache', 'iis', 'tomcat', 'jboss', 'weblogic'] },
  { key: 'remote', labelKey: 'VulnBasic.Comp.CatRemote', items: ['ssh', 'ftp', 'telnet', 'rdp', 'smb'] },
  { key: 'net',    labelKey: 'VulnBasic.Comp.CatNet',    items: ['smtp', 'pop3', 'imap', 'dns', 'ldap', 'snmp'] },
  { key: 'coord',  labelKey: 'VulnBasic.Comp.CatCoord',  items: ['nacos', 'zookeeper', 'etcd', 'consul'] },
  { key: 'search', labelKey: 'VulnBasic.Comp.CatSearch', items: ['elasticsearch', 'docker', 'kubernetes'] },
]

const open = ref<boolean>(false)
const activeCat = ref<string>(CATS[0].key)
const customText = ref<string>('')
const rootEl = ref<HTMLElement | null>(null)

const activeCatItems = computed<string[]>(() => CATS.find(c => c.key === activeCat.value)?.items ?? [])

function toggle(): void { open.value = !open.value }
function close(): void { open.value = false }

function has(c: string): boolean {
  return props.modelValue.includes(c)
}

function emitNext(next: string[]): void {
  emit('update:modelValue', next)
}

function toggleComp(c: string): void {
  emitNext(has(c) ? props.modelValue.filter((x: string) => x !== c) : [...props.modelValue, c])
}

function remove(c: string): void {
  emitNext(props.modelValue.filter((x: string) => x !== c))
}

function clearAll(): void {
  emitNext([])
}

// 自定义组件：与 techText 同口径（分隔符切分 + 小写归一 + 去重），自由输入不受清单限制
function addCustom(): void {
  const parts = customText.value.split(/[,，;；\s]+/).map((s: string) => s.trim().toLowerCase()).filter(Boolean)
  if (!parts.length) return
  const next = [...props.modelValue]
  for (const p of parts) {
    if (!next.includes(p)) next.push(p)
  }
  emitNext(next)
  customText.value = ''
}

function catSelectedCount(cat: { items: string[] }): number {
  return cat.items.filter((c: string) => has(c)).length
}

// 点击面板外关闭（Esc 由面板内输入框与根元素 keydown 处理）
function onDocPointerDown(e: PointerEvent): void {
  if (open.value && rootEl.value && !rootEl.value.contains(e.target as Node)) close()
}
onMounted(() => document.addEventListener('pointerdown', onDocPointerDown))
onUnmounted(() => document.removeEventListener('pointerdown', onDocPointerDown))
</script>

<style scoped>
.hcp { position: relative; width: 100%; }
/* 触发框：与 vuln-list-field-input 同视觉口径 */
.hcp-trigger {
  display: flex; align-items: center; flex-wrap: wrap; gap: 4px; min-height: 34px;
  padding: 4px 28px 4px 9px; border-radius: 7px; border: 1px solid rgba(127,137,158,.35);
  background: rgba(255,255,255,.5); cursor: pointer; position: relative; box-sizing: border-box;
  transition: border-color .15s, box-shadow .15s;
}
.hcp-trigger:hover, .hcp-trigger.open { border-color: rgba(59,130,246,.65); box-shadow: 0 0 0 3px rgba(59,130,246,.15); }
.hcp-trigger.open .hcp-caret { transform: rotate(180deg); }
.hcp-caret { position: absolute; right: 9px; top: 50%; margin-top: -6px; opacity: .55; transition: transform .15s; pointer-events: none; }
.hcp-ph { font-size: 12px; opacity: .5; }
.hcp-chips { display: flex; flex-wrap: wrap; gap: 4px; }
.hcp-chip {
  display: inline-flex; align-items: center; gap: 3px; padding: 1px 4px 1px 8px; border-radius: 999px;
  font-size: 11px; font-family: monospace; background: rgba(59,130,246,.12);
  border: 1px solid rgba(59,130,246,.35); color: #2563eb; line-height: 1.6;
}
.hcp-chip-x {
  font-style: normal; width: 14px; height: 14px; line-height: 13px; text-align: center; border-radius: 50%;
  cursor: pointer; opacity: .55; font-size: 12px;
}
.hcp-chip-x:hover { opacity: 1; background: rgba(37,99,235,.18); }
.hcp-count { margin-left: auto; font-size: 10px; opacity: .6; white-space: nowrap; }

/* 面板：左分类 + 右宫格 */
.hcp-panel {
  position: absolute; left: 0; right: 0; top: calc(100% + 4px); z-index: 10000;
  background: rgba(252,253,255,.97); backdrop-filter: blur(14px) saturate(1.3);
  -webkit-backdrop-filter: blur(14px) saturate(1.3);
  border: 1px solid rgba(127,137,158,.35); border-radius: 10px;
  box-shadow: 0 10px 32px rgba(15,23,42,.18);
  overflow: hidden;
}
.hcp-main { display: flex; min-height: 240px; max-height: 300px; }
.hcp-cats {
  width: 132px; flex-shrink: 0; padding: 6px; overflow-y: auto; box-sizing: border-box;
  border-right: 1px solid rgba(127,137,158,.22); display: flex; flex-direction: column; gap: 2px;
  background: rgba(127,137,158,.08);
}
.hcp-cat {
  display: flex; align-items: center; justify-content: space-between; gap: 4px;
  border: none; background: transparent; color: inherit; cursor: pointer;
  padding: 6px 8px; border-radius: 7px; font-size: 12px; text-align: left; transition: background .12s;
}
.hcp-cat:hover { background: rgba(59,130,246,.10); }
.hcp-cat.active { background: linear-gradient(135deg, rgba(59,130,246,.85), rgba(14,165,233,.85)); color: #fff; }
.hcp-cat-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.hcp-cat-n {
  min-width: 16px; height: 16px; padding: 0 4px; border-radius: 999px; font-size: 10px; line-height: 16px;
  text-align: center; background: rgba(59,130,246,.18); color: #2563eb; font-weight: 700;
}
.hcp-cat.active .hcp-cat-n { background: rgba(255,255,255,.28); color: #fff; }

.hcp-items {
  flex: 1; padding: 8px; display: grid; grid-template-columns: repeat(auto-fill, minmax(108px, 1fr));
  gap: 5px; align-content: start; overflow-y: auto; box-sizing: border-box;
}
.hcp-item {
  display: inline-flex; align-items: center; gap: 5px; padding: 5px 9px; border-radius: 7px;
  border: 1px solid rgba(127,137,158,.28); background: rgba(255,255,255,.6); color: inherit;
  font-size: 11px; font-family: monospace; cursor: pointer; transition: all .12s; text-align: left;
}
.hcp-item:hover { border-color: rgba(59,130,246,.55); background: rgba(59,130,246,.08); }
.hcp-item.on {
  background: linear-gradient(135deg, rgba(59,130,246,.14), rgba(14,165,233,.14));
  border-color: rgba(59,130,246,.6); color: #2563eb; font-weight: 700;
}
.hcp-item-dot { width: 6px; height: 6px; border-radius: 50%; background: rgba(127,137,158,.45); flex-shrink: 0; }

/* 底部：自定义输入 + 清空 */
.hcp-foot {
  display: flex; gap: 6px; padding: 7px 8px; box-sizing: border-box;
  border-top: 1px solid rgba(127,137,158,.22); background: rgba(127,137,158,.06);
}
.hcp-custom {
  flex: 1; padding: 5px 9px; border-radius: 7px; border: 1px solid rgba(127,137,158,.35);
  background: rgba(255,255,255,.7); color: inherit; font-size: 11px; font-family: monospace; outline: none; box-sizing: border-box;
}
.hcp-custom:focus { border-color: rgba(59,130,246,.65); }
.hcp-clear {
  border: 1px solid rgba(127,137,158,.4); background: rgba(127,137,158,.14); color: inherit;
  padding: 5px 12px; border-radius: 7px; font-size: 11px; cursor: pointer; flex-shrink: 0;
}
.hcp-clear:disabled { opacity: .45; cursor: not-allowed; }
.hcp-clear:not(:disabled):hover { background: rgba(239,68,68,.12); border-color: rgba(239,68,68,.45); color: #dc2626; }
</style>
