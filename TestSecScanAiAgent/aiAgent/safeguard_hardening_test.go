package aiAgent

import (
	"strings"
	"testing"
)

// 云元数据 / 链路本地地址硬拒绝（2026-12-19）
func TestMetadataAddressesDenied(t *testing.T) {
	scope := []string{"target.com", "10.10.10.0/24"}
	for _, u := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://169.254.169.254:80/computeMetadata/v1/",
		"http://[fd00:ec2::254]/latest/meta-data/",
		"http://[fe80::1]/x",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://METADATA/",
	} {
		if IsURLAllowed(u, scope) {
			t.Errorf("%s 应被硬拒绝", u)
		}
	}
	// 空白名单=不限制 的兜底也拦不住元数据
	if IsURLAllowed("http://169.254.169.254/", nil) {
		t.Fatal("空白名单下元数据地址仍应被拒绝")
	}
}

func TestMetadataAllowedWhenLiterallyScoped(t *testing.T) {
	if !IsURLAllowed("http://169.254.169.254/latest/", []string{"169.254.169.254"}) {
		t.Fatal("白名单逐字列出元数据地址时应放行（用户确实要做元数据测试）")
	}
	// 169.254.0.0/16 的其它地址不因"同网段写法"被顺带放行
	if IsURLAllowed("http://169.254.170.2/", []string{"169.254.169.254"}) {
		t.Fatal("只列出 .254 时不应收窄以外的链路本地地址")
	}
}

func TestPrivateAndNormalTargetsUnaffected(t *testing.T) {
	// 内网测试是主场景：私网/环回不受影响
	for _, c := range []struct {
		url   string
		scope []string
	}{
		{"http://10.10.10.192:811/ping.php", []string{"10.10.10.192"}},
		{"http://127.0.0.1:8080/", []string{"127.0.0.1"}},
		{"http://api.target.com/x", []string{"target.com"}},
		{"http://172.16.0.5/", []string{"172.16.0.5"}},
	} {
		if !IsURLAllowed(c.url, c.scope) {
			t.Errorf("%s 应放行", c.url)
		}
	}
	if err := CheckURLAllowed("http://api.target.com/x", []string{"target.com"}); err != nil {
		t.Fatal(err)
	}
}

func TestMetadataDenyMessageGuidesToOOB(t *testing.T) {
	err := CheckURLAllowed("http://169.254.169.254/latest/meta-data/", []string{"target.com"})
	if err == nil || !strings.Contains(err.Error(), "元数据") || !strings.Contains(err.Error(), "oob_generate_payload") {
		t.Fatalf("拒绝文案应说明原因并给出替代做法，实际：%v", err)
	}
}
