<!--
  InlineChatBox.vue 内嵌交互引导框（2026-09-04 新增，2026-09-05 精简重构）

  职责：内嵌在「历史任务」tab 的事件流下方，允许用户向当前 AI 渗透任务发送引导提示（Hint），
        并按会话切换沙盒权限（完全访问 / 安全模式 / 只读模式）。
  布局（2026-09-05 按需求精简）：
    - 上：聊天输入框（textarea，Ctrl+Enter 发送）
    - 下：左侧 = 沙盒权限选择；随后 = 任务名称（过长自动 ... 省略，悬浮显示全名）；
          右侧 = 小图标发送按钮
    - 旧版的头部标题与 AI 回复消息列表已按需求移除——AI 思考/输出在上方事件流中实时可见。
  协议（走 TCP，对齐控制器指令）：
        sendUserHint   → 发送引导提示（CommandA=sendUserHint，2026-09-04）
        aiSandboxMode  → 切换会话沙盒权限（CommandA=aiSandboxMode，2026-09-05）
        aiSetModel     → 切换会话服务商组/模型（CommandA=aiSetModel，2026-09-05，仅本会话生效）
  sessionId 由父组件（AiAgentPanel）的 currentSessionId 实时驱动，切换左侧任务自动跟随；
  沙盒权限与会话级模型为会话级运行时状态，切换任务时重置显示为默认。
-->

<template>
  <div class="inline-chat-box" :class="{ 'is-disabled': locked || !sessionId }">
    <!-- 会话已结束：提供「启用继续对话」（2026-09-14 新增）。
         背景：任务结束后人工查看事件流/报告时常发现还有继续对话的价值，但此前输入框被禁用
         （占位文案"任务已结束，无法引导"），用户只能另起任务、丢失全部上下文。
         现在点此按钮即把会话置回可对话状态：AiAgent 侧取出保留上下文的会话，随后发送的第一条
         提示会启动一轮人工续聊，且**人工对话不计入最大轮数**。 -->
    <div v-if="ended" class="inline-chat-resume">
      <template v-if="!armed">
        <button class="ic-resume-btn" :disabled="!sessionId" :title="$t('AiChat.Hint.EnableContinue')" @click="enableResume">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/></svg>
          {{ $t('AiChat.Action.EnableContinue') }}
        </button>
        <span class="ic-resume-tip">{{ $t('AiChat.Hint.SessionEnded') }}</span>
      </template>
      <template v-else>
        <span class="ic-resume-on">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>
          {{ $t('AiChat.Hint.ContinueEnabled') }}
        </span>
      </template>
    </div>

    <!-- 附件条（2026-12-27）：已选择、等待随下一条提示一起发送的文件 / 目录里的文件 -->
    <div v-if="attachments.length" class="ic-attach-list">
      <span v-for="(a, i) in attachments" :key="a.name + '#' + i" class="ic-attach-chip" :title="a.name + '（' + fmtSize(a.size) + '）'">
        <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"/></svg>
        <span class="ic-attach-name">{{ a.name }}</span>
        <button class="ic-attach-x" :disabled="locked" title="×" @click="attachments.splice(i, 1)">×</button>
      </span>
    </div>

    <!-- 输入框高度调节条（2026-12-27）：拖动改变输入框高度，结果记在 localStorage，下次打开沿用 -->
    <div class="ic-resize" :title="$t('AiChat.Attach.ResizeInput')" @mousedown.prevent="startResize"><i></i></div>

    <!-- 输入框 -->
    <textarea
      v-model="inputText"
      class="inline-chat-input"
      :style="{ height: inputH + 'px' }"
      :disabled="locked || !sessionId"
      :placeholder="placeholder"
      rows="2"
      @keydown.ctrl.enter.prevent="send"
    ></textarea>

    <!-- 底部操作条：左=沙盒权限 | 模型组 | 模型 | 任务名称（...省略） | 右=发送小图标 -->
    <div class="inline-chat-bar">
      <!-- 沙盒权限（2026-09-11 自绘下拉：原生 select 的 emoji 选项不同平台渲染不一且丑，
           改为 触发按钮（SVG 盾牌图标+文案+箭头）+ Teleport 弹层菜单，每项带专属 SVG 图标） -->
      <div class="ic-perm-select">
        <button
          ref="permTriggerRef"
          class="ic-perm-trigger"
          :disabled="locked || !sessionId"
          :title="permTitle"
          @click="togglePermMenu"
        >
          <span class="ic-perm-ico" :class="'perm-' + sandboxMode">
            <svg v-if="sandboxMode === 'safe'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
            <svg v-else-if="sandboxMode === 'full'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>
            <svg v-else-if="sandboxMode === 'unattended'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="8" width="16" height="12" rx="2"/><path d="M12 8V4"/><circle cx="12" cy="14" r="2.5"/></svg>
            <svg v-else-if="sandboxMode === 'confirm'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="8" y="2" width="8" height="4" rx="1"/><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><path d="M9 14l2 2 4-4"/></svg>
            <svg v-else width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg>
          </span>
          <span class="ic-perm-text">{{ permLabel(sandboxMode) }}</span>
          <svg class="ic-perm-caret" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg>
        </button>
        <!-- 2026-12-27 修复「点了选不了 / 被上方会话遮挡」：菜单此前留在聊天框的层叠上下文里（z-index 999），
             而全屏遮罩 mm-mask 是 fixed + z-index 9998 —— 盖在菜单之上，点击全落在遮罩上，菜单瞬间关闭。
             现与模型菜单同构：遮罩 + Teleport 到 body 的 fixed 弹层（z-index 9999 > 遮罩），任何层叠上下文都盖不住 -->
        <template v-if="permMenuOpen">
          <div class="mm-mask" @click="permMenuOpen = false"></div>
          <Teleport to="body">
            <div class="ic-perm-menu" :style="permMenuStyle">
              <div
                v-for="m in PERM_OPTIONS"
                :key="m.value"
                class="ic-perm-item"
                :class="{ selected: sandboxMode === m.value }"
                @click="pickPerm(m.value)"
              >
                <span class="ic-perm-ico" :class="'perm-' + m.value">
                  <svg v-if="m.value === 'safe'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
                  <svg v-else-if="m.value === 'full'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>
                  <svg v-else-if="m.value === 'unattended'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="8" width="16" height="12" rx="2"/><path d="M12 8V4"/><circle cx="12" cy="14" r="2.5"/></svg>
                  <svg v-else-if="m.value === 'confirm'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="8" y="2" width="8" height="4" rx="1"/><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><path d="M9 14l2 2 4-4"/></svg>
                  <svg v-else width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg>
                </span>
                <span class="ic-perm-item-text">
                  <span class="ic-perm-item-name">{{ m.label }}</span>
                  <span class="ic-perm-item-desc">{{ m.desc }}</span>
                </span>
                <svg v-if="sandboxMode === m.value" class="ic-perm-check" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>
              </div>
            </div>
          </Teleport>
        </template>
      </div>

      <!-- 会话级模型切换（2026-09-05 v2）：自绘二级级联菜单（服务商组 → 组内模型），选中即下发，仅本会话生效。
           2026-09-11 菜单 Teleport 到 body + fixed 定位：原 absolute 弹层在聊天框容器内，
           模型多时 max-height 320px 的菜单被上方会话事件流容器（overflow:hidden + 层叠上下文）遮挡；
           逃离文档流后 z-index 生效，任何层叠上下文都能盖住 -->
      <div class="inline-chat-model">
        <button
          ref="modelTriggerRef"
          class="inline-chat-model-trigger"
          :disabled="locked || !sessionId || !providerGroups.length"
          :title="'切换本会话使用的服务商组/模型（仅本会话生效）：' + modelLabel"
          @click="toggleModelMenu"
        >
          <svg class="mm-trigger-ico" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/></svg>
          <span class="mm-trigger-text">{{ modelLabel }}</span>
          <svg width="8" height="8" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3"><polyline points="6 9 12 15 18 9"/></svg>
        </button>
        <template v-if="modelMenuOpen">
          <div class="mm-mask" @click="closeModelMenu"></div>
          <Teleport to="body">
            <div class="inline-chat-model-menu" :style="modelMenuStyle">
              <div class="mm-item mm-reset" @click="pickModel('', '')">
                <svg class="mm-item-ico" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/></svg>
                {{ $t('AiChat.Action.RestoreDefaultModel') }}
              </div>
              <template v-for="g in providerGroups" :key="g.name">
                <div class="mm-group-head" @click="toggleGroup(g.name)">
                  <span>{{ g.name }}{{ g.isDefault ? $t('common.defaultParen') : '' }}</span>
                  <span class="mm-caret">{{ expandedGroup === g.name ? '▾' : '▸' }}</span>
                </div>
                <template v-if="expandedGroup === g.name">
                  <div
                    v-for="m in g.models || []"
                    :key="m.name"
                    class="mm-item"
                    :class="{ selected: selGroup === g.name && selModel === m.name }"
                    @click="pickModel(g.name, m.name)"
                  >
                    <svg class="mm-item-ico" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.93 4.93l2.12 2.12M16.95 16.95l2.12 2.12M4.93 19.07l2.12-2.12M16.95 7.05l2.12-2.12"/></svg>
                    {{ m.name }}{{ m.isDefault ? $t('common.defaultParen') : '' }}
                  </div>
                </template>
              </template>
            </div>
          </Teleport>
        </template>
      </div>

      <span v-if="taskName" class="inline-chat-task" :title="taskName">{{ taskName }}</span>
      <span v-else class="inline-chat-task is-empty">{{ $t('AiChat.Empty.NoTask') }}</span>

      <!-- 会话统计（2026-09-14 新增）：发送按钮左侧的统计图标，点击弹出上下文/计数看板。
           数据由 AiAgent 计算（getAiSessionStats → aiSessionStats），任务结束后仍可查看。 -->
      <div class="ic-stats">
        <button
          ref="statsBtnRef"
          class="inline-chat-stats"
          :class="{ active: statsOpen }"
          :disabled="!sessionId"
          :title="$t('AiChat.Hint.Stats')"
          @click="toggleStats"
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M3 3v18h18"/>
            <rect x="7" y="12" width="3" height="6" rx="1"/>
            <rect x="12.5" y="8" width="3" height="10" rx="1"/>
            <rect x="18" y="5" width="3" height="13" rx="1"/>
          </svg>
        </button>
        <template v-if="statsOpen">
          <div class="mm-mask" @click="statsOpen = false"></div>
          <Teleport to="body">
            <div class="ic-stats-panel" :style="statsPanelStyle">
              <div class="ic-stats-head">
                <span class="ic-stats-title">{{ $t('AiChat.Title.Stats') }}</span>
                <span class="ic-stats-model" :title="'当前模型：' + (stats?.Model || $t('common.unknown'))">{{ stats?.Model || $t('common.loading') }}</span>
                <button class="ic-stats-refresh" :title="$t('common.reload')" @click="emit('request-stats')">
                  <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/></svg>
                </button>
              </div>

              <template v-if="!stats">
                <div class="ic-stats-empty">{{ $t('AiSet.Label.ReadingMayStayEmpty') }}</div>
              </template>
              <template v-else>
                <!-- 上下文占用：tokens / 估算容量 -->
                <div class="ic-stat-row">
                  <span class="ic-stat-label">{{ $t('AiChat.Field.ContextUsage') }}</span>
                  <span class="ic-stat-val">
                    {{ fmtNum(stats.TokensUsed) }} / {{ fmtNum(stats.ContextLimit) }} tokens
                    <em class="ic-stat-pct">{{ pct(stats.TokensUsed, stats.ContextLimit) }}%</em>
                  </span>
                </div>
                <div class="ic-bar"><i :style="{ width: barWidth(stats.TokensUsed, stats.ContextLimit), background: ctxColor(stats.TokensUsed, stats.ContextLimit) }"></i></div>
                <div class="ic-stat-sub">
                  容量来源：{{ stats.ContextLimitSource === 'model' ? $t('AiChat.Label.EstimatedByModel') : $t('AiChat.Label.UnknownModel128k') }}；
                  本轮新增 {{ fmtNum(stats.TokensThisTurn) }} tokens
                </div>

                <!-- 占用构成：系统提示 / 技能定义 / 对话历史 -->
                <div class="ic-stat-row">
                  <span class="ic-stat-label">{{ $t('AiChat.Field.UsageBreakdown') }}</span>
                  <span class="ic-stat-val">{{ $t('AiChat.Field.SystemPrompt') }} {{ tkn(stats.SystemPromptChars) }} · 技能 {{ tkn(stats.SkillDefsChars) }} · 历史 {{ tkn(stats.HistoryChars) }}</span>
                </div>
                <div class="ic-compose">
                  <i class="cmp-sys" :style="{ width: composePct(stats.SystemPromptChars) }" :title="$t('AiChat.Field.SystemPrompt') + tkn(stats.SystemPromptChars) + ' tokens'"></i>
                  <i class="cmp-skill" :style="{ width: composePct(stats.SkillDefsChars) }" :title="'技能/工具定义 ' + tkn(stats.SkillDefsChars) + ' tokens'"></i>
                  <i class="cmp-hist" :style="{ width: composePct(stats.HistoryChars) }" :title="$t('AiChat.Title.History') + tkn(stats.HistoryChars) + ' tokens'"></i>
                  <i class="cmp-rest" :style="{ width: composePct(restChars()) }" :title="'其余（含剩余可用空间）'"></i>
                </div>
                <div class="ic-stat-legend">
                  <span><i class="lg-sys"></i>{{ $t('AiChat.Field.SystemPrompt') }}</span>
                  <span><i class="lg-skill"></i>{{ $t('AiSkill.Field.Definition') }}</span>
                  <span><i class="lg-hist"></i>{{ $t('AiChat.Title.History') }}</span>
                  <span><i class="lg-rest"></i>{{ $t('AiChat.Field.RemainingOther') }}</span>
                </div>

                <!-- 计数类指标（各带进度条；分母为参考上限，鼠标悬浮可见说明） -->
                <template v-for="m in countMetrics" :key="m.key">
                  <div class="ic-stat-row">
                    <span class="ic-stat-label">{{ m.label }}</span>
                    <span class="ic-stat-val">{{ m.value }} <em class="ic-stat-dim">{{ m.hint }}</em></span>
                  </div>
                  <div class="ic-bar" :title="m.label + ' ' + m.value + ' / 参考上限 ' + m.ref">
                    <i :style="{ width: ratio(m.value, m.ref), background: m.color }"></i>
                  </div>
                </template>

                <!-- 技能（占用条分母：技能定义占上下文的比例） -->
                <div class="ic-stat-row">
                  <span class="ic-stat-label">{{ $t('AiChat.Field.Skills') }}</span>
                  <span class="ic-stat-val">
                    {{ (stats.Skills && stats.Skills.length) ? stats.Skills.length + $t('AiChat.Label.Items') : $t('AiChat.Field.AllTools') }}
                    <em class="ic-stat-dim">可用工具 {{ stats.ToolCount }} 个 · 定义占上下文 ≈ {{ pct(tkn(stats.SkillDefsChars), stats.ContextLimit) }}%</em>
                  </span>
                </div>
                <div class="ic-bar"><i :style="{ width: composePct(stats.SkillDefsChars), background: '#8b5cf6' }"></i></div>
                <div class="ic-skills" :title="(stats.Skills || []).join('、') || $t('AiChat.Label.SkillsUnrestricted')">
                  <span v-for="sk in (stats.Skills || []).slice(0, 12)" :key="sk" class="ic-skill-chip">{{ sk }}</span>
                  <span v-if="(stats.Skills || []).length > 12" class="ic-skill-chip">+{{ stats.Skills.length - 12 }}</span>
                </div>

                <!-- 系统提示（占用条分母：系统提示占上下文的比例） -->
                <div class="ic-stat-row">
                  <span class="ic-stat-label">{{ $t('AiChat.Field.SystemPrompt') }}</span>
                  <span class="ic-stat-val">{{ stats.SystemPromptChars }} 字 <em class="ic-stat-dim">≈ {{ tkn(stats.SystemPromptChars) }} tokens · 占上下文 {{ pct(tkn(stats.SystemPromptChars), stats.ContextLimit) }}%</em></span>
                </div>
                <div class="ic-bar"><i :style="{ width: composePct(stats.SystemPromptChars), background: '#4a80f0' }"></i></div>
              </template>
            </div>
          </Teleport>
        </template>
      </div>

      <!-- 推理开关（2026-09-16 新增，2026-09-17 修正可辨识性）：发送按钮左侧，开/关「显示思考过程」。
           语义：只控制"思考增量要不要推到界面"，不影响模型推理与正式回答推送（AiAgent 侧
           streamReasoningCB 的双重门控）。
           2026-09-17 用户反馈"点了一下没效果、根本看不出是开还是关"——根因是应答解析缺陷导致
           每次都被回滚（见 unwrapResp 处注释）。除修根因外，本按钮改为**图标 + 状态文字**的胶囊：
           开启=紫色高亮「思考 开」，关闭=置灰 + 红色斜线「思考 关」，两态一眼可分。 -->
      <button
        class="inline-chat-reasoning"
        :class="{ on: reasoningOn, off: !reasoningOn }"
        :disabled="!sessionId"
        :title="reasoningOn
          ? $t('AiChat.Hint.ThinkingOn')
          : $t('AiChat.Hint.ThinkingOff')"
        @click="toggleReasoning"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <!-- 大脑两瓣轮廓 -->
          <path d="M9.5 3.5a2.5 2.5 0 0 0-2.5 2.5 2.5 2.5 0 0 0-1.5 4.5A2.5 2.5 0 0 0 7 15a2.5 2.5 0 0 0 2.5 2.5V3.5z"/>
          <path d="M14.5 3.5A2.5 2.5 0 0 1 17 6a2.5 2.5 0 0 1 1.5 4.5A2.5 2.5 0 0 1 17 15a2.5 2.5 0 0 1-2.5 2.5V3.5z"/>
          <!-- 神经节/电波 -->
          <path d="M12 3v14"/>
          <path d="M5 20.5c2.5-1.5 4.5-1.5 7 0 2.5 1.5 4.5 1.5 7 0"/>
        </svg>
        <!-- 关闭态叠加一道斜线（比换图标更直观"当前是关的"） -->
        <svg v-if="!reasoningOn" class="ic-reasoning-slash" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
          <line x1="4" y1="20" x2="20" y2="4"/>
        </svg>
        <!-- 状态文字（2026-09-17）：图标语义不够直白，补"思考 开/关"，避免"看不出是开还是关" -->
        <span class="ic-reasoning-text">{{ reasoningOn ? $t('AiChat.Label.ThinkingOn') : $t('AiChat.Label.ThinkingOff') }}</span>
      </button>

      <!-- 附件（2026-12-27）：选择文件或目录随提示发送。对话框在 Electron 主进程弹出（系统原生），
           三端不在同一机器时文件由 GUI 读取后经控制器转发给 AiAgent，不需要用户装任何工具 -->
      <div class="ic-attach-wrap">
        <button
          ref="attachBtnRef"
          class="inline-chat-attach"
          :class="{ active: attachMenuOpen }"
          :disabled="locked || !sessionId || picking"
          :title="$t('AiChat.Attach.Pick')"
          @click="toggleAttachMenu"
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"/></svg>
          <span v-if="attachments.length" class="ic-attach-count">{{ attachments.length }}</span>
        </button>
        <!-- 二级菜单（2026-12-27）：分开选「文件」和「文件夹」——系统对话框把两者混在一个入口时，
             Windows 下双击只会进目录，很难表达"我要的就是这个文件夹"。遮罩 + Teleport 到 body，同沙盒菜单 -->
        <template v-if="attachMenuOpen">
          <div class="mm-mask" @click="attachMenuOpen = false"></div>
          <Teleport to="body">
            <div class="ic-attach-menu" :style="attachMenuStyle">
              <div class="ic-attach-item" @click="pickAttachments('file')">
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>
                <span class="ic-attach-item-text">
                  <span class="ic-attach-item-name">{{ $t('AiChat.Attach.PickFile') }}</span>
                  <span class="ic-attach-item-desc">{{ $t('AiChat.Attach.PickFileDesc') }}</span>
                </span>
              </div>
              <div class="ic-attach-item" @click="pickAttachments('folder')">
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>
                <span class="ic-attach-item-text">
                  <span class="ic-attach-item-name">{{ $t('AiChat.Attach.PickFolder') }}</span>
                  <span class="ic-attach-item-desc">{{ $t('AiChat.Attach.PickFolderDesc') }}</span>
                </span>
              </div>
            </div>
          </Teleport>
        </template>
      </div>

      <button
        class="inline-chat-send"
        :disabled="locked || !sessionId || (!inputText.trim() && !attachments.length)"
        :title="$t('AiChat.Action.Send')"
        @click="send"
      >
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="22" y1="2" x2="11" y2="13"/>
          <polygon points="22 2 15 22 11 13 2 9 22 2"/>
        </svg>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { getCachedAiConfig } from './aiConfigBus'
// 推理开关状态（2026-09-17）：与事件流（AiAgentPanel）共享——隐藏思考时事件流要据此
// 给出"模型推理中/已静默 Ns"的提示，见 aiReasoningBus.ts 的说明。
import { reasoningDisplayOn } from './aiReasoningBus'
import tcpBus from '@/components/js/utils/tcpBus'


const { t } = useI18n()
const props = defineProps<{
  sessionId?: string
  disabled?: boolean
  /** 会话状态（2026-09-14 新增）：done/failed/stopped/refused 视为"已结束"，可启用继续对话 */
  status?: string
  taskName?: string
  /** 会话统计快照（2026-09-14 新增）：由父组件（AiAgentPanel）经 aiSessionStats 回包填充 */
  stats?: any
}>()

const emit = defineEmits<{ (e: 'request-stats'): void }>()

// ── 控制器应答的解包（2026-09-17 修复）────────────────────────────────────────
//
// `tcpBus` 的回调拿到的是 **TCP body 原始字节**（Uint8Array/Buffer），必须 `parseData` 之后
// 才拿得到 `{CommandA, TaskIde, Data}` 这层信封。此前本文件的应答处理直接读 `data.Data`
// （写成 `data.Data ?? data`）：对 Uint8Array 来说 `.Data` 是 undefined，
// 于是 resp 直接等于字节数组 → `resp.code` 永远是 undefined → **成功被当成失败**。
// 症状（用户实测）：推理开关点一下立刻被"回滚"，图标看不出任何变化，像是点了没反应。
//
// 另一个同类坑：订阅回调的签名是 `(cmd1, cmd2, cmd3, cmd4, source, data)`，
// 只声明 `(data)` 的处理函数**实际收到的是 cmd1（字符串）**——同样永远解不出字段。
// 故本文件所有 `tcpBus.on(...)` 处理函数一律用六参签名 + 本函数解包。
const unwrapResp = (data: any): any => {
  const body = tcpBus.parseData(data)
  return body?.Data ?? body ?? null
}

// ===== 会话统计弹层（2026-09-14 新增）=====
// 按钮位于发送按钮左侧；打开时向父组件请求一次统计（数据来自执行该会话的 AiAgent，
// 任务结束后仍可读取——会话上下文在 AiAgent 侧保留）。弹层 Teleport 到 body + fixed 定位，
// 避免被上方事件流容器（overflow:hidden + 层叠上下文）遮挡（与模型菜单同一处理）。
const statsOpen = ref(false)
const statsPanelStyle = ref<Record<string, string>>({})
const statsBtnRef = ref<HTMLElement | null>(null)

const positionStatsPanel = (): void => {
  const el = statsBtnRef.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const width = 380
  let left = r.left - width + r.width // 右对齐按钮
  if (left < 8) left = 8
  if (left + width > window.innerWidth - 8) left = window.innerWidth - width - 8
  const maxH = Math.max(220, r.top - 16)
  statsPanelStyle.value = {
    position: 'fixed',
    left: left + 'px',
    bottom: (window.innerHeight - r.top + 6) + 'px',
    maxHeight: maxH + 'px',
    zIndex: '9999',
  }
}

const toggleStats = (): void => {
  statsOpen.value = !statsOpen.value
  if (statsOpen.value) {
    positionStatsPanel()
    emit('request-stats') // 打开即拉取一次；面板内也有刷新按钮
  }
}

// 数字千分位
const fmtNum = (n: any): string => {
  const v = Number(n || 0)
  return v.toLocaleString('en-US')
}
// 百分比（容量为 0 时返回 0，避免 NaN）
const pct = (used: any, total: any): number => {
  const u = Number(used || 0), t = Number(total || 0)
  if (t <= 0) return 0
  return Math.min(100, Math.round((u / t) * 100))
}
const barWidth = (used: any, total: any): string => pct(used, total) + '%'
// 上下文占用配色：<50% 绿、<80% 黄、>=80% 红（越满越危险，接近上限模型会开始遗忘/报错）
const ctxColor = (used: any, total: any): string => {
  const p = pct(used, total)
  if (p >= 80) return '#ef4444'
  if (p >= 50) return '#f59e0b'
  return '#22c55e'
}
// 字符 → 估算 token（与 AiAgent 侧 charsPerToken=3 保持一致）
const CHARS_PER_TOKEN = 3
const tkn = (chars: any): number => Math.round(Number(chars || 0) / CHARS_PER_TOKEN)
// 占用构成：各分项占"上下文容量"的百分比（估算）
const composePct = (chars: any): string => {
  const total = Number(props.stats?.ContextLimit || 0)
  if (total <= 0) return '0%'
  const p = (tkn(chars) / total) * 100
  return Math.max(0, Math.min(100, p)) + '%'
}
// 剩余/其他（容量 - 已列出的分项）
const restChars = (): number => {
  const st = props.stats || {}
  const used = tkn(st.SystemPromptChars) + tkn(st.SkillDefsChars) + tkn(st.HistoryChars)
  return Math.max(0, Number(st.ContextLimit || 0) - used) * CHARS_PER_TOKEN
}

// 计数类指标：数值来自 AiAgent 的真实计数；进度条分母是**参考上限**（并非硬限制），
// 悬浮可见 "值 / 参考上限"，用于一眼看出"这个会话跑了多少量"。
// 参考上限取经验值：工具 200 次、轮数 100 轮、人工消息 50 条、发现 50 条。
const countMetrics = computed(() => {
  const st = props.stats || {}
  return [
    { key: 'tools', label: t('AiChat.Field.ToolCalls'), value: fmtNum(st.ToolCalls), raw: Number(st.ToolCalls || 0), ref: 200,
      hint: t('AiChat.Field.ToolReturn') + fmtNum(st.ToolResults) + t('AiChat.Label.Count'), color: '#4a80f0' },
    { key: 'rounds', label: t('AiChat.Field.ReplyRounds'), value: fmtNum(st.Rounds), raw: Number(st.Rounds || 0), ref: 100,
      hint: t('AiChat.Field.HistoryMessages') + fmtNum(st.Messages) + t('AiChat.Label.Count'), color: '#22c55e' },
    { key: 'sent', label: t('AiChat.Field.MessagesSent'), value: fmtNum(st.UserHints), raw: Number(st.UserHints || 0), ref: 50,
      hint: t('AiChat.Label.IncludesFollowUp'), color: '#f59e0b' },
    { key: 'vulns', label: t('AiChat.Field.FindingsFound'), value: fmtNum(st.ReportedVulns), raw: Number(st.ReportedVulns || 0), ref: 50,
      hint: t('AiChat.Field.AuditCandidates') + fmtNum(st.AuditFindings) + t('AiChat.Label.Count'), color: '#ef4444' },
  ]
})

// ratio 计数条宽度：值 / 参考上限（上限仅用于视觉参照，不表示限制）
const ratio = (v: any, ref: any): string => {
  const n = Number(v || 0), r = Number(ref || 0)
  if (r <= 0) return '0%'
  return Math.min(100, Math.round((n / r) * 100)) + '%'
}

const inputText = ref('')

// ===== 会话结束态与「启用继续对话」（2026-09-14 新增）=====
// ended：会话已结束（终态）；armed：用户已点「启用继续对话」（本地状态，与 AiAgent 侧一致）。
// locked：未选中会话，或"已结束但尚未启用"——此时输入与发送被锁，但界面明确给出启用入口，
// 而不是像以前那样只显示"任务已结束，无法引导"把用户挡在外面。
const ENDED_STATUS = ['done', 'failed', 'stopped', 'refused']
const ended = computed(() => ENDED_STATUS.includes((props.status || '').toLowerCase()))
const armed = ref(false)
const locked = computed(() => !!props.disabled || (ended.value && !armed.value))
const placeholder = computed(() => {
  if (!props.sessionId) return t('AiChat.Empty.PickTaskToGuide')
  if (locked.value) return t('AiChat.Alert.EnableContinueFirst')
  if (armed.value) return t('AiChat.Ph.Continue')
  return t('AiChat.Ph.Guide')
})

// 启用继续对话：通知控制器把会话置回可对话状态并转发给执行该会话的 AiAgent
//（AiAgent 取出保留上下文的会话，随后第一条提示启动一轮人工续聊，不计入最大轮数）
//
// 2026-09-15：启用可能失败（节点重启/上下文已被 LRU 淘汰），此前本地直接把 armed 置 true、
// 只在 `.catch(()=>{})` 里吞掉 IPC 错误 —— 用户看到"已启用"，发消息却永远没反应。
// 现在订阅控制器同步应答（resumeAiTask）与 AiAgent 回执（resumeAiTaskAck）：
// 失败时回滚 armed 并给出原因。
const enableResume = (): void => {
  if (!props.sessionId) return
  armed.value = true
  window.api?.TcpSend('MainGui', 'resumeAiTask', '', '',
    JSON.stringify({ CommandA: 'resumeAiTask', Data: { sessionId: props.sessionId } }))?.catch((err: any) => {
      armed.value = false
      tcpBus.emitMsgTips(t('AiChat.Alert.EnableContinueFailed'), String(err), 2)
    })
}

// resumeAiTask 同步应答（控制器侧校验失败：会话无在线执行节点、状态异常等）
// 控制器回包 Data 形如 {code:500,reason:'no_online_agent',error:'...'}；成功时 code=200。
const onResumeResp = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'resumeAiTask') return
  const resp = unwrapResp(data)
  if (!resp || resp.code === 200) return
  armed.value = false
  tcpBus.emitMsgTips(t('AiChat.Alert.EnableContinueFailed'),
    resp.error || resp.reason || resp.message || t('AiChat.Alert.ControllerRejected'), 2)
}

// resumeAiTaskAck 节点回执（AiAgent → 控制器 → GUI）：Ok=false 表示节点侧拿不到会话上下文。
// 注（2026-09-17 核实）：控制器当前**只纠正库状态、不向 GUI 转发**该回执（见 dispatch/AiTaskPull.go
// 的 AiResumeAck），故这里是防御性保留——c2 守卫必须留在 ('resumeAiTaskAck')，否则解包修好后，
// 任何 Data 里带同名 sessionId 的无关帧都会误判成"续聊失败"。
const onResumeAck = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'resumeAiTaskAck') return
  const ack = unwrapResp(data)
  const sessionId = ack?.sessionId ?? ''
  if (!sessionId || sessionId !== props.sessionId) return
  if (ack?.ok) return
  armed.value = false
  tcpBus.emitMsgTips(t('AiChat.Alert.EnableContinueFailed'), ack?.reason || t('AiChat.Alert.ContextReleased'), 2)
}

// 会话重新跑起来（状态回到 running/queued）时清掉本地的"已启用"提示，避免误导
watch(() => props.status, (v) => {
  if (!ENDED_STATUS.includes((v || '').toLowerCase())) armed.value = false
})
// 沙盒权限（会话级）：默认值来自 AI 设置「默认沙盒模式」（agent.defaultSandbox），
// safe=安全模式 / full=完全访问 / unattended=无人值守默认 / readonly=只读模式
// 2026-09-11 原生 select 改自绘下拉（emoji 选项渲染丑 + 不可带图标/说明），
// PERM_OPTIONS 承载 图标文案+一行说明，选中即下发（语义与旧 select 完全一致）
type SandboxMode = 'safe' | 'full' | 'unattended' | 'readonly' | 'confirm'
const sandboxMode = ref<SandboxMode>('safe')
const permMenuOpen = ref(false)
// confirm=变更前确认（2026-12-27）：变更类动作前 AI 必须先用 propose_plan 给出多个方案（推荐的排第一）让用户选
const PERM_OPTIONS = computed<Array<{ value: SandboxMode; label: string; desc: string }>>(() => ([
  { value: 'safe', label: t('AiSet.Sandbox.Safe'), desc: t('AiSet.Sandbox.NeedConfirm') },
  { value: 'confirm', label: t('AiSet.Sandbox.Confirm'), desc: t('AiSet.Sandbox.ConfirmDesc') },
  { value: 'full', label: t('AiSet.Sandbox.Full'), desc: t('AiSet.Sandbox.AutoAllowLogged') },
  { value: 'unattended', label: t('AiSet.Sandbox.Unattended'), desc: t('AiSet.Sandbox.AutoByTask') },
  { value: 'readonly', label: t('AiSet.Sandbox.ReadOnly'), desc: t('AiSet.Sandbox.ReadOnlyOnly') },
]))
const permLabel = (m: string): string => PERM_OPTIONS.value.find(o => o.value === m)?.label || m
const permTitle = computed(() => PERM_OPTIONS.value.map(o => `${o.label}：${o.desc}`).join('\n'))

// 弹层定位（沙盒菜单 / 附件菜单共用）：向上弹出、左对齐触发按钮、贴边防溢出、最高不越过按钮上方空间
const popStyleFor = (el: HTMLElement | null, width: number, wantMaxH: number): Record<string, string> => {
  if (!el) return {}
  const r = el.getBoundingClientRect()
  let left = r.left
  if (left + width > window.innerWidth - 8) left = Math.max(8, window.innerWidth - width - 8)
  const maxH = Math.max(120, Math.min(wantMaxH, r.top - 12))
  return {
    position: 'fixed',
    left: left + 'px',
    bottom: (window.innerHeight - r.top + 6) + 'px',
    width: width + 'px',
    maxHeight: maxH + 'px',
    zIndex: '9999',
  }
}
const permTriggerRef = ref<HTMLElement | null>(null)
const permMenuStyle = ref<Record<string, string>>({})
const togglePermMenu = (): void => {
  permMenuOpen.value = !permMenuOpen.value
  attachMenuOpen.value = false
  if (permMenuOpen.value) permMenuStyle.value = popStyleFor(permTriggerRef.value, 268, 420)
}
const pickPerm = (m: SandboxMode): void => {
  sandboxMode.value = m
  permMenuOpen.value = false
  onSandboxChange()
}

// ===== 会话级模型切换（2026-09-05 v2：自绘二级级联菜单） =====
// 数据源：aiConfig.providerGroups（控制器 GetAiAgentConfig 下发）；selGroup/selModel '' = 默认。
// 切换只影响当前会话（aiSetModel 按 sessionId 转发 AiAgent，Session.EffectiveProvider 生效），
// 其它会话继续使用默认组+默认模型；切换任务时重置显示为默认。
const providerGroups = ref<any[]>([])
const selGroup = ref('')
const selModel = ref('')
const modelMenuOpen = ref(false)
const expandedGroup = ref('')
// prevSelection 切换前的选择（2026-09-15）：本地选中不等于生效，等 aiSetModelAck 回执，
// 失败时回滚到这里（见 onSetModelAck）。
const prevSelection = ref<{ group: string; model: string }>({ group: '', model: '' })

// 2026-09-11 模型菜单 Teleport 到 body + fixed 定位（修复被聊天会话事件流遮挡）：
// 打开时读触发按钮的 getBoundingClientRect 计算弹层位置——向上弹出（bottom = 视口高 - 按钮顶 + 6），
// 左对齐按钮；宽 260~340px 贴近右边缘时右对齐防溢出；模型多时菜单自身滚动（max-height 320）
const modelTriggerRef = ref<HTMLElement | null>(null)
const modelMenuStyle = ref<Record<string, string>>({})
const positionModelMenu = (): void => {
  const el = modelTriggerRef.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const width = 280
  let left = r.left
  if (left + width > window.innerWidth - 8) {
    left = Math.max(8, window.innerWidth - width - 8)
  }
  const maxH = Math.min(320, r.top - 12) // 弹层最高不越过按钮上方可用空间（减 12px 边距）
  modelMenuStyle.value = {
    position: 'fixed',
    left: left + 'px',
    bottom: (window.innerHeight - r.top + 6) + 'px',
    maxHeight: Math.max(160, maxH) + 'px',
    zIndex: '9999',
  }
}

// 触发按钮显示文案：未切换=「默认组 · 默认模型」；已切换=「组 · 模型（默认）」
const modelLabel = computed(() => {
  if (selGroup.value) {
    const g = providerGroups.value.find((x: any) => x.name === selGroup.value)
    if (g) {
      const m = (g.models || []).find((x: any) => x.name === selModel.value)
      return `${g.name} · ${selModel.value || '默认模型'}${m?.isDefault ? '（默认）' : ''}`
    }
  }
  return t('AiChat.Label.DefaultGroupModel')
})

const refreshProviders = (): void => {
  const cfg = getCachedAiConfig()
  providerGroups.value = Array.isArray(cfg?.providerGroups) ? cfg.providerGroups : []
  // 沙盒权限默认值跟随 AI 设置「默认沙盒模式」（2026-09-05），非法值回退安全模式
  const def = (cfg?.agent?.defaultSandbox || 'safe') as SandboxMode
  sandboxMode.value = (PERM_OPTIONS.value.some(o => o.value === def)) ? def : 'safe'
  selGroup.value = ''
  selModel.value = ''
  expandedGroup.value = ''
  modelMenuOpen.value = false
  permMenuOpen.value = false
}

const toggleModelMenu = (): void => {
  modelMenuOpen.value = !modelMenuOpen.value
  // 打开时默认展开当前选中的组（未选择则展开默认组）+ 重新定位弹层（Teleport fixed 坐标）
  if (modelMenuOpen.value) {
    const cur = providerGroups.value.find((g: any) => g.name === selGroup.value)
    const dg = providerGroups.value.find((g: any) => g.isDefault) || providerGroups.value[0]
    expandedGroup.value = cur?.name || dg?.name || ''
    positionModelMenu()
  }
}
const closeModelMenu = (): void => { modelMenuOpen.value = false }
const toggleGroup = (name: string): void => {
  expandedGroup.value = expandedGroup.value === name ? '' : name
}
// 选中组/模型：更新显示 + 关闭菜单 + 立即下发（仅本会话生效）
// 先记下切换前的选择：本地选中**不等于生效**，等 aiSetModelAck 回执确认；失败要回滚。
const pickModel = (group: string, model: string): void => {
  prevSelection.value = { group: selGroup.value, model: selModel.value }
  selGroup.value = group
  selModel.value = model
  modelMenuOpen.value = false
  sendModelSwitch()
}

// ===== 附件（2026-12-27 新增）=====
// 用户选择的文件 / 目录里的文件，暂存在这里，点发送时随提示一起发给控制器 → AiAgent。
// 文件内容由 Electron 主进程读取并以 base64 返回（见 eleMain/aiAttachments.ts）。
interface PendingAttachment { name: string; size: number; base64: string }
const attachments = ref<PendingAttachment[]>([])
const picking = ref(false)
const attachMenuOpen = ref(false)
const attachBtnRef = ref<HTMLElement | null>(null)
const attachMenuStyle = ref<Record<string, string>>({})
const toggleAttachMenu = (): void => {
  attachMenuOpen.value = !attachMenuOpen.value
  permMenuOpen.value = false
  if (attachMenuOpen.value) attachMenuStyle.value = popStyleFor(attachBtnRef.value, 250, 200)
}

// ===== 输入框高度（2026-12-27）：上边缘拖拽条调节，40~窗口 60% 之间，记忆到 localStorage =====
const INPUT_H_KEY = 'aiChat.inputHeight'
const inputH = ref(58)
try {
  const saved = Number(window.localStorage.getItem(INPUT_H_KEY))
  if (saved >= 40 && saved <= 1200) inputH.value = saved
} catch { /* 隐私模式等 localStorage 不可用时用默认值 */ }
const startResize = (e: MouseEvent): void => {
  const startY = e.clientY
  const startH = inputH.value
  const maxH = Math.max(120, Math.floor(window.innerHeight * 0.6))
  const onMove = (ev: MouseEvent) => {
    inputH.value = Math.min(maxH, Math.max(40, startH + (startY - ev.clientY)))
  }
  const onUp = () => {
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
    try { window.localStorage.setItem(INPUT_H_KEY, String(inputH.value)) } catch { /* 同上 */ }
  }
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
}

const fmtSize = (n: number): string => {
  if (n >= 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + ' MB'
  if (n >= 1024) return (n / 1024).toFixed(1) + ' KB'
  return n + ' B'
}

// 选择文件或目录：系统原生对话框在主进程弹出；取消不改动现有附件
const pickAttachments = async (kind: 'file' | 'folder' = 'file'): Promise<void> => {
  if (!props.sessionId || locked.value || picking.value) return
  attachMenuOpen.value = false
  picking.value = true
  try {
    const res = await window.api?.aiPickAttachments?.(t('AiChat.Attach.PickTitle'), kind)
    if (!res || !res.ok) {
      if (res?.error) tcpBus.emitMsgTips(t('AiChat.Attach.PickFailed'), String(res.error), 2)
      return
    }
    if (res.cancelled) return
    if (res.items?.length) attachments.value = attachments.value.concat(res.items)
    if (res.skipped > 0) {
      tcpBus.emitMsgTips(t('AiChat.Attach.Pick'), t('AiChat.Attach.Skipped', { n: res.skipped, file: 20, total: 60, count: 200 }), 1)
    }
    if (!res.items?.length && !res.skipped) tcpBus.emitMsgTips(t('AiChat.Attach.Pick'), t('AiChat.Attach.Nothing'), 1)
  } catch (err: any) {
    tcpBus.emitMsgTips(t('AiChat.Attach.PickFailed'), String(err), 2)
  } finally {
    picking.value = false
  }
}

// 发送引导提示（不在本地伪造气泡——用户消息由 AiAgent 的 user_hint 事件回显并落盘，
// 是"用户说过什么"的唯一来源，回放历史同样可见）
//
// 2026-09-15：此前只 `.catch(()=>{})` 吞掉 IPC 错误，而控制器侧的**投递失败**（会话无在线
// 执行节点等）走的是另一条 TCP 回包通道，GUI 从未订阅 → 用户发出消息后界面毫无反应，
// 也无从知道消息根本没送达（用户实测"发送消息不显示到会话过程、整个会话没有任何反应"）。
// 现在订阅控制器同步应答（command2=sendUserHint）：失败弹出原因，并把原文**还给输入框**——
// 否则用户打完一段引导语，投递失败后那段话就被清空丢失了。
const send = (): void => {
  const text = inputText.value.trim()
  const files = attachments.value.slice()
  // 带附件时允许不打字；纯文字时附件为空数组
  if ((!text && !files.length) || !props.sessionId || locked.value) return
  const sessionAtSend = props.sessionId
  inputText.value = ''
  attachments.value = []

  window.api?.TcpSend('MainGui', 'sendUserHint', '', '',
    JSON.stringify({ CommandA: 'sendUserHint', Data: { sessionId: sessionAtSend, hint: text, attachments: files } }))?.catch((err: any) => {
      // 仅当用户仍停留在同一会话时回填（已切走则不应把文本塞进另一个会话的输入框）
      if (props.sessionId === sessionAtSend && !inputText.value) inputText.value = text
      // 附件同样还给用户（否则选好的一批文件投递失败后就没了，得重选一遍）
      if (props.sessionId === sessionAtSend) attachments.value = files.concat(attachments.value)
      tcpBus.emitMsgTips(t('AiChat.Alert.SendFailedColon'), String(err), 2)
    })
}

// onHintResp 控制器对 sendUserHint 的同步应答：code!==200 表示未送达 AI
//（会话无在线执行节点 / 落库与转发均失败）。成功时 code=200 且带 sessionId。
const onHintResp = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'sendUserHint') return
  const resp = unwrapResp(data)
  if (!resp || resp.code === 200 || resp.code === undefined) return
  // 多会话并存：只提示属于当前会话的失败（控制器在失败回包里带 sessionId）
  if (resp.sessionId && resp.sessionId !== props.sessionId) return
  tcpBus.emitMsgTips(t('AiChat.Alert.GuideNotDelivered'),
    resp.error || resp.reason || resp.message || t('AiChat.Alert.DeliverFailed'), 2)
}

// 切换沙盒权限（控制器校验后转发给执行该会话的 AiAgent，运行中任务下一个工具调用即生效；
// 切换动作会以 info 事件出现在上方事件流中）
const onSandboxChange = (): void => {
  if (!props.sessionId || locked.value) return
  window.api?.TcpSend('MainGui', 'aiSandboxMode', '', '',
    JSON.stringify({ CommandA: 'aiSandboxMode', Data: { sessionId: props.sessionId, mode: sandboxMode.value } }))?.catch(() => {})
}

// ── 推理开关：显示思考过程（2026-09-16 新增，2026-09-17 修正）─────────────────
// 默认**开启**（用户要求）。语义：只控制"思考增量要不要推到界面"，
// 不影响模型推理与正式回答推送（AiAgent 侧 streamReasoningCB 的双重门控）。
//
// 状态放在模块级 `aiReasoningBus`（不是本组件私有）：**事件流（AiAgentPanel）也要读它**——
// 隐藏思考时事件流可能长时间没有任何新气泡，界面必须给出"模型推理中/已静默 Ns"的可见提示，
// 否则用户无法区分"AI 在思考"与"界面/链路卡死"（用户实测反馈）。
const reasoningOn = reasoningDisplayOn

// 切换并下发（AiAgent 侧会回一条 info 事件留痕，出现在上方事件流）。
// 2026-09-17：本地**乐观翻转**（点击即刻可见），失败才回滚——应答解包缺陷修好前，
// 每次点击都被"回滚"，表现为"点了没效果、看不出开还是关"。
const toggleReasoning = (): void => {
  if (!props.sessionId) return
  reasoningOn.value = !reasoningOn.value
  const on = reasoningOn.value
  window.api?.TcpSend('MainGui', 'aiReasoningMode', '', '',
    JSON.stringify({
      CommandA: 'aiReasoningMode',
      Data: { sessionId: props.sessionId, enabled: on },
    }))?.catch((err: any) => {
      reasoningOn.value = !reasoningOn.value // 回滚
      tcpBus.emitMsgTips(t('AiChat.Alert.ThinkingToggleNotDelivered'), String(err), 2)
    })
}

// 控制器同步应答（command2=aiReasoningMode）：失败说明未送达（如节点离线），
// 此时**回滚本地状态**——否则界面显示"已关闭"而实际仍在推送，属说谎。
const onReasoningResp = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'aiReasoningMode') return
  const resp = unwrapResp(data)
  const code = Number(resp?.code)
  if (code === 200) {
    // 成功也要给反馈：否则用户只有"图标变了"这一个线索，仍不确定是否真的下发成功。
    // level 1 = 状态栏普通日志；文案口径与 AiAgent 的事件留痕保持一致。
    tcpBus.emitMsgTips(reasoningOn.value
      ? t('AiChat.Alert.ThinkingOn')
      : t('AiChat.Alert.ThinkingOff'), reasoningOn.value
      ? t('AiChat.Hint.ReasoningLive')
      : '不再显示思考内容（模型仍在推理，不影响结果）', 1)
    return
  }
  reasoningOn.value = !reasoningOn.value // 回滚
  tcpBus.emitMsgTips(t('AiChat.Alert.ThinkingToggleNotDelivered'), resp?.error || resp?.reason || resp?.message || t('AiChat.Alert.DeliverFailed'), 2)
}

// 切换模型：立即下发 aiSetModel（pickModel 内部调用；**生效以 aiSetModelAck 回执为准**）
const sendModelSwitch = (): void => {
  if (!props.sessionId || locked.value) return
  window.api?.TcpSend('MainGui', 'aiSetModel', '', '',
    JSON.stringify({ CommandA: 'aiSetModel', Data: { sessionId: props.sessionId, providerName: selGroup.value, modelName: selModel.value } }))?.catch(() => {})
}

// 会话级模型切换回执（AiAgent → 控制器 → GUI，2026-09-15 新增）
// Ok=true：以回执里的真实组/模型为准刷新显示；Ok=false：回滚到切换前的选择并提示原因。
//
// 2026-09-17 修复：本函数原以 `(data)` 单参声明——tcpBus 回调实际传的是
// `(cmd1, cmd2, cmd3, cmd4, source, data)`，故它收到的一直是 **cmd1 字符串**，
// 回执永远解不出来（成功不刷新、失败不回滚）。现统一为六参签名 + unwrapResp 解包 + c2 守卫。
const onSetModelAck = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'aiSetModelAck') return
  const ack = unwrapResp(data)
  const sessionId = ack?.sessionId ?? ''
  if (!sessionId || sessionId !== props.sessionId) return
  if (ack?.ok) {
    if (ack.providerName) selGroup.value = ack.providerName
    if (ack.modelName) selModel.value = ack.modelName
    return
  }
  const reason = ack?.reason || t('AiChat.Alert.ModelSwitchFailed')
  // 回滚显示（否则用户以为已切换）
  selGroup.value = prevSelection.value.group
  selModel.value = prevSelection.value.model
  tcpBus.emitMsgTips(t('AiChat.Alert.ModelSwitchFailedColon'), reason, 2)
}

// aiSetModel 的同步应答（控制器侧失败：组/模型不存在、执行节点不在线）
// 控制器在转发前就返回错误时不会再有 ack，这里兜住同样的情况。
const onSetModelResp = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'aiSetModel') return
  const resp = unwrapResp(data)
  if (!resp || resp.ok === true) return
  const msg = resp.message || resp.reason || resp.error || t('AiChat.Alert.ModelSwitchRejected')
  selGroup.value = prevSelection.value.group
  selModel.value = prevSelection.value.model
  tcpBus.emitMsgTips(t('AiChat.Alert.ModelSwitchFailedColon'), msg, 2)
}

let unsubSetModel: null | (() => void) = null
// 2026-09-15 新增订阅：提示投递应答（sendUserHint）与启用续聊回执（resumeAiTask/resumeAiTaskAck）。
// 都要在卸载时取消，否则反复开关面板会累积监听器（同一失败被弹多次）。
let unsubList: Array<() => void> = []

// 切换任务时重置为默认（沙盒权限跟随设置页默认模式；会话级模型回默认组默认模型）
watch(() => props.sessionId, () => {
  armed.value = false // 切换会话：重置t('common.enabledState')本地状态
  statsOpen.value = false // 关闭统计弹层（数据属于上一个会话）
  // 推理开关按会话隔离：新会话回到服务端的默认值（开启）。
  // **不能沿用上一个会话的开关**——该状态由 AiAgent 的 Session 持有、随会话销毁，
  // 本地保留旧值会让界面显示与实际不一致（用户以为关了，新会话其实还在推）。
  reasoningOn.value = true
  refreshProviders()
})

onMounted(() => {
  refreshProviders()
  unsubSetModel = tcpBus.on('aiSetModelAck', onSetModelAck, false) || null
  unsubList = [
    tcpBus.on('aiSetModel', onSetModelResp, false),
    tcpBus.on('sendUserHint', onHintResp, false),
    tcpBus.on('resumeAiTask', onResumeResp, false),
    tcpBus.on('resumeAiTaskAck', onResumeAck, false),
    tcpBus.on('aiReasoningMode', onReasoningResp, false),
  ].filter((fn): fn is () => void => typeof fn === 'function')
})

onUnmounted(() => {
  if (unsubSetModel) unsubSetModel()
  unsubList.forEach((off) => off())
  unsubList = []
})
</script>

<style scoped>
.inline-chat-box {
  flex-shrink: 0;
  width: 100%;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 12px;
  border-top: 1px solid #e2e8f0;
  background: #f8fafc;
}
.inline-chat-box.is-disabled {
  opacity: 0.75;
}

/* 会话已结束：启用继续对话条（2026-09-14 新增） */
.inline-chat-resume {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border: 1px solid #fde68a;
  background: #fffbeb;
  border-radius: 6px;
  min-width: 0;
}
.ic-resume-btn {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  box-sizing: border-box;
  border: 1px solid #4a80f0;
  border-radius: 5px;
  padding: 0 10px;
  font-size: 11px;
  font-weight: 600;
  color: #fff;
  background: #4a80f0;
  cursor: pointer;
}
.ic-resume-btn:hover:not(:disabled) { background: #3b6de0; }
.ic-resume-btn:disabled { background: #cbd5e1; border-color: #cbd5e1; cursor: not-allowed; }
.ic-resume-tip {
  flex: 1;
  min-width: 0;
  font-size: 11px;
  color: #b45309;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ic-resume-on {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  color: #16a34a;
  min-width: 0;
}
.ic-resume-on svg { flex-shrink: 0; }
.ic-resume-on::after { content: ''; }

/* 输入框 */
.inline-chat-input {
  width: 100%;
  box-sizing: border-box;
  resize: none;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  padding: 6px 10px;
  font-size: 12px;
  font-family: inherit;
  line-height: 1.5;
  color: #1e293b;
  background: #ffffff;
}
.inline-chat-input:focus {
  outline: none;
  border-color: #4a80f0;
}
.inline-chat-input:disabled {
  background: #f1f5f9;
  color: #94a3b8;
  cursor: not-allowed;
}

/* 底部操作条 */
.inline-chat-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

/* 沙盒权限自绘下拉（2026-09-11：原生 select + emoji 改自绘，触发按钮带 SVG 图标） */
.ic-perm-select {
  position: relative;
  flex-shrink: 0;
  display: inline-block;
  width: auto;
  /* 2026-09-11 尺寸加固：显式固定高度 24px，防止内部 SVG 无尺寸/弹层参与布局时把容器撑大 */
  height: 24px !important;
  max-height: 24px;
  line-height: 1;
}
.ic-perm-trigger {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px !important;
  box-sizing: border-box;
  max-width: 148px;
  border: 1px solid #cbd5e1;
  border-radius: 5px;
  padding: 0 8px;
  font-size: 11px;
  color: #1e293b;
  background: #ffffff;
  cursor: pointer;
}
.ic-perm-trigger:hover:not(:disabled) { border-color: #4a80f0; }
.ic-perm-trigger:disabled { background: #f1f5f9; color: #94a3b8; cursor: not-allowed; }
.ic-perm-text {
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
/* 2026-09-11 尺寸修复：caret SVG 固定 10px（此前无 width/height，viewBox 24 撑满容器） */
.ic-perm-caret { flex-shrink: 0; width: 10px !important; height: 10px !important; color: #94a3b8; }
/* 每档权限专属配色（图标圆角小方块底） */
.ic-perm-ico {
  flex-shrink: 0;
  width: 18px; height: 18px;
  display: inline-flex; align-items: center; justify-content: center;
  border-radius: 4px;
}
.ic-perm-ico svg { width: 12px; height: 12px; }
.perm-safe       { background: #dcfce7; color: #16a34a; } /* 安全模式：绿盾牌 */
.perm-full       { background: #fef3c7; color: #b45309; } /* 完全访问：琥珀闪电 */
.perm-unattended { background: #e0ecff; color: #2563eb; } /* 无人值守：蓝机器人 */
.perm-readonly   { background: #f1f5f9; color: #64748b; } /* 只读模式：灰锁 */
.perm-confirm    { background: #ede9fe; color: #7c3aed; } /* 变更前确认：紫清单 */
/* 权限弹层（向上；Teleport 到 body，position/left/bottom/width/maxHeight/zIndex 由内联 style 注入） */
.ic-perm-menu {
  box-sizing: border-box;
  overflow: auto;
  background: #ffffff;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  box-shadow: 0 10px 28px rgba(15, 23, 42, 0.16);
  padding: 4px;
}
.ic-perm-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 4px;
  cursor: pointer;
}
.ic-perm-item:hover { background: #eef4ff; }
.ic-perm-item.selected { background: #e0e7ff; }
.ic-perm-item-text { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.ic-perm-item-name { font-size: 11px; font-weight: 600; color: #1e293b; }
.ic-perm-item-desc { font-size: 10px; color: #94a3b8; }
.ic-perm-check { flex-shrink: 0; width: 12px; height: 12px; color: #4a80f0; }

/* 任务名称：跟在权限选择之后，过长自动 ... 省略（悬浮 title 显示全名） */
.inline-chat-task {
  flex: 1;
  min-width: 0;
  font-size: 11px;
  color: #64748b;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  text-align: right;
}
.inline-chat-task.is-empty {
  color: #94a3b8;
}

/* ===== 自绘二级级联菜单（服务商组 → 模型，2026-09-05 v2）=====
   2026-09-11 菜单 Teleport 到 body + 内联 style fixed 定位（positionModelMenu 计算），
   类只保留视觉样式——原 absolute 定位会被聊天区上方事件流容器（层叠上下文）遮挡 */
.inline-chat-model {
  position: relative;
  flex-shrink: 0;
}
.inline-chat-model-trigger {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 190px;
  border: 1px solid #cbd5e1;
  border-radius: 5px;
  padding: 3px 8px;
  font-size: 11px;
  color: #1e293b;
  background: #ffffff;
  cursor: pointer;
}
.inline-chat-model-trigger:hover:not(:disabled) { border-color: #4a80f0; }
.inline-chat-model-trigger:disabled {
  background: #f1f5f9; color: #94a3b8; cursor: not-allowed;
}
.mm-trigger-ico { width: 12px; height: 12px; color: #4a80f0; flex-shrink: 0; }
.mm-trigger-text {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* 点击空白处关闭的透明遮罩 */
.mm-mask { position: fixed; inset: 0; z-index: 9998; }
/* 菜单（Teleport 到 body；position/left/bottom/maxHeight/zIndex 由内联 style 注入） */
.inline-chat-model-menu {
  min-width: 230px;
  max-width: 340px;
  overflow-y: auto;
  background: #ffffff;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  box-shadow: 0 10px 28px rgba(15, 23, 42, 0.16);
  padding: 4px;
}
.mm-reset {
  color: #4a80f0;
  border-bottom: 1px solid #f1f5f9;
  border-radius: 4px;
  margin-bottom: 2px;
  display: flex;
  align-items: center;
  gap: 6px;
}
.mm-reset:hover { background: #eef4ff; }
.mm-item-ico { width: 12px; height: 12px; color: #94a3b8; flex-shrink: 0; }
.mm-reset .mm-item-ico { color: #4a80f0; }
.mm-group-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 5px 8px;
  font-size: 11px;
  font-weight: 600;
  color: #475569;
  cursor: pointer;
  border-radius: 4px;
}
.mm-group-head:hover { background: #f1f5f9; }
.mm-caret { font-size: 9px; color: #94a3b8; }
.mm-item {
  padding: 5px 8px 5px 12px;
  font-size: 11px;
  color: #1e293b;
  cursor: pointer;
  border-radius: 4px;
  display: flex;
  align-items: center;
  gap: 6px;
}
.mm-item:hover { background: #eef4ff; }
.mm-item.selected { background: #e0e7ff; color: #4338ca; }
.mm-item.selected .mm-item-ico { color: #4338ca; }

/* ===== 会话统计按钮与弹层（2026-09-14 新增）===== */
.ic-stats { position: relative; flex-shrink: 0; }
.inline-chat-stats {
  flex-shrink: 0;
  width: 26px;
  height: 26px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid #cbd5e1;
  border-radius: 5px;
  background: #ffffff;
  color: #475569;
  cursor: pointer;
  padding: 0;
}
.inline-chat-stats:hover:not(:disabled) { border-color: #4a80f0; color: #4a80f0; }
.inline-chat-stats.active { background: #e0ecff; border-color: #4a80f0; color: #2563eb; }
.inline-chat-stats:disabled { background: #f1f5f9; color: #cbd5e1; cursor: not-allowed; }
/* 弹层（Teleport 到 body；position/left/bottom/maxHeight 由内联 style 注入） */
.ic-stats-panel {
  width: 380px;
  box-sizing: border-box;
  overflow-y: auto;
  background: #ffffff;
  border: 1px solid #cbd5e1;
  border-radius: 8px;
  box-shadow: 0 12px 32px rgba(15, 23, 42, 0.18);
  padding: 10px 12px 12px;
  font-size: 11px;
  color: #1e293b;
}
.ic-stats-head {
  display: flex; align-items: center; gap: 8px;
  padding-bottom: 8px; margin-bottom: 8px;
  border-bottom: 1px solid #f1f5f9;
}
.ic-stats-title { font-size: 12px; font-weight: 600; color: #0f172a; }
.ic-stats-model {
  flex: 1; min-width: 0; font-size: 10px; color: #64748b;
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
.ic-stats-refresh {
  flex-shrink: 0; width: 20px; height: 20px;
  display: inline-flex; align-items: center; justify-content: center;
  border: 1px solid #e2e8f0; border-radius: 4px; background: #fff;
  color: #64748b; cursor: pointer; padding: 0;
}
.ic-stats-refresh:hover { border-color: #4a80f0; color: #4a80f0; }
.ic-stats-empty { padding: 10px 0; color: #94a3b8; text-align: center; }
.ic-stat-row {
  display: flex; align-items: baseline; justify-content: space-between;
  gap: 8px; margin-top: 8px;
}
.ic-stat-label { color: #64748b; flex-shrink: 0; }
.ic-stat-val { color: #0f172a; text-align: right; }
.ic-stat-pct { font-style: normal; color: #4a80f0; font-weight: 600; margin-left: 4px; }
.ic-stat-dim { font-style: normal; color: #94a3b8; margin-left: 4px; }
.ic-stat-sub { margin-top: 3px; color: #94a3b8; font-size: 10px; line-height: 1.5; }
/* 进度条 */
.ic-bar {
  height: 6px; margin-top: 4px; border-radius: 3px;
  background: #f1f5f9; overflow: hidden;
}
.ic-bar > i { display: block; height: 100%; border-radius: 3px; transition: width 0.3s; }
/* 占用构成（堆叠条） */
.ic-compose {
  display: flex; height: 8px; margin-top: 4px;
  border-radius: 4px; overflow: hidden; background: #f1f5f9;
}
.ic-compose > i { display: block; height: 100%; }
.cmp-sys { background: #4a80f0; }
.cmp-skill { background: #8b5cf6; }
.cmp-hist { background: #22c55e; }
.cmp-rest { background: #e2e8f0; }
.ic-stat-legend {
  display: flex; flex-wrap: wrap; gap: 10px; margin-top: 5px;
  color: #64748b; font-size: 10px;
}
.ic-stat-legend i { display: inline-block; width: 8px; height: 8px; border-radius: 2px; margin-right: 3px; }
.lg-sys { background: #4a80f0; }
.lg-skill { background: #8b5cf6; }
.lg-hist { background: #22c55e; }
.lg-rest { background: #e2e8f0; }
/* 技能胶囊 */
.ic-skills { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
.ic-skill-chip {
  padding: 1px 6px; border-radius: 8px; font-size: 10px;
  background: #eef4ff; color: #2563eb; border: 1px solid #dbeafe;
}

/* 发送按钮：小图标（最右侧），不再使用大按钮 */
.inline-chat-send {
  flex-shrink: 0;
  width: 26px;
  height: 26px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid #4a80f0;
  border-radius: 5px;
  background: #4a80f0;
  color: #fff;
  cursor: pointer;
  padding: 0;
}
.inline-chat-send:hover:not(:disabled) {
  background: #3b6de0;
}
.inline-chat-send:disabled {
  background: #cbd5e1;
  border-color: #cbd5e1;
  cursor: not-allowed;
}

/* 附件（2026-12-27）：发送按钮左侧的回形针按钮 + 输入框上方的附件条 */
.inline-chat-attach {
  position: relative; flex-shrink: 0; width: 26px; height: 26px; padding: 0;
  display: inline-flex; align-items: center; justify-content: center;
  border: 1px solid #cbd5e1; border-radius: 5px; background: #fff; color: #475569; cursor: pointer;
  transition: border-color .15s ease, color .15s ease;
}
.inline-chat-attach:hover:not(:disabled) { border-color: #4a80f0; color: #4a80f0; }
.inline-chat-attach.active:not(:disabled) { border-color: #4a80f0; color: #4a80f0; background: #eef3ff; }
.inline-chat-attach:disabled { opacity: .5; cursor: not-allowed; }
.ic-attach-wrap { position: relative; flex-shrink: 0; display: inline-flex; }

/* 附件二级菜单（Teleport 到 body；定位由内联 style 注入，样式与沙盒菜单一致） */
.ic-attach-menu {
  box-sizing: border-box; overflow: auto; background: #fff;
  border: 1px solid #cbd5e1; border-radius: 6px; box-shadow: 0 10px 28px rgba(15, 23, 42, .16); padding: 4px;
}
.ic-attach-item {
  display: flex; align-items: center; gap: 8px; padding: 6px 8px; border-radius: 4px;
  color: #64748b; cursor: pointer;
}
.ic-attach-item:hover { background: #eef4ff; color: #4a80f0; }
.ic-attach-item-text { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.ic-attach-item-name { font-size: 12px; font-weight: 600; color: #1e293b; }
.ic-attach-item-desc { font-size: 10px; color: #94a3b8; }

/* 输入框高度调节条：贴在输入框上边缘的细条，悬停 / 拖动时高亮 */
.ic-resize {
  height: 7px; margin: 0 -2px -3px; cursor: ns-resize; flex-shrink: 0;
  display: flex; align-items: center; justify-content: center;
}
.ic-resize i { display: block; width: 36px; height: 3px; border-radius: 2px; background: #dbe3ef; transition: background .15s ease; }
.ic-resize:hover i, .ic-resize:active i { background: #4a80f0; }
.inline-chat-input { min-height: 40px; resize: none !important; overflow: auto; }
.ic-attach-count {
  position: absolute; top: -5px; right: -5px; min-width: 14px; height: 14px; padding: 0 3px;
  border-radius: 7px; background: #4a80f0; color: #fff; font-size: 10px; line-height: 14px; text-align: center;
}
.ic-attach-list {
  display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 6px; max-height: 76px; overflow: auto;
}
.ic-attach-chip {
  display: inline-flex; align-items: center; gap: 4px; max-width: 100%;
  padding: 2px 4px 2px 8px; border: 1px solid #dbe3ef; border-radius: 6px;
  background: #f5f8ff; color: #3b5bdb; font-size: 11px; line-height: 16px;
}
.ic-attach-chip svg { flex-shrink: 0; }
.ic-attach-name { max-width: 260px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ic-attach-x {
  flex-shrink: 0; width: 16px; height: 16px; padding: 0; border: none; border-radius: 4px;
  background: transparent; color: #8a94a6; font-size: 13px; line-height: 16px; cursor: pointer;
}
.ic-attach-x:hover:not(:disabled) { background: #e3e9f5; color: #dc2626; }

/* ── 推理开关（2026-09-16 新增，2026-09-17 改为"图标+状态文字"胶囊）─────────────
   用户反馈"看不出是开还是关"，故不再只靠颜色/斜线表达：
   开启=紫色高亮 +「思考 开」，关闭=置灰 + 红线斜线 +「思考 关」。 */
.inline-chat-reasoning {
  position: relative;
  flex-shrink: 0;
  height: 26px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0 8px;
  border: 1px solid #cbd5e1;
  border-radius: 5px;
  background: #f8fafc;
  color: #94a3b8;
  cursor: pointer;
  font-size: 11px;
  line-height: 1;
  transition: color .15s, background .15s, border-color .15s;
}
/* 开启态：紫色高亮（思考/推理语义与事件流里的思考气泡同色系） */
.inline-chat-reasoning.on {
  color: #7c3aed;
  border-color: #c4b5fd;
  background: #f5f3ff;
  font-weight: 600;
}
.inline-chat-reasoning.on:hover:not(:disabled) { background: #ede9fe; border-color: #a78bfa; }
/* 关闭态：置灰 + 加删除线文字（斜线由模板里的第二个 svg 叠加） */
.inline-chat-reasoning.off { color: #94a3b8; background: #f1f5f9; }
.inline-chat-reasoning.off:hover:not(:disabled) { background: #e2e8f0; color: #64748b; }
.inline-chat-reasoning.off .ic-reasoning-text { text-decoration: line-through; }
.inline-chat-reasoning:disabled { opacity: .5; cursor: not-allowed; }
.ic-reasoning-text { white-space: nowrap; }
.ic-reasoning-slash { position: absolute; left: 3px; top: 4px; color: #ef4444; pointer-events: none; }
</style>
