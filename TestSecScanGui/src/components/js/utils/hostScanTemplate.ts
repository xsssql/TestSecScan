/**
 * hostScanTemplate.ts —— 主机扫描模板共享工具（2026-10-25，见 CLAUDE.md 3.813）
 *
 * 服务两个消费方：
 *   1. 主机扫描面板（NewHostScanPanel.vue）：模板配置/模板列表/默认模板偏好；
 *   2. 新建 Web 任务高级设置（TaskSettings4Tab.vue）：「主机扫描」开关勾选时
 *      用「模板列表」的默认模板展开生成 HostScanConf（混合任务形态，
 *      ScanCategory=web 且 HostScanConf 带值 = Web 扫描完成后附带主机扫描）。
 *
 * 默认模板是 GUI 本地偏好（localStorage，同源共享），控制器不感知——
 * 任务保存时由 GUI 展开为生效配置，控制器只做钳制兜底（api-hostScan.go）。
 */

import type { HostScanConf, HostScanTemplate } from '@/components/type/WebTaskType'

/** 默认模板的 localStorage 键（主机面板与新建 Web 任务共享同一偏好） */
export const HOST_SCAN_DEFAULT_TPL_STORE_KEY = 'hostScanDefaultTplId'

/**
 * 显式"取消默认"的哨兵值（2026-10-28）。
 * 必须与"从未设置过"区分开：从未设置 = 首装，按用户要求自动落 TOP1000 内置模板为默认；
 * 用户主动取消默认 = 写哨兵，此时不得再自动兜底，否则"取消默认"永远取消不掉。
 */
export const HOST_SCAN_DEFAULT_TPL_NONE = '__none__'

/** 默认模板变更事件（主机扫描面板写偏好 → 新建 Web 任务开关即时读；两组件都是 v-show 常驻挂载） */
export const HOST_SCAN_DEFAULT_TPL_CHANGED_EVENT = 'host-scan-default-tpl-changed'

/** 端口预设：TOP1000（首装默认模板使用的预设，与控制器/节点常量 top1000 同值） */
export const HOST_PORT_PRESET_TOP1000 = 'top1000'

/** 是否设置过默认模板偏好（含用户显式取消；用于区分首装自动兜底） */
export function hasDefaultHostTplPref(): boolean {
    try { return localStorage.getItem(HOST_SCAN_DEFAULT_TPL_STORE_KEY) !== null } catch { return false }
}

export function readDefaultHostTplId(): string {
    try {
        const v = localStorage.getItem(HOST_SCAN_DEFAULT_TPL_STORE_KEY) || ''
        return v === HOST_SCAN_DEFAULT_TPL_NONE ? '' : v
    } catch { return '' }
}

export function writeDefaultHostTplId(id: string): void {
    try {
        // 空 = 用户显式取消默认 → 写哨兵（不能 removeItem：键缺失会被当成"首装从未设置"而自动兜底）
        localStorage.setItem(HOST_SCAN_DEFAULT_TPL_STORE_KEY, id || HOST_SCAN_DEFAULT_TPL_NONE)
    } catch { /* localStorage 不可用时静默（偏好丢失不阻断功能） */ }
}

/**
 * resolveDefaultHostTplId 解析「当前生效」的默认模板 ID（主机面板与 Web 任务开关共用）：
 *   1. 列表未到达 → 先按本地偏好返回（首帧不闪"未设置"）；
 *   2. 用户显式取消默认 → 返回空（开关置灰是用户选择的结果）；
 *   3. 存储的 ID 在列表中 → 用存储值；
 *   4. 从未设置（首装）/ 存储 ID 指向已删模板 → 自动选 TOP1000 内置模板并落盘。
 * 第 4 条是 2026-10-28 用户需求：首装即可用「TOP1000 端口」模板作为默认，无需手工设默认。
 */
export function resolveDefaultHostTplId(list: HostScanTemplate[]): string {
    const stored = readDefaultHostTplId()
    if (list.length === 0) return stored
    if (hasDefaultHostTplPref() && !stored) return ''
    if (stored && list.some(t => String(t.Id) === stored)) return stored
    const fallback = list.find(t => t.IsBuiltin && t.PortPreset === HOST_PORT_PRESET_TOP1000)
        ?? list.find(t => t.PortPreset === HOST_PORT_PRESET_TOP1000)
        ?? list.find(t => t.IsBuiltin)
        ?? list[0]
    if (!fallback) return ''
    const id = String(fallback.Id)
    writeDefaultHostTplId(id)
    return id
}

// ── 端口预设清单（与节点端 hostTop100/hostCommonExtra 镜像；切换预设自动填充表达式） ──
const HOST_TOP100 = [
    7, 20, 21, 22, 23, 25, 26, 37, 53, 79, 80, 81, 88, 106, 110, 111, 113, 119, 135, 139,
    143, 144, 179, 199, 389, 427, 443, 444, 445, 465, 513, 514, 515, 543, 544, 548, 554, 587, 631, 646,
    706, 749, 750, 751, 754, 760, 771, 782, 783, 787, 799, 800, 801, 808, 843, 873, 880, 888, 898, 900,
    901, 902, 903, 911, 912, 981, 987, 990, 992, 993, 995, 999, 1000, 1001, 1022, 1023, 1024, 1025, 1026, 1027,
    1028, 1029, 1030, 1031, 1032, 1033, 1034, 1035, 1036, 1037, 1038, 1039, 1040, 1041, 1042, 1043, 1044, 1045, 1046, 1047,
    1048, 1049, 1050, 1053, 1054, 1055, 1056, 1057, 1058, 1059, 1080, 1099, 1433, 1521, 1723, 2049, 2121, 2181, 2375, 2376,
    3000, 3128, 3306, 3389, 3690, 4444, 5000, 5432, 5555, 5601, 5672, 5900, 5984, 6379, 6443, 7001, 7002, 8009, 8080, 8081,
    8443, 8848, 8899, 9000, 9042, 9092, 9200, 9300, 9999, 10250, 11211, 15672, 27017, 27018, 50070, 61616,
]
const HOST_COMMON_EXTRA = [
    1099, 1521, 1723, 2049, 2181, 2375, 2376, 2377, 3000, 3128, 3306, 3389, 3690, 4444, 5000, 5432, 5555,
    5601, 5672, 5900, 5984, 6379, 6443, 7001, 7002, 8009, 8080, 8081, 8443, 8848, 8899, 9000, 9042, 9092,
    9200, 9300, 9999, 10250, 11211, 15672, 27017, 27018, 50070, 61616,
]

/**
 * fillHostPortsPreview 端口预设切换/应用：把对应清单填入端口表达式（多行换行便于阅读）。
 * custom 保留用户表达式；all 固定全端口。预设模式下节点按预设走、Ports 不参与，仅预览用。
 */
export function fillHostPortsPreview(hs: HostScanConf): void {
    if (hs.PortPreset === 'custom') return
    if (hs.PortPreset === 'all') {
        hs.Ports = '1-65535'
        return
    }
    if (hs.PortPreset === 'top1000') {
        // 常用端口 1000：1-1024 全保留端口 + 中间件高频端口（与节点端展开同口径，2026-10-27）
        const top1000 = new Set<number>(HOST_COMMON_EXTRA)
        for (let p = 1; p <= 1024; p++) top1000.add(p)
        hs.Ports = [...top1000].sort((a, b) => a - b).join(',')
        return
    }
    const list = hs.PortPreset === 'common' ? [...HOST_TOP100, ...HOST_COMMON_EXTRA] : HOST_TOP100
    hs.Ports = [...new Set(list)].sort((a, b) => a - b).join(',')
}

// ── 弱口令字典行清洗（与控制器 cleanWeakDictLines 同口径：trim/去空/去重保序+截断）──
const WEAK_DICT_MAX_LINES = 2048
const WEAK_DICT_MAX_LEN = 128

export function splitDictLines(v: string): string[] {
    const out: string[] = []
    const seen = new Set<string>()
    for (const line of String(v || '').split(/[\r\n]+/)) {
        let s = line.trim()
        if (!s || seen.has(s)) continue
        if (s.length > WEAK_DICT_MAX_LEN) s = s.slice(0, WEAK_DICT_MAX_LEN)
        seen.add(s)
        out.push(s)
        if (out.length >= WEAK_DICT_MAX_LINES) break
    }
    return out
}

/**
 * applyHostTemplate 把模板字段展开进 HostScanConf（生效配置；TaskIde/Targets 等任务侧字段不动）。
 * 模板未存端口清单（预设模式）→ 按预设填充预览清单；custom → 原样保留模板表达式。
 * 调用方自行回填 UI 草稿（如模板名/备注 draft）。
 */
export function applyHostTemplate(hs: HostScanConf, tpl: HostScanTemplate): void {
    hs.TemplateIde = String(tpl.Id)
    hs.PortPreset = tpl.PortPreset
    hs.Ports = tpl.Ports
    if (!hs.Ports || !hs.Ports.trim()) {
        fillHostPortsPreview(hs)
    }
    hs.ScanMode = tpl.ScanMode
    hs.PingBeforeScan = tpl.PingBeforeScan
    // 探测参数（2026-10-28）：旧模板缺列时回落默认值（重试 2 / 节点 8000pps / 任务不限 / 超时 15s）
    hs.ExcludePorts = tpl.ExcludePorts || ''
    hs.ARPDetect = tpl.ARPDetect === true
    hs.MaxRetries = tpl.MaxRetries || 2
    hs.NodeMaxPPS = tpl.NodeMaxPPS || 8000
    hs.TaskMaxPPS = tpl.TaskMaxPPS || 0
    hs.ProbeTimeout = tpl.ProbeTimeout || 15
    hs.ServiceDetect = tpl.ServiceDetect
    hs.WebFingerprint = tpl.WebFingerprint
    hs.WeakBrute = tpl.WeakBrute
    try { hs.WeakServices = tpl.WeakServices ? JSON.parse(tpl.WeakServices) : [] } catch { hs.WeakServices = [] }
    // 模板字典（换行分隔原文）→ 行数组（与任务配置同形态，保存时原样回写模板）
    hs.WeakUserDict = splitDictLines(tpl.WeakUserDict || '')
    hs.WeakPassDict = splitDictLines(tpl.WeakPassDict || '')
    hs.WeakConcurrency = tpl.WeakConcurrency
    hs.WeakTimeout = tpl.WeakTimeout
    hs.PortWorkers = tpl.PortWorkers
    hs.PortTimeout = tpl.PortTimeout
}

/** loadHostTemplateList 拉取主机扫描模板列表（回包 CommandA=HostScanTemplateList，Data.List） */
export function loadHostTemplateList(): void {
    window.api?.TcpSend('MainGui', 'GetHostScanTemplateList', '', '',
        JSON.stringify({ CommandA: 'GetHostScanTemplateList', Data: {} }))
}

/**
 * parseHostTemplateList 解析 HostScanTemplateList 回包。
 * 回包是控制器的两层包裹 `{ CommandA: 'HostScanTemplateList', Data: { List, Total } }`，
 * tcpBus.parseData 解码后**必须取 Data.List**（2026-10-28 根修：此前误取顶层 List，
 * 恒为空数组 → 新建 Web 任务「主机扫描」开关的默认模板永远找不到，开关恒置灰）。
 * 同时兼容直接传 `{ List }` 的调用方（单测/历史缓存）。
 */
export function parseHostTemplateList(data: unknown): HostScanTemplate[] {
    const d = data as { Data?: { List?: HostScanTemplate[] }; List?: HostScanTemplate[] } | undefined
    const list = d?.Data?.List ?? d?.List
    return Array.isArray(list) ? list : []
}

/**
 * extractHostTargetsFromDomains 从 URL 行的 Domain 列提取主机扫描目标（trim/去空/去重保序）。
 * Domain 是请求域名（含端口形态原样保留），节点 resolveHostTargets 对域名/带端口域名均兼容。
 */
export function extractHostTargetsFromDomains(domains: string[]): string[] {
    const out: string[] = []
    const seen = new Set<string>()
    for (const raw of domains) {
        const s = String(raw || '').trim()
        if (!s || seen.has(s)) continue
        out.push(s)
        seen.add(s)
    }
    return out
}

// ── 弱口令默认字典（2026-10-30，见 CLAUDE.md 3.889）──
// GUI 预填常见值，用户后期可增删（清空保存仍回落节点内置精简字典）。
// 口径：与节点端内置精简字典（TestSecScanClient scanFun/HostScan.go hostWeakUsernames/hostWeakPasswords）
// 同向扩容，内置 10 用户名 / 24 密码排最前（命中优先级 = 数组顺序，节点按组合数上限截断时先试头部）；
// 行数控制在 splitDictLines 的 2048 行 / 单行 128 字符上限内。
function dedupeKeepOrder(list: string[]): string[] {
    const seen = new Set<string>()
    const out: string[] = []
    for (const s of list) {
        if (seen.has(s)) continue
        seen.add(s)
        out.push(s)
    }
    return out
}

const WEAK_USER_RAW = [
    // 节点内置精简字典原文（保底口径，命中优先级最高）
    'root', 'admin', 'test', 'guest', 'user', 'ftp', 'www', 'oracle', 'mysql', 'postgres',
    // 管理员/系统系
    'administrator', 'adm', 'admin1', 'admin2', 'superadmin', 'superuser', 'sysadmin', 'webadmin',
    'siteadmin', 'dbadmin', 'manager', 'manage', 'operator', 'system', 'sa', 'monitor', 'agent',
    'service', 'services', 'svc', 'support', 'helpdesk', 'backup', 'bak', 'archive', 'default',
    // 系统/发行版/设备默认账号
    'ubuntu', 'debian', 'centos', 'redhat', 'fedora', 'suse', 'pi', 'raspberry', 'cisco', 'huawei',
    'h3c', 'zte', 'ruijie', 'linksys', 'dlink', 'netgear', 'synology', 'qnap', 'nas', 'esxi',
    'vmware', 'vcenter', 'proxmox', 'xen', 'hikvision', 'dahua', 'uniview', 'camera', 'ipc', 'printer',
    'print',
    // 数据库/中间件
    'postgresql', 'mssql', 'sql', 'sqladmin', 'mysqladmin', 'pgadmin', 'db2', 'informix', 'sybase',
    'db', 'redis', 'mongodb', 'mongo', 'memcached', 'elasticsearch', 'influxdb', 'cassandra',
    'tomcat', 'jboss', 'weblogic', 'websphere', 'jenkins', 'git', 'gitlab', 'svn', 'jira',
    'confluence', 'nagios', 'zabbix', 'cacti', 'grafana', 'kibana', 'logstash', 'rabbitmq',
    'activemq', 'kafka', 'zookeeper', 'hadoop', 'hdfs', 'yarn', 'spark', 'docker', 'registry',
    'k8s', 'kubernetes', 'prometheus', 'ansible', 'salt', 'puppet', 'chef', 'vagrant', 'apache',
    'nginx', 'iis', 'web', 'www-data', 'webuser', 'mail', 'postmaster',
    // 运维/业务角色
    'demo', 'example', 'sample', 'deploy', 'build', 'ci', 'cd', 'dev', 'devel', 'developer',
    'qa', 'uat', 'prod', 'ops', 'sre', 'infra', 'it', 'tech', 'lab', 'sandbox', 'staging', 'beta',
    'vpn', 'oa', 'erp', 'crm', 'hr', 'finance', 'office', 'student', 'teacher', 'share', 'file',
    'scan', 'security', 'audit', 'auditor', 'log', 'logs', 'temp', 'tmp', 'anonymous', 'user1',
    'user2', 'user123', 'test1', 'test2', 'test123',
]

const WEAK_PASS_RAW = [
    // 节点内置精简字典原文（保底口径，命中优先级最高）
    '123456', 'admin', 'root', 'password', '12345678', 'admin123', '123456789', '000000',
    'test', 'test123', 'guest', 'toor', 'pass123', 'qwe123', '1qaz2wsx', 'abc123',
    'admin@123', 'P@ssw0rd', '123123', '88888888', '66666666', '111111', '12345', '1234',
    // 纯数字系
    '1234567', '1234567890', '12345678910', '987654321', '9876543210', '0123456789', '123321',
    '654321', '666666', '888888', '999999', '112233', '111222', '121212', '121314', '102030',
    '10203040', '100200', '100200300', '123654', '321321', '654123', '789456', '123789', '456789',
    '789789', '12344321', '1234554321', '001234', '012345', '1111111', '222222', '333333',
    '444444', '555555', '777777', '101010', '110110', '119119', '120120', '114114', '520520',
    '521521', '1314', '5201314', '1314520', '1314521', '520woaini', '147258', '147258369',
    '147852369', '147369', '14789632', '159357', '159753', '159632', '741852', '741852963',
    '741963', '852963', '951753', '963852741', '321654', '369258', '258963', '2580258', '13579',
    '24680', '1357924680', '246810', '12341234', '11223344', '1234abcd',
    // 键盘走位系
    'qwerty', 'qwerty123', 'qwertyuiop', 'qazwsx', 'qazwsxedc', 'qweasd', 'qweasdzxc', 'asdf',
    'asdfgh', 'asdfghjkl', 'asdf1234', 'zxcvbn', 'zxcvbnm', 'zxc123', 'asd123', '123qwe',
    '123qweasd', 'qaz123', 'qwe@123', 'asd@123', 'zxc@123', '1q2w3e', '1q2w3e4r', '1q2w3e4r5t',
    '1q2w3e4r5t6y', 'q1w2e3', 'q1w2e3r4', 'q1w2e3r4t5', '1a2b3c', '1a2b3c4d', 'a1b2c3d4',
    '2wsx3edc', '3edc4rfv', 'zaq12wsx', '1qaz2wsx3edc', '!QAZ2wsx', '1qaz@WSX', '!@#$%^&*',
    '!@#$%^&*()', '!@#123', '123!@#', '1234qwer', 'qwer1234', '1q1w1e1r',
    // password 变体系
    'passw0rd', 'pass@123', 'pass1234', 'password1', 'password123', 'password!@#', 'p@ssword',
    'p@ss1234', 'P@ss1234', 'Passw0rd!', 'passwd', 'pass', 'pass1234!@#',
    // admin/root/test 系变体
    'admin1234', 'admin888', 'admin666', 'admin2023', 'admin2024', 'admin2025', 'admin!@#',
    'admin#$%', 'adm1n', '@dm1n', 'Admin123', 'Admin@123', 'ADMIN', 'root123', 'root1234',
    'root@123', 'root!@#', 'test@123', 'test1234', 'guest123', 'user123', '123@123', '123abc',
    'abc@123', 'a123456', 'a12345678', 'a123456789', 'aa123456', 'aa12345678', 'abc123456',
    'abcd1234', 'A123456', 'A12345678', 'Abc@123', 'Aa@123456', 'Admin123!',
    // 常见词/拼音系
    'letmein', 'welcome', 'welcome1', 'welcome123', 'changeme', 'changeme123', 'secret',
    'monkey', 'dragon', 'sunshine', 'master', 'michael', 'jennifer', 'jordan', 'superman',
    'batman', 'spiderman', 'starwars', 'hello', 'hello123', 'helloworld', 'freedom', 'whatever',
    'trustno1', 'iloveyou', 'woaini', 'woaini520', 'woaini1314', 'woaini521', 'qq123456',
    'aaaaaa', 'zzzzzz', 'qqqqqq',
    // 服务/厂商默认口令
    'oracle123', 'mysql123', 'postgres123', 'tomcat', 'tomcat123', 'weblogic', 'weblogic123',
    'jenkins', 'jenkins123', 'gitlab', 'gitlab123', 'cisco', 'cisco123', 'huawei123',
    'Huawei@123', 'h3c123', 'ruijie123', 'sangfor', 'sangfor123', 'redis123', 'mongodb123',
    'hadoop', 'hadoop123', 'kafka123', 'elasticsearch123', 'zabbix', 'zabbix123', 'nagios123',
    'grafana123', 'zabbix1234',
]

export const WEAK_USER_DICT_DEFAULT = dedupeKeepOrder(WEAK_USER_RAW)
export const WEAK_PASS_DICT_DEFAULT = dedupeKeepOrder(WEAK_PASS_RAW)

// ── 模板多语言文案（2026-11-07，主机模板 Languages 列）──────────────────────────
// 数据模型（与控制器 conf.HostScanTemplateLang 同构）：基础列 Name/Remark 是默认语言（中文）
// 的内容；Languages 是 JSON 文本 {"en":{"Name":"...","Remark":"..."}}（空=未提供）。
// 界面按当前软件语言取对应语言的文案，缺失时回退中文基础列。

/** 单语言模板文案（Languages JSON 的值结构） */
export interface HostTplLangText {
    Name?: string
    Remark?: string
}

/** 解析 Languages JSON；空/坏 JSON 返回空对象（坏数据不阻断展示） */
export function parseHostTplLangs(json?: string): Record<string, HostTplLangText> {
    const s = (json || '').trim()
    if (!s) return {}
    try {
        const v = JSON.parse(s)
        return (v && typeof v === 'object') ? v as Record<string, HostTplLangText> : {}
    } catch {
        return {}
    }
}

/** 模板显示名：按界面语言取 Languages 对应项，缺失回退基础列 Name（中文） */
export function hostTplName(tpl: HostScanTemplate, locale: string): string {
    if (locale === 'en') {
        const en = parseHostTplLangs(tpl.Languages).en
        if (en && en.Name) return en.Name
    }
    return tpl.Name
}

/** 模板显示备注：同 hostTplName 口径 */
export function hostTplRemark(tpl: HostScanTemplate, locale: string): string {
    if (locale === 'en') {
        const en = parseHostTplLangs(tpl.Languages).en
        if (en && en.Remark) return en.Remark
    }
    return tpl.Remark || ''
}

/** 组装 Languages 列内容：en 两项全空返回 ''（不落无意义的 JSON），否则只带 en */
export function buildHostTplLangs(en: { Name: string; Remark: string }): string {
    const name = (en.Name || '').trim()
    const remark = (en.Remark || '').trim()
    if (!name && !remark) return ''
    return JSON.stringify({ en: { Name: name, Remark: remark } })
}
