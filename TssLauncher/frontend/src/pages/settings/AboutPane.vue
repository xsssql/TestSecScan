<script setup>
// 关于：构建信息与配置位置。
import { store } from '../../store'

const t = store.t
const docPath = () => store.cfgPath.value.replace(/[\\/][^\\/]*$/, '') + '\\README.md'
</script>

<template>
  <section class="pane">
    <div class="brand">
      <img src="/logo.png" alt="logo">
      <div>
        <b>{{ t('title') }}</b>
        <p>{{ t('about_desc') }}</p>
      </div>
    </div>
    <dl class="facts">
      <dt>{{ t('about_build') }}</dt><dd><code>{{ store.buildStamp.value || '—' }}</code></dd>
      <dt>{{ t('about_port') }}</dt><dd><code>{{ store.currentPort.value || '—' }}</code></dd>
      <dt>{{ t('about_config') }}</dt><dd><code>{{ store.cfgPath.value || '—' }}</code></dd>
      <dt>{{ t('about_doc') }}</dt><dd><code>{{ docPath() }}</code></dd>
    </dl>
  </section>
</template>

<style scoped>
.pane { display: flex; flex-direction: column; gap: 18px; }
.brand { display: flex; gap: 14px; align-items: flex-start; }
.brand img { width: 52px; height: 52px; border-radius: 12px; box-shadow: var(--shadow); }
.brand b { font-size: var(--fs-lg); }
.brand p { margin: 4px 0 0; color: var(--tss-fg-dim); font-size: var(--fs-md); max-width: 640px; }
.facts { display: grid; grid-template-columns: max-content 1fr; gap: 8px 18px; margin: 0;
         padding: 14px 16px; background: var(--tss-card); border: 1px solid var(--tss-border);
         border-radius: var(--radius-md); }
.facts dt { color: var(--tss-fg-dim); font-size: var(--fs-sm); }
.facts dd { margin: 0; font-size: var(--fs-sm); word-break: break-all; }
.facts code { font-family: var(--font-mono); color: var(--tss-fg); }
</style>
