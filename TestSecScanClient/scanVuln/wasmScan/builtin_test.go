package wasmScan

import (
	"encoding/json"
	"strings"
	"testing"
)

// callBuiltin 直接调用内置函数（参数为 JSON 数组，返回函数结果字符串；
// JSON 编码发生在 hostScanCall 层，测试直接比对 fn.Fn 返回值）
func callBuiltin(t *testing.T, id int, argsJSON string) string {
	t.Helper()
	fn := builtinByID(id)
	if fn == nil {
		t.Fatalf("内置函数 %d 不存在", id)
	}
	var args []any
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		t.Fatalf("参数解析失败: %v", err)
	}
	out, err := fn.Fn(args)
	if err != nil {
		t.Fatalf("内置函数 %s 执行失败: %v", fn.Name, err)
	}
	return out
}

func TestBuiltinEncode(t *testing.T) {
	// base64_encode("hello") == "aGVsbG8="
	if got := callBuiltin(t, 10, `["hello"]`); got != "aGVsbG8=" {
		t.Errorf("base64_encode 期望 aGVsbG8=, got %s", got)
	}
	// base64_decode("aGVsbG8=") == "hello"
	if got := callBuiltin(t, 11, `["aGVsbG8="]`); got != "hello" {
		t.Errorf("base64_decode 期望 hello, got %s", got)
	}
	// bytes_to_hex("AB") == "4142"
	if got := callBuiltin(t, 12, `["AB"]`); got != "4142" {
		t.Errorf("bytes_to_hex 期望 4142, got %s", got)
	}
	// hex_to_bytes("4142") == "AB"
	if got := callBuiltin(t, 13, `["4142"]`); got != "AB" {
		t.Errorf("hex_to_bytes 期望 AB, got %s", got)
	}
	// url_encode("a b") == "a+b"
	if got := callBuiltin(t, 14, `["a b"]`); got != "a+b" {
		t.Errorf("url_encode 期望 a+b, got %s", got)
	}
	// url_decode("a%20b") == "a b"
	if got := callBuiltin(t, 15, `["a%20b"]`); got != "a b" {
		t.Errorf("url_decode 期望 a b, got %s", got)
	}
}

func TestBuiltinHash(t *testing.T) {
	// md5("hello") == 5d41402abc4b2a76b9719d911017c592
	if got := callBuiltin(t, 20, `["hello"]`); got != "5d41402abc4b2a76b9719d911017c592" {
		t.Errorf("md5 结果不符: %s", got)
	}
	// sha1("hello") == aaf4c61ddcc5e8a2dabede0f3b482cd9aea9434d
	if got := callBuiltin(t, 21, `["hello"]`); got != "aaf4c61ddcc5e8a2dabede0f3b482cd9aea9434d" {
		t.Errorf("sha1 结果不符: %s", got)
	}
	// sha256("hello") == 2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824
	if got := callBuiltin(t, 23, `["hello"]`); got != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Errorf("sha256 结果不符: %s", got)
	}
}

func TestBuiltinString(t *testing.T) {
	// left_of("abc|def", "|") == "abc"
	if got := callBuiltin(t, 40, `["abc|def","|"]`); got != "abc" {
		t.Errorf("left_of 期望 abc, got %s", got)
	}
	// right_of("abc|def", "|") == "def"
	if got := callBuiltin(t, 41, `["abc|def","|"]`); got != "def" {
		t.Errorf("right_of 期望 def, got %s", got)
	}
	// middle_of("x[abc]y", "[", "]") == "abc"
	if got := callBuiltin(t, 42, `["x[abc]y","[","]"]`); got != "abc" {
		t.Errorf("middle_of 期望 abc, got %s", got)
	}
	// rand_str 长度与字符集
	rs := callBuiltin(t, 30, `[1, 8]`)
	if len(rs) != 8 || strings.ToLower(rs) != rs {
		t.Errorf("rand_str 期望 8 位小写, got %q", rs)
	}
}

func TestBuiltinConvert(t *testing.T) {
	if got := callBuiltin(t, 2, `["123"]`); got != "123" {
		t.Errorf("to_int 期望 123, got %s", got)
	}
	if got := callBuiltin(t, 7, `["true"]`); got != "true" {
		t.Errorf("to_bool 期望 true, got %s", got)
	}
	if got := callBuiltin(t, 6, `["3.14"]`); got != "3.14" {
		t.Errorf("to_float 期望 3.14, got %s", got)
	}
}

func TestBuiltinJSONGet(t *testing.T) {
	// json_get(`{"a":{"b":"x"}}`, "a.b") == "x"
	if got := callBuiltin(t, 50, `["{\"a\":{\"b\":\"x\"}}","a.b"]`); got != "x" {
		t.Errorf("json_get 期望 x, got %s", got)
	}
}
