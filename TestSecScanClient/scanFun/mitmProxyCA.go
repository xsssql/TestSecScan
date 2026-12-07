package scanFun

// mitmProxyCA.go —— 扫描节点的 MITM 根证书装配（2026-09-23 新增）
//
// ============================================================================
// 这个文件解决什么
// ============================================================================
// go-mitmproxy 默认用库内的 `cert.NewSelfSignCA(CaRootPath)`：**每台节点各自生成一套证书**，
// 文件名固定为 mitmproxy-ca*。多节点部署时每台机器的根证书都不同，用户浏览器只装了其中一台，
// 于是"有时候能抓包、有时候不能"。现在改为：
//
//   - 根证书由**控制器生成并下发**（节点注册时收到，见 scanFun/MitmRootCert.go）；
//   - 文件名统一为 root.cer / TestSecscan.pem / TestSecscan.key（用户指定）；
//   - 通过 `proxy.Options.NewCaFunc` 注入本包实现，库自己那套文件名不再产生。
//
// ============================================================================
// 为什么适配层放在扫描节点而不是 mitmca
// ============================================================================
// mitmca 属共享模块，被控制器、扫描节点（以及未来的 AiAgent）共用，**不能依赖
// go-mitmproxy**（控制器并不引用该库）。因此"把 mitmca.CA 适配成 proxy.cert.CA 接口"
// 这件事只能放在真正使用该库的一端。

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"sync"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/mitmca"
	"github.com/lqqyt2423/go-mitmproxy/cert"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
	"github.com/tjfoc/gmsm/gmtls"
)

// caAdapter 把 mitmca.CA 适配成 go-mitmproxy 的 cert.CA 接口。
//
// **每次取当前 CA**（而不是启动时固定一份）：控制器中途换了下发证书时，正在跑的
// MITM 实例下一次握手就能用上新证书，不必等任务重启。
type caAdapter struct {
	fallbackDir string
}

func (a caAdapter) current() (*mitmca.CA, error) {
	if ca := mitmca.Current(); ca != nil {
		return ca, nil
	}
	// 内存里没有时尝试从磁盘补一次（例如 ensure 尚未跑过的启动顺序）
	ca, err := mitmca.LoadCA(a.fallbackDir)
	if err != nil {
		return nil, fmt.Errorf("本机没有可用的 MITM 根证书（等待控制器下发）: %w", err)
	}
	return ca, nil
}

// GetRootCA 实现 cert.CA
func (a caAdapter) GetRootCA() *x509.Certificate {
	ca, err := a.current()
	if err != nil {
		return nil
	}
	return ca.RootCertificate()
}

// GetCert 实现 cert.CA：按 SNI 签发（或复用缓存的）叶子证书
func (a caAdapter) GetCert(commonName string) (*tls.Certificate, error) {
	ca, err := a.current()
	if err != nil {
		return nil, err
	}
	return ca.Leaf(commonName)
}

// newCAFunc 构造给 proxy.Options.NewCaFunc 用的工厂函数。
//
// 若本机确实没有证书（控制器尚未下发、且兜底也没生成），返回错误 → 代理创建失败，
// 由上层把"证书未就绪"的提示回传给 GUI（而不是起一个永远握手失败的代理）。
func newCAFunc(certDir string) func() (cert.CA, error) {
	return func() (cert.CA, error) {
		adapter := caAdapter{fallbackDir: certDir}
		if _, err := adapter.current(); err != nil {
			return nil, err
		}
		return adapter, nil
	}
}

// ============================================================================
// 国密（SM2/TLCP）证书装配（2026-11-03）
// ============================================================================

// gmCAAdapter 把 mitmca.GMCA 适配成 go-mitmproxy 的 proxy.GMCertSource。
//
// 与 caAdapter 一样**每次取当前 CA**：控制器中途换了下发的国密证书时，
// 下一次握手就能用上新证书。
type gmCAAdapter struct {
	fallbackDir string
}

func (a gmCAAdapter) current() (*mitmca.GMCA, error) {
	if ca := mitmca.CurrentGM(); ca != nil {
		return ca, nil
	}
	ca, err := mitmca.LoadGMCA(a.fallbackDir)
	if err != nil {
		return nil, fmt.Errorf("本机没有可用的国密 MITM 根证书（等待控制器下发）: %w", err)
	}
	return ca, nil
}

// GetGMLeaf 实现 proxy.GMCertSource：返回目标主机的签名证书与加密证书。
//
// 直接构造 gmtls.Certificate（而不是走 gmtls.GMX509KeyPairs）：后者会把证书交给
// gmsm 的 x509 解析并按 *sm2.PublicKey 匹配私钥，而该库对 SM2 证书解析出的是
// *ecdsa.PublicKey，会误报 "unknown public key algorithm"。这里证书与私钥本来
// 就是同一对，直接组装即可。
func (a gmCAAdapter) GetGMLeaf(host string) (*gmtls.Certificate, *gmtls.Certificate, error) {
	ca, err := a.current()
	if err != nil {
		return nil, nil, err
	}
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

// newGMCertSource 构造给 proxy.Options.GMCert 用的国密证书源。
//
// 与 RSA 那套不同：国密证书缺失**不**阻止代理启动——普通 HTTPS 抓包不依赖它，
// 只有国密站点握手时才会报错（并在节点日志里给出"等待控制器下发"）。
func newGMCertSource(certDir string) proxy.GMCertSource {
	return gmCAAdapter{fallbackDir: certDir}
}

// ============================================================================
// 节点侧证书生命周期
// ============================================================================

// mitmCertDir 返回节点 MITM 证书目录（<运行目录>/ScanConfig）。
//
// 与既有的 GetCertPath() 一致——**不**迁到 certs/ 下：证书目录归拢（tcpsec/certdir.go）
// 明确把 mitm 代理证书排除在外，且老部署的证书就在 ScanConfig/ 下，
// 挪位置会让"已装到系统信任库里的证书"与磁盘上的对不上。
func mitmCertDir() string {
	return GetCertPath()
}

// mitmGMCertDir 节点国密证书目录（与 RSA 证书同目录，文件名带 GM 后缀）。
func mitmGMCertDir() string {
	return GetCertPath()
}

// EnsureMitmRootCert 确保节点有一套可用的根证书。
//
// 优先级：
//  1. 内存/磁盘上已有控制器下发的证书 → 直接用；
//  2. 都没有 → **兜底自签**一套并落盘（可用性优先：单机部署、控制器暂时不可达时
//     至少能抓包；随后控制器注册下发会覆盖它，覆盖时会自动重启 MITM 实例）。
//
// 返回 (是否本次新生成, 错误)。
func EnsureMitmRootCert() (bool, error) {
	ca, generated, err := mitmca.Ensure(mitmCertDir(), true)
	if err != nil {
		if generated {
			setCertSource("local")
		}
		return generated, err
	}
	if ca == nil {
		return false, nil
	}
	if generated {
		setCertSource("local")
	}
	return generated, nil
}

// ApplyRootCert 应用控制器下发的根证书。
//
// 与本地现有证书**指纹一致则不做任何事**（避免每次注册都重启一遍正在跑的代理）；
// 不一致则落盘 + 替换内存 + 重启所有 MITM 实例，让新证书立即生效。
//
// 返回值：
//
//	applied  本次是否真的换了证书
//	restart  是否触发了 MITM 实例重启
//	err      落盘/解析失败
func ApplyRootCert(b *mitmca.Bundle) (applied, restart bool, err error) {
	if b == nil || len(b.CertPEM) == 0 || len(b.KeyPEM) == 0 {
		return false, false, mitmca.ErrBadBundle
	}

	// 先校验：坏证书绝不落盘（否则会把"装成功了但抓不到包"这种问题带进现场）
	if _, err := mitmca.Parse(b); err != nil {
		return false, false, err
	}

	if mitmca.EqualBundle(mitmca.CurrentBundle(), b) {
		return false, false, nil
	}

	if _, err := mitmca.Set(mitmCertDir(), b); err != nil {
		return false, false, err
	}
	setCertSource("controller")

	// 已有实例必须重启，否则它们仍用旧证书签发叶子证书，
	// 浏览器（已装新根证书）会报"证书不受信任"。
	if restartAllMitmEngines() {
		restart = true
	}
	return true, restart, nil
}

// restartAllMitmEngines 重启所有正在运行的 MITM 实例（用当前根证书重建）。
//
// 实现上选择"停掉 + 按原任务配置重建"而不是原地换 CA：go-mitmproxy 的 CA 在
// `proxy.NewProxy` 时就注入，运行中无法替换。
func restartAllMitmEngines() bool {
	type snapshot struct {
		key  string
		task conf.NewWebScanTaskConfig
	}

	mitmEnginesLock.RLock()
	tasks := make([]snapshot, 0, len(mitmEngines))
	for key, engine := range mitmEngines {
		engine.taskConfigMu.RLock()
		cfg := engine.taskConfig
		engine.taskConfigMu.RUnlock()
		tasks = append(tasks, snapshot{key: key, task: cfg})
	}
	mitmEnginesLock.RUnlock()

	if len(tasks) == 0 {
		return false
	}

	// 先全部停掉（StopMITMByTaskIde("all") 会关网关监听 + 关内部代理）
	if err := StopMITMByTaskIde("all"); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-14"}, "", err)
	}

	// 再逐个按原配置重建
	for _, t := range tasks {
		if t.task.TaskIde == "" {
			continue
		}
		if err := buildMitmInstance(t.task); err != nil {
			// 换证书后重建失败：记录但不回滚（旧证书已从内存替换，
			// 半成品状态比"用旧证书继续跑"更糟；用户重启监听即可恢复）
			conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-15"}, "", t.task.TaskIde, err)
		}
	}
	return true
}

// buildMitmInstance 按任务配置重建一个 MITM 实例（供换证书后重建使用）
func buildMitmInstance(task conf.NewWebScanTaskConfig) error {
	fun := &ScanFunClient{}
	add, user, pass := ParseProxyLoose(task.CaptureDownProxyAddress)
	if !containsColon(task.ControllerProxyListenPort) {
		task.ControllerProxyListenPort = "0.0.0.0:" + task.ControllerProxyListenPort
	}
	// 注册表键是 TaskIde（2026-10-20 起）：换证书重建也必须按任务登记，
	// 否则重建出来的实例会顶着端口键进表，停止指令按 TaskIde 找不到它。
	return fun.createMITMInstance(task.TaskIde, task.ScanNodeMitmProxyPort, add, user, pass, task)
}

func containsColon(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return true
		}
	}
	return false
}

// ============================================================================
// 国密根证书生命周期（2026-11-03）
// ============================================================================

// EnsureMitmGMRootCert 确保节点有一套可用的国密根证书（语义同 EnsureMitmRootCert）。
func EnsureMitmGMRootCert() (bool, error) {
	ca, generated, err := mitmca.EnsureGM(mitmGMCertDir(), true)
	if err != nil {
		if generated {
			setGMCertSource("local")
		}
		return generated, err
	}
	if ca == nil {
		return false, nil
	}
	if generated {
		setGMCertSource("local")
	}
	return generated, nil
}

// ApplyGMRootCert 应用控制器下发的国密根证书（语义同 ApplyRootCert）。
func ApplyGMRootCert(b *mitmca.GMBundle) (applied, restart bool, err error) {
	if b == nil || len(b.CertPEM) == 0 || len(b.KeyPEM) == 0 {
		return false, false, mitmca.ErrBadGMBundle
	}
	if _, err := mitmca.ParseGM(b); err != nil {
		return false, false, err
	}
	if mitmca.EqualGMBundle(mitmca.CurrentGMBundle(), b) {
		return false, false, nil
	}
	if _, err := mitmca.SetGM(mitmGMCertDir(), b); err != nil {
		return false, false, err
	}
	setGMCertSource("controller")

	// 已有实例必须重启：go-mitmproxy 的证书源在 proxy.NewProxy 时注入，
	// 但我们的适配器每次握手都取 CurrentGM，理论上不重启也能生效；
	// 仍保持一致行为（与 RSA 换证书同口径），避免旧连接/旧缓存导致"时好时坏"。
	if restartAllMitmEngines() {
		restart = true
	}
	return true, restart, nil
}

// GMRootCertStatus 本机国密根证书的状态快照
type GMRootCertStatus struct {
	Ready       bool   `json:"Ready"`
	Fingerprint string `json:"Fingerprint"`
	CertPEM     []byte `json:"CertPEM"`
	Dir         string `json:"Dir"`
	CreatedAt   string `json:"CreatedAt"`
	Source      string `json:"Source"`
}

var gmCertSource struct {
	sync.RWMutex
	value string
}

func setGMCertSource(v string) {
	gmCertSource.Lock()
	gmCertSource.value = v
	gmCertSource.Unlock()
}

func getGMCertSource() string {
	gmCertSource.RLock()
	defer gmCertSource.RUnlock()
	return gmCertSource.value
}

// CurrentGMRootCertStatus 读取当前国密根证书状态（未就绪时 Ready=false）。
func CurrentGMRootCertStatus() GMRootCertStatus {
	dir := mitmGMCertDir()
	st := GMRootCertStatus{Dir: dir, Source: getGMCertSource()}

	ca := mitmca.CurrentGM()
	if ca == nil {
		loaded, err := mitmca.LoadGMCA(dir)
		if err != nil {
			st.Source = ""
			return st
		}
		ca = loaded
	}

	st.Ready = true
	st.Fingerprint = ca.Fingerprint()
	st.CertPEM = ca.RootPEM()

	if fi, err := os.Stat(mitmca.GMDirPaths(dir).Cer); err == nil {
		st.CreatedAt = fi.ModTime().Format("2006-01-02 15:04:05")
	} else if fi, err := os.Stat(mitmca.GMDirPaths(dir).PEM); err == nil {
		st.CreatedAt = fi.ModTime().Format("2006-01-02 15:04:05")
	}
	if st.Source == "" {
		st.Source = "local"
	}
	return st
}

// ============================================================================
// 证书状态（供下载页与指令回执使用）
// ============================================================================

// RootCertStatus 本机根证书的状态快照
type RootCertStatus struct {
	// Ready 是否有可用证书（能签发叶子证书）
	Ready bool `json:"Ready"`
	// Fingerprint 证书指纹（控制器/节点比对是否同一张）
	Fingerprint string `json:"Fingerprint"`
	// CertPEM 证书 PEM（下载页与 GUI 展示用）
	CertPEM []byte `json:"CertPEM"`
	// Dir 证书目录
	Dir string `json:"Dir"`
	// CreatedAt 本地证书文件的修改时间（近似"何时生成/下发"）
	CreatedAt string `json:"CreatedAt"`
	// Source 证书来源：controller（控制器下发）/ local（本地兜底自签）
	Source string `json:"Source"`
}

// certSource 记录当前证书来源（控制器下发 vs 本地自签），仅进程内有效。
// 进程重启后未知——但那不影响行为，只是展示文案，故不做持久化。
var certSource struct {
	sync.RWMutex
	value string
}

func setCertSource(v string) {
	certSource.Lock()
	certSource.value = v
	certSource.Unlock()
}

func getCertSource() string {
	certSource.RLock()
	defer certSource.RUnlock()
	return certSource.value
}

// CurrentRootCertStatus 读取当前根证书状态（未就绪时 Ready=false，其它字段为空）
func CurrentRootCertStatus() RootCertStatus {
	dir := mitmCertDir()
	st := RootCertStatus{Dir: dir, Source: getCertSource()}

	ca := mitmca.Current()
	if ca == nil {
		loaded, err := mitmca.LoadCA(dir)
		if err != nil {
			st.Source = ""
			return st
		}
		ca = loaded
	}

	st.Ready = true
	st.Fingerprint = ca.Fingerprint()
	st.CertPEM = ca.RootPEM()

	if fi, err := os.Stat(mitmca.DirPaths(dir).Cer); err == nil {
		st.CreatedAt = fi.ModTime().Format("2006-01-02 15:04:05")
	} else if fi, err := os.Stat(mitmca.DirPaths(dir).PEM); err == nil {
		st.CreatedAt = fi.ModTime().Format("2006-01-02 15:04:05")
	}
	if st.Source == "" {
		st.Source = "local"
	}
	return st
}
