package scanFun

import (
	"bufio"
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"io"
	"net"
	"strings"
	"time"
)

// StartDualProtocolProxy 启动双协议代理（HTTP + SOCKS5）
// 在MITM代理端口上同时支持HTTP CONNECT和SOCKS5协议
func (fun *ScanFunClient) StartDualProtocolProxy(mitmPort int) error {
	addr := fmt.Sprintf("0.0.0.0:%d", mitmPort)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("启动双协议代理失败: %v", err)
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-01"}, "", mitmPort)
	conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-02"}, "")

	go func() {
		for {
			clientConn, err := listener.Accept()
			if err != nil {
				conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-03"}, "", err)
				continue
			}

			go fun.handleDualProtocolConnection(clientConn, mitmPort)
		}
	}()

	return nil
}

// handleDualProtocolConnection 处理双协议连接
func (fun *ScanFunClient) handleDualProtocolConnection(clientConn net.Conn, mitmPort int) {
	defer clientConn.Close()

	// 设置读取超时
	clientConn.SetReadDeadline(time.Now().Add(10 * time.Second))

	// 读取第一个字节判断协议
	firstByte := make([]byte, 1)
	_, err := clientConn.Read(firstByte)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-04"}, "", err)
		return
	}

	// 取消超时
	clientConn.SetReadDeadline(time.Time{})

	if firstByte[0] == 0x05 {
		// SOCKS5协议
		conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-05"}, "")
		fun.handleSOCKS5ToMITM(clientConn, firstByte[0], mitmPort)
	} else {
		// HTTP协议（CONNECT或其他）
		conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-06"}, "")
		fun.handleHTTPToMITM(clientConn, firstByte[0], mitmPort)
	}
}

// handleSOCKS5ToMITM 处理SOCKS5请求并转发到MITM代理
func (fun *ScanFunClient) handleSOCKS5ToMITM(clientConn net.Conn, firstByte byte, mitmPort int) {
	reader := bufio.NewReader(io.MultiReader(strings.NewReader(string(firstByte)), clientConn))

	// 1. SOCKS5握手
	version := make([]byte, 1)
	_, err := io.ReadFull(reader, version)
	if err != nil || version[0] != 0x05 {
		return
	}

	// 读取认证方法数量
	nMethods := make([]byte, 1)
	_, err = io.ReadFull(reader, nMethods)
	if err != nil {
		return
	}

	// 读取认证方法列表
	methods := make([]byte, nMethods[0])
	_, err = io.ReadFull(reader, methods)
	if err != nil {
		return
	}

	// 选择无认证方法(0x00)
	_, err = clientConn.Write([]byte{0x05, 0x00})
	if err != nil {
		return
	}

	// 2. 读取连接请求
	request := make([]byte, 4)
	_, err = io.ReadFull(reader, request)
	if err != nil {
		return
	}

	cmd := request[1]
	atyp := request[3]

	// 只支持CONNECT命令
	if cmd != 0x01 {
		clientConn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	// 解析目标地址
	var host string
	switch atyp {
	case 0x01: // IPv4
		addr := make([]byte, 4)
		io.ReadFull(reader, addr)
		host = fmt.Sprintf("%d.%d.%d.%d", addr[0], addr[1], addr[2], addr[3])
	case 0x03: // 域名
		domainLen := make([]byte, 1)
		io.ReadFull(reader, domainLen)
		domain := make([]byte, domainLen[0])
		io.ReadFull(reader, domain)
		host = string(domain)
	case 0x04: // IPv6
		addr := make([]byte, 16)
		io.ReadFull(reader, addr)
		host = fmt.Sprintf("[%x:%x:%x:%x:%x:%x:%x:%x]",
			uint16(addr[0])<<8|uint16(addr[1]),
			uint16(addr[2])<<8|uint16(addr[3]),
			uint16(addr[4])<<8|uint16(addr[5]),
			uint16(addr[6])<<8|uint16(addr[7]),
			uint16(addr[8])<<8|uint16(addr[9]),
			uint16(addr[10])<<8|uint16(addr[11]),
			uint16(addr[12])<<8|uint16(addr[13]),
			uint16(addr[14])<<8|uint16(addr[15]))
	default:
		clientConn.Write([]byte{0x05, 0x08, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	// 读取端口
	portBytes := make([]byte, 2)
	io.ReadFull(reader, portBytes)
	port := uint16(portBytes[0])<<8 | uint16(portBytes[1])

	targetAddr := fmt.Sprintf("%s:%d", host, port)
	conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-07"}, "", targetAddr)

	// 3. 连接本地MITM代理
	mitmAddr := fmt.Sprintf("127.0.0.1:%d", mitmPort)
	mitmConn, err := net.DialTimeout("tcp", mitmAddr, 5*time.Second)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-08"}, "", err)
		clientConn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer mitmConn.Close()

	// 4. 向MITM代理发送HTTP CONNECT请求
	connectReq := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", targetAddr, targetAddr)
	_, err = mitmConn.Write([]byte(connectReq))
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-09"}, "", err)
		clientConn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	// 5. 读取MITM代理的响应
	mitmReader := bufio.NewReader(mitmConn)
	responseLine, err := mitmReader.ReadString('\n')
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-10"}, "", err)
		clientConn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	if !strings.Contains(responseLine, "200") {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-11"}, "", responseLine)
		clientConn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	// 读取并丢弃响应头
	for {
		line, err := mitmReader.ReadString('\n')
		if err != nil || strings.TrimSpace(line) == "" {
			break
		}
	}

	// 6. 向SOCKS5客户端返回成功
	_, err = clientConn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	if err != nil {
		return
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-12"}, "")

	// 7. 双向转发
	errChan := make(chan error, 2)

	go func() {
		_, err := io.Copy(mitmConn, clientConn)
		errChan <- err
	}()

	go func() {
		_, err := io.Copy(clientConn, mitmConn)
		errChan <- err
	}()

	<-errChan
	conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-13"}, "", targetAddr)
}

// handleHTTPToMITM 处理HTTP请求并转发到MITM代理
func (fun *ScanFunClient) handleHTTPToMITM(clientConn net.Conn, firstByte byte, mitmPort int) {
	// 连接到本地MITM代理
	mitmAddr := fmt.Sprintf("127.0.0.1:%d", mitmPort)
	mitmConn, err := net.DialTimeout("tcp", mitmAddr, 5*time.Second)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-14"}, "", err)
		return
	}
	defer mitmConn.Close()

	// 先发送已读取的第一个字节
	_, err = mitmConn.Write([]byte{firstByte})
	if err != nil {
		return
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-15"}, "")

	// 双向转发
	errChan := make(chan error, 2)

	go func() {
		_, err := io.Copy(mitmConn, clientConn)
		errChan <- err
	}()

	go func() {
		_, err := io.Copy(clientConn, mitmConn)
		errChan <- err
	}()

	<-errChan
	conf.LogDebug(conf.LogOption{LangKey: "scan.DualProtocolProxy-16"}, "")
}
