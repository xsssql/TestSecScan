package scanVuln

// configExposureKeywords_test.go —— 配置泄露类匹配关键字的判别力护栏（2026-11-21）
//
// 口径变更（用户决策）：弱匹配器不再用运行时守卫抑制，而是**修模版关键字本身**——
// 匹配规则必须选"漏洞态特有"的强特征（键值对、dump 结构），用 AND 组合，
// 登录页/404 页/普通文章页上天然存在的词（password/username/管理登录…）不允许出现在
// 正向判据里。
//
// 本测试把"重写后的配置泄露判据"的判别力钉死：加载语料里重写后的代表模版
// （vuln-Tss-4575，原 9 词 contains_any 弱判据 → 单条组合正则），
// 验证 ——
//   命中：wp-config.php / .env / jdbc properties / yml / JSON 用户记录 / SQL dump；
//   不命中：登录页 HTML（表单字段）/ 登录页 JS（空值/变量值）/ Apache 404 页 /
//           只"提到 password"而无键值对的文章正文。

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// repairedTemplate 最小解码结构（跨模块不能引控制器侧结构体，字段按需镜像；
// yaml tag 必须显式——yaml.v3 默认把字段名转小写，对不上语料的大写键）
type repairedTemplate struct {
	MatchRules []struct {
		MatchType string `yaml:"MatchType"`
		Condition string `yaml:"Condition"`
		Content   string `yaml:"Content"`
	} `yaml:"MatchRules"`
}

// loadRepairedConfigRule 从语料加载重写后的代表模版（4575）第一条正则
func loadRepairedConfigRule(t *testing.T) *regexp.Regexp {
	t.Helper()
	path := filepath.Join("..", "..", "TestSecController", "poc", "yaml", "imported", "vuln-Tss-4575.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("语料不可达（%v），跳过", err)
	}
	var form repairedTemplate
	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	dec.KnownFields(false)
	if err := dec.Decode(&form); err != nil {
		t.Fatalf("模版解析失败: %v", err)
	}
	if len(form.MatchRules) == 0 {
		t.Fatalf("模版无匹配规则")
	}
	re, err := regexp.Compile(form.MatchRules[0].Content)
	if err != nil {
		t.Fatalf("重写后的正则编译失败: %v", err)
	}
	return re
}

// TestConfigExposureKeywordsDiscriminate 重写后的配置泄露判据：dump 命中、弱页面不命中
func TestConfigExposureKeywordsDiscriminate(t *testing.T) {
	re := loadRepairedConfigRule(t)

	// ── 漏洞态：真实配置/备份 dump → 必须命中 ──
	vulnerable := []string{
		// wp-config.php
		"<?php\ndefine('DB_NAME', 'wp_db');\ndefine('DB_PASSWORD', 'S3cret!');\ndefine('DB_HOST', 'localhost');",
		// Laravel .env
		"APP_KEY=base64:abc123\nDB_DATABASE=laravel\nDB_USERNAME=root\nDB_PASSWORD=P@ssw0rd123",
		// jdbc properties
		"jdbc.username=sa\njdbc.password=Str0ngPass\njdbc.url=jdbc:mysql://127.0.0.1:3306/app",
		// yml
		"spring:\n  datasource:\n    username: root\n    password: ymlPass123",
		// JSON 用户记录
		"[{\"id\":1,\"username\":\"admin\",\"password\":\"admin123\",\"role\":\"super\"}]",
		// SQL dump（INSERT INTO 形态，R2 的 dump 分支）
		"-- MySQL dump\nINSERT INTO `users` VALUES (1,'admin','pass123');",
	}
	for i, body := range vulnerable {
		if !re.MatchString(body) {
			t.Fatalf("漏洞态样例 %d 应命中: %q", i+1, body)
		}
	}

	// ── 弱页面：登录页/404 页/普通文章 → 不得命中 ──
	benign := []string{
		// 登录页 HTML（表单字段）
		`<html><head><title>用户登录</title></head><body><form>
<input name="username" id="username" type="text">
<input name="password" id="password" type="password"></form></body></html>`,
		// 登录页 JS（空值 / DOM 取值）
		`var password = "";  var username = "";`,
		`$.ajax({data: {"user_username": user_username, "user_password": user_password}});`,
		// Apache 默认 404 页
		`<!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN"><html><body>
<h1>Not Found</h1><p>The requested URL /Application/Runtime/Temp/x.php was not found on this server.</p></body></html>`,
		// 只"提到 password/username"的文章正文（无键值对）
		`<html><body><h1>AppWeb 认证绕过漏洞分析</h1><p>攻击者可用 password 与 username 字典尝试默认凭据。</p></body></html>`,
		// 404 跳转登录页的软 404（正文即登录页）
		`<html><body><div class="login layui-anim"><div class="message">管理登录</div>
<input name="username" type="text"><input name="password" type="password"></div></body></html>`,
	}
	for i, body := range benign {
		if re.MatchString(body) {
			t.Fatalf("弱页面样例 %d 不应命中: %q", i+1, body)
		}
	}
}
