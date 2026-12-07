"use strict";
var __createBinding = (this && this.__createBinding) || (Object.create ? (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() { return m[k]; } };
    }
    Object.defineProperty(o, k2, desc);
}) : (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    o[k2] = m[k];
}));
var __setModuleDefault = (this && this.__setModuleDefault) || (Object.create ? (function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
}) : function(o, v) {
    o["default"] = v;
});
var __importStar = (this && this.__importStar) || (function () {
    var ownKeys = function(o) {
        ownKeys = Object.getOwnPropertyNames || function (o) {
            var ar = [];
            for (var k in o) if (Object.prototype.hasOwnProperty.call(o, k)) ar[ar.length] = k;
            return ar;
        };
        return ownKeys(o);
    };
    return function (mod) {
        if (mod && mod.__esModule) return mod;
        var result = {};
        if (mod != null) for (var k = ownKeys(mod), i = 0; i < k.length; i++) if (k[i] !== "default") __createBinding(result, mod, k[i]);
        __setModuleDefault(result, mod);
        return result;
    };
})();
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
const vue_1 = require("vue");
const EncodingMenu_vue_1 = __importDefault(require("@/components/subcomponent/Setting/EncodingMenu.vue"));
const alert_1 = require("@/components/js/utils/alert");
// ── 工具函数模块 ──
const encodingTool_1 = require("@/components/js/encodingTool");
// ── 编码/解码操作模块 ──
const encodingOperations_1 = require("@/components/js/encodingOperations");
// ── 文件操作模块 ──
const fileOperations_1 = require("@/components/js/fileOperations");
// ── 文本处理操作模块 ──
const textOperations_1 = require("@/components/js/textOperations");
// ═══════════════════════════════════════════════════════════════
// 状态定义
// ═══════════════════════════════════════════════════════════════
// ── 核心控制 ──
const selectedMethod = (0, vue_1.ref)('all'); // 当前编码/解码方法
const displayFormat = (0, vue_1.ref)('text'); // 结果显示格式：text / hex / binary / bytes
const inEncoding = (0, vue_1.ref)('Auto'); // 输入编码（字节级操作时的字符集）
const outEncoding = (0, vue_1.ref)('UTF-8'); // 输出编码（写入文件时的字符集）
const processing = (0, vue_1.ref)(false); // 是否正在处理
const processByLine = (0, vue_1.ref)(true); // 处理模式：true=按行，false=整体
// ── 文本内容 ──
const inputText = (0, vue_1.ref)('');
const outputText = (0, vue_1.ref)('');
const additionalText = (0, vue_1.ref)(''); // 附加框（正则/前缀/后缀/分隔符）
// ── 文件模式 ──
const filePath = (0, vue_1.ref)('');
const isFileMode = (0, vue_1.ref)(false);
const fileSize = (0, vue_1.ref)(0);
const fileCreateTime = (0, vue_1.ref)('');
const fileModifyTime = (0, vue_1.ref)('');
// ── 编码选项列表 ──
const encodingGroups = (0, vue_1.ref)([]);
// ── DOM 引用 ──
const inputTextareaRef = (0, vue_1.ref)(null);
const outputTextareaRef = (0, vue_1.ref)(null);
const dialogInputRef = (0, vue_1.ref)(null);
// ── 分隔条拖动 ──
const isDragging = (0, vue_1.ref)(false);
const inputHeightPct = (0, vue_1.ref)(50); // 输入区域高度百分比
// ── 右键菜单 ──
const contextMenu = (0, vue_1.ref)({
    show: false,
    x: 0, y: 0,
    target: 'input', // 'input' | 'output'
    selectedText: '', // 当前选中的文本
});
// ── 对话框 ──
const dialog = (0, vue_1.ref)({
    show: false,
    title: '',
    message: '',
    placeholder: '',
    value: '',
    callback: null,
});
// ═══════════════════════════════════════════════════════════════
// 计算属性
// ═══════════════════════════════════════════════════════════════
/** 文件名（不含路径） */
const fileName = (0, vue_1.computed)(() => (0, fileOperations_1.getFileName)(filePath.value));
/** 格式化的文件大小文本 */
const fileSizeText = (0, vue_1.computed)(() => (0, encodingTool_1.formatFileSize)(fileSize.value));
/** 输入区域内联样式（动态高度） */
const inputSectionStyle = (0, vue_1.computed)(() => ({
    flex: `0 0 ${inputHeightPct.value}%`,
    overflow: 'hidden',
}));
/** 输出区域内联样式（剩余高度，留 40px 给分隔条+控制面板） */
const outputSectionStyle = (0, vue_1.computed)(() => ({
    flex: `0 0 ${100 - inputHeightPct.value - 5}%`,
    overflow: 'hidden',
}));
/** 右键菜单位置样式 */
const contextMenuStyle = (0, vue_1.computed)(() => ({
    position: 'fixed',
    left: contextMenu.value.x + 'px',
    top: contextMenu.value.y + 'px',
    zIndex: 9999,
}));
// ═══════════════════════════════════════════════════════════════
// 分隔条拖动逻辑
// ═══════════════════════════════════════════════════════════════
function startResize() {
    isDragging.value = true;
    document.body.style.userSelect = 'none';
    document.body.style.cursor = 'row-resize';
}
function onMouseMove(e) {
    if (!isDragging.value)
        return;
    const container = document.querySelector('.encoding-decoder');
    const controlPanel = document.querySelector('.control-panel');
    if (!container)
        return;
    const controlH = controlPanel?.offsetHeight ?? 0;
    const rect = container.getBoundingClientRect();
    const relY = e.clientY - rect.top - controlH;
    const containerH = rect.height - controlH;
    inputHeightPct.value = Math.max(10, Math.min(90, (relY / containerH) * 100));
}
function stopResize() {
    isDragging.value = false;
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
}
// ═══════════════════════════════════════════════════════════════
// 文件模式管理
// ═══════════════════════════════════════════════════════════════
/** 清除文件模式，重置所有文件相关状态 */
function clearFileMode() {
    isFileMode.value = false;
    filePath.value = '';
    fileSize.value = 0;
    fileCreateTime.value = '';
    fileModifyTime.value = '';
    inputText.value = '';
    outputText.value = '';
}
/** 进入文件模式 */
function enterFileMode(path) {
    filePath.value = path;
    isFileMode.value = true;
    inputText.value = path;
    // ALL 模式不支持文件，自动切换到 base64
    if (selectedMethod.value === 'all') {
        selectedMethod.value = 'base64';
    }
}
// ═══════════════════════════════════════════════════════════════
// 核心处理：编码
// ═══════════════════════════════════════════════════════════════
/**
 * 执行编码操作。
 * 流程：
 *   1. 文件模式下：读取文件字节 → 执行字节级哈希（如需）→ 编码
 *   2. ALL 模式：遍历所有方法
 *   3. 普通模式：按行 or 整体编码 → displayFormat 格式化 → 输出
 *
 * 输入编码（inEncoding）在此步骤中决定"文本转字节"时使用的编码。
 */
async function handleEncode() {
    if (!inputText.value.trim() && !filePath.value) {
        outputText.value = '请输入要编码的内容，或将文件拖入输入框';
        return;
    }
    processing.value = true;
    try {
        // ── 文件模式 ──
        if (isFileMode.value && filePath.value) {
            if (selectedMethod.value === 'all') {
                outputText.value = '文件模式不支持 ALL 模式，请选择具体的编码方法';
                return;
            }
            outputText.value = '正在读取文件...';
            const { bytes, size, ctime, mtime } = await (0, fileOperations_1.readFileBytes)(filePath.value, (pct) => {
                outputText.value = `读取文件中... ${pct}%`;
            });
            fileSize.value = size;
            fileCreateTime.value = ctime;
            fileModifyTime.value = mtime;
            // 哈希类方法：直接对文件字节计算
            if ((0, encodingTool_1.isHashMethod)(selectedMethod.value)) {
                outputText.value = '正在计算文件哈希...';
                const hashVal = await (0, fileOperations_1.calculateFileHash)(filePath.value, selectedMethod.value, size, (pct, label) => {
                    outputText.value = label;
                });
                outputText.value = buildFileHashResult(hashVal);
                return;
            }
            // 非哈希：将文件字节解码为文本（按 inEncoding），再执行编码
            const text = await (0, encodingTool_1.AutoToDecode)(bytes, inEncoding.value, '');
            const encoded = processByLine.value
                ? await (0, encodingOperations_1.encodeByLine)(text.split('\n'), selectedMethod.value, inEncoding.value)
                : await (0, encodingOperations_1.encodeWhole)(text, selectedMethod.value, inEncoding.value);
            await saveResultToFile(encoded);
            return;
        }
        // ── ALL 模式 ──
        if (selectedMethod.value === 'all') {
            outputText.value = '正在尝试所有编码方法...';
            outputText.value = await (0, encodingOperations_1.encodeAll)(inputText.value, processByLine.value, inEncoding.value);
            return;
        }
        // ── 普通模式 ──
        const raw = processByLine.value
            ? await (0, encodingOperations_1.encodeByLine)(inputText.value.split('\n'), selectedMethod.value, inEncoding.value)
            : await (0, encodingOperations_1.encodeWhole)(inputText.value, selectedMethod.value, inEncoding.value);
        outputText.value = (0, encodingTool_1.convertDisplayFormat)(raw, displayFormat.value);
    }
    catch (err) {
        console.error('[Encode] 编码失败:', err);
        outputText.value = `编码失败：${err.message}`;
    }
    finally {
        processing.value = false;
    }
}
// ═══════════════════════════════════════════════════════════════
// 核心处理：解码
// ═══════════════════════════════════════════════════════════════
/**
 * 执行解码操作。
 * 流程：
 *   1. 文件模式下：读取文件 → 以 UTF-8 解释文本 → 解码
 *   2. ALL 模式：遍历所有方法
 *   3. 普通模式：按行 or 整体解码 → displayFormat 格式化 → 输出
 *
 * inEncoding 在此步骤中决定"字节→文本"时使用的编码。
 */
async function handleDecode() {
    if (!inputText.value.trim() && !filePath.value) {
        outputText.value = '请输入要解码的内容，或将文件拖入输入框';
        return;
    }
    processing.value = true;
    try {
        // ── 文件模式 ──
        if (isFileMode.value && filePath.value) {
            if (selectedMethod.value === 'all') {
                outputText.value = '文件模式不支持 ALL 模式，请选择具体的解码方法';
                return;
            }
            outputText.value = '正在读取文件...';
            const { bytes } = await (0, fileOperations_1.readFileBytes)(filePath.value, (pct) => {
                outputText.value = `读取文件中... ${pct}%`;
            });
            // 文件字节 → UTF-8 文本 → 解码
            const text = new TextDecoder('utf-8').decode(bytes);
            const decoded = processByLine.value
                ? await (0, encodingOperations_1.decodeByLine)(text.split('\n'), selectedMethod.value, inEncoding.value)
                : await (0, encodingOperations_1.decodeWhole)(text, selectedMethod.value, inEncoding.value);
            await saveResultToFile(decoded);
            return;
        }
        // ── ALL 模式 ──
        if (selectedMethod.value === 'all') {
            outputText.value = '正在尝试所有解码方法...';
            outputText.value = await (0, encodingOperations_1.decodeAll)(inputText.value, processByLine.value, inEncoding.value);
            return;
        }
        // ── 普通模式 ──
        const raw = processByLine.value
            ? await (0, encodingOperations_1.decodeByLine)(inputText.value.split('\n'), selectedMethod.value, inEncoding.value)
            : await (0, encodingOperations_1.decodeWhole)(inputText.value, selectedMethod.value, inEncoding.value);
        outputText.value = (0, encodingTool_1.convertDisplayFormat)(raw, displayFormat.value);
    }
    catch (err) {
        console.error('[Decode] 解码失败:', err);
        outputText.value = `解码失败：${err.message}`;
    }
    finally {
        processing.value = false;
    }
}
// ═══════════════════════════════════════════════════════════════
// 文件保存辅助
// ═══════════════════════════════════════════════════════════════
/**
 * 将编码/解码结果保存回原文件（文件模式），
 * 写入前使用 outEncoding 将结果字符串转为目标编码的字节。
 *
 * @param {string} result - 处理后的文本结果
 */
async function saveResultToFile(result) {
    const cleanPath = (0, fileOperations_1.parseFilePath)(filePath.value);
    try {
        // 使用 outEncoding 将结果编码为目标格式的字节
        const bytes = await (0, encodingTool_1.AutoToEncode)(result, outEncoding.value, '');
        const { backupPath } = await (0, fileOperations_1.writeFileWithBackup)(filePath.value, bytes);
        const preview = result.length > 1000
            ? result.substring(0, 1000) + '\n...(内容过长)'
            : result;
        outputText.value = [
            `✅ 已保存到原文件（已自动备份）`,
            `原文件: ${filePath.value}`,
            `备份: ${backupPath}`,
            `输出编码: ${outEncoding.value}`,
            `文件大小: ${(0, encodingTool_1.formatFileSize)(bytes.length)}`,
            `处理模式: ${processByLine.value ? '按行' : '整体'}`,
            '',
            preview,
        ].join('\n');
    }
    catch (err) {
        outputText.value = `编码/解码结果:\n${result}\n\n❌ 写入文件失败: ${err.message}`;
    }
}
/**
 * 构造文件哈希结果的展示文本。
 * @param {string} hashVal - 十六进制哈希字符串
 * @returns {string}
 */
function buildFileHashResult(hashVal) {
    const display = displayFormat.value !== 'text'
        ? (0, encodingTool_1.convertDisplayFormat)(hashVal.toUpperCase(), displayFormat.value)
        : hashVal.toUpperCase();
    return [
        `文件: ${fileName.value}`,
        `大小: ${fileSizeText.value}`,
        `创建时间: ${(0, encodingTool_1.formatDateTime)(fileCreateTime.value)}`,
        `修改时间: ${(0, encodingTool_1.formatDateTime)(fileModifyTime.value)}`,
        `${selectedMethod.value.toUpperCase()}: ${display}`,
    ].join('\n');
}
// ═══════════════════════════════════════════════════════════════
// 文件拖放
// ═══════════════════════════════════════════════════════════════
/**
 * 处理文件拖放事件，进入文件模式。
 * @param {DragEvent} e
 */
function handleFileDrop(e) {
    const file = e.dataTransfer?.files?.[0];
    if (file?.path) {
        enterFileMode(`file:///${file.path}`);
    }
}
// ═══════════════════════════════════════════════════════════════
// 右键菜单
// ═══════════════════════════════════════════════════════════════
/**
 * 显示右键菜单，同时捕获当前选中文本。
 * @param {MouseEvent} event
 * @param {'input'|'output'} target
 */
function showContextMenu(event, target) {
    const textarea = target === 'input'
        ? inputTextareaRef.value
        : outputTextareaRef.value;
    const sel = textarea
        ? textarea.value.substring(textarea.selectionStart, textarea.selectionEnd)
        : '';
    contextMenu.value = {
        show: true,
        x: event.clientX,
        y: event.clientY,
        target,
        selectedText: sel,
    };
}
/** 关闭右键菜单 */
function closeContextMenu() {
    contextMenu.value.show = false;
}
/** 切换处理模式（按行 / 整体） */
function toggleProcessMode() {
    processByLine.value = !processByLine.value;
    outputText.value = `处理模式已切换为：${processByLine.value ? '按行处理' : '整体处理'}`;
    closeContextMenu();
}
/**
 * 处理右键菜单操作，统一入口。
 * 特殊操作（save_to_file / field_deduplicate）单独处理，其余交给 textOperations。
 *
 * @param {string} action
 */
async function handleMenuAction(action) {
    const target = contextMenu.value.target;
    const targetText = target === 'input'
        ? inputText.value
        : outputText.value;
    closeContextMenu();
    // ── 特殊：复制到输入框 ──
    if (action === 'copy_to_input') {
        inputText.value = outputText.value;
        return;
    }
    // ── 特殊：保存到文件 ──
    if (action === 'save_to_file') {
        await handleSaveToFile(targetText, target);
        return;
    }
    // ── 特殊：字段去重（需要弹出对话框询问字段名） ──
    if (action === 'field_deduplicate') {
        await handleFieldDeduplicate(targetText, target);
        return;
    }
    // ── 通用文本操作 ──
    try {
        const { result } = (0, textOperations_1.applyTextOperation)(targetText, action, {
            keyword: contextMenu.value.selectedText,
            additional: additionalText.value,
        });
        await applyResult(result, target);
    }
    catch (err) {
        outputText.value = `❌ ${err.message}`;
    }
}
/**
 * 处理"保存到文件"操作。
 * 文件模式下直接覆盖原文件（带备份），否则弹出对话框询问保存路径。
 *
 * @param {string} content
 * @param {'input'|'output'} source
 */
async function handleSaveToFile(content, source) {
    if (isFileMode.value && filePath.value) {
        await saveResultToFile(content);
        return;
    }
    // 非文件模式：弹对话框询问保存路径
    showDialog('保存到文件', '请输入完整的文件保存路径（含文件名）：', 'C:\\Users\\用户名\\Desktop\\output.txt', async (savePath) => {
        if (!savePath) {
            alert_1.$alert.warning('提示', '未输入保存路径');
            return;
        }
        try {
            const bytes = await (0, encodingTool_1.AutoToEncode)(content, outEncoding.value, '');
            await (0, fileOperations_1.writeFileDirect)(savePath, bytes);
            outputText.value = [
                `✅ 文件已保存`,
                `路径: ${savePath}`,
                `编码: ${outEncoding.value}`,
                `大小: ${(0, encodingTool_1.formatFileSize)(bytes.length)}`,
                `行数: ${content.split('\n').length} 行`,
            ].join('\n');
        }
        catch (err) {
            alert_1.$alert.error('保存失败', err.message);
        }
    });
}
/**
 * 处理"字段去重"操作，需要弹对话框让用户输入字段名。
 *
 * @param {string} text
 * @param {'input'|'output'} target
 */
async function handleFieldDeduplicate(text, target) {
    if (!additionalText.value) {
        outputText.value = '❌ 请先在附加框输入列分隔符（如逗号、制表符 \\t 等）';
        return;
    }
    const delimiter = additionalText.value;
    const { headers } = (0, textOperations_1.parseTable)(text, delimiter);
    showDialog('字段去重', `当前表头：${headers.join(', ')}\n\n请输入要去重的字段名称（多个字段用英文逗号分隔）：`, '例如：姓名,手机号', async (fieldInput) => {
        if (!fieldInput) {
            outputText.value = '已取消字段去重';
            return;
        }
        try {
            const fieldNames = fieldInput.split(',').map((s) => s.trim()).filter(Boolean);
            const { result, stats } = (0, textOperations_1.fieldDeduplicate)(text, delimiter, fieldNames);
            const summary = [
                `/* 去重完成 */`,
                `/* 使用字段：${stats.fields} */`,
                `/* 原始行数：${stats.total} 行 */`,
                `/* 去重后：${stats.after} 行 */`,
                `/* 删除重复：${stats.removed} 行 */`,
            ].join('\n');
            await applyResult(result + '\n\n' + summary, target);
        }
        catch (err) {
            outputText.value = `❌ 字段去重失败: ${err.message}`;
        }
    });
}
/**
 * 将处理结果写回对应的文本框，文件模式下同时保存到文件。
 *
 * @param {string} result
 * @param {'input'|'output'} target
 */
async function applyResult(result, target) {
    // 文件模式下，对输入框的操作同步保存到文件
    if (target === 'input' && isFileMode.value && filePath.value) {
        try {
            const bytes = await (0, encodingTool_1.AutoToEncode)(result, outEncoding.value, '');
            const { backupPath } = await (0, fileOperations_1.writeFileWithBackup)(filePath.value, bytes);
            outputText.value = [
                `✅ 处理完成，已保存到原文件（已自动备份）`,
                `备份: ${backupPath}`,
                `大小: ${(0, encodingTool_1.formatFileSize)(bytes.length)}`,
                `行数: ${result.split('\n').length} 行`,
                '',
                result.substring(0, 1000) + (result.length > 1000 ? '\n...(内容过长)' : ''),
            ].join('\n');
        }
        catch (err) {
            outputText.value = `❌ 写入文件失败: ${err.message}\n\n处理结果:\n${result.substring(0, 1000)}`;
        }
    }
    else {
        if (target === 'input')
            inputText.value = result;
        else
            outputText.value = result;
    }
}
// ═══════════════════════════════════════════════════════════════
// 对话框
// ═══════════════════════════════════════════════════════════════
/**
 * 显示自定义输入对话框。
 * @param {string} title
 * @param {string} message
 * @param {string} placeholder
 * @param {Function} callback - 用户确认后的回调 (value: string) => void
 */
function showDialog(title, message, placeholder, callback) {
    dialog.value = { show: true, title, message, placeholder, value: '', callback };
    (0, vue_1.nextTick)(() => dialogInputRef.value?.focus());
}
/** 关闭对话框 */
function closeDialog() {
    dialog.value = { show: false, title: '', message: '', placeholder: '', value: '', callback: null };
}
/** 确认对话框，触发回调 */
function confirmDialog() {
    dialog.value.callback?.(dialog.value.value);
    closeDialog();
}
// ═══════════════════════════════════════════════════════════════
// 监听器：自动检测输入是否为 file:// URL
// ═══════════════════════════════════════════════════════════════
(0, vue_1.watch)(inputText, (val) => {
    if ((0, fileOperations_1.isFileUrl)(val)) {
        enterFileMode(val);
    }
    else if (isFileMode.value && !(0, fileOperations_1.isFileUrl)(filePath.value)) {
        // 用户手动清空了文件路径，退出文件模式
        isFileMode.value = false;
        filePath.value = '';
    }
});
// ═══════════════════════════════════════════════════════════════
// 生命周期
// ═══════════════════════════════════════════════════════════════
(0, vue_1.onMounted)(async () => {
    // 注册全局鼠标事件（分隔条拖动 + 右键菜单关闭）
    document.addEventListener('mousemove', onMouseMove);
    document.addEventListener('mouseup', stopResize);
    // 加载编码列表
    try {
        const groups = await (0, encodingTool_1.getEncodingType)(['Auto']); // 可根据需要排除某些选项
        if (groups?.length)
            encodingGroups.value = groups;
    }
    catch (err) {
        console.error('[EncodingDecoder] 加载编码列表失败:', err);
    }
});
(0, vue_1.onUnmounted)(() => {
    document.removeEventListener('mousemove', onMouseMove);
    document.removeEventListener('mouseup', stopResize);
});
const __VLS_ctx = {
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
/** @type {__VLS_StyleScopedClasses['select-input']} */ ;
/** @type {__VLS_StyleScopedClasses['file-close-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['file-close-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['file-close-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['file-close-btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['mode-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['control-panel']} */ ;
/** @type {__VLS_StyleScopedClasses['input-section']} */ ;
/** @type {__VLS_StyleScopedClasses['output-section']} */ ;
/** @type {__VLS_StyleScopedClasses['additional-input']} */ ;
/** @type {__VLS_StyleScopedClasses['text-area']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-group-title']} */ ;
/** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
/** @type {__VLS_StyleScopedClasses['dialog-close']} */ ;
/** @type {__VLS_StyleScopedClasses['dialog-close']} */ ;
/** @type {__VLS_StyleScopedClasses['dialog-close']} */ ;
/** @type {__VLS_StyleScopedClasses['dialog-close']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onClick: (__VLS_ctx.closeContextMenu) },
    ...{ class: "encoding-decoder" },
});
/** @type {__VLS_StyleScopedClasses['encoding-decoder']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onClick: () => { } },
    ...{ class: "control-panel" },
});
/** @type {__VLS_StyleScopedClasses['control-panel']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "control-group" },
});
/** @type {__VLS_StyleScopedClasses['control-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ctrl-label" },
});
/** @type {__VLS_StyleScopedClasses['ctrl-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (__VLS_ctx.selectedMethod),
    ...{ class: "select-input" },
});
/** @type {__VLS_StyleScopedClasses['select-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "all",
    disabled: (__VLS_ctx.isFileMode),
});
(__VLS_ctx.isFileMode ? '(文件模式不支持)' : '');
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "base64",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "url",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "url_alphanum",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "html",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "unicode",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "ansi_usc2",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "binary",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "decimal",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "hex_0x_continuous",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "hex_continuous",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "hex_0x_space",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "hex_space",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "u_encode_16",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "u_encode_10",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "ansi_to_unicode",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "to_uppercase",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "to_lowercase",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "to_bytes",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "to_timestamp_10",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "to_timestamp_13",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    disabled: true,
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "md5_32",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "md5_16",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "sha1",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "sha256",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "sha384",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "sha512",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "sha3_256",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "sha3_512",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "crc32",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    disabled: true,
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "regex",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "json_format",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "js_format",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "control-group" },
});
/** @type {__VLS_StyleScopedClasses['control-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ctrl-label" },
    title: "指定输入文本/字节流的字符编码，影响字节级操作的解释方式",
});
/** @type {__VLS_StyleScopedClasses['ctrl-label']} */ ;
const __VLS_0 = EncodingMenu_vue_1.default;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent1(__VLS_0, new __VLS_0({
    modelValue: (__VLS_ctx.inEncoding),
    options: (__VLS_ctx.encodingGroups),
}));
const __VLS_2 = __VLS_1({
    modelValue: (__VLS_ctx.inEncoding),
    options: (__VLS_ctx.encodingGroups),
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "control-group" },
});
/** @type {__VLS_StyleScopedClasses['control-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ctrl-label" },
    title: "结果写入文件时使用的目标编码",
});
/** @type {__VLS_StyleScopedClasses['ctrl-label']} */ ;
const __VLS_5 = EncodingMenu_vue_1.default;
// @ts-ignore
const __VLS_6 = __VLS_asFunctionalComponent1(__VLS_5, new __VLS_5({
    modelValue: (__VLS_ctx.outEncoding),
    options: (__VLS_ctx.encodingGroups),
}));
const __VLS_7 = __VLS_6({
    modelValue: (__VLS_ctx.outEncoding),
    options: (__VLS_ctx.encodingGroups),
}, ...__VLS_functionalComponentArgsRest(__VLS_6));
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "control-group" },
});
/** @type {__VLS_StyleScopedClasses['control-group']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.label, __VLS_intrinsics.label)({
    ...{ class: "ctrl-label" },
    title: "控制最终输出的显示格式",
});
/** @type {__VLS_StyleScopedClasses['ctrl-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.select, __VLS_intrinsics.select)({
    value: (__VLS_ctx.displayFormat),
    ...{ class: "select-input" },
});
/** @type {__VLS_StyleScopedClasses['select-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "text",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "hex",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "binary",
});
__VLS_asFunctionalElement1(__VLS_intrinsics.option, __VLS_intrinsics.option)({
    value: "bytes",
});
if (__VLS_ctx.isFileMode) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "file-info-bar" },
    });
    /** @type {__VLS_StyleScopedClasses['file-info-bar']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "file-icon" },
    });
    /** @type {__VLS_StyleScopedClasses['file-icon']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "file-name" },
        title: (__VLS_ctx.filePath),
    });
    /** @type {__VLS_StyleScopedClasses['file-name']} */ ;
    (__VLS_ctx.fileName);
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
        ...{ class: "file-size" },
    });
    /** @type {__VLS_StyleScopedClasses['file-size']} */ ;
    (__VLS_ctx.fileSizeText);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.clearFileMode) },
        ...{ class: "file-close-btn" },
        title: "退出文件模式",
    });
    /** @type {__VLS_StyleScopedClasses['file-close-btn']} */ ;
}
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "action-buttons" },
});
/** @type {__VLS_StyleScopedClasses['action-buttons']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.handleEncode) },
    ...{ class: "btn btn-encode" },
    disabled: (__VLS_ctx.processing),
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-encode']} */ ;
(__VLS_ctx.processing ? '处理中...' : '编码');
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.handleDecode) },
    ...{ class: "btn btn-decode" },
    disabled: (__VLS_ctx.processing),
});
/** @type {__VLS_StyleScopedClasses['btn']} */ ;
/** @type {__VLS_StyleScopedClasses['btn-decode']} */ ;
(__VLS_ctx.processing ? '处理中...' : '解码');
__VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
    ...{ onClick: (__VLS_ctx.toggleProcessMode) },
    ...{ class: "mode-badge" },
    ...{ class: ({ 'mode-byline': __VLS_ctx.processByLine }) },
    title: "点击切换按行/整体处理模式",
});
/** @type {__VLS_StyleScopedClasses['mode-badge']} */ ;
/** @type {__VLS_StyleScopedClasses['mode-byline']} */ ;
(__VLS_ctx.processByLine ? '📋 按行' : '📄 整体');
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "input-section" },
    ...{ style: (__VLS_ctx.inputSectionStyle) },
});
/** @type {__VLS_StyleScopedClasses['input-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "section-header" },
});
/** @type {__VLS_StyleScopedClasses['section-header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "section-label" },
});
/** @type {__VLS_StyleScopedClasses['section-label']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.input)({
    value: (__VLS_ctx.additionalText),
    type: "text",
    ...{ class: "additional-input" },
    placeholder: "正则表达式 / 行分隔符 / 前缀 / 后缀...",
});
/** @type {__VLS_StyleScopedClasses['additional-input']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea)({
    ...{ onDrop: (__VLS_ctx.handleFileDrop) },
    ...{ onDragover: () => { } },
    ...{ onContextmenu: (...[$event]) => {
            __VLS_ctx.showContextMenu($event, 'input');
            // @ts-ignore
            [closeContextMenu, selectedMethod, isFileMode, isFileMode, isFileMode, inEncoding, encodingGroups, encodingGroups, outEncoding, displayFormat, filePath, fileName, fileSizeText, clearFileMode, handleEncode, processing, processing, processing, processing, handleDecode, toggleProcessMode, processByLine, processByLine, inputSectionStyle, additionalText, handleFileDrop, showContextMenu,];
        } },
    value: (__VLS_ctx.inputText),
    ref: "inputTextareaRef",
    ...{ class: "text-area" },
    placeholder: "输入文本，或将文件拖入此处...",
});
/** @type {__VLS_StyleScopedClasses['text-area']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ onMousedown: (__VLS_ctx.startResize) },
    ...{ class: "resizer" },
    ...{ class: ({ 'resizer--dragging': __VLS_ctx.isDragging }) },
    title: "拖动调整输入/输出区域高度比例",
});
/** @type {__VLS_StyleScopedClasses['resizer']} */ ;
/** @type {__VLS_StyleScopedClasses['resizer--dragging']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({
    ...{ class: "resizer-icon" },
});
/** @type {__VLS_StyleScopedClasses['resizer-icon']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "output-section" },
    ...{ style: (__VLS_ctx.outputSectionStyle) },
});
/** @type {__VLS_StyleScopedClasses['output-section']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea)({
    ...{ onContextmenu: (...[$event]) => {
            __VLS_ctx.showContextMenu($event, 'output');
            // @ts-ignore
            [showContextMenu, inputText, startResize, isDragging, outputSectionStyle,];
        } },
    value: (__VLS_ctx.outputText),
    ref: "outputTextareaRef",
    ...{ class: "text-area text-area--output" },
    placeholder: "转换结果将显示在此处...",
    readonly: true,
});
/** @type {__VLS_StyleScopedClasses['text-area']} */ ;
/** @type {__VLS_StyleScopedClasses['text-area--output']} */ ;
let __VLS_10;
/** @ts-ignore @type { | typeof __VLS_components.Teleport | typeof __VLS_components.Teleport} */
Teleport;
// @ts-ignore
const __VLS_11 = __VLS_asFunctionalComponent1(__VLS_10, new __VLS_10({
    to: "body",
}));
const __VLS_12 = __VLS_11({
    to: "body",
}, ...__VLS_functionalComponentArgsRest(__VLS_11));
const { default: __VLS_15 } = __VLS_13.slots;
if (__VLS_ctx.contextMenu.show) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "context-menu" },
        ...{ style: (__VLS_ctx.contextMenuStyle) },
    });
    /** @type {__VLS_StyleScopedClasses['context-menu']} */ ;
    if (__VLS_ctx.contextMenu.target === 'input' && __VLS_ctx.isFileMode) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "menu-tip" },
        });
        /** @type {__VLS_StyleScopedClasses['menu-tip']} */ ;
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "menu-group-title" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-group-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.toggleProcessMode) },
        ...{ class: "menu-item" },
        ...{ class: ({ 'menu-item--active': __VLS_ctx.processByLine }) },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    /** @type {__VLS_StyleScopedClasses['menu-item--active']} */ ;
    (__VLS_ctx.processByLine ? '✓ 按行处理' : '○ 按整体处理');
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "menu-group-title" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-group-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('save_to_file');
                // @ts-ignore
                [isFileMode, toggleProcessMode, processByLine, processByLine, outputText, contextMenu, contextMenu, contextMenuStyle, handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    if (__VLS_ctx.contextMenu.target === 'output') {
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.show))
                        return;
                    if (!(__VLS_ctx.contextMenu.target === 'output'))
                        return;
                    __VLS_ctx.handleMenuAction('copy_to_input');
                    // @ts-ignore
                    [contextMenu, handleMenuAction,];
                } },
            ...{ class: "menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "menu-group-title" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-group-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('reverse_text');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('get_current_time');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "menu-group-title" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-group-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('remove_duplicate_lines');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('remove_empty_lines');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('trim_lines');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('remove_all_spaces');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    if (__VLS_ctx.contextMenu.selectedText) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
            ...{ class: "menu-group-title" },
        });
        /** @type {__VLS_StyleScopedClasses['menu-group-title']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.show))
                        return;
                    if (!(__VLS_ctx.contextMenu.selectedText))
                        return;
                    __VLS_ctx.handleMenuAction('delete_lines_with_selection');
                    // @ts-ignore
                    [contextMenu, handleMenuAction,];
                } },
            ...{ class: "menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.show))
                        return;
                    if (!(__VLS_ctx.contextMenu.selectedText))
                        return;
                    __VLS_ctx.handleMenuAction('keep_lines_with_selection');
                    // @ts-ignore
                    [handleMenuAction,];
                } },
            ...{ class: "menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.show))
                        return;
                    if (!(__VLS_ctx.contextMenu.selectedText))
                        return;
                    __VLS_ctx.handleMenuAction('get_left_of_selection');
                    // @ts-ignore
                    [handleMenuAction,];
                } },
            ...{ class: "menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
        __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.contextMenu.show))
                        return;
                    if (!(__VLS_ctx.contextMenu.selectedText))
                        return;
                    __VLS_ctx.handleMenuAction('get_right_of_selection');
                    // @ts-ignore
                    [handleMenuAction,];
                } },
            ...{ class: "menu-item" },
        });
        /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "menu-group-title" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-group-title']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('add_prefix');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('add_suffix');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('capitalize_first');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('lowercase_first');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.contextMenu.show))
                    return;
                __VLS_ctx.handleMenuAction('field_deduplicate');
                // @ts-ignore
                [handleMenuAction,];
            } },
        ...{ class: "menu-item" },
    });
    /** @type {__VLS_StyleScopedClasses['menu-item']} */ ;
}
// @ts-ignore
[];
var __VLS_13;
let __VLS_16;
/** @ts-ignore @type { | typeof __VLS_components.Teleport | typeof __VLS_components.Teleport} */
Teleport;
// @ts-ignore
const __VLS_17 = __VLS_asFunctionalComponent1(__VLS_16, new __VLS_16({
    to: "body",
}));
const __VLS_18 = __VLS_17({
    to: "body",
}, ...__VLS_functionalComponentArgsRest(__VLS_17));
const { default: __VLS_21 } = __VLS_19.slots;
if (__VLS_ctx.dialog.show) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: (__VLS_ctx.closeDialog) },
        ...{ class: "dialog-overlay" },
    });
    /** @type {__VLS_StyleScopedClasses['dialog-overlay']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ onClick: () => { } },
        ...{ class: "dialog-box" },
    });
    /** @type {__VLS_StyleScopedClasses['dialog-box']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "dialog-header" },
    });
    /** @type {__VLS_StyleScopedClasses['dialog-header']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.span, __VLS_intrinsics.span)({});
    (__VLS_ctx.dialog.title);
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.closeDialog) },
        ...{ class: "dialog-close" },
    });
    /** @type {__VLS_StyleScopedClasses['dialog-close']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "dialog-body" },
    });
    /** @type {__VLS_StyleScopedClasses['dialog-body']} */ ;
    if (__VLS_ctx.dialog.message) {
        __VLS_asFunctionalElement1(__VLS_intrinsics.p, __VLS_intrinsics.p)({
            ...{ class: "dialog-message" },
        });
        /** @type {__VLS_StyleScopedClasses['dialog-message']} */ ;
        (__VLS_ctx.dialog.message);
    }
    __VLS_asFunctionalElement1(__VLS_intrinsics.input)({
        ...{ onKeyup: (__VLS_ctx.confirmDialog) },
        value: (__VLS_ctx.dialog.value),
        type: "text",
        ...{ class: "dialog-input" },
        placeholder: (__VLS_ctx.dialog.placeholder),
        ref: "dialogInputRef",
    });
    /** @type {__VLS_StyleScopedClasses['dialog-input']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: "dialog-footer" },
    });
    /** @type {__VLS_StyleScopedClasses['dialog-footer']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.closeDialog) },
        ...{ class: "dialog-btn dialog-btn--cancel" },
    });
    /** @type {__VLS_StyleScopedClasses['dialog-btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['dialog-btn--cancel']} */ ;
    __VLS_asFunctionalElement1(__VLS_intrinsics.button, __VLS_intrinsics.button)({
        ...{ onClick: (__VLS_ctx.confirmDialog) },
        ...{ class: "dialog-btn dialog-btn--confirm" },
    });
    /** @type {__VLS_StyleScopedClasses['dialog-btn']} */ ;
    /** @type {__VLS_StyleScopedClasses['dialog-btn--confirm']} */ ;
}
// @ts-ignore
[dialog, dialog, dialog, dialog, dialog, dialog, closeDialog, closeDialog, closeDialog, confirmDialog, confirmDialog,];
var __VLS_19;
// @ts-ignore
[];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({});
exports.default = {};
//# sourceMappingURL=encodingDecoding.vue.js.map