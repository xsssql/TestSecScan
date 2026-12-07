package scanVuln

import (
	"strings"
	"testing"
)

// TestSqliTimeDelayTiers 随机延时档位生成：数量正确、取值在 [2,8]、互不相同（2026-09-10）
func TestSqliTimeDelayTiers(t *testing.T) {
	for round := 0; round < 50; round++ {
		tiers := sqliTimeDelayTiers(3)
		if len(tiers) != 3 {
			t.Fatalf("应生成 3 个档位，实际 %d: %v", len(tiers), tiers)
		}
		seen := make(map[int]bool)
		for _, d := range tiers {
			if d < 2 || d > 8 {
				t.Fatalf("档位 %d 超出 [2,8] 范围: %v", d, tiers)
			}
			if seen[d] {
				t.Fatalf("档位重复: %v", tiers)
			}
			seen[d] = true
		}
	}
	// 取值数量超过可选范围时不应死循环（2..8 共 7 个）
	if tiers := sqliTimeDelayTiers(10); len(tiers) != 7 {
		t.Fatalf("超出可选数量时应返回全部 7 个档位，实际 %d: %v", len(tiers), tiers)
	}
}

// TestSqliTimePayloadSuffixes 延时 payload 构造：秒数正确嵌入、覆盖三大数据库方言（2026-09-10）
func TestSqliTimePayloadSuffixes(t *testing.T) {
	suffixes := sqliTimePayloadSuffixes(5)
	if len(suffixes) == 0 {
		t.Fatal("应生成至少一个 payload 后缀")
	}
	joined := strings.Join(suffixes, "|")
	for _, want := range []string{"SLEEP(5)", "pg_sleep(5)", "WAITFOR DELAY '0:0:5'"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("payload 后缀缺少 %s: %v", want, suffixes)
		}
	}
	if strings.Contains(joined, "SLEEP(3)") {
		t.Fatalf("payload 不应包含其它档位的秒数: %v", suffixes)
	}
}
