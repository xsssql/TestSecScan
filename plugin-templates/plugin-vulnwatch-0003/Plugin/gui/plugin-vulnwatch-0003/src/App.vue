<!-- 漏洞关键字监控（GUI 插件 Vue 源码示例）
     说明：商店的 GUI 目标运行时为 node，源码允许 .vue/.js/.ts/.css/.html 等；
     实际加载使用 build/ 下的编译产物（tss-sdk 兼容），本文件用于演示 Vue 编写方式。 -->
<template>
  <div class="tss-example-app">
    <h3>{{ title }}</h3>
    <p>{{ desc }}</p>
    <button @click="notify">{{ actionLabel }}</button>
  </div>
</template>

<script>
export default {
  name: 'TssExampleApp',
  data() {
    return {
      title: '漏洞关键字监控',
      desc: '输入关键字实时监控漏洞列表变化（订阅 vuln:changed），并按等级统计。',
      actionLabel: '监控漏洞列表',
    };
  },
  methods: {
    notify() {
      if (window.tss) {
        window.tss.ui.notify(this.actionLabel + '（来自 Vue 示例）');
      }
    },
  },
};
</script>

<style scoped>
.tss-example-app { padding: 16px; font-family: system-ui, sans-serif; }
button { padding: 6px 14px; cursor: pointer; }
</style>
