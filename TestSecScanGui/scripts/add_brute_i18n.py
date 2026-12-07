# -*- coding: utf-8 -*-
"""把「爆破列表」的文案键追加进 GUI 中英语言包（2026-10-05）。

只做定点插入：Tree.Menu 下加一项、顶层追加 Brute 节；不重排既有键，
避免覆盖并发会话内容（与 AGENTS.md「一律用定点 Edit 追加」的约定一致）。

用法：cd TestSecScanGui && python scripts/add_brute_i18n.py
"""
import io
import json
import collections
import os

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
CN = os.path.join(ROOT, 'GuiConfig', 'language', 'cn.json')
EN = os.path.join(ROOT, 'GuiConfig', 'language', 'en.json')

BRUTE_CN = collections.OrderedDict([
    ('Tab', {'Packet': '数据包', 'Payload': 'Payload 设置', 'List': '爆破列表'}),
    ('Action', {'Save': '保存配置'}),
    ('Node', {'Local': '本机直发（Electron）', 'Remote': '扫描节点'}),
    ('Status', {
        'Vars': '变量：', 'Total': '请求总数：', 'Done': '已完成：', 'Failed': '失败：',
        'PlanOk': '计划就绪', 'Hint': '提示：先在①里选中文本设为变量，再到②配置载荷后开始测试',
        'PlanErr': {
            'noVariables': '还没有变量：请在①中选中要爆破的文本，点「设为变量」',
            'emptySource': '有变量的载荷源为空：请到②里补充载荷（字典/序列/随机…）',
            'emptyPlan': '载荷组合为空，无法开始',
            'tooLarge': '载荷组合数超过上限（50 万），请缩小取值范围',
        },
    }),
    ('Alert', {
        'Saved': '配置已保存',
        'SaveFailed': '保存失败：{msg}',
        'NoPacket': '请先填写/粘贴要爆破的原始 HTTP 报文',
        'NoVariable': '还没有变量：请选中报文里的文本后点「设为变量」',
        'NoSource': '变量 {name} 没有可用的载荷源',
        'EmptySource': '变量 {name} 的载荷源没有生成任何载荷',
        'ProcessError': '变量 {name} 的 payload 处理失败：{msg}',
        'DuplicateVar': '变量名 {name} 已存在，请换一个',
        'TooLarge': '载荷组合数 {n} 超过上限 {max}，请缩小取值范围',
        'RunError': '爆破执行异常：{msg}',
        'PlanErr': {
            'noVariables': '没有变量',
            'emptySource': '载荷源为空',
            'emptyPlan': '载荷组合为空',
            'tooLarge': '载荷组合数超过上限',
        },
    }),
    ('Err', {
        'NoApi': '当前环境不支持发送请求（未注入 Electron API）',
        'NoResponse': '发送失败：没有返回结果',
        'RequestFailed': '请求失败',
        'NoHost': '无法从报文里解析出 Host（请检查请求行与 Host 头）',
        'Timeout': '等待扫描节点回包超时',
    }),
    ('Packet', {
        'Action': {'SetVar': '设为变量', 'ClearVars': '清空变量', 'Sample': '载入示例', 'DelVar': '删除该变量'},
        'Selected': '已选中 {n} 字符',
        'Hint': '选中报文中的一段文本 → 点「设为变量」，即可插入 §变量§ 占位符（可设多个）',
        'VarsTitle': '变量列表',
        'NoVar': '还没有变量：在左侧报文里选中要爆破的内容，点上方「设为变量」',
        'Unbound': '未绑定',
        'VarsFoot': '§名字§ 是 payload 插入点；变量名可改，改名会同步更新报文里的占位符。',
    }),
    ('Payload', {
        'SourcesTitle': '载荷源',
        'SourcesSub': '每个载荷源就是一种取值算法，可被多个变量共用',
        'NoSource': '还没有载荷源，点上方「添加载荷源」',
        'Count': '载荷条数：',
        'FileLines': '已读取 {n} 行',
        'BruteWarn': '提示：字符集组合数量随长度指数增长，请控制最大长度',
        'NullHint': '空载荷：payload 恒为空串，仅用于把同一请求重复发送 N 次',
        'Action': {
            'AddSource': '添加载荷源', 'DelSource': '删除',
            'PickFile': '选择文件', 'Start': '开始测试', 'Stop': '停止', 'Running': '爆破中…',
            'AddProcess': '添加处理',
        },
        'ProcessTitle': 'Payload 处理',
        'ProcessHint': '按顺序执行；可添加多条、可上下调序',
        'NoProcess': '暂无处理步骤（payload 原样发送）',
        'BindTitle': '变量绑定',
        'BindSub': '多个变量可以绑定同一个载荷源（= 同一种算法/同一份字典）',
        'NoVar': '还没有变量：先到①数据包页签里设置变量',
        'BindAuto': '（自动：第一个载荷源）',
        'ThVar': '变量', 'ThSource': '载荷源', 'ThCount': '载荷条数', 'ThPreview': '预览（处理后）',
    }),
    ('Kind', {
        'list': '列表（一行一个）',
        'file': '文件（一行一个）',
        'randomDigits': '随机数字',
        'randomLetters': '随机字母',
        'randomAlnum': '随机字母+数字',
        'sequence': '数字序列（开始/结束）',
        'charsetBrute': '字符集组合',
        'dateRange': '日期范围',
        'nullPayload': '空载荷（重复 N 次）',
    }),
    ('Proc', {
        'prefix': '添加前缀', 'suffix': '添加后缀', 'replace': '匹配替换',
        'upper': '转大写', 'lower': '转小写',
        'encodeBase64': '编码 Base64', 'encodeUrl': '编码 URL', 'encodeHtml': '编码 HTML', 'encodeHex': '编码 十六进制',
        'hashMd2': 'Hash MD2', 'hashMd4': 'Hash MD4', 'hashMd5': 'Hash MD5',
        'hashSha1': 'Hash SHA1', 'hashSha256': 'Hash SHA256', 'hashSha384': 'Hash SHA384', 'hashSha512': 'Hash SHA512',
        'js': '执行 JS',
    }),
    ('Field', {
        'ListText': '载荷列表', 'File': '字典文件',
        'RandLen': '长度', 'RandCount': '数量', 'LetterCase': '大小写',
        'SeqStart': '开始', 'SeqEnd': '结束', 'SeqStep': '步长', 'SeqPad': '补零位数',
        'Charset': '字符集', 'BruteLen': '长度范围',
        'DateStart': '开始日期', 'DateEnd': '结束日期', 'DateStep': '步长(天)', 'DateFormat': '格式',
        'NullCount': '重复次数',
        'UseRegex': '正则', 'IgnoreCase': '忽略大小写',
    }),
    ('Case', {'lower': '小写', 'upper': '大写', 'mixed': '混合'}),
    ('Ph', {
        'ListText': '一行一个，例如：\nadmin\nroot\n123456',
        'FilePath': '（未选择文件）',
        'ProcText': '要添加的文本',
        'ProcFind': '查找（支持正则）',
        'ProcReplace': '替换为',
        'ProcJs': '例如：return payload.toUpperCase()',
        'Keywords': '一行一个关键字；勾选「正则」后按正则匹配',
        'RetryStatus': '如 500|502|4xx',
        'RetryBody': '如 请求过于频繁|请稍后再试',
        'Filter': '过滤：序号/载荷/状态码/关键字',
    }),
    ('Preview', {'Error': '处理链报错：', 'Empty': '（没有生成载荷）', 'Loading': '预览生成中…'}),
    ('Set', {
        'Title': '其他设置',
        'Node': '扫描节点',
        'AttackMode': '攻击模式',
        'HttpsHint': '报文里既没写绝对 URL、Host 头也没带协议时，按这里的开关判断 http/https',
        'PlanVars': '变量 ', 'PlanTotal': '请求总数 ',
        'Keywords': '返回字符关键字列表',
        'KeywordRegex': '支持正则',
        'ExcludeHeaders': '排除协议头',
        'KeywordHint': '命中关键字的请求会在结果表里高亮标记（每行一个，支持正则）',
        'Basic': '基础设置',
        'Threads': '线程数', 'RetryCount': '网络错误重试次数', 'RetryPause': '重试前暂停(ms)',
        'Delay': '每次请求延时(ms)', 'FollowRedirect': '自动重定向到新页面', 'UrlEncode': '请求Payload自动URL编码',
        'Balance': '负载均衡设置',
        'RetryStatus': '以下状态码重新请求', 'RetryBody': '返回存在以下字符重新请求',
        'BalanceHint': '两列都用 | 分隔多个值；命中后按「网络错误重试次数」重新请求',
    }),
    ('AttackMode', {
        'clusterBomb': '笛卡尔积（每个变量独立枚举）',
        'pitchfork': '齐步（各变量同序号取值）',
    }),
    ('Result', {
        'Success': '成功 ', 'Failed': '失败 ', 'Retried': '重试 ', 'Hits': '命中 ',
        'Clear': '清空结果', 'OnlyHits': '只看命中', 'OnlyErrors': '只看失败', 'Follow': '自动跟随最新',
        'Filter': '过滤', 'Shown': '显示 ',
        'ThPayload': '载荷组合', 'ThStatus': '状态码', 'ThLength': '长度', 'ThTime': '耗时(ms)',
        'ThRetry': '重试', 'ThHit': '命中关键字',
        'Error': '错误',
        'Running': '爆破进行中，结果会实时出现在这里…',
        'NoResult': '还没有结果：到②Payload 设置里点「开始测试」',
        'Jump': '跳到', 'Request': '请求数据包', 'Response': '响应数据包',
        'RetriedN': '重试 {n} 次', 'RedirectN': '重定向 {n} 次',
        'Truncated': '报文过长，此处只显示前 128KB',
    }),
])

BRUTE_EN = collections.OrderedDict([
    ('Tab', {'Packet': 'Packet', 'Payload': 'Payload Settings', 'List': 'Attack Results'}),
    ('Action', {'Save': 'Save Config'}),
    ('Node', {'Local': 'Local (Electron)', 'Remote': 'Scan Node'}),
    ('Status', {
        'Vars': 'Variables: ', 'Total': 'Requests: ', 'Done': 'Done: ', 'Failed': 'Failed: ',
        'PlanOk': 'Plan ready', 'Hint': 'Tip: select text in (1) to create variables, then configure payloads in (2)',
        'PlanErr': {
            'noVariables': 'No variables yet: select text in (1) and click "Set as Variable"',
            'emptySource': 'A variable has an empty payload source: add payloads in (2)',
            'emptyPlan': 'Payload combinations are empty',
            'tooLarge': 'Too many payload combinations (limit 500,000): narrow the ranges',
        },
    }),
    ('Alert', {
        'Saved': 'Configuration saved',
        'SaveFailed': 'Save failed: {msg}',
        'NoPacket': 'Please paste the raw HTTP request to brute force first',
        'NoVariable': 'No variables yet: select text in the packet and click "Set as Variable"',
        'NoSource': 'Variable {name} has no usable payload source',
        'EmptySource': 'Payload source of variable {name} generated no payloads',
        'ProcessError': 'Payload processing failed for variable {name}: {msg}',
        'DuplicateVar': 'Variable name {name} already exists',
        'TooLarge': 'Payload combinations {n} exceed the limit {max}: narrow the ranges',
        'RunError': 'Attack failed: {msg}',
        'PlanErr': {
            'noVariables': 'No variables',
            'emptySource': 'Empty payload source',
            'emptyPlan': 'Empty payload combinations',
            'tooLarge': 'Too many payload combinations',
        },
    }),
    ('Err', {
        'NoApi': 'Sending is unavailable in this environment (Electron API missing)',
        'NoResponse': 'Send failed: no response returned',
        'RequestFailed': 'Request failed',
        'NoHost': 'Cannot resolve Host from the packet (check the request line and Host header)',
        'Timeout': 'Timed out waiting for the scan node response',
    }),
    ('Packet', {
        'Action': {'SetVar': 'Set as Variable', 'ClearVars': 'Clear Variables', 'Sample': 'Load Sample', 'DelVar': 'Delete this variable'},
        'Selected': '{n} chars selected',
        'Hint': 'Select text in the packet, then click "Set as Variable" to insert a placeholder (repeatable)',
        'VarsTitle': 'Variables',
        'NoVar': 'No variables yet: select the text to brute force and click "Set as Variable"',
        'Unbound': 'unbound',
        'VarsFoot': 'The variable placeholder marks one payload position. Renaming a variable updates the packet placeholders.',
    }),
    ('Payload', {
        'SourcesTitle': 'Payload Sources',
        'SourcesSub': 'Each source is one generation algorithm and can be shared by several variables',
        'NoSource': 'No payload source yet: click "Add Source" above',
        'Count': 'Payloads: ',
        'FileLines': '{n} lines loaded',
        'BruteWarn': 'Note: charset combinations grow exponentially with length; keep the max length small',
        'NullHint': 'Null payloads: sends the same request N times (payload is always empty)',
        'Action': {
            'AddSource': 'Add Source', 'DelSource': 'Delete',
            'PickFile': 'Choose File', 'Start': 'Start Attack', 'Stop': 'Stop', 'Running': 'Running...',
            'AddProcess': 'Add Processing',
        },
        'ProcessTitle': 'Payload Processing',
        'ProcessHint': 'Applied in order; add several steps and reorder with the arrows',
        'NoProcess': 'No processing step (payload is sent as-is)',
        'BindTitle': 'Variable Binding',
        'BindSub': 'Several variables may share one payload source (same algorithm / same wordlist)',
        'NoVar': 'No variables yet: create them in the (1) Packet tab',
        'BindAuto': '(auto: first source)',
        'ThVar': 'Variable', 'ThSource': 'Payload Source', 'ThCount': 'Payloads', 'ThPreview': 'Preview (after processing)',
    }),
    ('Kind', {
        'list': 'List (one per line)',
        'file': 'File (one per line)',
        'randomDigits': 'Random digits',
        'randomLetters': 'Random letters',
        'randomAlnum': 'Random letters + digits',
        'sequence': 'Number sequence (from/to)',
        'charsetBrute': 'Charset combinations',
        'dateRange': 'Date range',
        'nullPayload': 'Null payloads (repeat N)',
    }),
    ('Proc', {
        'prefix': 'Add prefix', 'suffix': 'Add suffix', 'replace': 'Match and replace',
        'upper': 'To upper case', 'lower': 'To lower case',
        'encodeBase64': 'Encode Base64', 'encodeUrl': 'Encode URL', 'encodeHtml': 'Encode HTML', 'encodeHex': 'Encode Hex',
        'hashMd2': 'Hash MD2', 'hashMd4': 'Hash MD4', 'hashMd5': 'Hash MD5',
        'hashSha1': 'Hash SHA1', 'hashSha256': 'Hash SHA256', 'hashSha384': 'Hash SHA384', 'hashSha512': 'Hash SHA512',
        'js': 'Run JS',
    }),
    ('Field', {
        'ListText': 'Payload list', 'File': 'Wordlist file',
        'RandLen': 'Length', 'RandCount': 'Count', 'LetterCase': 'Case',
        'SeqStart': 'From', 'SeqEnd': 'To', 'SeqStep': 'Step', 'SeqPad': 'Zero pad',
        'Charset': 'Charset', 'BruteLen': 'Length range',
        'DateStart': 'Start date', 'DateEnd': 'End date', 'DateStep': 'Step (days)', 'DateFormat': 'Format',
        'NullCount': 'Repeat count',
        'UseRegex': 'Regex', 'IgnoreCase': 'Ignore case',
    }),
    ('Case', {'lower': 'lower', 'upper': 'UPPER', 'mixed': 'Mixed'}),
    ('Ph', {
        'ListText': 'One entry per line, e.g.:\nadmin\nroot\n123456',
        'FilePath': '(no file selected)',
        'ProcText': 'Text to add',
        'ProcFind': 'Find (regex supported)',
        'ProcReplace': 'Replace with',
        'ProcJs': 'e.g. return payload.toUpperCase()',
        'Keywords': 'One keyword per line; enable "Regex" to match by pattern',
        'RetryStatus': 'e.g. 500|502|4xx',
        'RetryBody': 'e.g. rate limit|try again later',
        'Filter': 'Filter: index/payload/status/keyword',
    }),
    ('Preview', {'Error': 'Processing error: ', 'Empty': '(no payload generated)', 'Loading': 'Generating preview...'}),
    ('Set', {
        'Title': 'Other Settings',
        'Node': 'Scan node',
        'AttackMode': 'Attack type',
        'HttpsHint': 'Used when the packet has neither an absolute URL nor a scheme in the Host header',
        'PlanVars': 'Variables ', 'PlanTotal': 'Requests ',
        'Keywords': 'Response keyword list',
        'KeywordRegex': 'Regex',
        'ExcludeHeaders': 'Exclude headers',
        'KeywordHint': 'Requests matching a keyword are flagged in the results table (one per line, regex supported)',
        'Basic': 'Basic settings',
        'Threads': 'Threads', 'RetryCount': 'Retries on network error', 'RetryPause': 'Pause before retry (ms)',
        'Delay': 'Delay between requests (ms)', 'FollowRedirect': 'Follow redirects', 'UrlEncode': 'URL-encode payloads',
        'Balance': 'Load balancing',
        'RetryStatus': 'Retry on these status codes', 'RetryBody': 'Retry when the response contains',
        'BalanceHint': 'Both fields accept several values separated by |; retries are capped by "Retries on network error"',
    }),
    ('AttackMode', {
        'clusterBomb': 'Cluster bomb (each variable enumerated independently)',
        'pitchfork': 'Pitchfork (same index across variables)',
    }),
    ('Result', {
        'Success': 'OK ', 'Failed': 'Failed ', 'Retried': 'Retries ', 'Hits': 'Hits ',
        'Clear': 'Clear', 'OnlyHits': 'Hits only', 'OnlyErrors': 'Errors only', 'Follow': 'Follow latest',
        'Filter': 'Filter', 'Shown': 'Shown ',
        'ThPayload': 'Payload', 'ThStatus': 'Status', 'ThLength': 'Length', 'ThTime': 'Time (ms)',
        'ThRetry': 'Retries', 'ThHit': 'Matched keywords',
        'Error': 'Error',
        'Running': 'Attack running - results appear here in real time...',
        'NoResult': 'No results yet: click "Start Attack" in (2) Payload Settings',
        'Jump': 'Go to', 'Request': 'Request', 'Response': 'Response',
        'RetriedN': '{n} retries', 'RedirectN': '{n} redirects',
        'Truncated': 'Packet too long - showing the first 128KB',
    }),
])


def load(path):
    return json.loads(io.open(path, encoding='utf-8').read())


def dump(path, doc):
    io.open(path, 'w', encoding='utf-8', newline='\n').write(
        json.dumps(doc, ensure_ascii=False, indent=2) + '\n')


def main():
    for path, brute, tree_label in ((CN, BRUTE_CN, '爆破列表'), (EN, BRUTE_EN, 'Brute Force')):
        doc = load(path)
        doc.setdefault('Tree', {}).setdefault('Menu', {})['BruteForce'] = tree_label
        doc['Brute'] = brute
        dump(path, doc)
        print('updated', path)


if __name__ == '__main__':
    main()
