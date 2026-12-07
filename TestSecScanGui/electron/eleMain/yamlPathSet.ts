/**
 * eleMain/yamlPathSet.ts —— YAML 文档按点分路径写值（含"中间节点是标量/null"的容错）
 *
 * ## 背景（2026-10-04 真机联调抓到的真实 bug）
 *
 * 打包产物里的 `GuiConfig/config.yaml` 带着 `config.legal: null`，于是渲染层保存同意记录时：
 *
 *     [ERROR] 读取Yaml配置失败: Expected YAML collection at legal. Remaining path: agreedVersion
 *     Error: Expected YAML collection at legal. Remaining path: agreedVersion
 *         at YAMLMap.setIn (...)
 *
 * `doc.setIn(['config','legal','agreedVersion'], v)` 在**中间节点是标量**（`null` 就是一个标量）时
 * 直接抛错，该键永远写不进去 —— 表现为**每次启动都重新弹同意层**，而外层 catch 只留一行 ERROR。
 *
 * ## 修法
 *
 * 写值前把路径上"存在但**不是集合**"的中间节点删掉，让 `setIn` 自己重建集合。
 * 只动"标量挡路"的那一段，路径上已有的 map/seq 一律保留（不会丢已有配置）。
 *
 * 本模块**刻意不 import electron**：纯 Node 可单测（`tests/yamlPathSet.test.ts`）。
 */
import * as YAML from 'yaml';

/** 把点分路径写进 YAML 文档（就地修改并返回同一个 doc）。 */
export function setYamlPath(doc: any, keyPath: string, value: unknown): any {
    const keys = String(keyPath ?? '')
        .split('.')
        .filter((k) => k !== '');
    if (keys.length === 0 || !doc || typeof doc.setIn !== 'function') return doc;

    // 逐级检查中间节点：存在但不是集合（null / 字符串 / 数字 / 布尔）→ 删掉让 setIn 重建
    for (let i = 1; i < keys.length; i++) {
        const path = keys.slice(0, i);
        const node = doc.getIn(path, true); // keepScalar=true：标量以 Scalar 节点返回
        if (node === undefined || node === null) continue;
        if (!YAML.isCollection(node)) {
            if (typeof doc.deleteIn === 'function') doc.deleteIn(path);
        }
    }
    doc.setIn(keys, value);
    return doc;
}
