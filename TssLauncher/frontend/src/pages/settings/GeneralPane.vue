<script setup>
// 通用设置：主题（跟随系统 / 亮 / 暗）与语言。都是即时生效、不用保存的本地偏好。
import { store } from '../../store'
import Icon from '../../components/Icon.vue'

const t = store.t
const THEMES = [
  { id: 'system', icon: 'monitor', label: 'theme_system' },
  { id: 'light', icon: 'sun', label: 'theme_light' },
  { id: 'dark', icon: 'moon', label: 'theme_dark' },
]
const LANGS = [{ id: 'zh', label: '中文' }, { id: 'en', label: 'English' }]
</script>

<template>
  <section class="pane">
    <div class="row">
      <div class="rowmain"><b>{{ t('themeLabel') }}</b></div>
      <div class="options">
        <button v-for="th in THEMES" :key="th.id" class="opt" :class="{ active: store.themeMode.value === th.id }"
                @click="store.setThemeMode(th.id)">
          <Icon :name="th.icon" :size="16" /> {{ t(th.label) }}
        </button>
      </div>
    </div>

    <div class="row">
      <div class="rowmain"><b>{{ t('langLabel') }}</b></div>
      <div class="options">
        <button v-for="l in LANGS" :key="l.id" class="opt" :class="{ active: store.lang.value === l.id }"
                @click="store.setLang(l.id)">{{ l.label }}</button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.pane { display: flex; flex-direction: column; gap: 14px; }
.row { display: flex; align-items: center; gap: 16px; padding: 14px 16px;
       background: var(--tss-card); border: 1px solid var(--tss-border); border-radius: var(--radius-md); }
.rowmain { flex: 1 1 auto; }
.options { display: flex; gap: 6px; flex-wrap: wrap; justify-content: flex-end; }
.opt { background: var(--tss-panel); }
.opt.active { background: var(--tss-primary); border-color: var(--tss-primary); color: #fff; }
.opt.active:hover:not(:disabled) { background: var(--tss-primary); color: #fff; border-color: var(--tss-primary); }
</style>
