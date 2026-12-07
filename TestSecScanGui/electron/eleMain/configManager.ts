/**
 * 文件路径 ./eleMain/configManager.ts
 * 配置管理模块
 */

const { app }: typeof import('electron') = require('electron');
const fs: typeof import('fs') = require('fs');
const path: typeof import('path') = require('path');
const YAML: any = require('yaml');
const {
  bundledLanguagePackPaths: bundledLanguagePackPathsOf,
  decideLanguagePack,
} = require('./langPackLocate');
const { ensurePackWithIO } = require('./langPack');
const { BUNDLED_PACKS } = require('./bundledPacks');
const { setYamlPath } = require('./yamlPathSet');
const { loadYamlDocument, writeYamlDocumentAtomic } = require('./yamlDocIo');


global.getRootPath = "";// 程序根目录
global.configPathYaml = "";// yaml配置文件
global.configPathJson = "";// json配置文件
global.languagePath = "";// 当前语言文件路径 (中英文)

let languageConfig: any = {};
let currentLanguageCode: string = "cn"; // 默认中文

//初始化应用根目录并更新全局变量
function setRootPath(appRoootPath: string): void {
  global.getRootPath = appRoootPath;
  global.configPathYaml = path.join(appRoootPath, 'GuiConfig', 'config.yaml');
  global.configPathJson = path.join(appRoootPath, 'GuiConfig', 'config.json');
  global.languagePath = path.join(appRoootPath, "GuiConfig", "language", `cn.json`);//先默认为中文
/*  const yamlDir: string = path.join(global.getRootPath, "poc", "yaml");

  if (!fs.existsSync(yamlDir)) {
    fs.mkdirSync(yamlDir, { recursive: true });
  }*/

/*  const goDir: string = path.join(global.getRootPath, "poc", "go");
  if (!fs.existsSync(goDir)) {
    fs.mkdirSync(goDir, { recursive: true });
  }*/

}

// 更新或添加配置项的函数
function updateConfig(keyPath: string, value: any): void {
  try {
    let config: any = {};
    if (fs.existsSync(global.configPathJson)) {
      const data: string = fs.readFileSync(global.configPathJson, 'utf-8');
      config = JSON.parse(data);
    }
    setNestedProperty(config, keyPath.split('.'), value);
    fs.writeFileSync(global.configPathJson, JSON.stringify(config, null, 2), 'utf-8');
    console.log(`配置已更新: ${keyPath} = ${value}`);
  } catch (error) {
    console.error('更新配置文件时出错:', error);
  }
}

// 辅助函数，用于递归设置或添加嵌套属性
function setNestedProperty(obj: any, keys: string[], value: any): void {
  let current: any = obj;
  for (let i: number = 0; i < keys.length - 1; i++) {
    const key: string = keys[i];
    if (!(key in current)) current[key] = {};
    current = current[key];
  }
  current[keys[keys.length - 1]] = value;
}

// 读取配置项的函数，如果不存在则返回 默认值
function getConfig(keyPath: string, defaultValue: any): any {
  try {
    if (!fs.existsSync(global.configPathJson)) {
      console.error('配置文件不存在'  + global.configPathJson);
      return defaultValue;
    }
    const data: string = fs.readFileSync(global.configPathJson, 'utf-8');
    const config: any = JSON.parse(data);
    const value: any = getNestedProperty(config, keyPath.split('.'));
    return value !== undefined && value !== null ? value : defaultValue;
  } catch (error) {
    console.error('读取配置文件时出错:', error);
    return defaultValue;
  }
}

// 辅助函数，用于递归获取嵌套属性
function getNestedProperty(obj: any, keys: string[]): any {
  let current: any = obj;
  for (const key of keys) {
    if (!(key in current)) {
      console.warn(`配置项 "${key}" 不存在` );
      return null;
    }
    current = current[key];
  }
  return current;
}

// 获取当前语言
function getCurrentLanguageCode(): string {
  return currentLanguageCode;
}

// 包内语言包候选路径（打包态 = electron-builder extraResources 的落点）
// 落点决策在 langPackLocate.ts（纯模块，可用纯 Node 单测钉死），这里只提供 IO。
function bundledLanguagePackPaths(languageCode: string): string[] {
  let res: string | undefined;
  try {
    res = process.resourcesPath;
  } catch {
    res = undefined; // 未打包态可能没有该属性
  }
  return bundledLanguagePackPathsOf(global.getRootPath, res, languageCode).map((p) => path.normalize(p));
}

// 包内候选里第一个"读得到且是合法 JSON"的路径（没有则 undefined）
function firstUsableBundledPack(languageCode: string): string | undefined {
  for (const src of bundledLanguagePackPaths(languageCode)) {
    try {
      JSON.parse(fs.readFileSync(src, 'utf-8'));
      return src;
    } catch {
      // 试下一个候选
    }
  }
  return undefined;
}

// 确保安装根下有语言包工作副本，返回其路径与**应当用于渲染的语言树**（tree 为 null 时由
// loadLanguage 继续走读盘/包内兜底）
//
// 为什么需要（2026-10-04 真机联调实测）：electron-builder 的 extraResources 把 GuiConfig
// 打到 `<安装根>/resources/GuiConfig/`，而本模块读的是 `<安装根>/GuiConfig/language/*.json`
// —— 两处不是同一个目录，也没有任何"从 resources 拷到安装根"的步骤。后果：
//   ① 首启必然报 `Error loading language file (cn): ENOENT`；
//   ② 主进程 i18n 退化成"运行时碎片"（实测安装根 cn.json 只有 35 个键，真包 4356 个）；
//   ③ en 包永远不会存在，而 loadLanguage 的兜底是"非 cn 失败退回 cn"
//      → 主进程切英文静默失效，且 saveMissingKey 会把**中文默认值写进 en.json**。
// 思路与三端"释放到 Root"一致：安装根放可写工作副本，包内是权威来源。
//
// 2026-11-07 修复（用户报障：切英文后左侧树/新建任务顶部Tab仍是中文）：
// 此前主进程只在磁盘文件**缺失**时释放内嵌包，从不合并新版本——已装机的旧版工作副本
// （无 `GuiHtml.Tree.*` 等键）永远缺新键，主进程 `t()` 全部回落到调用方传入的中文兜底；
// 而渲染层走 i18nMain 的 `i18n:ensure` merge 路径是正常的，形成"界面一半翻了一半没翻"。
// 现在内置语言（cn/en）走与渲染层**同一套**就绪规则（langPack.ensurePackWithIO）：
// 文件缺失写出内嵌包 / 版本落后合并回写（磁盘值优先，用户改动保留）/ 版本一致不写。
// 合并视图即使写盘失败（只读安装）也直接返回，主进程渲染不受磁盘落后影响。
function ensureLanguagePack(languageCode: string): { path: string; tree: any | null } {
  const rootPath = path.join(global.getRootPath, 'GuiConfig', 'language', `${languageCode}.json`);
  let hasRoot = false;
  try {
    hasRoot = fs.existsSync(rootPath) && fs.statSync(rootPath).size > 0;
  } catch {
    hasRoot = false;
  }

  const bundled: unknown = BUNDLED_PACKS[languageCode];
  if (bundled) {
    let disk: unknown = null;
    let broken = false;
    if (hasRoot) {
      try {
        disk = JSON.parse(fs.readFileSync(rootPath, 'utf-8'));
      } catch {
        broken = true; // 文件在但 JSON 坏损（用户手改最常见）
      }
    }
    if (broken) {
      // 磁盘坏损：绝不能走 written/merged 把用户文件覆盖掉（与 i18nMain 3.995 同规则），
      // 直接用内嵌包渲染；用户修好 JSON 保存后重启即恢复自己的修改。
      console.warn(`[i18n] 语言文件 JSON 解析失败（${languageCode}.json）—— 不覆盖用户文件，本次用内嵌包渲染`);
      return { path: rootPath, tree: bundled };
    }
    const { action, tree, wrote } = ensurePackWithIO(languageCode, bundled, {
      read: () => disk,
      write: (_c: string, t: unknown): boolean => {
        try {
          fs.mkdirSync(path.dirname(rootPath), { recursive: true });
          fs.writeFileSync(rootPath, JSON.stringify(t, null, 2) + '\n', 'utf-8');
          return true;
        } catch {
          return false; // 安装根只读（Program Files / macOS .app）：内存合并视图仍可用
        }
      },
    });
    if (action === 'written' || action === 'merged') {
      if (wrote) {
        console.log(`[i18n] 主进程语言包已就绪：${languageCode}.json（动作=${action}）`);
      } else {
        console.warn(`[i18n] 主进程语言包未写盘（动作=${action}）: ${rootPath} —— 已改用内存合并视图`);
      }
    }
    return { path: rootPath, tree };
  }

  // 非内置语言（用户自己放的 ja.json 等）：维持原行为——缺失时尝试从包内资源释放一份，程序不碰已有文件
  const bundledRes = hasRoot ? undefined : firstUsableBundledPack(languageCode);
  const decision = decideLanguagePack(global.getRootPath, languageCode, hasRoot, bundledRes);
  if (decision.releaseFrom) {
    try {
      const data: string = fs.readFileSync(decision.releaseFrom, 'utf-8');
      fs.mkdirSync(path.dirname(decision.path), { recursive: true });
      fs.writeFileSync(decision.path, data, 'utf-8');
      console.log(`[i18n] 已从包内释放语言包: ${decision.releaseFrom} -> ${decision.path}`);
    } catch {
      // 安装根只读（Program Files / macOS .app）：拷不进去，由 loadLanguage 的直读兜底处理
    }
  }
  return { path: decision.path, tree: null };
}

// 根据语言代码加载语言包
function loadLanguage(languageCode: string, fallback: boolean = true): any {
  const ensured = ensureLanguagePack(languageCode);
  global.languagePath = ensured.path;
  if (ensured.tree) {
    return ensured.tree; // 内置语言：就绪逻辑给出的树（skipped=磁盘 / merged=合并 / written=内嵌）
  }
  try {
    const data: string = fs.readFileSync(global.languagePath, 'utf-8');
    return JSON.parse(data);
  } catch (error) {
    console.error(`Error loading language file (${languageCode}):`, error);
    // 安装根只读（Program Files / macOS .app）时上面拷不进去：直接从包内读，
    // 此时 languagePath 指向包内文件（saveMissingKey 回写失败由它自己吞掉，不产生碎片污染）
    for (const src of bundledLanguagePackPaths(languageCode)) {
      try {
        const parsed = JSON.parse(fs.readFileSync(src, 'utf-8'));
        global.languagePath = src;
        return parsed;
      } catch {
        // 试下一个候选
      }
    }
    if (fallback && languageCode !== 'cn') {
      // 只尝试 fallback 一次
      return loadLanguage('cn', false);
    } else {
      // 最后无法加载语言包，返回空对象，避免栈溢出
      return {};
    }
  }
}

//语言包加载
function setLanguageConfig(config: any, langCode: string): void {
  languageConfig = config;
  currentLanguageCode = langCode;
  global.languagePath = path.join(global.getRootPath, "GuiConfig", "language", `${langCode}.json`);

}

/** 统计语言包里的字符串叶子数（与 langPack.flattenLeafKeys 同口径） */
function countLeafKeys(o: any): number {
  let n: number = 0;
  for (const k of Object.keys(o || {})) {
    const v: any = o[k];
    if (v && typeof v === "object" && !Array.isArray(v)) n += countLeafKeys(v);
    else if (typeof v === "string") n++;
  }
  return n;
}

/**
 * 是否允许把**内存里的整份语言包**回写到磁盘。
 *
 * 为什么必须有这道闸（2026-10-11 实测事故，代价 = 整份语言包）：
 * `saveMissingKey` 的本意是"缺键时把兜底值补进语言文件"，但它写出去的
 * `JSON.stringify(languageConfig)` 是**整份内存包**，不是"只补那一个键"。
 * 于是当 `loadLanguage` 失败（文件被改坏/读不动）时：
 *   languageConfig = {} → 主进程 buildMenu()/托盘/关于 里的 `t(键, 中文兜底)`
 *   一个个把兜底值塞进去 → 第一次回写就把磁盘上数千键的完整语言包**覆盖成几十键**，
 *   而且**全程没有任何报错**。实测 cn.json 从 4908 键被写成 31 键。
 *
 * 判据用"叶子数对比"而不是加一个加载失败标记：它同时挡住"部分包被 setLanguageConfig 塞进来"
 * 的同类情形，而且**磁盘文件解析失败时一律不覆盖**——坏文件里通常还有可用内容，
 * 界面已有内嵌语言包兜底，保住文件才有得救（本次事故若命中该分支，4908 键可原样保留）。
 */
function canRewriteLanguageFile(): boolean {
  try {
    if (!global.languagePath) return false;
    if (!fs.existsSync(global.languagePath)) return true; // 文件不存在：补键即创建，属预期行为
    const disk: any = JSON.parse(fs.readFileSync(global.languagePath, "utf-8"));
    const diskN: number = countLeafKeys(disk);
    const memN: number = countLeafKeys(languageConfig);
    if (diskN > 0 && memN * 2 < diskN) {
      console.warn(
        `[i18n] 内存语言包仅 ${memN} 键、磁盘包 ${diskN} 键，判定为"加载失败后堆出来的兜底包"，已跳过回写: ${global.languagePath}`
      );
      return false;
    }
    return true;
  } catch (err: any) {
    console.warn(`[i18n] 语言文件无法读取，已跳过回写（不覆盖可能仍可修复的文件）: ${global.languagePath}`, err?.message || err);
    return false;
  }
}

// 保存缺失的翻译项
function saveMissingKey(pathStr: string, fallback: string): void {
  try {
    const keys: string[] = pathStr.split(".");
    let obj: any = languageConfig;
    for (let i: number = 0; i < keys.length - 1; i++) {
      if (!obj[keys[i]]) obj[keys[i]] = {};
      obj = obj[keys[i]];
    }
    const lastKey: string = keys[keys.length - 1];

    if (!obj[lastKey]) {
      obj[lastKey] = fallback;

      // ★ 回写前必须过闸：这道闸挡的是"用内存里的假包覆盖磁盘真包"（见 canRewriteLanguageFile 注释）
      if (!canRewriteLanguageFile()) return;

      const dir: string = path.dirname(global.languagePath);
      console.log("[i18n] languagePath =", global.languagePath);
      console.log("[i18n] dir =", dir);

      if (!fs.existsSync(dir)) {
        fs.mkdirSync(dir, { recursive: true });
        console.log(`[i18n] Created missing directory: ${dir}`);
      }

      fs.writeFileSync(global.languagePath, JSON.stringify(languageConfig, null, 2), "utf-8");
      console.log(`[i18n] Added missing key ${pathStr} -> ${fallback}`);
      console.log(`[i18n] Language file written to: ${global.languagePath}`);
    }
  } catch (err: any) {
    console.error("[i18n] saveMissingKey error:", err);
  }
}

// 翻译函数
function t(pathStr: string, fallback: string = ""): string {
  try {
    const keys: string[] = pathStr.split(".");
    let value: any = languageConfig;
    for (const key of keys) {
      value = value?.[key];
      if (value === undefined || value === null) {
        saveMissingKey(pathStr, fallback);
        return fallback;
      }
    }
    return value;
  } catch {
    saveMissingKey(pathStr, fallback);
    return fallback;
  }
}

// 读取Yaml配置（**不写默认值**）：键不存在返回 undefined。
// 与 getYaml 的区别：getYaml 会把缺失的键按默认值写回文件，故"键是否存在"这类判断必须用本函数，
// 否则一读就把键写出来了（首次启动识别系统语言就依赖"languageDetected 是否存在"）。
function getYamlRaw(keyPath: string): any {
  try {
    if (!fs.existsSync(global.configPathYaml)) return undefined;
    const { doc }: any = loadYamlDocument(global.configPathYaml);
    return doc.getIn(keyPath.split("."));
  } catch (err) {
    console.error("读取Yaml配置失败:", global.configPathYaml, err);
    return undefined;
  }
}

// 读取Yaml配置
function getYaml(keyPath: string, defaultValue: any): any {
  try {
    const { doc }: any = loadYamlDocument(global.configPathYaml);

    const keys = keyPath.split(".");

    let value = doc.getIn(keys);

    if (value === undefined) {
      // 走 setYamlPath（容错）：路径中间节点若是标量（典型：打包产物里的 `legal: null`），
      // 直接 setIn 会抛 `Expected YAML collection at legal. Remaining path: agreedVersion`
      // （实机日志实测）→ 默认值写不进去、每次启动都重新走一遍这条失败路径。
      setYamlPath(doc, keyPath, defaultValue);

      writeYamlDocumentAtomic(global.configPathYaml, doc);

      return defaultValue;
    }

    return value;
  } catch (err) {
    console.error("读取Yaml配置失败:", global.configPathYaml, err);
    return defaultValue;
  }
}

function getYamlA(keyPath: string, defaultValue: any): any {
  try {
    const { doc }: any = loadYamlDocument(global.configPathYaml);
    let needWriteDefault: boolean = false;

    const keys: string[] = keyPath.split('.');
    let node: any = doc.contents;

    for (let i: number = 0; i < keys.length; i++) {
      const key: string = keys[i];
      if (!node || typeof node.has !== 'function') return defaultValue;
      if (i === keys.length - 1) {
        if (!node.has(key)) {
          node.set(key, defaultValue);
          needWriteDefault = true;
        }
        if (needWriteDefault) {
          writeYamlDocumentAtomic(global.configPathYaml, doc);
        }
        return node.get(key);
      } else {
        if (!node.has(key)) {
          node.set(key, new YAML.YAMLMap());
          needWriteDefault = true;
        }
        node = node.get(key);
      }
    }

    return defaultValue;
  } catch (error) {
    console.error('读取Yaml配置失败:',global.configPathYaml, error);
    return defaultValue;
  }
}

// 写Yaml配置
function setYaml(keyPath: string, value: any): void {
  try {
    const { doc }: any = loadYamlDocument(global.configPathYaml);

    // 走 setYamlPath（容错）：路径中间节点若是标量（典型：打包产物里的 `legal: null`），
    // 直接 setIn 会抛 `Expected YAML collection at legal`，这类键就永远写不进去
    //（实机：同意记录 config.legal.agreedVersion 写失败 → 每次启动重新弹同意层）。
    setYamlPath(doc, keyPath, value);

    writeYamlDocumentAtomic(global.configPathYaml, doc);
  } catch (err) {
    console.error("写Yaml配置失败:", err);
  }
}

function setYamlA(keyPath: string, value: any): void {
  try {
    const { doc }: any = loadYamlDocument(global.configPathYaml);

    // 与 setYaml 同一套容错实现（`node.get(key)` 拿到标量时 `node.set` 会直接抛，见 yamlPathSet.ts）
    setYamlPath(doc, keyPath, value);

    writeYamlDocumentAtomic(global.configPathYaml, doc);
  } catch (error) {
    console.error(`写入Yaml配置失败: ${global.configPathYaml}   ${error}`);
  }
}

// 导出函数
export {
  updateConfig,
  setRootPath,
  getConfig,
  loadLanguage,
  setLanguageConfig,
  t,
  getCurrentLanguageCode,
  getYaml,
  getYamlRaw,
  setYaml
};

