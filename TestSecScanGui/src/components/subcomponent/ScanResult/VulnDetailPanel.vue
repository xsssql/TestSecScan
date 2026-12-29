<!--文件名:VulnDetailPanel.vue-->
<template>
  <div class="vuln-detail-container">
    <!-- ===== 标签导航 ===== -->
    <nav class="detail-tabs">
      <button class="tab-btn" :class="{ active: !isSplitLayout && activeTab === 'description' }" @click="switchTab('description')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>
        <span>{{ $t('VulnDetail.Field.ProblemDescription') }}</span>
      </button>
      <button class="tab-btn" :class="{ active: !isSplitLayout && activeTab === 'plaintext' }" @click="switchTab('plaintext')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="4 7 4 4 20 4 20 7"/><line x1="9" y1="20" x2="15" y2="20"/><line x1="12" y1="4" x2="12" y2="20"/></svg>
        <span>{{ $t('VulnDetail.Label.PlainText') }}</span>
      </button>
      <button class="tab-btn" :class="{ active: !isSplitLayout && activeTab === 'request' }" @click="switchTab('request')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/></svg>
        <span>{{ $t('VulnDetail.Label.Request') }}</span>
      </button>
      <button class="tab-btn" :class="{ active: !isSplitLayout && activeTab === 'response' }" @click="switchTab('response')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 16 12 20 8 16"/><line x1="12" y1="4" x2="12" y2="20"/></svg>
        <span>{{ $t('VulnDetail.Label.Response') }}</span>
      </button>
      <!-- 2026-09-13 新增：AI 验证详情（把该漏洞 AI 验证会话的结论与完整报告绑定展示在此） -->
      <button class="tab-btn" :class="{ active: !isSplitLayout && activeTab === 'aiVerify' }" @click="switchTab('aiVerify')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 2a10 10 0 1 0 10 10"/><path d="M12 6v6l4 2"/><path d="M22 12h-4"/></svg>
        <span>{{ $t('VulnDetail.Field.AiVerifyDetail') }}</span>
        <!-- 圆点只表示"有 AI 会话 / 会话在跑"（不表达漏洞结论，结论看面板内的标签） -->
        <span v-if="aiVerifySessionId" class="tab-ai-dot" :class="aiVerifyDotClass" :title="aiVerifyDotTitle"></span>
      </button>

      <!-- 固定工具栏 -->
      <div class="tab-actions">
        <!-- 2026-09-10：「原始」按下生效的切换视图——显示未带任何 payload 的最初被动流量包，
             与带 Payload 数据包对比；再按一次恢复。与 Hex 同款按压选中效果 -->
        <button class="tab-btn tab-btn-small" :class="{ active: isOriginalPack }" :disabled="!canOriginalPack" @click="toggleOriginal" :title="isOriginalPack ? $t('VulnDetail.Action.ExitOriginalView') : $t('VulnDetail.Hint.OriginalPacket')">
          {{ $t('VulnDetail.Label.Original') }}
        </button>
        <button class="tab-btn tab-btn-small" :class="{ active: showHex }" @click="toggleHex" :title="$t('VulnDetail.Label.HexMode')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
          Hex
        </button>
        <!-- 渲染（2026-10-21）：与「新建Web任务 > 扫描URL」的渲染同口径——
             报文先走共享字符集链解码，再构建 iframe srcdoc；TCP/UDP 的 hex 原始数据不适用，按钮置灰 -->
        <button class="tab-btn tab-btn-small" :class="{ active: showRender }" :disabled="!canRenderPackets"
                @click="toggleRender" :title="renderToggleTitle">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="2" y="3" width="20" height="14" rx="2"/>
            <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
          </svg>
          {{ $t('common.render') }}
        </button>

        <!-- 上一个/下一个漏洞（2026-10-21）：与「上一个/下一个包」分开。
             只切换 selectedVulnerability/选中 URL，不改顶部 mainTab 与内部 activeTab。 -->
        <div class="vuln-nav-btns">
          <span class="vuln-nav-label">{{ $t('VulnDetail.Packet.VulnNavLabel') }}</span>
          <button class="tool-btn" :disabled="!canPrevVuln" @click="$emit('prev-vuln')" :title="$t('VulnDetail.Packet.PrevVuln')">
            <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="15 18 9 12 15 6"/></svg>
          </button>
          <span class="tool-counter">{{ vulnCounterText }}</span>
          <button class="tool-btn" :disabled="!canNextVuln" @click="$emit('next-vuln')" :title="$t('VulnDetail.Packet.NextVuln')">
            <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
          </button>
        </div>
        <span class="nav-divider"></span>

        <div v-if="isSplitLayout || activeTab === 'request' || activeTab === 'response'" class="nav-btns">
          <span class="pack-nav-label">{{ $t('VulnDetail.Packet.PackLabel') }}</span>
          <button class="tool-btn" @click="prevRequest" :disabled="navDisabled" :title="$t('common.prev')">
            <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="15 18 9 12 15 6"/></svg>
          </button>
          <span class="tool-counter">{{ packCounterText }}</span>
          <button class="tool-btn" @click="nextRequest" :disabled="navDisabled" :title="$t('common.next')">
            <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
          </button>
        </div>

        <button class="layout-toggle" :class="{ active: isSplitLayout }" @click="toggleSplit" :title="isSplitLayout ? $t('VulnDetail.Action.CloseSplitView') : $t('VulnDetail.Action.SplitView')">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="2" y="3" width="9" height="18" rx="1"/><rect x="13" y="3" width="9" height="18" rx="1"/>
          </svg>
        </button>
      </div>
    </nav>

    <!-- ===== 内容区域 ===== -->
    <div class="detail-content">
      <!-- ===== 单屏模式 =====
           ⚠ 条件必须排除 aiVerify（2026-09-16 修复"AI验证详情一片空白"）：
           「AI 验证详情」面板是**本 div 的兄弟节点**（不是子节点），两者 CSS 都是 `flex: 1`。
           此前本 div 只判 `!isSplitLayout`，切到 AI 验证页签时它仍然可见但内部所有页签都
           `v-show` 为假 → 渲染成一个占满一半高度的**空块**，把真正的 AI 内容挤到下半屏，
           用户看到的就是"上方一片空白"。 -->
      <div v-show="!isSplitLayout && activeTab !== 'aiVerify'" class="single-mode">
        <!-- 问题描述 -->
        <div v-show="activeTab === 'description'" class="desc-panel">
          <div v-if="selectedVulnerability" class="vuln-details">
            <!-- 漏洞标题行 -->
            <div class="vuln-header">
              <!-- 图标随漏洞等级变色（2026-10-16）：色板与等级徽章/下拉同源（getRankClass），
                   修复前恒为灰底灰图标 —— 一眼看不出这是严重还是低危 -->
              <div class="vuln-icon-wrapper" :class="getRankClass(selectedVulnerability.currentRank || selectedVulnerability.rank)">
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
                  <path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"/>
                </svg>
              </div>
              <h2 class="vuln-title">{{ selectedVulnerability.name }}</h2>
              <span v-if="selectedVulnerability.textsLive" class="vuln-live-tag"
                    :title="$t('ScanResult.Tag.LiveTemplateTip')">{{ $t('ScanResult.Tag.LiveTemplate') }}</span>
              <div v-if="!isEditingRank" class="vuln-rank-badge" :class="getRankClass(selectedVulnerability.currentRank || selectedVulnerability.rank)" @dblclick="$emit('start-edit-rank')" :title="$t('common.doubleClickLevel')">
                <span class="rank-dot"></span>
                {{ getRankLabel(selectedVulnerability.currentRank || selectedVulnerability.rank) }}
              </div>
              <select v-else v-model="selectedVulnerability.currentRank" @change="onRankSelectChange" @blur="endEditRank" ref="rankSelectRef" class="rank-select-dropdown" :class="getRankClass(selectedVulnerability.currentRank || selectedVulnerability.rank)">
                <option value="4">{{ $t('common.levelCritical') }}</option><option value="3">{{ $t('common.levelHighFull') }}</option><option value="2">{{ $t('common.levelMediumFull') }}</option><option value="1">{{ $t('common.levelLowFull') }}</option><option value="5">{{ $t('common.levelInfo') }}</option><option value="fixed">{{ $t('common.statusFixed') }}</option><option value="false">{{ $t('common.statusFalsePositive') }}</option><option value="ignore">{{ $t('VulnDetail.Action.IgnoreForever') }}</option>
              </select>
              <button class="history-btn" @click="$emit('show-history')" :title="$t('VulnDetail.Field.ModifyHistory')">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>
                <span>{{ $t('VulnDetail.Field.History') }}</span>
              </button>
              <button class="verify-btn" @click="$emit('verify-vuln')" :title="$t('VulnDetail.Action.ReRunPoc')" :disabled="verifyBusy">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 2v6h-6"/><path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M3 22v-6h6"/><path d="M21 12a9 9 0 0 1-15 6.7L3 16"/></svg>
                <span>{{ verifyBusy ? $t('VulnDetail.Status.Verifying') : $t('VulnDetail.Action.VerifyVuln') }}</span>
              </button>
              <!-- 发起 AI 验证（2026-11-01）：仅版本指纹类发现显示——该类结果由版本号区间判定、无实弹验证，
                   由 AI 渗透代理对目标做真实利用确认（实弹 POC 发现已有右键 AI 渗透分析入口，不重复） -->
              <button v-if="detectMethodLabel === $t('VulnDetail.DetectMethod.VersionFingerprint')" class="verify-btn ai-verify-btn" @click="$emit('ai-verify-vuln')" :title="$t('VulnDetail.Action.AiVerifyTip')">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9L12 3z"/><path d="M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9L19 15z"/></svg>
                <span>{{ $t('VulnDetail.Action.AiVerify') }}</span>
              </button>
              <!-- 复测闭环（2026-12-20）：只观测、留记录，不改漏洞状态 -->
              <button class="verify-btn retest-btn" @click="$emit('retest-vuln')" :title="$t('VulnDetail.Action.RetestTip')" :disabled="verifyBusy || retestBusy">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M9 11l3 3L22 4"/><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>
                <span>{{ retestBusy ? $t('VulnDetail.Status.Retesting') : $t('VulnDetail.Action.Retest') }}</span>
              </button>
              <button class="history-btn" @click="$emit('retest-history')" :title="$t('VulnDetail.Action.RetestHistoryTip')">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 3v5h5"/><path d="M3.05 13A9 9 0 1 0 6 5.3L3 8"/><path d="M12 7v5l4 2"/></svg>
                <span>{{ $t('VulnDetail.Action.RetestHistory') }}</span>
              </button>
            </div>

            <!-- 元信息（2026-10-16 改版）：**单一网格**承载全部字段，列与列上下对齐
                 （此前是两行独立 flex + 竖分隔线，各 item 宽度按内容走，行与行之间没有共享列轨道
                 ⇒ 第二行永远对不齐第一行的「漏洞URL/CVE/CVSS」，用户口径："最好和上面那行对齐"）。
                 字段分三行：目标与编号 / 模版与来源 / 检测配置与验证。 -->
            <div class="vuln-meta-bars">
              <div class="meta-item meta-item-url"><span class="meta-label">{{ $t('VulnDetail.Field.VulnUrl') }}</span><span class="meta-value" :title="selectedUrlData.url || ''">{{ selectedUrlData.url || 'N/A' }}</span></div>
              <div class="meta-item"><span class="meta-label">CVE</span><span class="meta-value">{{ selectedUrlData.cveId || 'N/A' }}</span></div>
              <div class="meta-item"><span class="meta-label">CVSS</span><span class="meta-value cvss-score" :class="getCvssClass(selectedUrlData.cvssScore)">{{ selectedUrlData.cvssScore || 'N/A' }}</span></div>
              <!-- 「漏洞编号」= POC 模板 ID（vuln-xxxxxx），与 VulnList 的「漏洞CVE编号」（common.vulnId）
                   不是一回事：早先这里复用了 common.vulnId，标签写成"CVE编号"却显示模板 ID，误导。
                   2026-11-07：CVE 漏洞库版本匹配类（vuln-cvelib）显示真实 CVE 编号（见 vulnNoText）。 -->
              <div class="meta-item"><span class="meta-label">{{ $t('VulnDetail.Field.VulnNo') }}</span><span class="meta-value">{{ vulnNoText || 'N/A' }}</span></div>

              <div class="meta-item"><span class="meta-label">{{ $t('VulnDetail.Field.PreVuln') }}</span><span class="meta-value">{{ selectedVulnerability.preVulnIde || $t('common.none') }}</span></div>
              <!-- 置信度：后端 0=未知（Go/WASM 模板未填、非模版来源）→ N/A；不再恒 N/A（映射缺失已修） -->
              <div class="meta-item"><span class="meta-label">{{ $t('common.confidence') }}</span><span class="meta-value">{{ confidenceText(selectedUrlData.confidence) }}</span></div>
              <div class="meta-item"><span class="meta-label">{{ $t('VulnDetail.Field.PocType') }}</span><span class="meta-value" :title="$t('VulnDetail.Hint.PocType')">{{ pocTypeLabel }}</span></div>
              <div class="meta-item"><span class="meta-label">{{ $t('VulnDetail.Field.Source') }}</span><span class="meta-value" :title="sourceTagTitle">{{ sourceTagLabel }}</span></div>

              <div class="meta-item"><span class="meta-label">{{ $t('VulnDetail.Field.TestDepth') }}</span><span class="meta-value" :title="$t('VulnDetail.Hint.TestDepth')">{{ testDepthText }}</span></div>
              <!-- 检测方式（2026-11-01）：real-poc/version-fingerprint（空值前端归一 real-poc） -->
              <div class="meta-item"><span class="meta-label">{{ $t('VulnDetail.Field.DetectMethod') }}</span><span class="meta-value" :title="$t('VulnDetail.Hint.DetectMethod')">{{ detectMethodLabel }}</span></div>
              <div class="meta-item"><span class="meta-label">{{ $t('VulnDetail.Field.PrivilegeVuln') }}</span><span class="meta-value" :title="$t('VulnDetail.Hint.PrivilegeVuln')">{{ privilegeVulnText }}</span></div>
              <div class="meta-item"><span class="meta-label">{{ $t('VulnDetail.Field.VerifyStatus') }}</span><span class="meta-value" :class="verifyTagClass" :title="verifyTagTip">{{ verifyText }}</span></div>
              <div class="meta-item meta-item-fp"><span class="meta-label">{{ $t('VulnDetail.Field.Fingerprint') }}</span><span class="meta-value" :title="selectedUrlData.fingerprint || ''">{{ selectedUrlData.fingerprint || 'N/A' }}</span></div>
            </div>

            <!-- 顶部证据区（命中内容高亮 → 判定规则）：与「纯文本」页同一组件，
                 打开漏洞详情即可看到"命中了什么、凭什么判定"，无需切页签 -->
            <VulnEvidencePanel :selected-vulnerability="selectedVulnerability" :selected-url-data="selectedUrlData" />

            <div class="detail-block">
              <div class="detail-block-header">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
                <span>{{ $t('VulnDetail.Field.AffectedProducts') }}</span>
              </div>
              <div class="detail-block-body">{{ selectedUrlData.affectedProduct || $t('common.noDataYet') }}</div>
            </div>

            <div class="detail-block">
              <div class="detail-block-header">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg>
                <span>{{ $t('VulnDetail.Field.ProblemDescription') }}</span>
              </div>
              <!-- SCA 依赖漏洞逐 CVE 卡片（2026-11-08 用户需求）：同一组件的全部 CVE 编号
                   （无 CVE 用漏洞库 ID）+ 严重度 + CVSS + 摘要 + 受影响/修复版本 + 链接，
                   结构化渲染优先；旧数据/手动推送无结构化明细时回退下方纯文本描述 -->
              <div v-if="scaCveList.length" class="sca-cve-list">
                <div v-for="(c, i) in scaCveList" :key="(c.cveId || c.vulnId || '') + i" class="sca-cve-card">
                  <div class="sca-cve-head">
                    <span class="sca-cve-id">{{ c.cveId || c.vulnId }}</span>
                    <span v-if="c.severity" class="sca-cve-sev" :class="scaSevClass(c.severity)">{{ c.severity }}</span>
                    <span v-if="c.cvss > 0" class="sca-cve-cvss">CVSS {{ c.cvss.toFixed(1) }}</span>
                    <a v-if="c.ref" :href="c.ref" target="_blank" rel="noopener noreferrer" class="sca-cve-ref">{{ $t('VulnDetail.ScaCve.Ref') }}</a>
                  </div>
                  <div v-if="c.summary" class="sca-cve-summary">{{ c.summary }}</div>
                  <div class="sca-cve-range">
                    <span v-if="c.fixed">{{ $t('VulnDetail.ScaCve.FixedIn') }} {{ c.fixed }}</span>
                    <span v-else-if="c.lastAffected">{{ $t('VulnDetail.ScaCve.AffectedUntil') }} {{ c.lastAffected }}</span>
                    <span v-else>{{ $t('VulnDetail.ScaCve.NoFixInfo') }}</span>
                  </div>
                </div>
              </div>
              <!-- renderMode（2026-09-25，外部工具插件上报携带）：html/md 渲染展示，其余纯文本 -->
              <div v-if="isHtmlDesc" class="detail-block-body detail-block-body-rich" v-html="selectedUrlData.issueDescription"></div>
              <div v-else-if="isMdDesc" class="detail-block-body detail-block-body-rich" v-html="renderedMdDesc"></div>
              <div v-else class="detail-block-body">{{ selectedUrlData.issueDescription || $t('common.noDataYet') }}</div>
            </div>

            <div class="detail-block detail-block-last">
              <div class="detail-block-header">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
                <span>{{ $t('common.fixAdvice') }}</span>
              </div>
              <!-- SCA 组件级推荐版本高亮（2026-11-08 用户需求）：多 CVE 版本汇聚结果
                   （"取各 CVE 修复版本最大值"），一次升到位，避免修一个 CVE 又撞另一个 -->
              <div v-if="scaFixVersion" class="sca-fix-version">
                <span class="sca-fix-version-label">{{ $t('VulnDetail.ScaCve.RecommendUpgrade') }}</span>
                <span class="sca-fix-version-value">{{ scaFixVersion }}</span>
              </div>
              <div class="detail-block-body">{{ selectedUrlData.fixRecommendation || $t('common.noDataYet') }}</div>
            </div>
          </div>
          <div v-else class="empty-state">
            <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="#cbd5e1" stroke-width="1.2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
            <p>{{ $t('VulnDetail.Empty.SelectVuln') }}</p>
          </div>
        </div>

        <!-- 纯文本 -->
        <div v-show="activeTab === 'plaintext'" class="plaintext-panel">
          <PlainTextViewer :selected-vulnerability="selectedVulnerability" :selected-url-data="selectedUrlData" />
        </div>

        <!-- 请求编辑器（单屏） -->
        <div v-show="activeTab === 'request'" class="editor-panel">
          <div class="packet-role-row">
            <span class="packet-role-no">{{ packCounterText }}</span>
            <span v-if="currentPacketOriginal && originalLoading" class="packet-role-hint">{{ $t('VulnDetail.Packet.LoadingOriginal') }}</span>
            <span v-else-if="currentPacketOriginal && originalUnavailable" class="packet-role-hint">{{ $t('VulnDetail.Packet.OriginalUnavailable') }}</span>
            <span v-if="currentPacketSmuggled" class="packet-role-chip smuggled" :title="$t('VulnDetail.Packet.SmuggledResponseTip')">{{ $t('VulnDetail.Packet.SmuggledResponse') }}</span>
            <!-- 请求报文编辑（2026-11-07，见 CLAUDE.md 3.1001）：仅第一个数据包可编辑——
                 「验证漏洞」重建目标流量包只读 Requests[0]（rebuildVerifyFlow），典型场景是
                 协议头 Cookie/Token 过期后手工换新再验证。保存落控制器 req_0.txt 并打
                 IsRequestModified 标记，随后的验证自动使用修改后的报文。 -->
            <span v-if="packIndex === 0 && !packetMissing && !currentPacketSmuggled && !showHex && !showRender && packetSourceMode !== 'verify'" class="req-edit-actions">
              <template v-if="!reqEditing">
                <button class="req-edit-btn" :title="$t('VulnDetail.Request.EditTip')" @click="beginReqEdit">
                  {{ $t('VulnDetail.Request.Edit') }}
                </button>
              </template>
              <template v-else>
                <button class="req-edit-btn primary" :disabled="reqSaving" @click="saveReqEdit">
                  {{ reqSaving ? $t('VulnDetail.Request.Saving') : $t('VulnDetail.Request.Save') }}
                </button>
                <button class="req-edit-btn" :disabled="reqSaving" @click="cancelReqEdit">
                  {{ $t('VulnDetail.Request.Cancel') }}
                </button>
              </template>
            </span>
          </div>
            <!-- 数据包视图切换（2026-11-07）：扫描原始包 ↔ 验证漏洞数据包（有验证包时才显示） -->
            <div v-if="verifyHasPackets" class="packet-source-row">
              <select class="packet-source-select"
                      :value="packetSourceMode"
                      :title="$t('VulnDetail.Packet.SourceTip')"
                      @change="setPacketSourceMode(($event.target as HTMLSelectElement).value as 'scan' | 'verify')">
                <option value="scan">{{ $t('VulnDetail.Packet.SourceScan') }}</option>
                <option value="verify">{{ $t('VulnDetail.Packet.SourceVerify') }}</option>
              </select>
            </div>
          <div v-if="packetMissing" class="packet-missing-hint">
            <span class="pmh-main">{{ $t('VulnDetail.Label.NoHttpPacket', { source: packetMissingSource }) }}</span>
            <span class="pmh-sub">{{ $t('VulnDetail.Empty.NoPacket') }}</span>
          </div>
          <!-- 被走私请求的响应（2026-12-26，见 CLAUDE.md 3.1147）：请求走私检测一次写入可能读回多个响应，
               多出来的响应没有对应的已发送请求——请求侧不给空白编辑器，直接说明来由，响应在「响应」页签。 -->
          <div v-else-if="currentPacketSmuggled" class="packet-missing-hint packet-smuggled-hint">
            <span class="pmh-main">{{ $t('VulnDetail.Packet.SmuggledNoRequest') }}</span>
            <span class="pmh-sub">{{ $t('VulnDetail.Packet.SmuggledResponseTip') }}</span>
          </div>
          <div v-show="!currentPacketSmuggled" class="editor-wrapper" @contextmenu.prevent.stop="openPktCtxMenu($event, 'req')">
            <PacketLoadingBar :loading="pktReqLoading" />
            <div v-show="!showHex && !showRender" class="editor-inner">
              <textarea ref="reqEditorSingle"></textarea>
            </div>
            <div v-show="showHex" class="editor-inner">
              <HexEditor ref="hexReqSingle" :rawBytes="requestBytes" style="height:100%;" @change="onHex1Change" />
            </div>
            <!-- 渲染预览（2026-10-21）：srcdoc 已是解码后的 HTML，iframe 沙箱与扫描URL 渲染一致 -->
            <div v-if="showRender && activeTab === 'request'" class="editor-inner">
              <div class="render-pane-inner">
                <iframe v-if="requestRenderHtml" :srcdoc="requestRenderHtml" class="render-pane-iframe"
                        sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation" />
                <div v-else class="render-pane-empty">
                  <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.2" opacity="0.35">
                    <rect x="2" y="3" width="20" height="14" rx="2"/>
                    <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
                  </svg>
                  <span>{{ $t('common.noContent') }}</span>
                </div>
              </div>
            </div>
          </div>
          <!-- TCP/UDP 协议提示（2026-09-16，用户要求：放在请求报文最底部） -->
          <div v-if="!packetMissing && isRawProtocol" class="proto-hex-hint">
            <span class="phh-tag">{{ protocolLabel }}</span>
            <span class="phh-main">以下为 {{ protocolLabel }} 对应的 POC 数据（Hex）</span>
            <span class="phh-sub">该漏洞由 {{ protocolLabel }} 协议 POC 验证，以上为实际发送的原始字节（Hex 编码）。切换「Hex」视图可查看字节结构。</span>
          </div>
        </div>

        <!-- 响应编辑器（单屏） -->
        <div v-show="activeTab === 'response'" class="editor-panel">
          <div class="packet-role-row">
            <span class="packet-role-no">{{ packCounterText }}</span>
            <span v-if="currentPacketOriginal && originalLoading" class="packet-role-hint">{{ $t('VulnDetail.Packet.LoadingOriginal') }}</span>
            <span v-else-if="currentPacketOriginal && originalUnavailable" class="packet-role-hint">{{ $t('VulnDetail.Packet.OriginalUnavailable') }}</span>
            <span v-if="currentPacketSmuggled" class="packet-role-chip smuggled" :title="$t('VulnDetail.Packet.SmuggledResponseTip')">{{ $t('VulnDetail.Packet.SmuggledResponse') }}</span>
          </div>
            <!-- 数据包视图切换（2026-11-07）：扫描原始包 ↔ 验证漏洞数据包（有验证包时才显示） -->
            <div v-if="verifyHasPackets" class="packet-source-row">
              <select class="packet-source-select"
                      :value="packetSourceMode"
                      :title="$t('VulnDetail.Packet.SourceTip')"
                      @change="setPacketSourceMode(($event.target as HTMLSelectElement).value as 'scan' | 'verify')">
                <option value="scan">{{ $t('VulnDetail.Packet.SourceScan') }}</option>
                <option value="verify">{{ $t('VulnDetail.Packet.SourceVerify') }}</option>
              </select>
            </div>
          <div v-if="packetMissing" class="packet-missing-hint">
            <span class="pmh-main">{{ $t('VulnDetail.Label.NoHttpPacket', { source: packetMissingSource }) }}</span>
            <span class="pmh-sub">{{ $t('VulnDetail.Empty.HowToVerifyCa') }}</span>
          </div>
          <div class="editor-wrapper" @contextmenu.prevent.stop="openPktCtxMenu($event, 'resp')">
            <PacketLoadingBar :loading="pktResLoading" />
            <div v-show="!showHex && !showRender" class="editor-inner">
              <textarea ref="respEditorSingle"></textarea>
            </div>
            <div v-show="showHex" class="editor-inner">
              <HexEditor ref="hexRespSingle" :rawBytes="responseBytes" style="height:100%;" @change="onHex2Change" />
            </div>
            <div v-if="showRender && activeTab === 'response'" class="editor-inner">
              <div class="render-pane-inner">
                <iframe v-if="responseRenderHtml" :srcdoc="responseRenderHtml" class="render-pane-iframe"
                        sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation" />
                <div v-else class="render-pane-empty">
                  <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.2" opacity="0.35">
                    <rect x="2" y="3" width="20" height="14" rx="2"/>
                    <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
                  </svg>
                  <span>{{ $t('common.noContent') }}</span>
                </div>
              </div>
            </div>
          </div>
          <!-- TCP/UDP 协议提示（响应侧同样为 hex，避免误读为 HTTP 报文） -->
          <div v-if="!packetMissing && isRawProtocol" class="proto-hex-hint">
            <span class="phh-tag">{{ protocolLabel }}</span>
            <span class="phh-main">以下为 {{ protocolLabel }} 对应的 POC 响应数据（Hex）</span>
            <span class="phh-sub">{{ $t('VulnDetail.Hint.RawBytes') }}</span>
          </div>
        </div>
      </div>

      <!-- ===== AI 验证详情（2026-09-13）=====
           绑定展示该漏洞 AI 验证会话的最终结论与完整报告：会话 ID 来自漏洞节点回写的
           aiVerifySessionId（控制器在 AI 会话终态时按 VulnHash 回写），详情经 GetAiTaskDetail 拉取。 -->
      <div v-show="!isSplitLayout && activeTab === 'aiVerify'" class="ai-verify-panel">
        <!-- 每漏洞专属报告（2026-09-16）：随漏洞一起上报，优先级高于会话详情。
             背景：审计链路的会话是**任务级**的（一次覆盖几百条发现），拿它当漏洞详情
             会导致"每个漏洞显示的都是一样的详情"（用户实测反馈）。 -->
        <div v-if="aiVerifyReport" class="aiv-body">
          <div class="aiv-toolbar">
            <span class="aiv-tag" :class="aiVerifyTagClass" :title="aiVerifyTagTitle">{{ aiVerifyTagText }}</span>
            <span class="aiv-session-title">{{ $t('VulnDetail.Section.VerifyRecords') }}</span>
            <span class="aiv-flex"></span>
            <span v-if="aiVerifySessionId" class="aiv-status" :title="$t('VulnDetail.Label.WholeTaskSessionPrefix') + aiVerifySessionId">{{ $t('VulnDetail.Label.SourceWholeTaskSession') }}</span>
          </div>
          <div class="aiv-report md-body" v-html="renderedVulnVerifyReport"></div>
        </div>

        <div v-else-if="!aiVerifySessionId" class="aiv-empty">
          <div class="aiv-empty-icon" aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"
                 stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 3.2l1.55 4.05L17.6 8.8l-4.05 1.55L12 14.4l-1.55-4.05L6.4 8.8l4.05-1.55L12 3.2z"/>
              <path d="M18.4 14.6l.72 1.88 1.88.72-1.88.72-.72 1.88-.72-1.88-1.88-.72 1.88-.72.72-1.88z"/>
            </svg>
          </div>
          <p class="aiv-empty-title">{{ $t('VulnDetail.Empty.NoVerifyRecord') }}</p>
          <p class="aiv-empty-sub">{{ $t('VulnDetail.Empty.HowToVerify') }}</p>
        </div>

        <div v-else class="aiv-body">
          <div class="aiv-toolbar">
            <span class="aiv-tag" :class="aiVerifyTagClass" :title="aiVerifyTagTitle">{{ aiVerifyTagText }}</span>
            <span v-if="aiVerifyDetail?.SessionTitle" class="aiv-session-title" :title="aiVerifyDetail.SessionTitle">{{ aiVerifyDetail.SessionTitle }}</span>
            <span class="aiv-flex"></span>
            <!-- 会话状态（这是"会话整体跑得怎么样"，与上面的漏洞结论是两回事，2026-09-16 明确区分） -->
            <span v-if="aiVerifyDetail?.Status" class="aiv-status" :title="$t('VulnDetail.Hint.SessionStatus')">{{ $t('VulnDetail.Label.SessionStatus') }}{{ aiVerifyStatusText }}</span>
            <span v-if="aiVerifyFromHistory" class="aiv-status aiv-src-history" :title="$t('VulnDetail.Hint.SessionFromFile')">{{ $t('VulnDetail.Field.HistoryFiles') }}</span>
            <button class="aiv-btn" :disabled="aiVerifyLoading" @click="loadAiVerifyDetail(true)">{{ $t('common.refresh') }}</button>
          </div>

          <div v-if="aiVerifyLoading" class="aiv-hint">{{ $t('VulnDetail.Loading.AiVerify') }}</div>
          <div v-else-if="!aiVerifyDetail" class="aiv-hint">{{ $t('VulnDetail.Empty.NoSessionDetail') }}</div>

          <template v-else>
            <div class="aiv-section">
              <div class="aiv-label">{{ $t('VulnDetail.Field.AiConclusion') }}</div>
              <div class="aiv-conclusion">{{ aiVerifyDetail.Conclusion || $t('VulnDetail.Label.NoAiConclusion') }}</div>
            </div>

            <div v-if="aiVerifyDetail.Evidence" class="aiv-section">
              <div class="aiv-label">{{ $t('VulnDetail.Field.KeyEvidence') }}</div>
              <div class="aiv-evidence">{{ aiVerifyDetail.Evidence }}</div>
            </div>

            <div class="aiv-meta">
              <span class="aiv-meta-item">{{ $t('VulnDetail.Field.Session') }} <code>{{ String(aiVerifySessionId).slice(0, 18) }}</code></span>
              <span v-if="aiVerifyDetail.TriggerType" class="aiv-meta-item">来源：{{ aiVerifyDetail.TriggerType }}</span>
              <span v-if="aiVerifyDetail.TokenUsage" class="aiv-meta-item">Token：{{ aiVerifyDetail.TokenUsage }}</span>
              <span v-if="aiVerifyDetail.FinishTime" class="aiv-meta-item">完成：{{ aiVerifyDetail.FinishTime }}</span>
            </div>

            <div class="aiv-section aiv-section-report">
              <div class="aiv-label">{{ $t('VulnDetail.Field.VerifyReport') }}</div>
              <div v-if="aiVerifyDetail.ReportMarkdown" class="aiv-report md-body" v-html="renderedReport"></div>
              <div v-else class="aiv-hint">{{ $t('VulnDetail.Empty.NoMarkdownReport') }}</div>
            </div>
          </template>
        </div>
      </div>

      <!-- ===== 分屏模式 ===== -->
      <div v-show="isSplitLayout" class="split-mode">
        <div class="editor-panel split-left">
          <div class="split-pane-header">
            <span>{{ $t('VulnDetail.Label.RequestEmoji') }}</span>
            <span class="packet-role-no">{{ packCounterText }}</span>
            <!-- 数据包视图切换（分屏侧；2026-11-07） -->
            <select v-if="verifyHasPackets" class="packet-source-select packet-source-split"
                    :value="packetSourceMode" :title="$t('VulnDetail.Packet.SourceTip')"
                    @change="setPacketSourceMode(($event.target as HTMLSelectElement).value as 'scan' | 'verify')">
              <option value="scan">{{ $t('VulnDetail.Packet.SourceScan') }}</option>
              <option value="verify">{{ $t('VulnDetail.Packet.SourceVerify') }}</option>
            </select>
          </div>
          <div class="editor-wrapper" @contextmenu.prevent.stop="openPktCtxMenu($event, 'req')">
            <PacketLoadingBar :loading="pktReqLoading" />
            <div v-show="!showHex && !showRender" class="editor-inner">
              <textarea ref="reqEditorSplit"></textarea>
            </div>
            <div v-show="showHex" class="editor-inner">
              <HexEditor ref="hexReqSplit" :rawBytes="requestBytes" style="height:100%;" @change="onHex1Change" />
            </div>
            <div v-if="showRender" class="editor-inner">
              <div class="render-pane-inner">
                <iframe v-if="requestRenderHtml" :srcdoc="requestRenderHtml" class="render-pane-iframe"
                        sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation" />
                <div v-else class="render-pane-empty">
                  <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.2" opacity="0.35">
                    <rect x="2" y="3" width="20" height="14" rx="2"/>
                    <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
                  </svg>
                  <span>{{ $t('common.noContent') }}</span>
                </div>
              </div>
            </div>
          </div>
          <!-- TCP/UDP 协议提示（分屏请求侧底部，与单屏同口径） -->
          <div v-if="!packetMissing && isRawProtocol" class="proto-hex-hint">
            <span class="phh-tag">{{ protocolLabel }}</span>
            <span class="phh-main">以下为 {{ protocolLabel }} 对应的 POC 数据（Hex）</span>
          </div>
          <div v-if="currentPacketSmuggled" class="packet-missing-hint packet-smuggled-hint">
            <span class="pmh-main">{{ $t('VulnDetail.Packet.SmuggledNoRequest') }}</span>
            <span class="pmh-sub">{{ $t('VulnDetail.Packet.SmuggledResponseTip') }}</span>
          </div>
        </div>

        <div class="vertical-divider" @mousedown.prevent="startHorizontalDrag"></div>

        <div class="editor-panel split-right">
          <div class="split-pane-header">
            <span>{{ $t('VulnDetail.Label.ResponseEmoji') }}</span>
            <span class="packet-role-no">{{ packCounterText }}</span>
          </div>
          <div class="editor-wrapper" @contextmenu.prevent.stop="openPktCtxMenu($event, 'resp')">
            <PacketLoadingBar :loading="pktResLoading" />
            <div v-show="!showHex && !showRender" class="editor-inner">
              <textarea ref="respEditorSplit"></textarea>
            </div>
            <div v-show="showHex" class="editor-inner">
              <HexEditor ref="hexRespSplit" :rawBytes="responseBytes" style="height:100%;" @change="onHex2Change" />
            </div>
            <div v-if="showRender" class="editor-inner">
              <div class="render-pane-inner">
                <iframe v-if="responseRenderHtml" :srcdoc="responseRenderHtml" class="render-pane-iframe"
                        sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation" />
                <div v-else class="render-pane-empty">
                  <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.2" opacity="0.35">
                    <rect x="2" y="3" width="20" height="14" rx="2"/>
                    <polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
                  </svg>
                  <span>{{ $t('common.noContent') }}</span>
                </div>
              </div>
            </div>
          </div>
          <!-- TCP/UDP 协议提示（分屏响应侧底部） -->
          <div v-if="!packetMissing && isRawProtocol" class="proto-hex-hint">
            <span class="phh-tag">{{ protocolLabel }}</span>
            <span class="phh-main">以下为 {{ protocolLabel }} 对应的 POC 响应数据（Hex）</span>
          </div>
        </div>
      </div>

      <!-- ===== 数据包序列（2026-10-21）：原始包 + 各轮 POC 包 =====
           用户口径：「上一个/下一个」只在本漏洞自己的包之间切换；判定包、原始包用胶囊标出，
           点击胶囊可直接跳到该包。多个判定包（多条规则命中不同响应）会各自带「判定包」标签。 -->
      <div v-show="isSplitLayout || activeTab === 'request' || activeTab === 'response'" class="packet-strip-bar">
        <span class="ps-label">{{ $t('VulnDetail.Packet.StripLabel') }}</span>
        <div class="pm-packets">
          <button v-for="p in packetSlots" :key="p.index" class="pm-pkt"
                  :class="{ active: p.index === packIndex, original: p.kind === 'original', judge: p.judge, smuggled: p.smuggled }"
                  :title="p.smuggled ? $t('VulnDetail.Packet.SmuggledResponseTip') : (p.kind === 'original' ? $t('VulnDetail.Packet.OriginalTip') : (p.judge ? $t('VulnDetail.Packet.JudgeTip') : $t('VulnDetail.Packet.StripTip')))"
                  @click="jumpToPacket(p.index)">
            <span class="pm-pkt-no">{{ p.index + 1 }}</span>
          </button>
        </div>
        <span v-if="originalLoading && hasOriginalSlot" class="ps-hint">{{ $t('VulnDetail.Packet.LoadingOriginal') }}</span>
      </div>

      <!-- ===== 数据包信息栏（2026-09-09）：请求用时 / 请求包长度 / 响应包长度 =====
           普通文档流位于编辑器下方（编辑器 flex:1 内部滚动，信息栏 flex-shrink:0），
           不会覆盖在数据包内容上；长数据包时内容在编辑器内滚动查看，信息栏始终完整可见。
           用途：时间盲注误报观察——注入包显著慢于基线（>2s）才为真命中，耗时明显偏高的包橙色提示。 -->
      <div v-show="isSplitLayout || activeTab === 'request' || activeTab === 'response'" class="packet-meta-bar">
        <div class="pm-chip pm-chip-time" :class="{ 'pm-chip-slow': currentPacketTimeMs >= 2000 }"
             :title="$t('VulnDetail.Hint.Elapsed')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>
          <span class="pm-label">{{ $t('VulnDetail.Field.RequestDuration') }}</span>
          <span class="pm-value">{{ currentPacketTimeMs > 0 ? currentPacketTimeMs + ' ms' : '—' }}</span>
        </div>
        <!-- 状态码（2026-11-28 状态栏统一补「状态」）：从当前包响应状态行解析；TCP/UDP 等非 HTTP 包不显示 -->
        <div v-if="currentPacketStatus" class="pm-chip" :title="$t('common.pktBarStatus')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/></svg>
          <span class="pm-label">{{ $t('common.pktBarStatus') }}</span>
          <span class="pm-value">{{ currentPacketStatus }}</span>
        </div>
        <!-- 本包本侧编码（2026-11-29）：点击徽章改这一侧解码编码（优先级高于「设置>页面编码」），
                     改完立即按新编码重解当前包；TCP/UDP 的 POC 数据是 hex 原文，不适用编码切换 -->
        <div v-if="!isRawProtocol" class="pm-chip pm-chip-charset" :title="$t('common.charsetTipRequest')">
          <span class="pm-label">{{ $t('common.charsetSideRequest') }}</span>
          <CharsetBadge :charset="''" :value="reqCharsetOverride" editable
                        :title="$t('common.charsetTipRequest')" @change="onPickReqCharset" />
        </div>
        <div v-if="!isRawProtocol" class="pm-chip pm-chip-charset" :title="$t('common.charsetTipResponse')">
          <span class="pm-label">{{ $t('common.charsetSideResponse') }}</span>
          <CharsetBadge :charset="''" :value="resCharsetOverride" editable
                        :title="$t('common.charsetTipResponse')" @change="onPickResCharset" />
        </div>
        <div class="pm-chip" :title="$t('VulnDetail.Field.RequestBytes')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="12" y1="19" x2="12" y2="5"/><polyline points="5 12 12 5 19 12"/></svg>
          <span class="pm-label">{{ $t('VulnDetail.Label.RequestPacket') }}</span>
          <span class="pm-value">{{ formatBytes(reqPacketBytes) }}</span>
        </div>
        <div class="pm-chip" :title="$t('VulnDetail.Field.ResponseBytes')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="12" y1="5" x2="12" y2="19"/><polyline points="19 12 12 19 5 12"/></svg>
          <span class="pm-label">{{ $t('VulnDetail.Label.ResponsePacket') }}</span>
          <!-- 当前包的判定角色（2026-10-21 用户口径）：只在「响应包」后面显示一次；
               原始包 → 「原始包」，判定包 → 「判定包」，普通 POC 包不显示胶囊。
               其它位置（导航栏/编辑器头/数据包条）不再重复显示。 -->
          <span v-if="currentPacketOriginal" class="packet-role-chip original" :title="$t('VulnDetail.Packet.OriginalTip')">{{ $t('VulnDetail.Packet.Original') }}</span>
          <span v-else-if="currentPacketJudge" class="packet-role-chip judge" :title="$t('VulnDetail.Packet.JudgeTip')">{{ $t('VulnDetail.Packet.Judge') }}</span>
          <span v-if="currentPacketSmuggled && currentPacketJudge" class="packet-role-chip smuggled" :title="$t('VulnDetail.Packet.SmuggledResponseTip')">{{ $t('VulnDetail.Packet.SmuggledResponse') }}</span>
          <span class="pm-value">{{ formatBytes(respPacketBytes) }}</span>
        </div>
        <div class="pm-flex"></div>
        <div class="pm-hint" :title="$t('VulnDetail.Hint.TimeBlindBasis')">
          {{ $t('VulnDetail.Hint.TimeBlind') }}
        </div>
      </div>
    </div>

    <!-- 请求报文右键菜单（3.538 发送到重放/爆破；3.567 补标准编辑动作）。
         响应侧同样挂：标准编辑动作作用于**当前那一侧**的编辑器（响应侧只读 ⇒ 撤销/剪切/粘贴置灰），
         而「发送到重放/爆破」仍按既有口径发**配对请求**。
         ★ fixed 定位 + 网络事件关菜单，与拦截/重放面板同款交互；
         ★ 容器必须 `@mousedown.prevent`：否则点菜单会先让 CodeMirror 失焦、选区消失。 -->
    <div v-if="pktCtx.show" v-ctx-fit ref="pktCtxMenuEl" class="vdp-ctx" :style="{ top: pktCtx.y + 'px', left: pktCtx.x + 'px' }" @mousedown.prevent @click.stop>
      <template v-for="it in pktCtxEditItems" :key="'ed-' + it.key">
        <div v-if="it.dividerBefore" class="vdp-ctx-sep"></div>
        <div class="vdp-ctx-item" :class="{ muted: it.disabled }" @click="pickPktCtxEditItem(it)">
          {{ it.label }}<span v-if="it.keys" class="vdp-ctx-key">{{ it.keys }}</span>
        </div>
      </template>
      <div class="vdp-ctx-sep"></div>
      <!-- 格式化 JSON / 还原（2026-11-07，用户需求：所有高亮数据包框右键统一提供） -->
      <div class="vdp-ctx-item" @click="pktCtxFormatJson">{{ $t('common.formatJson') }}</div>
      <div class="vdp-ctx-sep"></div>
      <div class="vdp-ctx-item" @click="pktCtxSendReplay">{{ $t('common.sendToReplay') }}</div>
      <div class="vdp-ctx-item" @click="pktCtxSendBrute">{{ $t('common.sendToBrute') }}</div>
      <div class="vdp-ctx-sep"></div>
      <div class="vdp-ctx-item muted" @click="pktCtx.show = false">{{ $t('common.cancel') }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { useHttpEditor } from '@/components/js/useHttpEditor'
import HexEditor from '@/components/js/HexEditor.vue'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import CharsetBadge from '@/components/common/CharsetBadge.vue'
import { usePacketSideLoading } from '@/components/js/utils/packetLoading'
import PlainTextViewer from './PlainTextViewer.vue'
// 顶部证据区（命中内容高亮 + 判定规则）：与「纯文本」页共用同一组件，避免两处渲染漂移
import VulnEvidencePanel from './VulnEvidencePanel.vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { eventBus } from '@/components/js/utils/eventBus'
import { sendPacketToBrute, textToBase64, isHttpsFromUrl, parseMethodFromRequest } from '@/components/js/utils/bruteSend'
import { $alert } from '@/components/js/utils/alert'
// 3.567：报文框标准编辑动作（撤销/剪切/复制/粘贴/全选）的唯一实现
import { formatPacketJsonText } from '@/components/js/utils/packetJsonFormat'
import { buildEditMenuItems, preparePacketContextMenu } from '@/components/js/utils/httpEditMenu.ts'
// 报文框右键「编码/解码」二级菜单（算法与「编码解码」模块同源；Ctrl+Z 可撤销）
import { attachPacketCodecRows, detachPacketCodecRows } from '@/components/js/utils/packetCodecMenu.ts'
import { pageEncoding, decodePacketB64 } from '@/components/js/utils/pageEncoding'
import { decodePacketInWorker } from '@/components/js/utils/packetCodecClient.ts'
// 渲染入口（2026-10-21）：与「新建Web任务 > 扫描URL」同一条链路——
// 报文必须先用 decodePacketTextSync 走字符集链解码，再交给 buildRenderHtmlFromText；
// 直接把 base64 交给构建器会整页乱码（见 htmlProcessor 头部说明与 tests/renderCharset.test.ts）。
import { buildRenderHtmlFromText } from '@/components/js/htmlProcessor'
import { decodePacketTextSync, splitHeaderText, b64ToBytes, bytesToB64 } from '@/components/js/utils/packetCharset'
import {
  normalizeProtocol,
  isRawProtocol as isRawProtocolFn,
  protocolLabel as protocolLabelFn,
  hexToBytes,
  packetByteLength as packetByteLengthFn,
  normalizeHttpResponseText,
} from '@/components/js/utils/packetProtocol'
import { renderMarkdown } from '@/components/js/utils/markdown'
// 漏洞级 AI 验证结论（2026-09-16）：短代码/中文别名归一化 + 文案词条，**不再用会话状态兜底**
import { useI18n } from 'vue-i18n'
import {
  pickAiVerifyTag,
  AI_VERIFY_TAG_CLASS,
  AI_VERIFY_TAG_I18N_KEY,
  AI_VERIFY_TAG_TIP_KEY,
  AI_VERIFY_TAG_NONE_TEXT_KEY,
  AI_VERIFY_TAG_NONE_TIP_KEY,
} from '@/components/js/utils/aiVerifyTag'
// 元信息第二行的枚举映射（测试深度取值 → 语言包键；与「新建漏洞」表单同词条）
import { JUDGE_DEPTH_LABEL_KEYS } from '@/components/js/utils/vulnJudge'
// 元信息的枚举文案（模版类型 / 发现来源 / 置信度展示口径）：纯函数 + 显式传 t
import { confidenceText, detectMethodText, pocTypeText, sourceTagText } from '@/components/js/utils/vulnMetaLabels'
// 数据包序列（原始包 + N 个 POC 包、判定包索引）的纯函数（2026-10-21）
import {
  buildPacketSlots,
  defaultPacketIndex,
  resolveJudgePocIndexes,
  clampPacketIndex,
  type PacketSlot,
} from '@/components/js/utils/vulnPacketNav.ts'

const { t } = useI18n()

// ── 问题描述渲染方式（2026-09-25，外部工具插件 RenderMode 字段：html/md/text，空=纯文本）──
const isHtmlDesc = computed(() => (props.selectedUrlData as any)?.renderMode === 'html')
const isMdDesc = computed(() => (props.selectedUrlData as any)?.renderMode === 'md')
const renderedMdDesc = computed(() => {
  const raw = (props.selectedUrlData as any)?.issueDescription || ''
  if (!raw || !isMdDesc.value) return ''
  try { return renderMarkdown(raw) } catch { return '' }
})

const props = defineProps<{
  selectedVulnerability: any
  selectedUrlData: any
  // 旧 URL 级导航入参（2026-10-21 起「上一个/下一个」只切本漏洞的数据包，
  // 不再切 URL；保留这三个 prop 仅为兼容父组件，组件内不再读取）
  currentRequestIndex: number
  totalRequests: number
  canNavigate: boolean
  isSplitLayout: boolean
  isEditingRank: boolean
  rankSelectRef: any
  activeTab: string
  verifyBusy: boolean // 是否正在执行漏洞验证（由父组件控制，验证期间按钮置灰）
  retestBusy: boolean // 是否正在执行漏洞复测（2026-12-20，由父组件控制）
  taskIde?: string    // 归属任务 ID（「原始」切换视图拉取原始被动流量包用，2026-09-10）
  // 当前是否处于「漏洞详情」顶部 Tab（v-show 隐藏时仍会跑 watcher，
  // 避免用户在任务详情里浏览树时后台为每条漏洞拉原始包）
  active?: boolean
  // 上一个/下一个漏洞（2026-10-21）：在结果树的漏洞序列里切换，不改变当前 tab
  canPrevVuln: boolean
  canNextVuln: boolean
  vulnIndex: number
  vulnTotal: number
}>()

// ── 元信息第二行（2026-10-16）：测试深度 / 特权漏洞 / 验证情况 / 匹配指纹 ──
//
// 前三个（不含验证情况）来自**模板属性**，由控制器读取扫描结果时实时回查模板库回填
// （见 CLAUDE.md 3.673 与 TestSecController/dispatch/VulnLiveTexts.go）：
// 模板已删除、或结果不是模板来源（AI 发现/外部工具）时取不到，显示 N/A 而不是编造值。

// 测试深度：模板当前配置（控制器的实时回填口径），未知取值显示原始标识符
const testDepthText = computed(() => {
  const depth = String((props.selectedUrlData as any)?.testDepth || '')
  if (!depth) return 'N/A'
  const key = JUDGE_DEPTH_LABEL_KEYS[depth]
  if (!key) return depth
  const text = t(key)
  return text === key ? depth : text
})

// 特权漏洞：1=走内置特权检测器（非 yaml 匹配规则判定）。模板属性缺失时无法区分
// "普通 POC" 与"取不到模板"，故用"本行有任一模板属性"作为已知判据。
const templateAttrsKnown = computed(() => {
  const d = (props.selectedUrlData || {}) as any
  return !!d.testDepth || !!d.fingerprint || Number(d.privilegeVuln) === 1
})
const privilegeVulnText = computed(() => {
  if (!templateAttrsKnown.value) return 'N/A'
  return Number((props.selectedUrlData as any)?.privilegeVuln) === 1 ? t('common.yes') : t('common.no')
})

// 验证情况：该 URL 实例的 AI 验证结论（无则显示"未单独验证"，**不回退 AI 会话状态**）
const verifyTag = computed(() =>
  pickAiVerifyTag((props.selectedUrlData as any)?.aiVerifyTag, (props.selectedVulnerability as any)?.aiVerifyTag),
)
const verifyText = computed(() => (verifyTag.value ? t(AI_VERIFY_TAG_I18N_KEY[verifyTag.value]) : t(AI_VERIFY_TAG_NONE_TEXT_KEY)))
const verifyTagClass = computed(() => (verifyTag.value ? AI_VERIFY_TAG_CLASS[verifyTag.value] : 'is-none'))
const verifyTagTip = computed(() => (verifyTag.value ? t(AI_VERIFY_TAG_TIP_KEY[verifyTag.value]) : t(AI_VERIFY_TAG_NONE_TIP_KEY)))

// 模版类型（yaml/go/wasm/插件）：控制器读取结果时按 VulnID 实时回查模板库回填（见 CLAUDE.md 3.676）；
// 取不到（模板已删除 / 非模板来源）显示 N/A。它也决定右键「编辑漏洞模版」跳到哪个编辑器。
const pocTypeLabel = computed(() => {
  const raw = String((props.selectedUrlData as any)?.pocType || '').trim()
  if (!raw) return 'N/A'
  return pocTypeText(raw, (k) => t(k))
})

// 发现来源（扫描节点 / AI代码审计POC / AI自动渗透）：短代码来自详情级或报文级 SourceTag
const sourceTagLabel = computed(() => sourceTagText((props.selectedUrlData as any)?.sourceTag, (k) => t(k)) || 'N/A')
// 来源的悬停说明：与树上的来源胶囊同一套提示词条
const sourceTagTitle = computed(() => {
  const code = String((props.selectedUrlData as any)?.sourceTag || '').trim()
  return code ? t('WebScanResult.SrcTagSourceTip', { tag: sourceTagLabel.value }) : ''
})

// 检测方式（2026-11-01）：real-poc/version-fingerprint（空值归一 real-poc）；
// 版本指纹类发现据此在标题行显示「发起 AI 验证」入口
const detectMethodLabel = computed(() => detectMethodText((props.selectedUrlData as any)?.detectMethod, (k) => t(k)))

// ── SCA 依赖漏洞的结构化明细（2026-11-08 用户需求）──
// scaCves：逐 CVE 卡片（控制器由 AiAuditFinding.ScaCvesJson 解析进漏洞 JsonText，非表列）；
// scaFixVersion：组件级推荐版本（多 CVE 汇聚，FixVersion ">=X"/">X" → 展示 ≥/> X）。
// 编号口径：CveId 为空时展示 VulnId（漏洞库主 ID），与后端 DisplayId 同语义。
const scaCveList = computed<any[]>(() => {
  const arr = (props.selectedUrlData as any)?.scaCves
  return Array.isArray(arr) ? arr : []
})
const scaFixVersion = computed<string>(() => {
  const raw = String((props.selectedUrlData as any)?.fixVersion || '').trim()
  if (!raw) return ''
  return raw.replace(/^>=/, '≥')
})
/** 严重度 → 徽章配色 class（与全局等级色板同系：严重红/高危橙/中危黄/低危蓝） */
const scaSevClass = (sev: string): string => {
  switch (String(sev || '')) {
    case '严重': return 'sca-sev-critical'
    case '高危': return 'sca-sev-high'
    case '中危': return 'sca-sev-medium'
    case '低危': return 'sca-sev-low'
    default: return 'sca-sev-unknown'
  }
}

// 「漏洞编号」展示值（2026-11-07）：CVE 漏洞库版本匹配类漏洞（VulnID=vuln-cvelib）显示
// **真实 CVE 编号**（如 CVE-2023-3823）——"vuln-cvelib" 是控制器 CVE 库匹配链路的伪模板
// 标识，对用户毫无意义且容易误读为模板 ID 缺失；该类漏洞的 CVE 编号在 URL 实例的 cveId 上。
const vulnNoText = computed(() => {
  const vulID = String(props.selectedVulnerability?.vulID || '').trim()
  if (vulID === 'vuln-cvelib') {
    return String((props.selectedUrlData as any)?.cveId || '').trim() || vulID
  }
  return vulID
})

const emit = defineEmits([
  'update:active-tab', 'update:is-split-layout',
  'start-edit-rank', 'rank-change', 'show-history',
  'verify-vuln', // 用户点击t('VulnDetail.Action.VerifyVuln')按钮，重新执行POC判断漏洞是否仍存在
  'ai-verify-vuln', // 用户点击「发起 AI 验证」按钮（2026-11-01，仅版本指纹类发现显示）
  'retest-vuln', // 用户点击「复测」按钮（2026-12-20）：重放 POC 只观测、留记录，不改漏洞状态
  'retest-history', // 用户点击「复测历史」按钮（2026-12-20）
  'prev-vuln', 'next-vuln', // 上一个/下一个漏洞（只刷新内容，不切 tab）
  'reload-detail' // 请求报文编辑保存成功后通知父组件强制重拉明细（2026-11-07）
])

// ── 请求报文编辑（2026-11-07，见 CLAUDE.md 3.1001）──────────────────────────
// 仅第一个数据包（packIndex===0）可编辑：「验证漏洞」重建目标流量包只读 Requests[0]。
// 典型场景：协议头 Cookie/Token 过期后手工换新再验证。保存走 SaveVulnRequestEdit，
// 控制器覆写数据包文件 req_0.txt 并打 IsRequestModified 标记。
const reqEditing = ref(false)
const reqSaving = ref(false)
let offReqEditResult: any = null
// 编辑前的原始报文（取消时还原编辑器内容）
let reqEditOriginal = ''

function beginReqEdit(): void {
  const inst: any = getCurrentReqEditor()
  if (!inst) return
  reqEditOriginal = String(inst.getValue?.() || '')
  if (inst.isReadonly?.value === true) inst.isReadonly.value = false
  reqEditing.value = true
  inst.getEditor?.()?.focus?.()
}

function cancelReqEdit(): void {
  const inst: any = getCurrentReqEditor()
  if (inst) {
    try { inst.setValue?.(reqEditOriginal) } catch { /* 编辑器已重建等场景忽略 */ }
    if (inst.isReadonly?.value === false) inst.isReadonly.value = true
  }
  reqEditing.value = false
}

function saveReqEdit(): void {
  const inst: any = getCurrentReqEditor()
  if (!inst || reqSaving.value) return
  const body = String(inst.getValue?.() || '')
  if (!body.trim()) {
    $alert.error(t('VulnDetail.Request.Edit'), t('VulnDetail.Request.EmptyBody'), 3000)
    return
  }
  const taskIde = String(props.taskIde || '')
  const vulnHash = String((props.selectedVulnerability as any)?.vulnHash || '')
  if (!taskIde || !vulnHash) {
    $alert.error(t('VulnDetail.Request.Edit'), t('VulnDetail.Request.MissingContext'), 3000)
    return
  }
  reqSaving.value = true
  window.api?.TcpSend('MainGui', 'SaveVulnRequestEdit', '', '', JSON.stringify({
    CommandA: 'SaveVulnRequestEdit',
    Data: { TaskIde: taskIde, VulnHash: vulnHash, RequestData: body },
  }))
}

function handleReqEditResult(_c1: any, c2: any, _c3: any, _c4: any, _src: any, data: any): void {
  if (c2 !== 'SaveVulnRequestEditResult') return
  const msg = tcpBus.parseData(data)
  if (!msg) return
  reqSaving.value = false
  const ok = !!msg.Data?.success
  if (ok) {
    // 退出编辑态并恢复只读；内容会在父组件强制重拉明细后刷新
    const inst: any = getCurrentReqEditor()
    if (inst?.isReadonly?.value === false) inst.isReadonly.value = true
    reqEditing.value = false
    $alert.success(t('VulnDetail.Request.Edit'), t('VulnDetail.Request.Saved'), 3000)
    emit('reload-detail')
  } else {
    $alert.error(t('VulnDetail.Request.Edit'), String(msg.Data?.error || t('VulnDetail.Request.SaveFailed')), 4000)
  }
}

const showHex = ref(false)
// 渲染视图（2026-10-21）：与 Hex 互斥——同一块报文区只显示一种视图（纯文本 / Hex / 渲染）
const showRender = ref(false)

// 单屏编辑器的 textarea ref
const reqEditorSingle = ref<any>(null)
const respEditorSingle = ref<any>(null)

// 分屏编辑器的 textarea ref
const reqEditorSplit = ref<any>(null)
const respEditorSplit = ref<any>(null)

const hexReqSingle = ref<any>(null)
const hexRespSingle = ref<any>(null)
const hexReqSplit = ref<any>(null)
const hexRespSplit = ref<any>(null)

// 编辑器实例
let editorReqSingle: any = null
let editorRespSingle: any = null
let editorReqSplit: any = null
let editorRespSplit: any = null

const requestText = ref<string>('')
const responseText = ref<string>('')
// 2026-12-06（用户报障同类问题：图片响应渲染成破图）：当前包装载时的**原始报文**（节点回传的 base64 字节）
// 与装载进编辑器的文本。渲染的图片分支取正文字节时不能用 requestText / responseText —— 编辑器的
// change 监听（见 setupEditorChangeListener）在装载的 setValue 时同样触发，会把这两个值改写成
// 「编辑器文本的 UTF-8 字节」，二进制包（图片等）从此不再是原始字节，按它拼出来的就是破图。
// 编辑器文本没被用户改过时，图片字节一律取这里的原始报文。
const packetRawLoaded = ref({ request: '', response: '' })
const packetTextLoaded = ref({ request: '', response: '' })
// 请求/响应各自装载状态（2026-10-21）：Worker 解码/分块插入期间在对应报文框上方显示细进度条
const { loading: pktReqLoading, begin: beginPktReqLoad } = usePacketSideLoading()
const { loading: pktResLoading, begin: beginPktResLoad } = usePacketSideLoading()

// Hex 视图字节来源：HTTP 报文按 base64/文本解码；TCP/UDP 的 POC 数据本身即 hex → 解码为真实字节
const requestBytes = computed(() => isRawProtocol.value ? hexToBytes(requestText.value) : textToBytes(requestText.value))
const responseBytes = computed(() => isRawProtocol.value ? hexToBytes(responseText.value) : textToBytes(responseText.value))

function textToBytes(text: string): Uint8Array {
  if (!text) return new Uint8Array(0)
  try {
    const binary = atob(text)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    return bytes
  } catch { return new Uint8Array(0) }
}

// 等级工具函数
const getRankClass = (rank: any) => {
  if (rank === 'ignore') return 'rank-ignore'
  if (rank === 'false') return 'rank-false'
  if (rank === 'fixed') return 'rank-fixed'
  return { 4: 'rank-critical', 3: 'rank-high', 2: 'rank-medium', 1: 'rank-low', 5: 'rank-info' }[rank] || 'rank-low'
}
const getRankLabel = (rank: any) => {
  if (rank === 'ignore') return t('Overview.Status.Ignored')
  if (rank === 'false') return t('common.statusFalsePositive')
  if (rank === 'fixed') return t('common.statusFixed')
  return { 4: t('common.levelCritical'), 3: t('common.levelHighFull'), 2: t('common.levelMediumFull'), 1: t('common.levelLowFull'), 5: t('common.levelInfo') }[rank] || t('common.levelLowFull')
}
const getCvssClass = (score: any) => {
  const s = parseFloat(score)
  if (isNaN(s)) return ''
  if (s >= 9) return 'score-critical'
  if (s >= 7) return 'score-high'
  if (s >= 4) return 'score-medium'
  return 'score-low'
}

// 获取当前使用的编辑器实例
const getCurrentReqEditor = () => props.isSplitLayout ? editorReqSplit : editorReqSingle
const getCurrentRespEditor = () => props.isSplitLayout ? editorRespSplit : editorRespSingle

// ============================================================
// 报文编辑器右键「发送到重放 / 发送到爆破列表」（3.538）
// 单屏/分屏的请求与响应四个编辑器都挂；**发送的永远是请求包**（重放/爆破都以请求为对象，
// 与拦截页签 3.523 的口径一致：在响应侧右键也是把配对请求发出去）。
// ============================================================
const pktCtx = ref({ show: false, x: 0, y: 0 })
/** 右键落在哪一侧（决定标准编辑动作作用于哪个编辑器） */
const pktCtxSide = ref<'req' | 'resp'>('req')

/** 标准编辑动作（撤销 剪切·复制·粘贴 全选，3.567）——命令实现全应用唯一一份 */
const pktCtxEditItems = computed<any[]>(() => {
  void pktCtx.value.show // 每次打开都重算实时选区/撤销栈（否则同一侧再次打开会读到上次缓存）
  const inst: any = pktCtxSide.value === 'resp' ? getCurrentRespEditor() : getCurrentReqEditor()
  const cm: any = inst?.getEditor?.() || null
  let canUndo = false
  try { canUndo = !!cm && cm.historySize().undo > 0 } catch { /* 读不到就当没有 */ }
  // 只读与否**取自编辑器自身**（useHttpEditor 暴露的 isReadonly），不靠调用方猜
  return buildEditMenuItems(cm, t, { readonly: !!inst?.isReadonly?.value, canUndo })
})

/** 点选标准编辑项：先关菜单再执行 */
function pickPktCtxEditItem(it: any): void {
  if (it.disabled) return
  pktCtx.value.show = false
  it.run()
}

// ── 编码/解码 二级菜单（2026-10-31）：菜单每次打开重建 DOM ⇒ 开时挂、关时拆 ──
const pktCtxMenuEl = ref<HTMLElement | null>(null)
watch(() => pktCtx.value.show, (show: boolean) => {
  if (!show) { detachPacketCodecRows(); return }
  nextTick(() => {
    if (!pktCtxMenuEl.value) return
    const inst = (): any => pktCtxSide.value === 'resp' ? getCurrentRespEditor() : getCurrentReqEditor()
    attachPacketCodecRows(pktCtxMenuEl.value, {
      getCm: () => inst()?.getEditor?.() || null,
      isEnabled: () => {
        const i: any = inst()
        const cm: any = i?.getEditor?.() || null
        return !!cm && !i?.isReadonly?.value && !!(cm.somethingSelected && cm.somethingSelected())
      },
      onPick: () => { pktCtx.value.show = false },
    })
  })
})

function openPktCtxMenu(e: MouseEvent, side: 'req' | 'resp' = 'req'): void {
  // 2026-12-17：已有选区保留（编码/解码/剪切/复制都作用于它）；无选区才把光标移到右键处
  const inst: any = side === 'resp' ? getCurrentRespEditor() : getCurrentReqEditor()
  preparePacketContextMenu(inst?.getEditor?.(), e)
  pktCtxSide.value = side
  pktCtx.value = { show: true, x: e.clientX, y: e.clientY }
  window.addEventListener('click', closePktCtxMenu, { once: true })
  window.addEventListener('contextmenu', closePktCtxMenu, { once: true })
}
function closePktCtxMenu(): void {
  pktCtx.value.show = false
  window.removeEventListener('click', closePktCtxMenu)
  window.removeEventListener('contextmenu', closePktCtxMenu)
}
onBeforeUnmount(closePktCtxMenu)

/** 格式化/还原 JSON（2026-11-07）：作用于右键所在侧编辑器（单屏/分屏各取对应实例），
 *  Header 原样保留只处理 Body；非 JSON 静默忽略（与重放模块一致） */
function pktCtxFormatJson(): void {
  pktCtx.value.show = false
  const inst: any = pktCtxSide.value === 'resp' ? getCurrentRespEditor() : getCurrentReqEditor()
  if (!inst?.getValue) return
  const r = formatPacketJsonText(inst.getValue() || '')
  if (!r) return
  inst.setValue(r.text)
}

/** 当前请求编辑器文本（空 → 提示并返回 ''）；响应侧右键也取它 —— 发送的永远是请求包 */
function pktCtxRequestText(): string {
  const text = String(getCurrentReqEditor()?.getValue() || '').trim()
  if (!text) $alert.warning(t('common.tip'), t('Replay.Alert.NothingToSend'))
  return text
}

/** 漏洞 URL 的真实连接地址（2026-12-03）：host[:port]，解析不出返回空串。
 *  发送到重放/爆破必须带上 —— 真实地址 ≠ 报文 Host 头时（扫描 URL 检出场景）它才是准的。 */
function realHostFromVulnUrl(): string {
  try {
    const u = new URL(String(props.selectedUrlData?.url || ''))
    return u.port ? `${u.hostname}:${u.port}` : u.hostname
  } catch { return '' }
}

/** 发送到重放模块：rawBase64 字节口径走 receivePacket 原始路径（与拦截页签同款载荷） */
function pktCtxSendReplay(): void {
  pktCtx.value.show = false
  const text = pktCtxRequestText()
  if (!text) return
  eventBus.emit('newTask:sendToReplayRaw', {
    Domain: realHostFromVulnUrl(),
    URL: props.selectedUrlData?.url || '',
    Method: parseMethodFromRequest(text) || 'GET',
    requestText: text,
    rawBase64: textToBase64(text),
  })
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签并选中新包（2026-10-31）
  $alert.success(t('NewWebTask.InterceptReplayTitle'), t('NewWebTask.InterceptReplaySent'), 2500)
}

/** 发送到爆破列表：落点由 App 仲裁（静态空步骤①吸收 / 空动态实例 / 新建动态页签） */
function pktCtxSendBrute(): void {
  pktCtx.value.show = false
  const text = pktCtxRequestText()
  if (!text) return
  sendPacketToBrute({
    requestText: text,
    rawBase64: textToBase64(text),
    isHttps: isHttpsFromUrl(props.selectedUrlData?.url || ''),
    // 真实连接地址（2026-12-03）：爆破侧按它初始化步骤连接地址（标签/下发 TargetHost）
    Domain: realHostFromVulnUrl(),
  })
  $alert.success(t('NewWebTask.InterceptBruteTitle'), t('NewWebTask.InterceptBruteSent'), 2500)
}

// ============================================================
// 数据包级导航（2026-10-21 重做）
// 一个漏洞（一个 URL）的包序列 = 1 个原始被动流量包（若可取到）+ N 个 POC 构建请求包。
// 「上一个/下一个」只在该序列内切换，不再回退去切上一个/下一个 URL/漏洞。
// ============================================================
const packIndex = ref(0)
// 原始包内容（base64 字节，与 requestDataList 的编码口径一致）
const originalPack = ref<{ requestB64: string, responseB64: string } | null>(null)
const originalLoading = ref(false)
const originalUnavailable = ref(false)
// 原始包缓存（key: taskIde|IdeTraffic）——同一原始包在切换漏洞/包之间复用，避免重复请求控制器
const originalPackCache = new Map<string, { requestB64: string, responseB64: string }>()

const pocReqList = computed<string[]>(() => {
  const d = props.selectedUrlData as any
  const list = (d?.requestDataList as string[]) || []
  if (list.length) return list
  // 旧数据/插件只给了拼接后的 requestData：当成单个 POC 包
  return d?.requestData ? [String(d.requestData)] : []
})
const pocRespList = computed<string[]>(() => {
  const d = props.selectedUrlData as any
  const list = (d?.responseDataList as string[]) || []
  if (list.length) return list
  return d?.responseData ? [String(d.responseData)] : []
})
const packetTimeList = computed<number[]>(() => ((props.selectedUrlData as any)?.packetTimeList as number[]) || [])
const pocProtocolList = computed<string[]>(() => ((props.selectedUrlData as any)?.protocolList as string[]) || [])

// ── 验证漏洞数据包（2026-11-07，用户需求）────────────────────────────────
// 最新一次「验证漏洞」实际收发的请求/响应（控制器 UpdateVulnVerifyResult 覆盖写入，
// 只保留最新一次）。下拉在「漏洞扫描原始包 / 验证漏洞数据包」间切换数据包视图；
// 验证数组为空时下拉隐藏（保持历史行为）。
const verifyPackets = computed<any[]>(() => ((props.selectedUrlData as any)?.verifyRequests as any[]) || [])
const verifyReqList = computed<string[]>(() => verifyPackets.value.map((r: any) => String(r?.RequestData || '')))
const verifyRespList = computed<string[]>(() => verifyPackets.value.map((r: any) => String(r?.ResponseData || '')))
const verifyProtocolList = computed<string[]>(() => verifyPackets.value.map((r: any) => String(r?.Protocol || '').toLowerCase()))
const verifyHasPackets = computed(() => {
  return verifyPackets.value.some((r: any) => String(r?.RequestData || '') || String(r?.ResponseData || ''))
})
const packetSourceMode = ref<'scan' | 'verify'>('scan')

// 原始包槽位：需要任务 ID +（原始流量包标识 或 漏洞 URL）。
// 2026-10-21：DomainID 可能缺失（实时敏感信息/手工添加的 URL）；此时控制器按漏洞 URL
// 的目录回溯同目录被动流量包，所以只要还有 URL 就保留槽位并发起请求。
const hasOriginalSlot = computed(() => {
  const d = props.selectedUrlData as any
  return !!(props.taskIde && (d?.domainId || d?.url))
})
const judgePocIndexes = computed<number[]>(() =>
  resolveJudgePocIndexes((props.selectedUrlData as any)?.matchEvidence, pocReqList.value.length),
)
const packetSlots = computed<PacketSlot[]>(() => {
  // 验证模式：只展示验证数据包序列（无原始被动包槽位、无判定规则标记）
  if (packetSourceMode.value === 'verify') {
    return buildPacketSlots({
      hasOriginal: false,
      originalRequest: '',
      originalResponse: '',
      requests: verifyReqList.value,
      responses: verifyRespList.value,
      protocols: verifyProtocolList.value,
      times: [],
      judgePocIndexes: [],
    })
  }
  return buildPacketSlots({
    hasOriginal: hasOriginalSlot.value,
    originalRequest: originalPack.value?.requestB64 || '',
    originalResponse: originalPack.value?.responseB64 || '',
    requests: pocReqList.value,
    responses: pocRespList.value,
    protocols: pocProtocolList.value,
    times: packetTimeList.value,
    judgePocIndexes: judgePocIndexes.value,
  })
})
const packetCount = computed(() => packetSlots.value.length)
const currentPacket = computed<PacketSlot | null>(() => {
  if (!packetCount.value) return null
  return packetSlots.value[clampPacketIndex(packIndex.value, packetCount.value)] || null
})
const currentPacketOriginal = computed(() => currentPacket.value?.kind === 'original')
const currentPacketJudge = computed(() => currentPacket.value?.judge === true)
// 被走私请求的响应（请求走私检测）：没有对应请求的独立响应条目
const currentPacketSmuggled = computed(() => currentPacket.value?.smuggled === true)
const packCounterText = computed(() => packetCount.value ? `${packIndex.value + 1}/${packetCount.value}` : '0/0')
// 漏洞序列计数（1 基展示；没有选中项时 0/0）
const vulnCounterText = computed(() => props.vulnTotal > 0
  ? `${Math.max(1, props.vulnIndex + 1)}/${props.vulnTotal}`
  : '0/0')
// 只在本漏洞自己的包序列里切换；没有可切换的包时禁用（不再回退到 URL/漏洞导航）
const navDisabled = computed(() => packetCount.value <= 1)
const canOriginalPack = computed(() => hasOriginalSlot.value)
const isOriginalPack = computed(() => currentPacketOriginal.value)
const currentPacketPending = computed(() => currentPacketOriginal.value && originalLoading.value)

// 无报文提示（2026-09-13）：AI/代码审计推送的漏洞在"尚未构建并发送 POC"时本来就没有数据包，
// 直接显示空编辑器会让人以为"上报丢了报文"。这里给出原因与获取报文的操作路径。
// 2026-10-21：改为按**当前包**判断；原始包加载中不算"缺报文"。
const packetMissing = computed(() => {
  if (!packetCount.value) return true
  const p = currentPacket.value
  if (!p) return true
  if (currentPacketPending.value) return false
  return !String(p.request || '').trim() && !String(p.response || '').trim()
})
const packetMissingSource = computed(() => {
  const tag = String((props.selectedUrlData as any)?.sourceTag || '')
  if (tag === 'ai-audit') return t('VulnDetail.Label.CaFinding')
  if (tag === 'ai-pentest') return t('VulnDetail.Label.AiPentestFinding')
  return t('VulnDetail.Label.ThisFinding')
})

// 协议识别与 hex 处理（2026-09-16）：纯逻辑在 utils/packetProtocol.ts（可单测），
// 组件内只做「当前数据包协议」的取值与展示联动。原始包恒按 HTTP 处理。
const currentProtocol = computed<string>(() => normalizeProtocol(currentPacket.value?.protocol || ''))
// 是否为原始协议（tcp/udp）：报文按 hex 处理，并在请求区底部显示协议提示条
const isRawProtocol = computed(() => isRawProtocolFn(currentProtocol.value))
// 协议显示名（提示条文案用）
const protocolLabel = computed(() => protocolLabelFn(currentProtocol.value))

// ============================================================
// 渲染视图（2026-10-21，与「新建Web任务 > 扫描URL」同口径）
// ============================================================
// TCP/UDP 的 POC 数据是 hex 原始字节，不是 HTTP 报文，没有可渲染的页面语义 → 按钮置灰
const canRenderPackets = computed(() => !isRawProtocol.value)
// 按钮提示：单屏跟随当前页签（请求体/响应体）；分屏两侧同时渲染，用通用文案
const renderToggleTitle = computed(() => {
  if (props.isSplitLayout) return t('common.render')
  return props.activeTab === 'response' ? t('common.renderResponseBody') : t('common.renderRequestBody')
})

// 报文所属域名（2026-11-11）：完整 URL 直接取 hostname；相对 URL 从请求头 Host 兜底。
// 用于全局域名编码表（同域其它报文声明过的 charset 作为无声明报文的兜底）。
const packetHost = computed(() => {
  const url = String((props.selectedUrlData as any)?.url || '')
  try { return new URL(url).hostname } catch { /* 相对 URL：下面用请求头 Host */ }
  const reqText = decodePacketTextSync(requestText.value)
  return /^Host:\s*([^\r\n:]+)/im.exec(splitHeaderText(reqText))?.[1]?.trim() || ''
})

// 渲染专用同步解码：优先级与编辑器/共享编码链一致
// （用户显式设置 > 本包协议头 charset > 本包 HTML meta > 域名表 > UTF-8）。
// 报文可能是 base64，也可能是节点直接拼好的原文——decodePacketTextSync 两种都兼容（非 base64 原样返回）。
const requestRenderText = computed(() => (isRawProtocol.value
  ? ''
  : decodePacketTextSync(requestText.value, { host: packetHost.value, side: 'request', charset: reqCharsetOverride.value })))
const responseRenderText = computed(() => (isRawProtocol.value
  ? ''
  : normalizeHttpResponseText(decodePacketTextSync(responseText.value, { host: packetHost.value, side: 'response', charset: resCharsetOverride.value }))))

// buildRenderHtmlFromText 通过 currentRow.value 取 URL/Domain/请求头/图片正文；
// 漏洞详情行只有 URL，故组装一个最小行对象（该函数约定传入 ref，内部读 .value）。
const renderRow = computed(() => {
  const url = String((props.selectedUrlData as any)?.url || '')
  const headers = splitHeaderText(requestRenderText.value)
  let domain = ''
  try { domain = new URL(url).origin } catch { /* 相对 URL：下面用请求头 Host 兜底 */ }
  if (!domain) {
    // 漏洞 URL 可能是路径形式；此时用请求头的 Host 作基址（协议由 joinUrl 按 x-forwarded-proto/scheme 推断）
    domain = /^Host:\s*([^\r\n]+)/im.exec(headers)?.[1]?.trim() || ''
  }
  return {
    URL: url,
    Domain: domain,
    RequestHeadersRaw: headers,
    // 2026-12-06：改成 getter —— 只在构建器真的走到图片分支时才求值（要读一遍编辑器文本做比较）。
    // 字节来源见 imageBodyBase64：编辑器文本被用户改过 → 当前的 requestText / responseText；没改过 → 装载时的原始报文。
    get RequestBody() { return imageBodyBase64('request') },
    get ResponseBody() { return imageBodyBase64('response') },
  }
})

/** CodeMirror 会把 CRLF / CR 归一成 LF：比较编辑器文本前先统一换行 */
function samePacketText(a: string, b: string): boolean {
  return a === b || a.replace(/\r\n?/g, '\n') === b.replace(/\r\n?/g, '\n')
}

/** 当前编辑器里的文本与装载时一致（用户没改过）；装载文本为空 / 读不到编辑器一律按「改过」处理 */
function editorTextUnedited(side: 'request' | 'response'): boolean {
  const loaded = packetTextLoaded.value[side]
  if (!loaded) return false
  const editor = side === 'request' ? getCurrentReqEditor() : getCurrentRespEditor()
  try {
    const cur: string = editor?.getValue?.() || ''
    return samePacketText(cur, loaded)
  } catch (e) {
    console.warn('[漏洞详情] 读取编辑器文本失败，图片字节按「用户已编辑」口径取当前报文', e)
    return false
  }
}

/**
 * 渲染图片分支的正文 base64（2026-12-06）：
 *   编辑器文本没被用户改过 → 装载时的**原始报文**（字节原样，图片能正常显示）；
 *   改过 → 当前的 requestText / responseText（与「渲染当前显示的这一份」一致）。
 */
function imageBodyBase64(side: 'request' | 'response'): string {
  const raw = packetRawLoaded.value[side]
  if (raw && editorTextUnedited(side)) return packetBodyBase64(raw)
  return packetBodyBase64(side === 'request' ? requestText.value : responseText.value)
}

// 报文正文 → base64（图片分支的 data URI 用）：按原始字节定位头/体分隔空行，正文原样编码。
// 报文可能是 base64，也可能是原文；两种都先还原为真实字节再切分。
function packetBodyBase64(raw: string): string {
  if (!raw) return ''
  // 2026-12-06：非 base64 的原文若已含替换符（节点文本通道丢了字节），不再按 UTF-8 重编码冒充原始字节
  // （拼出来是破图）：返回空串，让构建器按「已解码文本」判定并给出明确提示。
  const bytes = b64ToBytes(raw) || (raw.includes('\uFFFD') ? null : new TextEncoder().encode(raw))
  if (!bytes) return ''
  let sepIdx = -1
  let sepLen = 4
  for (let i = 0; i < bytes.length - 3; i++) {
    if (bytes[i] === 13 && bytes[i + 1] === 10 && bytes[i + 2] === 13 && bytes[i + 3] === 10) { sepIdx = i; break }
  }
  if (sepIdx === -1) {
    for (let i = 0; i < bytes.length - 1; i++) {
      if (bytes[i] === 10 && bytes[i + 1] === 10) { sepIdx = i; sepLen = 2; break }
    }
  }
  if (sepIdx === -1) return ''
  return bytesToB64(bytes.subarray(sepIdx + sepLen))
}

const requestRenderHtml = computed(() => (requestRenderText.value
  ? buildRenderHtmlFromText(requestRenderText.value, 0, renderRow)
  : ''))
const responseRenderHtml = computed(() => (responseRenderText.value
  ? buildRenderHtmlFromText(responseRenderText.value, 1, renderRow)
  : ''))

// ============================================================
// 数据包信息栏（2026-09-09）：请求用时 / 请求包长度 / 响应包长度
// 请求用时来自漏洞明细 Requests[].TimeMs（扫描节点测量，0=未知），
// 与 requestDataList 按索引对应；包长度按当前显示的数据包原始字节计算。
// ============================================================
// 当前数据包的请求耗时（跟随合并后的包序列；原始包没有耗时）
const currentPacketTimeMs = computed<number>(() => currentPacket.value?.timeMs || 0)
// 当前数据包的 HTTP 状态 + 原因短语（2026-11-28 状态栏统一补「状态」）：
// 从响应报文首行解析（"HTTP/1.1 200 OK" → "200 OK"）；TCP/UDP 等非 HTTP 包解析不出 → 不显示
const currentPacketStatus = computed<string>(() => {
  const m = /^HTTP\/[\d.]+\s+(\d{3})(?:\s+([^\r\n]*))?/i.exec((responseText.value || '').trimStart())
  if (!m) return ''
  return m[2] && m[2].trim() ? `${m[1]} ${m[2].trim()}` : m[1]
})
// ── 本包本侧显式编码（2026-11-29）：与扫描URL/重放同口径，非 Auto 时优先级最高；
//    改完立即按新编码重解当前包。TCP/UDP 的 hex 原文不适用（徽章不显示）。
const reqCharsetOverride = ref<string>('Auto')
const resCharsetOverride = ref<string>('Auto')
function onPickReqCharset(v: string): void {
  reqCharsetOverride.value = v || 'Auto'
  void loadRequestContent()
}
function onPickResCharset(v: string): void {
  resCharsetOverride.value = v || 'Auto'
  void loadResponseContent()
}
// 切包（原始包 ↔ POC 包）时回到 Auto 跟随自动链
watch(currentPacket, () => {
  reqCharsetOverride.value = 'Auto'
  resCharsetOverride.value = 'Auto'
})
// 数据包原始字节长度：TCP/UDP 的 hex 按解码后字节计；Base64 报文解码后按字节计；原始文本按 UTF-8 字节计
const packetByteLength = (raw: string): number => packetByteLengthFn(raw, currentProtocol.value)
const reqPacketBytes = computed(() => packetByteLength(requestText.value))
const respPacketBytes = computed(() => packetByteLength(responseText.value))
// 字节长度格式化（B / KB / MB，空数据显示 —）
const formatBytes = (n: number): string => {
  if (!n || n <= 0) return '—'
  if (n < 1024) return n + ' B'
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB'
  return (n / 1024 / 1024).toFixed(2) + ' MB'
}

// 命中内容金黄高亮（敏感信息/应用错误等）：在 CodeMirror 内对每个命中关键字做 markText
const applySensitiveHighlight = (cm: any, keywords: string[]) => {
  if (!cm || !keywords || keywords.length === 0) return
  const doc = cm.getDoc ? cm.getDoc() : cm
  const text: string = doc.getValue() || ''
  if (!text) return
  for (const kw of keywords) {
    const k = (kw || '').toString()
    if (!k) continue
    let idx = 0
    while ((idx = text.indexOf(k, idx)) !== -1) {
      const from = doc.posFromIndex(idx)
      const to = doc.posFromIndex(idx + k.length)
      // 金黄色高亮（css 内联，避免 scoped 样式对 CodeMirror 动态元素失效）
      doc.markText(from, to, { className: 'sensitive-hit-gold', css: 'background:#ffd900;color:#713f12;border-radius:2px;' })
      idx += k.length
    }
  }
}

// 加载内容到编辑器（2026-10-21：统一按合并后的包序列取当前包）
const loadRequestContent = async () => {
  if (!props.selectedUrlData) return
  // 解码/分块插入期间在请求框上方显示「正在加载中…」
  const done = beginPktReqLoad()
  try {
    const raw: string = currentPacket.value?.request || ''
    requestText.value = raw
    packetRawLoaded.value.request = raw
    packetTextLoaded.value.request = ''
    // 2026-09-10：按全局页面编码解码（网站为 GBK 而自动识别失败时，设置 GBK 即正常显示）
    // 2026-09-16：TCP/UDP 的 POC 数据是 hex 文本（非字节流的编码表示），原样展示——
    // 走 decodePacketB64 会被误当 base64 解码成乱码，用户也无法直接复制 payload。
    const decoded = isRawProtocol.value ? raw : await decodeDisplayText(raw, 'request')

    const setAndHighlight = async (editor: any, textareaRef: any) => {
      if (!editor) return
      if (decoded.length > 2 * 1024 * 1024) await editor.setValueProgressive?.(decoded)
      else editor.setValue(decoded)
      const cm = textareaRef?.value?.nextElementSibling?.CodeMirror
      if (cm) {
        nextTick(() => {
          const currentText = cm.getValue() || ''
          if (!currentText || currentText.length > HIGHLIGHT_MAX_BYTES) return
          batchHighlight(cm, () => {
            const marks = cm.getAllMarks?.() || []
            marks.forEach((m: any) => m.clear())
            applyHttpMethodHighlight(cm, currentText)
            applyJsonHighlight(cm, currentText)
            // 命中内容金黄高亮（敏感信息/应用错误命中的关键字与值）
            applySensitiveHighlight(cm, (props.selectedUrlData as any)?.sensitiveKeywords)
          })
        })
      }
    }

    await setAndHighlight(editorReqSingle, reqEditorSingle)
    await setAndHighlight(editorReqSplit, reqEditorSplit)
    packetTextLoaded.value.request = decoded
  } finally {
    done()
  }
}

const loadResponseContent = async () => {
  if (!props.selectedUrlData) return
  // 解码/分块插入期间在响应框上方显示「正在加载中…」
  const done = beginPktResLoad()
  try {
    const raw: string = currentPacket.value?.response || ''
    responseText.value = raw
    packetRawLoaded.value.response = raw
    packetTextLoaded.value.response = ''
    // 2026-09-16：TCP/UDP 响应同为 hex 原始数据，与请求一致原样展示（见 loadRequestContent 说明）
    // 2026-10-20：HTTP 响应展示前规范化状态行后的多余空行（兜住节点旧版本入库的数据，见 CLAUDE.md 3.704）
    const decoded = isRawProtocol.value ? raw : normalizeHttpResponseText(await decodeDisplayText(raw, 'response'))

    const setAndHighlight = async (editor: any, textareaRef: any) => {
      if (!editor) return
      if (decoded.length > 2 * 1024 * 1024) await editor.setValueProgressive?.(decoded)
      else editor.setValue(decoded)
      const cm = textareaRef?.value?.nextElementSibling?.CodeMirror
      if (cm) {
        nextTick(() => {
          const currentText = cm.getValue() || ''
          if (!currentText || currentText.length > HIGHLIGHT_MAX_BYTES) return
          batchHighlight(cm, () => {
            const marks = cm.getAllMarks?.() || []
            marks.forEach((m: any) => m.clear())
            applyHttpMethodHighlight(cm, currentText)
            applyJsonHighlight(cm, currentText)
            // 命中内容金黄高亮（敏感信息/应用错误命中的关键字与值）
            applySensitiveHighlight(cm, (props.selectedUrlData as any)?.sensitiveKeywords)
          })
        })
      }
    }

    await setAndHighlight(editorRespSingle, respEditorSingle)
    await setAndHighlight(editorRespSplit, respEditorSplit)
    packetTextLoaded.value.response = decoded
  } finally {
    done()
  }
}

const refreshEditor = (editor: any) => {
  editor?.updateHeight?.()
}

// Tab 切换
const switchTab = (tab: string) => {
  if (props.isSplitLayout) {
    emit('update:is-split-layout', false)
  }
  emit('update:active-tab', tab)
  // AI 验证详情：切到该 tab 时按需拉取会话详情（缓存命中不重复请求）
  if (tab === 'aiVerify') loadAiVerifyDetail()
  nextTick(() => {
    if (tab === 'request') refreshEditor(editorReqSingle)
    if (tab === 'response') refreshEditor(editorRespSingle)
  })
}

// ============================================================================
// AI 验证详情（2026-09-13）
// 漏洞节点携带 aiVerifySessionId（控制器在 AI 会话终态按 VulnHash 回写），
// 据此经 GetAiTaskDetail 拉取该会话记录（含 Conclusion/Evidence/ReportMarkdown）并绑定展示。
// ============================================================================
const aiVerifyDetail = ref<any>(null)
const aiVerifyLoading = ref(false)
// 是否来自 ai_history 文件兜底（会话记录已删除时），用于界面标注数据来源
const aiVerifyFromHistory = ref(false)
const aiVerifySessionId = computed<string>(() => String((props.selectedVulnerability as any)?.aiVerifySessionId || ''))
// 每漏洞专属的 AI 验证报告（Markdown，2026-09-16）：优先取 URL 级实例，回退漏洞节点。
// 与 aiVerifySessionId（任务级会话，所有漏洞共用）不同，这份是**该漏洞自身**的
// 判断依据/基本信息/鉴定步骤/总结，由控制器在上报时随漏洞生成。
const aiVerifyReport = computed<string>(() => {
  const urlLevel = String((props.selectedUrlData as any)?.aiVerifyReport || '')
  if (urlLevel) return urlLevel
  return String((props.selectedVulnerability as any)?.aiVerifyReport || '')
})
const renderedVulnVerifyReport = computed<string>(() => renderMarkdown(aiVerifyReport.value))
const renderedReport = computed<string>(() => renderMarkdown(String(aiVerifyDetail.value?.ReportMarkdown || '')))

// ===== 漏洞级 AI 验证结论标签（2026-09-16 语义修复）=====
//
// 背景（用户实测反馈）：很多**确实存在**的漏洞被打上红色「AI验证失败」。
// 根因是这条标签的语义被偷换了——它本应表达"**选中的这个漏洞**的 AI 验证结论"，
// 但旧实现在漏洞没有自身结论时改用 **AI 会话的 Status** 兜底：
//   - 会话 failed/stopped → 一律渲染「AI验证失败」（红色）→ 用户读成"这个漏洞是假的/没验出来"；
//   - 会话 done → 一律「AI验证完成」（绿色）→ 与"漏洞真伪"无关却看着像结论。
// 而 AI 自动渗透/代码审计**新发现**的漏洞，其 VulnHash 不在会话的 VulnHash/VulnHashList
// （那是"被验证的目标漏洞"）里，控制器从不给它回写 AiVerifyTag，正好全部落到这条兜底上，
// 于是"任务级会话失败 → 整批真实漏洞显示验证失败"。
//
// 现在的规则（三条，缺一不可）：
//   1. 标签只表示**漏洞自身**的结论：ai-confirmed / ai-false / ai-failed（含历史中文值）；
//   2. URL 级实例（用户真正点选的那条）优先于漏洞名级聚合节点；
//   3. **没有任何漏洞级结论时绝不用会话状态顶替**，显示中性「未单独验证」——
//      会话状态另有其位（工具栏右侧「状态：xxx」），两者不再混用。
const aiVerifyVerdict = computed(() => pickAiVerifyTag(
  (props.selectedUrlData as any)?.aiVerifyTag,        // URL 级：更具体（一个漏洞名可有多条 URL 实例）
  (props.selectedVulnerability as any)?.aiVerifyTag,  // 漏洞名级：同名实例聚合后的结论
))
const aiVerifyTagText = computed<string>(() => {
  const code = aiVerifyVerdict.value
  return code ? t(AI_VERIFY_TAG_I18N_KEY[code]) : t(AI_VERIFY_TAG_NONE_TEXT_KEY)
})
const aiVerifyTagClass = computed<string>(() => {
  const code = aiVerifyVerdict.value
  return code ? AI_VERIFY_TAG_CLASS[code] : 'is-none'
})
// 标签悬停提示：解释该结论的含义（尤其 ai-failed **不代表漏洞真伪**）
const aiVerifyTagTitle = computed<string>(() => {
  const code = aiVerifyVerdict.value
  if (code) return t(AI_VERIFY_TAG_TIP_KEY[code])
  return t(AI_VERIFY_TAG_NONE_TIP_KEY)
})
// tab 上的小圆点：只表示"有没有 AI 会话"以及"会话是否在跑"，**不表达漏洞结论**。
// 有漏洞结论时随结论取色（与标签一致），无结论但会话在跑时蓝点，其余灰点。
const aiVerifyDotClass = computed<string>(() => {
  const code = aiVerifyVerdict.value
  if (code) return AI_VERIFY_TAG_CLASS[code]
  const st = String(aiVerifyDetail.value?.Status || '')
  if (st === 'running' || st === 'queued') return 'is-running'
  return 'is-none'
})
const aiVerifyDotTitle = computed<string>(() => {
  const code = aiVerifyVerdict.value
  if (code) return t(AI_VERIFY_TAG_TIP_KEY[code])
  // 无漏洞级结论：提示里已说明"会话状态不代表该漏洞真伪"，此处不再拼接状态文案
  // （避免中英混排；会话状态在面板工具栏的「会话状态」一行）
  return t(AI_VERIFY_TAG_NONE_TIP_KEY)
})
const aiVerifyStatusText = computed<string>(() => {
  switch (String(aiVerifyDetail.value?.Status || '')) {
    case 'done': return t('Overview.Status.Completed')
    case 'failed': return t('common.failed')
    case 'running': return t('Overview.Status.Running')
    case 'queued': return t('Overview.Status.Queued')
    case 'stopped': return t('VulnDetail.Status.Terminated')
    default: return String(aiVerifyDetail.value?.Status || '-')
  }
})

// 拉取 AI 验证会话详情；force=true 忽略缓存强制刷新
const loadAiVerifyDetail = (force = false): void => {
  const sid = aiVerifySessionId.value
  if (!sid) {
    aiVerifyDetail.value = null
    return
  }
  if (!force && aiVerifyDetail.value && aiVerifyDetail.value.SessionId === sid) return
  aiVerifyLoading.value = true
  aiVerifyFromHistory.value = false
  window.api?.TcpSend('MainGui', 'GetAiTaskDetail', '', '',
    JSON.stringify({ CommandA: 'GetAiTaskDetail', Data: { SessionId: sid } }))
    .catch(() => { aiVerifyLoading.value = false })
}

// 控制器回包 {CommandA:"GetAiTaskDetailResult", Data:<AiTaskRecord|null>}
const handleAiVerifyDetailResult = (_c1: string, c2: string, _c3: string, _c4: string, _s: string, data: any): void => {
  if (c2 !== 'GetAiTaskDetailResult' || !data) return
  const parsed = tcpBus.parseData(data)
  const rec = parsed?.Data ?? null
  // 只接收当前漏洞会话的回包（其它会话的详情本组件不关心）
  if (rec && String(rec.SessionId || '') !== aiVerifySessionId.value) return
  if (rec) {
    aiVerifyDetail.value = rec
    aiVerifyFromHistory.value = false
    aiVerifyLoading.value = false
    return
  }
  // 会话记录已被删除（表里查不到）：回退读控制器 ai_history 文件兜底结论与报告（2026-09-13）
  requestAiVerifyHistory()
}

// 回退：按 TaskIde+SessionId 读控制器 ai_history（result.json/events.jsonl）中的终态结果
const requestAiVerifyHistory = (): void => {
  const sid = aiVerifySessionId.value
  const tid = String(props.taskIde || '')
  if (!sid || !tid) {
    aiVerifyDetail.value = null
    aiVerifyLoading.value = false
    return
  }
  window.api?.TcpSend('MainGui', 'GetAiHistory', '', '',
    JSON.stringify({ CommandA: 'GetAiHistory', Data: { taskIde: tid, sessionId: sid } }))
    .catch(() => { aiVerifyLoading.value = false })
}

// 控制器回包 {CommandA:"GetAiHistoryResult", Data:{events, result, sessionId}}
const handleAiVerifyHistoryResult = (_c1: string, c2: string, _c3: string, _c4: string, _s: string, data: any): void => {
  if (c2 !== 'GetAiHistoryResult' || !data) return
  const parsed = tcpBus.parseData(data)
  const d = parsed?.Data || {}
  if (String(d.sessionId || '') !== aiVerifySessionId.value) return
  aiVerifyDetail.value = d.result || null
  aiVerifyFromHistory.value = !!d.result
  aiVerifyLoading.value = false
}
let offAiVerifyDetail: (() => void) | null = null
let offAiVerifyHistory: (() => void) | null = null

// 切换漏洞时清空并（若正停留在该 tab）重新加载
watch(aiVerifySessionId, () => {
  aiVerifyDetail.value = null
  aiVerifyFromHistory.value = false
  if (props.activeTab === 'aiVerify') loadAiVerifyDetail()
})


// 同步内容：从当前编辑器获取最新内容
const syncContentFromEditor = (editor: any) => {
  if (!editor) return ''
  try {
    return editor.getValue?.() || ''
  } catch {
    return ''
  }
}

// 完整报文解码：base64 走后台 Worker（不截断）；原文文本仍走既有编码链。
// host 传入后与扫描URL/拦截/重放共用同一张域名编码表（无声明报文按同域名编码兜底）。
async function decodeDisplayText(raw: string, side: 'request' | 'response'): Promise<string> {
  if (!raw) return ''
  const head = raw.slice(0, 256)
  const looksB64 = /^[A-Za-z0-9+/\r\n]+={0,2}$/.test(head)
  if (looksB64) {
    const r = await decodePacketInWorker(raw, {
      encoding: pageEncoding.value,
      charset: side === 'request' ? reqCharsetOverride.value : resCharsetOverride.value,
      host: packetHost.value,
      side,
    })
    return r.text
  }
  return await decodePacketB64(raw, { host: packetHost.value })
}


// 大报文高亮护栏（2026-10-21，与 useHttpEditor.ts 同源）：
// 87KB JSON 逐个 markText 实测约 70 秒，批量 editor.operation 约 0.34 秒。
const HIGHLIGHT_MAX_BYTES = 512 * 1024
const HIGHLIGHT_MAX_MARKERS = 8000

/** 批量提交 CodeMirror 标记：每个 markText 单独调用会各自触发一次重绘（大 JSON 会卡死） */
const batchHighlight = (cm: any, fn: () => void): void => {
  if (typeof cm?.operation === 'function') cm.operation(fn)
  else fn()
}

// 强制触发高亮
const forceHighlight = (editor: any) => {
  if (!editor) return
  const cm = editor.editor || editor
  if (!cm) return

  const text = cm.getValue?.() || ''
  if (!text) return
  if (text.length > HIGHLIGHT_MAX_BYTES) return

  // 所有 markText/clear 必须包在同一个 operation 里，否则每个标记各自触发一次操作/重绘
  const run = (): void => {
    // 清除旧标记
    const marks = cm.getAllMarks?.() || []
    marks.forEach((m: any) => m.clear())

    // JSON 高亮
    const contentType = detectContentType(text)
    if (contentType === 'json') {
      applyJsonHighlight(cm, text)
    }

    // HTTP 方法高亮
    applyHttpMethodHighlight(cm, text)
  }
  if (typeof cm.operation === 'function') cm.operation(run)
  else run()
}

const detectContentType = (text: string): string => {
  const ctMatch = text.match(/^Content-Type:\s*([^\r\n]+)/im)
  const ct = ctMatch ? ctMatch[1].toLowerCase() : ''
  if (ct.includes('json')) return 'json'
  // Content-Type 缺失/误标时按正文首字符识别 JSON（用户报障的"黑色 JSON"）
  const sep = text.includes('\r\n\r\n') ? '\r\n\r\n' : (text.includes('\n\n') ? '\n\n' : '')
  const body = sep ? text.substring(text.indexOf(sep) + sep.length) : text
  const bodyHead = body.replace(/^\uFEFF/, '').trimStart()
  if (bodyHead.startsWith('{') || bodyHead.startsWith('[')) return 'json'
  if (ct.includes('x-www-form-urlencoded')) return 'form'
  return 'text'
}

const applyJsonHighlight = (cm: any, text: string) => {
  if (!text || text.length > HIGHLIGHT_MAX_BYTES) return
  // 记录已高亮的位置范围，避免重复标记
  const highlightedRanges: Array<{ from: number; to: number }> = []

  const isOverlapping = (from: number, to: number): boolean => {
    return highlightedRanges.some(r =>
        (from >= r.from && from < r.to) ||
        (to > r.from && to <= r.to) ||
        (from <= r.from && to >= r.to)
    )
  }

  let markerCount = 0
  const addHighlight = (from: number, to: number, className: string) => {
    if (markerCount >= HIGHLIGHT_MAX_MARKERS) return
    if (!(from >= 0 && to > from)) return
    if (isOverlapping(from, to)) return
    highlightedRanges.push({ from, to })
    markerCount++
    cm.markText(
        cm.posFromIndex(from),
        cm.posFromIndex(to),
        { className }
    )
  }

  let m: any

  // 1. JSON Key - 蓝色（最先处理，优先级最高）
  const jsonKeyRegex = /"([^"\\]*(\\.[^"\\]*)*)"\s*:/g
  while ((m = jsonKeyRegex.exec(text)) !== null) {
    const keyMatch = /"([^"\\]*(\\.[^"\\]*)*)"/.exec(m[0])
    if (keyMatch) {
      const start = m.index + m[0].indexOf(keyMatch[0])
      const end = start + keyMatch[0].length
      addHighlight(start, end, 'json-key-highlight')
    }
  }

  // 2. JSON Boolean - 蓝紫色（在 string value 之前处理）
  const boolRegex = /:\s*(true|false)/g
  while ((m = boolRegex.exec(text)) !== null) {
    const start = m.index + m[0].indexOf(m[1])
    const end = start + m[1].length
    addHighlight(start, end, 'json-bool-highlight')
  }

  // 3. JSON Number - 红色（在 string value 之前处理）
  const numberRegex = /:\s*(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g
  while ((m = numberRegex.exec(text)) !== null) {
    const numStr = m[1]
    const start = m.index + m[0].indexOf(numStr)
    const end = start + numStr.length
    addHighlight(start, end, 'json-number-highlight')
  }

  // 4. JSON null - 蓝色
  const nullRegex = /:\s*(null)/g
  while ((m = nullRegex.exec(text)) !== null) {
    const start = m.index + m[0].indexOf('null')
    const end = start + 4
    addHighlight(start, end, 'json-null-highlight')
  }

  // 5. JSON String Value - 绿色（最后处理，跳过已高亮的位置）
  const jsonStringValueRegex = /:\s*"([^"\\]*(\\.[^"\\]*)*)"/g
  while ((m = jsonStringValueRegex.exec(text)) !== null) {
    const start = m.index + m[0].indexOf('"')
    const end = start + m[1].length + 2
    addHighlight(start, end, 'json-value-highlight')
  }
}

const applyHttpMethodHighlight = (cm: any, text: string) => {
  const methodRegex = /^(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD|TRACE|CONNECT)\b/gim
  let m: any
  while ((m = methodRegex.exec(text)) !== null) {
    cm.markText(cm.posFromIndex(m.index), cm.posFromIndex(m.index + m[0].length), { className: 'http-method-highlight' })
  }
}

// 设置内容到编辑器
const setContentToEditor = (editor: any, content: string) => {
  if (!editor) return
  try {
    if (content.length > 2 * 1024 * 1024) void editor.setValueProgressive?.(content)
    else editor.setValue?.(content)
  } catch {
    // ignore
  }
}

// 分屏切换
const toggleSplit = () => {
  const newVal = !props.isSplitLayout

  // 切换前：从当前编辑器读取内容，更新 requestText/responseText
  if (!newVal) {
    // 从分屏切回单屏，同步分屏内容到单屏
    const reqContent = syncContentFromEditor(editorReqSplit)
    const respContent = syncContentFromEditor(editorRespSplit)
    if (reqContent) requestText.value = btoa(unescape(encodeURIComponent(reqContent)))
    if (respContent) responseText.value = btoa(unescape(encodeURIComponent(respContent)))
  } else {
    // 从单屏切换到分屏，同步单屏内容到分屏
    if (props.activeTab === 'request') {
      const reqContent = syncContentFromEditor(editorReqSingle)
      if (reqContent) requestText.value = btoa(unescape(encodeURIComponent(reqContent)))
    }
    if (props.activeTab === 'response') {
      const respContent = syncContentFromEditor(editorRespSingle)
      if (respContent) responseText.value = btoa(unescape(encodeURIComponent(respContent)))
    }
  }

  emit('update:is-split-layout', newVal)

  nextTick(() => {
    // 切换后：把内容设置到目标编辑器
    const reqDecoded = (() => { try { return decodeURIComponent(escape(atob(requestText.value))) } catch { return requestText.value } })()
    const respDecoded = (() => { try { return decodeURIComponent(escape(atob(responseText.value))) } catch { return responseText.value } })()

    if (newVal) {
      setContentToEditor(editorReqSplit, reqDecoded)
      setContentToEditor(editorRespSplit, respDecoded)
      refreshEditor(editorReqSplit)
      refreshEditor(editorRespSplit)
    } else {
      setContentToEditor(editorReqSingle, reqDecoded)
      setContentToEditor(editorRespSingle, respDecoded)
      refreshEditor(editorReqSingle)
      refreshEditor(editorRespSingle)
    }
  })
}

// Hex 切换（与渲染互斥：同一块报文区只显示一种视图）
const toggleHex = () => {
  showHex.value = !showHex.value
  if (showHex.value) showRender.value = false
  if (!showHex.value) {
    nextTick(() => {
      loadRequestContent()
      loadResponseContent()
      refreshEditor(getCurrentReqEditor())
      refreshEditor(getCurrentRespEditor())
    })
  }
}

// 渲染切换（2026-10-21）：TCP/UDP 原始协议没有可渲染语义，按钮已置灰
const toggleRender = () => {
  if (!canRenderPackets.value) return
  showRender.value = !showRender.value
  if (showRender.value) {
    showHex.value = false
  } else {
    nextTick(() => {
      refreshEditor(getCurrentReqEditor())
      refreshEditor(getCurrentRespEditor())
    })
  }
}

// 等级
const onRankSelectChange = () => emit('rank-change')
const endEditRank = () => {
  setTimeout(() => { if (props.isEditingRank) (props.rankSelectRef as any)?.value?.blur?.() }, 100)
}

// 导航：只在本漏洞自己的包序列内切换（原始包 + N 个 POC 包）。
// 2026-10-21 用户口径：这两个按钮**不再**用来切换上一个/下一个 URL/漏洞。
const jumpToPacket = (index: number): void => {
  const next = clampPacketIndex(index, packetCount.value)
  if (next === packIndex.value) return
  packIndex.value = next
  loadRequestContent()
  loadResponseContent()
  refreshEditor(getCurrentReqEditor())
  refreshEditor(getCurrentRespEditor())
}
const prevRequest = () => { jumpToPacket(packIndex.value - 1) }
const nextRequest = () => { jumpToPacket(packIndex.value + 1) }

// 「原始」按钮：跳到原始包；再按一次回到第一个判定包/第一个 POC 包
const toggleOriginal = (): void => {
  if (!hasOriginalSlot.value) return
  if (packIndex.value === 0) {
    const pocs = packetSlots.value.filter((s) => s.kind === 'poc')
    if (pocs.length) jumpToPacket(defaultPacketIndex(pocs))
  } else {
    jumpToPacket(0)
  }
}

// 向控制器拉取原始被动流量包（一次性订阅回包，10s 超时兜底）。
// URL 随请求下发：DomainID 缺失/原始报文为空时，控制器按 URL 的目录回溯同目录数据包。
const fetchOriginalPack = (taskIde: string, ideTraffic: string, url: string): Promise<{ requestB64: string, responseB64: string }> => {
  return new Promise((resolve) => {
    let done = false
    const finish = (r: { requestB64: string, responseB64: string }): void => {
      if (done) return
      done = true
      off()
      clearTimeout(timer)
      resolve(r)
    }
    const off = tcpBus.on('GetVulnOriginalPackResult', (_c1: string, c2: string, _c3: string, _c4: string, _s: string, data: any) => {
      if (c2 !== 'GetVulnOriginalPackResult' || !data) return
      const parsed = tcpBus.parseData(data)
      if (!parsed) return
      // controller 回包包装 {CommandA, TaskIde, Data:{Success, TaskIde, IdeTraffic, URL, MatchedIdeTraffic, RequestB64, ResponseB64}}
      const inner = parsed?.Data || parsed || {}
      if (inner.TaskIde !== taskIde || String(inner.IdeTraffic || '') !== ideTraffic) return
      // DomainID 为空时靠 URL 区分并发的回溯请求（否则两个不同目录的请求会互相串包）
      if (inner.URL != null && String(inner.URL) !== url) return
      finish({ requestB64: inner.RequestB64 || '', responseB64: inner.ResponseB64 || '' })
    }, false)
    const timer = setTimeout(() => finish({ requestB64: '', responseB64: '' }), 10000)
    window.api?.TcpSend('MainGui', 'GetVulnOriginalPack', '', '',
      JSON.stringify({ CommandA: 'GetVulnOriginalPack', Data: { TaskIde: taskIde, IdeTraffic: ideTraffic, URL: url } }))
      .catch(() => finish({ requestB64: '', responseB64: '' }))
  })
}

// 当前 URL 的原始包：随 domainId/url 变化异步加载（缓存命中不重复请求）。
// 槽位始终保留（即使还在加载），保证包索引稳定、计数器不跳变。
let originalReqSeq = 0
const fetchOriginalForCurrent = async (): Promise<void> => {
  // 面板被 v-show 隐藏时（用户停在任务详情）不后台拉原始包
  if (props.active === false) return
  const seq = ++originalReqSeq
  const d = props.selectedUrlData as any
  const ide = String(d?.domainId || '')
  const url = String(d?.url || '')
  const task = String(props.taskIde || '')
  if (!task || (!ide && !url)) {
    originalPack.value = null
    originalLoading.value = false
    originalUnavailable.value = false
    return
  }
  const key = task + '|' + ide + '|' + url
  const cached = originalPackCache.get(key)
  if (cached) {
    originalPack.value = cached
    originalUnavailable.value = !cached.requestB64 && !cached.responseB64
    return
  }
  originalLoading.value = true
  originalUnavailable.value = false
  let pack = { requestB64: '', responseB64: '' }
  try {
    pack = await fetchOriginalPack(task, ide, url)
  } finally {
    if (seq === originalReqSeq) originalLoading.value = false
  }
  // 请求期间用户可能已切到别的 URL：只应用仍然匹配的结果
  if (seq !== originalReqSeq) return
  const cur = props.selectedUrlData as any
  if (String(cur?.domainId || '') !== ide || String(cur?.url || '') !== url || String(props.taskIde || '') !== task) return
  // 只缓存有内容的原始包：控制器侧流量可能稍后才落库/到达，空结果缓存住会让用户
  // 永远看到「原始包不可用」。空结果留待下次切换/刷新时重试。
  if (pack.requestB64 || pack.responseB64) originalPackCache.set(key, pack)
  originalPack.value = pack
  originalUnavailable.value = !pack.requestB64 && !pack.responseB64
  if (currentPacketOriginal.value) {
    loadRequestContent()
    loadResponseContent()
  }
}

// Hex 变更
const onHex1Change = (newBytes: Uint8Array | string) => {
  if (newBytes instanceof Uint8Array) {
    let binary = ''
    for (let i = 0; i < newBytes.length; i++) binary += String.fromCharCode(newBytes[i])
    requestText.value = btoa(binary)
  } else { requestText.value = newBytes }
}
const onHex2Change = (newBytes: Uint8Array | string) => {
  if (newBytes instanceof Uint8Array) {
    let binary = ''
    for (let i = 0; i < newBytes.length; i++) binary += String.fromCharCode(newBytes[i])
    responseText.value = btoa(binary)
  } else { responseText.value = newBytes }
}

// 分屏拖拽
const startHorizontalDrag = (e: MouseEvent) => {
  const container = (e.target as HTMLElement).parentElement
  if (!container) return
  const leftPane = container.querySelector('.split-left') as HTMLElement
  const rightPane = container.querySelector('.split-right') as HTMLElement
  if (!leftPane || !rightPane) return

  const totalW = container.getBoundingClientRect().width - 5
  let lastX = e.clientX

  const onMove = (ev: MouseEvent) => {
    const delta = ev.clientX - lastX
    lastX = ev.clientX
    const leftW = leftPane.getBoundingClientRect().width + delta
    const newLeft = Math.max(200, Math.min(totalW - 200, leftW))
    leftPane.style.flex = `0 0 ${newLeft}px`
    rightPane.style.flex = `0 0 ${totalW - newLeft}px`
    refreshEditor(editorReqSplit)
    refreshEditor(editorRespSplit)
  }
  const onUp = () => {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
  }
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

const setupEditorChangeListener = (editorInstance: any, target: 'request' | 'response') => {
  if (!editorInstance) return
  // useHttpEditor 返回的是包装对象，CodeMirror 实例需通过 getEditor() 获取
  const cm = editorInstance.getEditor?.() || editorInstance.editor || editorInstance
  if (!cm || typeof cm.on !== 'function') return

  cm.on('change', () => {
    const content = cm.getValue()
    if (target === 'request') {
      requestText.value = btoa(unescape(encodeURIComponent(content)))
    } else {
      responseText.value = btoa(unescape(encodeURIComponent(content)))
    }
  })
}

// 防抖定时器
let highlightTimer: ReturnType<typeof setTimeout> | null = null

// 防抖高亮：编辑停止 300ms 后自动高亮
const debounceHighlight = (cm: any) => {
  if (highlightTimer) clearTimeout(highlightTimer)
  highlightTimer = setTimeout(() => {
    const text = cm.getValue() || ''
    if (!text || text.length > HIGHLIGHT_MAX_BYTES) return
    batchHighlight(cm, () => {
      // 清除旧标记
      const marks = cm.getAllMarks?.() || []
      marks.forEach((mark: any) => mark.clear())
      // 重新高亮
      applyHttpMethodHighlight(cm, text)
      applyJsonHighlight(cm, text)
    })
  }, 500)  // 300ms 防抖
}

// 初始化所有编辑器
const initAllEditors = async () => {
  // 单屏请求编辑器
  if (reqEditorSingle.value) {
    editorReqSingle = useHttpEditor(reqEditorSingle, { editorHeight: 400, editMenu: false })
    await editorReqSingle.createEditor()
    // 监听变化，自动高亮
    const cmReqSingle = reqEditorSingle.value?.nextElementSibling?.CodeMirror
    if (cmReqSingle) {
      cmReqSingle.on('change', () => {
        debounceHighlight(cmReqSingle)
      })
    }
  }

  // 单屏响应编辑器
  if (respEditorSingle.value) {
    editorRespSingle = useHttpEditor(respEditorSingle, { editorHeight: 400, editMenu: false })
    await editorRespSingle.createEditor()
    const cmRespSingle = respEditorSingle.value?.nextElementSibling?.CodeMirror
    if (cmRespSingle) {
      cmRespSingle.on('change', () => {
        debounceHighlight(cmRespSingle)
      })
    }
  }

  // 分屏请求编辑器
  if (reqEditorSplit.value) {
    editorReqSplit = useHttpEditor(reqEditorSplit, { editorHeight: 400, editMenu: false })
    await editorReqSplit.createEditor()
    const cmReqSplit = reqEditorSplit.value?.nextElementSibling?.CodeMirror
    if (cmReqSplit) {
      cmReqSplit.on('change', () => {
        debounceHighlight(cmReqSplit)
      })
    }
  }

  // 分屏响应编辑器
  if (respEditorSplit.value) {
    editorRespSplit = useHttpEditor(respEditorSplit, { editorHeight: 400, editMenu: false })
    await editorRespSplit.createEditor()
    const cmRespSplit = respEditorSplit.value?.nextElementSibling?.CodeMirror
    if (cmRespSplit) {
      cmRespSplit.on('change', () => {
        debounceHighlight(cmRespSplit)
      })
    }
  }

  setupEditorChangeListener(editorReqSingle, 'request')
  setupEditorChangeListener(editorReqSplit, 'request')
  setupEditorChangeListener(editorRespSingle, 'response')
  setupEditorChangeListener(editorRespSplit, 'response')
  // 加载内容并高亮
  loadRequestContent()
  loadResponseContent()
}

/*
const initAllEditors = async () => {
  // 单屏
  if (reqEditorSingle.value) {
    editorReqSingle = useHttpEditor(reqEditorSingle, { editorHeight: 400, editMenu: false })
    await editorReqSingle.createEditor()
  }
  if (respEditorSingle.value) {
    editorRespSingle = useHttpEditor(respEditorSingle, { editorHeight: 400, editMenu: false })
    await editorRespSingle.createEditor()
  }
  // 分屏
  if (reqEditorSplit.value) {
    editorReqSplit = useHttpEditor(reqEditorSplit, { editorHeight: 400, editMenu: false })
    await editorReqSplit.createEditor()
  }
  if (respEditorSplit.value) {
    editorRespSplit = useHttpEditor(respEditorSplit, { editorHeight: 400, editMenu: false })
    await editorRespSplit.createEditor()
  }



  loadRequestContent()
  loadResponseContent()

}
*/

// 切换漏洞/URL：重建包序列（原始包槽位始终保留），默认打开判定包/第一个 POC 包。
// 原始包异步加载，不阻塞初次渲染；加载完成后若当前正停在原始包再刷新内容。
watch(() => {
  const d = props.selectedUrlData as any
  return [
    String(props.taskIde || ''),
    // _nodeKey（2026-10-23）：同 URL 的多个漏洞实例必须能区分。此前靠拼接后报文的长度变化
    // 来触发重建；现在多包节点不再拼 requestData/responseData（长度为 0），故显式带上唯一键。
    String(d?._nodeKey || ''),
    // _detailLoadedAt（2026-10-23）：列表是摘要，选中后懒加载回填详情；包列表长度不变时
    // （例如 2 个空槽位 → 2 个真实报文）必须靠这个时间戳触发重建，否则编辑器仍显示空包。
    String(d?._detailLoadedAt || ''),
    String(d?.domainId || ''),
    String(d?.url || ''),
    (d?.requestDataList as any[])?.length || 0,
    (d?.responseDataList as any[])?.length || 0,
    (d?.matchEvidence as any[])?.length || 0,
    String(d?.requestData || '').length,
    String(d?.responseData || '').length,
    (d?.verifyRequests as any[])?.length || 0,
  ].join('|')
}, () => {
  originalPack.value = null
  originalUnavailable.value = false
  // 切换漏洞/详情刷新时重置回「扫描原始包」视图（验证数据包按需再切）
  packetSourceMode.value = 'scan'
  packIndex.value = clampPacketIndex(defaultPacketIndex(packetSlots.value), packetCount.value)
  loadRequestContent()
  loadResponseContent()
  if (props.active !== false) void fetchOriginalForCurrent()
}, { immediate: true })

// 切换数据包视图（扫描原始包 ↔ 验证数据包）：重置包序号并重载两编辑器内容
function setPacketSourceMode(mode: 'scan' | 'verify') {
  if (packetSourceMode.value === mode) return
  packetSourceMode.value = mode
  packIndex.value = 0
  loadRequestContent()
  loadResponseContent()
}

// 从「任务详情」切回「漏洞详情」时补拉原始包（隐藏期间不请求）
watch(() => props.active, (on) => {
  if (on) void fetchOriginalForCurrent()
})

// 包数量变化（数据刷新/原始包槽位变化）时收敛索引，避免计数器出现 5/3
watch(packetCount, (n) => {
  packIndex.value = clampPacketIndex(packIndex.value, n)
})

// 2026-09-10：页面编码变更（设置>基础设置，立即生效）→ 重新解码当前编辑器内容
watch(pageEncoding, () => {
  loadRequestContent()
  loadResponseContent()
})

// 2026-10-21：切到 TCP/UDP 包时自动退出渲染视图——原始协议没有可渲染的页面语义，
// 若继续停在渲染态，用户看到的是"暂无内容"而不是那包 hex 报文。
watch(isRawProtocol, (raw) => {
  if (raw) showRender.value = false
})

onMounted(async () => {
  await nextTick()

  // AI 验证详情回包订阅（2026-09-13）：详情 + ai_history 兜底
  offAiVerifyDetail = tcpBus.on('GetAiTaskDetailResult', handleAiVerifyDetailResult, false)
  offAiVerifyHistory = tcpBus.on('GetAiHistoryResult', handleAiVerifyHistoryResult, false)
  // 请求报文编辑保存回包（2026-11-07）
  offReqEditResult = tcpBus.on('SaveVulnRequestEditResult', handleReqEditResult, false)

  // 加上 async，让里面可以使用 await
  setTimeout(async () => {
    await initAllEditors()
  }, 200)
})
onBeforeUnmount(() => {
  if (highlightTimer) clearTimeout(highlightTimer)
  offAiVerifyDetail?.()
  offAiVerifyHistory?.()
  offReqEditResult?.()
  editorReqSingle?.destroyEditor?.()
  editorRespSingle?.destroyEditor?.()
  editorReqSplit?.destroyEditor?.()
  editorRespSplit?.destroyEditor?.()
})
</script>
<style src="@/components/css/HlightHttpEditor.css" scoped></style>
<style scoped>
.vuln-detail-container { display: flex; flex-direction: column; flex: 1; overflow: hidden; }

/* ===== AI 验证详情（2026-09-13） ===== */
.tab-ai-dot { width: 7px; height: 7px; border-radius: 50%; background: #94a3b8; flex: 0 0 auto; }
.tab-ai-dot.is-ok { background: #16a34a; }
.tab-ai-dot.is-false { background: #d97706; }
.tab-ai-dot.is-fail { background: #dc2626; }
.tab-ai-dot.is-running { background: #2563eb; }

.ai-verify-panel {
  display: flex; flex-direction: column; flex: 1; min-height: 0; overflow: hidden;
  background: #fff;
}
.aiv-empty {
  flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 8px; padding: 40px 24px; text-align: center; color: #64748b;
}
.aiv-empty-icon { width: 42px; height: 42px; margin: 0 auto; color: #94a3b8; opacity: .9; }
.aiv-empty-icon svg { width: 100%; height: 100%; display: block; }
.aiv-empty-title { margin: 4px 0 0; font-size: 14px; font-weight: 600; color: #334155; }
.aiv-empty-sub { margin: 0; font-size: 12.5px; line-height: 1.7; max-width: 520px; color: #94a3b8; }

.aiv-body { flex: 1; min-height: 0; overflow-y: auto; padding: 14px 18px 22px; }
.aiv-toolbar {
  display: flex; align-items: center; gap: 10px; flex-wrap: wrap;
  padding-bottom: 10px; border-bottom: 1px solid #eef2f7;
}
.aiv-flex { flex: 1 1 auto; }
.aiv-tag {
  display: inline-flex; align-items: center; padding: 3px 10px; border-radius: 999px;
  font-size: 12px; font-weight: 600; white-space: nowrap;
}
.aiv-tag.is-ok { background: #dcfce7; color: #16a34a; }
.aiv-tag.is-false { background: #fef3c7; color: #b45309; }
.aiv-tag.is-fail { background: #fee2e2; color: #dc2626; }
.aiv-tag.is-running { background: #dbeafe; color: #1d4ed8; }
.aiv-tag.is-neutral { background: #f1f5f9; color: #64748b; }
/* 无漏洞级结论（2026-09-16）：中性灰——原来这种情况下会借用会话状态，把"会话失败"
   渲染成红色「AI验证失败」，让用户误以为漏洞是假的。现在只陈述"没有该漏洞的结论"。 */
.aiv-tag.is-none { background: #f1f5f9; color: #64748b; border: 1px dashed #cbd5e1; }
.aiv-session-title {
  font-size: 13px; font-weight: 600; color: #334155;
  max-width: 46%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.aiv-status { font-size: 12px; color: #64748b; }
.aiv-src-history {
  padding: 2px 8px; border-radius: 999px; background: #f1f5f9; color: #64748b;
  border: 1px solid #e2e8f0; font-size: 11.5px;
}
.aiv-btn {
  padding: 4px 12px; border: 1px solid #dbe2ea; border-radius: 6px; background: #fff;
  font-size: 12px; color: #475569; cursor: pointer;
}
.aiv-btn:hover:not(:disabled) { background: #f8fafc; color: #1e293b; }
.aiv-btn:disabled { opacity: .55; cursor: not-allowed; }

.aiv-hint { padding: 12px 2px; font-size: 12.5px; color: #94a3b8; }
.aiv-section { margin-top: 14px; }
.aiv-label {
  font-size: 12px; font-weight: 700; letter-spacing: .3px; color: #475569;
  margin-bottom: 6px; display: flex; align-items: center; gap: 6px;
}
.aiv-label::before { content: ''; width: 3px; height: 12px; border-radius: 2px; background: #4a80f0; }
.aiv-conclusion {
  padding: 10px 12px; border-radius: 8px; background: #f0f7ff; border: 1px solid #d6e6ff;
  font-size: 13px; line-height: 1.75; color: #1e3a8a; white-space: pre-wrap; word-break: break-word;
}
.aiv-evidence {
  padding: 10px 12px; border-radius: 8px; background: #f8fafc; border: 1px solid #e8eef5;
  font-size: 12.5px; line-height: 1.7; color: #334155; white-space: pre-wrap; word-break: break-word;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
}
.aiv-meta {
  display: flex; flex-wrap: wrap; gap: 14px; margin-top: 12px;
  font-size: 12px; color: #94a3b8;
}
.aiv-meta-item code { background: #f1f5f9; border-radius: 4px; padding: 1px 5px; color: #475569; }

.aiv-section-report { margin-top: 16px; }
.aiv-report {
  border: 1px solid #e8eef5; border-radius: 8px; background: #fcfdff;
  padding: 12px 16px; font-size: 13px; line-height: 1.8; color: #1e293b; word-break: break-word;
}
/* Markdown 正文排版（v-html 渲染，样式需非 scoped 生效 → 见文件末尾 :deep 规则） */

/* 标签导航 */
.detail-tabs {
  display: flex; gap: 3px; padding: 6px 14px; background: #f8fafc;
  border-bottom: 1px solid #e2e8f0; flex-shrink: 0; align-items: center;
}
.tab-btn {
  display: flex; align-items: center; gap: 5px; padding: 6px 14px;
  border: 1px solid transparent; border-radius: 6px; background: transparent;
  font-size: 12px; font-weight: 600; color: #64748b; cursor: pointer; transition: all 0.15s;
  white-space: nowrap;
}
.tab-btn:hover { background: #f1f5f9; color: #475569; }
.tab-btn.active { background: #fff; color: #6366f1; border-color: #c7d2fe; box-shadow: 0 1px 3px rgba(99,102,241,0.08); }
.tab-btn:disabled { opacity: 0.4; cursor: not-allowed; }
.tab-btn:disabled:hover { background: transparent; color: #64748b; }
.tab-btn-small { padding: 5px 10px; font-size: 11px; }

.tab-actions { display: flex; align-items: center; gap: 6px; margin-left: auto; flex-shrink: 0; }
.nav-btns { display: flex; align-items: center; gap: 4px; }
/* 上一个/下一个漏洞（2026-10-21）——与右侧「包」导航用分隔线区分 */
.vuln-nav-btns { display: flex; align-items: center; gap: 4px; }
.vuln-nav-label,
.pack-nav-label { font-size: 10.5px; font-weight: 600; color: #94a3b8; white-space: nowrap; }
.nav-divider { width: 1px; height: 16px; background: #e2e8f0; margin: 0 2px; flex-shrink: 0; }
.tool-btn {
  padding: 3px 6px; border: 1px solid #e2e8f0; background: #fff;
  border-radius: 4px; cursor: pointer; color: #64748b; font-size: 11px;
  transition: all 0.15s; display: flex; align-items: center; line-height: 1;
}
.tool-btn:hover:not(:disabled) { background: #f1f5f9; }
.tool-btn:disabled { opacity: 0.3; cursor: not-allowed; }
.tool-counter { font-size: 11px; font-weight: 600; color: #64748b; white-space: nowrap; }

/* ===== 当前包角色胶囊（2026-10-21）：只在数据包信息栏「响应包」后面显示 ===== */
.packet-role-chip {
  display: inline-flex; align-items: center; flex-shrink: 0;
  padding: 1px 8px; border-radius: 999px; border: 1px solid transparent;
  font-size: 10.5px; font-weight: 600; line-height: 16px; white-space: nowrap;
}
.packet-role-chip.original { background: #eff6ff; border-color: #bfdbfe; color: #1d4ed8; }
.packet-role-chip.judge { background: #fef2f2; border-color: #fecaca; color: #b91c1c; }
.packet-role-chip.smuggled { background: #fffbeb; border-color: #fde68a; color: #b45309; }
.packet-role-row {
  display: flex; align-items: center; gap: 6px; flex-shrink: 0;
  padding: 4px 12px; background: #fafbfc; border-bottom: 1px solid #eef2f7;
}
.packet-role-no { font-size: 10.5px; font-weight: 600; color: #94a3b8; }
/* 数据包视图切换（2026-11-07）：扫描原始包 ↔ 验证漏洞数据包 */
.packet-source-row { margin-top: 8px; display: flex; align-items: center; }
.packet-source-select {
  max-width: 220px; font-size: 12px; padding: 3px 8px; border-radius: 6px;
  border: 1px solid var(--tss-border, #e2e8f0); background: var(--tss-card, #fff); color: var(--tss-fg, #0f172a);
}
.packet-source-split { max-width: 160px; margin-left: auto; }
.dark .packet-source-select { background: #1e293b; border-color: #334155; color: #e2e8f0; }
.packet-role-hint { font-size: 10.5px; color: #94a3b8; }
.layout-toggle {
  padding: 5px 10px; border: 1px solid #e2e8f0; background: #fff;
  border-radius: 5px; cursor: pointer; color: #94a3b8; transition: all 0.15s;
  display: flex; align-items: center;
}
.layout-toggle:hover { background: #f1f5f9; color: #475569; }
.layout-toggle.active { background: #eff6ff; color: #3b82f6; border-color: #93c5fd; }

/* 内容区域 */
.detail-content { flex: 1; overflow: hidden; display: flex; flex-direction: column; }
.single-mode { flex: 1; overflow: hidden; display: flex; flex-direction: column; }
.split-mode { flex: 1; overflow: hidden; display: flex; flex-direction: row; }

.desc-panel { flex: 1; overflow-y: auto; padding: 18px 20px; }
.plaintext-panel { flex: 1; overflow-y: auto; padding: 14px; }

/* 编辑器面板 */
.editor-panel { flex: 1; display: flex; flex-direction: column; overflow: hidden; min-height: 0; }
.split-left, .split-right { flex: 1 1 50%; min-width: 200px; border: 1px solid #e2e8f0; overflow: hidden; }
.split-pane-header {
  display: flex; align-items: center; gap: 8px; padding: 6px 12px;
  background: #f8fafc; border-bottom: 1px solid #e2e8f0; flex-shrink: 0;
  font-size: 12px; font-weight: 600; color: #475569;
}
.editor-wrapper { flex: 1; overflow: hidden; position: relative; min-height: 0; }
.editor-inner { position: absolute; inset: 0; overflow: hidden; }

/* ===== 渲染预览（2026-10-21）：与「新建Web任务 > 扫描URL」渲染区同款 ===== */
.render-pane-inner { position: absolute; inset: 0; display: flex; flex-direction: column; }
.render-pane-iframe { flex: 1; width: 100%; border: none; background: #fff; }
.render-pane-empty {
  position: absolute; inset: 0; display: flex; flex-direction: column;
  align-items: center; justify-content: center; gap: 8px;
  color: #94a3b8; font-size: 12px; pointer-events: none;
}

/* ===== 数据包序列（2026-10-21）：原始包 + 各轮 POC 包，判定包/原始包带胶囊 ===== */
.packet-strip-bar {
  display: flex; align-items: center; gap: 8px; flex-shrink: 0;
  padding: 4px 12px; background: #fff; border-top: 1px solid #e2e8f0; overflow: hidden;
}
.ps-label { font-size: 11px; color: #94a3b8; white-space: nowrap; }
.ps-hint { font-size: 10.5px; color: #94a3b8; white-space: nowrap; }
.pm-packets { display: flex; align-items: center; gap: 4px; overflow-x: auto; min-width: 0; padding-bottom: 1px; }
.pm-pkt {
  display: inline-flex; align-items: center; gap: 4px; flex-shrink: 0;
  padding: 1px 7px; border: 1px solid #e2e8f0; border-radius: 6px;
  background: #fff; color: #64748b; font-size: 10.5px; cursor: pointer; line-height: 18px;
  transition: all 0.15s;
}
.pm-pkt:hover { background: #f8fafc; }
.pm-pkt.active { border-color: #6366f1; background: #eef2ff; color: #4338ca; }
.pm-pkt.original { border-color: #bfdbfe; }
.pm-pkt.judge { border-color: #fecaca; background: #fff7f7; color: #b91c1c; }
.pm-pkt.active.judge { background: #fef2f2; border-color: #f87171; }
/* 被走私请求的响应：虚线边框琥珀色，区别于原始包/判定包 */
.pm-pkt.smuggled { border-style: dashed; border-color: #fde68a; background: #fffbeb; color: #b45309; }
.pm-pkt.active.smuggled { border-color: #f59e0b; background: #fef3c7; }
.packet-smuggled-hint { background: #fffbeb; border-color: #fde68a; }
.packet-smuggled-hint .pmh-main { color: #b45309; }
.pm-pkt-no { font-weight: 700; }

/* ===== 数据包信息栏（2026-09-09）：普通文档流位于编辑器下方，不覆盖数据包内容 ===== */
.packet-meta-bar {
  display: flex; align-items: center; gap: 8px; flex-shrink: 0;
  padding: 5px 12px; background: #f8fafc; border-top: 1px solid #e2e8f0;
}
.pm-chip {
  display: inline-flex; align-items: center; gap: 5px; flex-shrink: 0;
  padding: 2px 10px; border-radius: 999px;
  background: #fff; border: 1px solid #e2e8f0;
  font-size: 11px; line-height: 18px; color: #64748b; white-space: nowrap;
}
.pm-chip svg { color: #94a3b8; flex-shrink: 0; }
.pm-label { color: #94a3b8; }
.pm-value { font-family: 'JetBrains Mono', monospace; font-weight: 600; color: #334155; }
/* 请求耗时 ≥2s：橙色警示（时间盲注命中特征；若为误报此值会接近基线） */
.pm-chip-time.pm-chip-slow { background: #fffbeb; border-color: #fcd34d; }
.pm-chip-time.pm-chip-slow svg,
.pm-chip-time.pm-chip-slow .pm-label { color: #b45309; }
.pm-chip-time.pm-chip-slow .pm-value { color: #b45309; }
.pm-flex { flex: 1; min-width: 0; }
.pm-hint { font-size: 11px; color: #94a3b8; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

/* CodeMirror */
/* 隐藏原生 textarea，只保留 CodeMirror 的滚动条 */
.editor-inner textarea {
  display: block;
  width: 100%;
  height: 100%;
  border: none;
  outline: none;
  resize: none;
  overflow: hidden;           /* 关键：隐藏原生滚动条 */
  opacity: 0;                 /* 隐藏原生 textarea，CodeMirror 会创建新的 */
  position: absolute;
  pointer-events: none;
}
/* 竖向分割条 */
.vertical-divider {
  width: 5px; background: #e2e8f0; cursor: col-resize; flex-shrink: 0; transition: background 0.2s;
}
.vertical-divider:hover { background: #6366f1; }

/* ===== 漏洞详情样式（保持不变） ===== */
.vuln-details {
  display: flex;
  flex-direction: column;
  height: 100%;
}

/* 漏洞标题行 */
.vuln-header {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
  padding: 14px 18px;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  box-shadow: 0 1px 3px rgba(0,0,0,0.04);
}
/* 漏洞默认图标（底色/图标色随等级覆盖，见下方 rank-* 规则；未命中的等级类保持这里的灰色） */
.vuln-icon-wrapper {
  width: 38px;
  height: 38px;
  border-radius: 8px;
  background: linear-gradient(135deg, #f1f5f9, #e2e8f0);
  display: flex;
  align-items: center;
  justify-content: center;
  color: #64748b;
  flex-shrink: 0;
  transition: all 0.2s;
}
/* 悬浮只做轻微上浮：此前用"换成更深灰底"覆盖背景，会把等级色一并抹掉 */
.vuln-icon-wrapper:hover {
  transform: translateY(-1px);
  box-shadow: 0 2px 6px rgba(15, 23, 42, 0.12);
}
/* 等级配色与等级徽章/下拉同源（严重红 / 高危粉红 / 中危橙 / 低危绿） */
.vuln-icon-wrapper.rank-critical { background: linear-gradient(135deg, #fee2e2, #fecaca); color: #c0392b; }
.vuln-icon-wrapper.rank-high { background: linear-gradient(135deg, #ffe4e6, #fecdd3); color: #e11d48; }
.vuln-icon-wrapper.rank-medium { background: linear-gradient(135deg, #fef3c7, #fde68a); color: #d97706; }
.vuln-icon-wrapper.rank-low { background: linear-gradient(135deg, #dcfce7, #bbf7d0); color: #16a34a; }
.vuln-icon-wrapper.rank-info { background: linear-gradient(135deg, #cffafe, #a5f3fc); color: #0e7490; }
/* 已修复/误报/忽略：保持中性灰（状态不是风险等级） */
.vuln-icon-wrapper.rank-fixed,
.vuln-icon-wrapper.rank-false,
.vuln-icon-wrapper.rank-ignore { background: linear-gradient(135deg, #f1f5f9, #e2e8f0); color: #64748b; }
/* 等级标签 - 圆角胶囊 */
.vuln-rank-badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 14px;
  border-radius: 20px;
  font-size: 11px;
  font-weight: 700;
  color: #fff;
  cursor: pointer;
  transition: all 0.2s;
  flex-shrink: 0;
  letter-spacing: 0.3px;
}
.vuln-rank-badge:hover {
  transform: translateY(-1px);
  box-shadow: 0 4px 12px rgba(0,0,0,0.15);
}
.rank-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: rgba(255,255,255,0.5);
}
.vuln-rank-badge.rank-critical { background: linear-gradient(135deg, #c0392b, #a93226); }
.vuln-rank-badge.rank-high { background: linear-gradient(135deg, #ef5176, #e74c3c); }
.vuln-rank-badge.rank-medium { background: linear-gradient(135deg, #f39c12, #e67e22); }
.vuln-rank-badge.rank-low { background: linear-gradient(135deg, #27ae60, #1e8449); }
.vuln-rank-badge.rank-info { background: linear-gradient(135deg, #0dcaf0, #0aa2c0); }


.vuln-rank-badge.rank-low .rank-dot { background: rgba(0,0,0,0.3); }
.vuln-rank-badge.rank-info .rank-dot { background: rgba(0,0,0,0.3); }
.vuln-rank-badge.rank-false { background: linear-gradient(135deg, #3b82f6, #2563eb); }
.vuln-rank-badge.rank-ignore { background: linear-gradient(135deg, #94a3b8, #64748b); }
.vuln-rank-badge.rank-fixed { background: linear-gradient(135deg, #10b981, #059669); }
/* 漏洞名称 */
.vuln-title {
  font-size: 15px;
  font-weight: 700;
  color: #1e293b;
  flex: 1;
  line-height: 1.3;
}
/* 「模板实时」标签（2026-09-27）：与 ScanTreePanel 的 vuln-live-tag 同款（文本实时回库取最新） */
.vuln-live-tag {
  padding: 2px 8px;
  border-radius: 8px;
  font-size: 10px;
  font-weight: 600;
  background: #ccfbf1;
  color: #0f766e;
  flex-shrink: 0;
  align-self: center;
}
.history-btn {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 6px 12px;
  border: 1px solid #e2e8f0;
  background: #fff;
  border-radius: 8px;
  cursor: pointer;
  color: #64748b;
  font-size: 11px;
  font-weight: 600;
  transition: all 0.15s;
  flex-shrink: 0;
}
.history-btn:hover {
  background: #f8fafc;
  color: #475569;
  border-color: #cbd5e1;
}
/* 验证漏洞按钮 */
/* 请求报文编辑按钮（2026-11-07）： packet-role-row 右侧，小号中性色；编辑态主按钮用蓝色 */
.req-edit-actions {
  margin-left: auto;
  display: flex;
  gap: 6px;
  align-items: center;
}
.req-edit-btn {
  border: 1px solid #cbd5e1;
  background: #fff;
  color: #475569;
  border-radius: 6px;
  padding: 2px 10px;
  font-size: 11px;
  cursor: pointer;
  line-height: 1.6;
}
.req-edit-btn:hover { border-color: #2563eb; color: #2563eb; }
.req-edit-btn.primary { border-color: #2563eb; background: #2563eb; color: #fff; }
.req-edit-btn:disabled { opacity: .55; cursor: not-allowed; }

.verify-btn {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 6px 12px;
  border: 1px solid #a7f3d0;
  background: #ecfdf5;
  border-radius: 8px;
  cursor: pointer;
  color: #059669;
  font-size: 11px;
  font-weight: 600;
  transition: all 0.15s;
  flex-shrink: 0;
}
.verify-btn:hover:not(:disabled) {
  background: #10b981;
  color: #fff;
  border-color: #10b981;
}
.verify-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
/* AI 验证按钮（2026-11-01）：与「验证漏洞」同一形状，紫色系区分 AI 语义 */
.ai-verify-btn {
  border-color: #ddd6fe;
  background: #f5f3ff;
  color: #7c3aed;
}
.ai-verify-btn:hover {
  background: #7c3aed;
  color: #fff;
  border-color: #7c3aed;
}
/* 元信息：**四列对齐网格**（2026-10-16 由两行 flex + 竖分隔线改造）
   为什么改：flex 下每个 item 宽度按内容走（label 有 CJK/英文、值有长 URL），行与行之间没有共享
   列轨道 ⇒ 第一行的「漏洞URL/CVE/CVSS」与下面的「测试深度/特权漏洞/…」永远对不齐。
   grid 的列轨道由容器统一分配，标签与取值上下对齐；长文本一律省略号 + 悬浮看全值。
   参考仓库既有范式：TaskDetailPanel 的 .info-grid（repeat(3,1fr)）。 */
.vuln-meta-bars {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px 14px;
  padding: 10px 16px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  margin-bottom: 16px;
}
.meta-item { display: flex; align-items: center; gap: 8px; font-size: 12px; min-width: 0; }
.meta-label { color: #94a3b8; font-weight: 500; font-size: 11px; flex: none; }
.meta-value { color: #334155; font-weight: 600; font-family: 'JetBrains Mono', monospace; font-size: 11px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
/* 漏洞URL：占两列（长地址省略号显示，悬浮 title 看全值） */
.meta-item-url { grid-column: span 2; }
/* 匹配指纹可能较长（模板里写的是 app="xxx" 这类表达式）：整行 + 省略号 + 悬浮看全值 */
.meta-item-fp { grid-column: 1 / -1; }
/* 验证情况（AI 验证结论短代码）文字着色，与 AI 验证页签的标签同色系 */
.meta-value.is-ok { color: #16a34a; }
.meta-value.is-false { color: #b45309; }
.meta-value.is-fail { color: #dc2626; }
.meta-value.is-none { color: #94a3b8; font-weight: 500; }
.cvss-score.score-critical { color: #ec4899; font-weight: 700; }
.cvss-score.score-high { color: #ef4444; font-weight: 700; }
.cvss-score.score-medium { color: #f97316; font-weight: 700; }
.cvss-score.score-low { color: #eab308; font-weight: 700; }


.detail-block {
  margin-bottom: 14px;
  flex-shrink: 0;
}
.detail-block-last {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.detail-block-last .detail-block-body {
  flex: 1;
  min-height: 100px;
}

.detail-block-body-rich { overflow-wrap: anywhere; }
.detail-block-body-rich img { max-width: 100%; }
.detail-block-body-rich table { border-collapse: collapse; }
.detail-block-body-rich table td, .detail-block-body-rich table th { border: 1px solid #e2e8f0; padding: 2px 6px; }
.detail-block-body-rich pre { overflow-x: auto; background: #f8fafc; padding: 6px 8px; border-radius: 4px; }

.detail-block:last-child { flex: 1; }
.detail-block-header {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-bottom: none;
  border-radius: 8px 8px 0 0;
  font-size: 12px;
  font-weight: 600;
  color: #475569;
}
.detail-block-header svg {
  color: #6366f1;
  flex-shrink: 0;
}

.detail-block-body {
  padding: 14px 16px;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 0 0 8px 8px;
  font-size: 13px;
  line-height: 1.8;
  color: #334155;
  white-space: pre-wrap;
  word-break: break-word;
  min-height: 60px;
}

/* 等级下拉框 */
/* 等级下拉框 */
.rank-select-dropdown {
  padding: 6px 30px 6px 14px;
  border: 2px solid;
  border-radius: 20px;
  font-size: 11px;
  font-weight: 700;
  cursor: pointer;
  outline: none;
  appearance: none;
  -webkit-appearance: none;
  background-image: url("data:image/svg+xml,%3Csvg width='10' height='6' viewBox='0 0 10 6' fill='none' xmlns='http://www.w3.org/2000/svg'%3E%3Cpath d='M1 1l4 4 4-4' stroke='white' stroke-width='1.5' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
  background-repeat: no-repeat;
  background-position: right 10px center;
  letter-spacing: 0.3px;
}
.rank-select-dropdown.rank-critical { background-color: #c0392b; border-color: #c0392b; color: #fff; }
.rank-select-dropdown.rank-high { background-color: #ef5176; border-color: #ef5176; color: #fff; }
.rank-select-dropdown.rank-medium { background-color: #f39c12; border-color: #f39c12; color: #fff; }
.rank-select-dropdown.rank-low { background-color: #27ae60; border-color: #27ae60; color: #fff; }
.rank-select-dropdown.rank-info { background-color: #0aa2c0; border-color: #0aa2c0; color: #fff; }

.rank-select-dropdown.rank-false { background-color: #2563eb; border-color: #2563eb; color: #fff; }
.rank-select-dropdown.rank-ignore { background-color: #64748b; border-color: #64748b; color: #fff; }
.rank-select-dropdown.rank-fixed { background-color: #059669; border-color: #059669; color: #fff; }
.rank-select-dropdown option { background: #fff; color: #1e293b; }

/* 空状态 */
.empty-state { display: flex; flex-direction: column; align-items: center; justify-content: center; flex: 1; color: #94a3b8; }
.empty-state p { margin-top: 12px; font-size: 13px; }

/* 描述面板铺满 */
.desc-panel { flex: 1; overflow-y: auto; padding: 18px 20px; }

/* ===== AI 验证报告 Markdown 排版 =====
   v-html 注入的节点不带 scope 属性，必须用 :deep() 才能命中 */
.aiv-report :deep(h1), .aiv-report :deep(h2), .aiv-report :deep(h3),
.aiv-report :deep(h4), .aiv-report :deep(h5), .aiv-report :deep(h6) {
  margin: 14px 0 8px; font-weight: 700; color: #0f172a; line-height: 1.5;
}
.aiv-report :deep(h1) { font-size: 17px; border-bottom: 1px solid #e8eef5; padding-bottom: 6px; }
.aiv-report :deep(h2) { font-size: 15px; }
.aiv-report :deep(h3) { font-size: 14px; }
.aiv-report :deep(h4), .aiv-report :deep(h5), .aiv-report :deep(h6) { font-size: 13px; color: #334155; }
.aiv-report :deep(h1:first-child), .aiv-report :deep(h2:first-child), .aiv-report :deep(h3:first-child) { margin-top: 0; }
.aiv-report :deep(p) { margin: 6px 0; }
.aiv-report :deep(ul) { margin: 6px 0; padding-left: 20px; }
.aiv-report :deep(li) { margin: 3px 0; }
.aiv-report :deep(strong) { color: #0f172a; font-weight: 700; }
.aiv-report :deep(code) {
  background: #eef2f7; border-radius: 4px; padding: 1px 5px;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace; font-size: 12.5px; color: #b91c1c;
}
.aiv-report :deep(pre.md-code) {
  margin: 8px 0; padding: 10px 12px; border-radius: 8px; background: #0f172a; overflow-x: auto;
}
.aiv-report :deep(pre.md-code code) {
  background: transparent; color: #e2e8f0; padding: 0; font-size: 12px; line-height: 1.7;
  white-space: pre-wrap; word-break: break-word;
}


/* 无报文提示（AI/代码审计发现尚未构建 POC 时，2026-09-13） */
.packet-missing-hint {
  display: flex; flex-direction: column; gap: 3px;
  margin: 0 0 8px; padding: 8px 12px; border-radius: 8px;
  background: #f8fafc; border: 1px solid #e2e8f0;
}
.packet-missing-hint .pmh-main { font-size: 12.5px; font-weight: 600; color: #475569; }
.packet-missing-hint .pmh-sub { font-size: 12px; line-height: 1.7; color: #94a3b8; }

/* TCP/UDP 协议提示（2026-09-16）：报文为 hex 原始数据时置于请求/响应区**底部**，
   明确告知用户这不是 HTTP 报文，而是 TCP/UDP 对应的 POC 数据（Hex）。 */
.proto-hex-hint {
  display: flex; align-items: baseline; flex-wrap: wrap; gap: 6px;
  margin: 8px 0 0; padding: 7px 12px; border-radius: 8px;
  background: #eef6ff; border: 1px solid #bfdbfe;
}
.proto-hex-hint .phh-tag {
  flex-shrink: 0; padding: 1px 7px; border-radius: 5px;
  font-size: 11px; font-weight: 700; letter-spacing: 0.4px;
  color: #fff; background: #2563eb;
}
.proto-hex-hint .phh-main { font-size: 12.5px; font-weight: 600; color: #1e40af; }
.proto-hex-hint .phh-sub { flex-basis: 100%; font-size: 12px; line-height: 1.7; color: #64748b; }

/* 请求报文右键菜单（3.538）：fixed 跟随鼠标，样式与拦截/重放面板的右键菜单同风格 */
.vdp-ctx {
  position: fixed;
  z-index: 9999;
  min-width: 150px;
  padding: 4px;
  background: var(--tss-panel, #fff);
  border: 1px solid var(--tss-border, #d8dee9);
  border-radius: 6px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, .18);
}
.vdp-ctx-item {
  padding: 6px 12px;
  border-radius: 4px;
  font-size: 12.5px;
  color: var(--tss-fg, #1f2937);
  cursor: pointer;
  white-space: nowrap;
}
.vdp-ctx-item:hover { background: var(--tss-hover, #eef2ff); color: var(--tss-primary, #2563eb); }
.vdp-ctx-item.muted { color: var(--tss-fg-dim, #9ca3af); }
/* 行尾快捷键提示（3.567）：是**按键标识**不是自然语言 ⇒ 不进语言包，一律 Windows 口径 */
.vdp-ctx-key {
  margin-left: 10px; float: right;
  font-family: Consolas, Monaco, monospace; font-size: 11px;
  color: var(--tss-fg-dim, #9ca3af);
}
.vdp-ctx-item:hover .vdp-ctx-key { color: var(--tss-primary, #2563eb); opacity: .8; }
.vdp-ctx-sep { height: 1px; margin: 4px 6px; background: var(--tss-border, #e5e7eb); }

/* ── SCA 依赖漏洞逐 CVE 卡片（2026-11-08 用户需求）── */
.sca-cve-list { display: flex; flex-direction: column; gap: 8px; margin-bottom: 10px; }
.sca-cve-card {
  border: 1px solid var(--tss-border, #e5e7eb);
  border-radius: 8px;
  padding: 8px 10px;
  background: var(--tss-panel, #f8fafc);
}
.sca-cve-head { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.sca-cve-id { font-weight: 600; font-family: var(--tss-mono, 'JetBrains Mono', Consolas, monospace); font-size: 13px; }
.sca-cve-sev { padding: 0 8px; border-radius: 9px; font-size: 11px; line-height: 18px; }
.sca-sev-critical { background: #fee2e2; color: #b91c1c; }
.sca-sev-high { background: #ffedd5; color: #c2410c; }
.sca-sev-medium { background: #fef3c7; color: #b45309; }
.sca-sev-low { background: #dbeafe; color: #1d4ed8; }
.sca-sev-unknown { background: var(--tss-border, #e5e7eb); color: var(--tss-fg-dim, #6b7280); }
.sca-cve-cvss { font-size: 12px; color: var(--tss-fg-dim, #6b7280); }
.sca-cve-ref { font-size: 12px; color: var(--tss-primary, #2563eb); text-decoration: none; }
.sca-cve-ref:hover { text-decoration: underline; }
.sca-cve-summary { margin-top: 4px; font-size: 12px; line-height: 1.6; color: var(--tss-fg, #374151); overflow-wrap: anywhere; }
.sca-cve-range { margin-top: 4px; font-size: 12px; color: var(--tss-fg-dim, #6b7280); }
.sca-fix-version {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
  padding: 6px 10px;
  border-radius: 8px;
  background: #ecfdf5;
  border: 1px solid #a7f3d0;
}
.sca-fix-version-label { font-size: 12px; color: #065f46; }
.sca-fix-version-value { font-weight: 700; color: #059669; font-family: var(--tss-mono, 'JetBrains Mono', Consolas, monospace); }
html[data-tss-base='dark'] .sca-cve-card { background: #101828 !important; border-color: #24304a !important; }
html[data-tss-base='dark'] .sca-cve-summary { color: #a9b8cf !important; }
html[data-tss-base='dark'] .sca-fix-version { background: #0c2018 !important; border-color: #24304a !important; }
</style>
