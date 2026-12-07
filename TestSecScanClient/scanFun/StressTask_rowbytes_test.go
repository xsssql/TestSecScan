package scanFun

// StressTask_rowbytes_test.go —— 逐请求结果行分帧的字节预算（2026-11-02）：
// 行带响应体截断文本（≤2KB/行）时，单帧按字节预算切分，避免 5000 行 × 2KB ≈ 10MB
// 的大帧拖慢 GUI 并挤占同一 TCP 连接上的实时指标推送。

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestStressDrainRowsByteBudget(t *testing.T) {
	tk := &stressTask{}
	big := strings.Repeat("x", stressRowSnippetMaxByte)
	for i := 0; i < 2000; i++ {
		tk.appendRow(conf.StressResultRow{Seq: int64(i + 1), Status: 200, Snippet: big})
	}
	// 每行 ~2KB+，1MB 预算应切出约 500 行而不是 5000 行
	rows, _ := tk.drainRows(stressRowPerFrame, stressRowFrameMaxBytes)
	if len(rows) == 0 {
		t.Fatal("首帧不应为空")
	}
	if len(rows) >= stressRowPerFrame {
		t.Fatalf("大行未按字节预算切帧：首帧取了 %d 行", len(rows))
	}
	var sum int64
	for i := range rows {
		sum += stressRowSize(&rows[i])
	}
	if sum > stressRowFrameMaxBytes+int64(stressRowSnippetMaxByte) {
		t.Fatalf("首帧字节 %d 超预算 %d", sum, stressRowFrameMaxBytes)
	}
	// 余量必须保留在缓冲里（下一帧继续发）
	if len(tk.rowsBuf) != 2000-len(rows) {
		t.Fatalf("余量应保留 %d 行，实际缓冲 %d 行", 2000-len(rows), len(tk.rowsBuf))
	}
	// 小行（无 Snippet）不受字节预算影响：5000 行 < 1MB
	tk2 := &stressTask{}
	for i := 0; i < 6000; i++ {
		tk2.appendRow(conf.StressResultRow{Seq: int64(i + 1), Status: 200})
	}
	rows2, _ := tk2.drainRows(stressRowPerFrame, stressRowFrameMaxBytes)
	if len(rows2) != stressRowPerFrame {
		t.Fatalf("小行应按行数上限取 %d 行，got %d", stressRowPerFrame, len(rows2))
	}
}
