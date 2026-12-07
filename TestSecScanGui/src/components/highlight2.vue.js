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
const codemirror_1 = __importDefault(require("codemirror"));
require("codemirror/lib/codemirror.css");
require("codemirror/mode/http/http.js");
require("codemirror/mode/javascript/javascript.js");
require("codemirror/mode/xml/xml.js");
require("codemirror/mode/htmlmixed/htmlmixed.js");
require("codemirror/theme/monokai.css");
require("codemirror/theme/material.css");
require("codemirror/addon/edit/closebrackets.js");
require("codemirror/addon/edit/matchbrackets.js");
require("codemirror/addon/dialog/dialog.js");
require("codemirror/addon/dialog/dialog.css");
require("codemirror/addon/search/searchcursor.js");
require("codemirror/addon/search/search.js");
require("codemirror/addon/fold/foldcode.js");
require("codemirror/addon/fold/foldgutter.js");
require("codemirror/addon/fold/foldgutter.css");
require("codemirror/addon/fold/brace-fold.js");
const editorElement = (0, vue_1.ref)(null);
const editorHeight = (0, vue_1.ref)(400);
const selectedTheme = (0, vue_1.ref)('default');
const selectedMode = (0, vue_1.ref)('http');
const isReadonly = (0, vue_1.ref)(false);
const message = (0, vue_1.ref)('');
const messageType = (0, vue_1.ref)('success');
let editor = null;
let markers = [];
let highlightTimer = 0;
function clearAllMarks() {
    if (!markers || markers.length === 0)
        return;
    for (const m of markers) {
        try {
            m.clear();
        }
        catch (e) { }
    }
    markers = [];
}
function posFromIndex(idx) {
    return editor.posFromIndex(idx);
}
function addMarker(fromIdx, toIdx, className) {
    try {
        const from = posFromIndex(fromIdx);
        const to = posFromIndex(toIdx);
        const marker = editor.markText(from, to, { className });
        markers.push(marker);
    }
    catch (e) { }
}
function scheduleHighlight() {
    if (highlightTimer)
        clearTimeout(highlightTimer);
    highlightTimer = setTimeout(() => { applyCustomHighlight(); }, 150);
}
async function createEditor() {
    await (0, vue_1.nextTick)();
    editor = codemirror_1.default.fromTextArea(editorElement.value, {
        mode: 'http',
        theme: 'default',
        lineNumbers: true,
        lineWrapping: true,
        autoCloseBrackets: true,
        matchBrackets: true,
        foldGutter: true,
        gutters: ['CodeMirror-linenumbers', 'CodeMirror-foldgutter'],
        readOnly: false,
        scrollbarStyle: 'native',
        extraKeys: {
            'Ctrl-Space': 'autocomplete',
            'F11': (cm) => cm.setOption('fullScreen', !cm.getOption('fullScreen')),
            'Esc': (cm) => { if (cm.getOption('fullScreen'))
                cm.setOption('fullScreen', false); }
        }
    });
    editor.setSize('100%', editorHeight.value);
    editor.on('change', scheduleHighlight);
    loadSample();
    showMessage('编辑器加载成功！', 'success');
}
// 判断数据类型，返回 'json' / 'form' / 'html' / 'url'
function detectContentType(text) {
    const ctMatch = text.match(/^Content-Type:\s*([^\r\n]+)/im);
    if (!ctMatch)
        return 'url';
    const ct = ctMatch[1].toLowerCase();
    if (ct.includes('json'))
        return 'json';
    if (ct.includes('x-www-form-urlencoded'))
        return 'form';
    if (ct.includes('html') || ct.includes('xml'))
        return 'html';
    return 'url';
}
function applyCustomHighlight() {
    if (!editor)
        return;
    clearAllMarks();
    const text = editor.getValue();
    if (!text)
        return;
    const methodRegex = /^(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD|TRACE|CONNECT)\b/igm;
    let m;
    while ((m = methodRegex.exec(text)) !== null) {
        addMarker(m.index, m.index + m[0].length, 'http-method-highlight');
    }
    if (detectContentType(text) === 'json') {
        const jsonKeyRegex = /"([^"\\]*(\\.[^"\\]*)*)"\s*:/g;
        while ((m = jsonKeyRegex.exec(text)) !== null) {
            const innerKeyMatch = /"([^"\\]*(\\.[^"\\]*)*)"/.exec(m[0]);
            if (innerKeyMatch) {
                const innerStart = m.index + m[0].indexOf(innerKeyMatch[0]);
                const innerEnd = innerStart + innerKeyMatch[0].length;
                addMarker(innerStart, innerEnd, 'json-key-highlight');
            }
        }
        const jsonValueRegex = /:\s*"([^"\\]*(\\.[^"\\]*)*)"/g;
        while ((m = jsonValueRegex.exec(text)) !== null) {
            const start = m.index + m[0].indexOf('"');
            const end = start + m[1].length + 2;
            addMarker(start, end, 'json-value-highlight');
        }
        const jsonOtherValueRegex = /:\s*([-+]?\d+(\.\d+)?([eE][-+]?\d+)?|true|false|null)/g;
        while ((m = jsonOtherValueRegex.exec(text)) !== null) {
            const start = m.index + m[0].indexOf(m[1]);
            const end = start + m[1].length;
            addMarker(start, end, 'json-value-highlight');
        }
    }
    const cookieRegex = /^(?:Cookie|Set-Cookie)\s*:\s*(.*)$/gim;
    while ((m = cookieRegex.exec(text)) !== null) {
        const content = m[1];
        let offset = text.indexOf(content, m.index);
        const parts = content.split(';');
        let cursor = offset;
        for (let part of parts) {
            const trimmed = part.trim();
            if (!trimmed) {
                cursor += part.length + 1;
                continue;
            }
            const eq = trimmed.indexOf('=');
            if (eq > -1) {
                const key = trimmed.substring(0, eq).trim();
                const val = trimmed.substring(eq + 1).trim();
                const keyIdx = text.indexOf(key, cursor);
                if (keyIdx !== -1)
                    addMarker(keyIdx, keyIdx + key.length, 'cookie-param-highlight');
                const eqIdx = keyIdx + key.length;
                const valIdx = text.indexOf(val, eqIdx);
                if (valIdx !== -1)
                    addMarker(valIdx, valIdx + val.length, 'cookie-value-highlight');
            }
            cursor += part.length + 1;
        }
    }
    if (detectContentType(text) === 'form' || detectContentType(text) === 'url') {
        const kvRegex = /([A-Za-z0-9_\-\.%]+)=([^&\s\r\n;<>]+)/g;
        while ((m = kvRegex.exec(text)) !== null) {
            const full = m[0];
            const key = m[1];
            const val = m[2];
            const keyIdx = m.index;
            const valIdx = keyIdx + full.indexOf('=') + 1;
            addMarker(keyIdx, keyIdx + key.length, 'post-param-highlight');
            addMarker(valIdx, valIdx + val.length, 'post-value-highlight');
        }
    }
    if (detectContentType(text) === 'html') {
        const tagRegex = /<\/?[a-zA-Z0-9\-]+/g;
        while ((m = tagRegex.exec(text)) !== null) {
            addMarker(m.index, m.index + m[0].length, 'html-tag-highlight');
        }
        const attrRegex = /\s([a-zA-Z\-]+)=/g;
        while ((m = attrRegex.exec(text)) !== null) {
            addMarker(m.index + 1, m.index + 1 + m[1].length, 'html-attr-highlight');
        }
        const attrValRegex = /=\s*"[^"]*"/g;
        while ((m = attrValRegex.exec(text)) !== null) {
            const start = m.index + m[0].indexOf('"');
            const end = start + m[0].length - m[0].indexOf('"');
            addMarker(start, end, 'html-attr-value-highlight');
        }
    }
}
function loadSample() {
    if (!editor)
        return;
    const sample = `POST /api/login HTTP/1.1
Host: api.example.com
Content-Type: application/json
Authorization: Bearer eyJhbGciOi...
Cookie: sessionId=abc123; userToken=xyz789; theme=dark; lang=zh-CN
User-Agent: MyApp/1.0.0

{
  "username": "admin",
  "password": "123456",
  "remember": true,
  "profile": {
    "name": "张三",
    "email": "zhangsan@example.com",
    "age": 30
  }
}

GET /api/users?page=1&limit=10&filter=active HTTP/1.1
Host: api.example.com

POST /api/upload HTTP/1.1
Host: api.example.com
Content-Type: text/html

<div class="container">
  <h1>标题</h1>
  <p>这是一个HTML示例</p>
</div>`;
    editor.setValue(sample);
    scheduleHighlight();
    showMessage('示例数据已加载', 'success');
}
// 其余函数（clearEditor / formatJson / copyContent / changeTheme / toggleReadonly / updateHeight / showMessage）保持原来逻辑
function clearEditor() { if (!editor)
    return; editor.setValue(''); clearAllMarks(); showMessage('编辑器已清空', 'success'); }
function formatJson() {
    if (!editor)
        return;
    try {
        const content = editor.getValue();
        // 简单按你的逻辑格式化 JSON 块（可复用你原先的）
        const lines = content.split('\n');
        let result = [];
        let inJson = false;
        let jsonLines = [];
        let braceCount = 0;
        for (let line of lines) {
            const trimmed = line.trim();
            if (trimmed.startsWith('{') && !inJson) {
                inJson = true;
                jsonLines = [line];
                braceCount = (line.match(/\{/g) || []).length - (line.match(/\}/g) || []).length;
            }
            else if (inJson) {
                jsonLines.push(line);
                braceCount += (line.match(/\{/g) || []).length;
                braceCount -= (line.match(/\}/g) || []).length;
                if (braceCount === 0) {
                    try {
                        const jsonStr = jsonLines.join('\n');
                        const parsed = JSON.parse(jsonStr);
                        const formatted = JSON.stringify(parsed, null, 2);
                        result.push(formatted);
                        inJson = false;
                        jsonLines = [];
                    }
                    catch (e) {
                        result.push(...jsonLines);
                        inJson = false;
                        jsonLines = [];
                    }
                }
            }
            else {
                result.push(line);
            }
        }
        if (jsonLines.length > 0)
            result.push(...jsonLines);
        editor.setValue(result.join('\n'));
        scheduleHighlight();
        showMessage('JSON格式化完成', 'success');
    }
    catch (error) {
        showMessage('格式化失败: ' + error.message, 'error');
    }
}
async function copyContent() {
    if (!editor)
        return;
    try {
        await navigator.clipboard.writeText(editor.getValue());
        showMessage('内容已复制到剪贴板', 'success');
    }
    catch (e) {
        showMessage('复制失败', 'error');
    }
}
function changeTheme() { if (!editor)
    return; editor.setOption('theme', selectedTheme.value); scheduleHighlight(); }
function toggleReadonly() { if (!editor)
    return; editor.setOption('readOnly', isReadonly.value); showMessage(isReadonly.value ? '已开启只读模式' : '已关闭只读模式', 'success'); }
function updateHeight() { if (!editor)
    return; editor.setSize('100%', editorHeight.value); }
function showMessage(text, type = 'success') { message.value = text; messageType.value = type; setTimeout(() => { message.value = ''; }, 3000); }
(0, vue_1.onMounted)(() => { createEditor(); });
(0, vue_1.onUnmounted)(() => { if (editor)
    editor.toTextArea(); });
const __VLS_exposed = {
    getValue: () => editor ? editor.getValue() : '',
    setValue: (value) => { if (editor) {
        editor.setValue(value);
        scheduleHighlight();
    } },
    clear: clearEditor,
    format: formatJson,
    focus: () => { if (editor)
        editor.focus(); }
};
defineExpose(__VLS_exposed);
const __VLS_ctx = {
    ...{},
    ...{},
};
let __VLS_components;
let __VLS_intrinsics;
let __VLS_directives;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "http-editor-container" },
});
/** @type {__VLS_StyleScopedClasses['http-editor-container']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "header" },
});
/** @type {__VLS_StyleScopedClasses['header']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.h3, __VLS_intrinsics.h3)({});
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "controls" },
});
/** @type {__VLS_StyleScopedClasses['controls']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
    ...{ class: "editor-wrapper" },
    ...{ style: ({ height: __VLS_ctx.editorHeight + 'px' }) },
});
/** @type {__VLS_StyleScopedClasses['editor-wrapper']} */ ;
__VLS_asFunctionalElement1(__VLS_intrinsics.textarea, __VLS_intrinsics.textarea)({
    ref: "editorElement",
});
if (__VLS_ctx.message) {
    __VLS_asFunctionalElement1(__VLS_intrinsics.div, __VLS_intrinsics.div)({
        ...{ class: (['message', __VLS_ctx.messageType]) },
    });
    /** @type {__VLS_StyleScopedClasses['message']} */ ;
    (__VLS_ctx.message);
}
// @ts-ignore
[editorHeight, message, message, messageType,];
const __VLS_export = (await Promise.resolve().then(() => __importStar(require('vue')))).defineComponent({
    setup: () => __VLS_exposed,
});
exports.default = {};
//# sourceMappingURL=highlight2.vue.js.map