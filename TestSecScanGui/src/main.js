"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
const vue_1 = require("vue");
const App_vue_1 = __importDefault(require("./App.vue"));
const vue_i18n_1 = require("vue-i18n");
const en_json_1 = __importDefault(require("../GuiConfig/language/en.json"));
const cn_json_1 = __importDefault(require("../GuiConfig/language/cn.json"));
const messages = {
    en: en_json_1.default,
    cn: cn_json_1.default,
};
const i18n = (0, vue_i18n_1.createI18n)({
    locale: 'cn',
    messages,
});
const app = (0, vue_1.createApp)(App_vue_1.default);
app.use(i18n);
app.mount('#app');
//# sourceMappingURL=main.js.map