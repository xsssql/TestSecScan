<script setup>
// 运行页：分组折叠的配置卡片区 + 可拖动分隔条 + 底部面板（终端 / 运行输出）。
// 本页在应用壳里用 v-show 保留，切去「设置」再回来时终端与日志流都在。
import { store } from '../store'
import ConfigCard from '../components/ConfigCard.vue'
import LogPanel from '../components/LogPanel.vue'
import Icon from '../components/Icon.vue'

const t = store.t
</script>

<template>
  <main class="runpage" :class="store.density.value">
    <div id="cards">
      <div v-if="store.groups.value.length === 0" class="no-cards">{{ t('noCfg') }}</div>
      <div v-for="g in store.groups.value" :key="g.name" class="group"
           :class="{ closed: store.closedGroups.value.includes(g.name) }">
        <div class="ghead" @click="store.toggleGroup(g.name)">
          <span class="caret"><Icon name="down" :size="14" /></span>
          <span class="gname">{{ g.name }}</span>
          <span class="gcount">{{ g.items.length }} {{ t('items') }}</span>
          <span class="grun" v-if="g.running > 0">● {{ g.running }} {{ t('runningN') }}</span>
        </div>
        <div class="gbody">
          <ConfigCard v-for="c in g.items" :key="c.id" :comp="c" />
        </div>
      </div>
    </div>

    <div class="splitter" :class="{ dragging: store.dragging.value }"
         @mousedown.prevent="store.startDrag($event)"></div>

    <LogPanel :style="{ height: store.logH.value + 'px' }" />
  </main>
</template>

<style scoped>
.runpage { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column;
           padding: 12px 16px 12px; overflow: hidden; }
#cards { overflow-y: auto; flex: 1 1 auto; min-height: 80px; padding-right: 2px; }
.no-cards { color: var(--tss-fg-dim); font-size: var(--fs-md); padding: 28px 20px; text-align: center; }

.group { margin-bottom: 10px; background: var(--tss-card); border: 1px solid var(--tss-border);
         border-radius: var(--radius-lg); overflow: hidden; box-shadow: var(--shadow); }
.ghead { display: flex; align-items: center; gap: 10px; padding: 7px 14px; cursor: pointer; user-select: none;
         background: var(--tss-hover); border-bottom: 1px solid var(--tss-border);
         border-left: 3px solid var(--tss-primary); transition: background .12s; }
.ghead:hover { background: var(--tss-term-chip); }
.caret { display: inline-flex; transition: transform .15s; color: var(--tss-fg-dim); }
.group.closed .caret { transform: rotate(-90deg); }
.gname { font-weight: 700; font-size: var(--fs-md); }
.gcount { color: var(--tss-fg-dim); font-size: var(--fs-sm); background: var(--tss-term-chip);
          border-radius: 999px; padding: 1px 10px; }
.grun { color: var(--tss-success); font-size: var(--fs-sm); font-weight: 600; }
.gbody { display: grid; grid-template-columns: repeat(auto-fill, minmax(310px, 1fr));
         gap: 10px; padding: 12px; }
.group.closed .gbody { display: none; }

/* 紧凑视图：卡片更小更密，一屏能看更多配置 */
.compact .gbody { grid-template-columns: repeat(auto-fill, minmax(236px, 1fr)); gap: 6px; padding: 8px; }
.compact .group { margin-bottom: 8px; border-radius: var(--radius-md); }

.splitter { flex: 0 0 auto; height: 7px; margin: 5px -16px 8px; cursor: row-resize; position: relative; }
.splitter::after { content: ""; position: absolute; left: 50%; top: 2px; height: 3px;
                   width: 64px; transform: translateX(-50%); border-radius: 3px;
                   background: var(--tss-border); transition: background .15s; }
.splitter:hover::after, .splitter.dragging::after { background: var(--tss-primary); }
</style>
