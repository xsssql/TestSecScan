// src/vue-shim.d.ts
//本文件消除App.vue文件报错
declare module '*.vue' {
    import type { DefineComponent } from 'vue'
    const component: DefineComponent<{}, {}, any>
    export default component
}