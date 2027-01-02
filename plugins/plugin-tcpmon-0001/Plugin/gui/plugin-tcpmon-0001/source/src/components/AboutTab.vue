<!--
  AboutTab.vue —— 使用说明页签：捕获原理（tcp.monitor 数据源）、二进制帧口径、
  指令发送的五段参数语义、主题跟随方式、已知限制与第三方声明。
-->
<template>
  <section class="acm-card">
    <div class="acm-card-head">
      <span class="acm-card-title">{{ t.aboutTitle }}</span>
    </div>
    <div class="acm-card-body acm-about">
      <h5>{{ t.aboutCapture }}</h5>
      <p>{{ t.aboutCaptureText }}</p>
      <h5>{{ t.aboutBinary }}</h5>
      <p>{{ t.aboutBinaryText }}</p>
      <h5>{{ t.aboutSend }}</h5>
      <p>{{ t.aboutSendText }}</p>
      <pre class="acm-frame-fmt acm-mono">uuid &lt;!|!&gt; cmd1 &lt;!|!&gt; cmd2 &lt;!|!&gt; cmd3 &lt;!|!&gt; cmd4 &lt;!|!&gt; source &lt;!|!&gt; body &lt;!|!&gt;</pre>
      <h5>{{ t.aboutTheme }}</h5>
      <p>{{ t.aboutThemeText }}</p>
      <h5>{{ t.aboutLimit }}</h5>
      <p>{{ t.aboutLimitText }}</p>
      <p class="acm-dim">{{ t.disclaimer }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { i18n } from '../i18n'

const t = i18n.value
</script>
