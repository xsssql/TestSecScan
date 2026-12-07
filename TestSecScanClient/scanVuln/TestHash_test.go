package scanVuln

import (
	"testing"

	T "github.com/xsssql/tools/tools"
)

func TestCalcRequestPackHash(t *testing.T) {
	headers := func(ct string) map[string]string {
		return map[string]string{"Content-Type": ct}
	}

	t.Run("相同URL参数不同值 → 相同指纹", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("GET", "https://example.com/api?id=1&name=alice", nil, nil)
		h2 := T.CalcRequestPackHash("GET", "https://example.com/api?id=99&name=bob", nil, nil)
		if h1 != h2 {
			t.Errorf("期望相同指纹，但得到 %s vs %s", h1, h2)
		}
	})

	t.Run("不同参数名 → 不同指纹", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("GET", "https://example.com/api?id=1", nil, nil)
		h2 := T.CalcRequestPackHash("GET", "https://example.com/api?uid=1", nil, nil)
		if h1 == h2 {
			t.Error("期望不同指纹，但得到相同值")
		}
	})

	t.Run("Form表单 相同key不同value → 相同指纹", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("POST", "https://example.com/login",
			headers("application/x-www-form-urlencoded"),
			[]byte("username=alice&password=123456"))
		h2 := T.CalcRequestPackHash("POST", "https://example.com/login",
			headers("application/x-www-form-urlencoded"),
			[]byte("username=bob&password=abcdef"))
		if h1 != h2 {
			t.Errorf("期望相同指纹，但得到 %s vs %s", h1, h2)
		}
	})

	t.Run("JSON 嵌套 相同key不同value → 相同指纹", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("POST", "https://example.com/api",
			headers("application/json"),
			[]byte(`{"user":{"id":1,"name":"alice"},"token":"abc"}`))
		h2 := T.CalcRequestPackHash("POST", "https://example.com/api",
			headers("application/json"),
			[]byte(`{"user":{"id":2,"name":"bob"},"token":"xyz"}`))
		if h1 != h2 {
			t.Errorf("期望相同指纹，但得到 %s vs %s", h1, h2)
		}
	})

	t.Run("JSON 不同key → 不同指纹", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("POST", "https://example.com/api",
			headers("application/json"),
			[]byte(`{"id":1}`))
		h2 := T.CalcRequestPackHash("POST", "https://example.com/api",
			headers("application/json"),
			[]byte(`{"uid":1}`))
		if h1 == h2 {
			t.Error("期望不同指纹，但得到相同值")
		}
	})

	t.Run("XML 相同结构不同值 → 相同指纹", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("POST", "https://example.com/api",
			headers("application/xml"),
			[]byte(`<root><user><id>1</id><name>alice</name></user></root>`))
		h2 := T.CalcRequestPackHash("POST", "https://example.com/api",
			headers("application/xml"),
			[]byte(`<root><user><id>999</id><name>eve</name></user></root>`))
		if h1 != h2 {
			t.Errorf("期望相同指纹，但得到 %s vs %s", h1, h2)
		}
	})

	t.Run("Multipart 相同字段不同内容 → 相同指纹", func(t *testing.T) {
		boundary := "----WebKitFormBoundary7MA4YWxkTrZu0gW"
		buildBody := func(filename, content string) []byte {
			return []byte("--" + boundary + "\r\n" +
				"Content-Disposition: form-data; name=\"file\"; filename=\"" + filename + "\"\r\n" +
				"Content-Type: text/plain\r\n\r\n" +
				content + "\r\n" +
				"--" + boundary + "\r\n" +
				"Content-Disposition: form-data; name=\"desc\"\r\n\r\n" +
				"some description\r\n" +
				"--" + boundary + "--\r\n")
		}
		h1 := T.CalcRequestPackHash("POST", "https://example.com/upload",
			headers("multipart/form-data; boundary="+boundary),
			buildBody("a.txt", "hello world"))
		h2 := T.CalcRequestPackHash("POST", "https://example.com/upload",
			headers("multipart/form-data; boundary="+boundary),
			buildBody("b.txt", "different content"))
		if h1 != h2 {
			t.Errorf("期望相同指纹，但得到 %s vs %s", h1, h2)
		}
	})

	t.Run("GraphQL 相同变量key不同值 → 相同指纹", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("POST", "https://example.com/graphql",
			headers("application/graphql"),
			[]byte(`{"query":"{ user { id } }","variables":{"userId":1}}`))
		h2 := T.CalcRequestPackHash("POST", "https://example.com/graphql",
			headers("application/graphql"),
			[]byte(`{"query":"{ user { id } }","variables":{"userId":99}}`))
		if h1 != h2 {
			t.Errorf("期望相同指纹，但得到 %s vs %s", h1, h2)
		}
	})

	t.Run("未知类型 → 不同内容得到不同指纹", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("POST", "https://example.com/api",
			headers("application/octet-stream"),
			[]byte{0x01, 0x02, 0x03})
		h2 := T.CalcRequestPackHash("POST", "https://example.com/api",
			headers("application/octet-stream"),
			[]byte{0x04, 0x05, 0x06})
		if h1 == h2 {
			t.Error("二进制数据不同内容期望不同指纹，但得到相同值")
		}
	})

	t.Run("自动探测JSON body (无Content-Type)", func(t *testing.T) {
		h1 := T.CalcRequestPackHash("POST", "https://example.com/api",
			nil,
			[]byte(`{"key":"value1"}`))
		h2 := T.CalcRequestPackHash("POST", "https://example.com/api",
			nil,
			[]byte(`{"key":"value999"}`))
		if h1 != h2 {
			t.Errorf("自动探测JSON期望相同指纹，但得到 %s vs %s", h1, h2)
		}
	})
}
