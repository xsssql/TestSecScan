package scanFun

import (
	"testing"
	"time"
)

// 临时排查：节点发一次真实请求到本地靶站，看 T.HttpUrl 这条路通不通
func TestManualSendToLocalTarget(t *testing.T) {
	req := "GET /item?id=1 HTTP/1.1\r\nHost: 127.0.0.1:18080\r\nConnection: close\r\n\r\n"
	started := time.Now()
	err, resp := bruteSend(req, false, 10, "", "", "")
	t.Logf("耗时=%v err=%v", time.Since(started), err)
	if resp != nil {
		t.Logf("status=%d statusLine=%q rawHeadersLen=%d bodyLen=%d", resp.StatusCode, resp.StatusLine, len(resp.RawHeaders), len(resp.Body))
	}
}
