package scanFun

// mitmGM.go —— 网关侧的国密（TLCP）支持（2026-11-03 新增）
//
// ============================================================================
// 这个文件解决什么
// ============================================================================
// 被动流量网关（ProxyAuthGateway）承担两件事：
//  1. 把 CONNECT 隧道原样转发给内部 go-mitmproxy（国密/普通都由内部代理识别）；
//  2. 用户**直接用浏览器访问网关端口**（http://ip:port、https://tss 等）时，
//     由网关自己完成 TLS 握手并返回根证书下载页。
//
// 第 2 条以前只支持 crypto/tls。国密浏览器访问 https://tss 时发的是 TLCP
// ClientHello（client_version=0x0101），标准库握手必然失败，用户就看不到下载页。
// 这里补上与内部代理同一套的识别 + gmtls 握手，复用 mitmca 的 SM2 根证书。

import (
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/mitmca"
	"github.com/tjfoc/gmsm/gmtls"
)

// isGMTLSClientHelloPrefix 判断连接开头 11 字节是否为 TLCP ClientHello。
// 与 fork（third_party/go-mitmproxy/proxy/gm.go）里的判定逐字节一致。
func isGMTLSClientHelloPrefix(b []byte) bool {
	return len(b) >= 11 && b[0] == 0x16 && b[5] == 0x01 && b[9] == 0x01 && b[10] == 0x01
}

// isGMClientHelloOnConn 偷看连接开头并判断是否国密 ClientHello（不消费字节）。
func isGMClientHelloOnConn(pc *peekConn) bool {
	if pc == nil {
		return false
	}
	b, err := pc.Peek(11)
	if err != nil {
		return false
	}
	return isGMTLSClientHelloPrefix(b)
}

// gmLeafCertificates 用国密 CA 为目标主机签一套"签名 + 加密"证书。
//
// 直接组装 gmtls.Certificate，不走 gmtls.GMX509KeyPairs：gmsm 的 x509 解析 SM2
// 证书时返回 *ecdsa.PublicKey，其内部按 *sm2.PublicKey 匹配私钥会误报
// "unknown public key algorithm"（见 mitmProxyCA.go 同款说明）。
func gmLeafCertificates(ca *mitmca.GMCA, host string) (*gmtls.Certificate, *gmtls.Certificate, error) {
	leaf, err := ca.Leaf(host)
	if err != nil {
		return nil, nil, err
	}
	sign := &gmtls.Certificate{
		Certificate: [][]byte{leaf.SignDER},
		PrivateKey:  leaf.SignKey,
	}
	enc := &gmtls.Certificate{
		Certificate: [][]byte{leaf.EncDER},
		PrivateKey:  leaf.EncKey,
	}
	return sign, enc, nil
}

// gmGatewayServerConfig 构造网关侧的国密服务端配置（下载页握手用）。
//
// 返回 ok=false 表示本机还没有国密根证书：此时无法握手，调用方直接关闭连接
// （普通 HTTPS 下载页不受影响，仍走原来的 crypto/tls 分支）。
func gmGatewayServerConfig(host string) (*gmtls.Config, bool) {
	ca := mitmca.CurrentGM()
	if ca == nil {
		loaded, err := mitmca.LoadGMCA(GetCertPath())
		if err != nil {
			return nil, false
		}
		ca = loaded
	}

	gs := gmtls.NewGMSupport()
	gs.EnableMixMode()
	return &gmtls.Config{
		GMSupport:              gs,
		SessionTicketsDisabled: true,
		GetCertificate: func(chi *gmtls.ClientHelloInfo) (*gmtls.Certificate, error) {
			name := chi.ServerName
			if name == "" {
				name = host
			}
			sign, _, err := gmLeafCertificates(ca, name)
			return sign, err
		},
		GetKECertificate: func(chi *gmtls.ClientHelloInfo) (*gmtls.Certificate, error) {
			name := chi.ServerName
			if name == "" {
				name = host
			}
			_, enc, err := gmLeafCertificates(ca, name)
			return enc, err
		},
	}, true
}

// handshakeGM 在已建立的连接上完成国密握手（网关下载页用）。
func handshakeGM(pc *peekConn, host string) (*gmtls.Conn, error) {
	cfg, ok := gmGatewayServerConfig(host)
	if !ok {
		return nil, mitmca.ErrNoGMBundle
	}
	tlsConn := gmtls.Server(pc, cfg)
	_ = pc.SetDeadline(time.Now().Add(30 * time.Second))
	err := tlsConn.Handshake()
	_ = pc.SetDeadline(time.Time{})
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmCert-02"}, "", "国密下载页 "+host, err)
		return nil, err
	}
	return tlsConn, nil
}
