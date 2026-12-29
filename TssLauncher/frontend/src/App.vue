<script setup>
// 应用壳：左侧导航栏 + 顶栏 + 页面区。
//   - 导航栏：「运行 / 设置」两个页面；底部是主题与语言快捷切换。
//   - 页面切换用 store.page（不引路由）。运行页用 v-show 保留在 DOM 里：
//     切去设置再回来，终端实例、日志 WebSocket、面板高度都不丢。
//   - 顶栏右侧按当前页面放操作按钮。
import { onMounted, computed } from 'vue'
import { store } from './store'
import { t } from './i18n'
import RunPage from './pages/RunPage.vue'
import SettingsPage from './pages/SettingsPage.vue'
import EditModal from './components/EditModal.vue'
import ConfirmModal from './components/ConfirmModal.vue'
import Icon from './components/Icon.vue'

onMounted(() => store.init())

const pageTitle = computed(() => (store.page.value === 'settings' ? t('nav_settings') : t('runTitle')))

// 导航栏底部的主题按钮：跟随系统 → 亮 → 暗 循环切换
const themeIcon = computed(() => ({ system: 'monitor', light: 'sun', dark: 'moon' }[store.themeMode.value] || 'monitor'))
const themeName = computed(() => ({ system: 'theme_system', light: 'theme_light', dark: 'theme_dark' }[store.themeMode.value] || 'theme_system'))
function cycleTheme() {
  const order = ['system', 'light', 'dark']
  store.setThemeMode(order[(order.indexOf(store.themeMode.value) + 1) % order.length])
}
function cycleLang() { store.setLang(store.lang.value === 'zh' ? 'en' : 'zh') }
</script>

<template>
  <div class="shell">
    <nav class="rail">
      <img class="logo" src="/logo.png" alt="logo">
      <button class="navitem" :class="{ active: store.page.value === 'run' }"
              :title="t('nav_run')" @click="store.page.value = 'run'">
        <Icon name="play" :size="19" /><span>{{ t('nav_run') }}</span>
      </button>
      <button class="navitem" :class="{ active: store.page.value === 'settings' }"
              :title="t('nav_settings')" @click="store.page.value = 'settings'">
        <Icon name="settings" :size="19" /><span>{{ t('nav_settings') }}</span>
      </button>
      <span class="railspacer"></span>
      <button class="navitem" :title="t('themeLabel') + '：' + t(themeName)" @click="cycleTheme">
        <Icon :name="themeIcon" :size="18" /><span>{{ t(themeName) }}</span>
      </button>
      <button class="navitem lang" :title="t('langLabel')" @click="cycleLang">
        <b>{{ store.lang.value === 'zh' ? '中' : 'EN' }}</b><span>{{ store.lang.value === 'zh' ? 'EN' : '中文' }}</span>
      </button>
    </nav>

    <div class="body">
      <header class="topbar">
        <div class="htxt">
          <b>{{ pageTitle }}</b>
          <span v-if="store.page.value === 'run'" class="runsum" :class="{ live: store.runningCount.value > 0 }">
            ● {{ store.runningCount.value }} {{ t('runningCount') }}
          </span>
        </div>
        <span class="spacer"></span>

        <template v-if="store.page.value === 'run'">
          <div class="seg" role="group" :aria-label="'density'">
            <button class="segbtn" :class="{ active: store.density.value === 'comfort' }"
                    :title="t('view_comfort')" @click="store.setDensity('comfort')">
              <Icon name="grid" :size="14" />
            </button>
            <button class="segbtn" :class="{ active: store.density.value === 'compact' }"
                    :title="t('view_compact')" @click="store.setDensity('compact')">
              <Icon name="rows" :size="14" />
            </button>
          </div>
          <button class="primary" @click="store.addCfg()"><Icon name="plus" :size="14" /> {{ t('add') }}</button>
          <button @click="store.startAll()"><Icon name="zap" :size="14" /> {{ t('startall') }}</button>
          <button class="danger" @click="store.stopAll()"><Icon name="stop" :size="13" /> {{ t('stopall') }}</button>
        </template>
      </header>

      <RunPage v-show="store.page.value === 'run'" />
      <SettingsPage v-if="store.page.value === 'settings'" />
    </div>
  </div>

  <EditModal />
  <ConfirmModal />
  <div id="toast" :class="{ show: store.toastMsg.value, err: store.toastErr.value }">
    {{ store.toastMsg.value }}
  </div>
</template>

<style scoped>
.shell { display: flex; height: 100%; min-height: 0; }

/* ---- 左侧导航栏 ---- */
.rail {
  flex: 0 0 64px; display: flex; flex-direction: column; align-items: stretch; gap: 4px;
  padding: 10px 6px; background: var(--tss-sidebar); border-right: 1px solid var(--tss-border);
  z-index: 10;
}
.logo { width: 34px; height: 34px; border-radius: 9px; margin: 0 auto 10px; box-shadow: var(--shadow); }
.navitem {
  flex-direction: column; gap: 3px; padding: 8px 2px 6px; font-size: var(--fs-xs);
  color: var(--tss-fg-dim); background: transparent; border-color: transparent; border-radius: var(--radius-sm);
  position: relative; white-space: nowrap;
}
.navitem span { max-width: 100%; overflow: hidden; text-overflow: ellipsis; }
.navitem:hover:not(:disabled) { background: var(--tss-hover); color: var(--tss-fg); border-color: transparent; box-shadow: none; }
.navitem.active { color: var(--tss-primary); background: rgba(var(--tss-primary-rgb), .10); }
/* 当前页左侧的指示条 */
.navitem.active::before {
  content: ""; position: absolute; left: -6px; top: 8px; bottom: 8px; width: 3px;
  border-radius: 0 3px 3px 0; background: var(--tss-primary);
}
.navitem.lang b { font-size: var(--fs-md); line-height: 1.2; }
.railspacer { flex: 1 1 auto; }

/* ---- 右侧主体：顶栏 + 页面 ---- */
.body { flex: 1 1 auto; min-width: 0; display: flex; flex-direction: column; }
.topbar {
  flex: 0 0 auto; display: flex; align-items: center; gap: 8px;
  height: 46px; padding: 0 16px; background: var(--tss-panel);
  border-bottom: 1px solid var(--tss-border);
}
.htxt { display: flex; align-items: center; gap: 10px; font-size: var(--fs-lg); }
.htxt b { font-weight: 600; }
.runsum { font-size: var(--fs-sm); font-weight: 600; color: var(--tss-neutral); padding: 1px 10px;
          border-radius: 999px; background: var(--tss-hover); }
.runsum.live { color: var(--tss-success); }
.spacer { flex: 1 1 auto; }

/* 分段按钮（视图切换） */
.seg { display: inline-flex; border: 1px solid var(--tss-border); border-radius: var(--radius-sm); overflow: hidden; }
.segbtn { border: none; border-radius: 0; padding: 5px 9px; background: var(--tss-panel); }
.segbtn + .segbtn { border-left: 1px solid var(--tss-border); }
.segbtn:hover:not(:disabled) { box-shadow: none; }
.segbtn.active { background: var(--tss-hover); color: var(--tss-primary); }
</style>
