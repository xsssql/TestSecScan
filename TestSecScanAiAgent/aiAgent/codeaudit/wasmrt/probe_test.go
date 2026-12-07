package wasmrt

// probe_test.go —— 语言结构探针（2026-09-14）
//
// 用途：把各语言的代表性代码 dump 成缩进 AST，用于**构建/校验 IR 层的 LangProfile**
// （确认函数定义、调用、赋值、return、成员访问、索引、字符串拼接等节点 kind 与字段名）。
//
// 运行：go test ./aiAgent/codeaudit/wasmrt/ -run TestDumpLanguageShapes -v
//
// 该测试不参与回归断言（只打印），保留以便后续增删语言时快速核对。

import (
	"testing"
)

// probeSrcs 覆盖 IR 需要识别的所有结构：函数定义/形参、赋值、调用、成员访问、索引、拼接、return、import
var probeSrcs = map[string]string{
	"php":        "<?php\nnamespace App\\Http;\nuse App\\Lib\\Helper;\nfunction run($a, $b) {\n  $sql = \"select \" . $a;\n  $x = $_GET['id'];\n  $y = Helper::get($x);\n  $obj->field = $b;\n  mysqli_query($conn, $sql);\n  return $sql;\n}\n",
	"python":     "import os\nfrom flask import request\n\ndef run(a, b):\n    sql = \"select \" + a\n    x = request.args.get('id')\n    y = helper.get(x)\n    obj.field = b\n    os.system(sql)\n    return sql\n",
	"java":       "package com.app;\nimport java.util.List;\nclass A {\n  String run(String a, int b) {\n    String sql = \"select \" + a;\n    String x = request.getParameter(\"id\");\n    String y = helper.get(x);\n    this.field = b;\n    Runtime.getRuntime().exec(sql);\n    return sql;\n  }\n}\n",
	"javascript": "import cp from 'child_process';\nfunction run(a, b) {\n  const sql = 'select ' + a;\n  const x = req.query.id;\n  const y = helper.get(x);\n  obj.field = b;\n  cp.exec(sql);\n  return sql;\n}\n",
	"typescript": "function run(a: string, b: number): string {\n  const sql: string = 'select ' + a;\n  const x = req.query.id;\n  exec(sql);\n  return sql;\n}\n",
	"tsx":        "function run(a: string) {\n  const x = req.query.id;\n  return <div>{x}</div>;\n}\n",
	"go":         "package m\n\nimport (\n  \"os/exec\"\n  \"github.com/gin-gonic/gin\"\n)\n\nfunc run(c *gin.Context, b string) string {\n  sql := \"select \" + b\n  x := c.Query(\"id\")\n  y := helper.Get(x)\n  exec.Command(sql)\n  return sql\n}\n",
	"c":          "int run(char* a, int b) {\n  char sql[64];\n  strcpy(sql, a);\n  char* x = getenv(\"ID\");\n  system(sql);\n  return 0;\n}\n",
	"cpp":        "int run(std::string a, int b) {\n  std::string sql = \"select \" + a;\n  char* x = getenv(\"ID\");\n  system(sql.c_str());\n  return 0;\n}\n",
	"csharp":     "namespace App {\n  class A {\n    string Run(string a, int b) {\n      var sql = \"select \" + a;\n      var x = Request.QueryString[\"id\"];\n      var y = helper.Get(x);\n      obj.Field = b;\n      Process.Start(sql);\n      return sql;\n    }\n  }\n}\n",
	"ruby":       "require 'open3'\ndef run(a, b)\n  sql = \"select \" + a\n  x = params[:id]\n  y = helper.get(x)\n  @field = b\n  system(sql)\n  return sql\nend\n",
}

func TestDumpLanguageShapes(t *testing.T) {
	r := newTestRuntime(t)
	for _, lang := range []string{"php", "python", "java", "javascript", "typescript", "tsx", "go", "c", "cpp", "csharp", "ruby"} {
		src, ok := probeSrcs[lang]
		if !ok {
			continue
		}
		id, ok := r.LangID(lang)
		if !ok {
			t.Fatalf("语言缺失: %s", lang)
		}
		tr, err := r.Parse(id, []byte(src))
		if err != nil {
			t.Fatalf("%s 解析失败: %v", lang, err)
		}
		t.Logf("\n===== %s =====\n%s", lang, tr.Dump([]byte(src), 0))
	}
}
