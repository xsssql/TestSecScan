<!--
  文件名: BruteForce/BrutePayloadTab.vue
  功能: 爆破列表 ② Payload 设置 —— 按变量组织的单卡片（2026-10-06，3.499 重做；3.500 拆出返回包处理；
        3.501 「Payload 处理」由独立子页签并入本卡片下方；3.502 铺满窗口 + 变量栏强化 + 预览水印 + 载荷源扩充重排；
        2026-12-27「按分隔符拆分」模式：载荷类型锁定「文件（一行一个）」，预览按列展示各变量对应的值）

  结构（自上而下）：
    · 公共变量栏：报文里的 §变量§ 下拉——**下面编辑的都是选中变量的载荷源**
      （载荷源每个变量只能一种：选中变量时若它还没有自己的载荷源，自动创建并绑定）
    · 一张卡片（撑满窗口剩余高度）、上下两块（3.501 起不再分子页签）：
      · 上块「Payload 设置」：载荷类型下拉（文本/枚举类在前、随机系在最后，3.502）+ 该类型的专属配置
        （文件→直接选择文件；随机字母→包含大写/小写 + 生成数量…）+ 原始载荷预览（右上角水印，3.502）
      · 下块「Payload 处理」（分隔标题隔开）：左侧规则列表（上移/下移/右键删除·清空），右侧添加区
        （添加按钮 + 规则类型下拉 + 联动参数；「编码」「Hash」带二级下拉；「执行JS」带
        多行代码框与 Run_JS_Test 试跑）+ 处理后预览（右上角水印，3.502）。**规则按列表顺序执行**：
        如先 HTML 编码再 MD5，拿到原始载荷依次处理后才填充到变量位置发包。
    · 返回包处理（关键字）与其他设置（节点/基础设置/负载均衡）在顶部「返回包处理」主页签（3.500）。
-->
<template>
  <div class="bfs-root">
    <div class="bfs-toolbar">
      <!-- 2026-10-31（用户需求）：按钮类功能统一 TipBubble 悬停气泡；
           2026-11-01 starting：启动流程（载荷构建/压测 Start 往返）期间置灰显示"启动中…" -->
      <TipBubble :content="$t('Brute.Packet.Tip.Run')">
        <button class="bfs-btn primary" :disabled="starting || running || !!planInfo.error" @click="onStart">
          {{ starting ? $t('Brute.Packet.Starting') : (running ? $t('Brute.Payload.Action.Running') : $t('Brute.Payload.Action.Start')) }}
        </button>
      </TipBubble>
      <TipBubble :content="$t('Brute.Packet.Tip.Stop')">
        <button class="bfs-btn danger" :disabled="!running" @click="onStop">{{ $t('Brute.Payload.Action.Stop') }}</button>
      </TipBubble>
      <span class="bfs-plan">
        {{ $t('Brute.Set.PlanVars') }}<b>{{ planInfo.varNames.length }}</b>
        · {{ $t('Brute.Set.PlanTotal') }}<b>{{ planInfo.total.toLocaleString() }}</b>
        <template v-if="planInfo.sizes.length">（{{ planExpr }}）</template>
        <span v-if="planInfo.error" class="err"> {{ $t('Brute.Status.PlanErr.' + planInfo.error) }}</span>
      </span>
    </div>

    <div class="bfs-scroll bfs-scroll-fill">
      <!-- ══════════ 公共变量栏（载荷源上方：选中变量决定下面编辑的对象） ══════════ -->
      <div class="bfs-varbar">
        <label>{{ $t('Brute.Payload.ThVar') }}<HintIcon :text="varHintText" /></label>
        <select class="bfs-select" :value="activeVar" @change="onVarChange">
          <option v-if="variableNames.length === 0" value="" disabled>{{ $t('Brute.Payload.NoVar') }}</option>
          <option v-for="name in variableNames" :key="name" :value="name">{{ displayVarLabel(name) }}</option>
        </select>
        <!-- JSON 转义开关（2026-10-08 用户需求）：紧贴变量下拉框（用户指定的位置），**绑定每个变量**。
             勾上 = 该变量每次提交的载荷先做 JSON 转义（引号/反斜杠/换行 → 转义序列），
             避免载荷里的 " 把报文的 JSON 结构提前闭合；选中变量时由父模块按报文自动识别
             （token 是否落在 JSON 字符串里），用户手动点过之后就不再被自动改动。 -->
        <label v-if="!shared" class="bf-switch" :class="{ 'is-static': !activeVar }">
          <input
              type="checkbox"
              :disabled="!activeVar"
              :checked="jsonEscapeOn"
              @change="emit('set-json-escape', activeVar, ($event.target as HTMLInputElement).checked)"
          />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('Brute.Payload.JsonEscape') }}</span>
        </label>
        <HintIcon :text="$t('Brute.Payload.JsonEscapeTip')" />
        <TipBubble v-if="jsonEscapeAuto" :content="$t('Brute.Payload.JsonAutoTip')">
          <span class="bfs-jsonauto">
            {{ $t('Brute.Payload.JsonAuto') }}
          </span>
        </TipBubble>
        <TipBubble v-if="!shared && activeVar && (varSteps[activeVar] || []).length" :content="$t('Brute.Payload.VarStep', { steps: (varSteps[activeVar] || []).join(', ') })">
          <span class="bfs-varstep">
            {{ (varSteps[activeVar] || []).map((i) => 'S' + i).join(' · ') }}
          </span>
        </TipBubble>
        <template v-if="activeSrc">
          <span class="bfs-sub">
            {{ $t('Brute.Payload.Count') }}<b>{{ sourceSize(activeSrc).toLocaleString() }}</b>
          </span>
          <span class="bfs-sub">{{ $t('Brute.Kind.' + activeSrc.kind) }}</span>
          <!-- 函数式专属源标记（3.531）：参数由报文里的 §base.fn(args)§ token 驱动，双向同步 -->
          <TipBubble v-if="activeSrc.fromToken" :content="$t('Brute.Payload.InlineTip')">
            <span class="bfs-sub">
              {{ $t('Brute.Payload.InlineTag', { name: activeSrc.fromToken }) }}
            </span>
          </TipBubble>
          <TipBubble v-if="srcTruncated" :content="$t('Brute.Alert.SourceTruncated', { name: activeSrc.id, raw: rawSrcCount, cap: sourceSize(activeSrc).toLocaleString() })">
            <span class="bfs-sub warn">
              {{ $t('Brute.Payload.Truncated') }}
            </span>
          </TipBubble>
        </template>
      </div>

      <!-- ══════════ 卡片：上块 Payload 设置 + 下块 Payload 处理（3.501 起合并展示；3.502 起撑满窗口） ══════════ -->
      <div class="bfs-card bfs-card-grow" @click.capture="closeProcCtx">
        <div class="bfs-card-body" v-if="activeSrc">
          <div class="bfs-row">
            <label>{{ $t('Brute.Payload.SourcesTitle') }}<HintIcon :text="$t('Brute.Payload.SourcesSub')" /></label>
            <select class="bfs-select" :value="activeSrc.kind" @change="onKindChange">
              <option v-for="k in kinds" :key="k" :value="k">{{ $t('Brute.Kind.' + k) }}</option>
            </select>
            <!-- 按分隔符拆分：载荷源只能是文件（一行一个），下拉只剩这一项 -->
            <HintIcon v-if="split" :text="$t('Brute.Payload.SplitKindTip')" />
          </div>
          <div v-if="split" class="bfs-row">
            <span class="bfs-sub">{{ $t('Brute.Payload.SplitNote', { n: variableNames.length, d: splitDelimiter || ':' }) }}</span>
          </div>

          <div class="bfs-src-body">
            <!-- ── 各类型的参数（2026-10-31：用法长文本全部并入各类型 ⓘ 气泡） ── -->
            <template v-if="activeSrc.kind === 'list'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.ListText') }}<HintIcon :text="$t('Brute.Payload.Tip.List')" /></label>
              </div>
              <textarea class="bfs-textarea" v-model="activeSrc.listText" :placeholder="$t('Brute.Ph.ListText')"></textarea>
            </template>

            <template v-else-if="activeSrc.kind === 'file'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.File') }}<HintIcon :text="$t('Brute.Payload.Tip.File')" /></label>
                <input class="bfs-input flex" v-model="activeSrc.filePath" :placeholder="$t('Brute.Ph.FilePath')" readonly />
                <button class="bfs-btn" @click="pickFile(activeSrc)">{{ $t('Brute.Payload.Action.PickFile') }}</button>
                <span class="bfs-sub">{{ $t('Brute.Payload.FileLines', { n: fileLines(activeSrc) }) }}</span>
                <!-- 读入时自动识别编码；识别不了在这里提示（3.504） -->
                <span v-if="fileEncWarnPath && activeSrc.filePath === fileEncWarnPath" class="bfs-warn">
                  {{ $t('Brute.Payload.FileEncWarn') }}
                </span>
              </div>
            </template>

            <template v-else-if="activeSrc.kind === 'randomDigits' || activeSrc.kind === 'randomAlnum' || activeSrc.kind === 'randomHex'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.RandLen') }}<HintIcon :text="$t('Brute.Payload.Tip.Random')" /></label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.randLen" />
                <label style="min-width:auto">{{ $t('Brute.Field.RandCount') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.randCount" />
              </div>
            </template>

            <!-- 随机 UUID：只需数量 -->
            <template v-else-if="activeSrc.kind === 'randomUuid'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.RandCount') }}<HintIcon :text="$t('Brute.Payload.Tip.Random')" /></label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.randCount" />
              </div>
            </template>

            <!-- 随机字母：包含大写 / 包含小写 两个复选（都不勾时给出警告）+ 生成数量 -->
            <template v-else-if="activeSrc.kind === 'randomLetters'">
              <div class="bfs-row">
                <label class="bf-switch">
                  <input type="checkbox" :checked="caseUpper" @change="onCaseUpper(($event.target as HTMLInputElement).checked)" />
                  <span class="bf-switch-track"></span>
                  <span class="bf-switch-label">{{ $t('Brute.Case.upper') }}</span>
                </label>
                <label class="bf-switch">
                  <input type="checkbox" :checked="caseLower" @change="onCaseLower(($event.target as HTMLInputElement).checked)" />
                  <span class="bf-switch-track"></span>
                  <span class="bf-switch-label">{{ $t('Brute.Case.lower') }}</span>
                </label>
                <HintIcon :text="$t('Brute.Payload.Tip.RandomLetters')" />
                <label style="min-width:auto">{{ $t('Brute.Field.RandLen') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.randLen" />
                <label style="min-width:auto">{{ $t('Brute.Field.RandCount') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.randCount" />
                <span v-if="!caseUpper && !caseLower" class="err">{{ $t('Brute.Payload.CaseWarn') }}</span>
              </div>
            </template>

            <template v-else-if="activeSrc.kind === 'sequence'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.SeqStart') }}<HintIcon :text="$t('Brute.Payload.Tip.Sequence')" /></label>
                <input class="bfs-input" type="number" v-model.number="activeSrc.seqStart" />
                <label style="min-width:auto">{{ $t('Brute.Field.SeqEnd') }}</label>
                <input class="bfs-input" type="number" v-model.number="activeSrc.seqEnd" />
                <label style="min-width:auto">{{ $t('Brute.Field.SeqStep') }}</label>
                <input class="bfs-input" type="number" v-model.number="activeSrc.seqStep" />
                <label style="min-width:auto">{{ $t('Brute.Field.SeqPad') }}</label>
                <input class="bfs-input" type="number" min="0" v-model.number="activeSrc.seqPad" />
              </div>
            </template>

            <template v-else-if="activeSrc.kind === 'charsetBrute'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.Charset') }}<HintIcon :text="$t('Brute.Payload.Tip.Charset')" /></label>
                <input class="bfs-input flex" v-model="activeSrc.charset" />
              </div>
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.BruteLen') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.bruteMinLen" />
                ~
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.bruteMaxLen" />
              </div>
            </template>

            <template v-else-if="activeSrc.kind === 'dateRange'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.DateStart') }}<HintIcon :text="$t('Brute.Payload.Tip.DateRange')" /></label>
                <ModernDateTimePicker v-model="activeSrc.dateStart" mode="date" style="width: 150px" />
                <label style="min-width:auto">{{ $t('Brute.Field.DateEnd') }}</label>
                <ModernDateTimePicker v-model="activeSrc.dateEnd" mode="date" style="width: 150px" />
                <label style="min-width:auto">{{ $t('Brute.Field.DateStep') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.dateStepDays" />
              </div>
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.DateFormat') }}</label>
                <select class="bfs-select" v-model="activeSrc.dateFormat">
                  <option v-for="f in DATE_FORMATS" :key="f" :value="f">{{ f }}</option>
                </select>
              </div>
            </template>

            <!-- 大小写变体 / 字符替换：都是"一行一个基础词"的文本派生型 -->
            <template v-else-if="activeSrc.kind === 'caseVariants' || activeSrc.kind === 'charSub'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.ListText') }}<HintIcon :text="$t(activeSrc.kind === 'caseVariants' ? 'Brute.Payload.CaseVarHint' : 'Brute.Payload.CharSubHint')" /></label>
              </div>
              <textarea class="bfs-textarea" v-model="activeSrc.listText" :placeholder="$t('Brute.Ph.ListText')"></textarea>
            </template>

            <template v-else-if="activeSrc.kind === 'nullPayload'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.NullCount') }}<HintIcon :text="$t('Brute.Payload.NullHint')" /></label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.nullCount" />
              </div>
            </template>

            <!-- DNSLog 域名（3.534）：`*` 通配模板 + 数量；节点发送后自动 v 前缀 oracle 校验 -->
            <template v-else-if="activeSrc.kind === 'dnslog'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.DnslogDomain') }}<HintIcon :text="$t('Brute.Payload.DnslogHint')" /></label>
                <input class="bfs-input flex" v-model="activeSrc.dnslogDomain" :placeholder="$t('Brute.Ph.DnslogDomain')" />
              </div>
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.DnslogCount') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.randCount" />
              </div>
            </template>

            <!-- 重复字符串（3.535）：文本 × 次数拼接成一条载荷 -->
            <template v-else-if="activeSrc.kind === 'repeatStr'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.RepeatText') }}<HintIcon :text="$t('Brute.Payload.RepeatHint')" /></label>
                <input class="bfs-input flex" v-model="activeSrc.repeatText" :placeholder="$t('Brute.Ph.RepeatText')" />
              </div>
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.RepeatCount') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.repeatCount" />
              </div>
            </template>

            <!-- 时间戳（3.535）：起始时间 + 步长秒 + 数量，输出 字符串/epoch/epochMs -->
            <template v-else-if="activeSrc.kind === 'timestamp'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.TsStart') }}<HintIcon :text="$t('Brute.Payload.TsHint')" /></label>
                <ModernDateTimePicker v-model="activeSrc.tsStart" mode="datetime" with-seconds separator="T" style="width: 190px" />
                <label style="min-width:auto">{{ $t('Brute.Field.TsStep') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.tsStepSec" />
                <label style="min-width:auto">{{ $t('Brute.Field.TsCount') }}</label>
                <input class="bfs-input" type="number" min="1" v-model.number="activeSrc.tsCount" />
              </div>
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.TsFormat') }}</label>
                <select class="bfs-select" v-model="activeSrc.tsFormat">
                  <option value="str">yyyy-MM-dd HH:mm:ss</option>
                  <option value="epoch">epoch (s)</option>
                  <option value="epochMs">epoch (ms)</option>
                </select>
              </div>
            </template>

            <!-- CIDR 网络地址（3.535）：展开 IPv4 网段 -->
            <template v-else-if="activeSrc.kind === 'cidr'">
              <div class="bfs-row">
                <label>{{ $t('Brute.Field.CidrText') }}<HintIcon :text="$t('Brute.Payload.CidrHint')" /></label>
                <input class="bfs-input flex" v-model="activeSrc.cidrText" :placeholder="$t('Brute.Ph.CidrText')" />
              </div>
            </template>

            <!-- ── 原始载荷预览（右上角水印标识用途，3.502） ── -->
            <div class="bfs-preview-wrap" :data-wm="$t('Brute.Preview.WmRaw')">
              <!-- 按分隔符拆分：一列一个变量（字典行先拆分，再各段走处理链） -->
              <BruteSplitPreview v-if="split" :names="variableNames" :cols="splitPrev ? splitPrev.cols : []" />
              <div v-else class="bfs-preview">
                <template v-if="activePreview">
                  <div v-if="activePreview.error" class="err">{{ $t('Brute.Preview.Error') }}{{ activePreview.error }}</div>
                  <div v-for="(v, i) in activePreview.raw" :key="i"><span>{{ v }}</span></div>
                  <div v-if="activePreview.raw.length === 0" class="bfs-proc-empty">{{ $t('Brute.Preview.Empty') }}</div>
                </template>
                <span v-else>{{ $t('Brute.Preview.Loading') }}</span>
              </div>
            </div>
          </div>

          <!-- ── Payload 处理（规则按顺序执行）：原独立子页签，3.501 起并入本卡片下方；
               2026-10-31 执行顺序说明并入分隔标题旁气泡 ── -->
          <div class="bfs-divider">
            {{ $t('Brute.Payload.ProcessTitle') }}
            <HintIcon :text="$t('Brute.Payload.ProcessHint')" />
          </div>
          <div class="bfs-proc-layout">
            <!-- 左栏：已添加的规则列表（上移/下移/右键 删除·清空全部） -->
            <div class="bfs-proclist">
              <div class="bfs-proclist-head">
                {{ $t('Brute.Payload.ProcessTitle') }}
                <span style="margin-left:auto;font-weight:400">{{ activeSrc.process.length }}</span>
              </div>
              <div v-if="activeSrc.process.length === 0" class="bfs-proc-empty">{{ $t('Brute.Processing.Empty') }}</div>
              <div
                  v-for="(p, pi) in activeSrc.process" :key="p.id"
                  class="bfs-procitem" :class="{ active: procCtx.index === pi }"
                  @contextmenu.prevent="openProcCtx($event, pi)"
              >
                <span class="bfs-proc-idx">{{ pi + 1 }}</span>
                <span class="bfs-proc-sum" :title="procSummary(p)">{{ procSummary(p) }}</span>
                <button class="bfs-btn sm" :disabled="pi === 0" @click="moveRule(pi, -1)">↑</button>
                <button class="bfs-btn sm" :disabled="pi === activeSrc.process.length - 1" @click="moveRule(pi, 1)">↓</button>
                <button class="bfs-btn sm danger" @click="removeRule(pi)">×</button>
              </div>
            </div>

            <!-- 右栏：添加区（类型下拉 + 联动参数；执行JS → 代码框 + Run_JS_Test） -->
            <div class="bfs-proc-builder">
              <div class="bfs-row">
                <TipBubble :content="$t('Brute.Payload.Tip.AddProc')">
                  <button class="bfs-btn primary" @click="addRule">{{ $t('Brute.Processing.Add') }}</button>
                </TipBubble>
                <select class="bfs-select" v-model="pendingGroup">
                  <option value="prefix">{{ $t('Brute.Proc.prefix') }}</option>
                  <option value="suffix">{{ $t('Brute.Proc.suffix') }}</option>
                  <option value="replace">{{ $t('Brute.Proc.replace') }}</option>
                  <option value="upper">{{ $t('Brute.Proc.upper') }}</option>
                  <option value="lower">{{ $t('Brute.Proc.lower') }}</option>
                  <option value="encode">{{ $t('Brute.ProcGroup.encode') }}</option>
                  <option value="hash">{{ $t('Brute.ProcGroup.hash') }}</option>
                  <option value="js">{{ $t('Brute.Proc.js') }}</option>
                </select>

                <template v-if="pendingGroup === 'prefix' || pendingGroup === 'suffix'">
                  <input class="bfs-input mid" v-model="pendingArg1" :placeholder="$t('Brute.Ph.ProcText')" />
                </template>

                <template v-else-if="pendingGroup === 'replace'">
                  <input class="bfs-input mid" v-model="pendingArg1" :placeholder="$t('Brute.Ph.ProcFind')" />
                  <span>→</span>
                  <input class="bfs-input mid" v-model="pendingArg2" :placeholder="$t('Brute.Ph.ProcReplace')" />
                  <label class="bf-switch">
                    <input type="checkbox" v-model="pendingRegex" />
                    <span class="bf-switch-track"></span>
                    <span class="bf-switch-label">{{ $t('Brute.Field.UseRegex') }}</span>
                  </label>
                  <label class="bf-switch">
                    <input type="checkbox" v-model="pendingCaseIns" />
                    <span class="bf-switch-track"></span>
                    <span class="bf-switch-label">{{ $t('Brute.Field.IgnoreCase') }}</span>
                  </label>
                </template>

                <!-- 编码：二级下拉（URL不编码数字字母 / URL编码数字字母 / html编码 / base64 / 16进制） -->
                <template v-else-if="pendingGroup === 'encode'">
                  <select class="bfs-select" v-model="pendingEncode">
                    <option value="encodeUrl">{{ $t('Brute.Encode.urlNonAlnum') }}</option>
                    <option value="encodeUrlAll">{{ $t('Brute.Encode.urlAll') }}</option>
                    <option value="encodeHtml">{{ $t('Brute.Proc.encodeHtml') }}</option>
                    <option value="encodeBase64">{{ $t('Brute.Proc.encodeBase64') }}</option>
                    <option value="encodeHex">{{ $t('Brute.Proc.encodeHex') }}</option>
                  </select>
                </template>

                <!-- Hash：二级下拉（md2/md4/md5/sha1/sha256/sha384/sha512） -->
                <template v-else-if="pendingGroup === 'hash'">
                  <select class="bfs-select" v-model="pendingHash">
                    <option v-for="h in HASH_KINDS" :key="h" :value="h">{{ $t('Brute.Proc.' + h) }}</option>
                  </select>
                </template>
              </div>

              <!-- 执行JS：右侧多行代码框，框上方 Run_JS_Test 试跑按钮 -->
              <template v-if="pendingGroup === 'js'">
                <div class="bfs-row" style="align-items:flex-start">
                  <span style="min-width:auto">{{ $t('Brute.Proc.js') }}</span>
                  <div style="flex:1;min-width:260px">
                    <div class="bfs-row" style="margin-bottom:4px">
                      <TipBubble :content="$t('Brute.Processing.JsTestHint')">
                        <button class="bfs-btn" @click="runJsTest">{{ $t('Brute.Processing.RunJsTest') }}</button>
                      </TipBubble>
                    </div>
                    <textarea class="bfs-textarea mono" rows="5" v-model="pendingJs" :placeholder="$t('Brute.Ph.ProcJs')"></textarea>
                    <div v-if="jsTestOut" class="bfs-preview">
                      <div class="bfs-sub">{{ $t('Brute.Processing.JsTestOut') }}:</div>
                      <div>{{ jsTestOut }}</div>
                      <div v-if="jsTestErr" class="err">{{ jsTestErr }}</div>
                    </div>
                  </div>
                </div>
              </template>

              <!-- 处理后值预览（原始 → 依次经过整条链；右上角水印标识用途，3.502） -->
              <div class="bfs-preview-wrap" :data-wm="$t('Brute.Preview.WmFinal')">
                <div class="bfs-preview">
                  <div v-if="split && splitPrev && splitPrev.error" class="err">{{ $t('Brute.Preview.Error') }}{{ splitPrev.error }}</div>
                  <BruteSplitPreview v-if="split" :names="variableNames" :cols="splitPrev ? splitPrev.final : []" :escape="splitEscapes" />
                  <template v-else-if="activePreview">
                    <div v-if="activePreview.error" class="err">{{ $t('Brute.Preview.Error') }}{{ activePreview.error }}</div>
                    <div v-for="(v, i) in previewFinal" :key="i"><span>{{ v }}</span></div>
                    <div v-if="previewFinal.length === 0" class="bfs-proc-empty">{{ $t('Brute.Preview.Empty') }}</div>
                  </template>
                  <span v-else>{{ $t('Brute.Preview.Loading') }}</span>
                </div>
              </div>
            </div>
          </div>
        </div>
        <div class="bfs-card-body" v-else>
          <div class="bfs-proc-empty">{{ $t('Brute.Payload.NoVar') }}</div>
        </div>

        <!-- 规则列表右键菜单：删除 / 清空全部 -->
        <div v-if="procCtx.show" class="bfs-ctx" :style="{ top: procCtx.y + 'px', left: procCtx.x + 'px' }" @click.stop v-ctx-fit>
          <div class="bfs-ctx-item" @click="ctxDeleteRule">{{ $t('Brute.Processing.CtxDelete') }}</div>
          <div class="bfs-ctx-sep"></div>
          <div class="bfs-ctx-item" @click="ctxClearRules">{{ $t('Brute.Processing.CtxClear') }}</div>
        </div>
      </div>

      <!-- ══════════ 压力测试参数（2026-10-30 压测并入爆破列表，用户需求：卡片自原压测配置迁入） ══════════
           作用域：「启用压力测试」总开关开启后的「立即执行」。
           目标与请求不再单独配置 —— 请求模板就是当前报文；成功判定在③返回包处理。
           2026-10-31（用户需求）：① 每个控件配 HintIcon 气泡（键 Brute.Stress.Tip.*）；
           ② 「启用压力测试」改为压测模式唯一总开关（①数据包页的原模式开关已删除，关闭 = 普通爆破）；
           ③ 卡片标题「负载模型」删除，直接以「压力测试参数配置」为标题；
           ④ 2026-10-31 晚（本次）：施压模式下拉删除 —— 总发包数常驻并**自动取载荷源组合总数**
              （可手改，手改后不再跟随），载荷分配（循环/均分）决定总发包数与载荷集不一致时如何取值；
              并发/速率降级为普通旋钮，总发包数先到即停（时长只作保险丝）。 -->
      <div class="bfs-card bfs-card-load">
        <div class="bfs-card-head">
          {{ $t('Brute.Stress.LoadHint') }}
          <HintIcon :text="$t('Brute.Stress.LoadWhere')" placement="bottom" />
          <label class="bf-switch" style="margin-left:auto">
            <input type="checkbox" v-model="stress.Enabled" />
            <span class="bf-switch-track"></span>
            <span class="bf-switch-label">{{ $t('Brute.Stress.Field.Enable') }}</span>
          </label>
          <HintIcon :text="$t('Brute.Stress.Tip.Enable')" />
        </div>
        <div class="bfs-card-body" :class="{ 'is-off': !stress.Enabled }">
          <div class="bfs-row">
            <label>{{ $t('Brute.Stress.Field.TotalRequests') }}<HintIcon :text="$t('Brute.Stress.Tip.TotalRequests')" /></label>
            <input class="bfs-input" type="number" min="0" v-model.number="stress.TotalRequests" :disabled="!stress.Enabled" @input="onTotalManual" />
            <template v-if="variableNames.length">
              <label style="min-width:auto">{{ $t('Brute.Stress.Field.PayloadMode') }}<HintIcon :text="$t('Brute.Stress.Tip.PayloadMode')" /></label>
              <select class="bfs-select" v-model="stress.PayloadMode" :disabled="!stress.Enabled">
                <option value="cycle">{{ $t('Brute.Stress.PayloadMode.Cycle') }}</option>
                <option value="even">{{ $t('Brute.Stress.PayloadMode.Even') }}</option>
              </select>
            </template>
            <label style="min-width:auto">{{ $t('Brute.Stress.Field.DurationSec') }}<HintIcon :text="$t('Brute.Stress.Tip.DurationSec')" /></label>
            <input class="bfs-input" type="number" min="1" max="86400" v-model.number="stress.DurationSec" :disabled="!stress.Enabled" />
            <!-- 预期速率（2026-11-01 用户需求）：总量驱动时按 总发包数/时长 推算，只读展示 -->
            <template v-if="expectRps > 0">
              <span class="bfs-sub">{{ $t('Brute.Stress.Field.ExpectRps') }}<b>≈ {{ expectRps }}</b>/s</span>
              <HintIcon :text="$t('Brute.Stress.Tip.ExpectRps')" />
            </template>
          </div>
          <div class="bfs-row">
            <label>{{ $t('Brute.Stress.Field.VUs') }}<HintIcon :text="$t('Brute.Stress.Tip.VUs')" /></label>
            <input class="bfs-input" type="number" min="1" v-model.number="stress.VUs" :disabled="!stress.Enabled" />
            <label style="min-width:auto">{{ $t('Brute.Stress.Field.TargetRPS') }}<HintIcon :text="$t('Brute.Stress.Tip.TargetRPS')" /></label>
            <input class="bfs-input" type="number" min="0" v-model.number="stress.TargetRPS" :disabled="!stress.Enabled" />
            <label style="min-width:auto">{{ $t('Brute.Stress.Field.RampUpSec') }}<HintIcon :text="$t('Brute.Stress.Tip.RampUpSec')" /></label>
            <input class="bfs-input" type="number" min="0" v-model.number="stress.RampUpSec" :disabled="!stress.Enabled" />
          </div>
          <div class="bfs-row">
            <label class="bf-switch">
              <input type="checkbox" v-model="stress.IntervalMode" :disabled="!stress.Enabled" />
              <span class="bf-switch-track"></span>
              <span class="bf-switch-label">{{ $t('Brute.Stress.Field.IntervalMode') }}</span>
            </label>
            <HintIcon :text="$t('Brute.Stress.Tip.IntervalMode')" />
            <template v-if="stress.IntervalMode">
              <label style="min-width:auto">{{ $t('Brute.Stress.Field.WorkSec') }}<HintIcon :text="$t('Brute.Stress.Tip.WorkSec')" /></label>
              <input class="bfs-input" type="number" min="1" v-model.number="stress.WorkSec" :disabled="!stress.Enabled" />
              <label style="min-width:auto">{{ $t('Brute.Stress.Field.RestSec') }}<HintIcon :text="$t('Brute.Stress.Tip.RestSec')" /></label>
              <input class="bfs-input" type="number" min="1" v-model.number="stress.RestSec" :disabled="!stress.Enabled" />
              <label style="min-width:auto">{{ $t('Brute.Stress.Field.Cycles') }}<HintIcon :text="$t('Brute.Stress.Tip.Cycles')" /></label>
              <input class="bfs-input" type="number" min="0" v-model.number="stress.Cycles" :disabled="!stress.Enabled" />
            </template>
          </div>

          <!-- 阶段表（非空时优先于 VUs/TargetRPS，控制器按阶段调度） -->
          <div class="bfs-row">
            <label>{{ $t('Brute.Stress.Field.Stages') }}<HintIcon :text="$t('Brute.Stress.Tip.Stages')" /></label>
            <TipBubble :content="$t('Brute.Stress.Tip.AddStage')">
              <button class="bfs-btn sm" :disabled="!stress.Enabled" @click="addStage">+ {{ $t('Brute.Stress.Action.AddStage') }}</button>
            </TipBubble>
          </div>
          <table v-if="stress.Stages.length" class="bfs-table bfs-stage-table">
            <thead>
              <tr>
                <th>{{ $t('Brute.Stress.Field.StageDuration') }}<HintIcon :text="$t('Brute.Stress.Tip.StageDuration')" /></th>
                <th>{{ $t('Brute.Stress.Field.StageVUs') }}<HintIcon :text="$t('Brute.Stress.Tip.StageVUs')" /></th>
                <th>{{ $t('Brute.Stress.Field.StageRPS') }}<HintIcon :text="$t('Brute.Stress.Tip.StageRPS')" /></th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(st, i) in stress.Stages" :key="i">
                <td><input class="bfs-input" type="number" min="1" v-model.number="st.DurationSec" :disabled="!stress.Enabled" /></td>
                <td><input class="bfs-input" type="number" min="1" v-model.number="st.VUs" :disabled="!stress.Enabled" /></td>
                <td><input class="bfs-input" type="number" min="0" v-model.number="st.TargetRPS" :disabled="!stress.Enabled" /></td>
                <td><button class="bfs-btn sm danger" :disabled="!stress.Enabled" @click="removeStage(i)">×</button></td>
              </tr>
            </tbody>
          </table>

          <!-- 探测带宽（2026-11-01 用户需求）：起压前控制器对选中节点串行探测链路容量，结果进报告 -->
          <div class="bfs-row">
            <label class="bf-switch">
              <input type="checkbox" v-model="stress.ProbeBandwidth" :disabled="!stress.Enabled" />
              <span class="bf-switch-track"></span>
              <span class="bf-switch-label">{{ $t('Brute.Stress.Field.ProbeBw') }}</span>
            </label>
            <HintIcon :text="$t('Brute.Stress.Tip.ProbeBw')" />
          </div>

          <div class="bfs-row">
            <label>{{ $t('Brute.Stress.Field.MaxErrorRate') }}<HintIcon :text="$t('Brute.Stress.Tip.MaxErrorRate')" /></label>
            <input class="bfs-input" type="number" min="0" max="100" step="0.1" v-model.number="stress.MaxErrorRate" :disabled="!stress.Enabled" />
            <label style="min-width:auto">{{ $t('Brute.Stress.Field.GoalTolerance') }}<HintIcon :text="$t('Brute.Stress.Tip.GoalTolerance')" /></label>
            <input class="bfs-input" type="number" min="0" max="50" step="0.5" v-model.number="stress.GoalTolerancePct" :disabled="!stress.Enabled" />
            <label style="min-width:auto">{{ $t('Brute.Stress.Field.TimeoutMs') }}<HintIcon :text="$t('Brute.Stress.Tip.TimeoutMs')" /></label>
            <input class="bfs-input" type="number" min="100" max="300000" v-model.number="stress.TimeoutMs" :disabled="!stress.Enabled" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  previewPayloads, previewSplitPayloads, sourceSize, applyProcessor, generateFromSource, splitLines,
} from '@/components/js/utils/bruteForce/brutePayload.ts'
import {
  PAYLOAD_KINDS, DATE_FORMATS, defaultProcessor, defaultSource, nextId,
  type PayloadKind, type PayloadProcessor,
  type PayloadProcessKind, type PayloadSource,
} from '@/components/js/utils/bruteForce/bruteTypes.ts'
import { jsonEscapeValue } from '@/components/js/utils/bruteForce/bruteJson.ts'
// 统一自绘日期/时间选择器（2026-10-28，3.852）：日期范围与时间戳起始时间共用同一模版
import ModernDateTimePicker from '@/components/common/ModernDateTimePicker.vue'
// 2026-10-31（用户需求）：全功能气泡提示 —— HintIcon=标签旁 ⓘ，TipBubble=整按钮/徽章悬停气泡
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'
// 按分隔符拆分模式的分列预览（一列一个变量，2026-12-27）
import BruteSplitPreview from '@/components/subcomponent/BruteForce/BruteSplitPreview.vue'
// 压力测试参数（2026-10-30 压测并入；原卡片名「负载模型」）：施压参数事实源在主模块（reactive StressConf），这里只读写字段
import type { StressConf, StressStage } from '@/components/js/utils/stress/stressTypes.ts'

const props = defineProps<{
  variableNames: string[]
  /** 变量 → 出现的步骤序号列表（多步请求标注，3.509） */
  varSteps: Record<string, number[]>
  /** 「使用同一字典」模式（2026-12-26）：变量栏只有一个「通用变量」，全部变量共用它绑定的载荷源 */
  shared: boolean
  /** 「按分隔符拆分」模式（2026-12-27）：全部变量共用①里选定的那一个**文件**载荷源，每行按分隔符拆开分给各变量 */
  split: boolean
  /** 拆分用的载荷源 id（事实源在①执行栏 settings.splitSourceId；空 = 第一个载荷源） */
  splitSourceId: string
  /** 拆分分隔符（事实源在①执行栏 settings.sharedDelimiter） */
  splitDelimiter: string
  bindings: Record<string, string>
  sources: PayloadSource[]
  /** 变量 → 是否做 JSON 转义（2026-10-08；事实源在主模块，这里只读 + 回传改动） */
  jsonVars: Record<string, boolean>
  /** 哪些变量的转义开关是**自动识别**出来的（打「自动」小标用） */
  jsonAutoNames: string[]
  running: boolean
  /** 启动流程进行中（载荷构建/压测 Start 往返；执行按钮置灰防重复点击，2026-11-01） */
  starting: boolean
  planInfo: { varNames: string[]; sizes: number[]; total: number; error: string; max: number }
  /** 压力测试参数（2026-10-30）：压力测试模式的施压参数（响应式对象，直接改字段） */
  stress: StressConf
}>()

const emit = defineEmits<{
  (e: 'start'): void
  (e: 'stop'): void
  /** 用户切换当前变量的 JSON 转义开关（主模块记录为"手动"，此后不再自动覆盖） */
  (e: 'set-json-escape', name: string, on: boolean): void
  /** 拆分模式下②自动创建了载荷源 → 回传给①执行栏的载荷源下拉（保持两边选中的是同一个） */
  (e: 'update:splitSourceId', id: string): void
}>()

const { t } = useI18n()

// 模板里直接写 emit('x') 会被 i18n 护栏误判为裸 t('...') 调用，统一用包装函数转发
function onStart() { emit('start') }
function onStop() { emit('stop') }

// ───────────────────────── 压力测试参数（2026-10-30 压测并入）：阶段表 ─────────────────────────

/** 追加一个阶段（缺省沿用当前 VUs/TargetRPS） */
function addStage(): void {
  const st: StressStage = { DurationSec: 30, VUs: props.stress.VUs, TargetRPS: props.stress.TargetRPS }
  props.stress.Stages.push(st)
}

function removeStage(i: number): void {
  props.stress.Stages.splice(i, 1)
}

// ───────────────────── 总发包数自动跟随载荷源（2026-10-31 晚，用户需求） ─────────────────────
// 有载荷变量时总发包数自动 = 载荷组合总数（planInfo.total，循环模式下就是逐个枚举一遍的组合数）；
// 用户手改过（totalManual）就不再跟随，直到清空变量重新来。无变量时保持手填/0（0 = 按时长施压）。
const totalManual = ref(false)

/** 预期速率（2026-11-01 用户需求）：总量驱动（TotalRequests>0 且 DurationSec>0）时
 *  ≈ 总发包数/时长 向上取整 —— 只读推算，发压实际速率以报告实测为准 */
const expectRps = computed(() => {
  const total = Number(props.stress.TotalRequests) || 0
  const dur = Number(props.stress.DurationSec) || 0
  if (total <= 0 || dur <= 0) return 0
  return Math.ceil(total / dur)
})

function onTotalManual(): void {
  totalManual.value = true
}

watch(() => props.planInfo.total, (total) => {
  if (totalManual.value) return
  props.stress.TotalRequests = total > 0 ? total : 0
})

// 变量清单变化（绑定/解绑变量）：回到无变量状态时重置手动标记，重新开始跟随
watch(() => props.variableNames.length, (n) => {
  if (n === 0) totalManual.value = false
})

/** 载荷类型下拉的候选项：按分隔符拆分时只允许「文件（一行一个）」 */
const kinds = computed<PayloadKind[]>(() => (props.split ? ['file'] : PAYLOAD_KINDS))
const HASH_KINDS: PayloadProcessKind[] = [
  'hashMd2', 'hashMd4', 'hashMd5', 'hashSha1', 'hashSha256', 'hashSha384', 'hashSha512',
]

/** 当前选中的变量（设置/处理两块共享；下面所有编辑都作用在它的载荷源上） */
const activeVar = ref('')
/** 「计划预览」里"变量×条数"的一行文字（模板内嵌模板字符串会被插值解析器截断，放脚本算） */
const planExpr = computed(() => props.planInfo.varNames.map((n, i) => `${n}×${props.planInfo.sizes[i]}`).join(' × '))

// ───────────────────────── 变量 → 载荷源（每变量一种） ─────────────────────────

/** 选中变量的载荷源；没有就自动创建一个并绑定（"载荷源每个变量只能选择一种"） */
const activeSrc = computed<PayloadSource | null>(() => {
  const name = activeVar.value
  if (!name) return null
  // 按分隔符拆分：与①执行栏选中的载荷源是同一个（没有就建一个文件型的并回传给①）
  if (props.split) {
    let src = props.sources.find((s) => s.id === props.splitSourceId) || props.sources[0]
    if (!src) {
      src = defaultSource('file', 'P' + (props.sources.length + 1) + '_' + nextId('').slice(-3))
      props.sources.push(src)
      emit('update:splitSourceId', src.id)
    }
    if (src.kind === 'list' && !src.fileText) src.fileText = src.listText
    src.kind = 'file'
    if (!Array.isArray(src.process)) src.process = []
    return src
  }
  let src = props.sources.find((s) => s.id === props.bindings[name])
  if (!src) {
    src = defaultSource('list', 'P' + (props.sources.length + 1) + '_' + nextId('').slice(-3))
    props.sources.push(src)
    props.bindings[name] = src.id
  }
  // 运行时兜底：任何来源的源对象 process 非数组都会炸掉②整块渲染（点添加"没反应"）
  if (!Array.isArray(src.process)) src.process = []
  return src
})

watch(() => props.variableNames, (names) => {
  if (!names.includes(activeVar.value)) activeVar.value = names[0] || ''
}, { immediate: true })

function onVarChange(e: Event) {
  activeVar.value = (e.target as HTMLSelectElement).value
}

// ───────────────────────── JSON 转义（2026-10-08） ─────────────────────────

/** 当前变量的转义开关状态（读主模块的 jsonVars；缺键 = 关）
 *  2026-12-26 修复：原先读的是不存在的 props.activeVar，开关永远显示为关 */
const jsonEscapeOn = computed(() => !!props.jsonVars[activeVar.value])
/** 该开关是自动识别来的（不是用户自己点的）→ 显示「自动」小标 */
const jsonEscapeAuto = computed(() => props.jsonAutoNames.includes(activeVar.value))

/** 变量下拉条目：`§名字§ · S1·S3`（多步请求时标注该变量出现在哪些步骤，3.509） */
function varLabel(name: string): string {
  const steps = props.varSteps[name] || []
  return '§' + name + '§' + (steps.length ? '  [' + steps.map((i) => 'S' + i).join('+') + ']' : '')
}

/** 变量栏标签旁气泡：使用同一字典时换成该模式的说明（键在脚本里选好，模板不写动态键） */
const varHintText = computed(() => props.shared
  ? t('Brute.Payload.VarHintShared')
  : props.split ? t('Brute.Payload.VarHintSplit') : t('Brute.Payload.VarHint'))

/** 使用同一字典时变量栏的唯一条目：「通用变量」 */
function displayVarLabel(name: string): string {
  return props.shared ? t('Brute.Payload.SharedVar') : varLabel(name)
}

/** 当前载荷源是否被单源上限截断（3.509：截断不再静默，界面上直接提示） */
const srcTruncated = computed(() => {
  const src = activeSrc.value
  if (!src) return false
  if (src.kind !== 'list' && src.kind !== 'file') return false
  const text = src.kind === 'list' ? src.listText : src.fileText
  return splitLines(text).length > sourceSize(src)
})
const rawSrcCount = computed(() => {
  const src = activeSrc.value
  if (!src || (src.kind !== 'list' && src.kind !== 'file')) return 0
  return splitLines(src.kind === 'list' ? src.listText : src.fileText).length
})

/** 切换载荷类型：字段已是完整对象（defaultSource 建过），直接改 kind 即可保留其余参数 */
function onKindChange(e: Event) {
  // 按分隔符拆分：载荷源锁定为文件，不接受切换
  if (activeSrc.value && !props.split) activeSrc.value.kind = (e.target as HTMLSelectElement).value as PayloadKind
}

// ───────────────────────── 随机字母的大小写复选（包含大写 / 包含小写） ─────────────────────────

const caseUpper = ref(true)
const caseLower = ref(false)

/** letterCase（lower/upper/mixed）↔ 两个复选的映射；数据层保持三态不动 */
watch(activeSrc, (src) => {
  if (!src || src.kind !== 'randomLetters') return
  caseUpper.value = src.letterCase !== 'lower'
  caseLower.value = src.letterCase !== 'upper'
}, { immediate: true })

function applyCase() {
  const src = activeSrc.value
  if (!src || src.kind !== 'randomLetters') return
  // 都不勾：不给载荷源写入无效状态（保持原值），由模板上的警告提示用户
  if (!caseUpper.value && !caseLower.value) return
  src.letterCase = caseUpper.value && caseLower.value ? 'mixed' : caseUpper.value ? 'upper' : 'lower'
}
function onCaseUpper(checked: boolean) { caseUpper.value = checked; applyCase() }
function onCaseLower(checked: boolean) { caseLower.value = checked; applyCase() }

// ───────────────────────── 文件型载荷源 ─────────────────────────

function fileLines(src: PayloadSource): number {
  return splitLines(src.fileText || '').length
}

/** 最近一次选择的字典文件编码无法识别时记录其路径（文件输入框后面提示"推荐使用 UTF-8"） */
const fileEncWarnPath = ref('')

async function pickFile(src: PayloadSource) {
  const api: any = (window as any).api
  const filePath: string | null = await api?.replay?.selectFile?.()
  if (!filePath) return
  try {
    // 主进程自动识别编码（BOM/charset 声明/chardet）并转成 UTF-8 文本（3.504），
    // 后续 payload 处理与节点按页面编码发报都基于转好的文本
    const r = await api?.readDictFile?.(filePath)
    if (!r?.ok) throw new Error(r?.error || 'readDictFile failed')
    src.filePath = filePath
    src.fileText = typeof r.text === 'string' ? r.text : ''
    fileEncWarnPath.value = r.recognizable === false ? filePath : ''
  } catch (e: any) {
    console.warn('[BruteForce] 字典文件读取失败:', e?.message || e)
  }
}

// ───────────────────────── Payload 处理：规则构建器 ─────────────────────────

/** 待添加规则的类型组（encode/hash 是带二级下拉的"组"，添加时映射成真实 kind） */
type PendingGroup = 'prefix' | 'suffix' | 'replace' | 'upper' | 'lower' | 'encode' | 'hash' | 'js'
const pendingGroup = ref<PendingGroup>('prefix')
const pendingArg1 = ref('')
const pendingArg2 = ref('')
const pendingRegex = ref(false)
const pendingCaseIns = ref(false)
const pendingEncode = ref<PayloadProcessKind>('encodeUrl')
const pendingHash = ref<PayloadProcessKind>('hashMd5')
const pendingJs = ref('')

/** 把当前配置组装成一条处理规则并追加到列表末尾（执行顺序 = 列表顺序） */
function addRule() {
  const src = activeSrc.value
  if (!src) return
  let kind: PayloadProcessKind
  switch (pendingGroup.value) {
    case 'encode': kind = pendingEncode.value; break
    case 'hash': kind = pendingHash.value; break
    case 'js': kind = 'js'; break
    default: kind = pendingGroup.value
  }
  const rule = defaultProcessor(kind)
  rule.arg1 = rule.kind === 'js' ? pendingJs.value : pendingArg1.value
  rule.arg2 = pendingArg2.value
  rule.useRegex = pendingRegex.value
  rule.caseInsensitive = pendingCaseIns.value
  src.process.push(rule)
  // 参数重置（类型保留，连续添加同类规则更顺手）
  pendingArg1.value = ''
  pendingArg2.value = ''
  pendingJs.value = ''
}

/** 一条规则的列表摘要（类型名 + 关键参数） */
function procSummary(p: PayloadProcessor): string {
  const name = t('Brute.Proc.' + p.kind)
  switch (p.kind) {
    case 'prefix': return `${name} +${p.arg1}`
    case 'suffix': return `${name} ${p.arg1}+`
    case 'replace': return `${name}: ${p.arg1} → ${p.arg2}${p.useRegex ? ' (re)' : ''}`
    case 'js': return `${name}: ${(p.arg1 || '').slice(0, 24)}`
    default: return name
  }
}

function moveRule(index: number, delta: number) {
  const src = activeSrc.value
  if (!src) return
  const to = index + delta
  if (to < 0 || to >= src.process.length) return
  const [item] = src.process.splice(index, 1)
  src.process.splice(to, 0, item)
}

function removeRule(index: number) {
  const src = activeSrc.value
  if (!src) return
  src.process.splice(index, 1)
}

// ───────────────────────── 规则列表右键菜单（删除 / 清空全部） ─────────────────────────

const procCtx = reactive({ show: false, x: 0, y: 0, index: -1 })

function openProcCtx(e: MouseEvent, index: number) {
  procCtx.index = index
  procCtx.x = Math.min(e.clientX, window.innerWidth - 160)
  procCtx.y = Math.min(e.clientY, window.innerHeight - 100)
  procCtx.show = true
}

function closeProcCtx() {
  if (procCtx.show) procCtx.show = false
}

function ctxDeleteRule() {
  const i = procCtx.index
  closeProcCtx()
  if (i >= 0) removeRule(i)
}

function ctxClearRules() {
  const src = activeSrc.value
  closeProcCtx()
  if (src) src.process.splice(0)
}

// ───────────────────────── 执行JS 试跑（Run_JS_Test） ─────────────────────────

const jsTestOut = ref('')
const jsTestErr = ref('')

/** 用该变量的第一条原始载荷试跑当前 JS（只跑这一条规则，方便调试） */
async function runJsTest() {
  jsTestOut.value = ''
  jsTestErr.value = ''
  const src = activeSrc.value
  if (!src) return
  const first = generateFromSource(src)[0] ?? ''
  try {
    const rule = defaultProcessor('js')
    rule.arg1 = pendingJs.value
    const out = await applyProcessor(first, rule)
    jsTestOut.value = out
  } catch (e: any) {
    jsTestErr.value = e?.message || String(e)
  }
}

// ───────────────────────── 预览（原始 → 处理后） ─────────────────────────

const previews = reactive<Record<string, { raw: string[]; final: string[]; error: string }>>({})
let previewTimer: any = 0

const activePreview = computed(() => (activeSrc.value ? previews[activeSrc.value.id] : null))

/**
 * 「处理后」预览的展示值：勾了 JSON 转义时再叠一道转义 —— 与真正下发/渲染用的载荷同口径，
 * 用户能在这里直接看到引号被转义成什么样子，不用等跑完爆破去结果里翻。
 * 刻意不改 previewPayloads：预览按**载荷源**算，而转义按**变量**算
 * （同一个源可被多个变量绑定，各变量在报文里的位置不同），两个职责不能混。
 */
const previewFinal = computed(() => {
  const p = activePreview.value
  if (!p) return []
  return jsonEscapeOn.value ? p.final.map((v) => jsonEscapeValue(v)) : p.final
})

async function refreshPreviews() {
  for (const src of props.sources) {
    try {
      previews[src.id] = await previewPayloads(src, 5)
    } catch (e: any) {
      previews[src.id] = { raw: [], final: [], error: e?.message || String(e) }
    }
  }
  // 按分隔符拆分：按列预览（先拆分再走处理链，与真正发包的口径一致）
  if (props.split && activeSrc.value) {
    try {
      splitPrev.value = await previewSplitPayloads(activeSrc.value, props.variableNames.length, props.splitDelimiter || ':', 5)
    } catch (e: any) {
      splitPrev.value = { cols: [], final: [], error: e?.message || String(e) }
    }
  } else {
    splitPrev.value = null
  }
}

const splitPrev = ref<{ cols: string[][]; final: string[][]; error: string } | null>(null)

/** 分列「处理后」预览的各列展示：按**变量**叠加 JSON 转义（同一份字典拆出来的各段落在报文里的位置不同） */
const splitEscapes = computed(() => props.variableNames.map((name) => (v: string) => (props.jsonVars[name] ? jsonEscapeValue(v) : v)))

function schedulePreviews() {
  if (previewTimer) clearTimeout(previewTimer)
  previewTimer = setTimeout(() => { void refreshPreviews() }, 250)
}

watch(
  () => JSON.stringify(props.sources),
  () => schedulePreviews(),
  { immediate: false },
)

// 拆分模式相关的输入变了（模式切换 / 分隔符 / 变量增减 / 某变量的 JSON 转义）→ 分列预览重算
watch(
  () => [props.split, props.splitSourceId, props.splitDelimiter, props.variableNames.join('\u0000'), JSON.stringify(props.jsonVars)] as const,
  () => schedulePreviews(),
)

onMounted(() => { void refreshPreviews() })
</script>

<style src="@/components/css/BruteForce/BrutePayloadTab.css" scoped></style>
<style src="@/components/css/BruteForce/BruteSwitch.css" scoped></style>
