<!--文件名 EncodingMenu.vue-->
<template>
  <div class="encoding-custom-container">
    <div class="menu-trigger" @click="toggleMenu">
      <span class="selected-text">{{ modelValue }}</span>
      <span class="arrow-icon">
        <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3">
          <polyline points="6 9 12 15 18 9"/>
        </svg>
      </span>
    </div>

    <teleport to="body">
      <div v-if="isOpen" class="encoding-menu-overlay" @click="isOpen = false"></div>
      <div v-if="isOpen" :style="menuStyle" class="encoding-dropdown-box" :class="{ 'is-fixed': fixedPosition }" v-ctx-fit>
        <div class="menu-sidebar-custom">
          <div
              v-for="group in options"
              :key="group.group"
              class="group-item-custom"
              :class="{ active: activeGroup?.group === group.group }"
              @mouseenter="activeGroup = group"
          >
            {{ group.group }}
            <span class="chevron">›</span>
          </div>
        </div>
        <div class="menu-content-custom">
          <div
              v-for="item in activeGroup?.types"
              :key="item"
              class="type-item-custom"
              :class="{ selected: modelValue === item }"
              @click="selectItem(item)"
          >
            {{ item }}
          </div>
        </div>
      </div>
    </teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, nextTick } from 'vue';
import type { PropType } from 'vue';

const props = defineProps({
  modelValue: {
    type: null as any,
    required: false
  },
  options: {
    type: Array as PropType<any[]>,
    default: () => []
  },
  /**
   * 以 position:fixed 定位下拉框（2026-11-25 新增，报文编码胶囊用）。
   * 默认 false 保持旧行为（absolute + window.scrollX/Y —— 设置页等正常文档流场景）。
   * 放进 fixed 弹层的场景必须置 true：否则会叠加页面滚动量而错位，且在滚动容器里会跟着滚走。
   */
  fixedPosition: { type: Boolean, default: false },
});
const emit = defineEmits<{ (e: 'update:modelValue', val: any): void }>();

const isOpen = ref<boolean>(false);
const activeGroup = ref<any>(null);
const menuStyle = reactive<{ top: string, left: string, minWidth?: string, width: string }>({ top: '0px', left: '0px', width: 'auto' });

const toggleMenu = (e: MouseEvent) => {
  if (!isOpen.value) {
    // fixed 模式用视口坐标（不加滚动量）；旧模式保持 absolute + 滚动量
    const offX = props.fixedPosition ? 0 : window.scrollX;
    const offY = props.fixedPosition ? 0 : window.scrollY;
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    menuStyle.top = `${rect.bottom + offY + 2}px`;
    menuStyle.left = `${rect.left + offX}px`;
    // 320 = 侧栏 120px + 二级列最小 200px。二级列改为绝对定位后不再撑开弹层宽度，
    // 必须在这里兜底最小宽度，否则触发器很窄时弹层会塌缩成只剩一级菜单的宽度
    menuStyle.minWidth = `${Math.max(rect.width, 320)}px`;
    activeGroup.value =
        props.options?.find(g => g.types?.includes(props.modelValue)) ||
        props.options?.[0] ||
        null;
  }
  isOpen.value = !isOpen.value;

  // 边界校正：下拉框渲染后按实际尺寸收进程序窗口内，避免超出边框看不见
  if (isOpen.value) {
    nextTick(() => {
      const el = document.querySelector('.encoding-dropdown-box') as HTMLElement | null
      if (!el) return
      const r = el.getBoundingClientRect()
      const margin = 8
      let left = parseFloat(menuStyle.left)
      let top = parseFloat(menuStyle.top)
      if (left + r.width > window.innerWidth - margin) {
        left = Math.max(margin, window.innerWidth - r.width - margin)
      }
      if (top + r.height > window.innerHeight - margin) {
        top = Math.max(margin, window.innerHeight - r.height - margin)
      }
      menuStyle.left = `${left}px`
      menuStyle.top = `${top}px`
    })
  }
};


const selectItem = (val: any) => {
  emit('update:modelValue', val);
  isOpen.value = false;
};
</script>

<style scoped>
.encoding-custom-container {
  width: 100%;
  position: relative;
  display: flex;
}

.menu-trigger {
  flex: 1;
  height: 28px; /* 严格匹配你的 CSS 规范 */
  background-color: #fff;
  border: 1px solid #ced4da;
  border-radius: 4px;
  padding: 0 8px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  cursor: pointer;
  font-size: 13px;
  color: #495057;
}

.selected-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* fixed 模式：给报文编码胶囊的弹层用（弹层本身是 position:fixed） */
.encoding-dropdown-box.is-fixed {
  position: fixed;
  z-index: 10011;
}

.encoding-dropdown-box {
  position: absolute;
  z-index: 10000;
  display: flex;
  background: #fff;
  border: 1px solid #dee2e6;
  box-shadow: 0 4px 12px rgba(0,0,0,0.15);
  border-radius: 4px;
  max-height: 280px; /* 减小高度 */
  overflow: hidden;
}

/* 侧边栏：亮色美化 */
.menu-sidebar-custom {
  width: 120px;
  background-color: #f8f9fa;
  border-right: 1px solid #eee;
  overflow-y: auto;
  padding: 4px 0;
}

.group-item-custom {
  padding: 6px 12px;
  font-size: 12px;
  cursor: pointer;
  display: flex;
  justify-content: space-between;
}

.group-item-custom.active {
  background-color: #e7f3ff;
  color: #0d6efd;
  font-weight: 600;
}

.menu-content-custom {
  /* 2026-12-01：二级内容列改为绝对定位锚定在弹层内部，不再参与弹层高度计算。
     弹层高度因此恒等于一级菜单（侧栏）的自然高度——悬停到条目多的分组（如 ASCII/Latin）
     时二级列只在自身内部滚动，整个弹层不再忽高忽低"乱跳" */
  position: absolute;
  top: 0;
  bottom: 0;
  left: 120px; /* = .menu-sidebar-custom 的固定宽度 */
  right: 0;
  min-width: 200px;
  overflow-y: auto;
  padding: 4px 0;
  background: #fff;
}

.type-item-custom {
  padding: 6px 15px;
  font-size: 12px;
  cursor: pointer;
}

.type-item-custom:hover { background-color: #f1f3f5; color: #0d6efd; }
.type-item-custom.selected { background-color: #e7f3ff; color: #0d6efd; font-weight: 600; }

/* 窄滚动条美化 */
.menu-sidebar-custom::-webkit-scrollbar,
.menu-content-custom::-webkit-scrollbar { width: 4px; }
.menu-sidebar-custom::-webkit-scrollbar-thumb,
.menu-content-custom::-webkit-scrollbar-thumb { background: #ced4da; border-radius: 4px; }

.encoding-menu-overlay {
  position: fixed;
  top: 0; left: 0; right: 0; bottom: 0;
  z-index: 9999;
}
</style>
