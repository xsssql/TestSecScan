<script setup>
// MCP 服务设置：总开关 / 端口 / API Key / 用法。数据是 store.settings 的编辑副本，
// 改动不会立即生效，点「保存设置」才落盘（端口需重启启动器才生效，开关与 Key 即时生效）。
import { computed, ref } from 'vue'
import { store } from '../../store'
import Icon from '../../components/Icon.vue'

const t = store.t
const s = store.settings

const showKey = ref(false)
const portErr = computed(() => {
  const n = parseInt(s.value && s.value.port, 10)
  return !(n >= 1 && n <= 65535) ? t('port_invalid') : ''
})

// 状态徽标：已启用 / 已禁用；已启用但没设 Key 时附带提示
const badge = computed(() => {
  if (!s.value || !s.value.mcp.enabled) return { cls: 'off', text: t('mcp_status_off') }
  return { cls: 'on', text: t('mcp_status_on') }
})
const noKey = computed(() => !!(s.value && s.value.mcp.enabled && !s.value.mcp.apiKey))

// 用法里的客户端配置：command 取启动器 exe 同目录下的 TssLauncherConsole.exe
// （配置文件 launcher.json 跟 exe 走，所以由它的路径推出 exe 目录）。Key 用环境变量传。
const consoleExe = computed(() => {
  const p = store.cfgPath.value.replace(/[\\/][^\\/]*$/, '')
  return p ? p + '\\TssLauncherConsole.exe' : 'TssLauncherConsole.exe'
})
const clientConfig = computed(() => {
  const port = parseInt(s.value.port, 10)
  const entry = { command: consoleExe.value, args: ['mcp'] }
  if (port !== 18799) entry.args.push('--port', String(port))
  if (s.value.mcp.apiKey) entry.env = { TSSLAUNCHER_API_KEY: s.value.mcp.apiKey }
  return { mcpServers: { 'tss-launcher': entry } }
})
const clientConfigText = computed(() => JSON.stringify(clientConfig.value, null, 2))
const cmdLine = computed(() => {
  const port = parseInt(s.value.port, 10)
  let cmd = 'TssLauncherConsole.exe mcp'
  if (port !== 18799) cmd += ' --port ' + port
  return s.value.mcp.apiKey ? cmd + '   （Key 走环境变量 TSSLAUNCHER_API_KEY，或加 --key <KEY>）'
                            : cmd
})

// 用法分两种接入方式，按客户端的「传输类型」二选一。HTTP 直连由启动器自己提供端点（mcphttp.go），
// Key 走标准的 Authorization: Bearer；stdio 由客户端拉起桥，Key 走环境变量。两者的配置结构不同，不能混用。
const way = ref('http')
const httpUrl = computed(() => 'http://127.0.0.1:' + (parseInt(s.value.port, 10) || 18799) + '/mcp')
const httpHeader = computed(() => s.value.mcp.apiKey ? 'Authorization: Bearer ' + s.value.mcp.apiKey : '')
const httpConfig = computed(() => {
  const entry = { type: 'http', url: httpUrl.value }
  if (s.value.mcp.apiKey) entry.headers = { Authorization: 'Bearer ' + s.value.mcp.apiKey }
  return { mcpServers: { 'tss-launcher': entry } }
})
const httpConfigText = computed(() => JSON.stringify(httpConfig.value, null, 2))
const httpTest = computed(() => {
  let cmd = 'curl -X POST ' + httpUrl.value + ' -H "Content-Type: application/json" -d "{\\"jsonrpc\\":\\"2.0\\",\\"id\\":1,\\"method\\":\\"tools/list\\"}"'
  return httpHeader.value ? cmd + ' -H "' + httpHeader.value + '"' : cmd
})

const TOOLS = ['launcher_info', 'status', 'start', 'stop', 'restart', 'start_all', 'stop_all', 'log_tail',
  'terminal_run', 'terminal_read', 'terminal_write', 'terminal_stop', 'terminal_open',
  'config_get', 'config_upsert', 'config_remove', 'config_save', 'fs_list_dirs', 'fs_list_entries']
</script>

<template>
  <section v-if="s" class="pane">
    <div class="panehead">
      <div class="panetitle">
        <Icon name="plug" :size="18" />
        <b>{{ t('settings_mcp') }}</b>
        <span class="badge" :class="badge.cls">{{ badge.text }}</span>
        <span class="badge warn" v-if="noKey">{{ t('mcp_nokey') }}</span>
      </div>
      <p class="panedesc">{{ t('mcp_desc') }}</p>
    </div>

    <!-- 总开关 -->
    <div class="row">
      <div class="rowmain">
        <b>{{ t('mcp_enable') }}</b>
        <span>{{ t('mcp_enable_hint') }}</span>
      </div>
      <button class="switch" role="switch" :class="{ on: s.mcp.enabled }"
              :aria-checked="s.mcp.enabled" @click="s.mcp.enabled = !s.mcp.enabled">
        <span class="knob"></span>
      </button>
    </div>

    <!-- 端口 -->
    <div class="row">
      <label class="rowmain" for="mcp-port">
        <b>{{ t('settings_port') }}</b>
        <span>{{ t('settings_port_hint') }}</span>
        <span class="inline">
          <code>{{ t('mcp_port_current') }}{{ store.currentPort.value }}</code>
          <em v-if="parseInt(s.port, 10) !== store.currentPort.value" class="warn">{{ t('mcp_restart_need') }}</em>
        </span>
      </label>
      <input id="mcp-port" class="mono narrow" type="text" inputmode="numeric" v-model="s.port"
             :class="{ bad: portErr }" :title="portErr">
    </div>

    <!-- API Key -->
    <div class="row col">
      <div class="rowmain">
        <b>{{ t('mcp_key') }}</b>
        <span>{{ t('mcp_key_hint') }}</span>
      </div>
      <div class="inrow">
        <input class="mono" :type="showKey ? 'text' : 'password'" v-model="s.mcp.apiKey"
               spellcheck="false" autocomplete="off" placeholder="(empty = no key)">
        <button class="mini" :title="showKey ? t('mcp_hide') : t('mcp_show')" @click="showKey = !showKey">
          <Icon name="eye" :size="14" />
        </button>
        <button class="mini" @click="s.mcp.apiKey = store.genKey()"><Icon name="key" :size="14" /> {{ t('mcp_key_gen') }}</button>
        <button class="mini" :disabled="!s.mcp.apiKey" @click="s.mcp.apiKey = ''">{{ t('mcp_key_clear') }}</button>
        <button class="mini" :disabled="!s.mcp.apiKey" @click="store.copyText(s.mcp.apiKey)">
          <Icon name="copy" :size="14" /> {{ t('mcp_copy') }}
        </button>
      </div>
    </div>

    <!-- 用法 -->
    <h3>{{ t('mcp_usage') }}</h3>
    <ol class="steps">
      <li>{{ t('mcp_usage_1') }}</li>
      <li>{{ t('mcp_usage_2') }}</li>
    </ol>
    <div class="ways" role="tablist">
      <button class="way" role="tab" :class="{ on: way === 'http' }" :aria-selected="way === 'http'" @click="way = 'http'">
        <Icon name="link" :size="15" /> {{ t('mcp_way_http') }}<span class="rec">{{ t('mcp_way_http_rec') }}</span>
      </button>
      <button class="way" role="tab" :class="{ on: way === 'stdio' }" :aria-selected="way === 'stdio'" @click="way = 'stdio'">
        <Icon name="terminal" :size="15" /> {{ t('mcp_way_stdio') }}
      </button>
    </div>

    <!-- HTTP 接入 -->
    <div v-if="way === 'http'" class="waybody">
      <p class="para">{{ t('mcp_way_http_desc') }}</p>
      <div class="field"><span>{{ t('mcp_http_url') }}</span><code>{{ httpUrl }}</code></div>
      <div class="field">
        <span>{{ t('mcp_http_header') }}</span>
        <code v-if="httpHeader">{{ httpHeader }}</code>
        <em v-else>{{ t('mcp_http_nokey') }}</em>
      </div>
      <div class="codeblock">
        <button class="mini copybtn" @click="store.copyText(httpConfigText)"><Icon name="copy" :size="14" /> {{ t('mcp_copy') }}</button>
        <pre>{{ httpConfigText }}</pre>
      </div>
      <p class="para">{{ t('mcp_http_tip') }}</p>
      <div class="cmdline"><span>{{ t('mcp_http_test') }}</span><code>{{ httpTest }}</code></div>
    </div>

    <!-- 本地命令（stdio）接入 -->
    <div v-else class="waybody">
      <p class="para">{{ t('mcp_way_stdio_desc') }}</p>
      <div class="codeblock">
        <button class="mini copybtn" @click="store.copyText(clientConfigText)"><Icon name="copy" :size="14" /> {{ t('mcp_copy') }}</button>
        <pre>{{ clientConfigText }}</pre>
      </div>
      <p class="para">{{ t('mcp_stdio_tip') }}</p>
      <div class="cmdline"><span>{{ t('mcp_usage_cmd') }}</span><code>{{ cmdLine }}</code></div>
    </div>
    <p class="para">{{ t('mcp_usage_3') }}</p>

    <h3>{{ t('mcp_tools') }} <span class="count">{{ TOOLS.length }}</span></h3>
    <p class="para">{{ t('mcp_tools_hint') }}</p>
    <div class="tools">
      <code v-for="name in TOOLS" :key="name">{{ name }}</code>
    </div>

    <div class="savebar">
      <span class="dirty" v-if="store.settingsDirty.value">{{ t('settings_dirty') }}</span>
      <button v-if="store.settingsDirty.value" class="mini" @click="store.revertSettings()">{{ t('cancel') }}</button>
      <button class="primary" :disabled="!store.settingsDirty.value || !!portErr" @click="store.saveSettings()">
        <Icon name="check" :size="14" /> {{ t('settings_save') }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.pane { display: flex; flex-direction: column; gap: 14px; }
.panehead { display: flex; flex-direction: column; gap: 6px; }
.panetitle { display: flex; align-items: center; gap: 10px; font-size: var(--fs-lg); color: var(--tss-fg); }
.panedesc { margin: 0; color: var(--tss-fg-dim); font-size: var(--fs-md); max-width: 760px; }

.badge { font-size: var(--fs-sm); font-weight: 600; padding: 1px 10px; border-radius: 999px;
        background: var(--tss-hover); color: var(--tss-fg-dim); }
.badge.on { background: rgba(var(--tss-success-rgb), .14); color: var(--tss-success); }
.badge.warn { background: rgba(var(--tss-warning-rgb), .14); color: var(--tss-warning); }

.row { display: flex; align-items: center; gap: 16px; padding: 14px 16px;
      background: var(--tss-card); border: 1px solid var(--tss-border); border-radius: var(--radius-md); }
.row.col { flex-direction: column; align-items: stretch; gap: 10px; }
.rowmain { flex: 1 1 auto; display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.rowmain b { font-weight: 600; }
.rowmain span { color: var(--tss-fg-dim); font-size: var(--fs-sm); }
.inline { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; }
.rowmain code { font-family: var(--font-mono); color: var(--tss-fg); font-size: var(--fs-sm); }
em.warn { font-style: normal; color: var(--tss-warning); font-weight: 600; }

input.mono { font-family: var(--font-mono); font-size: var(--fs-md); color: var(--tss-fg);
             background: var(--tss-panel); border: 1px solid var(--tss-border); border-radius: var(--radius-sm);
             padding: 8px 10px; transition: border-color .12s, box-shadow .12s; }
input.mono:focus { outline: none; border-color: var(--tss-primary); box-shadow: var(--focus-ring); }
input.narrow { width: 120px; text-align: center; flex: 0 0 auto; }
input.bad { border-color: var(--tss-danger); }
.inrow { display: flex; gap: 6px; align-items: center; }
.inrow input { flex: 1 1 auto; min-width: 0; }

/* 开关 */
.switch { flex: 0 0 auto; width: 42px; height: 24px; padding: 0; border-radius: 999px;
          background: var(--tss-neutral); border-color: transparent; position: relative;
          transition: background .15s; box-shadow: none; }
.switch:hover:not(:disabled) { background: var(--tss-neutral); box-shadow: none; }
.switch.on { background: var(--tss-success); }
.switch.on:hover:not(:disabled) { background: var(--tss-success); }
.switch .knob { position: absolute; top: 3px; left: 3px; width: 18px; height: 18px; border-radius: 50%;
                background: #fff; transition: transform .15s; }
.switch.on .knob { transform: translateX(18px); }

h3 { margin: 6px 0 0; font-size: var(--fs-md); font-weight: 700; display: flex; align-items: center; gap: 8px; }
h3 .count { font-weight: 400; color: var(--tss-fg-dim); background: var(--tss-hover); border-radius: 999px; padding: 0 8px; }
.steps { margin: 0; padding-left: 20px; color: var(--tss-fg); font-size: var(--fs-md); display: flex; flex-direction: column; gap: 6px; }
.para { margin: 0; color: var(--tss-fg-dim); font-size: var(--fs-sm); }
.codeblock { position: relative; background: var(--tss-code-bg); border: 1px solid var(--tss-border);
             border-radius: var(--radius-md); }
.codeblock pre { margin: 0; padding: 12px 14px; overflow-x: auto; font: 12px/1.5 var(--font-mono); color: var(--tss-fg); }
.copybtn { position: absolute; top: 8px; right: 8px; background: var(--tss-panel); }
/* 接入方式切换 */
.ways { display: flex; gap: 6px; }
.way { display: inline-flex; align-items: center; gap: 6px; padding: 6px 14px; border-radius: var(--radius-sm);
       background: var(--tss-card); font-size: var(--fs-md); }
.way.on { background: var(--tss-primary); border-color: var(--tss-primary); color: #fff; }
.way .rec { font-size: var(--fs-sm); opacity: .8; border: 1px solid currentColor; border-radius: 999px; padding: 0 7px; margin-left: 2px; }
.waybody { display: flex; flex-direction: column; gap: 10px; padding: 14px 16px;
           background: var(--tss-card); border: 1px solid var(--tss-border); border-radius: var(--radius-md); }
.field { display: flex; gap: 10px; align-items: baseline; flex-wrap: wrap; color: var(--tss-fg-dim); font-size: var(--fs-sm); }
.field code { font-family: var(--font-mono); color: var(--tss-fg); word-break: break-all;
              background: var(--tss-code-bg); border: 1px solid var(--tss-border); border-radius: 6px; padding: 1px 8px; }
.field em { font-style: normal; }
.cmdline { display: flex; gap: 8px; flex-wrap: wrap; align-items: baseline; color: var(--tss-fg-dim); font-size: var(--fs-sm); }
.cmdline code { font-family: var(--font-mono); color: var(--tss-fg); word-break: break-all; }
.tools { display: flex; flex-wrap: wrap; gap: 6px; }
.tools code { font-family: var(--font-mono); font-size: var(--fs-sm); padding: 2px 8px; border-radius: 6px;
              background: var(--tss-code-bg); border: 1px solid var(--tss-border); color: var(--tss-fg); }

.savebar { position: sticky; bottom: 0; display: flex; justify-content: flex-end; align-items: center; gap: 10px;
           padding: 10px 0 4px; background: var(--tss-bg); }
.dirty { color: var(--tss-warning); font-size: var(--fs-sm); }
</style>
