<!--
  AboutTab.vue —— 说明页签：能力范围、按网卡 DNS、跨平台行为、权限要求、主题与多语言、第三方声明。
-->
<template>
  <section class="ahd-card">
    <div class="ahd-card-head">
      <span class="ahd-card-title">{{ t.aboutTitle }}</span>
    </div>
    <div class="ahd-card-body ahm-about">
      <h5>{{ t.aboutScope }}</h5>
      <p>{{ t.aboutScopeText }}</p>
      <h5>{{ t.aboutAuth }}</h5>
      <p>{{ t.aboutAuthText }}</p>
      <h5>{{ t.aboutAdapter }}</h5>
      <p>{{ t.aboutAdapterText }}</p>
      <h5>{{ t.aboutCross }}</h5>
      <p>{{ t.aboutCrossHosts }}</p>
      <p>{{ t.aboutCrossDns }}</p>
      <h5>{{ t.aboutPermission }}</h5>
      <p>{{ t.aboutPermissionText }}</p>
      <h5>{{ t.aboutTheme }}</h5>
      <p>{{ t.aboutThemeText }}</p>
      <p class="ahm-dim">{{ t.disclaimer }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { i18n } from '../i18n'

const t = i18n.value
</script>
