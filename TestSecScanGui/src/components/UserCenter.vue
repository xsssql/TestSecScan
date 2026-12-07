<!--
  UserCenter.vue —— 全局用户中心（POC 市场），置于左侧树形菜单底部
  功能：
    - 底部用户栏（头像 + 用户名 + 在线绿点），点击弹出卡片
    - 标签页：登录 / 注册 / 个人信息 / 离线激活
    - 登录成功显示用户基本信息（用户名/用户ID/机器码/VIP/激活状态）
    - 在线时实时展示平台当前 TOTP 验证码（5s 轮询 + 60s 倒计时自动刷新）
    - 离线激活：激活码为**多行授权文本**（含 用户/机器/期限/授权码），控制器解析校验
-->
<template>
  <div v-if="!collapsed" class="uc-wrap">
    <!-- 底部用户栏 -->
    <button ref="barRef" class="uc-bar" @click="toggleOpen">
      <span class="uc-avatar">{{ avatarChar }}</span>
      <span class="uc-bar-text">
        <span class="uc-bar-name">{{ barName }}</span>
        <span class="uc-bar-sub">{{ barSub }}</span>
      </span>
      <span class="uc-dot" :class="{ online: loggedIn }"></span>
      <span class="uc-chevron" :class="{ open: open }">&#9650;</span>
    </button>

    <!-- 弹窗卡片：Teleport 到 body 并固定定位，避免被右侧内容/侧栏 overflow 遮挡 -->
    <Teleport to="body">
      <transition name="uc-pop">
      <div v-if="open" ref="panelRef" class="uc-panel" :style="panelStyle" @click.stop>
        <div class="uc-head">
          <span class="uc-title">{{ $t('UserCenter.Title') }}</span>
          <button class="uc-close" :title="$t('common.close')" @click="closePanel">&times;</button>
        </div>

        <!-- 标签页 -->
        <div class="uc-tabs">
          <template v-if="loggedIn">
            <button class="uc-tab" :class="{ active: tab === 'profile' }" @click="switchTab('profile')">{{ $t('UserCenter.Section.Profile') }}</button>
            <!-- 申请扫描域名/IP解封（2026-11-09，见 CLAUDE.md 3.1044）：命中禁止扫描清单的目标需审批解禁 -->
            <button class="uc-tab" :class="{ active: tab === 'unblock' }" @click="switchTab('unblock')">{{ $t('UserCenter.Section.Unblock') }}</button>
          </template>
          <template v-else-if="hasActivation">
            <!-- 离线激活后：隐藏登录/注册，保留 个人信息 + 离线激活 -->
            <button class="uc-tab" :class="{ active: tab === 'profile' }" @click="switchTab('profile')">{{ $t('UserCenter.Section.Profile') }}</button>
            <button class="uc-tab" :class="{ active: tab === 'activate' }" @click="switchTab('activate')">{{ $t('UserCenter.Action.OfflineActivate') }}</button>
          </template>
          <template v-else>
            <button class="uc-tab" :class="{ active: tab === 'login' }" @click="switchTab('login')">{{ $t('common.login') }}</button>
            <button class="uc-tab" :class="{ active: tab === 'register' }" @click="switchTab('register')">{{ $t('UserCenter.Action.RegisterShort') }}</button>
            <button class="uc-tab" :class="{ active: tab === 'activate' }" @click="switchTab('activate')">{{ $t('UserCenter.Action.OfflineActivate') }}</button>
          </template>
        </div>

        <div class="uc-body">
          <!-- ===== 登录 ===== -->
          <div v-if="tab === 'login' && !loggedIn" class="uc-form">
            <div class="uc-field">
              <label>{{ $t('UserCenter.Field.Username') }}</label>
              <input v-model="form.username" class="uc-input" :placeholder="$t('UserCenter.Label.PocMarketAccount')" @keyup.enter="doLogin">
            </div>
            <div class="uc-field">
              <label>{{ $t('UserCenter.Field.Password') }}</label>
              <input v-model="form.password" type="password" class="uc-input" :placeholder="$t('UserCenter.Ph.LoginPassword')" @keyup.enter="doLogin">
            </div>
            <button class="uc-btn primary" :disabled="busy" @click="doLogin">{{ busy ? $t('UserCenter.Status.LoggingIn') : $t('UserCenter.Action.Login') }}</button>
            <div class="uc-switch">{{ $t('UserCenter.Label.NoAccount') }}<a @click="switchTab('register')">{{ $t('UserCenter.Action.RegisterNow') }}</a></div>
            <div v-if="mailEnabled" class="uc-switch"><a @click="openResetPage">{{ $t('UserCenter.Action.ForgotPassword') }}</a></div>
          </div>

          <!-- ===== 注册 =====
               2026-10-05：去掉二次确认密码（改用小眼睛查看）；平台开启邮箱验证码后须邮箱 + 验证码 -->
          <div v-if="tab === 'register' && !loggedIn" class="uc-form">
            <div class="uc-field">
              <label>{{ $t('UserCenter.Field.Username') }}</label>
              <input v-model="form.username" class="uc-input" :placeholder="$t('UserCenter.Ph.UsernameRule')" @keyup.enter="doRegister">
            </div>
            <div v-if="mailEnabled" class="uc-field">
              <label>{{ $t('UserCenter.Field.Email') }}</label>
              <input v-model="form.email" class="uc-input" type="email" autocomplete="email" :placeholder="$t('UserCenter.Ph.Email')" @keyup.enter="doRegister">
            </div>
            <div v-if="mailEnabled" class="uc-field">
              <label>{{ $t('UserCenter.Field.EmailCode') }}</label>
              <div class="uc-row">
                <input v-model="form.emailCode" class="uc-input" inputmode="numeric" maxlength="6" :placeholder="$t('UserCenter.Ph.EmailCode')" @keyup.enter="doRegister">
                <button class="uc-btn small" :disabled="busy || codeLeft > 0" @click="doSendCode('register')">
                  {{ codeLeft > 0 ? codeLeft + 's' : $t('UserCenter.Action.SendCode') }}
                </button>
              </div>
              <div class="uc-hint">{{ $t('UserCenter.Hint.EmailCodeRule', { minutes: codeTTLMinutes }) }}</div>
            </div>
            <div class="uc-field">
              <label>{{ $t('UserCenter.Field.Password') }}</label>
              <div class="uc-row">
                <input v-model="form.password" :type="showPwd ? 'text' : 'password'" class="uc-input" :placeholder="$t('UserCenter.Ph.PasswordRule')" @keyup.enter="doRegister">
                <button class="uc-eye" :title="showPwd ? $t('UserCenter.Action.HidePassword') : $t('UserCenter.Action.ShowPassword')" @click="showPwd = !showPwd">
                  <span class="uc-eye-icon" :class="{ off: showPwd }"></span>
                </button>
              </div>
            </div>
            <button class="uc-btn primary" :disabled="busy" @click="doRegister">{{ busy ? $t('UserCenter.Status.Registering') : $t('UserCenter.Action.Register') }}</button>
            <div class="uc-switch">{{ $t('UserCenter.Label.HaveAccount') }}<a @click="switchTab('login')">{{ $t('UserCenter.Action.GoLogin') }}</a></div>
          </div>

          <!-- ===== 找回密码（2026-10-05 新增）：邮箱 + 验证码 + 新密码 ===== -->
          <div v-if="tab === 'forgot' && !loggedIn" class="uc-form">
            <div class="uc-field">
              <label>{{ $t('UserCenter.Field.Email') }}</label>
              <input v-model="form.email" class="uc-input" type="email" autocomplete="email" :placeholder="$t('UserCenter.Ph.Email')" @keyup.enter="doResetPassword">
            </div>
            <div class="uc-field">
              <label>{{ $t('UserCenter.Field.EmailCode') }}</label>
              <div class="uc-row">
                <input v-model="form.emailCode" class="uc-input" inputmode="numeric" maxlength="6" :placeholder="$t('UserCenter.Ph.EmailCode')" @keyup.enter="doResetPassword">
                <button class="uc-btn small" :disabled="busy || codeLeft > 0" @click="doSendCode('reset')">
                  {{ codeLeft > 0 ? codeLeft + 's' : $t('UserCenter.Action.SendCode') }}
                </button>
              </div>
              <div class="uc-hint">{{ $t('UserCenter.Hint.EmailCodeRule', { minutes: codeTTLMinutes }) }}</div>
            </div>
            <div class="uc-field">
              <label>{{ $t('UserCenter.Field.NewPassword') }}</label>
              <div class="uc-row">
                <input v-model="form.password" :type="showPwd ? 'text' : 'password'" class="uc-input" :placeholder="$t('UserCenter.Ph.PasswordRule')" @keyup.enter="doResetPassword">
                <button class="uc-eye" :title="showPwd ? $t('UserCenter.Action.HidePassword') : $t('UserCenter.Action.ShowPassword')" @click="showPwd = !showPwd">
                  <span class="uc-eye-icon" :class="{ off: showPwd }"></span>
                </button>
              </div>
            </div>
            <button class="uc-btn primary" :disabled="busy" @click="doResetPassword">{{ busy ? $t('UserCenter.Status.Submitting') : $t('UserCenter.Action.ResetPassword') }}</button>
            <div class="uc-switch">{{ $t('UserCenter.Label.HaveAccount') }}<a @click="switchTab('login')">{{ $t('UserCenter.Action.GoLogin') }}</a></div>
          </div>

          <!-- ===== 个人信息 =====
               2026-11-11 改版：原来「头像 → 姓名 → ID → 信息格 → 硬件明细」全部纵向平铺，
               云端记录几十个 MAC 时整块撑到上千像素，弹窗自底向上展开 ⇒ 顶部标签页被顶出
               可视区（表现就是「申请解封」根本点不了）。现在：身份卡横向紧凑 + 账户资料
               与最近登录硬件各自折叠（默认收起）+ 硬件列表内部滚动，高度恒定可控。 -->
          <div v-if="tab === 'profile' && (loggedIn || hasActivation)" class="uc-profile">
            <!-- 身份卡：头像 + 用户名 + 用户 ID + VIP 徽章 -->
            <div class="uc-idcard">
              <div class="uc-profile-avatar">{{ avatarChar }}</div>
              <div class="uc-idcard-meta">
                <div class="uc-profile-name" :title="username">{{ username }}</div>
                <div class="uc-profile-uid">{{ $t('UserCenter.Label.UserId') }}: {{ userId || '-' }}</div>
              </div>
              <span class="uc-vip-pill" :class="vip === 1 ? 'pill-vip' : 'pill-normal'">{{ vip === 1 ? $t('UserCenter.Role.Vip') : $t('UserCenter.Role.Normal') }}</span>
            </div>

            <!-- 折叠区：账户资料（离线激活/到期时间/积分/机器码） -->
            <section class="uc-fold" :class="{ open: accountOpen }">
              <button type="button" class="uc-fold-head" :aria-expanded="accountOpen ? 'true' : 'false'" @click="accountOpen = !accountOpen">
                <span class="uc-fold-arrow"></span>
                <span class="uc-fold-title">{{ $t('UserCenter.Section.AccountInfo') }}</span>
                <span class="uc-fold-sum">
                  <span class="uc-fold-chip">{{ points }} {{ $t('UserCenter.Label.PointsUnit') }}</span>
                  <span v-if="expiresAt" class="uc-fold-chip" :title="$t('UserCenter.Field.VipExpiry')">{{ expiresAt }}</span>
                </span>
              </button>
              <div v-show="accountOpen" class="uc-fold-body">
                <div class="uc-info-grid">
                  <div class="uc-info-item">
                    <span class="uc-info-label">{{ $t('UserCenter.Field.VipStatus') }}</span>
                    <span class="uc-vip-pill" :class="vip === 1 ? 'pill-vip' : 'pill-normal'">{{ vip === 1 ? $t('UserCenter.Role.Vip') : $t('UserCenter.Role.Normal') }}</span>
                  </div>
                  <div class="uc-info-item">
                    <span class="uc-info-label">{{ $t('UserCenter.Action.OfflineActivate') }}</span>
                    <span class="uc-info-value" :class="locked ? 'bad' : (activatedMonth ? 'ok' : 'warn')">
                      {{ locked ? $t('UserCenter.Status.Locked') : (activatedMonth ? $t('UserCenter.Label.CertifiedAt', { date: activatedMonth }) : $t('UserCenter.Status.Unused')) }}
                    </span>
                  </div>
                  <div class="uc-info-item">
                    <span class="uc-info-label">{{ $t('UserCenter.Field.VipExpiry') }}</span>
                    <span class="uc-info-value" :class="expiresAt ? (expired ? 'bad' : 'ok') : 'warn'">{{ expiresAt || '—' }}</span>
                  </div>
                  <div class="uc-info-item">
                    <span class="uc-info-label">{{ $t('UserCenter.Field.MyPoints') }}</span>
                    <span class="uc-info-value ok">{{ points }}</span>
                  </div>
                  <div class="uc-info-item full">
                    <span class="uc-mac-inline">
                      <span class="uc-info-label">{{ $t('UserCenter.Field.MachineCodeColon') }}</span>
                      <code class="uc-mono">{{ machineId || '-' }}</code>
                      <button v-if="machineId" class="uc-copy" @click="copyText(machineId)">{{ $t('common.copy') }}</button>
                    </span>
                  </div>
                </div>
              </div>
            </section>

            <!-- 折叠区：最近登录硬件信息（2026-11-07 上线；MAC 列表限高滚动，几十个 MAC 也不撑高面板） -->
            <section v-if="loggedIn && lastLogin && (lastLogin.host || lastLoginMacs.length)" class="uc-fold" :class="{ open: hardwareOpen }">
              <button type="button" class="uc-fold-head" :aria-expanded="hardwareOpen ? 'true' : 'false'" @click="hardwareOpen = !hardwareOpen">
                <span class="uc-fold-arrow"></span>
                <span class="uc-fold-title">{{ $t('UserCenter.LastLogin.Title') }}</span>
                <span class="uc-fold-sum">
                  <span v-if="lastLoginMacs.length" class="uc-fold-chip">{{ $t('UserCenter.LastLogin.MacCount', { n: lastLoginMacs.length }) }}</span>
                </span>
              </button>
              <div v-show="hardwareOpen" class="uc-fold-body">
                <div v-if="lastLogin.host" class="uc-lastlogin-row">
                  <span class="uc-info-label">{{ $t('UserCenter.LastLogin.Host') }}</span>
                  <code class="uc-mono">{{ lastLogin.host }}</code>
                </div>
                <div v-if="lastLoginMacs.length" class="uc-mac-list">
                  <div v-for="(mac, i) in lastLoginMacs" :key="i" class="uc-lastlogin-row">
                    <span class="uc-info-label">{{ lastLoginMacs.length > 1 ? $t('UserCenter.LastLogin.MacIndex', { n: i + 1 }) : $t('UserCenter.LastLogin.Mac') }}</span>
                    <code class="uc-mono">{{ mac }}</code>
                    <button class="uc-copy" @click="copyText(mac)">{{ $t('common.copy') }}</button>
                  </div>
                </div>
                <div v-if="lastLogin.loginAt" class="uc-lastlogin-row">
                  <span class="uc-info-label">{{ $t('UserCenter.LastLogin.LoginAt') }}</span>
                  <span class="uc-info-value">{{ lastLogin.loginAt }}</span>
                </div>
                <div v-if="lastLogin.ip" class="uc-lastlogin-row">
                  <span class="uc-info-label">{{ $t('UserCenter.LastLogin.Ip') }}</span>
                  <span class="uc-info-value">{{ lastLogin.ip }}</span>
                </div>
              </div>
            </section>

            <!-- 旧版未签名授权：个人信息页直接提示并跳转升级 -->
            <div v-if="hasActivation && licenseVersion !== '2'" class="uc-renew-hint">
              {{ $t('UserCenter.Hint.LegacyLicenseUpgrade') }}
              <button class="uc-btn small" @click="tab = 'activate'">{{ $t('UserCenter.Action.UpgradeLicense') }}</button>
            </div>

            <!-- 激活码查看 / 解绑 / 退出登录 -->
            <div class="uc-profile-actions">
              <span v-if="loggedIn && points >= redeemCost" class="uc-redeem-inline">
                <input v-model.number="redeemMonthsGui" type="number" min="1" max="120" class="uc-input uc-redeem-months" :title="$t('UserCenter.Field.RedeemMonths')">
                <span class="uc-redeem-hint">{{ $t('UserCenter.Label.Months') }}</span>
                <button class="uc-btn small warn" :disabled="redeeming || points < (redeemMonthsGui * redeemCost)" @click="doRedeemPoints">
                  {{ redeeming ? $t('UserCenter.Status.Redeeming') : $t('UserCenter.Label.RedeemVip', { points: redeemMonthsGui * redeemCost }) }}
                </button>
              </span>
              <button v-if="loggedIn && !hasActivation && !genMode" class="uc-btn small" @click="openGenerate">{{ $t('UserCenter.Action.GenerateCode') }}</button>
              <button v-if="hasActivation || platformHasCode" class="uc-btn small" @click="toggleLicense">
                {{ showLicense ? $t('UserCenter.Action.HideCode') : $t('UserCenter.Action.ShowCode') }}
              </button>
              <button v-if="hasActivation || platformHasCode" class="uc-btn small danger" :disabled="!loggedIn" @click="doUnbind">
                {{ arm === 'unbind' ? $t('UserCenter.Action.ConfirmUnbindAgain') : $t('UserCenter.Action.UnbindMachine') }}
              </button>
              <button class="uc-btn small danger-outline" @click="doLogout">
                {{ arm === 'logout' ? $t('UserCenter.Action.ConfirmLogoutAgain') : $t('UserCenter.Action.Logout') }}
              </button>
            </div>
            <!-- 生成激活码：用户输入/确认机器码 -->
            <div v-if="genMode" class="uc-gen">
              <label class="uc-gen-label">{{ $t('UserCenter.Hint.MachineCode') }}</label>
              <div v-if="!hasActivation" class="uc-gen-remain">剩余可绑定机器：{{ remainingBindings }}/5（30 天滚动）</div>
              <div class="uc-gen-row">
                <input v-model="genMachine" class="uc-input mono" maxlength="32" :placeholder="$t('UserCenter.Ph.MachineCode')">
                <button class="uc-btn small" :disabled="busy" @click="confirmGenerate">{{ $t('UserCenter.Action.ConfirmGenerate') }}</button>
                <button class="uc-btn small danger-outline" @click="genMode = false">{{ $t('common.cancel') }}</button>
              </div>
            </div>
            <textarea v-if="showLicense && (hasActivation || platformHasCode)" class="uc-input mono uc-textarea" rows="5" readonly>{{ activationCode }}</textarea>
            <div v-if="showLicense && (hasActivation || platformHasCode) && !activationCode" class="uc-live-empty">
              {{ $t('UserCenter.Alert.LicenceUnavailable') }}
            </div>

            <!-- 登录后实时 TOTP（管理员已生成激活码即可显示，不依赖本地激活） -->
            <div v-if="platformOtp && (hasActivation || platformHasCode)" class="uc-live-otp">
              <div class="uc-live-label">{{ $t('UserCenter.Field.CurrentCode') }}</div>
              <div class="uc-live-code">{{ platformOtp }}</div>
              <div class="uc-live-count">{{ otpLeft }}s 内有效</div>
            </div>

            <!-- VIP待续期：登录状态下在个人信息内直接续期（2026-12-02：TOTP 输入框常驻，
                 内网用户无需等联网交换失败回退即可直接离线续期） -->
            <div v-if="needsRenewal" class="uc-renew">
              <div class="uc-renew-title">{{ $t('UserCenter.Label.VipPendingRenewSaved', { month: activatedMonth }) }}</div>
              <button class="uc-btn primary" :disabled="busy" @click="doRenew">{{ $t('UserCenter.Action.RenewNow') }}</button>
              <input v-model="act.otp" class="uc-input mono" maxlength="6" :placeholder="$t('UserCenter.Ph.CodeToRenew')" @keyup.enter="doActivate">
              <button class="uc-btn primary" :disabled="busy" @click="doActivate">{{ $t('UserCenter.Action.RenewWithTotp') }}</button>
              <div class="uc-renew-hint">{{ $t('UserCenter.Hint.AutoRenew') }}</div>
            </div>
          </div>

          <!-- ===== 申请扫描域名/IP解封（2026-11-09，见 CLAUDE.md 3.1044）===== -->
          <!-- 拖拽投放挂在**整个申请表**上（不只是上传区）：用户拖歪了也不会把文件落到窗口上
               —— 渲染层没有兜底时，落在页面空白处的文件会让 Electron 直接导航到 file://。 -->
          <div v-if="tab === 'unblock'" class="uc-form uc-unblock" :class="{ 'uc-drop-active': dragOver }"
               @dragenter.prevent="dragOver = true"
               @dragover.prevent="dragOver = true"
               @dragleave.prevent="onDragLeave"
               @drop.prevent="onEvidenceDrop">
            <div class="uc-unblock-hint">{{ $t('UserCenter.Unblock.Hint') }}</div>

            <!-- 已解封清单（去重叠加累计值） -->
            <div v-if="unblockList.length" class="uc-unblock-cur">
              <span class="uc-info-label">{{ $t('UserCenter.Unblock.CurrentList', { n: unblockList.length }) }}</span>
              <span v-for="e in unblockList" :key="e.value" class="uc-unblock-tag mono">{{ e.value }}</span>
            </div>

            <label class="uc-gen-label">{{ $t('UserCenter.Unblock.Targets') }}</label>
            <textarea v-model="unblockForm.targets" class="uc-input mono uc-textarea short" rows="3" :placeholder="$t('UserCenter.Unblock.TargetsPh')"></textarea>

            <label class="uc-gen-label">{{ $t('UserCenter.Unblock.Reason') }}</label>
            <textarea v-model="unblockForm.reason" class="uc-input uc-textarea short" rows="3" :placeholder="$t('UserCenter.Unblock.ReasonPh')"></textarea>

            <label class="uc-gen-label">{{ $t('UserCenter.Unblock.Evidence') }}</label>
            <!-- 证据材料上传（2026-11-11 美化）：原生 file 控件只有一行灰字 + 「选择文件」，
                 与整块面板的设计语言完全不搭；改为拖拽 / 点击两用的虚线上传区 + 文件卡片列表。 -->
            <div class="uc-upload" :class="{ drag: dragOver, full: unblockForm.evidence.length >= 5 }">
              <input ref="evidenceInput" type="file" class="uc-upload-input" multiple @change="onUnblockEvidencePick">
              <button type="button" class="uc-upload-btn" @click="pickEvidence">
                <span class="uc-upload-icon">
                  <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor"
                       stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                    <path d="M12 16V4" /><path d="m7 9 5-5 5 5" /><path d="M4 16v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
                  </svg>
                </span>
                <span class="uc-upload-text">
                  <span class="uc-upload-title">{{ $t('UserCenter.Unblock.ChooseFile') }}</span>
                  <span class="uc-upload-sub">{{ $t('UserCenter.Unblock.DropHint') }}</span>
                </span>
              </button>
              <div v-if="unblockForm.evidence.length" class="uc-file-list">
                <div v-for="(f, i) in unblockForm.evidence" :key="i" class="uc-file-item">
                  <span class="uc-file-ico">FILE</span>
                  <span class="uc-file-name" :title="f.name">{{ f.name }}</span>
                  <span class="uc-file-size">{{ formatFileSize(f.size) }}</span>
                  <button type="button" class="uc-file-del" :title="$t('common.delete')"
                          @click="unblockForm.evidence.splice(i, 1)">&times;</button>
                </div>
              </div>
            </div>
            <div class="uc-unblock-hint small">{{ $t('UserCenter.Unblock.EvidenceHint') }}</div>

            <button class="uc-btn primary" :disabled="unblockBusy" @click="doUnblockApply">
              {{ unblockBusy ? $t('UserCenter.Status.Submitting') : $t('UserCenter.Unblock.Submit') }}
            </button>
            <div v-if="unblockMsg" class="uc-msg" :class="unblockMsgErr ? 'err' : 'ok'">{{ unblockMsg }}</div>

            <!-- 我的申请记录 -->
            <div v-if="unblockApps.length" class="uc-unblock-apps">
              <div class="uc-gen-label">{{ $t('UserCenter.Unblock.MyApps') }}</div>
              <div v-for="a in unblockApps" :key="a.id" class="uc-unblock-app">
                <span class="uc-unblock-app-status" :class="'st-' + a.status">{{ unblockStatusText(a.status) }}</span>
                <span class="mono uc-unblock-app-targets">{{ (a.targets || []).map((x: any) => x.v).join('、') }}</span>
                <span class="uc-unblock-app-time">{{ a.createdAt }}</span>
              </div>
            </div>
          </div>

          <!-- ===== 离线激活 ===== -->
          <div v-if="tab === 'activate'" class="uc-form">
            <!-- 只读当前机器码：用户需把此码告知管理员生成激活码 -->
            <div class="uc-mac-row">
              <span class="uc-mac-label">{{ $t('UserCenter.Label.CurrentMachineCode') }}</span>
              <code class="uc-mac">{{ machineId || $t('UserCenter.Status.Fetching') }}</code>
              <button v-if="machineId" class="uc-copy" @click="copyText(machineId)">{{ $t('common.copy') }}</button>
            </div>
            <div class="uc-act-status">
              <span class="uc-status-chip" :class="actChipClass">{{ actChipText }}</span>
              <span v-if="failedCount" class="uc-status-chip bad">连续错误 {{ failedCount }}/10</span>
            </div>

            <!-- 已激活（本月）→ 信息卡：无需再输入激活码，激活码由控制器保存 -->
            <div v-if="actState === 'active'" class="uc-active-card">
              <div class="uc-active-row"><span>{{ $t('UserCenter.Field.Username') }}</span><b>{{ username }}</b></div>
              <div class="uc-active-row">
                <span>{{ $t('UserCenter.Field.VipStatus') }}</span>
                <span class="uc-vip-pill" :class="vip === 1 ? 'pill-vip' : 'pill-normal'">{{ vip === 1 ? $t('UserCenter.Role.Vip') : $t('UserCenter.Role.Normal') }}</span>
              </div>
              <div class="uc-active-row"><span>{{ $t('UserCenter.Field.VipExpiry') }}</span><b>{{ expiresAt || '—' }}</b></div>
              <div class="uc-active-row"><span>{{ $t('UserCenter.Field.MachineCode') }}</span><code class="uc-mac">{{ machineId }}</code></div>
              <div class="uc-active-actions">
                <button class="uc-btn small" @click="showLicense = !showLicense">{{ showLicense ? $t('UserCenter.Action.HideCode') : $t('UserCenter.Action.ShowCode') }}</button>
                <button class="uc-btn small danger" :disabled="!loggedIn" @click="doUnbind">{{ $t('UserCenter.Action.UnbindMachine') }}</button>
              </div>
              <textarea v-if="showLicense" class="uc-input mono uc-textarea" rows="5" readonly>{{ activationCode }}</textarea>
            </div>

            <!-- 旧版未签名授权 → 粘贴平台重新签发的新版授权文本 + 验证码完成升级 -->
            <div v-else-if="actState === 'upgrade'" class="uc-form">
              <div class="uc-renew-hint">{{ $t('UserCenter.Hint.LegacyLicenseUpgrade') }}</div>
              <div class="uc-field">
                <label>{{ $t('UserCenter.Field.ActivationCode') }}</label>
                <textarea v-model="act.code" class="uc-input mono uc-textarea" rows="5"
                          :placeholder="$t('UserCenter.Ph.PasteLicence')"></textarea>
              </div>
              <button v-if="loggedIn" class="uc-btn small" :disabled="busy" @click="fetchUpgradedLicense">
                {{ $t('UserCenter.Action.FetchUpgradedLicense') }}
              </button>
              <div class="uc-field">
                <label>{{ $t('UserCenter.Field.PlatformCode') }}</label>
                <input v-model="act.otp" class="uc-input mono" maxlength="6" :placeholder="$t('UserCenter.Ph.VerificationCode')" @keyup.enter="doActivate">
              </div>
              <button class="uc-btn primary" :disabled="busy" @click="doActivate">{{ $t('UserCenter.Action.UpgradeLicense') }}</button>
            </div>

            <!-- VIP待续期（超过 1 个月未续期）→ 联网交换 + TOTP 离线续期双通道（输入框常驻，2026-12-02） -->
            <div v-else-if="actState === 'renew'" class="uc-form">
              <button class="uc-btn primary" :disabled="busy" @click="doRenew">{{ $t('UserCenter.Action.RenewNow') }}</button>
              <div class="uc-field">
                <label>{{ $t('UserCenter.Field.PlatformCodeSaved') }}</label>
                <input v-model="act.otp" class="uc-input mono" maxlength="6" :placeholder="$t('UserCenter.Ph.VerificationCode')" @keyup.enter="doActivate">
              </div>
              <button class="uc-btn primary" :disabled="busy" @click="doActivate">{{ $t('UserCenter.Action.RenewWithTotp') }}</button>
              <div class="uc-renew-hint">{{ $t('UserCenter.Hint.AutoRenew') }}</div>
            </div>

            <!-- 首次激活（未激活/解绑后）→ 授权文本 + 验证码 -->
            <div v-else-if="actState === 'none'" class="uc-form">
              <div class="uc-field">
                <label>{{ $t('UserCenter.Field.ActivationCode') }}</label>
                <textarea v-model="act.code" class="uc-input mono uc-textarea" rows="5"
                          :placeholder="$t('UserCenter.Ph.PasteLicence')"></textarea>
              </div>
              <div class="uc-field">
                <label>{{ $t('UserCenter.Field.PlatformCode') }}</label>
                <input v-model="act.otp" class="uc-input mono" maxlength="6" :placeholder="$t('UserCenter.Ph.VerificationCode')" @keyup.enter="doActivate">
              </div>
              <button class="uc-btn primary" :disabled="busy" @click="doActivate">{{ $t('UserCenter.Action.OfflineActivate') }}</button>
            </div>

            <!-- 锁定 / VIP 已到期 -->
            <div v-else class="uc-live-empty">
              {{ actState === 'locked'
                  ? $t('UserCenter.Alert.CodeLockedDetail')
                  : $t('UserCenter.Alert.VipExpiredDetail', { date: expiresAt }) }}
            </div>

            <!-- 在线实时验证码（已登录且有激活码时展示，倒计时自动刷新） -->
            <div v-if="platformOtp && hasActivation" class="uc-live-otp">
              <div class="uc-live-label">{{ $t('UserCenter.Field.CurrentCode') }}</div>
              <div class="uc-live-code">{{ platformOtp }}</div>
              <div class="uc-live-count">{{ otpLeft }}s 内有效</div>
            </div>
            <div v-if="!loggedIn && actState === 'none'" class="uc-live-empty">{{ $t('UserCenter.Hint.OfflineActivate') }}</div>
          </div>
        </div>

        <!-- 提示信息 -->
        <transition name="uc-fade">
          <div v-if="msg" class="uc-msg" :class="msgErr ? 'err' : 'ok'">{{ msg }}</div>
        </transition>
      </div>
      </transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { eventBus } from '@/components/js/utils/eventBus'


const { t, locale } = useI18n()
const props = withDefaults(defineProps<{ collapsed?: boolean }>(), { collapsed: false })

// ===== 状态 =====
const barRef = ref<HTMLElement | null>(null)
const panelRef = ref<HTMLElement | null>(null)
// 弹窗固定定位（Teleport 到 body，避免被侧栏 overflow 裁剪或右侧内容遮挡）
// maxHeight：面板锚在用户栏上方、自底向上展开，高度必须被"用户栏顶部到窗口顶端"这段空间钳住，
// 否则内容一多（典型是云端记录了几十个 MAC）顶部的标题/标签页会被顶出可视区——那正是
// 「申请解封标签点不了」的真实原因（2026-11-11 定位并修复）。
const panelStyle = reactive({ left: '0px', bottom: '0px', maxHeight: '' })
const open = ref(false)
const tab = ref<'login' | 'register' | 'forgot' | 'activate' | 'profile' | 'unblock'>('login')
const busy = ref(false)
const msg = ref('')
const msgErr = ref(false)
// 个人信息页两个折叠区的展开态（2026-11-11）：默认收起，面板高度才可控
const accountOpen = ref(false)
const hardwareOpen = ref(false)

// 用户档案（VulnGetProfile 返回）
const loggedIn = ref(false)
const username = ref('')
const userId = ref(0)
const vip = ref(0) // 用户 VIP 权限（登录=平台用户权限；离线=授权文本权限）
const points = ref(0)             // 当前积分（绑定用户；分享 POC 审核通过后到账）
const redeemCost = ref(30)        // 兑换 VIP 所需积分（后台可配置，默认 30）
const redeemMonths = ref(1)       // 兑换得到的 VIP 月数（后台可配置，默认 1）
const redeemMonthsGui = ref(1)    // 用户选择的一次兑换月数（最低 1 个月）
const redeeming = ref(false)      // 积分兑换中
const machineId = ref('')
const activatedMonth = ref('')
const expiresAt = ref('')
const hasActivation = ref(false)
const licenseVersion = ref('') // 授权文本版本：'2'=平台签名新版；其它/空=旧版待升级
const activationCode = ref('')
const platformHasCode = ref(false)
const remainingBindings = ref(5)
const activationStatus = ref('') // valid / expired / locked / invalid / unknown（平台在线校验结果）
const locked = ref(false)
const failedCount = ref(0)
const platformOtp = ref('')
const otpExpiresIn = ref(0)
const otpLeft = ref(0)

// 云端最近登录硬件轨迹（2026-11-07）：控制器登录/token 保活时上报云端 {"host","macs"}，
// VulnGetProfile 搭 /api/v1/me 的车带回；web 浏览器登录不更新硬件明细（host/macs 为空）
interface LastLoginInfo { loginAt?: string; ip?: string; machineId?: string; host?: string; macs?: string[] }
const lastLogin = ref<LastLoginInfo | null>(null)
const lastLoginMacs = computed<string[]>(() => (lastLogin.value?.macs || []).filter(Boolean))

// 表单（2026-10-05：注册去掉 confirm（二次确认密码），改小眼睛 + 邮箱验证码）
const form = ref({ username: '', password: '', email: '', emailCode: '' })
const showPwd = ref(false)      // 小眼睛：密码明文/密文切换
const mailEnabled = ref(false)  // 平台是否开启邮箱验证码（控制器透传 VulnService 的能力）
const resetURL = ref('')        // 平台找回密码页地址（2026-11-03：用系统浏览器打开）
const codeTTL = ref(300)        // 验证码有效期（秒；平台可配置，默认 5 分钟）
const codeTTLMinutes = computed(() => Math.max(1, Math.round(codeTTL.value / 60)))
const codeLeft = ref(0)         // 验证码重发倒计时（秒）
let codeTimer: number | undefined
const act = ref({ code: '', otp: '' })
const showLicense = ref(false) // 已激活状态下是否显示激活码（控制器保存的授权文本）
const arm = ref('')            // 二次确认：'logout' | 'unbind' | ''
const genMode = ref(false)     // 生成激活码：是否显示机器码输入
const genMachine = ref('')     // 生成激活码使用的机器码

// 续期联网交换看门狗（2026-12-02）：内网/平台不可达时控制器侧在线交换可能一直不回包，
// busy 永远不释放、「立即续期」按钮永远是被按下的状态。超过 RENEW_WATCHDOG_MS 没等到
// VulnRenewActivationResult 就放行 busy 并提示直接 TOTP 离线续期（输入框已常驻）。
const RENEW_WATCHDOG_MS = 10000
let renewWatchdog: number | undefined

// 续期弹窗：本次启动关闭后不再自动弹出（模块级变量，重启应用后重置）
let renewalDismissed = false

const avatarChar = computed(() => (barName.value !== '' ? barName.value.charAt(0).toUpperCase() : t('UserCenter.Label.People')))
// 顶栏身份显示（2026-11-12 用户需求）：离线激活（未登录但已激活）也要显示用户名，
// 副标题显示离线激活状态——而不是恒显示「用户中心 / 登录」两个死字面。
// 用户名来自档案回包（控制器在未登录但本地已激活时回 ActivationState.Username）；
// 激活被平台判无效时控制器清 hasActivation → 自动回落「用户中心 / 登录」。
const offlineActivated = computed(() => !loggedIn.value && hasActivation.value && !!username.value);
const barName = computed(() => {
  if (loggedIn.value && username.value) return username.value;
  if (offlineActivated.value) return username.value;
  return '';
});
const barSub = computed(() => {
  if (loggedIn.value) {
    if (locked.value) return t('UserCenter.Alert.CodeLocked');
    if (needsRenewal.value) return t('UserCenter.Status.VipNeedsRenewal');
    return activatedMonth.value ? t('UserCenter.Label.CertifiedAt', { date: activatedMonth.value }) : t('UserCenter.Status.Unused');
  }
  if (offlineActivated.value) {
    return activatedMonth.value
      ? t('UserCenter.Label.CertifiedAt', { date: activatedMonth.value })
      : t('UserCenter.Action.OfflineActivate');
  }
  return t('UserCenter.LoginTitle');
});
// VIP 是否已到期（只影响 VIP 功能，不影响账号登录）
const expired = computed(() => !!expiresAt.value && new Date(expiresAt.value.replace(' ', 'T')).getTime() < Date.now())

// 本地当前月份（yyyy-MM）
function currentMonth(): string {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}

// 激活状态机：none=未激活 locked=已锁定 vipExpired=VIP已到期 renew=待续期 active=本月已激活
// upgrade=旧版未签名授权（需粘贴平台重新签发的新版文本重新激活一次）
const needsRenewal = computed(() =>
  hasActivation.value && !locked.value && !expired.value && activatedMonth.value !== currentMonth())
const actState = computed(() => {
  if (locked.value) return 'locked'
  if (!hasActivation.value) return 'none'
  if (activationStatus.value === 'invalid') return 'none'
  if (licenseVersion.value !== '2') return 'upgrade'
  if (activationStatus.value === 'expired') return 'renew'
  if (expired.value) return 'vipExpired'
  if (needsRenewal.value) return 'renew'
  return 'active'
})
const actChipText = computed(() => {
  if (actState.value === 'locked') return t('UserCenter.Alert.CodeLocked')
  if (activationStatus.value === 'invalid') return t('UserCenter.Alert.CodeInvalid')
  if (activationStatus.value === 'expired') return t('UserCenter.Alert.CodeExpired')
  if (actState.value === 'vipExpired') return t('UserCenter.Status.VipExpired')
  if (actState.value === 'upgrade') return t('UserCenter.Label.LegacyLicenseUpgrade')
  if (actState.value === 'renew') return t('UserCenter.Label.VipPendingRenew', { month: activatedMonth.value })
  if (actState.value === 'active') return t('UserCenter.Label.ActivatedThisMonth', { month: activatedMonth.value })
  return t('UserCenter.Status.NotActivated')
})
const actChipClass = computed(() => {
  if (actState.value === 'active') return 'ok'
  if (actState.value === 'renew' || actState.value === 'upgrade') return 'warn'
  return 'bad'
})

let unsubscribeTcp: (() => void) | null = null
let unsubscribeEvent: (() => void) | null = null
let unsubTcpStatus: (() => void) | null = null
let profileTimer: any = null
let countdownTimer: any = null

// ===== TCP 接收 =====
// 本组件订阅的是 tcpBus 的 'user_center' 频道，而 tcpBus 是**扇出**广播：
// 全系统每一帧 TCP 数据都会走到这里（不只是用户中心的登录/注册回包）。
// 因此这里**不能**直接 JSON.parse —— 任何一帧非本模块的数据（大负载被拆坏、
// 或 body 里含两段 JSON）都会抛 "Unexpected non-whitespace character after JSON"，
// 在控制台刷出一条与用户中心毫无关系的报错（2026-09-23 实测）。
// 统一改走 tcpBus.parseData（全局共用的安全解析：解码 → JSON.parse → 失败返回 null）。
function onTcpData(_c1: any, _c2: any, _c3: any, _c4: any, _src: any, data: any): void {
  try {
    const m = tcpBus.parseData(data)
    if (!m || typeof m !== 'object' || !m.CommandA) return   // 非本模块的数据：静默跳过
    const d = m.Data || {}

    if (m.CommandA === 'VulnGetMachineIdResult') {
      // 机器码快路径回包（2026-11-07）：立即填充，离线激活页不再等档案回包
      if (d.machineId) machineId.value = d.machineId
      return
    }

    if (m.CommandA === 'VulnLoginResult') {
      busy.value = false
      if (d.success) {
        loggedIn.value = true
        username.value = d.username || form.value.username
        msg.value = t('UserCenter.Alert.LoginOk')
        msgErr.value = false
        form.value.password = ''
        form.value.emailCode = ''
        tab.value = 'profile'
        refreshProfile(true)
        eventBus.emit('user-center-logged-in', username.value)
      } else {
        msg.value = d.error || t('UserCenter.Alert.LoginFailed')
        msgErr.value = true
      }
    } else if (m.CommandA === 'VulnRegisterResult') {
      busy.value = false
      if (d.success) {
        msg.value = d.message || t('UserCenter.Alert.RegisterOk')
        msgErr.value = false
        form.value.password = ''
        form.value.emailCode = ''
        tab.value = 'login'
      } else {
        msg.value = d.error || t('UserCenter.Alert.RegisterFailed')
        msgErr.value = true
        // 平台开启邮箱验证码时，服务端会明确提示「邮箱服务未启用/邮箱必填」等
        if (String(d.error || '').includes('邮箱')) mailEnabled.value = true
      }
    } else if (m.CommandA === 'VulnAuthOptionsResult') {
      if (d.success) {
        mailEnabled.value = !!d.mailEnabled
        resetURL.value = typeof d.resetURL === 'string' ? d.resetURL : ''
        codeTTL.value = typeof d.codeTTL === 'number' && d.codeTTL > 0 ? d.codeTTL : 300
      }
    } else if (m.CommandA === 'VulnSendEmailCodeResult') {
      busy.value = false
      if (d.success) {
        msg.value = d.message || t('UserCenter.Alert.CodeSent')
        msgErr.value = false
        startCodeCountdown()
      } else {
        msg.value = d.error || t('UserCenter.Alert.CodeSendFailed')
        msgErr.value = true
      }
    } else if (m.CommandA === 'VulnResetPasswordResult') {
      busy.value = false
      if (d.success) {
        msg.value = d.message || t('UserCenter.Alert.ResetOk')
        msgErr.value = false
        form.value.password = ''
        form.value.emailCode = ''
        tab.value = 'login'
      } else {
        msg.value = d.error || t('UserCenter.Alert.ResetFailed')
        msgErr.value = true
      }
    } else if (m.CommandA === 'VulnLogoutResult') {
      clearLogoutWatchdog()
      busy.value = false
      resetProfile()
      msg.value = t('UserCenter.Alert.LogoutOk')
      msgErr.value = false
      tab.value = 'login'
      closePanel() // 关闭面板，避免残留状态导致输入不可用
      eventBus.emit('user-center-logged-out')
    } else if (m.CommandA === 'VulnGetProfileResult') {
      profileSettled()
      initialProfileFetched = true // 启动补拉完成：后续重连/广播不再重复拉（2026-11-05）
      const wasLoggedIn = loggedIn.value
      loggedIn.value = !!d.loggedIn
      username.value = d.username || ''
      userId.value = d.userId || 0
      vip.value = d.vip || 0
      points.value = typeof d.points === 'number' ? d.points : 0
      redeemCost.value = typeof d.redeemCost === 'number' ? d.redeemCost : 30
      redeemMonths.value = typeof d.redeemMonths === 'number' ? d.redeemMonths : 1
      machineId.value = d.machineId || ''
      activatedMonth.value = d.activatedMonth || ''
      expiresAt.value = d.expiresAt || ''
      hasActivation.value = !!d.hasActivation
      licenseVersion.value = d.licenseVersion || ''
      activationCode.value = d.activationCode || ''
      platformHasCode.value = !!d.platformHasCode
      remainingBindings.value = typeof d.remainingBindings === 'number' ? d.remainingBindings : remainingBindings.value
      lastLogin.value = (d.lastLogin && typeof d.lastLogin === 'object') ? d.lastLogin as LastLoginInfo : null
      activationStatus.value = d.activationStatus || ''
      locked.value = !!d.locked
      failedCount.value = d.failedCount || 0
      platformOtp.value = d.platformOtp || ''
      otpExpiresIn.value = d.otpExpiresIn || 0
      otpLeft.value = d.otpExpiresIn || 60
      // 已激活且未锁定时清空激活码输入框（月度续期只输验证码）；锁定时/旧版待升级时保留，
      // 后者需要用户粘贴或从平台取回新版授权文本再激活。
      if (activatedMonth.value && !locked.value && licenseVersion.value === '2') act.value.code = ''
      // 档案到达后校正当前 tab：登录态/离线激活态都切到「个人信息」，未认证留在登录
      if (loggedIn.value && tab.value === 'login') tab.value = 'profile'
      else if (!loggedIn.value && hasActivation.value && (tab.value === 'login' || tab.value === 'register')) tab.value = 'profile'
      // 控制器提示"会话因机器绑定不符被丢弃"（配置目录从别的机器拷贝过来）：
      // 明确告诉用户为什么进了内网就不是登录状态，而不是让人以为程序坏了
      if (d.sessionDropped) {
        msg.value = t('UserCenter.Alert.SessionDropped')
        msgErr.value = true
      } else if (d.sessionExpired) {
        // 平台以 401/403 明确拒绝当前 token：控制器已清会话，这里立即切到登录页并提示，
        // 避免用户中心继续显示"已登录"而实际所有在线操作都在失败。
        msg.value = t('UserCenter.Alert.SessionExpired')
        msgErr.value = true
        tab.value = 'login'
        if (wasLoggedIn) eventBus.emit('user-center-logged-out')
      }
      // 登录态「变化沿」广播（2026-11-06）：启动补拉发现控制器会话**已登录**时，把登录态
      // 同步给全面板（VulnList.marketLoggedIn / POC 市场对比刷新 / 各 pending 分享重试）——
      // 旧实现只在用户**动作**登录时广播，启动即有会话的面板们永远停在"未登录"认知。
      // 去重：登录动作已在 VulnLoginResult 分支 emit 过，其后的档案回包 wasLoggedIn 已为
      // true ⇒ 无沿 ⇒ 不重复；sessionExpired 分支已自带登出 emit，此处排除防双发。
      if (!wasLoggedIn && loggedIn.value) eventBus.emit('user-center-logged-in', username.value)
      else if (wasLoggedIn && !loggedIn.value && !d.sessionExpired) eventBus.emit('user-center-logged-out')
      maybeAutoOpenRenewal()
    } else if (m.CommandA === 'VulnRedeemPointsResult') {
      // 积分兑换 VIP 结果：成功后刷新档案（积分/到期时间实时更新）
      redeeming.value = false
      if (d.needLogin) {
        msg.value = t('UserCenter.Alert.LoginFirst')
        msgErr.value = true
      } else if (d.success) {
        points.value = d.points || 0
        expiresAt.value = d.vipExpires || expiresAt.value
        vip.value = d.vip || vip.value
        refreshProfile(true) // 重新拉取档案
        msg.value = d.message || t('UserCenter.Alert.RedeemOk')
        msgErr.value = false
      } else {
        msg.value = d.error || t('UserCenter.Alert.RedeemFailed')
        msgErr.value = true
      }
    } else if (m.CommandA === 'UnblockApplyResult') {
      // 解封申请提交结果（2026-11-09，见 CLAUDE.md 3.1044）
      unblockBusy.value = false
      if (d.needLogin) {
        unblockMsg.value = t('UserCenter.Unblock.ErrNeedLogin')
        unblockMsgErr.value = true
      } else if (d.success) {
        unblockMsg.value = d.message || t('UserCenter.Unblock.OkSubmitted')
        unblockMsgErr.value = false
        unblockForm.targets = ''
        unblockForm.reason = ''
        unblockForm.evidence = []
        if (Array.isArray(d.unblocked)) unblockList.value = d.unblocked
        loadUnblockMyList() // 刷新申请记录
      } else {
        unblockMsg.value = d.error || t('UserCenter.Unblock.ErrSubmitFailed')
        unblockMsgErr.value = true
      }
    } else if (m.CommandA === 'UnblockMyListResult') {
      // 我的申请记录 + 已解封清单（2026-11-09）
      if (d.success) {
        unblockApps.value = Array.isArray(d.data) ? d.data : []
        unblockList.value = Array.isArray(d.unblocked) ? d.unblocked : []
      } else if (!d.needLogin && d.error) {
        unblockMsg.value = d.error
        unblockMsgErr.value = true
      }
    } else if (m.CommandA === 'OfflineActivateResult') {
      busy.value = false
      if (d.success) {
        msg.value = d.message || t('UserCenter.Alert.ActivateOk')
        msgErr.value = false
        act.value.otp = ''
        act.value.code = ''
        refreshProfile(true)
      } else {
        msg.value = d.error || t('UserCenter.Alert.ActivateFailed')
        msgErr.value = true
      }
    } else if (m.CommandA === 'VulnUnbindMachineResult') {
      const d = m.Data || {}
      if (d.success) {
        msg.value = d.message || t('UserCenter.Alert.MachineUnbound')
        msgErr.value = false
        showLicense.value = false
        refreshProfile(true)
      } else {
        msg.value = d.error || t('UserCenter.Alert.UnbindFailed')
        msgErr.value = true
      }
    } else if (m.CommandA === 'VulnGenerateActivationResult') {
      const d = m.Data || {}
      busy.value = false
      if (d.success) {
        activationCode.value = d.activationCode || ''
        if (actState.value === 'upgrade') act.value.code = d.activationCode || ''
        showLicense.value = true
        genMode.value = false
        if (typeof d.remainingBindings === 'number') remainingBindings.value = d.remainingBindings
        msg.value = d.exists ? t('UserCenter.Label.CodeReadOnly') : (d.message || t('UserCenter.Alert.CodeGenerated'))
        msgErr.value = false
        refreshProfile(true)
      } else {
        msg.value = d.error || t('UserCenter.Alert.GenerateFailed')
        msgErr.value = true
      }
    } else if (m.CommandA === 'VulnRenewActivationResult') {
      const d = m.Data || {}
      clearRenewWatchdog()
      busy.value = false
      if (d.success) {
        msg.value = d.message || t('UserCenter.Alert.RenewOk')
        msgErr.value = false
        act.value.otp = ''
        refreshProfile(true)
      } else if (d.needOtp) {
        // 连不上平台 → TOTP 输入框已常驻，直接提示用户输入
        msg.value = d.error || t('UserCenter.Hint.UseTotp')
        msgErr.value = true
      } else {
        msg.value = d.error || t('common.renewFailed')
        msgErr.value = true
      }
    }
  } catch (e) {
    // 走到这里说明是**本模块自己**的处理逻辑出错（解析失败已在 parseData 里吞掉并返回 null）。
    // 记 warn 而非 error：扇出频道里的偶发脏帧不该污染控制台的错误级别。
    console.warn('[用户中心] 处理 TCP 数据异常:', e)
  }
}

// ===== 动作 =====
function toggleOpen(): void {
  open.value = !open.value
  if (open.value) {
    positionPanel()
    // 按当前状态预选 tab：待续期→离线激活页；登录或已离线激活→个人信息；否则→登录
    if (needsRenewal.value) tab.value = 'activate'
    else if (loggedIn.value || hasActivation.value) tab.value = 'profile'
    else tab.value = 'login'
    // 未登录时每次打开都刷新平台能力：SMTP 刚配好也能立刻显示注册邮箱字段/找回密码入口
    if (!loggedIn.value && !hasActivation.value) refreshAuthOptions()
    refreshProfile()
    startTimers()
  } else {
    dismissRenewal()
    stopTimers()
  }
}

// 弹窗定位（2026-11-11）：锚定在底部用户栏上方，并把高度限制在"栏顶到窗口顶部"之间。
// 窗口尺寸变化时重算（否则缩窗口后弹窗上半截会跑出可视区，标签页再次点不到）。
function positionPanel(): void {
  const rect = barRef.value?.getBoundingClientRect()
  if (!rect) return
  panelStyle.left = Math.max(8, rect.left) + 'px'
  panelStyle.bottom = window.innerHeight - rect.top + 8 + 'px'
  panelStyle.maxHeight = Math.max(240, Math.round(rect.top - 16)) + 'px'
}

function onWindowResize(): void {
  if (open.value) positionPanel()
}

// 关闭面板（仅点 X / 外部点击触发）；关闭续期弹窗后本次启动不再自动弹出
function closePanel(): void {
  dismissRenewal()
  open.value = false
  stopTimers()
}

function dismissRenewal(): void {
  if (needsRenewal.value) renewalDismissed = true
}

// 超过 1 个月未续期 → 本次启动自动弹出续期窗口（关闭后不再弹，标识 VIP待续期 可点击）
function maybeAutoOpenRenewal(): void {
  if (renewalDismissed || !needsRenewal.value || open.value) return
  open.value = true
  positionPanel()
  tab.value = loggedIn.value ? 'profile' : 'activate'
  refreshProfile()
  startTimers()
}

function switchTab(name: 'login' | 'register' | 'forgot' | 'activate' | 'profile' | 'unblock'): void {
  tab.value = name
  msg.value = ''
  if (name === 'register' || name === 'forgot') refreshAuthOptions()
  // 申请解封面板：打开时拉一次我的申请记录与已解封清单（2026-11-09，见 CLAUDE.md 3.1044）
  if (name === 'unblock') loadUnblockMyList()
}

// ============================================================
// 申请扫描域名/IP解封（2026-11-09，见 CLAUDE.md 3.1044）
// 链路：本组件 → 控制器 UnblockApply / UnblockMyList 指令（控制器代理平台接口，
// 登录态 Bearer 或激活码 X-License 双通道鉴权）→ 平台 deny-scan/apply|my。
// ============================================================
const unblockForm = reactive<{ targets: string; reason: string; evidence: { name: string; size: number; data: string }[] }>({
  targets: '', reason: '', evidence: [],
})
const unblockBusy = ref(false)
const unblockMsg = ref('')
const unblockMsgErr = ref(false)
const unblockList = ref<{ value: string; etype: string }[]>([])   // 已解封清单（去重叠加累计值）
const unblockApps = ref<any[]>([])                                // 我的申请记录
const evidenceInput = ref<HTMLInputElement | null>(null)           // 隐藏的原生 file 控件（由美化按钮触发）
const dragOver = ref(false)                                        // 拖拽悬停高亮

/** 点击上传区 → 唤起系统文件选择（一次最多再选到 5 个，超出部分由 addEvidenceFiles 拦截并提示） */
function pickEvidence(): void {
  if (unblockForm.evidence.length >= 5) {
    unblockMsg.value = t('UserCenter.Unblock.ErrTooManyFiles')
    unblockMsgErr.value = true
    return
  }
  evidenceInput.value?.click()
}

/** 文件大小展示（KB/MB 自适应，替代原来一律 ceil 成 KB） */
function formatFileSize(n: number): string {
  if (n >= 1024 * 1024) return (n / 1024 / 1024).toFixed(1) + ' MB'
  return Math.max(1, Math.round(n / 1024)) + ' KB'
}

/**
 * 证据材料收集（点击选择与拖拽共用）：单文件 ≤2MB、最多 5 个，转 base64 随申请提交。
 * 2026-11-11：从「input change 里就地处理」抽出来，拖拽入口才能复用同一套约束。
 */
function addEvidenceFiles(files: File[]): void {
  for (const f of files) {
    if (unblockForm.evidence.length >= 5) {
      unblockMsg.value = t('UserCenter.Unblock.ErrTooManyFiles')
      unblockMsgErr.value = true
      break
    }
    if (f.size > 2 * 1024 * 1024) {
      unblockMsg.value = t('UserCenter.Unblock.ErrFileTooLarge', { name: f.name })
      unblockMsgErr.value = true
      continue
    }
    const reader = new FileReader()
    reader.onload = () => {
      const data = String(reader.result || '')
      const comma = data.indexOf(',')
      unblockForm.evidence.push({ name: f.name, size: f.size, data: comma >= 0 ? data.slice(comma + 1) : data })
    }
    reader.readAsDataURL(f)
  }
}

/** 原生 file 控件 change：转交 addEvidenceFiles，并清空 value 允许重复选择同一文件 */
function onUnblockEvidencePick(ev: Event): void {
  const input = ev.target as HTMLInputElement
  addEvidenceFiles(Array.from(input.files || []))
  input.value = ''
}

/** 拖拽投放：与点击选择同一套约束 */
function onEvidenceDrop(ev: DragEvent): void {
  dragOver.value = false
  addEvidenceFiles(Array.from(ev.dataTransfer?.files || []))
}

/** 拖拽离开：只有真正离开整块申请表才取消高亮（在子元素之间移动同样会触发 dragleave） */
function onDragLeave(ev: DragEvent): void {
  const to = ev.relatedTarget as Node | null
  const box = ev.currentTarget as HTMLElement | null
  if (to && box && box.contains(to)) return
  dragOver.value = false
}

/** 提交解封申请 */
function doUnblockApply(): void {
  if (unblockBusy.value) return
  const targets = unblockForm.targets.split(/\n+/).map(x => x.trim()).filter(Boolean)
  if (!targets.length) {
    unblockMsg.value = t('UserCenter.Unblock.ErrTargetsRequired')
    unblockMsgErr.value = true
    return
  }
  unblockBusy.value = true
  unblockMsg.value = ''
  window.api?.TcpSend('MainGui', 'UnblockApply', '', '', JSON.stringify({
    CommandA: 'UnblockApply',
    Data: { targets, reason: unblockForm.reason, evidence: unblockForm.evidence },
  }))
}

/** 拉取我的申请记录与已解封清单 */
function loadUnblockMyList(): void {
  window.api?.TcpSend('MainGui', 'UnblockMyList', '', '', JSON.stringify({ CommandA: 'UnblockMyList', Data: {} }))
}

function unblockStatusText(s: string): string {
  if (s === 'approved') return t('UserCenter.Unblock.StApproved')
  if (s === 'rejected') return t('UserCenter.Unblock.StRejected')
  return t('UserCenter.Unblock.StPending')
}

/** 平台能力探测（2026-10-05）：是否开启邮箱验证码——决定注册/找回密码是否显示邮箱字段。 */
function refreshAuthOptions(): void {
  window.api?.TcpSend('MainGui', 'VulnAuthOptions', '', '',
      JSON.stringify({ CommandA: 'VulnAuthOptions', Data: {} }))
}

/**
 * 找回密码（2026-11-03）：优先用系统浏览器打开会员中心的找回密码页
 * （控制器 VulnAuthOptions 下发 resetURL，?mode=reset 会直接弹出找回弹窗）。
 * 控制器未下发地址（旧版控制器 / 接口失败）时回退到应用内找回表单，不让入口变成死链。
 */
function openResetPage(): void {
  const url = resetURL.value
  if (!url) { switchTab('forgot'); return }
  if (window.api?.openExternal) {
    void window.api.openExternal(url)
    return
  }
  window.open(url, '_blank')
}

function doLogin(): void {
  const name = form.value.username.trim()
  if (!name || !form.value.password) { msg.value = t('UserCenter.Alert.EnterCredentials'); msgErr.value = true; return }
  msg.value = ''
  busy.value = true
  // 注意：GUI→控制器必须用 {CommandA, Data} 两层包裹，控制器按此拆包
  window.api?.TcpSend('MainGui', 'VulnLogin', '', '',
      JSON.stringify({ CommandA: 'VulnLogin', Data: { username: name, password: form.value.password } }))
}

function doRegister(): void {
  const name = form.value.username.trim()
  if (!name || form.value.password.length < 8) { msg.value = t('UserCenter.Alert.NeedCredentials'); msgErr.value = true; return }
  if (mailEnabled.value) {
    if (!form.value.email.trim()) { msg.value = t('UserCenter.Alert.EnterEmail'); msgErr.value = true; return }
    if (!/^[0-9]{6}$/.test(form.value.emailCode.trim())) { msg.value = t('UserCenter.Alert.EnterEmailCode'); msgErr.value = true; return }
  }
  msg.value = ''
  busy.value = true
  window.api?.TcpSend('MainGui', 'VulnRegister', '', '',
      JSON.stringify({
        CommandA: 'VulnRegister',
        Data: {
          username: name, password: form.value.password,
          email: form.value.email.trim(), emailCode: form.value.emailCode.trim(),
          lang: currentLang(), // 邮件模板按界面语言选（中文界面发中文信）
        },
      }))
}

/** 当前界面语言（cn/en）——邮件模板语言跟随它。 */
function currentLang(): string {
  try {
    const l = (locale as any).value ?? String(locale)
    return String(l).toLowerCase().startsWith('zh') || String(l).toLowerCase().startsWith('cn') ? 'cn' : 'en'
  } catch {
    return 'cn'
  }
}

/** 发送邮箱验证码（注册 / 找回密码共用；60 秒重发倒计时）。 */
function doSendCode(purpose: 'register' | 'reset'): void {
  const email = form.value.email.trim()
  if (!email) { msg.value = t('UserCenter.Alert.EnterEmail'); msgErr.value = true; return }
  msg.value = ''
  msgErr.value = false
  busy.value = true
  window.api?.TcpSend('MainGui', 'VulnSendEmailCode', '', '',
      JSON.stringify({ CommandA: 'VulnSendEmailCode', Data: { email, purpose, lang: currentLang() } }))
}

function startCodeCountdown(): void {
  codeLeft.value = 60
  window.clearInterval(codeTimer)
  codeTimer = window.setInterval(() => {
    codeLeft.value--
    if (codeLeft.value <= 0) window.clearInterval(codeTimer)
  }, 1000)
}

/** 找回密码：邮箱 + 验证码 + 新密码。 */
function doResetPassword(): void {
  const email = form.value.email.trim()
  if (!email) { msg.value = t('UserCenter.Alert.EnterEmail'); msgErr.value = true; return }
  if (!/^[0-9]{6}$/.test(form.value.emailCode.trim())) { msg.value = t('UserCenter.Alert.EnterEmailCode'); msgErr.value = true; return }
  if (form.value.password.length < 8) { msg.value = t('UserCenter.Alert.NeedCredentials'); msgErr.value = true; return }
  msg.value = ''
  busy.value = true
  window.api?.TcpSend('MainGui', 'VulnResetPassword', '', '',
      JSON.stringify({
        CommandA: 'VulnResetPassword',
        Data: { email, code: form.value.emailCode.trim(), password: form.value.password },
      }))
}

// 退出登录的"无回包"兜底计时器（见 doLogout 说明）
let logoutTimer: any = null

function doLogout(): void {
  if (logoutTimer) return // 退出请求已在途（等回包/等看门狗），忽略重复点击，避免重复下发
  // 避免 Electron 原生 confirm 阻塞渲染线程：第一次点击进入确认态，第二次才真正退出
  if (arm.value !== 'logout') {
    arm.value = 'logout'
    setTimeout(() => { if (arm.value === 'logout') arm.value = '' }, 3000)
    return
  }
  arm.value = ''
  msg.value = t('UserCenter.Status.LoggingOut')
  msgErr.value = false
  busy.value = true
  // 兜底（2026-10-19）：控制器忙（内网下曾因在线查询超时占满 GUI 命令线程池）或未运行时
  // 回包可能迟迟不到。此前这里发完就完，界面毫无反馈 —— 真机表现就是"点了退出登录、
  // 再点确认，没有任何反应"。现在超时就给出明确提示，用户知道该查控制器日志。
  if (logoutTimer) window.clearTimeout(logoutTimer)
  logoutTimer = window.setTimeout(onLogoutNoResponse, 8000)
  const sent = window.api?.TcpSend('MainGui', 'VulnLogout', '', '', JSON.stringify({ CommandA: 'VulnLogout', Data: {} }))
  // 指令没能交给控制器（IPC/连接异常）时立刻提示，不等兜底计时器
  ;(sent as any)?.catch?.(onLogoutNoResponse)
}

// 退出登录未收到控制器回包：解除忙碌态并提示（回包到达时本函数已被清理，不会误报）
function onLogoutNoResponse(): void {
  if (!logoutTimer) return
  window.clearTimeout(logoutTimer)
  logoutTimer = null
  busy.value = false
  msg.value = t('UserCenter.Alert.LogoutTimeout')
  msgErr.value = true
}

// 退出登录回包到达：清理兜底计时器
function clearLogoutWatchdog(): void {
  if (logoutTimer) {
    window.clearTimeout(logoutTimer)
    logoutTimer = null
  }
}

// 显示/隐藏激活码：授权文本为空（旧版本激活的本地状态）时先刷新档案再展示
function toggleLicense(): void {
  if (!activationCode.value) refreshProfile()
  showLicense.value = !showLicense.value
}

function doActivate(): void {
  const otp = act.value.otp.trim()
  if (!otp) { msg.value = t('UserCenter.Alert.EnterPlatformCode'); msgErr.value = true; return }
  const data: any = { otp }
  if (actState.value === 'none' || actState.value === 'upgrade') {
    // 首次激活 / 旧版升级：必须输入授权文本
    const code = act.value.code.trim()
    if (!code) { msg.value = t('UserCenter.Alert.EnterActivationCode'); msgErr.value = true; return }
    data.activationCode = code
  }
  msg.value = ''
  busy.value = true
  window.api?.TcpSend('MainGui', 'OfflineActivate', '', '', JSON.stringify({ CommandA: 'OfflineActivate', Data: data }))
}

// 续期：优先联网交换新激活码（免 TOTP）；内网连不上平台时由看门狗放行，
// 用户直接用常驻的 TOTP 输入框离线续期
function doRenew(): void {
  msg.value = ''
  busy.value = true
  if (renewWatchdog) window.clearTimeout(renewWatchdog)
  renewWatchdog = window.setTimeout(() => {
    renewWatchdog = undefined
    if (!busy.value) return
    busy.value = false
    msg.value = t('UserCenter.Hint.UseTotp')
    msgErr.value = true
  }, RENEW_WATCHDOG_MS)
  window.api?.TcpSend('MainGui', 'VulnRenewActivation', '', '',
      JSON.stringify({ CommandA: 'VulnRenewActivation', Data: {} }))
}

// 联网交换回包到达（成功/失败都算）：清看门狗
function clearRenewWatchdog(): void {
  if (renewWatchdog) {
    window.clearTimeout(renewWatchdog)
    renewWatchdog = undefined
  }
}

// 解绑本机机器（需登录；解绑后激活码作废）
function doUnbind(): void {
  if (arm.value !== 'unbind') {
    arm.value = 'unbind'
    setTimeout(() => { if (arm.value === 'unbind') arm.value = '' }, 3000)
    return
  }
  arm.value = ''
  window.api?.TcpSend('MainGui', 'VulnUnbindMachine', '', '', JSON.stringify({ CommandA: 'VulnUnbindMachine', Data: {} }))
}

// 登录后自助生成激活码：先让用户确认/输入机器码
function openGenerate(): void {
  genMachine.value = machineId.value || ''
  genMode.value = true
}
// 旧版授权升级：已登录时直接从平台取回（平台会把库存 v1 文本重新签名为 v2），
// 填入升级表单的授权文本框，用户再输入验证码完成激活。
function fetchUpgradedLicense(): void {
  genMachine.value = machineId.value || ''
  confirmGenerate()
}
function confirmGenerate(): void {
  const m = genMachine.value.trim()
  if (!m) { msg.value = t('UserCenter.Alert.EnterMachineCode'); msgErr.value = true; return }
  msg.value = ''
  busy.value = true
  window.api?.TcpSend('MainGui', 'VulnGenerateActivation', '', '',
      JSON.stringify({ CommandA: 'VulnGenerateActivation', Data: { machineId: m } }))
}

// 积分兑换 VIP（消耗 redeemCost 积分 → 延长 redeemMonths 个月，结果由 VulnRedeemPointsResult 处理）
function doRedeemPoints(): void {
  if (redeeming.value) return
  const months = Math.max(1, Math.floor(redeemMonthsGui.value || 1))
  if (months > 120) { msg.value = t('UserCenter.Alert.RedeemMaxMonths'); msgErr.value = true; return }
  const cost = months * redeemCost.value
  if (points.value < cost) {
    msg.value = t('UserCenter.Alert.InsufficientPoints', { points: points.value, cost })
    msgErr.value = true
    return
  }
  redeeming.value = true
  window.api?.TcpSend('MainGui', 'VulnRedeemPoints', '', '', JSON.stringify({ CommandA: 'VulnRedeemPoints', Data: { months } }))
}

// 档案轮询"单飞"（2026-10-19）：面板打开时每 5s 拉一次档案，而档案里含控制器的**在线查询**——
// 平台不可达（纯内网）时单次回包要数秒才到，放任请求堆积会占满控制器的 GUI 命令线程池，
// 用户随后的操作（退出登录等）全都没反应。这里保证同一时刻只有一个档案请求在途；
// 动作触发的刷新传 refreshProfile(true) 强制发出。兜底 8s 放行，避免丢包导致永不刷新。
let profileInFlight = false
let profileInFlightGuard: any = null

function refreshProfile(force = false): void {
  if (!force && profileInFlight) return
  profileInFlight = true
  if (profileInFlightGuard) window.clearTimeout(profileInFlightGuard)
  profileInFlightGuard = window.setTimeout(() => { profileInFlight = false }, 8000)
  const sent = window.api?.TcpSend('MainGui', 'VulnGetProfile', '', '', JSON.stringify({ CommandA: 'VulnGetProfile', Data: {} }))
  ;(sent as any)?.catch?.(profileSettled)
}

// 档案请求已结束（回包到达或发送失败）→ 释放单飞锁
function profileSettled(): void {
  profileInFlight = false
  if (profileInFlightGuard) {
    window.clearTimeout(profileInFlightGuard)
    profileInFlightGuard = null
  }
}

// 机器码快路径（2026-11-07，配合控制器 3.994）：离线激活页的「当前机器码」原先只能搭
// VulnGetProfile 的车——那条指令登录态下内嵌平台在线查询，且与全部 GUI 指令共用控制器
// 的 5 个命令 worker；任务扫描期间 worker 被占满时机器码要排队 30s+ 才显示，页面一直
// 停在「获取中」。控制器为此新增纯本地轻量指令 VulnGetMachineId（走独立快路径 worker，
// 微秒级回包），本组件在 TCP 就绪/打开面板时先发它立即填充机器码，档案轮询照旧。
// 去重以 machineId 非空为准（拿到后不再发）：TCP 未连上时发了即丢，下次触发自然重发，
// 无需额外在途锁——快路径指令微秒级，重复发送代价可忽略。
function fetchMachineIdFast(): void {
  if (machineId.value) return
  window.api?.TcpSend('MainGui', 'VulnGetMachineId', '', '', JSON.stringify({ CommandA: 'VulnGetMachineId', Data: {} }))
}

function resetProfile(): void {
  loggedIn.value = false
  username.value = ''
  userId.value = 0
  vip.value = 0
  machineId.value = ''
  activatedMonth.value = ''
  expiresAt.value = ''
  hasActivation.value = false
  licenseVersion.value = ''
  activationCode.value = ''
  platformHasCode.value = false
  remainingBindings.value = 5
  activationStatus.value = ''
  showLicense.value = false
  locked.value = false
  failedCount.value = 0
  platformOtp.value = ''
  otpExpiresIn.value = 0
  lastLogin.value = null
  act.value = { code: '', otp: '' }
  busy.value = false
  arm.value = ''
  genMode.value = false
  clearRenewWatchdog()
}

async function copyText(text: string): Promise<void> {
  try { await navigator.clipboard.writeText(text); msg.value = t('common.copied'); msgErr.value = false } catch { /* 忽略 */ }
}

function startTimers(): void {
  stopTimers()
  profileTimer = setInterval(() => refreshProfile(), 5000)
  countdownTimer = setInterval(() => {
    if (otpLeft.value > 0) otpLeft.value--
    if (otpLeft.value <= 0) refreshProfile()
  }, 1000)
}

function stopTimers(): void {
  if (profileTimer) clearInterval(profileTimer)
  if (countdownTimer) clearInterval(countdownTimer)
  profileTimer = null
  countdownTimer = null
}

// ===== 启动补拉登录态（2026-11-05）=====
// 用户报告：程序启动后左下角显示「登录/注册」（未登录态），点一下「用户中心」等 1-2 秒
// 才突然变成已登录。根因：本组件 onMounted 里那一次 refreshProfile 发出时 **TCP 还没连上**
// （子组件挂载早于 App 注册 IPC 接收器与 TCP 建链，见 CLAUDE.md 3.624 同款时序），
// 回包整条丢失 → 左下角停在未登录；直到用户点开面板触发 open-user-center 才重新拉档案。
// 修复：与 VulnList.ensureFirstScreenData 同款——TCP 就绪（tcp-listeners-ready 广播 +
// onStatusChange connected）时主动补拉一次，把登录态缓存进内存。
// 去重两层：① 收到过一次 VulnGetProfileResult 即不再补拉（initialProfileFetched）；
// ② refreshProfile 走既有单飞锁（双事件同时到达不会重复发请求，8s 兜底放行）。
let initialProfileFetched = false

function ensureInitialProfile(): void {
  if (initialProfileFetched) return
  fetchMachineIdFast() // 机器码快路径先行：不等档案回包（2026-11-07）
  refreshProfile()
}

onMounted(() => {
  unsubscribeTcp = tcpBus.on('user_center', onTcpData, false)
  unsubscribeEvent = eventBus.on('open-user-center', () => {
    open.value = true
    positionPanel() // 外部（侧栏/菜单）唤起同样要定位，否则 maxHeight 为空面板不受限
    tab.value = (loggedIn.value || hasActivation.value) ? 'profile' : 'login'
    if (!loggedIn.value && !hasActivation.value) refreshAuthOptions()
    fetchMachineIdFast() // 打开面板时机器码仍为空（如 TCP 重连后）则再补一发（2026-11-07）
    refreshProfile()
    startTimers()
  })
  // TCP 就绪即补拉（2026-11-05）：广播与状态变化两个信号源都挂上，函数内部去重
  eventBus.on('tcp-listeners-ready', ensureInitialProfile)
  unsubTcpStatus = tcpBus.onStatusChange((status: any) => {
    if (status?.connected) ensureInitialProfile()
  })
  refreshProfile()
  // 点击弹窗外部关闭
  document.addEventListener('mousedown', onDocMouseDown)
  // 窗口尺寸变化：面板限高与锚点都要重算（否则缩小窗口后顶部标签页会被顶出可视区）
  window.addEventListener('resize', onWindowResize)
})

onUnmounted(() => {
  stopTimers()
  clearLogoutWatchdog()
  profileSettled()
  document.removeEventListener('mousedown', onDocMouseDown)
  window.removeEventListener('resize', onWindowResize)
  if (unsubscribeTcp) unsubscribeTcp()
  if (unsubscribeEvent) unsubscribeEvent()
  if (unsubTcpStatus) { unsubTcpStatus(); unsubTcpStatus = null }
  eventBus.off('tcp-listeners-ready', ensureInitialProfile)
})

// 点击弹窗/用户栏以外的区域时关闭弹窗
function onDocMouseDown(e: MouseEvent): void {
  if (!open.value) return
  const t = e.target as Node
  if (barRef.value?.contains(t) || panelRef.value?.contains(t)) return
  closePanel()
}
</script>

<style scoped>
/* 位于左侧树形菜单底部（App.vue .menu-sidebar 内），不遮挡主内容区 */
.uc-wrap {
  position: relative;
  flex-shrink: 0;
  border-top: 1px solid #e9ecef;
  background: #fff;
}

/* 底部用户栏 */
.uc-bar {
  width: 100%; box-sizing: border-box;
  display: flex; align-items: center; gap: 8px;
  padding: 9px 10px; border: none; background: none; cursor: pointer;
  transition: background .15s ease;
}
.uc-bar:hover { background: #f1f3f5; }
.uc-avatar {
  width: 30px; height: 30px; border-radius: 50%; flex-shrink: 0;
  background: linear-gradient(135deg, #2563eb, #8b5cf6); color: #fff;
  display: flex; align-items: center; justify-content: center;
  font-size: 13px; font-weight: 700;
}
.uc-bar-text { flex: 1; min-width: 0; text-align: left; }
.uc-bar-name {
  display: block; font-size: 12px; font-weight: 600; color: #0f172a;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.uc-bar-sub {
  display: block; font-size: 10px; color: #94a3b8;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.uc-dot { width: 9px; height: 9px; border-radius: 50%; background: #cbd5e1; flex-shrink: 0; }
.uc-dot.online { background: #22c55e; box-shadow: 0 0 0 3px rgba(34,197,94,.18); }
.uc-chevron {
  font-size: 8px; color: #94a3b8; flex-shrink: 0;
  transition: transform .18s ease;
}
.uc-chevron.open { transform: rotate(180deg); }

/* 弹窗卡片（向上展开；整体限高 + 内容区滚动，见 positionPanel） */
.uc-panel {
  position: fixed;               /* Teleport 到 body 后固定定位，避免被侧栏裁剪 */
  width: 360px; max-width: calc(100vw - 40px);
  /* CSS 兜底限高：正常由 positionPanel() 按用户栏实际位置写 inline max-height（更精确），
     万一某条打开路径还没算过，也不至于长到屏幕外 */
  max-height: calc(100vh - 16px);
  background: #fff; border-radius: 14px; overflow: hidden;
  box-shadow: 0 24px 70px rgba(15,23,42,.28), 0 0 0 1px rgba(15,23,42,.06);
  z-index: 99999;
  /* 纵向弹性：头/标签页/提示固定，只有内容区滚动（2026-11-11） */
  display: flex; flex-direction: column;
}
.uc-pop-enter-active, .uc-pop-leave-active { transition: opacity .18s ease, transform .18s ease; }
.uc-pop-enter-from, .uc-pop-leave-to { opacity: 0; transform: translateY(6px) scale(.98); }

.uc-head {
  flex: none;
  display: flex; align-items: center; justify-content: space-between;
  padding: 14px 16px 10px;
  background: linear-gradient(135deg, #1e293b, #334155); color: #fff;
}
.uc-title { font-size: 15px; font-weight: 700; letter-spacing: .5px; }
.uc-close {
  border: none; background: rgba(255,255,255,.12); color: #e2e8f0;
  width: 26px; height: 26px; border-radius: 8px; cursor: pointer; font-size: 16px; line-height: 1;
}
.uc-close:hover { background: rgba(239,68,68,.8); }

/* 标签页 */
.uc-tabs { flex: none; display: flex; gap: 6px; padding: 10px 14px 0; border-bottom: 1px solid #e2e8f0; }
.uc-tab {
  flex: 1; padding: 8px 0; border: none; background: none; cursor: pointer;
  font-size: 13px; color: #64748b; border-bottom: 2px solid transparent;
  transition: color .15s ease, border-color .15s ease;
}
.uc-tab:hover { color: #2563eb; }
.uc-tab.active { color: #2563eb; font-weight: 600; border-bottom-color: #2563eb; }

/* 内容区：唯一滚动容器（flex 子项必须 min-height:0 才能真的滚动） */
.uc-body {
  flex: 1 1 auto; min-height: 0;
  padding: 16px; overflow-y: auto; overscroll-behavior: contain;
}
.uc-body::-webkit-scrollbar { width: 8px; }
.uc-body::-webkit-scrollbar-track { background: transparent; }
.uc-body::-webkit-scrollbar-thumb { background: #e2e8f0; border-radius: 8px; }
.uc-body:hover::-webkit-scrollbar-thumb { background: #cbd5e1; }

/* 只读机器码（离线激活页） */
.uc-mac-row {
  display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
  background: #f1f5f9; border: 1px dashed #cbd5e1; border-radius: 9px; padding: 8px 10px;
}
.uc-mac-label { font-size: 11px; color: #64748b; }
.uc-mac {
  font-family: Consolas, Monaco, monospace; font-size: 13px; font-weight: 700;
  letter-spacing: 1px; color: #0f172a; user-select: text;
}

/* 表单 */
.uc-form { display: flex; flex-direction: column; gap: 12px; }
.uc-field label { display: block; font-size: 12px; color: #475569; margin-bottom: 5px; }
.uc-input {
  width: 100%; box-sizing: border-box; padding: 9px 12px; font-size: 13px;
  border: 1px solid #cbd5e1; border-radius: 9px; outline: none;
  transition: border-color .15s, box-shadow .15s;
}
.uc-input:focus { border-color: #2563eb; box-shadow: 0 0 0 3px rgba(37,99,235,.12); }
.uc-input.mono { font-family: Consolas, Monaco, monospace; letter-spacing: 1px; }
.uc-textarea { resize: none; min-height: 88px; line-height: 1.7; }
/* 解封申请页的短文本域：默认 88px 太高，压成两行左右（2026-11-11） */
.uc-textarea.short { min-height: 62px; }
/* 美化文本域滚动条 */
.uc-textarea::-webkit-scrollbar { width: 8px; }
.uc-textarea::-webkit-scrollbar-track { background: #f1f5f9; border-radius: 8px; }
.uc-textarea::-webkit-scrollbar-thumb {
  background: linear-gradient(180deg, #93c5fd, #818cf8);
  border-radius: 8px; border: 2px solid #f1f5f9;
}
.uc-textarea::-webkit-scrollbar-thumb:hover { background: linear-gradient(180deg, #60a5fa, #6366f1); }

.uc-btn {
  padding: 10px 0; border: none; border-radius: 9px; cursor: pointer;
  font-size: 14px; font-weight: 600; color: #fff; transition: opacity .15s, transform .1s;
}
.uc-btn:active { transform: scale(.98); }
.uc-btn:disabled { opacity: .55; cursor: not-allowed; }
.uc-btn.primary { background: linear-gradient(135deg, #2563eb, #4f46e5); }
.uc-btn.danger { background: #ef4444; }
.uc-btn.warn { background: #f59e0b; color: #fff; }
.uc-btn.small {
  padding: 6px 12px; font-size: 12px; border-radius: 7px; width: auto;
  background: #2563eb; color: #fff; border: 1px solid #2563eb;
}
.uc-redeem-inline { display: inline-flex; align-items: center; gap: 6px; }
.uc-redeem-months { width: 64px; }
.uc-redeem-hint { font-size: 12px; color: #94a3b8; }
.uc-btn.small.danger { background: #ef4444; border-color: #ef4444; color: #fff; }
.uc-btn.small.danger-outline { background: #fff; color: #dc2626; border: 1px solid #dc2626; }
.uc-btn.small:disabled { opacity: .5; cursor: not-allowed; }

/* 个人信息操作区与续期区 */
.uc-profile-actions { display: flex; gap: 8px; flex-wrap: wrap; width: 100%; margin-top: 4px; }
.uc-renew {
  width: 100%; display: flex; flex-direction: column; gap: 8px;
  background: #fef9c3; border: 1px solid #fde68a; border-radius: 10px; padding: 12px;
}
.uc-renew-title { font-size: 13px; font-weight: 700; color: #92400e; }
.uc-renew-hint { font-size: 11px; color: #94a3b8; }

/* 生成激活码（机器码输入） */
.uc-gen {
  width: 100%; display: flex; flex-direction: column; gap: 6px;
  background: #eff6ff; border: 1px solid #bfdbfe; border-radius: 10px; padding: 10px 12px;
}
.uc-gen-label { font-size: 12px; color: #1e40af; }
.uc-gen-remain { font-size: 11px; color: #b45309; }
.uc-gen-row { display: flex; gap: 8px; align-items: center; }
.uc-gen-row .uc-input { flex: 1; min-width: 0; }

/* 已激活信息卡 */
.uc-active-card {
  display: flex; flex-direction: column; gap: 6px;
  background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 10px; padding: 12px;
}
.uc-active-row {
  display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 13px;
}
.uc-active-row span { color: #64748b; font-size: 12px; }
.uc-active-row b { color: #0f172a; }
.uc-active-actions { display: flex; gap: 8px; margin-top: 4px; }


/* 2026-10-05 新增：邮箱验证码行 + 密码小眼睛 + 字段提示 */
.uc-row { display: flex; align-items: center; gap: 8px; }
.uc-row .uc-input { flex: 1; min-width: 0; }
.uc-eye {
  flex-shrink: 0; width: 34px; height: 34px; display: flex; align-items: center; justify-content: center;
  border-radius: 6px; border: 1px solid var(--uc-border, #d9d9d9); cursor: pointer; background: transparent;
}
.uc-eye:hover { border-color: #4a90d9; }
/* 纯 CSS 小眼睛图标：椭圆 + 眼珠；.off 时加一条斜线表示「当前明文可见，点击隐藏」 */
.uc-eye-icon { position: relative; width: 16px; height: 10px; border: 1.6px solid currentColor; border-radius: 10px/6px; display: block; }
.uc-eye-icon::after { content: ''; position: absolute; left: 50%; top: 50%; width: 4px; height: 4px; margin: -2px 0 0 -2px; border-radius: 50%; background: currentColor; }
.uc-eye-icon.off::before { content: ''; position: absolute; left: -2px; top: 4px; width: 20px; height: 1.6px; background: currentColor; transform: rotate(-20deg); }
.uc-hint { font-size: 11px; opacity: .65; margin-top: 4px; line-height: 1.5; }
.uc-switch { text-align: center; font-size: 12px; color: #94a3b8; }
.uc-switch a { color: #2563eb; cursor: pointer; }

/* 个人信息（2026-11-11 改版：身份卡横排 + 折叠区，纵向不再无节制增长） */
.uc-profile { display: flex; flex-direction: column; align-items: stretch; gap: 10px; }

/* 身份卡 */
.uc-idcard {
  display: flex; align-items: center; gap: 10px; width: 100%; box-sizing: border-box;
  padding: 10px 12px; border-radius: 12px;
  background: linear-gradient(135deg, #eef2ff 0%, #f8fafc 70%);
  border: 1px solid #e2e8f0;
}
.uc-idcard-meta { flex: 1 1 auto; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.uc-idcard .uc-vip-pill { align-self: center; }
.uc-profile-avatar {
  flex: none;
  width: 44px; height: 44px; border-radius: 50%; font-size: 19px; font-weight: 700; color: #fff;
  background: linear-gradient(135deg, #2563eb, #8b5cf6);
  display: flex; align-items: center; justify-content: center;
  box-shadow: 0 3px 10px rgba(37,99,235,.28);
}
.uc-profile-name {
  font-size: 15px; font-weight: 700; color: #0f172a; text-align: left;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.uc-profile-uid { font-size: 11px; color: #94a3b8; text-align: left; }

/* 折叠区（账户资料 / 最近登录硬件） */
.uc-fold {
  width: 100%; box-sizing: border-box;
  border: 1px solid #e2e8f0; border-radius: 10px; background: #fff; overflow: hidden;
}
.uc-fold.open { background: #fbfcfe; border-color: #dbe3ef; }
.uc-fold-head {
  width: 100%; box-sizing: border-box;
  display: flex; align-items: center; gap: 8px;
  padding: 9px 10px; border: none; background: none; cursor: pointer; text-align: left;
  transition: background .15s ease;
}
.uc-fold-head:hover { background: #f1f5f9; }
.uc-fold-arrow {
  flex: none; width: 0; height: 0;
  border-left: 4px solid transparent; border-right: 4px solid transparent;
  border-top: 5px solid #94a3b8;
  transition: transform .18s ease;
}
.uc-fold.open .uc-fold-arrow { transform: rotate(180deg); }
.uc-fold-title {
  font-size: 12px; font-weight: 700; color: #334155;
  min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.uc-fold-sum {
  margin-left: auto; display: flex; align-items: center; gap: 6px;
  min-width: 0; overflow: hidden;
}
.uc-fold-chip {
  display: inline-flex; align-items: center; flex: none;
  padding: 1px 7px; border-radius: 999px;
  background: #eef2ff; color: #4338ca;
  font-size: 11px; white-space: nowrap;
}
.uc-fold-body {
  display: flex; flex-direction: column; gap: 6px;
  padding: 2px 10px 10px; border-top: 1px dashed #e2e8f0;
}
.uc-fold-body .uc-info-grid { margin-top: 8px; }

.uc-info-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; width: 100%; margin-top: 6px; }
.uc-info-item {
  background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 9px; padding: 8px 10px;
  display: flex; flex-direction: column; gap: 3px;
}
.uc-info-item.full { grid-column: 1 / -1; }
.uc-mac-inline { display: flex; align-items: center; gap: 8px; }
.uc-info-label { font-size: 11px; color: #94a3b8; }
.uc-info-value { font-size: 13px; font-weight: 600; }
.uc-info-value.ok { color: #16a34a; }
.uc-info-value.warn { color: #d97706; }
.uc-info-value.bad { color: #dc2626; }
/* 最近登录硬件信息（云端轨迹）：键值行 + MAC 列表限高滚动（MAC 再多也不会撑高面板） */
.uc-lastlogin-row { display: flex; align-items: center; gap: 8px; min-width: 0; }
.uc-lastlogin-row .uc-info-label { flex: 0 0 auto; }
.uc-lastlogin-row code, .uc-lastlogin-row .uc-info-value { word-break: break-all; }
.uc-mac-list {
  display: flex; flex-direction: column; gap: 4px;
  max-height: 148px; overflow-y: auto; overscroll-behavior: contain;
  padding: 2px 2px 2px 0;
}
.uc-mac-list::-webkit-scrollbar { width: 8px; }
.uc-mac-list::-webkit-scrollbar-track { background: transparent; }
.uc-mac-list::-webkit-scrollbar-thumb { background: #e2e8f0; border-radius: 8px; }
.uc-mac-list:hover::-webkit-scrollbar-thumb { background: #cbd5e1; }
/* VIP 胶囊 */
.uc-vip-pill {
  display: inline-flex; align-items: center; padding: 3px 12px; border-radius: 999px;
  font-size: 12px; font-weight: 700; letter-spacing: .5px; align-self: flex-start;
  flex: none;
}
.pill-vip {
  background: linear-gradient(135deg, #f59e0b, #ef4444); color: #fff;
  box-shadow: 0 2px 8px rgba(239,68,68,.3);
}
.pill-normal { background: #e2e8f0; color: #475569; }
.uc-mono { font-size: 12px; font-weight: 700; letter-spacing: 1px; color: #334155; }
.uc-copy {
  border: none; background: #e2e8f0; color: #334155; border-radius: 6px;
  padding: 2px 8px; font-size: 11px; cursor: pointer; align-self: flex-start;
}
.uc-copy:hover { background: #cbd5e1; }

/* 离线激活 */
.uc-act-status { display: flex; gap: 8px; flex-wrap: wrap; }
.uc-status-chip {
  display: inline-flex; padding: 4px 10px; border-radius: 999px; font-size: 12px; font-weight: 600;
}
.uc-status-chip.ok { background: #dcfce7; color: #16a34a; }
.uc-status-chip.warn { background: #fef3c7; color: #d97706; }
.uc-status-chip.bad { background: #fee2e2; color: #dc2626; }

/* 实时验证码 */
.uc-live-otp { background: #0f172a; border-radius: 10px; padding: 12px; text-align: center; }
.uc-live-label { font-size: 11px; color: #64748b; }
.uc-live-code {
  font-family: Consolas, Monaco, monospace; font-size: 32px; font-weight: 700;
  color: #4ade80; letter-spacing: 8px; margin: 4px 0;
}
.uc-live-count { font-size: 11px; color: #94a3b8; }
.uc-live-empty { font-size: 12px; color: #94a3b8; text-align: center; padding: 4px 0; }

/* 提示 */
.uc-msg { flex: none; margin: 0 16px 14px; padding: 9px 12px; border-radius: 9px; font-size: 12px; line-height: 1.5; }
/* 面板底部的全局提示贴边；表单内部的提示不要再叠一层外边距（2026-11-11） */
.uc-body .uc-msg { margin: 0; }
.uc-msg.err { background: #fef2f2; color: #dc2626; }
.uc-msg.ok { background: #f0fdf4; color: #16a34a; }
.uc-fade-enter-active, .uc-fade-leave-active { transition: opacity .15s ease; }
.uc-fade-enter-from, .uc-fade-leave-to { opacity: 0; }

/* 申请扫描域名/IP解封（2026-11-09，见 CLAUDE.md 3.1044） */
.uc-unblock-hint { font-size: 12px; color: #94a3b8; line-height: 1.6; margin-bottom: 10px; }
.uc-unblock-hint.small { margin: 4px 0 10px; }
.uc-unblock-cur { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-bottom: 10px; }
.uc-unblock-tag { display: inline-block; background: #eef2ff; color: #4338ca; border-radius: 6px; padding: 2px 8px; font-size: 11px; }

/* 证据材料上传区（2026-11-11 美化：虚线拖拽区 + 渐变图标 + 文件卡片，替代原生 file 控件） */
.uc-upload { display: flex; flex-direction: column; gap: 8px; width: 100%; }
/* 拖拽悬停时整块申请表给出"可以放这里"的提示（投放判定挂在表单上，见模板注释） */
.uc-unblock.uc-drop-active { outline: 2px dashed #a5b4fc; outline-offset: 4px; border-radius: 10px; }
.uc-upload-input { display: none; }
.uc-upload-btn {
  width: 100%; box-sizing: border-box;
  display: flex; align-items: center; gap: 10px;
  padding: 11px 12px; cursor: pointer; text-align: left;
  border: 1.5px dashed #c7d2fe; border-radius: 12px; background: #f8faff;
  transition: border-color .15s ease, background .15s ease, box-shadow .15s ease;
}
.uc-upload-btn:hover { border-color: #6366f1; background: #eef2ff; box-shadow: 0 2px 10px rgba(79,70,229,.12); }
.uc-upload-btn:focus-visible { outline: none; border-color: #4f46e5; box-shadow: 0 0 0 3px rgba(79,70,229,.18); }
.uc-upload.drag .uc-upload-btn { border-color: #4f46e5; background: #e0e7ff; box-shadow: 0 0 0 3px rgba(79,70,229,.14); }
.uc-upload.full .uc-upload-btn { opacity: .55; cursor: not-allowed; }
.uc-upload.full .uc-upload-btn:hover { border-color: #c7d2fe; background: #f8faff; box-shadow: none; }
.uc-upload-icon {
  flex: none; width: 32px; height: 32px; border-radius: 10px;
  display: flex; align-items: center; justify-content: center;
  color: #fff; background: linear-gradient(135deg, #2563eb, #6366f1);
  box-shadow: 0 3px 10px rgba(79,70,229,.28);
}
.uc-upload-text { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
.uc-upload-title { font-size: 13px; font-weight: 600; color: #1e293b; }
.uc-upload-sub { font-size: 11px; color: #94a3b8; }

.uc-file-list { display: flex; flex-direction: column; gap: 6px; }
.uc-file-item {
  display: flex; align-items: center; gap: 8px;
  padding: 6px 8px; border: 1px solid #e2e8f0; border-radius: 9px; background: #f8fafc;
}
.uc-file-ico {
  flex: none; padding: 1px 6px; border-radius: 5px;
  background: #e0e7ff; color: #4338ca; font-size: 9px; font-weight: 700; letter-spacing: .5px;
}
.uc-file-name {
  flex: 1 1 auto; min-width: 0; font-size: 12px; color: #334155;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.uc-file-size { flex: none; font-size: 11px; color: #94a3b8; }
.uc-file-del {
  flex: none; width: 20px; height: 20px; line-height: 1;
  border: none; border-radius: 6px; background: transparent; color: #94a3b8;
  font-size: 15px; cursor: pointer; transition: background .15s ease, color .15s ease;
}
.uc-file-del:hover { background: #fee2e2; color: #dc2626; }

.uc-unblock-apps { margin-top: 14px; }
.uc-unblock-app { display: flex; align-items: center; gap: 8px; padding: 5px 0; border-bottom: 1px dashed #e2e8f0; font-size: 12px; }
.uc-unblock-app-status { flex: none; padding: 1px 8px; border-radius: 999px; font-size: 11px; font-weight: 600; }
.uc-unblock-app-status.st-pending { background: #fef3c7; color: #b45309; }
.uc-unblock-app-status.st-approved { background: #dcfce7; color: #15803d; }
.uc-unblock-app-status.st-rejected { background: #fee2e2; color: #b91c1c; }
.uc-unblock-app-targets { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.uc-unblock-app-time { flex: none; color: #94a3b8; font-size: 11px; }
</style>
