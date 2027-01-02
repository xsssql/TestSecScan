/**
 * 版本号治理护栏（2026-09-25）
 *
 * 由来（真实缺陷）：自动升级用「本端版本 vs 清单里的目标版本」判断是否需要升级
 * （见 TestSecVulnService/internal/upgrade/semver.go 与 shared/semver-vectors.json）。
 * 版本号本身不可信时，"要不要升级"这个问题的**输入**就是错的，而且两边日志各自看起来都正常。
 * 落地升级功能时核验出的三处矛盾：
 *   ① GUI：`appVersions.ts` 展示 1.0.0 / `main.ts` 注册 1.0.1 / `package.json` 1.0.0；
 *   ② AiAgent：注册上报 1.0.0（aiFun/Register.go）与心跳上报 0.1.0-p4（aiAgent/heartbeat.go）互相矛盾；
 *   ③ 控制器：**没有任何产品版本号**（`api/apiInit.go` 的 2.0.0 只是 API 服务版本）。
 *
 * 本文件把治理结果钉住（源码级静态检查，不需要跑起各端）：
 *   A. 三端各自的版本是**唯一来源 + 可被 -ldflags 注入**（必须是 `var`，const 无法被 -X 覆盖）；
 *   B. 四端默认版本号口径一致（由 build-release.bat 用同一个 VERSION 注入）；
 *   C. AiAgent 的两个上报点都引用唯一来源，不再就地硬编码。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { parseVersion } from '../electron/eleMain/update/semver.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const pkg = JSON.parse(read('../package.json'));
const ctlVersionGo = read('../../TestSecController/common/Version.go');
const scanVersionGo = read('../../TestSecScanClient/scanFun/Init.go');
const aiVersionGo = read('../../TestSecScanAiAgent/confType/Version.go');
const aiRegisterGo = read('../../TestSecScanAiAgent/aiFun/Register.go');
const aiHeartbeatGo = read('../../TestSecScanAiAgent/aiAgent/heartbeat.go');
const buildReleaseBat = existsSync(p('../../build-release.bat')) ? read('../../build-release.bat') : '';

/** 从 Go 源码里抓 `var X = "值"`（同时能判定是否为 var —— const 无法被 -ldflags 注入） */
function goVersionVar(src: string, name: string): { kind: string; value: string } {
  const m = src.match(new RegExp(`^\\s*(const|var)\\s+${name}\\s*=\\s*"([^"]*)"`, 'm'));
  assert.ok(m, `未找到 ${name} 的包级声明`);
  return { kind: m![1], value: m![2] };
}

// ───────────────── A. 必须是 var（可被 -ldflags 注入） ─────────────────

test('三端版本变量必须是 var：const 无法被 -ldflags -X 覆盖（发版就退化成改代码）', () => {
  const cases: Array<[string, string, string]> = [
    ['控制器', 'TestSecController/common/Version.go', 'ProductVersion'],
    ['扫描节点', 'TestSecScanClient/scanFun/Init.go', 'NodeVersion'],
    ['AiAgent', 'TestSecScanAiAgent/confType/Version.go', 'Version'],
  ];
  const sources: Record<string, string> = {
    'TestSecController/common/Version.go': ctlVersionGo,
    'TestSecScanClient/scanFun/Init.go': scanVersionGo,
    'TestSecScanAiAgent/confType/Version.go': aiVersionGo,
  };
  for (const [label, file, name] of cases) {
    const { kind } = goVersionVar(sources[file], name);
    assert.equal(
      kind, 'var',
      `${label}的 ${name} 是 ${kind}，必须是 var —— 否则 build-release.bat 的 -ldflags 注入无效`,
    );
  }
});

// ───────────────── B. 四端默认版本口径一致 ─────────────────

test('四端默认版本号一致（发布脚本用同一个 VERSION 注入，默认值也不该漂移）', () => {
  const versions = {
    gui: pkg.version,
    controller: goVersionVar(ctlVersionGo, 'ProductVersion').value,
    scanner: goVersionVar(scanVersionGo, 'NodeVersion').value,
    aiagent: goVersionVar(aiVersionGo, 'Version').value,
  };
  const uniq = [...new Set(Object.values(versions))];
  assert.equal(
    uniq.length, 1,
    `四端版本号不一致：${JSON.stringify(versions)}。统一发版时它们必须相同，否则清单匹配不上目标端`,
  );
  // 版本必须能被两端共用的比较器解析（否则"是否需要升级"无从判断）
  assert.ok(parseVersion(uniq[0]) !== null, `默认版本 ${uniq[0]} 必须可被语义化版本比较器解析`);
  assert.match(uniq[0], /^\d+\.\d+\.\d+$/, '默认版本应为纯 x.y.z（预发布号只在发布时出现）');
});

test('构建矩阵的 -X 注入路径与各模块 go.mod 的 module 名一致（写错时 -X 静默失效，发版带的是默认版本）', () => {
  // 2027-01-02：此前这里核对的是一张写死的路径表，而三个模块在 2026-12-07 已改名为
  // github.com/TestSecController / github.com/TestSecScanClient / github.com/AiAgent——表和矩阵一起
  // 留在旧名上，护栏恒绿、注入实际失效。改为**从 go.mod 读 module 名**再拼变量路径，改名即红。
  const matrix = read('../../TestSecBuild/matrix.go');
  // [模块目录, 包路径, 变量名] → 期望的 -X 路径 = <module 名>/<包路径>.<变量名>
  const expects: Array<[string, string, string]> = [
    ['TestSecController', 'common', 'ProductVersion'],
    ['TestSecScanClient', 'scanFun', 'NodeVersion'],
    ['TestSecScanAiAgent', 'confType', 'Version'],
  ];
  for (const [mod, pkg, symbol] of expects) {
    const goMod = read(`../../${mod}/go.mod`);
    const m = goMod.match(/^module\s+(\S+)/m);
    assert.ok(m, `${mod}/go.mod 缺 module 声明`);
    const full = `${m![1]}/${pkg}.${symbol}`;
    assert.ok(matrix.includes(`"${full}"`), `TestSecBuild 构建矩阵的 -X 路径应为 ${full}（与 ${mod}/go.mod 的 module 名不一致则注入静默失效）`);
  }
  // 被注入的变量在三端源码里必须真实存在且是包级 var
  const decls: Array<[string, string, string]> = [
    ['TestSecController', ctlVersionGo, 'ProductVersion'],
    ['TestSecScanClient', scanVersionGo, 'NodeVersion'],
    ['TestSecScanAiAgent', aiVersionGo, 'Version'],
  ];
  for (const [name, src, sym] of decls) {
    assert.equal(goVersionVar(src, sym).kind, 'var', `${name} 的 ${sym} 必须是 var（-X 只能覆盖 var）`);
  }
});

test('发布脚本把同一个 VERSION 交给构建矩阵（build-release.bat 存在时）', (t) => {
  // 2026-10-13 修正：注入实现已从 `build-release.bat` 内联改为「bat 只传版本号 → TestSecBuild 矩阵执行」。
  // 2027-01-02：该 bat 不在仓库里（从未被跟踪，本机也没有），顶层 read 直接 ENOENT 让整个文件红；
  // 改为存在才校验，缺失明确跳过——构建入口现在是直接 go run ./TestSecBuild --version X.Y.Z。
  if (!buildReleaseBat) {
    t.skip('仓库无 build-release.bat（构建入口已是 TestSecBuild），跳过脚本核对');
    return;
  }
  assert.ok(
    /go run \.\/TestSecBuild --version %VERSION%/.test(buildReleaseBat),
    'build-release.bat 必须把 VERSION 交给 TestSecBuild 构建矩阵（不得再各自内联注入）',
  );
  // GUI 版本走 package.json（electron-builder 打进 app.getVersion()），脚本里必须做一致性校验
  assert.ok(/--version %VERSION%/.test(buildReleaseBat), '免安装版打包必须传入 VERSION（否则 zip 里的 install.json 版本不对）');
});

// ───────────────── C. AiAgent 两个上报点引用唯一来源 ─────────────────

test('AiAgent 的注册与心跳上报都引用唯一来源（不再各写各的版本号）', () => {
  assert.ok(
    /var\s+AgentVersion\s*=\s*conf\.Version/.test(aiRegisterGo),
    'aiFun/Register.go 的 AgentVersion 应引用 conf.Version（此前硬编码 1.0.0）',
  );
  assert.ok(
    /var\s+agentVersion\s*=\s*conf\.Version/.test(aiHeartbeatGo),
    'aiAgent/heartbeat.go 的 agentVersion 应引用 conf.Version（此前硬编码 0.1.0-p4）',
  );
  // 硬编码的旧值必须彻底消失（只查**赋值形态**：注释里回顾旧值是有意保留的说明，不算问题）
  assert.ok(
    !/AgentVersion\s*=\s*"1\.0\.0"/.test(aiRegisterGo),
    '注册侧不应再硬编码 1.0.0',
  );
  assert.ok(
    !/agentVersion\s*=\s*"0\.1\.0-p4"/.test(aiHeartbeatGo),
    '心跳侧不应再硬编码 0.1.0-p4',
  );
});

test('控制器日志里的版本走语言包键（不得内联文案，否则英文模式下日志仍是中文）', () => {
  const ctlMain = read('../../TestSecController/cmd/TestSecController/TestSecController.go');
  assert.ok(
    /LogDebugKey\(common\.LogEntry\{LangKey: "Ctl\.Log\.Main-01"\}/.test(ctlMain),
    '控制器启动日志必须用 LogDebugKey + Ctl.Log.Main-01 键',
  );
  // 语言包两文件都要有同一个键（AGENTS.md 四端语言包约定）
  const cn = JSON.parse(read('../../TestSecController/CtlConfig/cn-ctl.json'));
  const en = JSON.parse(read('../../TestSecController/CtlConfig/en-ctl.json'));
  assert.ok(cn?.Ctl?.Log?.['Main-01'], 'cn-ctl.json 缺少 Ctl.Log.Main-01');
  assert.ok(en?.Ctl?.Log?.['Main-01'], 'en-ctl.json 缺少 Ctl.Log.Main-01');
  assert.ok(
    !/[\u4e00-\u9fa5]/.test(String(en.Ctl.Log['Main-01'])),
    '英文包里不得残留中文',
  );
  // 占位符序列必须一致（%s 数量与顺序），否则参数串位
  const ph = (s: string): string => (String(s).match(/%[sdv]/g) || []).join(',');
  assert.equal(ph(cn.Ctl.Log['Main-01']), ph(en.Ctl.Log['Main-01']), '中英占位符序列必须一致');
});
