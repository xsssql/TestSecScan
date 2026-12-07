<template>

    <div class="sidebar-container">
      <!-- 主标题 -->
      <div class="sidebar-header" @click="toggleAll">
        <div class="icon-placeholder">T</div>
        <span class="sidebar-header-text">TestSecScan</span>
        <svg class="expand-icon" :class="{ expanded: allExpanded }" viewBox="0 0 20 20" fill="currentColor">
          <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
        </svg>
      </div>

      <!-- 测试汇总 -->
      <div class="menu-section">
        <div class="menu-header" :class="{ expanded: expandedNodes['Test_Summary'] }" @click="toggleNode('Test_Summary')">
          <div class="icon-placeholder folder">F</div>
          <span class="menu-title">{{ cn.TestResults }}</span> <!--测试结果-->
          <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
            <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
          </svg>
        </div>

        <div class="submenu" :class="{ expanded: expandedNodes['Test_Summary'] }">
          <div class="submenu-item" @click="selectTab(0)" :class="{ active: selectedTab === 0 }">
            <div class="icon-placeholder func">R</div>
            <span class="submenu-text">{{ cn.SystemOverview }}</span><!--系统总览-->
          </div>
        </div>

        <div class="submenu" :class="{ expanded: expandedNodes['Test_Summary'] }">
          <div class="submenu-item" @click="selectTab(1)" :class="{ active: selectedTab === 1 }">
            <div class="icon-placeholder func">R</div>
            <span class="submenu-text">{{ cn.ScanResults }}</span><!--扫描结果-->
          </div>
        </div>
      </div>

      <!-- Web扫描数据 -->
      <div class="menu-section">
        <div class="menu-header" :class="{ expanded: expandedNodes['Web_Scan_Data'] }" @click="toggleNode('Web_Scan_Data')">
          <div class="icon-placeholder folder">W</div>
          <span class="menu-title">{{ cn.webScanData }}</span><!--Web扫描-->
          <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
            <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
          </svg>
        </div>
        <div class="submenu" :class="{ expanded: expandedNodes['Web_Scan_Data'] }">
          <div class="submenu-item" @click="selectTab(2)" :class="{ active: selectedTab === 2 }">
            <div class="icon-placeholder func">T</div>
            <span class="submenu-text">{{ cn.NewWebScanTask }}</span><!--  树形框菜单 > 新建Web任务-->
          </div>
          <div class="submenu-item" @click="selectTab(3)" :class="{ active: selectedTab === 3 }">
            <div class="icon-placeholder func">T</div>
            <span class="submenu-text">{{ cn.TaskList }}</span><!--  树形框菜单 > 任务列表-->
          </div>

          <div class="submenu-item" @click="selectTab(4)" :class="{ active: selectedTab === 4 }">
            <div class="icon-placeholder func">V</div>
            <span class="submenu-text">{{ cn.VulnList }}</span> <!--  树形框菜单 > 漏洞列表-->
          </div>


        </div>
      </div>

      <!-- 专项漏洞 -->
      <div class="menu-section">
        <div class="menu-header" :class="{ expanded: expandedNodes['Special_vulnerabilities'] }" @click="toggleNode('Special_vulnerabilities')">
          <div class="icon-placeholder folder">S</div>
          <span class="menu-title">{{ cn.SpecialVulnerabilities }}</span><!--专项漏洞-->
          <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
            <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
          </svg>
        </div>

        <div class="submenu" :class="{ expanded: expandedNodes['Special_vulnerabilities'] }">
          <div class="submenu-item" @click="selectTab(5)" :class="{ active: selectedTab === 5 }">
            <div class="icon-placeholder func">C</div>
            <span class="submenu-text">{{ cn.PathScan }}</span><!--目录扫描-->
          </div>

          <div class="submenu-item" @click="selectTab(6)" :class="{ active: selectedTab === 6 }">
            <div class="icon-placeholder func">L</div>
            <span class="submenu-text">{{ cn.Log4jScan }}</span> <!--Log4j扫描-->
          </div>
        </div>
      </div>

      <!-- 其他 -->
      <div class="menu-section">
        <div class="menu-header" :class="{ expanded: expandedNodes['other'] }" @click="toggleNode('other')">
          <div class="icon-placeholder folder">O</div>
          <span class="menu-title">{{ cn.Other }}</span><!--其他-->
          <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
            <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
          </svg>
        </div>
        <div class="submenu" :class="{ expanded: expandedNodes['other'] }">
          <div class="submenu-item" @click="selectTab(7)" :class="{ active: selectedTab === 7 }">
            <div class="icon-placeholder func">E</div>
            <span class="submenu-text">{{ cn.EncodeDecode }}</span><!--编码解码-->
          </div>
          <div class="submenu-item" @click="selectTab(8)" :class="{ active: selectedTab === 8 }">
            <div class="icon-placeholder func">D</div>
            <span class="submenu-text">{{ cn.Settings }}</span><!--设置-->
          </div>

          <div class="submenu-item" @click="selectTab(9)" :class="{ active: selectedTab === 9 }">
            <div class="icon-placeholder func">L</div>
            <span class="submenu-text">{{ cn.Log }}</span><!--日志-->
          </div>

          <div class="submenu-item" @click="selectTab(10)" :class="{ active: selectedTab === 10 }">
            <div class="icon-placeholder func">D</div>
            <span class="submenu-text">{{ $t('common.highlightEditor') }}</span>
          </div>
          <div class="submenu-item" @click="selectTab(11)" :class="{ active: selectedTab === 11 }">
            <div class="icon-placeholder func">1</div>
            <span class="submenu-text">{{ $t('common.debug') }}</span>
          </div>
          <div class="submenu-item" @click="selectTab(12)" :class="{ active: selectedTab === 12 }">
            <div class="icon-placeholder func">2</div>
            <span class="submenu-text">其他1</span>
          </div>
          <div class="submenu-item" @click="selectTab(13)" :class="{ active: selectedTab === 13 }">
            <div class="icon-placeholder func">S</div>
            <span class="submenu-text">{{ $t('GuiHtml.Tree.DynamicPlugin') }}</span>
          </div>
        </div>
      </div>

      <!-- 动态插件 -->
      <div class="menu-section">
        <div class="menu-header" :class="{ expanded: expandedNodes['Dynamic_Plugins'] }" @click="toggleNode('Dynamic_Plugins')">
          <div class="icon-placeholder folder">P</div>
          <span class="menu-title">{{ cn.DynamicPlugin }}</span>
          <svg class="expand-icon" viewBox="0 0 20 20" fill="currentColor">
            <path fill-rule="evenodd" d="M7.293 14.707a1 1 0 010-1.414L10.586 10 7.293 6.707a1 1 0 011.414-1.414l4 4a1 1 0 010 1.414l-4 4a1 1 0 01-1.414 0z" clip-rule="evenodd" />
          </svg>
        </div>
        <div class="submenu" :class="{ expanded: expandedNodes['Dynamic_Plugins'] }">
          <div v-for="(plugin, index) in plugins" :key="index"
               class="submenu-item"
               @click="selectTab(index + 13)"
               :class="{ active: selectedTab === index + 13 }">
            <div class="icon-placeholder func">{{ plugin.name.charAt(0) }}</div>
            <span class="submenu-text">{{ plugin.name }}</span>
          </div>
        </div>
      </div>
    </div>


  </template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
  import { ref, reactive, onMounted } from "vue";
  import { loadTranslations,LanguageDefData } from "./js/language";

  // ----------------------------
  // emits 定义（替代 this.$emit）
  // ----------------------------

const { t } = useI18n()
  const emit = defineEmits(["selectTab"]);

  // ----------------------------
  // 定义响应式数据（替代 data()）
  // ----------------------------

  const cn = reactive<any>(LanguageDefData);//定义响应式 界面语言 对象，通过 language 文件进行更新

  const expandedNodes = reactive<Record<string, boolean>>({
    Test_Summary: true,
    Web_Scan_Data: true,
    Special_vulnerabilities: true,
    other: true,
    Dynamic_Plugins: false
  });

  const selectedTab = ref<any>(null);
    const allExpanded = ref<boolean>(true);

      const plugins = ref<any[]>([
      { name: "插件示例1", icon: null },
      { name: "插件示例2", icon: null },
      { name: "插件示例3", icon: null }
      ]);



      // ----------------------------
      // 生命周期（替代 mounted）
      // ----------------------------
      const updateLanguagePack = async (): Promise<void> => {//更新语言包函数
        const result: any = await loadTranslations(window.api);
        Object.assign(cn, result);//异步获取到的界面语言更新到 cn 这个响应式对象
      };

        onMounted(async () => {
          await updateLanguagePack();//程序启动时会调用这个更新当前界面的语言

          if (window.api && window.api?.onLanguageChange) {
          window.api?.onLanguageChange(async (language: any) => {
          console.log("切换语言:", language);
          await updateLanguagePack();//当收到语言切换是程序会调用这个函数更新界面语言
        });
        }
        });


        // ----------------------------
        // 方法（直接写函数即可）
        // ----------------------------

        function toggleNode(node: string): void {
          expandedNodes[node] = !expandedNodes[node];
        }

        function selectTab(index: any): void {
          selectedTab.value = index;
          // Vue3 没有 this.$emit，<script setup> 用 defineEmits
          emit("selectTab", index);
        }

        function toggleAll(): void {
          allExpanded.value = !allExpanded.value;
          Object.keys(expandedNodes).forEach((key: string) => {
          expandedNodes[key] = allExpanded.value;
        });
        }


</script>
<style scoped>
* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body {
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
}

.sidebar-container {
  width: 320px;
  height: 100%;
  background: linear-gradient(145deg, #1a1d29 0%, #2d3748 100%);
  border-right: 1px solid #4a5568;
  padding: 20px 16px;
  overflow-y: auto;
  box-shadow: 4px 0 25px rgba(0, 0, 0, 0.25);
  flex-shrink: 0;
  position: relative;
}

/* 顶部装饰线 */
.sidebar-container::before {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 3px;
  background: linear-gradient(90deg, #ff6b6b, #4ecdc4, #45b7d1, #96ceb4, #feca57);
  box-shadow: 0 2px 10px rgba(255, 107, 107, 0.3);
}

.sidebar-header {
  background: linear-gradient(135deg, rgba(255, 255, 255, 0.95) 0%, rgba(248, 250, 252, 0.9) 100%);
  border: 1px solid rgba(255, 255, 255, 0.2);
  border-radius: 16px;
  padding: 16px 18px;
  margin-bottom: 20px;
  display: flex;
  align-items: center;
  gap: 14px;
  cursor: pointer;
  transition: all 0.3s cubic-bezier(0.4, 0, 0.2, 1);
  position: relative;
  overflow: hidden;
  backdrop-filter: blur(10px);
}

.sidebar-header::before {
  content: '';
  position: absolute;
  top: 0;
  left: -100%;
  width: 100%;
  height: 100%;
  background: linear-gradient(90deg, transparent, rgba(255, 107, 107, 0.1), transparent);
  transition: left 0.6s;
}

.sidebar-header:hover::before {
  left: 100%;
}

.sidebar-header:hover {
  transform: translateY(-2px) scale(1.02);
  box-shadow: 0 10px 30px rgba(255, 107, 107, 0.25);
  border-color: #ff6b6b;
}

.sidebar-header-text {
  font-size: 18px;
  font-weight: 700;
  background: linear-gradient(135deg, #2d3748, #ff6b6b);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
  flex: 1;
}

.menu-section {
  background: linear-gradient(135deg, rgba(255, 255, 255, 0.08) 0%, rgba(255, 255, 255, 0.04) 100%);
  border: 1px solid rgba(255, 255, 255, 0.1);
  border-radius: 12px;
  margin-bottom: 12px;
  overflow: hidden;
  transition: all 0.3s ease;
  backdrop-filter: blur(5px);
}

.menu-section:hover {
  background: linear-gradient(135deg, rgba(255, 255, 255, 0.12) 0%, rgba(255, 255, 255, 0.06) 100%);
  border-color: rgba(255, 255, 255, 0.2);
  transform: translateX(4px);
  box-shadow: 0 5px 20px rgba(78, 205, 196, 0.1);
}

.menu-header {
  padding: 12px 16px;
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  transition: all 0.2s ease;
  position: relative;
}

.menu-header:hover {
  background: linear-gradient(135deg, rgba(255, 107, 107, 0.1) 0%, rgba(78, 205, 196, 0.1) 100%);
}

.menu-header.expanded {
  background: linear-gradient(135deg, rgba(69, 183, 209, 0.15) 0%, rgba(78, 205, 196, 0.1) 100%);
  border-bottom: 1px solid rgba(78, 205, 196, 0.3);
}

.menu-title {
  flex: 1;
  font-size: 14px;
  font-weight: 600;
  color: #e2e8f0;
}

.expand-icon {
  width: 16px;
  height: 16px;
  transition: transform 0.3s cubic-bezier(0.4, 0, 0.2, 1);
  opacity: 0.8;
  color: #cbd5e1;
}

.menu-header.expanded .expand-icon {
  transform: rotate(90deg);
  color: #4ecdc4;
}

.submenu {
  max-height: 0;
  overflow: hidden;
  transition: max-height 0.4s cubic-bezier(0.4, 0, 0.2, 1);
  background: linear-gradient(180deg, rgba(0, 0, 0, 0.1) 0%, rgba(0, 0, 0, 0.05) 100%);
}

.submenu.expanded {
  max-height: 500px;
}

.submenu-item {
  padding: 8px 16px 8px 40px;
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  transition: all 0.2s ease;
  position: relative;
  border-left: 2px solid transparent;
}

.submenu-item:hover {
  background: linear-gradient(135deg, rgba(255, 107, 107, 0.08) 0%, rgba(69, 183, 209, 0.08) 100%);
  padding-left: 44px;
  border-left-color: rgba(255, 107, 107, 0.5);
  box-shadow: inset 0 0 10px rgba(255, 107, 107, 0.1);
}

.submenu-item.active {
  background: linear-gradient(135deg, rgba(78, 205, 196, 0.15) 0%, rgba(69, 183, 209, 0.1) 100%);
  border-left-color: #4ecdc4;
  color: #4ecdc4;
  box-shadow: inset 0 0 15px rgba(78, 205, 196, 0.2);
}

.submenu-item.active .submenu-text {
  color: #4ecdc4;
  font-weight: 600;
}

.submenu-item::before {
  content: '';
  position: absolute;
  left: 24px;
  top: 50%;
  width: 4px;
  height: 4px;
  background: #718096;
  border-radius: 50%;
  transform: translateY(-50%);
  transition: all 0.2s ease;
}

.submenu-item:hover::before {
  background: #ff6b6b;
  width: 6px;
  height: 6px;
  box-shadow: 0 0 0 2px rgba(255, 107, 107, 0.3);
}

.submenu-item.active::before {
  background: #4ecdc4;
  width: 6px;
  height: 6px;
  box-shadow: 0 0 0 2px rgba(78, 205, 196, 0.3);
}

.submenu-text {
  font-size: 13px;
  color: #a0aec0;
  transition: all 0.2s ease;
}

/* 图标占位符样式 - 更加精美 */
.icon-placeholder {
  width: 20px;
  height: 20px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: white;
  font-size: 11px;
  font-weight: 700;
  position: relative;
  overflow: hidden;
}

/* 主标题图标 */
.sidebar-header .icon-placeholder {
  background: linear-gradient(135deg, #ff6b6b, #ee5a52);
  box-shadow: 0 4px 15px rgba(255, 107, 107, 0.4);
}

/* 文件夹图标 */
.icon-placeholder.folder {
  background: linear-gradient(135deg, #4ecdc4, #44a08d);
  box-shadow: 0 2px 10px rgba(78, 205, 196, 0.3);
}

/* 功能图标 */
.icon-placeholder.func {
  background: linear-gradient(135deg, #45b7d1, #2980b9);
  box-shadow: 0 2px 8px rgba(69, 183, 209, 0.3);
}

/* 特殊功能图标变化 */
.submenu-item:nth-child(2n) .icon-placeholder.func {
  background: linear-gradient(135deg, #96ceb4, #85c1a3);
  box-shadow: 0 2px 8px rgba(150, 206, 180, 0.3);
}

.submenu-item:nth-child(3n) .icon-placeholder.func {
  background: linear-gradient(135deg, #feca57, #ff9ff3);
  box-shadow: 0 2px 8px rgba(254, 202, 87, 0.3);
}

.submenu-item:nth-child(4n) .icon-placeholder.func {
  background: linear-gradient(135deg, #ff9a9e, #fad0c4);
  box-shadow: 0 2px 8px rgba(255, 154, 158, 0.3);
}

.submenu-item:nth-child(5n) .icon-placeholder.func {
  background: linear-gradient(135deg, #a8edea, #fed6e3);
  box-shadow: 0 2px 8px rgba(168, 237, 234, 0.3);
}

/* 图标悬停效果 */
.icon-placeholder::before {
  content: '';
  position: absolute;
  top: -50%;
  left: -50%;
  width: 200%;
  height: 200%;
  background: linear-gradient(45deg, transparent, rgba(255, 255, 255, 0.4), transparent);
  transform: rotate(45deg);
  transition: all 0.6s;
  opacity: 0;
}

.submenu-item:hover .icon-placeholder::before,
.menu-header:hover .icon-placeholder::before {
  animation: shine 0.6s ease-in-out;
}

@keyframes shine {
  0% {
    transform: translateX(-100%) translateY(-100%) rotate(45deg);
    opacity: 0;
  }
  50% {
    opacity: 1;
  }
  100% {
    transform: translateX(100%) translateY(100%) rotate(45deg);
    opacity: 0;
  }
}

/* 动画效果 */
@keyframes slideInLeft {
  from {
    opacity: 0;
    transform: translateX(-30px);
  }
  to {
    opacity: 1;
    transform: translateX(0);
  }
}

.menu-section {
  animation: slideInLeft 0.5s ease forwards;
}

.menu-section:nth-child(2) { animation-delay: 0.1s; }
.menu-section:nth-child(3) { animation-delay: 0.2s; }
.menu-section:nth-child(4) { animation-delay: 0.3s; }
.menu-section:nth-child(5) { animation-delay: 0.4s; }
.menu-section:nth-child(6) { animation-delay: 0.5s; }

/* 滚动条样式 */
.sidebar-container::-webkit-scrollbar {
  width: 6px;
}

.sidebar-container::-webkit-scrollbar-track {
  background: rgba(255, 255, 255, 0.1);
  border-radius: 3px;
}

.sidebar-container::-webkit-scrollbar-thumb {
  background: linear-gradient(180deg, #ff6b6b, #4ecdc4);
  border-radius: 3px;
}

.sidebar-container::-webkit-scrollbar-thumb:hover {
  background: linear-gradient(180deg, #ff5252, #26d0ce);
}

/* 响应式设计 */
@media (max-width: 768px) {
  .sidebar-container {
    width: 280px;
  }

  .sidebar-header-text {
    font-size: 16px;
  }
}
</style>