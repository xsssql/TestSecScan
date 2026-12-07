// testsrv —— v2 端到端联调用的**最小控制器**（测试辅助程序，不属于产品）
//
// 存在的原因：GUI 是 TypeScript、控制器是 Go，GUI 的 v2 客户端如果只做"源码静态断言 + 跨语言
// 加密一致性"测试，就无法回答"Node 的 http2/证书链/TLS 1.3 在真实控制器上到底能不能跑通"。
// 本程序提供一个真实跑起来的 v2 服务端，供 tests/tcpSecE2E.test.ts 驱动真实 TS 客户端做端到端验证。
//
// 行为：
//   - 启动后向 stdout 打印一行 JSON：{"addr":"127.0.0.1:PORT","token":"tss1_..."}（测试据此连接）
//   - 收到任何帧：打印 {"recv":"<UUID>","c2":"<二级指令>"}（用于验证**身份戳记**），
//     并回一帧 Command2="Echo" 携带原 Data（用于验证**控制器主动下发**）
//   - 收到 SIGINT/EOF 退出
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/xsssql/TestSecScan/TestSecTcpSec/tcpsec"
)

const sep = "<!|!>"

// frameWriter 与生产代码同款的结构化分派：控制器侧连接实现 WritePlainFrame。
type frameWriter interface{ WritePlainFrame([]byte) error }

type echoDispatcher struct {
	srv *tcpsec.Server // 用于取节点的停泊下行流
}

func (echoDispatcher) InitConn(net.Conn) {}

func (d echoDispatcher) HandleFrame(conn net.Conn, payload []byte) {
	parts := bytes.Split(payload, []byte(sep))
	if len(parts) < 7 {
		fmt.Fprintf(os.Stderr, "testsrv: 帧段数不足 %d\n", len(parts))
		return
	}
	uuid := string(parts[0])
	c2 := string(parts[2])
	data := parts[6]
	// 供测试断言"控制器看到的身份是证书身份，而不是帧里自报的"
	line, _ := json.Marshal(map[string]string{"recv": uuid, "c2": c2})
	fmt.Println(string(line))

	// cmd2 == "PushBulk" 时：改用**停泊下行流**推一个大帧（验证控制器→节点的大负载通道）
	if c2 == "PushBulk" {
		big := buildFrame("controller", "MainGui", "BulkPayload", uuid, "", "1",
			[]byte(`{"bulk":"`+strings.Repeat("Q", 2*1024*1024)+`"}`))
		if d.srv != nil {
			if dl := d.srv.DownlinkFor(conn); dl != nil {
				if w, ok := dl.(frameWriter); ok {
					_ = dl.SetWriteDeadline(time.Now().Add(30 * time.Second))
					if err := w.WritePlainFrame(big); err == nil {
						line, _ := json.Marshal(map[string]string{"pushed": "downlink", "size": fmt.Sprint(len(big))})
						fmt.Println(string(line))
						return
					}
				}
			}
		}
		line, _ := json.Marshal(map[string]string{"pushed": "no-downlink"})
		fmt.Println(string(line))
		return
	}

	// 回帧：控制器在节点建的常驻流上**主动下发**（HTTP/2 双向流的核心用途）
	if w, ok := conn.(frameWriter); ok {
		_ = w.WritePlainFrame(buildFrame("controller", "MainGui", "Echo", uuid, "", "1", data))
	}
}

func (echoDispatcher) OnDisconnect(net.Conn) {
	line, _ := json.Marshal(map[string]string{"closed": "1"})
	fmt.Println(string(line))
}

func buildFrame(uuid, c1, c2, c3, c4, source string, data []byte) []byte {
	var b bytes.Buffer
	for _, s := range []string{uuid, c1, c2, c3, c4, source} {
		b.WriteString(s)
		b.WriteString(sep)
	}
	b.Write(data)
	b.WriteString(sep)
	return b.Bytes()
}

func main() {
	pkiDir := flag.String("pki", "", "PKI 目录（空则用临时目录）")
	role := flag.String("role", "gui", "注册令牌绑定的角色（空 = 不绑定）")
	ttl := flag.Duration("token-ttl", time.Hour, "注册令牌有效期")
	flag.Parse()

	dir := *pkiDir
	if dir == "" {
		d, err := os.MkdirTemp("", "tss-testsrv-pki")
		if err != nil {
			fmt.Fprintln(os.Stderr, "testsrv: 创建临时 PKI 目录失败:", err)
			os.Exit(1)
		}
		dir = d
	}

	srv, err := tcpsec.NewServer(tcpsec.Config{
		ListenAddr: "127.0.0.1:0",
		PKIDir:     dir,
	}, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testsrv: 构造服务端失败:", err)
		os.Exit(1)
	}
	// 先构造服务端、再把自身注入 dispatcher（dispatcher 需要它来查停泊下行流）
	disp := echoDispatcher{srv: srv}
	srv.SetDispatcher(disp)
	secret, _, err := srv.Tokens().Create(*role, *ttl, 0, "testsrv")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testsrv: 创建令牌失败:", err)
		os.Exit(1)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testsrv: 监听失败:", err)
		os.Exit(1)
	}

	// 首行输出连接信息（测试解析这一行）
	out, _ := json.Marshal(map[string]string{"addr": ln.Addr().String(), "token": secret})
	fmt.Println(string(out))

	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, "testsrv: 服务退出:", err)
		os.Exit(1)
	}
}
