<script setup>
// 目录浏览器：在弹窗内以小面板列出子目录。
//   mode="dir"（默认）：只列目录，用于"项目目录/工作目录"——只能选目录（终端也从这里打开）；
//   mode="file"：目录 + 指定扩展名（ext）的文件，点文件即选中，用于"运行种类=文件"。
import { ref, watch } from 'vue'
import Icon from './Icon.vue'
import { call } from '../api'
import { t } from '../i18n'

const props = defineProps({
  path: { type: String, default: '' },      // 当前路径（编辑中的值）
  title: { type: String, default: '' },
  mode: { type: String, default: 'dir' },   // 'dir' | 'file'
  ext: { type: String, default: '' },       // file 模式：只列该扩展名，如 '.go'
})
const emit = defineEmits(['pick', 'close'])

const cur = ref(props.path || '')   // 正在浏览的目录
const input = ref(props.path || '')
const dirs = ref([])                // [{name}]；根级为盘符
const parent = ref('')
const err = ref('')
const loading = ref(false)
let seq = 0

async function load(p) {
  const my = ++seq
  loading.value = true
  err.value = ''
  try {
    const r = props.mode === 'file' ? await call('ListEntries', p, props.ext) : await call('ListDirs', p)
    if (my !== seq) return
    cur.value = r.path || ''
    parent.value = r.parent || ''
    dirs.value = r.dirs || []
    input.value = cur.value
  } catch (e) {
    if (my !== seq) return
    dirs.value = []
    err.value = String(e.message || e)
  } finally {
    if (my === seq) loading.value = false
  }
}

// immediate 必须无条件加载：曾写成"与 cur 不同才加载"，而 cur 初值就取自 props.path ⇒ 首次打开永远空白
watch(() => props.path, (v) => load(v || ''), { immediate: true })

function go(p) { load(p) }
function ok() { emit('pick', input.value.trim()) }

defineExpose({ reload: () => load(input.value) })
</script>

<template>
  <div class="dpick" @click.stop>
    <div class="dpick-head">
      <Icon :name="mode === 'file' ? 'file' : 'folder-open'" :size="15" />
      <b>{{ title || t(mode === 'file' ? 'pickFileTitle' : 'pickTitle') }}</b>
      <span class="spacer"></span>
      <!-- 盘符根目录（Q:\）再往上是盘符列表：parent 为空时回到根级 -->
      <button class="mini" :disabled="!cur" :title="t('pickUp')" @click="go(parent || '')">
        <Icon name="up" :size="14" />
      </button>
      <button class="mini" :title="t('cancel')" @click="emit('close')">
        <Icon name="close" :size="14" />
      </button>
    </div>
    <div class="dpick-path">
      <input type="text" v-model="input" @keyup.enter="go(input.trim())">
    </div>
    <div class="dpick-list">
      <div v-if="loading" class="dpick-empty">{{ t('pickLoading') }}</div>
      <div v-else-if="err" class="dpick-empty err">{{ err }}</div>
      <div v-else-if="!dirs.length" class="dpick-empty">{{ t(mode === 'file' ? 'pickFileEmpty' : 'pickEmpty') }}</div>
      <div v-for="d in dirs" :key="d.path" class="dpick-item" :class="{ file: d.file }" @click="d.file ? emit('pick', d.path) : go(d.path)" :title="d.path">
        <Icon :name="d.drive ? 'harddrive' : (d.file ? 'file' : 'folder')" :size="15" />
        <span>{{ d.name }}</span>
        <Icon name="down" :size="12" class="rot" />
      </div>
    </div>
    <div class="dpick-foot" v-if="mode !== 'file'">
      <button class="primary" :disabled="!input.trim()" @click="ok">
        <Icon name="check" :size="14" /> {{ t('pickHere') }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.dpick { position: absolute; z-index: 20; left: 0; right: 0; top: calc(100% + 4px);
         background: var(--card); border: 1px solid var(--border); border-radius: 10px;
         box-shadow: var(--shadow-hover); overflow: hidden; }
.dpick-head { display: flex; align-items: center; gap: 8px; padding: 8px 10px;
              border-bottom: 1px solid var(--border); font-size: 12px; }
.dpick-head b { font-weight: 600; }
.spacer { flex: 1; }
button.mini { padding: 3px 6px; border-radius: 6px; }
.dpick-path { padding: 8px 10px 4px; }
.dpick-path input { width: 100%; border: 1px solid var(--border); border-radius: 7px;
                    padding: 6px 8px; font-size: 12px; font-family: Consolas, "Cascadia Mono", monospace; }
.dpick-list { max-height: 220px; overflow-y: auto; padding: 6px 6px 4px; }
.dpick-item { display: flex; align-items: center; gap: 8px; padding: 5px 8px; border-radius: 6px;
              font-size: 13px; cursor: pointer; color: var(--text); }
.dpick-item:hover { background: var(--tss-hover); color: var(--tss-primary); }
.dpick-item span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.rot { transform: rotate(-90deg); color: var(--muted); }
.dpick-item.file .rot { visibility: hidden; }
.dpick-item.file span { font-family: Consolas, "Cascadia Mono", monospace; }
.dpick-empty { padding: 14px; font-size: 12px; color: var(--muted); text-align: center; }
.dpick-empty.err { color: var(--red); }
.dpick-foot { display: flex; justify-content: flex-end; padding: 6px 10px 10px;
              border-top: 1px solid var(--border); }
</style>
