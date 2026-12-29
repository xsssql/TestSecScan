<!--
  文件名: BruteForce/BruteSplitPreview.vue
  功能: 爆破列表 ② Payload 设置 ——「按分隔符拆分」模式的分列预览（2026-12-27）

  一列 = 一个变量：字典每行按分隔符拆成 N 段，第 i 列就是第 i 个 §变量§ 拿到的值。
  cols 按列组织（cols[i] = 第 i 个变量的前几条），行数取各列最大值。
-->
<template>
  <table class="bfsp-table">
    <thead>
      <tr>
        <th class="bfsp-rowno">#</th>
        <th v-for="(name, i) in names" :key="name" :title="$t('Brute.Payload.SplitColTip', { n: i + 1 })">§{{ name }}§</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="r in rows" :key="r">
        <td class="bfsp-rowno">{{ r + 1 }}</td>
        <td v-for="(name, i) in names" :key="name">
          <span v-if="cell(i, r) === ''" class="bfsp-empty">∅</span>
          <span v-else>{{ cell(i, r) }}</span>
        </td>
      </tr>
      <tr v-if="rows === 0">
        <td class="bfsp-empty" :colspan="names.length + 1">{{ $t('Brute.Preview.Empty') }}</td>
      </tr>
    </tbody>
  </table>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  /** 变量名（列顺序 = 报文里变量的顺序） */
  names: string[]
  /** 按列组织的预览值：cols[i] = 第 i 个变量的值 */
  cols: string[][]
  /** 各列是否再做一层展示处理（如按变量的 JSON 转义）；缺省原样显示 */
  escape?: ((value: string, col: number) => string)[]
}>()

const rows = computed(() => Math.max(0, ...props.names.map((_, i) => props.cols[i]?.length || 0)))

function cell(col: number, row: number): string {
  const v = props.cols[col]?.[row]
  if (v === undefined) return ''
  const fn = props.escape?.[col]
  return fn ? fn(v, col) : v
}
</script>

<style scoped>
.bfsp-table { border-collapse: collapse; width: 100%; font-size: 12px; }
.bfsp-table th,
.bfsp-table td { border: 1px solid var(--tss-border, #e5e6eb); padding: 2px 8px; text-align: left; white-space: pre-wrap; word-break: break-all; }
.bfsp-table th { position: sticky; top: 0; background: var(--tss-bg-elev, #fafafa); color: var(--tss-primary); font-weight: 600; }
.bfsp-rowno { color: var(--tss-fg-dim); text-align: right !important; width: 1%; white-space: nowrap; }
.bfsp-empty { color: var(--tss-fg-dim); }
</style>
