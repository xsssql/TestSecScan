<script setup>
// 编辑/新增运行配置（GoLand 式）：选「运行方式」+ 项目目录 + 运行目标，命令由程序拼好。
// 点弹窗以外的区域不会关闭弹窗（曾因 @click.self 关闭 ⇒ 填到一半的内容全丢）。
import { computed, ref } from 'vue'
import { store } from '../store'
import { t } from '../i18n'
import Icon from './Icon.vue'
import DirPicker from './DirPicker.vue'

const groupNames = computed(() => store.groupNames.value)
const e = computed(() => store.editing.value)
// picking：目录浏览器面板开在哪个字段上（null=关闭；'dir'=项目目录/工作目录；'file'=运行文件）
const picking = ref(null)

const KINDS = ['go', 'node', 'python', 'custom']
const RUN_KINDS = ['dir', 'file', 'pkg']

// 实际会执行的命令预览（与保存时的拼装规则一致，由 store.buildCommand 统一给出）
const preview = computed(() => (e.value ? store.buildCommand(e.value) : { exe: '', args: '', dir: '' }))

// 从文件浏览器选中的是绝对路径；运行目标要写成相对项目目录的形式（./cmd/main.go）
function pickFile(abs) {
  const dir = (e.value.workDir || '').trim().replace(/[\\/]+$/, '')
  let rel = abs
  if (dir && abs.toLowerCase().startsWith(dir.toLowerCase())) {
    rel = './' + abs.slice(dir.length).replace(/^[\\/]+/, '').replace(/\\/g, '/')
  }
  e.value.target = rel
  picking.value = null
}

// 切换运行种类时把不匹配的旧目标清掉（例如从"目录 ./cmd"切到"文件"）
function setRunKind(k) {
  if (store.goRunKind(e.value.target) !== k) e.value.target = ''
  e.value.runKind = k
}
</script>

<template>
  <div class="modal" :class="{ show: e !== null }">
    <div class="box wide" @click.stop>
      <h2><Icon name="edit" :size="17" /> {{ store.t('editTitle') }}</h2>
      <template v-if="e">
        <div class="two">
          <div class="field">
            <label>{{ store.t('fName') }}</label>
            <input type="text" v-model="e.name" @keyup.enter="store.saveEdit()">
          </div>
          <div class="field">
            <label>{{ store.t('fGroup') }}</label>
            <input type="text" v-model="e.group" @keyup.enter="store.saveEdit()">
            <div class="chips">
              <span v-for="g in groupNames" :key="g" class="chip" @click="e.group = g">{{ g }}</span>
            </div>
          </div>
        </div>

        <!-- 运行方式：下拉框 -->
        <div class="field">
          <label>{{ store.t('kindLabel') }}</label>
          <select v-model="e.kind">
            <option v-for="k in KINDS" :key="k" :value="k">{{ store.t('kind_' + k) }}</option>
          </select>
          <div class="hint">{{ t('kindHint_' + e.kind) }}</div>
        </div>

        <!-- Go：运行种类（目录 / 文件 / 软件包）+ 项目目录 + 运行目标 + 附加参数 -->
        <template v-if="e.kind === 'go'">
          <div class="field">
            <label>{{ store.t('runKind') }}</label>
            <select :value="e.runKind || 'dir'" @change="setRunKind($event.target.value)">
              <option v-for="k in RUN_KINDS" :key="k" :value="k">{{ store.t('rk_' + k) }}</option>
            </select>
            <div class="hint">{{ t('rkHint_' + (e.runKind || 'dir')) }}</div>
          </div>
          <div class="field haspicker">
            <label>{{ store.t('fDir') }}</label>
            <div class="inrow">
              <input type="text" v-model="e.workDir" spellcheck="false" :placeholder="t('fDirPh')">
              <button type="button" class="iconbtn" :title="t('browseTip')" @click="picking = picking === 'dir' ? null : 'dir'">
                <Icon name="folder-open" :size="15" />
              </button>
            </div>
            <div class="hint">{{ t('fDirHint') }}</div>
            <DirPicker v-if="picking === 'dir'" :path="e.workDir" @pick="e.workDir = $event; picking = null" @close="picking = null" />
          </div>
          <div v-if="(e.runKind || 'dir') === 'dir'" class="field">
            <label>{{ store.t('fTargetDir') }}</label>
            <input type="text" v-model="e.target" spellcheck="false" placeholder="./cmd/app">
            <div class="hint">{{ store.t('fTargetHint') }}</div>
          </div>
          <div v-else-if="e.runKind === 'file'" class="field haspicker">
            <label>{{ store.t('fTargetFile') }}</label>
            <div class="inrow">
              <input type="text" v-model="e.target" spellcheck="false" placeholder="./main.go">
              <button type="button" class="pbarbtn" @click="picking = picking === 'file' ? null : 'file'">
                <Icon name="file" :size="14" /> {{ t('fPickFile') }}
              </button>
            </div>
            <DirPicker v-if="picking === 'file'" mode="file" ext=".go" :path="e.workDir" @pick="pickFile" @close="picking = null" />
          </div>
          <div v-else class="field">
            <label>{{ store.t('fTargetPkg') }}</label>
            <input type="text" v-model="e.target" spellcheck="false" placeholder="github.com/you/app/cmd/app">
            <div class="hint">{{ t('fTargetPkgHint') }}</div>
          </div>
          <div class="field">
            <label>{{ store.t('fExtraArgs') }}</label>
            <input type="text" v-model="e.extraArgs" spellcheck="false">
          </div>
        </template>

        <!-- Node.js：项目目录 + 命令（pnpm / npm / node …） -->
        <template v-else-if="e.kind === 'node'">
          <div class="field haspicker">
            <label>{{ store.t('fDir') }}</label>
            <div class="inrow">
              <input type="text" v-model="e.workDir" spellcheck="false" :placeholder="t('fDirPh')">
              <button type="button" class="iconbtn" :title="t('browseTip')" @click="picking = picking === 'dir' ? null : 'dir'">
                <Icon name="folder-open" :size="15" />
              </button>
            </div>
            <div class="hint">{{ t('fDirHint') }}</div>
            <DirPicker v-if="picking === 'dir'" :path="e.workDir" @pick="e.workDir = $event; picking = null" @close="picking = null" />
          </div>
          <div class="field">
            <label>{{ store.t('fScript') }}</label>
            <input type="text" v-model="e.script" spellcheck="false" placeholder="pnpm run dev">
            <div class="hint">{{ t('fScriptHint') }}</div>
          </div>
        </template>

        <!-- Python：项目目录 + 运行文件 + 参数 -->
        <template v-else-if="e.kind === 'python'">
          <div class="field haspicker">
            <label>{{ store.t('fDir') }}</label>
            <div class="inrow">
              <input type="text" v-model="e.workDir" spellcheck="false" :placeholder="t('fDirPh')">
              <button type="button" class="iconbtn" :title="t('browseTip')" @click="picking = picking === 'dir' ? null : 'dir'">
                <Icon name="folder-open" :size="15" />
              </button>
            </div>
            <div class="hint">{{ t('fDirHint') }}</div>
            <DirPicker v-if="picking === 'dir'" :path="e.workDir" @pick="e.workDir = $event; picking = null" @close="picking = null" />
          </div>
          <div class="field haspicker">
            <label>{{ store.t('fFile') }}</label>
            <div class="inrow">
              <input type="text" v-model="e.target" spellcheck="false" placeholder="main.py">
              <button type="button" class="pbarbtn" @click="picking = picking === 'file' ? null : 'file'">
                <Icon name="file" :size="14" /> {{ t('fPickFile') }}
              </button>
            </div>
            <DirPicker v-if="picking === 'file'" mode="file" ext=".py" :path="e.workDir" @pick="pickFile" @close="picking = null" />
          </div>
          <div class="field">
            <label>{{ store.t('fExtraArgs') }}</label>
            <input type="text" v-model="e.extraArgs" spellcheck="false">
          </div>
        </template>

        <!-- 自定义命令：程序 + 参数 + 工作目录 -->
        <template v-else>
          <div class="field">
            <label>{{ store.t('fExe') }}</label>
            <input type="text" v-model="e.exe" spellcheck="false">
            <div class="hint">{{ store.t('fExeHint') }}</div>
          </div>
          <div class="field">
            <label>{{ store.t('fArgs') }}</label>
            <input type="text" v-model="e.args" spellcheck="false">
          </div>
          <div class="field haspicker">
            <label>{{ store.t('fWorkdir') }}</label>
            <div class="inrow">
              <input type="text" v-model="e.workDir" spellcheck="false">
              <button type="button" class="iconbtn" :title="t('browseTip')" @click="picking = picking === 'dir' ? null : 'dir'">
                <Icon name="folder-open" :size="15" />
              </button>
            </div>
            <div class="hint">{{ t('fDirHint') }}</div>
            <DirPicker v-if="picking === 'dir'" :path="e.workDir" @pick="e.workDir = $event; picking = null" @close="picking = null" />
          </div>
        </template>

        <div class="cmdpreview">
          <Icon name="terminal" :size="13" />
          <span class="pl">{{ store.t('runPreview') }}:</span>
          <code>{{ preview.exe }} {{ preview.args }}</code>
          <span class="pd" v-if="preview.dir">（{{ preview.dir }}）</span>
        </div>

        <div class="field">
          <label>{{ store.t('fShell') }}</label>
          <select v-model="e.shell">
            <option value="cmd">cmd</option>
            <option value="powershell">PowerShell</option>
            <option value="pwsh">pwsh (PowerShell 7)</option>
          </select>
        </div>
        <div class="field">
          <label>{{ store.t('fEnv') }}</label>
          <textarea v-model="e.envText"></textarea>
        </div>
        <div class="field row">
          <label class="chk big">
            <input type="checkbox" v-model="e.enabled"> {{ store.t('fEnabled') }}
          </label>
          <label class="chk big">
            <input type="checkbox" v-model="e.autoRestart"> {{ store.t('fAuto') }}
          </label>
        </div>
        <div class="foot">
          <button class="danger left" @click="store.delCfg(e)">
            <Icon name="trash" :size="14" /> {{ store.t(store.isNewDraft.value ? 'delDraftTip' : 'delBtn') }}
          </button>
          <button @click="store.cancelEdit()">{{ store.t('cancel') }}</button>
          <button class="primary" @click="store.saveEdit()"><Icon name="check" :size="14" /> {{ store.t('save') }}</button>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.box.wide { width: 640px; }
h2 { display: flex; align-items: center; gap: 8px; }
.two { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.chips { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 6px; }
.chip { border: 1px solid var(--border); border-radius: 999px; padding: 2px 12px;
        font-size: 12px; color: var(--tss-fg-dim); cursor: pointer; background: var(--tss-hover); }
.chip:hover { border-color: var(--blue); color: var(--blue); }
.field select { width: 100%; border: 1px solid var(--border); border-radius: 8px;
                padding: 8px 10px; font-size: 13px; background: var(--tss-panel); color: var(--tss-fg); }
.field input, .field textarea { font-family: Consolas, "Cascadia Mono", monospace; }
.row { display: flex; gap: 24px; }
.chk.big { font-size: 13px; color: var(--text); }
.haspicker { position: relative; }
.inrow { display: flex; gap: 6px; }
.inrow input { flex: 1; min-width: 0; }
button.iconbtn { padding: 6px 9px; }
.cmdpreview { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin: -2px 0 12px;
              padding: 7px 10px; border-radius: 8px; background: var(--tss-code-bg); color: var(--tss-fg-dim);
              font-size: 12px; }
.cmdpreview code { font-family: Consolas, "Cascadia Mono", monospace; color: var(--blue-dark);
                   word-break: break-all; }
.cmdpreview .pd { color: var(--muted); word-break: break-all; }
/* 弹窗较高时底部按钮吸底，不用滚到底才能保存 */
.foot { position: sticky; bottom: -22px; background: var(--card); padding: 10px 0 0; }
</style>
