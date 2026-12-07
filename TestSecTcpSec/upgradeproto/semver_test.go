package upgradeproto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSemverVectorsShared 控制器/服务端/GUI 共用同一份版本比较向量：
// 控制器参与“是否需要升级”的判定，算法漂移会造成“服务端认为要升、控制器认为不用”。
func TestSemverVectorsShared(t *testing.T) {
	p := filepath.Join("..", "..", "shared", "semver-vectors.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("共享向量不存在（%s），跳过：%v", p, err)
	}
	var doc struct {
		Compare []struct {
			A    string `json:"a"`
			B    string `json:"b"`
			Want int    `json:"want"`
		} `json:"compare"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("解析共享向量失败：%v", err)
	}
	if len(doc.Compare) == 0 {
		t.Fatal("共享向量为空")
	}
	for _, c := range doc.Compare {
		got, ok := CompareVersionStr(c.A, c.B)
		if !ok {
			t.Fatalf("CompareVersionStr(%q,%q) 解析失败", c.A, c.B)
		}
		if got != c.Want {
			t.Fatalf("CompareVersionStr(%q,%q)=%d，期望 %d", c.A, c.B, got, c.Want)
		}
	}
}
