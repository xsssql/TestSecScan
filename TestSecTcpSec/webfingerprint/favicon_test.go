package webfingerprint

import "testing"

func TestMMH3Hash32KnownVectors(t *testing.T) {
	if got := MMH3Hash32(nil); got != 0 {
		t.Fatalf("mmh3(empty)=%d, want 0", got)
	}
	if got := MMH3Hash32([]byte("hello")); got != 613153351 {
		t.Fatalf("mmh3(hello)=%d, want 613153351", got)
	}
}

func TestFaviconHashAndRule(t *testing.T) {
	body := []byte{0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x10, 0x10, 0x00, 0x00, 0x01, 0x00, 0x20, 0x00}
	hash := FaviconHash(body)
	if hash == "" {
		t.Fatal("favicon hash 为空")
	}
	rs := &RuleSet{Rules: []*MatchRule{{
		ID: "app-wordpress-favicon", Dim: "app", Tech: "wordpress",
		Source: "favicon", Match: "hash", Values: []string{hash}, Weight: 95,
	}}}
	if err := rs.compile(); err != nil {
		t.Fatal(err)
	}
	p := BuildProfile("http://favicon.example", []Sample{{
		URL: "http://favicon.example/favicon.ico", ContentType: "image/x-icon", Body: body,
	}}, rs, MustVocab())
	if !p.ConfirmedApps()["wordpress"] {
		t.Fatalf("favicon 规则未命中: %s", p.Summary())
	}
}
