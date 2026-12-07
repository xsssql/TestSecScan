<template>
  <div class="wfn">
    <div
        class="wfn-row"
        :class="{ active: !node.isDir && active === node.path }"
        :style="{ paddingLeft: depth * 14 + 'px' }"
        :data-path="node.path"
        @click="onRowClick"
    >
      <span class="wfn-toggle" @click.stop="toggle">
        <svg v-if="node.isDir" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" :style="{ color: open ? '#ca8a04' : '#eab308' }">
          <path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>
        </svg>
        <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="color:#94a3b8">
          <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/>
        </svg>
      </span>
      <span class="wfn-name" :title="node.path">{{ node.name }}</span>
    </div>
    <div v-if="node.isDir && node.open">
      <PluginFileNode v-for="c in node.children" :key="c.path" :node="c" :depth="depth + 1" :active="active" :lazy="lazy" @select="emit('select', $event)" @expand="emit('expand', $event)"/>
    </div>
  </div>
</template>

<script setup lang="ts">
// 插件源码文件树节点：与 WASM 模板 WasmFileNode 逻辑对齐，
// - 懒加载模式（lazy=true）：目录点击时若尚无 children 则 emit expand，由父组件按需拉取第一层条目；
// - 普通模式：目录直接展开/收起（open 状态由节点自身维护），文件点击通知父组件加载内容。
import { computed } from 'vue'

const props = defineProps<{ node: any; depth?: number; active: string; lazy?: boolean }>()
const emit = defineEmits<{ (e: 'select', node: any): void; (e: 'expand', node: any): void; (e: 'ctx', node: any): void }>()

// 缩进层级：根节点未传 depth 时按 0 计算，子节点递归逐层 +1
const depth = computed(() => props.depth ?? 0)
const open = computed(() => !!props.node.open)

// 点击目录行/箭头：懒加载模式下先请求子节点，普通模式直接切换展开状态
function toggle() {
  if (!props.node.isDir) return
  if (props.lazy && (!props.node.children || !props.node.children.length)) {
    emit('expand', props.node)
    return
  }
  props.node.open = !props.node.open
}

// 行点击：目录切换展开，文件通知父组件查看内容
function onRowClick() {
  if (props.node.isDir) {
    toggle()
    return
  }
  emit('select', props.node)
}
</script>

<style scoped>
.wfn-row { display: flex; align-items: center; gap: 5px; padding: 4px 6px; border-radius: 5px; cursor: pointer; font-size: 12px; color: #334155; }
.wfn-row:hover { background: #eff6ff; }
.wfn-row.active { background: #dbeafe; color: #1d4ed8; }
.wfn-toggle { display: flex; align-items: center; flex-shrink: 0; }
.wfn-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
