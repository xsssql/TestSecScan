package proxy

// gm.go —— 国密（TLCP / SM2）MITM 的公共定义（2026-11-03 新增）
//
// ============================================================================
// 同一端口如何区分普通 HTTPS 与国密
// ============================================================================
// 客户端在 CONNECT 隧道内发的第一个字节是 TLS 记录头：
//
//	普通 TLS：16 03 01/03 ...   （记录层版本 0x0301/0x0303）
//	国密 TLCP：16 01 01 ...     （记录层版本 0x0101，GM/T 0024-2014）
//
// 两者都是 TLS 记录类型 0x16（handshake），单看首字节无法区分。这里读取记录头
// 之后 11 字节中的 ClientHello.client_version（第 10、11 字节）：0x0101 即国密。
// 因此**不需要额外端口**：同一个被动流量端口按 ClientHello 自动分流
// （普通路径继续用日志里既有的 crypto/tls，国密路径走 gmtls）。
//
// ============================================================================
// 为什么叶子证书由外部提供
// ============================================================================
// go-mitmproxy 属通用库，不感知扫描节点的根证书管理；节点侧把 mitmca.GMCA
// 适配成 GMCertSource 注入 Options.GMCert 即可。

import (
	"crypto/tls"

	"github.com/tjfoc/gmsm/gmtls"
)

// GMCertSource 提供国密 MITM 所需的"双证书"（签名证书 + 加密证书）。
//
// TLCP 服务端必须同时下发两张证书：签名证书用于握手验签，加密证书用于客户端
// 加密预主密钥。两者都由同一张国密根证书签发。
type GMCertSource interface {
	GetGMLeaf(host string) (signCert, encCert *gmtls.Certificate, err error)
}

// isGMTLSClientHello 判断 TLS 记录开头 11 字节是否为 TLCP ClientHello。
//
// b 必须至少 11 字节（记录头 5 + 握手头 4 + client_version 2）：
//
//	b[0]    = 0x16            TLS record type: handshake
//	b[5]    = 0x01            handshake type: ClientHello
//	b[9:11] = 0x0101          ClientHello.client_version（TLCP）
func isGMTLSClientHello(b []byte) bool {
	return len(b) >= 11 && b[0] == 0x16 && b[5] == 0x01 && b[9] == 0x01 && b[10] == 0x01
}

// gmStateToTLSState 把 gmtls 的连接状态映射成标准库的 *tls.ConnectionState。
//
// 用途：节点 Addon（WebSocket 的 wss 判定等）只认 *tls.ConnectionState，
// 且它只读取 Version / CipherSuite / NegotiatedProtocol 等展示字段。
// 国密版本用 0x0101 表示（tls.ConnectionState.Version 本身就是 uint16）。
func gmStateToTLSState(state gmtls.ConnectionState) *tls.ConnectionState {
	return &tls.ConnectionState{
		Version:            state.Version,
		HandshakeComplete:  state.HandshakeComplete,
		ServerName:         state.ServerName,
		NegotiatedProtocol: state.NegotiatedProtocol,
		CipherSuite:        uint16(state.CipherSuite),
	}
}
