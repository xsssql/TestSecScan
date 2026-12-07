package tcpsec

// util.go —— tcpsec 包内的私有工具（2026-09-19 新增）

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

// writeFile0600 写文件并尽力收紧权限。
//
// Windows 下 POSIX 权限位基本无效（Go 会映射成只读属性），因此这里只做到"尽力"，
// 真正的保护要靠安装包/运维收紧 ACL（提案文档「待决策点 5」）。
func writeFile0600(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	// 已存在文件不会被 WriteFile 改权限，显式再设一次
	if err := os.Chmod(path, 0o600); err != nil && !os.IsNotExist(err) {
		// 权限收紧失败不阻断功能，但要让人知道
		return fmt.Errorf("收紧文件权限失败（%s）: %w", path, err)
	}
	return nil
}

// writeFile0600Atomic 同 writeFile0600，但先写同目录临时文件再 rename 原子替换。
//
// 为什么需要（2026-11-04）：enroll.json 会被"运行中的控制器"和"命令行运维进程"
// 同时读写。直接 os.WriteFile 在写到一半时崩溃/被杀会留下半截 JSON；即使没崩，
// 两个进程并发写也会互相覆盖。rename 在同一文件系统内是原子的（Windows 的
// MoveFileEx 也支持替换已存在文件），读者只会看到旧版本或新版本，不会看到半截。
func writeFile0600Atomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	// 先收紧权限再 rename：某些平台 rename 后再 chmod 会短暂暴露宽权限
	if err := tmp.Chmod(0o600); err != nil && !os.IsNotExist(err) {
		// Windows 上 POSIX 权限位基本无效，不阻断
		if closeErr := tmp.Close(); closeErr != nil {
			_ = os.Remove(tmpName)
			return closeErr
		}
	} else if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// mustPKCS8 把私钥编成 PKCS#8 DER。仅在生成密钥对时调用（密钥必然可编码），
// 失败即编程错误，返回 nil 会让上层写入明显损坏的文件从而被立刻发现。
//
// 参数是 any：控制器 CA 与服务端证书用 ECDSA P-256，节点身份证书用 Ed25519（见 pki.go 文件头）。
func mustPKCS8(key any) []byte {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil
	}
	return der
}

// parseEd25519PrivateKey 解析 PKCS#8 或裸 64 字节种子形式的 Ed25519 私钥（节点身份密钥用）。
func parseEd25519PrivateKey(der []byte) (ed25519.PrivateKey, error) {
	if k, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		if ed, ok := k.(ed25519.PrivateKey); ok {
			return ed, nil
		}
		return nil, errors.New("私钥不是 Ed25519 类型")
	}
	if len(der) == ed25519.PrivateKeySize {
		return ed25519.PrivateKey(der), nil
	}
	return nil, errors.New("无法解析私钥（既不是 PKCS#8，也不是 64 字节裸私钥）")
}

// parseECDSAPrivateKey 解析 PKCS#8 形式的 ECDSA P-256 私钥（控制器 CA 与服务端证书用）。
//
// 非 ECDSA 一律返回 errLegacyPKIFormat：这是「旧版 PKI 必须人工重建」的信号，
// 不能当作一般解析失败被上层吞掉（详见 pki.go 文件头）。
func parseECDSAPrivateKey(der []byte) (*ecdsa.PrivateKey, error) {
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("解析 PKI 私钥失败: %w", err)
	}
	priv, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%w（私钥类型为 %T）", errLegacyPKIFormat, k)
	}
	if priv.Curve != elliptic.P256() {
		return nil, fmt.Errorf("PKI 私钥曲线为 %s，必须是 P-256", priv.Curve.Params().Name)
	}
	return priv, nil
}

// parseURISAN 把身份 URI 解析成 *url.URL，供 x509.Certificate.URIs 使用。
func parseURISAN(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("身份 URI 无法解析: %w", err)
	}
	return u, nil
}
