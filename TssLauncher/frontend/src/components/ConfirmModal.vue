<script setup>
import { store } from '../store'
</script>

<template>
  <div class="modal" :class="{ show: store.confirmMsg.value !== null }">
    <div class="box cbox">
      <h2>{{ store.t('confirmTitle') }}</h2>
      <p>{{ store.confirmMsg.value }}</p>
      <div class="foot">
        <button @click="store.confirmResolve(false)">{{ store.t('cancel') }}</button>
        <button class="primary" @click="store.confirmResolve(true)">{{ store.t('ok') }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.cbox { width: 380px; }
.cbox p { margin: 0; font-size: 14px; white-space: pre-wrap; }
</style>
