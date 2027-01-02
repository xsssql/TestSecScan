<!--
  文件名: ApiAuthSetting.vue
  功能: 设置 > API 设置（2026-09-30，3.395/3.397；2026-10-01 同端口双协议 3.425 + 权限弹窗重设计；
        2026-10-01 第二轮整页现代化重设计；2026-10-01 重置密码改自绘弹窗 + 随机密码生成）
  说明: 控制器 HTTP API 的鉴权数据集中管理界面。保存统一走「高级设置 > 保存配置」
        （saveNodeConfig 联动本组件的 saveSvcConfig，见 ScanSetting.vue），本页不再放保存按钮。
        三块：登录用户 / 权限组 / API Key。
        重置密码弹窗（2026-10-01）：旧实现 window.prompt 在 Electron 被禁用
        （"prompt() is and will not be supported"，点击重置密码直接抛错），
        改为自绘弹窗 + 「生成随机密码」一键强密码（crypto.getRandomValues）。
        第二轮重设计（aa-* 自绘体系，全部走 --tss-* 深浅色自适应）：
          · 服务配置卡片：自绘大号开关 + 4 列网格；「访问域名」字段移除
            （API 地址即 host:port 合一，域名字段无实际消费方；config.set 仍原样回传
            已存 Domain 值，协议不变）；
          · 三张表格：aa-table 现代化（圆角容器 / 淡色表头 / 点状状态徽章 aa-status
            ——修复旧版 badge bg-success 类在 noBootstrap 自绘层缺失导致「启用」白字
            透明底不可见的问题 / 行内操作按钮 / 加载与空状态）；
          · 子导航：分段控件（aa-tabs）+ 计数徽章 + 刷新按钮；
          · 弹窗：统一 aa-input / aa-label / aa-btn 字号升级（原 form-control-sm 偏小）。
        权限组新建/编辑弹窗：el-tree（Element Plus）级联勾选 + 主题化树形连接线 +
        右侧「已选权限」实时面板（chips 可单个移除）+ 搜索过滤；
        API Key / 用户弹窗：权限组卡片式多选（并集权限数实时展示）。
  通道: TCP 指令 apiAuthManage（见控制器 dispatch/apiAuthManage.go），回执 apiAuthManageResult；
        业务校验与保护逻辑在控制器 api 包 Biz 层，与 HTTP API 同一份实现。
-->
<template>
  <div class="api-auth-root">
    <!-- ══════════ 服务配置（2026-10-01 重设计：自绘开关 + 大字号网格；
         「访问域名」字段移除——API 地址本身就是 host:port 合一，域名此前无实际消费方）══════════ -->
    <div class="aa-card">
      <div class="aa-card-head">
        <span class="aa-card-title">{{ $t('ScanSetting.ApiAuth.SvcTitle') }}</span>
        <HintIcon :text="$t('ScanSetting.ApiAuth.SvcTitleHint')" />
      </div>
      <div class="aa-card-body">
        <div class="svc-grid">
          <div class="svc-item">
            <div class="svc-item-head">
              <span class="svc-item-label">{{ $t('ScanSetting.ApiAuth.SvcEnable') }}</span>
              <HintIcon :text="$t('ScanSetting.ApiAuth.SvcEnableHint')" />
            </div>
            <label class="aa-switch">
              <!-- 打开开关时若地址还空着，自动补默认监听地址（2026-10-13 用户要求：
                   「启用 API 服务的时候 API 地址里面应该自动更新上内容，或者默认就应该是 0.0.0.0:8443」）。
                   为什么必须补：控制器的 config.set 要求 主机:端口 合法，地址空着保存会直接被拒
                   （"API 端口必须在 1-65535 之间"），用户看到的是"开了但存不上"。 -->
              <input type="checkbox" v-model="svc.enabled" @change="onServiceEnableToggle" />
              <span class="aa-switch-track"><span class="aa-switch-thumb"></span></span>
              <span class="aa-switch-state" :class="{ on: svc.enabled }">
                {{ svc.enabled ? $t('ScanSetting.ApiAuth.StatusEnabled') : $t('ScanSetting.ApiAuth.StatusDisabled') }}
              </span>
            </label>
          </div>
          <div class="svc-item">
            <div class="svc-item-head">
              <span class="svc-item-label">{{ $t('ScanSetting.ApiAuth.SvcHttp') }}</span>
              <HintIcon :text="$t('ScanSetting.ApiAuth.SvcHttpHint')" />
            </div>
            <label class="aa-switch">
              <input type="checkbox" v-model="svc.http" />
              <span class="aa-switch-track"><span class="aa-switch-thumb"></span></span>
              <span class="aa-switch-state" :class="{ on: svc.http }">
                {{ svc.http ? $t('ScanSetting.ApiAuth.SvcHttpOn') : $t('ScanSetting.ApiAuth.SvcHttpOff') }}
              </span>
            </label>
          </div>
          <div class="svc-item">
            <div class="svc-item-head">
              <span class="svc-item-label">{{ $t('ScanSetting.ApiAuth.SvcAddr') }}</span>
              <HintIcon :text="$t('ScanSetting.ApiAuth.SvcAddrHint')" />
            </div>
            <input type="text" class="aa-input" v-model="svc.addr" :placeholder="addrPlaceholder" spellcheck="false" />
          </div>
          <div class="svc-item">
            <div class="svc-item-head">
              <span class="svc-item-label">{{ $t('ScanSetting.ApiAuth.SvcJwtExpiry') }}</span>
              <HintIcon :text="$t('ScanSetting.ApiAuth.SvcJwtExpiryHint')" />
            </div>
            <input type="number" class="aa-input" v-model.number="svc.jwtExpiry" min="1" />
          </div>
          <div class="svc-item">
            <div class="svc-item-head">
              <span class="svc-item-label">{{ $t('ScanSetting.ApiAuth.SvcCaptcha') }}</span>
              <HintIcon :text="$t('ScanSetting.ApiAuth.SvcCaptchaHint')" />
            </div>
            <label class="aa-switch">
              <input type="checkbox" v-model="svc.captchaEnabled" />
              <span class="aa-switch-track"><span class="aa-switch-thumb"></span></span>
              <span class="aa-switch-state" :class="{ on: svc.captchaEnabled }">
                {{ svc.captchaEnabled ? $t('ScanSetting.ApiAuth.StatusEnabled') : $t('ScanSetting.ApiAuth.StatusDisabled') }}
              </span>
            </label>
          </div>
          <div class="svc-item">
            <div class="svc-item-head">
              <span class="svc-item-label">{{ $t('ScanSetting.ApiAuth.SvcIPBanFails') }}</span>
              <HintIcon :text="$t('ScanSetting.ApiAuth.SvcIPBanFailsHint')" />
            </div>
            <input type="number" class="aa-input" v-model.number="svc.ipBanMaxFails" min="1" />
          </div>
          <div class="svc-item">
            <div class="svc-item-head">
              <span class="svc-item-label">{{ $t('ScanSetting.ApiAuth.SvcIPBanMinutes') }}</span>
              <HintIcon :text="$t('ScanSetting.ApiAuth.SvcIPBanMinutesHint')" />
            </div>
            <input type="number" class="aa-input" v-model.number="svc.ipBanMinutes" min="1" />
          </div>
        </div>
        <div class="svc-baseinfo" v-if="svc.addr">
          <span class="svc-baseinfo-label">{{ $t('ScanSetting.ApiAuth.SvcBaseURL') }}</span>
          <code>{{ accessURL }}</code>
        </div>
        <!-- 运行端口（实际）：端口冲突自动偏移时与配置不同；只读展示、不写回配置（3.441） -->
        <div class="svc-baseinfo" v-if="svc.runtimePort > 0">
          <span class="svc-baseinfo-label">{{ $t('ScanSetting.ApiAuth.SvcRuntimePort') }}</span>
          <code :class="{ 'runtime-shifted': svc.portShifted }">{{ svc.runtimeAddr || svc.runtimePort }}</code>
          <HintIcon v-if="svc.portShifted" :text="$t('ScanSetting.ApiAuth.SvcRuntimePortHint')" />
        </div>
      </div>
    </div>

    <!-- ══════════ 子导航（分段控件） ══════════ -->
    <div class="aa-toolbar">
      <div class="aa-tabs" role="tablist">
        <button type="button" class="aa-tab" role="tab" :class="{ active: innerTab === 'users' }" @click="switchTab('users')">
          {{ $t('ScanSetting.ApiAuth.TabUsers') }}
          <span class="aa-tab-count" v-if="users.length > 0">{{ users.length }}</span>
        </button>
        <button type="button" class="aa-tab" role="tab" :class="{ active: innerTab === 'roles' }" @click="switchTab('roles')">
          {{ $t('ScanSetting.ApiAuth.TabRoles') }}
          <span class="aa-tab-count" v-if="roles.length > 0">{{ roles.length }}</span>
        </button>
        <button type="button" class="aa-tab" role="tab" :class="{ active: innerTab === 'keys' }" @click="switchTab('keys')">
          {{ $t('ScanSetting.ApiAuth.TabKeys') }}
          <span class="aa-tab-count" v-if="keys.length > 0">{{ keys.length }}</span>
        </button>
        <button type="button" class="aa-tab" role="tab" :class="{ active: innerTab === 'cicd' }" @click="switchTab('cicd')">
          {{ $t('ScanSetting.ApiAuth.Cicd.Tab') }}
        </button>
      </div>
      <button type="button" class="aa-refresh" :disabled="loading" @click="loadCurrent(true)">
        <svg v-if="!loading" class="aa-ico" viewBox="0 0 16 16" width="13" height="13" aria-hidden="true">
          <path d="M13.65 2.35A6 6 0 1 0 14 8h-1.5a4.5 4.5 0 1 1-1.27-3.13L9 7h5V2l-1.35 1.35z" fill="currentColor" />
        </svg>
        <span v-else class="aa-spin"></span>
        {{ $t('common.refresh') }}
      </button>
    </div>

    <!-- ══════════ 1. 登录用户（2026-10-01 表格重设计）══════════ -->
    <div v-show="innerTab === 'users'" class="aa-card">
      <div class="aa-card-head">
        <span class="aa-card-title">{{ $t('ScanSetting.ApiAuth.UsersTitle') }}</span>
        <div class="aa-card-actions">
          <button type="button" class="aa-btn aa-btn-primary" @click="openUserForm(null)">
            <span class="aa-btn-plus" aria-hidden="true">+</span>{{ $t('ScanSetting.ApiAuth.NewUser') }}
          </button>
        </div>
      </div>
      <div class="aa-card-body">
        <div class="aa-table-wrap">
          <table class="aa-table">
            <thead>
              <tr>
                <th>{{ $t('ScanSetting.ApiAuth.FUsername') }}</th>
                <th>{{ $t('ScanSetting.ApiAuth.FDisplayName') }}</th>
                <th>{{ $t('ScanSetting.ApiAuth.FRoles') }}</th>
                <th>{{ $t('ScanSetting.ApiAuth.FStatus') }}</th>
                <th>{{ $t('ScanSetting.ApiAuth.FLastLogin') }}</th>
                <th class="aa-col-actions">{{ $t('ScanSetting.ApiAuth.FActions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="u in users" :key="u.id">
                <td><span class="aa-cell-strong">{{ u.username }}</span></td>
                <td class="aa-cell-dim">{{ u.displayName || '-' }}</td>
                <td>
                  <div class="aa-chips">
                    <span v-for="r in u.roles" :key="r" class="aa-chip">{{ r }}</span>
                    <span v-if="!u.roles || u.roles.length === 0" class="aa-cell-dim">-</span>
                  </div>
                </td>
                <td>
                  <span class="aa-status" :class="u.status === 1 ? 'ok' : 'off'">
                    {{ u.status === 1 ? $t('ScanSetting.ApiAuth.StatusEnabled') : $t('ScanSetting.ApiAuth.StatusDisabled') }}
                  </span>
                </td>
                <td class="aa-cell-dim aa-cell-time">{{ formatTime(u.lastLoginAt) }}</td>
                <td class="aa-col-actions">
                  <div class="aa-row-actions">
                    <button type="button" class="aa-link" @click="openUserForm(u)">{{ $t('common.edit') }}</button>
                    <button type="button" class="aa-link" @click="resetUserPassword(u)">{{ $t('ScanSetting.ApiAuth.ResetPwd') }}</button>
                    <button type="button" class="aa-link" :disabled="busyUserId === u.id" @click="toggleUserStatus(u)">
                      {{ u.status === 1 ? $t('ScanSetting.ApiAuth.Disable') : $t('ScanSetting.ApiAuth.Enable') }}
                    </button>
                    <button type="button" class="aa-link danger" @click="deleteUser(u)">{{ $t('common.delete') }}</button>
                  </div>
                </td>
              </tr>
              <tr v-if="loading && users.length === 0">
                <td colspan="6" class="aa-empty"><span class="aa-spin lg"></span></td>
              </tr>
              <tr v-if="!loading && users.length === 0">
                <td colspan="6" class="aa-empty">
                  <span class="aa-empty-ico" aria-hidden="true">
                    <svg viewBox="0 0 24 24" width="34" height="34"><path d="M12 12a4 4 0 1 0-4-4 4 4 0 0 0 4 4Zm0 2c-3.3 0-8 1.7-8 5v1h16v-1c0-3.3-4.7-5-8-5Z" fill="currentColor" /></svg>
                  </span>
                  <span class="aa-empty-text">{{ $t('ScanSetting.ApiAuth.EmptyUsers') }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- ══════════ 2. 权限组（2026-10-01 表格重设计）══════════ -->
    <div v-show="innerTab === 'roles'" class="aa-card">
      <div class="aa-card-head">
        <span class="aa-card-title">{{ $t('ScanSetting.ApiAuth.RolesTitle') }}</span>
        <HintIcon :text="$t('ScanSetting.ApiAuth.RolesHint')" />
        <div class="aa-card-actions">
          <button type="button" class="aa-btn aa-btn-primary" @click="openRoleForm(null)">
            <span class="aa-btn-plus" aria-hidden="true">+</span>{{ $t('ScanSetting.ApiAuth.NewRole') }}
          </button>
        </div>
      </div>
      <div class="aa-card-body">
        <div class="aa-table-wrap">
          <table class="aa-table">
            <thead>
              <tr>
                <th>{{ $t('ScanSetting.ApiAuth.FRoleName') }}</th>
                <th>{{ $t('ScanSetting.ApiAuth.FRoleDesc') }}</th>
                <th>{{ $t('ScanSetting.ApiAuth.FPermCount') }}</th>
                <th class="aa-col-actions">{{ $t('ScanSetting.ApiAuth.FActions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in roles" :key="r.id">
                <td>
                  <span class="aa-cell-strong">
                    {{ r.name }}
                    <span v-if="r.isBuiltin === 1" class="aa-tag-muted">{{ $t('ScanSetting.ApiAuth.Builtin') }}</span>
                  </span>
                  <div class="aa-chips aa-chips-sub">
                    <template v-if="isSuperAdminRole(r)">
                      <span class="aa-tag-muted api-auth-builtin-badge">{{ $t('ScanSetting.ApiAuth.AllPerms') }}</span>
                    </template>
                    <template v-else>
                      <span class="aa-chip" v-for="c in r.permCodes.slice(0, 4)" :key="c">{{ c }}</span>
                      <span v-if="r.permCodes.length > 4" class="aa-chip more">+{{ r.permCodes.length - 4 }}</span>
                      <span v-if="r.permCodes.length === 0" class="aa-cell-dim">-</span>
                    </template>
                  </div>
                </td>
                <td class="aa-cell-dim">{{ r.description || '-' }}</td>
                <td>
                  <span v-if="isSuperAdminRole(r)" class="aa-tag-muted api-auth-builtin-badge">{{ $t('ScanSetting.ApiAuth.AllPerms') }}</span>
                  <span v-else class="aa-count-num">{{ r.permCodes.length }}</span>
                </td>
                <td class="aa-col-actions">
                  <div class="aa-row-actions">
                    <button type="button" class="aa-link" @click="openRoleForm(r)">{{ $t('common.edit') }}</button>
                    <button type="button" class="aa-link danger" :disabled="r.isBuiltin === 1" @click="deleteRole(r)">{{ $t('common.delete') }}</button>
                  </div>
                </td>
              </tr>
              <tr v-if="loading && roles.length === 0">
                <td colspan="4" class="aa-empty"><span class="aa-spin lg"></span></td>
              </tr>
              <tr v-if="!loading && roles.length === 0">
                <td colspan="4" class="aa-empty">
                  <span class="aa-empty-ico" aria-hidden="true">
                    <svg viewBox="0 0 24 24" width="34" height="34"><path d="M12 2 4 6v6c0 5 3.4 9.4 8 10 4.6-.6 8-5 8-10V6l-8-4Zm0 6a2 2 0 1 1-2 2 2 2 0 0 1 2-2Zm0 8.5c-1.8 0-3.4-.9-4.2-2.3.9-1.2 2.5-1.9 4.2-1.9s3.3.7 4.2 1.9a4.9 4.9 0 0 1-4.2 2.3Z" fill="currentColor" /></svg>
                  </span>
                  <span class="aa-empty-text">{{ $t('ScanSetting.ApiAuth.EmptyRoles') }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- ══════════ 3. API Key（2026-10-01 表格重设计）══════════ -->
    <div v-show="innerTab === 'keys'" class="aa-card">
      <div class="aa-card-head">
        <span class="aa-card-title">{{ $t('ScanSetting.ApiAuth.KeysTitle') }}</span>
        <div class="aa-card-actions">
          <button type="button" class="aa-btn aa-btn-primary" @click="openKeyForm(null)">
            <span class="aa-btn-plus" aria-hidden="true">+</span>{{ $t('ScanSetting.ApiAuth.NewKey') }}
          </button>
        </div>
      </div>
      <div class="aa-card-body">
        <div v-if="newKeyPlain" class="aa-key-reveal">
          <div class="aa-key-reveal-title">{{ $t('ScanSetting.ApiAuth.KeyRevealTitle') }}</div>
          <div class="aa-key-reveal-row">
            <code class="aa-key-reveal-code">{{ newKeyPlain }}</code>
            <button type="button" class="aa-btn aa-btn-ghost" @click="copyNewKey">{{ $t('common.copy') }}</button>
            <button type="button" class="aa-btn aa-btn-ghost" @click="newKeyPlain = ''">{{ $t('ScanSetting.ApiAuth.KeyRevealClose') }}</button>
          </div>
          <div class="aa-key-reveal-hint">{{ $t('ScanSetting.ApiAuth.KeyRevealHint') }}</div>
        </div>

        <div class="aa-table-wrap">
          <table class="aa-table">
            <thead>
              <tr>
                <th>{{ $t('ScanSetting.ApiAuth.FKeyName') }}</th>
                <th>Key</th>
                <th>{{ $t('ScanSetting.ApiAuth.FRoles') }}</th>
                <th>{{ $t('ScanSetting.ApiAuth.FStatus') }}</th>
                <th>{{ $t('ScanSetting.ApiAuth.FLastUsed') }}</th>
                <th class="aa-col-actions">{{ $t('ScanSetting.ApiAuth.FActions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="k in keys" :key="k.id">
                <td>
                  <span class="aa-cell-strong">{{ k.name }}</span>
                  <div class="aa-cell-sub" v-if="k.description">{{ k.description }}</div>
                </td>
                <td><code class="aa-codechip">{{ k.keyPrefix }}…</code></td>
                <td>
                  <div class="aa-chips">
                    <span v-for="r in k.roles" :key="r" class="aa-chip">{{ r }}</span>
                    <span v-if="!k.roles || k.roles.length === 0" class="aa-cell-dim">-</span>
                  </div>
                </td>
                <td>
                  <span class="aa-status" :class="k.active === 1 ? 'ok' : 'off'">
                    {{ k.active === 1 ? $t('ScanSetting.ApiAuth.StatusEnabled') : $t('ScanSetting.ApiAuth.StatusDisabled') }}
                  </span>
                </td>
                <td class="aa-cell-dim aa-cell-time">{{ formatTime(k.lastUsedAt) }}</td>
                <td class="aa-col-actions">
                  <div class="aa-row-actions">
                    <button type="button" class="aa-link" @click="openKeyForm(k)">{{ $t('common.edit') }}</button>
                    <button type="button" class="aa-link" :disabled="busyKeyId === k.id" @click="toggleKeyActive(k)">
                      {{ k.active === 1 ? $t('ScanSetting.ApiAuth.Disable') : $t('ScanSetting.ApiAuth.Enable') }}
                    </button>
                    <button type="button" class="aa-link danger" @click="deleteKey(k)">{{ $t('common.delete') }}</button>
                  </div>
                </td>
              </tr>
              <tr v-if="loading && keys.length === 0">
                <td colspan="6" class="aa-empty"><span class="aa-spin lg"></span></td>
              </tr>
              <tr v-if="!loading && keys.length === 0">
                <td colspan="6" class="aa-empty">
                  <span class="aa-empty-ico" aria-hidden="true">
                    <svg viewBox="0 0 24 24" width="34" height="34"><path d="M14 2a8 8 0 0 0-7.7 10.2L2 16.5V22h5.5l1.5-1.5V18h2.5l1.7-1.7A8 8 0 1 0 14 2Zm3.5 6a1.5 1.5 0 1 1 1.5-1.5A1.5 1.5 0 0 1 17.5 8Z" fill="currentColor" /></svg>
                  </span>
                  <span class="aa-empty-text">{{ $t('ScanSetting.ApiAuth.EmptyKeys') }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- ══════════ 4. CI/CD 接入（2026-11-14：四平台示例 + 门禁判定说明）══════════ -->
    <div v-show="innerTab === 'cicd'" class="aa-card">
      <div class="aa-card-head">
        <span class="aa-card-title">{{ $t('ScanSetting.ApiAuth.Cicd.Title') }}</span>
      </div>
      <div class="aa-card-body">
        <p class="aa-cicd-desc">{{ $t('ScanSetting.ApiAuth.Cicd.Desc') }}</p>

        <!-- 三步接入指引 -->
        <ol class="aa-cicd-steps">
          <li>{{ $t('ScanSetting.ApiAuth.Cicd.Step1') }}</li>
          <li>{{ $t('ScanSetting.ApiAuth.Cicd.Step2') }}</li>
          <li>{{ $t('ScanSetting.ApiAuth.Cicd.Step3') }}</li>
        </ol>

        <!-- 平台切换 + 示例代码块 -->
        <div class="aa-cicd-plats" role="tablist">
          <button v-for="plat in cicdPlatforms" :key="plat.id" type="button" class="aa-cicd-plat" role="tab"
            :class="{ active: cicdPlat === plat.id }" @click="cicdPlat = plat.id">
            {{ $t(plat.label) }}
          </button>
        </div>
        <div class="aa-cicd-code">
          <div class="aa-cicd-code-title">
            <span>{{ currentCicdSample.title }}</span>
            <button type="button" class="aa-link" @click="copyCicdText(currentCicdSample.code)">
              {{ $t('common.copy') }}
            </button>
          </div>
          <pre class="aa-cicd-pre">{{ currentCicdSample.code }}</pre>
        </div>
        <p class="aa-cell-dim">{{ $t('ScanSetting.ApiAuth.Cicd.JqNote') }}</p>

        <!-- 端点速查 + 注意事项 -->
        <div class="aa-cicd-notes">
          <div class="aa-cicd-note">
            <b>{{ $t('ScanSetting.ApiAuth.Cicd.EndpointsTitle') }}</b>
            <pre class="aa-cicd-endpoints">{{ $t('ScanSetting.ApiAuth.Cicd.Endpoints') }}</pre>
          </div>
          <div class="aa-cicd-note">
            <b>{{ $t('ScanSetting.ApiAuth.Cicd.NotesTitle') }}</b>
            <ul class="aa-cicd-note-list">
              <li>{{ $t('ScanSetting.ApiAuth.Cicd.Note1') }}</li>
              <li>{{ $t('ScanSetting.ApiAuth.Cicd.Note2') }}</li>
              <li>{{ $t('ScanSetting.ApiAuth.Cicd.Note3') }}</li>
              <li>{{ $t('ScanSetting.ApiAuth.Cicd.Note4') }}</li>
            </ul>
          </div>
        </div>
      </div>
    </div>

    <!-- ══════════ 权限组 编辑弹窗（现代化树形权限配置，2026-10-01）══════════
         el-tree（Element Plus，已在依赖中）承载级联勾选/过滤/展开动画；
         左树（分组徽标 + 权限码胶囊 + 主题化连接线）+ 右「已选权限」实时面板。 -->
    <div v-if="roleForm.show" class="api-auth-modal-overlay" @click.self="roleForm.show = false">
      <div class="api-auth-modal api-auth-modal-wide">
        <div class="api-auth-modal-header">
          <span class="api-auth-modal-title">
            {{ roleForm.id > 0 ? $t('ScanSetting.ApiAuth.EditRole') : $t('ScanSetting.ApiAuth.NewRole') }}
            <span v-if="roleForm.isBuiltin === 1" class="aa-tag-muted api-auth-builtin-badge">{{ $t('ScanSetting.ApiAuth.Builtin') }}</span>
          </span>
          <button type="button" class="api-auth-modal-close" @click="roleForm.show = false">&times;</button>
        </div>
        <div class="api-auth-modal-body">
          <div class="role-form-grid">
            <div>
              <label class="aa-label">{{ $t('ScanSetting.ApiAuth.FRoleName') }} <span class="text-danger">*</span></label>
              <input class="aa-input" v-model="roleForm.name" :disabled="roleForm.isBuiltin === 1" />
            </div>
            <div>
              <label class="aa-label">{{ $t('ScanSetting.ApiAuth.FRoleDesc') }}</label>
              <input class="aa-input" v-model="roleForm.description" />
            </div>
          </div>

          <div class="perm-editor">
            <!-- 左：权限树 -->
            <div class="perm-editor-tree">
              <div class="perm-editor-head">
                <span class="perm-editor-head-title">
                  {{ $t('ScanSetting.ApiAuth.FPickPerms') }}
                  <HintIcon :text="$t('ScanSetting.ApiAuth.FPickPermsHint')" />
                </span>
                <div class="perm-editor-actions">
                  <button type="button" class="perm-editor-link" :disabled="treeDisabled" @click="setAllPerms(true)">{{ $t('ScanSetting.ApiAuth.TreeSelectAll') }}</button>
                  <span class="perm-editor-dot">·</span>
                  <button type="button" class="perm-editor-link" :disabled="treeDisabled" @click="setAllPerms(false)">{{ $t('ScanSetting.ApiAuth.TreeClearAll') }}</button>
                  <span class="perm-editor-dot">·</span>
                  <button type="button" class="perm-editor-link" @click="expandAllPermTree(true)">{{ $t('ScanSetting.ApiAuth.TreeExpandAll') }}</button>
                  <span class="perm-editor-dot">·</span>
                  <button type="button" class="perm-editor-link" @click="expandAllPermTree(false)">{{ $t('ScanSetting.ApiAuth.TreeCollapseAll') }}</button>
                </div>
              </div>
              <div class="perm-editor-search">
                <input v-model="treeSearch" type="text" class="aa-input" :placeholder="$t('ScanSetting.ApiAuth.TreeSearch')" />
              </div>
              <div v-if="tree.length === 0" class="perm-editor-empty">
                <div class="aa-cell-dim mb-1">{{ $t('ScanSetting.ApiAuth.TreeLoadFail') }}</div>
                <button type="button" class="aa-btn aa-btn-ghost" :disabled="loading" @click="loadTree">
                  <span v-if="loading" class="aa-spin"></span>{{ $t('ScanSetting.ApiAuth.TreeLoadRetry') }}
                </button>
              </div>
              <div v-else class="perm-tree-wrap">
                <el-tree
                    ref="permTreeRef"
                    :data="tree"
                    node-key="id"
                    show-checkbox
                    :props="treeProps"
                    :indent="0"
                    :expand-on-click-node="false"
                    default-expand-all
                    :filter-node-method="filterPermNode"
                    @check="onPermCheck"
                >
                  <template #default="{ data }">
                    <span class="pnode" :class="'pnode-' + data.type">
                      <span class="pnode-title">{{ data.title }}</span>
                      <span v-if="data.type === 'group'" class="pnode-badge">{{ groupStats(data).checked }}/{{ groupStats(data).total }}</span>
                      <span v-else-if="data.permCode" class="pnode-code">{{ data.permCode }}</span>
                    </span>
                  </template>
                </el-tree>
                <div v-if="permFilterEmpty" class="perm-editor-nomatch">{{ $t('ScanSetting.ApiAuth.TreeNoMatch') }}</div>
              </div>
            </div>
            <!-- 右：已选权限实时面板 -->
            <div class="perm-editor-side">
              <div class="perm-editor-side-head">
                <span>{{ $t('ScanSetting.ApiAuth.PickPermsSelected') }}</span>
                <span class="perm-editor-side-count">{{ permSelectedCount }}</span>
              </div>
              <div class="perm-editor-chips">
                <span v-for="c in permSelectedChips" :key="c.id" class="perm-chip" :class="{ 'perm-chip-stale': c.stale }" :title="c.title || c.code">
                  <code>{{ c.code }}</code>
                  <button type="button" class="perm-chip-x" :disabled="treeDisabled" @click="removePermChip(c)" :aria-label="c.code">&times;</button>
                </span>
                <div v-if="permSelectedChips.length === 0" class="perm-editor-side-empty">{{ $t('ScanSetting.ApiAuth.PickPermsEmpty') }}</div>
              </div>
            </div>
          </div>
        </div>
        <div class="api-auth-modal-footer">
          <span class="api-auth-modal-footinfo">{{ $t('ScanSetting.ApiAuth.TreeSelectedCount', { n: permSelectedCount }) }}</span>
          <div class="api-auth-modal-footbtns">
            <button type="button" class="aa-btn aa-btn-ghost" @click="roleForm.show = false">{{ $t('common.cancel') }}</button>
            <button type="button" class="aa-btn aa-btn-primary" :disabled="saving" @click="saveRole">{{ $t('common.save') }}</button>
          </div>
        </div>
      </div>
    </div>

    <!-- ══════════ API Key 新建/编辑弹窗（卡片式权限组选择，2026-10-01）══════════ -->
    <div v-if="keyForm.show" class="api-auth-modal-overlay" @click.self="keyForm.show = false">
      <div class="api-auth-modal api-auth-modal-md">
        <div class="api-auth-modal-header">
          <span class="api-auth-modal-title">{{ keyForm.id > 0 ? $t('ScanSetting.ApiAuth.EditKey') : $t('ScanSetting.ApiAuth.NewKey') }}</span>
          <button type="button" class="api-auth-modal-close" @click="keyForm.show = false">&times;</button>
        </div>
        <div class="api-auth-modal-body">
          <div class="key-form-grid">
            <div>
              <label class="aa-label">{{ $t('ScanSetting.ApiAuth.FKeyName') }} <span class="text-danger">*</span></label>
              <input class="aa-input" v-model="keyForm.name" :placeholder="$t('ScanSetting.ApiAuth.KeyNamePh')" />
            </div>
            <div>
              <label class="aa-label">{{ $t('ScanSetting.ApiAuth.FKeyDesc') }}</label>
              <input class="aa-input" v-model="keyForm.description" />
            </div>
          </div>
          <div class="key-roles-head">
            <span class="perm-editor-head-title">
              {{ $t('ScanSetting.ApiAuth.KeyRolesTitle') }}
              <HintIcon :text="$t('ScanSetting.ApiAuth.FKeyPermsHint')" />
            </span>
            <span class="key-roles-union">{{ $t('ScanSetting.ApiAuth.KeyUnionCount', { n: keyUnionCount }) }}</span>
          </div>
          <div v-if="roles.length === 0" class="aa-cell-dim">{{ $t('ScanSetting.ApiAuth.NoRolesYet') }}</div>
          <div v-else class="key-role-grid">
            <button
                type="button" v-for="r in roles" :key="r.id"
                class="key-role-card" :class="{ active: keyForm.roles.includes(r.name) }"
                @click="toggleKeyRole(r.name)">
              <span class="key-role-top">
                <span class="key-role-check" aria-hidden="true"></span>
                <span class="key-role-name">{{ r.name }}</span>
                <span v-if="r.isBuiltin === 1" class="aa-tag-muted api-auth-builtin-badge">{{ $t('ScanSetting.ApiAuth.Builtin') }}</span>
              </span>
              <span class="key-role-desc">{{ r.description || '-' }}</span>
              <span class="key-role-meta">
                <template v-if="isSuperAdminRole(r)">{{ $t('ScanSetting.ApiAuth.AllPerms') }}</template>
                <template v-else>{{ $t('ScanSetting.ApiAuth.KeyPermCount', { n: (r.permCodes || []).length }) }}</template>
              </span>
            </button>
          </div>
        </div>
        <div class="api-auth-modal-footer">
          <span class="api-auth-modal-footinfo"></span>
          <div class="api-auth-modal-footbtns">
            <button type="button" class="aa-btn aa-btn-ghost" @click="keyForm.show = false">{{ $t('common.cancel') }}</button>
            <button type="button" class="aa-btn aa-btn-primary" :disabled="saving || !keyForm.name.trim()" @click="saveKey">{{ $t('common.save') }}</button>
          </div>
        </div>
      </div>
    </div>

    <!-- ══════════ 登录用户新建/编辑弹窗（卡片式权限组选择，2026-10-01）══════════
         编辑模式不显示密码框（原「新密码」字段在 user.update 里从未被提交，属死字段；
         改密走表格行的「重置密码」，语义清晰）。协议不变：user.create / user.update。 -->
    <div v-if="userForm.show" class="api-auth-modal-overlay" @click.self="userForm.show = false">
      <div class="api-auth-modal api-auth-modal-md">
        <div class="api-auth-modal-header">
          <span class="api-auth-modal-title">{{ userForm.id > 0 ? $t('ScanSetting.ApiAuth.EditUser') : $t('ScanSetting.ApiAuth.NewUser') }}</span>
          <button type="button" class="api-auth-modal-close" @click="userForm.show = false">&times;</button>
        </div>
        <div class="api-auth-modal-body">
          <div class="key-form-grid">
            <div>
              <label class="aa-label">{{ $t('ScanSetting.ApiAuth.FUsername') }} <span class="text-danger">*</span></label>
              <input class="aa-input" v-model="userForm.username" :disabled="userForm.id > 0" />
            </div>
            <div>
              <label class="aa-label">{{ $t('ScanSetting.ApiAuth.FDisplayName') }}</label>
              <input class="aa-input" v-model="userForm.displayName" />
            </div>
          </div>
          <div class="user-pwd-row" v-if="userForm.id === 0">
            <label class="aa-label">
              {{ $t('ScanSetting.ApiAuth.FPassword') }} <span class="text-danger">*</span>
              <HintIcon :text="$t('ScanSetting.ApiAuth.FPasswordHint')" />
            </label>
            <input type="password" class="aa-input" v-model="userForm.password" autocomplete="new-password" />
          </div>
          <div class="key-roles-head">
            <span class="perm-editor-head-title">
              {{ $t('ScanSetting.ApiAuth.KeyRolesTitle') }}
              <HintIcon :text="$t('ScanSetting.ApiAuth.FRolesHint')" />
            </span>
            <span class="key-roles-union">{{ $t('ScanSetting.ApiAuth.KeyUnionCount', { n: userUnionCount }) }}</span>
          </div>
          <div v-if="roles.length === 0" class="aa-cell-dim">{{ $t('ScanSetting.ApiAuth.NoRolesYet') }}</div>
          <div v-else class="key-role-grid">
            <button
                type="button" v-for="r in roles" :key="r.id"
                class="key-role-card" :class="{ active: userForm.roles.includes(r.name) }"
                @click="toggleUserRole(r.name)">
              <span class="key-role-top">
                <span class="key-role-check" aria-hidden="true"></span>
                <span class="key-role-name">{{ r.name }}</span>
                <span v-if="r.isBuiltin === 1" class="aa-tag-muted api-auth-builtin-badge">{{ $t('ScanSetting.ApiAuth.Builtin') }}</span>
              </span>
              <span class="key-role-desc">{{ r.description || '-' }}</span>
              <span class="key-role-meta">
                <template v-if="isSuperAdminRole(r)">{{ $t('ScanSetting.ApiAuth.AllPerms') }}</template>
                <template v-else>{{ $t('ScanSetting.ApiAuth.KeyPermCount', { n: (r.permCodes || []).length }) }}</template>
              </span>
            </button>
          </div>
        </div>
        <div class="api-auth-modal-footer">
          <span class="api-auth-modal-footinfo"></span>
          <div class="api-auth-modal-footbtns">
            <button type="button" class="aa-btn aa-btn-ghost" @click="userForm.show = false">{{ $t('common.cancel') }}</button>
            <button type="button" class="aa-btn aa-btn-primary" :disabled="saving || !userCanSave" @click="saveUser">{{ $t('common.save') }}</button>
          </div>
        </div>
      </div>
    </div>

    <!-- ══════════ 重置密码弹窗（2026-10-01）══════════
         旧实现用 window.prompt —— Electron 禁用 prompt()/alert()/confirm() 原生对话框，
         点击「重置密码」直接抛 "prompt() is and will not be supported"，改密功能完全不可用。
         改为自绘弹窗；「生成随机密码」一键生成强密码（生成后明文显示，便于当场复制交付）。 -->
    <div v-if="pwdForm.show" class="api-auth-modal-overlay" @click.self="pwdForm.show = false">
      <div class="api-auth-modal api-auth-modal-md">
        <div class="api-auth-modal-header">
          <span class="api-auth-modal-title">{{ $t('ScanSetting.ApiAuth.ResetPwdTitle', { name: pwdForm.username }) }}</span>
          <button type="button" class="api-auth-modal-close" @click="pwdForm.show = false">&times;</button>
        </div>
        <div class="api-auth-modal-body">
          <label class="aa-label">
            {{ $t('ScanSetting.ApiAuth.FNewPassword') }} <span class="text-danger">*</span>
          </label>
          <div class="pwd-gen-row">
            <input
                :type="pwdForm.visible ? 'text' : 'password'"
                class="aa-input" v-model="pwdForm.password"
                autocomplete="new-password" spellcheck="false" />
            <button type="button" class="aa-btn aa-btn-ghost" @click="fillRandomPassword">
              {{ $t('ScanSetting.ApiAuth.GenRandomPwd') }}
            </button>
          </div>
          <div class="pwd-gen-hint">{{ $t('ScanSetting.ApiAuth.ResetPwdHint') }}</div>
        </div>
        <div class="api-auth-modal-footer">
          <span class="api-auth-modal-footinfo"></span>
          <div class="api-auth-modal-footbtns">
            <button type="button" class="aa-btn aa-btn-ghost" @click="pwdForm.show = false">{{ $t('common.cancel') }}</button>
            <button type="button" class="aa-btn aa-btn-primary" :disabled="saving || pwdForm.password.length < 8" @click="confirmResetPassword">{{ $t('common.confirm') }}</button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// ApiAuthSetting.vue —— API 设置（TCP 指令 apiAuthManage）
// 保存联动：本组件不放置保存按钮，saveSvcConfig 由 ScanSetting 的 saveNodeConfig 调用
// （高级设置 > 保存配置 统一保存，2026-09-30，3.397）。
import { ref, reactive, onMounted, onUnmounted, computed, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
// 权限树用 Element Plus 的 el-tree（成熟库：级联勾选/半选/过滤/展开动画开箱即用）；
// 样式按需引入（chain: base + checkbox + icon + tree），主题经 --el-* → --tss-* 映射适配深色
import { ElTree } from 'element-plus'
import 'element-plus/es/components/tree/style/css.mjs'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
import HintIcon from '@/components/other/HintIcon.vue'

const { t } = useI18n()

// ── 权限树（el-tree）+ 右侧「已选权限」面板（2026-10-01 重设计）──
// 级联勾选语义与旧版一致：勾选父节点 = 勾选全部后代；保存时父节点自身的权限码
// 仅在**完全勾选**时包含（半选不包含）。分组节点无权限码，仅作级联容器。
// 深色适配：el-tree 的文字/边框/悬停等变量在 .perm-tree 作用域映射到 --tss-*（见样式）。
const permTreeRef = ref<InstanceType<typeof ElTree>>()
const treeSearch = ref('')
// 编辑内置 admin（只读）时整树禁勾
const treeDisabled = computed(() => roleForm.isBuiltin === 1 && roleForm.name === 'admin')
// 内置 admin 角色走角色名短路（控制器 Checker.go：HasRole("admin") 全通过），
// 其 PermCodes 恒为 "[]"（空）——UI 上凡显示权限码数量/列表处一律改显「全部权限」徽标，
// 避免"0 个权限码 = 什么都没有"的误导（2026-12-31）。
const isSuperAdminRole = (r: any): boolean => r?.isBuiltin === 1 && r?.name === 'admin'
const treeProps = {
  label: 'title',
  children: 'children',
  disabled: (): boolean => treeDisabled.value,
}

function walkTreeNodes(n: any, fn: (x: any) => void): void {
  fn(n)
  for (const c of n.children || []) walkTreeNodes(c, fn)
}

const idToNode = computed(() => {
  const m = new Map<string, any>()
  for (const root of tree.value) walkTreeNodes(root, (n) => m.set(n.id, n))
  return m
})

// 勾选态：checkedIds = 树内完全勾选的节点 id；staleCodes = 树里已不存在的存量权限码
// （角色历史保存的码在树升级后被移除时，保存原样保留，不静默丢弃）
const checkedIds = ref<string[]>([])
const staleCodes = ref<string[]>([])
const checkedIdSet = computed(() => new Set(checkedIds.value))
// 计数只统计**有权限码**的勾选节点（分组节点仅作级联容器，无权限码不计入）
const permSelectedCount = computed(() => {
  let n = staleCodes.value.length
  for (const id of checkedIds.value) {
    const node = idToNode.value.get(id)
    if (node && node.permCode) n++
  }
  return n
})

function syncChecked(): void {
  checkedIds.value = (permTreeRef.value?.getCheckedKeys() as unknown as string[]) || []
}
function onPermCheck(): void {
  syncChecked()
}

const permSelectedChips = computed(() => {
  const out: { id: string; code: string; title: string; stale: boolean }[] = []
  for (const id of checkedIds.value) {
    const n = idToNode.value.get(id)
    if (n && n.permCode) out.push({ id, code: n.permCode, title: String(n.title || ''), stale: false })
  }
  for (const c of staleCodes.value) out.push({ id: 'stale:' + c, code: c, title: '', stale: true })
  return out
})

// 右侧面板点 × 移除：树内节点级联取消（与其子节点一起，与勾选级联对称），存量码直接出列
function removePermChip(c: { id: string; code: string; stale: boolean }): void {
  if (treeDisabled.value) return
  if (c.stale) {
    staleCodes.value = staleCodes.value.filter((x) => x !== c.code)
    return
  }
  permTreeRef.value?.setChecked(c.id, false, true)
  syncChecked()
}

// 全选/清空：作用于全部树节点（分组无权限码，勾上不产生额外权限码，与旧版语义一致）
function setAllPerms(check: boolean): void {
  const tr: any = permTreeRef.value
  if (!tr) return
  if (!check) {
    tr.setCheckedKeys([])
  } else {
    tr.setCheckedKeys([...idToNode.value.keys()])
  }
  syncChecked()
}

// 展开/折叠全部：直接遍历 el-tree 内部 nodesMap 切 expanded
// （不走 :key 重挂载——重挂载会丢勾选态）
function expandAllPermTree(v: boolean): void {
  const tr: any = permTreeRef.value
  if (!tr) return
  for (const k of Object.keys(tr.store.nodesMap)) tr.store.nodesMap[k].expanded = v
}

// 搜索过滤（el-tree filter-node-method）：标题或权限码命中即保留，命中节点的父链自动展开
watch(treeSearch, (v) => permTreeRef.value?.filter(v))
function filterPermNode(query: string, data: any): boolean {
  const k = String(query || '').trim().toLowerCase()
  if (!k) return true
  return String(data.title || '').toLowerCase().includes(k) || String(data.permCode || '').toLowerCase().includes(k)
}
const permFilterEmpty = computed(() => {
  const k = treeSearch.value.trim().toLowerCase()
  if (!k || tree.value.length === 0) return false
  let any = false
  const walk = (list: any[]): void => {
    for (const n of list) {
      if (filterPermNode(k, n)) any = true
      if (n.children?.length) walk(n.children)
    }
  }
  walk(tree.value)
  return !any
})

// 分组徽标：已勾选后代 / 全部后代（直观看到每个模块选了多少）
function groupStats(data: any): { checked: number; total: number } {
  let total = 0
  let checked = 0
  walkTreeNodes(data, (n) => {
    if (n.id === data.id) return
    total++
    if (checkedIdSet.value.has(n.id)) checked++
  })
  return { checked, total }
}

// ── 状态 ──
const innerTab = ref<"users" | "roles" | "keys" | "cicd">("users")
const loading = ref(false)
const saving = ref(false)
const users = ref<any[]>([])
const roles = ref<any[]>([])
const tree = ref<any[]>([])
const keys = ref<any[]>([])
const newKeyPlain = ref("")

// 服务配置（Addr = host:port 合一输入框；HTTPS 恒启用；http=true 时与 HTTPS 共用
// 同一端口同时接受 HTTP 明文——连接自动识别协议，不再单独开明文端口，2026-10-01，3.425）
const svc = reactive<any>({ enabled: false, http: false, httpPort: 8080, addr: "", localIP: "", domain: "", jwtExpiry: 60, captchaEnabled: true, ipBanMaxFails: 15, ipBanMinutes: 15, runtimePort: 0, portShifted: false, runtimeAddr: "" })
const svcLoading = ref(false)
const addrPlaceholder = computed(() => `${svc.localIP || "0.0.0.0"}:8443`)
/**
 * 默认监听地址（= 占位符展示的那个值）。
 *
 * 与占位符同值是有意的：占位符只是灰字提示，**没填就是空**，而空地址保存必被控制器拒绝；
 * 且按面板既有口径「填本机 IP 与填 0.0.0.0 等价（都监听全部网卡，见 SvcAddrHint）」，
 * 取本机 IP 不会收窄监听范围；本机 IP 未知时退回用户点名的 0.0.0.0:8443。
 */
function defaultApiAddr(): string { return addrPlaceholder.value }
/** 打开「启用 API 服务」开关：地址为空时自动补默认值（用户要求：启用即自动有内容） */
function onServiceEnableToggle(): void {
  if (svc.enabled && !String(svc.addr || "").trim()) svc.addr = defaultApiAddr()
}
// 同端口双协议：HTTP 开启后同一地址两种协议都可访问（明文兜底给证书校验不过的工具）
const accessURL = computed(() => {
  const a = svc.addr || addrPlaceholder.value
  return svc.http ? `https://${a}　|　http://${a}` : `https://${a}`
})

const userForm = reactive<any>({ show: false, id: 0, username: "", displayName: "", password: "", roles: [] })
const roleForm = reactive<any>({ show: false, id: 0, name: "", description: "", permCodes: [] as string[], isBuiltin: 0 })
const keyForm = reactive<any>({ show: false, id: 0, name: "", description: "", roles: [] })

// ── TCP 请求/回执匹配（Action 维度；同一时刻每 Action 至多一个在途请求）──
// PendingApiAuth 在途项：attempt 记录读类指令已自动重发的次数（重试是同一项的重发续期，
// Busy 语义全程不变，见 sendApiAuth 上方注释）
const pending = new Map<string, PendingApiAuth>()

interface PendingApiAuth {
  resolve: (v: any) => void
  reject: (e: any) => void
  timer: ReturnType<typeof setTimeout> | 0
  attempt: number
}
let unsubscribeTcp: (() => void) | null = null
// TCP 连接状态：null=未知（如浏览器直开无 Electron）——超时文案据此区分提示
const tcpConnected = ref<boolean | null>(null)
/** TCP 未连接期间登记的待首载标记：连接建立后自动补一次 loadCurrent */
const pendingInitialLoad = ref(false)
let unsubscribeTcpStatus: (() => void) | null = null

// 请求超时（2026-10-01，3.410）：回执 base64 事故修好后，正常路径是**毫秒级**返回
// （3.408 前每个请求都撞 10s，故超时值长期被误当作"正常等待"）。现按场景区分：
//   · 读（*.list / tree.get / config.get）：5s —— 控制器繁忙时留足余量
//   · 写（create/update/delete/set/resetPassword）：5s —— 越短越早把控制权还给用户
// 两者当前同值，保留分档是为后续按需微调（如控制器真繁忙时可单独放宽读超时）。
const API_AUTH_TIMEOUT_MS = 5000

// 读类指令在控制器繁忙（首次启动初始化窗口/节点分发高峰）时自动重试（2026-12-31）。
// 动机（用户实测）：整个项目首次启动时控制器忙于 POC 分发/初始化，GUI 请求排队超过 5s
// 超时后界面直接报"控制器响应超时"，用户重试又撞 Busy 互斥——"根本加载不出来"。
// 只重试**幂等只读**指令（列表/树/配置读取），写操作绝不自动重试（防重复创建）。
// 实现口径：重试是**同一在途项的重发续期**（attempt 计数挂在 item 上， Busy 语义全程
// 不变），不是新调用递归——新调用递归会在延迟窗口里静默覆盖接管者的 pending 项
// （重蹈 3.413 修过的"pending.set 静默覆盖"坑）。
const API_AUTH_RETRY_MAX = 2
const API_AUTH_READ_ONLY_ACTIONS = new Set(["tree.get", "user.list", "role.list", "apikey.list", "config.get"])

function sendApiAuth(action: string, data: any = {}): Promise<any> {
  return new Promise((resolve, reject) => {
    // 浏览器直开（无 Electron preload）没有 TCP 通道：立即失败，避免空等
    if (!window.api?.TcpSend) {
      reject(new Error(t("ScanSetting.ApiAuth.NoElectron")))
      return
    }
    // TCP 已知断开时直接快速失败：照发必然干等满 5s 超时（2026-10-06）
    if (tcpConnected.value === false) {
      reject(new Error(t("ScanSetting.ApiAuth.TimeoutNotConnected")))
      return
    }
    if (pending.has(action)) {
      reject(new Error(t("ScanSetting.ApiAuth.Busy")))
      return
    }
    const item: PendingApiAuth = { resolve, reject, timer: 0, attempt: 0 }
    pending.set(action, item)
    window.api.TcpSend("MainGui", "apiAuthManage", "", "", JSON.stringify({
      CommandA: "apiAuthManage",
      Data: { Action: action, Data: data },
    }))
    armApiAuthTimer(action, data, item)
  })
}

/** armApiAuthTimer 装超时定时器；读类指令超时后原地重发（不回Busy、不换 promise）。 */
function armApiAuthTimer(action: string, data: any, item: PendingApiAuth): void {
  item.timer = setTimeout(() => {
    const p = pending.get(action)
    if (p !== item) return // 已被回执结算或被接管
    if (API_AUTH_READ_ONLY_ACTIONS.has(action) && item.attempt < API_AUTH_RETRY_MAX) {
      item.attempt += 1
      console.warn(`[ApiAuth] ${action} 超时，自动重发 ${item.attempt}/${API_AUTH_RETRY_MAX}`)
      window.api.TcpSend("MainGui", "apiAuthManage", "", "", JSON.stringify({
        CommandA: "apiAuthManage",
        Data: { Action: action, Data: data },
      }))
      armApiAuthTimer(action, data, item)
      return
    }
    pending.delete(action)
    // 超时文案按 TCP 连接状态区分：未连接 vs 已连接但无回执（控制器过旧需更新）
    const msg = tcpConnected.value === false
      ? t("ScanSetting.ApiAuth.TimeoutNotConnected")
      : t("ScanSetting.ApiAuth.TimeoutOldCtl")
    item.reject(new Error(msg))
  }, API_AUTH_TIMEOUT_MS)
}

function onTcpMessage(_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: unknown): void {
  try {
    if (!data) return
    let str: string
    const decoder = new TextDecoder("utf-8")
    if (typeof data === "string") str = data
    else if (data instanceof Uint8Array || Array.isArray(data)) str = decoder.decode(new Uint8Array(data as ArrayBuffer))
    else return
    const msg = typeof str === "string" ? JSON.parse(str) : null
    if (!msg || msg.CommandA !== "apiAuthManageResult") return
    const payload = msg.Data || {}
    const p = pending.get(payload.Action)
    if (!p) return
    pending.delete(payload.Action)
    if (p.timer) clearTimeout(p.timer) // 回执已到，撤掉超时定时器
    if (payload.OK) p.resolve(payload.Data)
    else p.reject(new Error(payload.Message || t("common.error")))
  } catch {
    /* 非本模块的帧，静默跳过 */
  }
}

// 行级在途标记（2026-10-01，3.413）：启用/停用与编辑弹窗**共用同一个 Action**
// （user.update / apikey.update）。若两处并发，后到者会撞 pending 的 Action key 被
// Busy 拒绝；更糟的是若同 tick 先后到达，`pending.set` 会**静默覆盖**前一个在途项，
// 其 Promise 永不 settle（UI 无声无息、连报错都没有）。
// 故对"同一行的启用/停用"加行级互斥：按钮在途期间 disable，从源头避免并发。
const busyUserId = ref<number | null>(null)
const busyKeyId = ref<number | null>(null)

// ── 加载 ──
async function loadUsers() { users.value = (await sendApiAuth("user.list")) || [] }
async function loadRoles() {
  const list = (await sendApiAuth("role.list")) || []
  // 旧版控制器对空权限码可能回 permCodes: null（Go nil 切片），模板 slice/length 会崩——统一归一为数组（2026-10-01）
  roles.value = (Array.isArray(list) ? list : []).map((r: any) => ({ ...r, permCodes: Array.isArray(r.permCodes) ? r.permCodes : [] }))
}
async function loadTree() { tree.value = (await sendApiAuth("tree.get")) || [] }
async function loadKeys() { keys.value = (await sendApiAuth("apikey.list")) || [] }

// 加载服务配置。
// 注意：这里**不再自行弹窗**（2026-10-01，3.410）——失败信息统一由 loadCurrent 汇总提示，
// 否则 loadCurrent 的独立捕获拿到的是"已消化"的异常、失败项漏记且会双弹窗。
// 但保存流程（saveSvcConfig 调用方）需要感知失败，故此处仍向上抛。
async function loadSvcConfig() {
  svcLoading.value = true
  try {
    const cfg = await sendApiAuth("config.get")
    if (cfg) {
      svc.enabled = !!cfg.Enabled
      svc.localIP = cfg.LocalIP || ""
      // Addr 为 "host:port"：host 为 0.0.0.0 或空时以本机 IP 呈现（保存即写回该值）；
      // 127.0.0.1 开头保持原样（监听本机回环，3.425 起是唯一绑定具体地址的写法）
      let addr = cfg.Addr || ":8443"
      if (addr.startsWith("0.0.0.0:") || addr.startsWith(":")) {
        addr = `${svc.localIP || "0.0.0.0"}:${addr.split(":").pop()}`
      }
      // 地址仍为空（cfg.Addr 空串且主机段也空等异常回包）：补默认值而不是留空 ——
      // 留空时界面只剩灰字占位符、保存必被控制器拒绝，用户无从判断该填什么（2026-10-13）。
      svc.addr = addr || defaultApiAddr()
      // HTTPEnabled：与 HTTPS 共用主端口的明文访问开关（3.425）；旧控制器语义为
      // 「独立明文端口」，布尔含义一致，直接沿用
      svc.http = !!cfg.HTTPEnabled
      // HTTPPort 仅旧控制器需要（新控制器按开关处理、忽略端口），保留回传以兼容
      svc.httpPort = cfg.HTTPPort || 8080
      svc.jwtExpiry = cfg.JWTExpiry || 60
      // 人机验证与 IP 封禁（2026-10-10）：旧控制器不回这两类字段时用默认值（true/15/15）
      svc.captchaEnabled = cfg.CaptchaEnabled === undefined ? true : !!cfg.CaptchaEnabled
      svc.ipBanMaxFails = cfg.IPBanMaxFails || 15
      svc.ipBanMinutes = cfg.IPBanMinutes || 15
      // 运行端口（3.441 端口冲突自动回退）：实际监听可能与配置不同，只读展示
      svc.runtimePort = cfg.RuntimePort || 0
      svc.portShifted = !!cfg.PortShifted
      svc.runtimeAddr = cfg.RuntimeAddr || ""
    }
  } finally {
    svcLoading.value = false
  }
}

// 保存服务配置（由 ScanSetting 的 saveNodeConfig 联动调用，2026-09-30，3.397）
// 注意键名必须与控制器 config.set 的入参结构体 apiSvcConfig 逐字对齐（见 dispatch/apiAuthManage.go）：
//   Enabled / Addr / Domain / HTTPEnabled / HTTPPort / JWTExpiry
// 曾误传 TLS 且漏传 HTTPEnabled/HTTPPort ⇒ 服务配置丢字段（协议字段是跨语言契约，漏改不报错、只是值恒空）。
// 3.425 起新控制器把 HTTPEnabled 当「同端口明文访问」开关、忽略 HTTPPort；HTTPPort 继续回传
// 是为了让**旧控制器**（按 HTTPEnabled+HTTPPort 开独立明文端口）保存后不丢开关状态。
// 保存服务配置（由 ScanSetting 的 saveNodeConfig 联动调用，2026-09-30，3.397）
// 注意键名必须与控制器 config.set 的入参结构体 apiSvcConfig 逐字对齐（见 dispatch/apiAuthManage.go）：
//   Enabled / Addr / Domain / HTTPEnabled / HTTPPort / JWTExpiry
//   + CaptchaEnabled / IPBanMaxFails / IPBanMinutes（2026-10-10 人机验证与 IP 封禁）
// 曾误传 TLS 且漏传 HTTPEnabled/HTTPPort ⇒ 服务配置丢字段（协议字段是跨语言契约，漏改不报错、只是值恒空）。
// 3.425 起新控制器把 HTTPEnabled 当「同端口明文访问」开关、忽略 HTTPPort；HTTPPort 继续回传
// 是为了让**旧控制器**（按 HTTPEnabled+HTTPPort 开独立明文端口）保存后不丢开关状态。
async function saveSvcConfig(): Promise<void> {
  await sendApiAuth("config.set", {
    Enabled: !!svc.enabled,
    Addr: svc.addr,
    Domain: svc.domain,
    HTTPEnabled: !!svc.http,
    HTTPPort: svc.httpPort || 8080,
    JWTExpiry: svc.jwtExpiry,
    CaptchaEnabled: !!svc.captchaEnabled,
    IPBanMaxFails: svc.ipBanMaxFails,
    IPBanMinutes: svc.ipBanMinutes,
  })
}

// loadCurrent 全量刷新（2026-10-01 加固，3.410；2026-10-06 增加失败原因透出 + 自动静默重试）
//
// ⚠️ 旧版是「顺序 await + 单个外层 try/catch」：任一子请求抛错（如某 Action 超时）
// 会直接跳出 try，**后续所有加载都被跳过** —— 表现为"权限树为空 + 其它页签也无数据"
// （真机事故：回执 base64 双重包裹导致每个请求都 10s 超时，权限树空白）。
// 现改为**每个子请求独立捕获**：单个失败只记该区错误，不阻断其余加载；最后汇总提示一次。
//
// ⚠️ 2026-10-06（3.498）启动报错治理：本面板 v-show 常驻挂载，GUI 一启动就会在"TCP 刚连上
// 控制器"的窗口期自动首载——此时控制器可能尚未就绪（或连接即将切换），role.list / tree.get /
// user.list 失败会立刻全局弹错（真机表现：GUI 启动即弹"以下内容加载失败：roles, tree, users"，
// 而用户可能根本没打开过设置页）。治理口径：
//   · **自动触发**的首载/补载失败 → 不弹错，静默登记 pendingInitialLoad + 延时重试
//     （TCP 重连也会自动补载）；连续 AUTO_RETRY_MAX 次仍失败才弹一次错（多半是真故障）；
//   · **用户主动**刷新（切页签 switchTab）失败 → 立即弹错；
//   · 失败项从裸模块名升级为「模块名 (原因)」，超时/Busy/控制器拒绝一眼可辨。
async function loadCurrent(manual = false) {
  // 已有一轮加载在途时不再并发：pending Map 按 Action 互斥会拒绝重复请求，
  // 并发第二轮只会整体失败。自动场景登记 pending，等本轮结束后由重试/TCP 重连补载。
  if (loading.value) {
    if (!manual) pendingInitialLoad.value = true
    return
  }
  // TCP 未连接时静默挂起（2026-10-04 用户需求）：面板 v-show 常驻挂载，启动期比 TCP
  // 建连更早——此时发起请求必然全部失败并弹"加载失败"，吓到用户。登记 pending，
  // 等 tcpBus 状态变为已连接后自动补一次首载。
  if (tcpConnected.value !== true) {
    pendingInitialLoad.value = true
    return
  }
  loading.value = true
  const failures: string[] = []
  // 包裹单个任务：失败仅记录「标签 (原因)」，不抛出（保证后续任务继续执行）
  const step = async (label: string, fn: () => Promise<unknown>) => {
    try {
      await fn()
    } catch (e: any) {
      const reason = String(e?.message || e || '').trim()
      failures.push(reason ? `${label} (${reason})` : label)
    }
  }
  try {
    await step("config", loadSvcConfig)
    // 权限组/权限树是「新建/编辑」表单的共用依赖，缺失时自动补拉（带各自失败隔离）
    if (roles.value.length === 0) await step("roles", loadRoles)
    if (tree.value.length === 0) await step("tree", loadTree)
    if (innerTab.value === "users") await step("users", loadUsers)
    else if (innerTab.value === "roles") await step("roles", loadRoles)
    else if (innerTab.value === "keys") await step("keys", loadKeys)
    if (failures.length === 0) {
      autoRetryLeft = AUTO_RETRY_MAX // 成功：恢复自动重试额度
      return
    }
    if (manual) {
      // 用户主动刷新：立即弹错（带原因），额度重置，下次自动重试从头计
      autoRetryLeft = AUTO_RETRY_MAX
      $alert.error(t("common.error"), `${t("ScanSetting.ApiAuth.LoadPartialFail")}${failures.join(", ")}`)
      return
    }
    scheduleAutoRetry(failures)
  } finally {
    // 无论成败都必须解锁（旧版若 catch 分支本身再抛错则会永久卡住 loading）
    loading.value = false
  }
}

// ── 自动首载失败的静默重试（2026-10-06，3.498）──
// 自动触发（挂载首载 / TCP 重连补载）失败时的兜底：GUI 启动早期控制器未必就绪，
// 直接弹错既吓人也不解决问题。这里静默延时重试，AUTO_RETRY_MAX 次用尽仍失败才弹错。
const AUTO_RETRY_MAX = 2
const AUTO_RETRY_DELAY_MS = 15000
let autoRetryLeft = AUTO_RETRY_MAX
let autoRetryTimer: ReturnType<typeof setTimeout> | 0 = 0

function scheduleAutoRetry(failures: string[]) {
  if (autoRetryTimer) { clearTimeout(autoRetryTimer); autoRetryTimer = 0 }
  // TCP 已断开：不安排定时重试，登记 pending 让"重连成功"来触发补载
  if (tcpConnected.value !== true) {
    pendingInitialLoad.value = true
    return
  }
  if (autoRetryLeft > 0) {
    autoRetryLeft--
    autoRetryTimer = setTimeout(() => {
      autoRetryTimer = 0
      if (tcpConnected.value === true) void loadCurrent(false)
      else pendingInitialLoad.value = true
    }, AUTO_RETRY_DELAY_MS)
    return
  }
  // 自动重试用尽仍失败：多半是真故障（控制器过旧 / 服务异常），弹一次带原因的错误
  autoRetryLeft = AUTO_RETRY_MAX
  $alert.error(t("common.error"), `${t("ScanSetting.ApiAuth.LoadPartialFail")}${failures.join(", ")}`)
}

function switchTab(tab: "users" | "roles" | "keys" | "cicd") {
  innerTab.value = tab
  // CI/CD 接入是纯前端示例区（不读数据库表），无需触发数据加载
  if (tab !== "cicd") loadCurrent(true)
}

// ── 用户操作（新建/编辑走弹窗，权限组卡片式选择，2026-10-01）──
function openUserForm(u: any) {
  if (u) {
    Object.assign(userForm, { show: true, id: u.id, username: u.username, displayName: u.displayName, password: "", roles: [...(u.roles || [])] })
  } else {
    Object.assign(userForm, { show: true, id: 0, username: "", displayName: "", password: "", roles: ["viewer"] })
  }
}

// 权限组卡片点击勾选/取消（多选，与 Key 弹窗同款交互）
function toggleUserRole(name: string): void {
  const i = userForm.roles.indexOf(name)
  if (i >= 0) userForm.roles.splice(i, 1)
  else userForm.roles.push(name)
}

// 用户的最终权限 = 所选权限组权限码的并集（卡片头部实时展示条数）
const userUnionCount = computed(() => {
  const set = new Set<string>()
  for (const r of roles.value) {
    if (userForm.roles.includes(r.name)) for (const c of r.permCodes || []) set.add(c)
  }
  return set.size
})

// 保存门控：新建必须填用户名 + 密码；编辑只改显示名/权限组（改密走「重置密码」）
const userCanSave = computed(() => {
  if (userForm.id > 0) return true
  return !!userForm.username.trim() && !!userForm.password
})

async function saveUser() {
  saving.value = true
  try {
    if (userForm.id > 0) {
      await sendApiAuth("user.update", {
        id: userForm.id,
        displayName: userForm.displayName,
        roles: userForm.roles,
        extraPermCodes: [],
        status: 1,
      })
    } else {
      await sendApiAuth("user.create", {
        username: userForm.username,
        password: userForm.password,
        displayName: userForm.displayName,
        roles: userForm.roles,
        extraPermCodes: [],
      })
    }
    userForm.show = false
    $alert.success(t("common.tip"), t("ScanSetting.ApiAuth.SaveOk"))
    await loadUsers()
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  } finally {
    saving.value = false
  }
}

// ── 重置密码（2026-10-01 改自绘弹窗）──
// 旧实现 window.prompt 在 Electron 中被禁用（"prompt() is and will not be supported"），
// 点击「重置密码」直接抛未捕获异常，改密功能完全不可用。
const pwdForm = reactive<any>({ show: false, id: 0, username: "", password: "", visible: false })

function resetUserPassword(u: any) {
  Object.assign(pwdForm, { show: true, id: u.id, username: u.username, password: "", visible: false })
}

// 随机强密码：crypto.getRandomValues + 拒绝采样（消除取模偏差）；
// 16 位，大小写/数字/符号至少各 1；字符集与控制器 genInitAdminPassword 同口径
// （剔除易混淆的 I l 1 / O 0，符号避开引号与反斜杠，防 JSON/日志转义后不可读）
function randomPassword(): string {
  const upper = "ABCDEFGHJKLMNPQRSTUVWXYZ"
  const lower = "abcdefghijkmnpqrstuvwxyz"
  const digits = "23456789"
  const symbols = "!@#$%^&*-_=+?"
  const all = upper + lower + digits + symbols
  const randIdx = (len: number): number => {
    const limit = Math.floor(0x100000000 / len) * len
    const buf = new Uint32Array(1)
    do { crypto.getRandomValues(buf) } while (buf[0] >= limit)
    return buf[0] % len
  }
  const out: string[] = [upper, lower, digits, symbols].map((set) => set[randIdx(set.length)])
  while (out.length < 16) out.push(all[randIdx(all.length)])
  // Fisher–Yates 洗牌：打散"前 4 位必然四类各一"的可预测结构
  for (let i = out.length - 1; i > 0; i--) {
    const j = randIdx(i + 1)
    ;[out[i], out[j]] = [out[j], out[i]]
  }
  return out.join("")
}

function fillRandomPassword() {
  pwdForm.password = randomPassword()
  pwdForm.visible = true // 生成后以明文显示，管理员当场核对/复制后交付
}

async function confirmResetPassword() {
  saving.value = true
  try {
    await sendApiAuth("user.resetPassword", { id: pwdForm.id, password: pwdForm.password })
    pwdForm.show = false
    $alert.success(t("common.tip"), t("ScanSetting.ApiAuth.SaveOk"))
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  } finally {
    saving.value = false
  }
}

async function toggleUserStatus(u: any) {
  const next = u.status === 1 ? 0 : 1
  // 行级互斥（见 busyUserId 注释）：与编辑弹窗共用 user.update，禁止并发
  if (busyUserId.value !== null) return
  busyUserId.value = u.id
  try {
    await sendApiAuth("user.update", {
      id: u.id,
      displayName: u.displayName,
      roles: u.roles,
      extraPermCodes: u.extraPermCodes || [],
      status: next,
    })
    await loadUsers()
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  } finally {
    busyUserId.value = null
  }
}

async function deleteUser(u: any) {
  const ok = await $alert.confirm(t("common.confirmDelete"), t("ScanSetting.ApiAuth.ConfirmDeleteUser", { name: u.username }), { type: "error", confirmText: t("common.deleteNow") })
  if (!ok) return
  try {
    await sendApiAuth("user.delete", { id: u.id })
    await loadUsers()
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  }
}

// ── 权限组操作（新建/编辑走弹窗树形配置）──
async function openRoleForm(r: any) {
  // 权限树未加载（首次打开/之前加载失败）时自动重试，避免弹窗内树为空
  if (tree.value.length === 0 && !loading.value) {
    loading.value = true
    try { await loadTree() } catch { /* 失败已在弹窗内提示 */ } finally { loading.value = false }
  }
  treeSearch.value = "" // 每次打开弹窗清掉上次的搜索过滤
  if (r) {
    Object.assign(roleForm, { show: true, id: r.id, name: r.name, description: r.description, permCodes: [...(r.permCodes || [])], isBuiltin: r.isBuiltin })
  } else {
    Object.assign(roleForm, { show: true, id: 0, name: "", description: "", permCodes: [] as string[], isBuiltin: 0 })
  }
  // 初始化 el-tree 勾选态：存量权限码 → 树节点 id；树里已不存在的码进 staleCodes（保存时原样保留）
  const codeToId = new Map<string, string>()
  for (const root of tree.value) walkTreeNodes(root, (n) => { if (n.permCode) codeToId.set(n.permCode, n.id) })
  const ids: string[] = []
  staleCodes.value = []
  if (r) {
    for (const c of r.permCodes || []) {
      const id = codeToId.get(c)
      if (id) ids.push(id)
      else staleCodes.value.push(c)
    }
  }
  checkedIds.value = ids
  await nextTick()
  permTreeRef.value?.setCheckedKeys(ids)
}

// 保存的权限码 = 完全勾选节点的权限码 ∪ 树里已不存在的存量码（去重）
function roleFormPermCodes(): string[] {
  const out = new Set<string>()
  for (const id of checkedIds.value) {
    const code = idToNode.value.get(id)?.permCode
    if (code) out.add(code)
  }
  for (const c of staleCodes.value) out.add(c)
  return [...out]
}

async function saveRole() {
  saving.value = true
  try {
    const permCodes = roleFormPermCodes()
    if (roleForm.id > 0) {
      await sendApiAuth("role.update", { id: roleForm.id, description: roleForm.description, permCodes })
    } else {
      await sendApiAuth("role.create", { name: roleForm.name, description: roleForm.description, permCodes })
    }
    roleForm.show = false
    $alert.success(t("common.tip"), t("ScanSetting.ApiAuth.SaveOk"))
    await loadRoles()
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  } finally {
    saving.value = false
  }
}

async function deleteRole(r: any) {
  const ok = await $alert.confirm(t("common.confirmDelete"), t("ScanSetting.ApiAuth.ConfirmDeleteRole", { name: r.name }), { type: "error", confirmText: t("common.deleteNow") })
  if (!ok) return
  try {
    await sendApiAuth("role.delete", { id: r.id })
    await loadRoles()
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  }
}

// ── API Key 操作（新建/编辑走弹窗，权限组卡片式选择，2026-10-01）──
function openKeyForm(k: any) {
  if (k) {
    Object.assign(keyForm, { show: true, id: k.id, name: k.name, description: k.description, roles: [...(k.roles || [])] })
  } else {
    Object.assign(keyForm, { show: true, id: 0, name: "", description: "", roles: ["viewer"] })
  }
}

// 权限组卡片点击勾选/取消（多选）
function toggleKeyRole(name: string): void {
  const i = keyForm.roles.indexOf(name)
  if (i >= 0) keyForm.roles.splice(i, 1)
  else keyForm.roles.push(name)
}

// Key 的最终权限 = 所选权限组权限码的并集（卡片头部实时展示条数）
const keyUnionCount = computed(() => {
  const set = new Set<string>()
  for (const r of roles.value) {
    if (keyForm.roles.includes(r.name)) for (const c of r.permCodes || []) set.add(c)
  }
  return set.size
})

async function saveKey() {
  saving.value = true
  try {
    if (keyForm.id > 0) {
      await sendApiAuth("apikey.update", {
        id: keyForm.id,
        name: keyForm.name,
        description: keyForm.description,
        roles: keyForm.roles,
        extraPermCodes: [],
      })
      keyForm.show = false
    } else {
      const plain = await sendApiAuth("apikey.create", {
        name: keyForm.name,
        description: keyForm.description,
        roles: keyForm.roles,
        extraPermCodes: [],
      })
      newKeyPlain.value = plain?.apiKey || ""
      keyForm.show = false
    }
    $alert.success(t("common.tip"), t("ScanSetting.ApiAuth.SaveOk"))
    await loadKeys()
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  } finally {
    saving.value = false
  }
}

async function copyNewKey() {
  try {
    await navigator.clipboard.writeText(newKeyPlain.value)
    $alert.success(t("common.tip"), t("ScanSetting.ApiAuth.CopyOk"))
  } catch {
    $alert.error(t("common.error"), t("ScanSetting.ApiAuth.CopyFail"))
  }
}

async function toggleKeyActive(k: any) {
  const next = k.active === 1 ? 0 : 1
  // 行级互斥（见 busyKeyId 注释）：与编辑弹窗共用 apikey.update，禁止并发
  if (busyKeyId.value !== null) return
  busyKeyId.value = k.id
  try {
    await sendApiAuth("apikey.update", {
      id: k.id,
      name: k.name,
      description: k.description,
      roles: k.roles,
      extraPermCodes: k.extraPermCodes || [],
      active: next,
    })
    await loadKeys()
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  } finally {
    busyKeyId.value = null
  }
}

async function deleteKey(k: any) {
  const ok = await $alert.confirm(t("common.confirmDelete"), t("ScanSetting.ApiAuth.ConfirmDeleteKey", { name: k.name }), { type: "error", confirmText: t("common.deleteNow") })
  if (!ok) return
  try {
    await sendApiAuth("apikey.delete", { id: k.id })
    await loadKeys()
  } catch (e: any) {
    $alert.error(t("common.error"), e?.message || String(e))
  }
}

// ── 辅助 ──
function formatTime(ms: number): string {
  if (!ms) return "-"
  try {
    return new Date(ms).toLocaleString()
  } catch {
    return "-"
  }
}

// ── CI/CD 接入（2026-11-14）：四平台示例脚本（纯前端生成，读 svc 地址拼基址）──
// 服务端端点：POST /api/v1/ci/scan（创建，StartNow 默认 true）+ GET|POST /api/v1/ci/gate
// （门禁判定，Gate=pass/fail/pending）。示例统一「创建 → 轮询 gate 到终态 → 按结论退出」。
// 注意：GitHub Actions 的 \${{ ... }} 插值在 JS 模板串里必须转义；shell 变量一律
// $VAR 不带花括号；[ 判断 ] 用 if/fi（`[ ] && cmd` 在 set -e 下会误退）。
type CicdPlat = { id: string; label: string; title: string }

const cicdPlat = ref("github")
const cicdPlatforms: CicdPlat[] = [
  { id: "github", label: "ScanSetting.ApiAuth.Cicd.PlatGitHub", title: ".github/workflows/testsecscan.yml" },
  { id: "gitlab", label: "ScanSetting.ApiAuth.Cicd.PlatGitLab", title: ".gitlab-ci.yml" },
  { id: "jenkins", label: "ScanSetting.ApiAuth.Cicd.PlatJenkins", title: "Jenkinsfile" },
  { id: "shell", label: "ScanSetting.ApiAuth.Cicd.PlatShell", title: "tss-ci.sh" },
]
const currentCicdSample = computed(() => {
  const plat = cicdPlatforms.find((p) => p.id === cicdPlat.value) || cicdPlatforms[0]
  return { title: plat.title, code: cicdSamples.value[plat.id] || "" }
})

/** CI 示例的控制器基址（HTTPS 恒可用；svc.http 开启时也可改用 http:// 免证书问题） */
const cicdBaseUrl = computed(() => {
  const a = String(svc.addr || "").trim() || addrPlaceholder.value
  return `https://${a}`
})

const cicdSamples = computed<Record<string, string>>(() => {
  const base = cicdBaseUrl.value
  return {
    // ── GitHub Actions：Key 存 Settings > Secrets and variables > Actions ──
    github: `# .github/workflows/testsecscan.yml
# 前置：仓库 Settings > Secrets and variables > Actions 添加 Secret 变量 TSS_API_KEY
name: TestSecScan
on: [push]
jobs:
  scan:
    runs-on: ubuntu-latest
    steps:
      - name: TestSecScan 扫描与门禁
        env:
          TSS_URL: "${base}"
          TSS_API_KEY: \${{ secrets.TSS_API_KEY }}
          TSS_URLS: "https://staging.example.com"
          TSS_FAIL_ON: "critical,high"
        run: |
          BODY=$(printf '{"Urls":["%s"],"TaskName":"%s"}' "$TSS_URLS" "gh-\${{ github.repository }}-\${{ github.run_id }}")
          TASK=$(curl -sk -X POST "$TSS_URL/api/v1/ci/scan" \\
            -H "X-Api-Key: $TSS_API_KEY" -H "Content-Type: application/json" -d "$BODY")
          TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')
          echo "任务: $TASKIDE"
          GATE_V="pending"
          for i in $(seq 1 60); do
            GATE=$(curl -sk "$TSS_URL/api/v1/ci/gate" \\
              -H "X-Api-Key: $TSS_API_KEY" -H "Content-Type: application/json" \\
              -d "{\\"TaskIde\\":\\"$TASKIDE\\",\\"FailOn\\":\\"$TSS_FAIL_ON\\"}")
            FINISHED=$(echo "$GATE" | jq -r '.data.Finished')
            GATE_V=$(echo "$GATE" | jq -r '.data.Gate')
            if [ "$FINISHED" = "true" ]; then break; fi
            sleep 15
          done
          echo "门禁结论: $GATE_V"
          echo "$GATE" | jq -r '.data.Reasons[]?'
          if [ "$GATE_V" != "pass" ]; then exit 1; fi
`,

    // ── GitLab CI：Key 存 Settings > CI/CD > Variables（勾 Masked）──
    gitlab: `# .gitlab-ci.yml
# 前置：Settings > CI/CD > Variables 添加变量 TSS_API_KEY（勾选 Masked）
testsecscan:
  stage: test
  image: curlimages/curl:latest   # 需含 jq；可用自带 jq 的镜像或改用 alpine:apk add jq
  variables:
    TSS_URL: "${base}"
    TSS_URLS: "https://staging.example.com"
    TSS_FAIL_ON: "critical,high"
  script:
    - BODY=$(printf '{"Urls":["%s"],"TaskName":"%s"}' "$TSS_URLS" "gl-$CI_PIPELINE_ID")
    - TASK=$(curl -sk -X POST "$TSS_URL/api/v1/ci/scan" -H "X-Api-Key: $TSS_API_KEY" -H "Content-Type: application/json" -d "$BODY")
    - TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')
    - echo "任务: $TASKIDE"
    - |
      GATE_V="pending"
      for i in $(seq 1 60); do
        GATE=$(curl -sk "$TSS_URL/api/v1/ci/gate" -H "X-Api-Key: $TSS_API_KEY" -H "Content-Type: application/json" -d "{\\"TaskIde\\":\\"$TASKIDE\\",\\"FailOn\\":\\"$TSS_FAIL_ON\\"}")
        FINISHED=$(echo "$GATE" | jq -r '.data.Finished')
        GATE_V=$(echo "$GATE" | jq -r '.data.Gate')
        if [ "$FINISHED" = "true" ]; then break; fi
        sleep 15
      done
      echo "门禁结论: $GATE_V"
      echo "$GATE" | jq -r '.data.Reasons[]?'
      if [ "$GATE_V" != "pass" ]; then exit 1; fi
`,

    // ── Jenkins：Key 存 Manage Jenkins > Credentials（Secret text）──
    jenkins: `// Jenkinsfile（declarative pipeline）
// 前置：Manage Jenkins > Credentials 添加 Secret text，ID = TSS_API_KEY
pipeline {
  agent any
  environment {
    TSS_URL = '${base}'
    TSS_URLS = 'https://staging.example.com'
    TSS_FAIL_ON = 'critical,high'
  }
  stages {
    stage('TestSecScan 门禁') {
      steps {
        withCredentials([string(credentialsId: 'TSS_API_KEY', variable: 'TSS_API_KEY')]) {
          sh \'\'\'
            BODY=$(printf '{"Urls":["%s"],"TaskName":"%s"}' "$TSS_URLS" "jenkins-$BUILD_NUMBER")
            TASK=$(curl -sk -X POST "$TSS_URL/api/v1/ci/scan" \\
              -H "X-Api-Key: $TSS_API_KEY" -H "Content-Type: application/json" -d "$BODY")
            TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')
            echo "任务: $TASKIDE"
            GATE_V="pending"
            for i in $(seq 1 60); do
              GATE=$(curl -sk "$TSS_URL/api/v1/ci/gate" \\
                -H "X-Api-Key: $TSS_API_KEY" -H "Content-Type: application/json" \\
                -d "{\\"TaskIde\\":\\"$TASKIDE\\",\\"FailOn\\":\\"$TSS_FAIL_ON\\"}")
              FINISHED=$(echo "$GATE" | jq -r '.data.Finished')
              GATE_V=$(echo "$GATE" | jq -r '.data.Gate')
              if [ "$FINISHED" = "true" ]; then break; fi
              sleep 15
            done
            echo "门禁结论: $GATE_V"
            echo "$GATE" | jq -r '.data.Reasons[]?'
            if [ "$GATE_V" != "pass" ]; then exit 1; fi
          \'\'\'
        }
      }
    }
  }
}
`,

    // ── 通用 Shell：任意流水线内联调用 / 本机定时任务 ──
    shell: `#!/usr/bin/env bash
# TestSecScan CI/CD 门禁脚本：创建任务 → 轮询门禁 → 按结论退出
# 退出码：0=pass（门禁通过） 1=fail（存在超标漏洞或任务未正常完成） 2=轮询超时
# 依赖：curl、jq
set -euo pipefail

TSS_URL="$1"
if [ -z "$TSS_URL" ]; then echo "用法: TSS_API_KEY=xx TSS_URLS=xx ./tss-ci.sh https://<控制器地址:8443>"; exit 2; fi
TSS_API_KEY="\${TSS_API_KEY:?请先设置环境变量 TSS_API_KEY}"
TSS_URLS="\${TSS_URLS:?请先设置环境变量 TSS_URLS（多个用逗号分隔）}"
TSS_FAIL_ON="\${TSS_FAIL_ON:-critical,high}"   # 存在即失败的等级，可改为 critical,high,medium 等
TSS_MAX_WAIT="\${TSS_MAX_WAIT:-900}"           # 最大等待秒数（15 秒一轮）
CURL_INSECURE=(-k)                             # 自签证书用 -k；正式证书可置空 CURL_INSECURE=()

# 逗号分隔的 URL 清单 → JSON 数组
URLS_JSON=""
FIRST=1
for u in $(echo "$TSS_URLS" | tr ',' ' '); do
  u=$(echo "$u" | xargs)
  if [ -z "$u" ]; then continue; fi
  if [ "$FIRST" = "1" ]; then URLS_JSON="\\"$u\\""; FIRST=0; else URLS_JSON="$URLS_JSON, \\"$u\\""; fi
done

# 1) 创建任务（StartNow 默认 true：创建即排队启动）
BODY=$(printf '{"Urls":[%s],"TaskName":"%s"}' "$URLS_JSON" "ci-$(date +%Y%m%d%H%M%S)")
TASK=$(curl "\${CURL_INSECURE[@]}" -s -X POST "$TSS_URL/api/v1/ci/scan" \\
  -H "X-Api-Key: $TSS_API_KEY" -H "Content-Type: application/json" -d "$BODY")
TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')
echo "任务: $TASKIDE"

# 2) 轮询门禁直到终态
GATE_V="pending"
i=0
while :; do
  GATE=$(curl "\${CURL_INSECURE[@]}" -s "$TSS_URL/api/v1/ci/gate" \\
    -H "X-Api-Key: $TSS_API_KEY" -H "Content-Type: application/json" \\
    -d "{\\"TaskIde\\":\\"$TASKIDE\\",\\"FailOn\\":\\"$TSS_FAIL_ON\\"}")
  FINISHED=$(echo "$GATE" | jq -r '.data.Finished')
  GATE_V=$(echo "$GATE" | jq -r '.data.Gate')
  if [ "$FINISHED" = "true" ]; then break; fi
  i=$((i+15))
  if [ "$i" -ge "$TSS_MAX_WAIT" ]; then echo "等待超时（$TSS_MAX_WAIT 秒）"; exit 2; fi
  sleep 15
done

# 3) 输出原因并按结论退出
echo "门禁结论: $GATE_V"
echo "$GATE" | jq -r '.data.Reasons[]?'
if [ "$GATE_V" != "pass" ]; then exit 1; fi
exit 0
`,
  }
})

async function copyCicdText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    $alert.success(t("common.tip"), t("ScanSetting.ApiAuth.Cicd.Copied"))
  } catch {
    $alert.error(t("common.error"), t("ScanSetting.ApiAuth.Cicd.CopyFail"))
  }
}

onMounted(async () => {
  unsubscribeTcp = tcpBus.on("*", onTcpMessage)
  unsubscribeTcpStatus = tcpBus.onStatusChange((status: any) => {
    const was = tcpConnected.value
    tcpConnected.value = !!status?.connected
    // 启动期挂起的首载：TCP 建连后自动补上（不再弹"加载失败"吓用户）
    if (!was && tcpConnected.value && pendingInitialLoad.value) {
      pendingInitialLoad.value = false
      // TCP 刚重连成功：自动重试额度恢复满额（新一轮环境，旧的失败计数不再适用）
      if (autoRetryTimer) { clearTimeout(autoRetryTimer); autoRetryTimer = 0 }
      autoRetryLeft = AUTO_RETRY_MAX
      void loadCurrent(false)
    }
  })
  // 注意：loadCurrent() 内部已含 loadSvcConfig（带失败隔离），此处勿再单独调用，
  // 否则重复请求 + 未捕获异常会打断挂载（2026-10-01，3.410）。
  await loadCurrent()
})

onUnmounted(() => {
  if (unsubscribeTcp) { unsubscribeTcp(); unsubscribeTcp = null }
  if (unsubscribeTcpStatus) { unsubscribeTcpStatus(); unsubscribeTcpStatus = null }
  // 组件卸载时清掉在途请求的超时定时器并拒绝其 Promise，避免"组件已销毁但定时器仍在跑"
  // 以及悬挂的 pending 项（否则再次挂载时同 Action 会被 Busy 误挡）。
  pending.forEach((p) => {
    if (p.timer) clearTimeout(p.timer)
  })
  pending.clear()
  if (autoRetryTimer) { clearTimeout(autoRetryTimer); autoRetryTimer = 0 }
})

// 保存联动入口（ScanSetting 的 saveNodeConfig 调用）
defineExpose({ saveSvcConfig })
</script>

<style scoped>
/* ══════════ 2026-10-01 第二轮整页现代化重设计（aa-* 自绘体系）══════════
   设计口径：
   · 全部颜色走 --tss-* 主题变量（深浅色自动跟随），组件级语义色（--aa-*）在根上
     定义浅色默认、html[data-tss-base='dark'] 覆盖深色值；
   · 字号体系：卡片标题 15 / 表格正文 13.5 / 表头与辅助 12 / 控件 14——修复旧版
     「整体字太小」的反馈（原 settings-card-header 13px + table-sm .25rem 内距）；
   · 状态徽章 aa-status 自带色底——修复旧版 badge+bg-success 在 noBootstrap 自绘层
     无定义导致「启用」白字透明底、与背景同色不可见的问题（真实视觉事故）。 */

/* 面板根滚动（同 McpConfigPanel 的滚动权问题）：App.vue 的 `.app-content-panel > *`
   （scoped 同特异性且后注入）以 overflow:hidden 裁掉长内容 —— 必须用 0-3-0 选择器夺回滚动权 */
.api-auth-root,
.app-content-panel > .api-auth-root {
  height: 100%;
  overflow-y: auto;
  box-sizing: border-box;
  font-size: 14px;
  /* 组件级语义色（浅色默认；深色覆盖见下方） */
  --aa-ok: #16a34a;
  --aa-ok-bg: #f0fdf4;
  --aa-ok-bd: #bbf7d0;
  --aa-off: #64748b;
  --aa-off-bg: #f1f5f9;
  --aa-off-bd: #e2e8f0;
  --aa-danger: #dc2626;
  --aa-danger-bg: #fef2f2;
  --aa-warn: #b45309;
  --aa-warn-bg: #fffbeb;
  --aa-warn-bd: #fde68a;
  --aa-focus-ring: rgba(37, 99, 235, 0.16);
}
html[data-tss-base='dark'] .api-auth-root {
  --aa-ok: #4ade80;
  --aa-ok-bg: rgba(74, 222, 128, 0.12);
  --aa-ok-bd: rgba(74, 222, 128, 0.35);
  --aa-off: #94a3b8;
  --aa-off-bg: rgba(148, 163, 184, 0.12);
  --aa-off-bd: rgba(148, 163, 184, 0.3);
  --aa-danger: #f87171;
  --aa-danger-bg: rgba(248, 113, 113, 0.12);
  --aa-warn: #fbbf24;
  --aa-warn-bg: rgba(251, 191, 36, 0.1);
  --aa-warn-bd: rgba(251, 191, 36, 0.32);
  --aa-focus-ring: rgba(14, 165, 233, 0.22);
}

/* noBootstrap 护栏要求：模板用到的类必须就地有定义（ui-base.css 缺失的在此补齐） */
.mb-1 { margin-bottom: .25rem !important; }

/* ══════════ 卡片壳（服务配置 / 三张表共用）══════════ */
.aa-card {
  background: var(--tss-card);
  border: 1px solid var(--tss-border);
  border-radius: 12px;
  margin-bottom: 14px;
  overflow: hidden;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
}
.aa-card-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--tss-border);
  min-height: 52px;
}
.aa-card-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--tss-fg);
}
.aa-card-actions {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex: none;
}
.aa-card-body {
  padding: 14px 16px;
}

/* ══════════ 按钮体系 ══════════ */
.aa-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 32px;
  padding: 0 14px;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  border: 1px solid transparent;
  white-space: nowrap;
  transition: filter 0.12s, background 0.12s, border-color 0.12s;
}
.aa-btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.aa-btn-primary {
  background: var(--tss-primary);
  color: #fff;
}
.aa-btn-primary:hover:not(:disabled) {
  filter: brightness(1.1);
}
.aa-btn-ghost {
  background: transparent;
  color: var(--tss-fg);
  border-color: var(--tss-border);
}
.aa-btn-ghost:hover:not(:disabled) {
  background: var(--tss-hover);
}
.aa-btn-plus {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  margin-left: -6px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.24);
  font-size: 13px;
  line-height: 1;
}

/* ══════════ CI/CD 接入（2026-11-14：步骤指引 + 平台切换 + 示例代码块）══════════ */
.aa-cicd-desc {
  margin: 0 0 10px;
  color: var(--tss-fg);
  font-size: 13px;
  line-height: 1.6;
}
.aa-cicd-steps {
  margin: 0 0 14px;
  padding-left: 20px;
  color: var(--tss-fg);
  font-size: 13px;
  line-height: 1.7;
}
.aa-cicd-plats {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 10px;
}
.aa-cicd-plat {
  height: 30px;
  padding: 0 14px;
  border-radius: 8px;
  font-size: 13px;
  cursor: pointer;
  color: var(--tss-fg);
  background: transparent;
  border: 1px solid var(--tss-border);
  transition: background 0.12s, border-color 0.12s, color 0.12s;
}
.aa-cicd-plat:hover {
  background: var(--tss-hover);
}
.aa-cicd-plat.active {
  background: var(--tss-primary);
  border-color: var(--tss-primary);
  color: #fff;
}
.aa-cicd-code {
  border: 1px solid var(--tss-border);
  border-radius: 10px;
  overflow: hidden;
  margin-bottom: 8px;
  background: var(--tss-hover);
}
.aa-cicd-code-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  font-size: 12px;
  font-weight: 600;
  color: var(--tss-fg);
  border-bottom: 1px solid var(--tss-border);
}
.aa-cicd-pre {
  margin: 0;
  padding: 12px;
  max-height: 460px;
  overflow: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.55;
  color: var(--tss-fg);
  white-space: pre;
  tab-size: 2;
}
.aa-cicd-notes {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 12px;
  margin-top: 12px;
}
.aa-cicd-note {
  border: 1px dashed var(--tss-border);
  border-radius: 10px;
  padding: 10px 12px;
  font-size: 13px;
  color: var(--tss-fg);
}
.aa-cicd-note > b {
  display: block;
  margin-bottom: 6px;
  font-size: 13px;
}
.aa-cicd-note-list {
  margin: 0;
  padding-left: 18px;
  line-height: 1.7;
}
.aa-cicd-endpoints {
  margin: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
}
/* 行内文字按钮（表格操作列） */
.aa-link {
  border: none;
  background: none;
  padding: 3px 8px;
  border-radius: 6px;
  font-size: 13px;
  color: var(--tss-primary);
  cursor: pointer;
  white-space: nowrap;
  transition: background 0.12s;
}
.aa-link:hover {
  background: var(--tss-hover);
}
.aa-link.danger {
  color: var(--aa-danger);
}
.aa-link.danger:hover {
  background: var(--aa-danger-bg);
}
.aa-link:disabled {
  color: var(--tss-fg-dim);
  opacity: 0.6;
  cursor: not-allowed;
}
.aa-link:disabled:hover {
  background: none;
}

/* ══════════ 子导航（分段控件）══════════ */
.aa-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}
.aa-tabs {
  display: inline-flex;
  gap: 4px;
  padding: 4px;
  background: var(--tss-code-bg);
  border: 1px solid var(--tss-border);
  border-radius: 10px;
}
.aa-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: none;
  background: none;
  padding: 6px 14px;
  border-radius: 7px;
  font-size: 13px;
  font-weight: 500;
  color: var(--tss-fg-dim);
  cursor: pointer;
  transition: color 0.15s, background 0.15s, box-shadow 0.15s;
}
.aa-tab:hover {
  color: var(--tss-fg);
}
.aa-tab.active {
  background: var(--tss-card);
  color: var(--tss-primary);
  font-weight: 600;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.12);
}
.aa-tab-count {
  font-size: 11px;
  line-height: 1;
  padding: 3px 7px;
  border-radius: 999px;
  background: var(--tss-hover);
  color: var(--tss-fg-dim);
  font-weight: 600;
}
.aa-tab.active .aa-tab-count {
  background: var(--tss-primary);
  color: #fff;
}
.aa-refresh {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: 1px solid var(--tss-border);
  background: var(--tss-card);
  color: var(--tss-fg-dim);
  height: 32px;
  padding: 0 12px;
  border-radius: 8px;
  font-size: 13px;
  cursor: pointer;
  transition: color 0.15s, border-color 0.15s;
}
.aa-refresh:hover:not(:disabled) {
  color: var(--tss-primary);
  border-color: var(--tss-primary);
}
.aa-refresh:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
.aa-ico {
  flex: none;
}
.aa-spin {
  width: 13px;
  height: 13px;
  border: 2px solid currentColor;
  border-top-color: transparent;
  border-radius: 50%;
  display: inline-block;
  animation: aa-rot 0.7s linear infinite;
  flex: none;
}
.aa-spin.lg {
  width: 22px;
  height: 22px;
  border-width: 2.5px;
  color: var(--tss-primary);
}
@keyframes aa-rot {
  to { transform: rotate(360deg); }
}

/* ══════════ 输入控件 ══════════ */
.aa-label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 13px;
  font-weight: 500;
  color: var(--tss-fg);
  margin-bottom: 6px;
}
.aa-input {
  width: 100%;
  height: 34px;
  padding: 0 10px;
  font-size: 14px;
  color: var(--tss-fg);
  background: var(--tss-panel);
  border: 1px solid var(--tss-border);
  border-radius: 8px;
  box-sizing: border-box;
  transition: border-color 0.15s, box-shadow 0.15s;
}
.aa-input::placeholder {
  color: var(--tss-fg-dim);
  opacity: 0.7;
}
.aa-input:focus {
  outline: none;
  border-color: var(--tss-primary);
  box-shadow: 0 0 0 3px var(--aa-focus-ring);
}
.aa-input:disabled {
  background: var(--tss-code-bg);
  color: var(--tss-fg-dim);
  cursor: not-allowed;
}

/* ══════════ 服务配置卡片 ══════════ */
.svc-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 14px;
}
.svc-item {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}
.svc-item-head {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.svc-item-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--tss-fg);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* 自绘开关（大号）：track+thumb 结构，checked 态经 input:checked + 兄弟选择器驱动 */
.aa-switch {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  user-select: none;
  min-height: 34px;
}
.aa-switch input {
  position: absolute;
  width: 1px;
  height: 1px;
  opacity: 0;
  pointer-events: none;
}
.aa-switch-track {
  width: 40px;
  height: 22px;
  border-radius: 999px;
  background: var(--tss-border);
  position: relative;
  flex: none;
  transition: background 0.18s;
}
.aa-switch-thumb {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.3);
  transition: left 0.18s;
}
.aa-switch input:checked + .aa-switch-track {
  background: var(--tss-primary);
}
.aa-switch input:checked + .aa-switch-track .aa-switch-thumb {
  left: 20px;
}
.aa-switch input:focus-visible + .aa-switch-track {
  box-shadow: 0 0 0 3px var(--aa-focus-ring);
}
.aa-switch-state {
  font-size: 13px;
  color: var(--tss-fg-dim);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.aa-switch-state.on {
  color: var(--aa-ok);
  font-weight: 600;
}
.svc-baseinfo {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 12px;
  padding: 8px 12px;
  background: var(--tss-code-bg);
  border: 1px solid var(--tss-border);
  border-radius: 8px;
  overflow: hidden;
}
.svc-baseinfo-label {
  font-size: 12px;
  color: var(--tss-fg-dim);
  flex: none;
}
.svc-baseinfo code {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 13px;
  color: var(--tss-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 运行端口偏移提示（3.441）：偏移后的实际端口用告警色标识 */
.svc-baseinfo code.runtime-shifted {
  color: var(--tss-warning, #e6a23c);
  font-weight: 600;
}

/* ══════════ 现代表格 ══════════ */
.aa-table-wrap {
  border: 1px solid var(--tss-border);
  border-radius: 10px;
  overflow-x: auto;
}
.aa-table {
  width: 100%;
  border-collapse: collapse;
}
.aa-table th {
  text-align: left;
  font-size: 12px;
  font-weight: 600;
  color: var(--tss-fg-dim);
  letter-spacing: 0.03em;
  padding: 10px 14px;
  background: var(--tss-code-bg);
  border-bottom: 1px solid var(--tss-border);
  white-space: nowrap;
}
.aa-table td {
  padding: 12px 14px;
  font-size: 13.5px;
  color: var(--tss-fg);
  border-bottom: 1px solid var(--tss-border);
  vertical-align: middle;
}
.aa-table tbody tr:last-child td {
  border-bottom: none;
}
.aa-table tbody tr:hover td {
  background: var(--tss-hover);
}
.aa-col-actions {
  width: 1%;
}
.aa-table th.aa-col-actions,
.aa-table td.aa-col-actions {
  text-align: right;
}
.aa-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  justify-content: flex-end;
}
.aa-cell-strong {
  font-weight: 600;
  color: var(--tss-fg);
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.aa-cell-dim {
  color: var(--tss-fg-dim);
}
.aa-cell-sub {
  font-size: 12px;
  color: var(--tss-fg-dim);
  margin-top: 2px;
  max-width: 320px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.aa-cell-time {
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
/* 点状状态徽章：自带色底色字（修复旧 bg-success 缺失的不可见问题） */
.aa-status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 500;
  line-height: 1.4;
  white-space: nowrap;
}
.aa-status::before {
  content: "";
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  flex: none;
}
.aa-status.ok {
  color: var(--aa-ok);
  background: var(--aa-ok-bg);
  border: 1px solid var(--aa-ok-bd);
}
.aa-status.off {
  color: var(--aa-off);
  background: var(--aa-off-bg);
  border: 1px solid var(--aa-off-bd);
}
/* 徽章体系 */
.aa-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.aa-chips-sub {
  margin-top: 6px;
}
.aa-chip {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 11px;
  line-height: 1.2;
  padding: 3px 8px;
  border-radius: 999px;
  background: var(--tss-code-bg);
  color: var(--tss-primary);
  border: 1px solid var(--tss-border);
  white-space: nowrap;
}
.aa-chip.more {
  color: var(--tss-fg-dim);
}
.aa-tag-muted {
  display: inline-block;
  font-size: 11px;
  line-height: 1.2;
  padding: 3px 8px;
  border-radius: 999px;
  background: var(--tss-code-bg);
  color: var(--tss-fg-dim);
  border: 1px solid var(--tss-border);
  font-weight: 400;
}
.aa-count-num {
  display: inline-block;
  min-width: 30px;
  text-align: center;
  font-size: 13px;
  font-weight: 600;
  color: var(--tss-fg);
  background: var(--tss-code-bg);
  border: 1px solid var(--tss-border);
  border-radius: 8px;
  padding: 4px 8px;
  font-variant-numeric: tabular-nums;
}
.aa-codechip {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 12px;
  padding: 3px 8px;
  border-radius: 6px;
  background: var(--tss-code-bg);
  border: 1px solid var(--tss-border);
  color: var(--tss-fg-dim);
}
/* 空状态 / 加载态 */
.aa-table td.aa-empty {
  padding: 40px 14px;
  text-align: center;
  background: none;
}
.aa-empty-ico {
  display: block;
  margin: 0 auto 8px;
  color: var(--tss-fg-dim);
  opacity: 0.45;
}
.aa-empty-text {
  font-size: 13px;
  color: var(--tss-fg-dim);
}

/* ══════════ Key 明文提示条 ══════════ */
.aa-key-reveal {
  border: 1px solid var(--aa-warn-bd);
  background: var(--aa-warn-bg);
  border-radius: 10px;
  padding: 12px 14px;
  margin-bottom: 14px;
}
.aa-key-reveal-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--aa-warn);
  margin-bottom: 8px;
}
.aa-key-reveal-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.aa-key-reveal-code {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 13px;
  word-break: break-all;
  color: var(--tss-fg);
  background: var(--tss-card);
  border: 1px solid var(--tss-border);
  border-radius: 6px;
  padding: 6px 10px;
  flex: 1;
  min-width: 200px;
}
.aa-key-reveal-hint {
  font-size: 12px;
  color: var(--tss-fg-dim);
  margin-top: 8px;
}

/* 用户弹窗：密码独立一行（新建模式） */
.user-pwd-row {
  margin-top: 12px;
}

/* 重置密码弹窗：输入框 + 「生成随机密码」按钮同行（2026-10-01） */
.pwd-gen-row {
  display: flex;
  gap: 8px;
}
.pwd-gen-row .aa-input {
  flex: 1;
  min-width: 0;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
}
.pwd-gen-row .aa-btn {
  flex: none;
}
.pwd-gen-hint {
  font-size: 12px;
  color: var(--tss-fg-dim);
  margin-top: 8px;
  line-height: 1.5;
}

/* ══════════ 弹窗壳（权限组 / API Key / 用户共用；--tss-* 深浅色自适应）══════════ */
.api-auth-modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(15, 23, 42, 0.5);
  backdrop-filter: blur(2px);
  z-index: 100000;
  display: flex;
  align-items: center;
  justify-content: center;
}
.api-auth-modal {
  background: var(--tss-panel);
  color: var(--tss-fg);
  border: 1px solid var(--tss-border);
  border-radius: 14px;
  width: 640px;
  max-width: 94vw;
  max-height: 88vh;
  display: flex;
  flex-direction: column;
  box-shadow: 0 24px 64px rgba(15, 23, 42, 0.28), 0 4px 12px rgba(15, 23, 42, 0.12);
  overflow: hidden;
}
.api-auth-modal-wide { width: 940px; }
.api-auth-modal-md { width: 640px; }
.api-auth-modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  border-bottom: 1px solid var(--tss-border);
  flex: none;
}
.api-auth-modal-title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  font-size: 15px;
}
.api-auth-builtin-badge {
  font-weight: 400;
  font-size: 11px;
}
.api-auth-modal-close {
  border: none;
  background: none;
  font-size: 20px;
  line-height: 1;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  color: var(--tss-fg-dim);
  cursor: pointer;
  transition: background 0.15s, color 0.15s;
}
.api-auth-modal-close:hover {
  background: var(--tss-hover);
  color: var(--tss-fg);
}
.api-auth-modal-body {
  padding: 16px 18px;
  overflow: auto;
}
.api-auth-modal-footer {
  padding: 12px 18px;
  border-top: 1px solid var(--tss-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex: none;
}
.api-auth-modal-footinfo {
  font-size: 12px;
  color: var(--tss-fg-dim);
}
.api-auth-modal-footbtns {
  display: flex;
  gap: 8px;
}
/* 名称/描述两栏 */
.role-form-grid {
  display: grid;
  grid-template-columns: 260px 1fr;
  gap: 12px;
}
.key-form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

/* ══════════ 权限编辑器：左树 + 右已选面板 ══════════ */
.perm-editor {
  display: flex;
  gap: 12px;
  margin-top: 14px;
  align-items: stretch;
  min-height: 0;
}
.perm-editor-tree {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--tss-border);
  border-radius: 10px;
  background: var(--tss-card);
  overflow: hidden;
}
.perm-editor-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 9px 12px;
  border-bottom: 1px solid var(--tss-border);
  flex-wrap: wrap;
}
.perm-editor-head-title {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 13px;
  font-weight: 600;
}
.perm-editor-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}
.perm-editor-link {
  border: none;
  background: none;
  padding: 0;
  font-size: 12px;
  color: var(--tss-primary);
  cursor: pointer;
}
.perm-editor-link:hover { text-decoration: underline; }
.perm-editor-link:disabled { color: var(--tss-fg-dim); cursor: not-allowed; text-decoration: none; }
.perm-editor-dot { color: var(--tss-fg-dim); }
.perm-editor-search {
  padding: 8px 12px;
  border-bottom: 1px solid var(--tss-border);
}
.perm-editor-empty {
  padding: 20px 12px;
  text-align: center;
}
.perm-editor-nomatch {
  padding: 14px 12px;
  text-align: center;
  font-size: 12px;
  color: var(--tss-fg-dim);
}
.perm-tree-wrap {
  flex: 1;
  min-height: 0;
  max-height: 46vh;
  overflow: auto;
  padding: 8px 10px;
  background: var(--tss-card);
  position: relative;
}

/* ── el-tree 主题适配：--el-* → --tss-*（深浅色自动跟随）──
   注意：el-tree 内部元素不带本组件的 scoped data-v 属性，凡命中 el-tree 内部的
   选择器必须用 :deep()，否则规则整体被 scoped 编译架空（首版连接线/缩进全部失效的根因） */
.perm-tree-wrap {
  --el-tree-node-content-height: 32px;
  --el-tree-node-hover-bg-color: var(--tss-hover);
  --el-tree-text-color: var(--tss-fg);
  --el-tree-expand-icon-color: var(--tss-fg-dim);
  --el-font-size-base: 13px;
  --el-text-color-regular: var(--tss-fg);
  --el-text-color-secondary: var(--tss-fg-dim);
  --el-border-color: var(--tss-border);
  --el-border-color-light: var(--tss-border);
  --el-fill-color-blank: transparent;
}
.perm-tree-wrap :deep(.el-tree) {
  background: transparent;
  font-size: 13px;
}
.perm-tree-wrap :deep(.el-tree-node__expand-icon) {
  color: var(--tss-fg-dim);
  font-size: 14px;
}
/* 勾选框配色跟随主题 */
.perm-tree-wrap :deep(.el-checkbox__inner) {
  background-color: var(--tss-card);
  border-color: var(--tss-border);
  transition: border-color 0.15s, background-color 0.15s;
}
.perm-tree-wrap :deep(.el-checkbox__inner:hover) {
  border-color: var(--tss-primary);
}
.perm-tree-wrap :deep(.el-checkbox__input.is-checked .el-checkbox__inner),
.perm-tree-wrap :deep(.el-checkbox__input.is-indeterminate .el-checkbox__inner) {
  background-color: var(--tss-primary);
  border-color: var(--tss-primary);
}
.perm-tree-wrap :deep(.el-checkbox__input.is-disabled .el-checkbox__inner) {
  background-color: var(--tss-hover);
  border-color: var(--tss-border);
  cursor: not-allowed;
}

/* ── 树形连接线（主题化）：子级容器竖线 + 每行 L 形横线 + 末行遮罩 ──
   indent=0 时 el-tree 不输出内联缩进，缩进完全由 .el-tree-node__children 的
   padding-left 提供，连接线因此在每一层都对齐同一 x 坐标 */
.perm-tree-wrap :deep(.el-tree-node__children) {
  position: relative;
  padding-left: 22px;
}
.perm-tree-wrap :deep(.el-tree-node__children)::before {
  content: "";
  position: absolute;
  left: 10px;
  top: 0;
  bottom: 0;
  border-left: 1px solid var(--tss-border);
}
.perm-tree-wrap :deep(.el-tree-node__children > .el-tree-node) {
  position: relative;
}
.perm-tree-wrap :deep(.el-tree-node__children > .el-tree-node)::before {
  content: "";
  position: absolute;
  left: -12px;
  top: 15px; /* 行高 32px 的竖直中心 */
  width: 12px;
  height: 0;
  border-top: 1px solid var(--tss-border);
}
/* 末个子节点：把竖线截止到本行中心，形成经典树形收尾 */
.perm-tree-wrap :deep(.el-tree-node__children > .el-tree-node:last-child)::after {
  content: "";
  position: absolute;
  left: -13px;
  top: 16px;
  bottom: 0;
  width: 3px;
  background: var(--tss-card);
}

/* ── 节点内容（自定义插槽）── */
.pnode {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  height: 100%;
  padding-right: 8px;
}
.pnode-title {
  font-size: 13px;
  color: var(--tss-fg);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.pnode-group .pnode-title {
  font-weight: 600;
  font-size: 13px;
}
.pnode-menu .pnode-title {
  font-weight: 500;
}
.pnode-code {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 11px;
  line-height: 16px;
  padding: 0 6px;
  border-radius: 6px;
  color: var(--tss-fg-dim);
  background: var(--tss-code-bg);
  border: 1px solid var(--tss-border);
  white-space: nowrap;
}
.pnode-button .pnode-code {
  color: var(--tss-primary);
}
.pnode-badge {
  font-size: 11px;
  line-height: 16px;
  padding: 0 8px;
  border-radius: 999px;
  color: var(--tss-fg-dim);
  background: var(--tss-code-bg);
  border: 1px solid var(--tss-border);
  white-space: nowrap;
}

/* ── 右侧：已选权限面板 ── */
.perm-editor-side {
  width: 250px;
  flex: none;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--tss-border);
  border-radius: 10px;
  background: var(--tss-card);
  overflow: hidden;
}
.perm-editor-side-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 12px;
  border-bottom: 1px solid var(--tss-border);
  font-size: 13px;
  font-weight: 600;
}
.perm-editor-side-count {
  font-size: 16px;
  font-weight: 700;
  color: var(--tss-primary);
}
.perm-editor-chips {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px 12px;
  display: flex;
  flex-wrap: wrap;
  align-content: flex-start;
  gap: 6px;
}
.perm-chip {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: 100%;
  padding: 2px 4px 2px 8px;
  border-radius: 999px;
  background: var(--tss-code-bg);
  border: 1px solid var(--tss-border);
}
.perm-chip code {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 11px;
  color: var(--tss-fg);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.perm-chip-stale {
  border-style: dashed;
  opacity: 0.75;
}
.perm-chip-x {
  border: none;
  background: none;
  width: 16px;
  height: 16px;
  line-height: 14px;
  padding: 0;
  border-radius: 50%;
  font-size: 13px;
  color: var(--tss-fg-dim);
  cursor: pointer;
  flex: none;
}
.perm-chip-x:hover {
  background: var(--tss-hover);
  color: var(--tss-fg);
}
.perm-chip-x:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}
.perm-editor-side-empty {
  font-size: 12px;
  color: var(--tss-fg-dim);
  padding: 8px 0;
}

/* ══════════ API Key / 用户弹窗：权限组卡片选择 ══════════ */
.key-roles-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 16px;
  margin-bottom: 8px;
}
.key-roles-union {
  font-size: 12px;
  color: var(--tss-fg-dim);
  background: var(--tss-code-bg);
  border: 1px solid var(--tss-border);
  border-radius: 999px;
  padding: 2px 10px;
}
.key-role-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 10px;
}
.key-role-card {
  text-align: left;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border: 1px solid var(--tss-border);
  border-radius: 10px;
  background: var(--tss-card);
  cursor: pointer;
  transition: border-color 0.15s, box-shadow 0.15s, background 0.15s;
}
.key-role-card:hover {
  border-color: var(--tss-primary);
  box-shadow: 0 2px 10px var(--aa-focus-ring);
}
.key-role-card.active {
  border-color: var(--tss-primary);
  box-shadow: inset 0 0 0 1px var(--tss-primary), 0 2px 10px var(--aa-focus-ring);
  background: var(--tss-hover);
}
.key-role-top {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}
.key-role-check {
  flex: none;
  width: 16px;
  height: 16px;
  border-radius: 5px;
  border: 1px solid var(--tss-border);
  background: var(--tss-card);
  position: relative;
  transition: background 0.15s, border-color 0.15s;
}
.key-role-card:hover .key-role-check {
  border-color: var(--tss-primary);
}
.key-role-card.active .key-role-check {
  background: var(--tss-primary);
  border-color: var(--tss-primary);
}
.key-role-card.active .key-role-check::after {
  content: "";
  position: absolute;
  left: 5px;
  top: 2px;
  width: 4px;
  height: 8px;
  border-right: 2px solid #fff;
  border-bottom: 2px solid #fff;
  transform: rotate(45deg);
}
.key-role-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--tss-fg);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.key-role-top .api-auth-builtin-badge {
  flex: none;
}
.key-role-desc {
  font-size: 12px;
  color: var(--tss-fg-dim);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.key-role-meta {
  font-size: 11px;
  color: var(--tss-fg-dim);
}
</style>
