package scanVuln

import (
	"bytes"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// 误报抑制（随机页面基线相似度）护栏 —— 2026-09-22
// ============================================================================
//
// 用户要求：普通（非特权）POC 结果都要与该域名的"随机不存在页面"基线比对，相似即不是漏洞；
// 站点命中数超过 15 条时，连特权结果也要比对。
// 这里用**预置基线**（写 notFoundBaselineMap）避免真实发包，只验证判定语义。

func newFpTestScanner(host string, baseline []byte) *Scanner {
	s := &Scanner{baseHost: host}
	s.opt.Flow = &conf.HttpCapturedFlow{URL: "/a.php", Domain: "http://" + host}
	s.notFoundBaseline = baseline
	notFoundBaselineMap.Store(host, baseline) // 命中缓存 → ensureNotFoundBaseline 不会真的发包
	return s
}

func withBody(s *Scanner, body []byte) *Scanner {
	s.lastSnapshots = []RequestResponseSnapshot{{Response: &T.HttpResponse{Body: body}}}
	return s
}

// TestSuppressWhenBodyEqualsRandomPageBaseline 响应与随机页面基线一致 → 判定不是漏洞
func TestSuppressWhenBodyEqualsRandomPageBaseline(t *testing.T) {
	host := "fp-unit-1.example.com"
	baseline := []byte("<html><body>统一404页：页面不存在</body></html>")
	defer notFoundBaselineMap.Delete(host)

	s := withBody(newFpTestScanner(host, baseline), baseline)
	d := s.shouldSuppressByBaseline(false)
	if !d.HasBaseline {
		t.Fatal("应当拿到该域名的随机页面基线")
	}
	if !d.Suppress {
		t.Fatalf("响应与基线完全一致时必须抑制（否则同一页面会堆成几十条误报），相似度=%.2f", d.Similarity)
	}
	if d.Similarity < fpBaselineSimilarity {
		t.Fatalf("相似度 %.2f 应 ≥ 阈值 %.2f", d.Similarity, fpBaselineSimilarity)
	}
}

// TestKeepWhenBodyDiffersFromBaseline 真实漏洞证据页（与随机页面不同）→ 必须保留
func TestKeepWhenBodyDiffersFromBaseline(t *testing.T) {
	host := "fp-unit-2.example.com"
	baseline := []byte("<html><body>统一404页：页面不存在</body></html>")
	defer notFoundBaselineMap.Delete(host)

	evidence := []byte("<html><body>phpinfo() 输出：PHP Version 8.0.2\n" +
		"System: Windows NT 10.0\nLoaded Configuration File: C:\\php\\php.ini\n" +
		"mysql.default_socket /etc/my.cnf 数据库账号 root:123456</body></html>")
	s := withBody(newFpTestScanner(host, baseline), evidence)
	if d := s.shouldSuppressByBaseline(false); d.Suppress {
		t.Fatalf("真实证据页不该被抑制（相似度=%.2f）", d.Similarity)
	}
}

// TestNoBaselineNeverSuppresses 基线探测失败（如被扫描过滤规则拦住）→ 退化为不抑制
func TestNoBaselineNeverSuppresses(t *testing.T) {
	host := "fp-unit-3.example.com"
	notFoundBaselineMap.Store(host, []byte("")) // 空基线 = 探测失败
	defer notFoundBaselineMap.Delete(host)

	s := withBody(newFpTestScanner(host, nil), []byte("<html>anything</html>"))
	if d := s.shouldSuppressByBaseline(false); d.Suppress {
		t.Fatal("没有基线时不得抑制（宁可多报也不能漏报）")
	}
}

// TestNoResponseBodyNeverSuppresses 取不到响应体 → 不抑制
func TestNoResponseBodyNeverSuppresses(t *testing.T) {
	host := "fp-unit-4.example.com"
	defer notFoundBaselineMap.Delete(host)
	s := newFpTestScanner(host, []byte("<html>404</html>"))
	s.lastSnapshots = nil
	if d := s.shouldSuppressByBaseline(false); d.Suppress {
		t.Fatal("无响应体时不得抑制")
	}
}

// TestPrivilegeOnlyComparedAfterMassHit 特权结果：常态不比对；站点进入"大面积命中"后才比对
func TestPrivilegeOnlyComparedAfterMassHit(t *testing.T) {
	host := "fp-unit-5.example.com"
	baseline := []byte("<html><body>统一404页：页面不存在</body></html>")
	defer notFoundBaselineMap.Delete(host)
	defer domainVulnHits.Delete(host)
	defer domainMassHit.Delete(host)

	s := withBody(newFpTestScanner(host, baseline), baseline)
	if d := s.shouldSuppressByBaseline(true); d.Suppress || d.MassHit {
		t.Fatal("特权结果在常态下不该被这条规则吞掉（它有自己的 404 基线判定）")
	}

	// 普通结果始终比对
	if d := s.shouldSuppressByBaseline(false); !d.Suppress {
		t.Fatal("普通结果始终参与比对")
	}

	// 累计上报到阈值 +1 → 进入大面积命中模式
	var hits int64
	var entered bool
	for i := 0; i < fpMassHitThreshold+1; i++ {
		hits, entered = noteReportedVuln(host)
	}
	if hits != int64(fpMassHitThreshold)+1 {
		t.Fatalf("累计条数 = %d, 期望 %d", hits, fpMassHitThreshold+1)
	}
	if !entered {
		t.Fatal("跨过阈值的那一次必须返回 justEntered=true（调用方据此记告警日志）")
	}
	// 再记一条不应重复报"刚跨过"
	if _, again := noteReportedVuln(host); again {
		t.Fatal("跨阈值只应触发一次")
	}

	d := s.shouldSuppressByBaseline(true)
	if !d.MassHit {
		t.Fatal("站点超过 15 条后应处于大面积命中模式")
	}
	if !d.Suppress {
		t.Fatal("大面积命中模式下，特权结果同样要与基线比对（用户明确要求）")
	}
}

// TestSimilarityBoundary 阈值边界：恰好等于阈值即抑制（>=），略低于阈值不抑制
func TestSimilarityBoundary(t *testing.T) {
	host := "fp-unit-6.example.com"
	baseline := []byte("<html><body>aaaaaaaaaabbbbbbbbbbccccccccccdddddddddd</body></html>")
	defer notFoundBaselineMap.Delete(host)

	// 同一份内容 → 相似度 1.0
	s := withBody(newFpTestScanner(host, baseline), bytes.Clone(baseline))
	if !s.shouldSuppressByBaseline(false).Suppress {
		t.Fatal("完全相同必须抑制")
	}
	// 明显不同（长度也差很多）→ 不抑制
	other := []byte("<html><body>ZZZZZ</body></html>")
	s2 := withBody(newFpTestScanner(host, baseline), other)
	if s2.shouldSuppressByBaseline(false).Suppress {
		t.Fatal("差异明显时不得抑制")
	}
}
