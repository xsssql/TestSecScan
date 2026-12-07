package scanVuln

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	_ "embed" // //go:embed 需要（与 ScanConfig/assets.go 同款空导入口径）

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// Shiro rememberMe 密钥爆破（vuln-000020，2026-11-19 新增）
// ============================================================
// 用户要求：检测返回的 Cookie 里有 rememberMe= 特征时，自动实现 Shiro 口令（AES 密钥）爆破，
// 内置常用密钥字典（与仓库根 ShiroAttack2-master/data/shiro_keys.txt 同源，1109 条）。
//
// 原理（Shiro-550 / CVE-2016-4437）：
//   - Shiro 的 CookieRememberMeManager 用固定 AES 密钥加密"序列化的 PrincipalCollection"
//     放进 rememberMe Cookie；解密/反序列化失败时响应头出现 Set-Cookie: rememberMe=deleteMe。
//   - 判定 oracle：**用候选密钥加密一份合法序列化载荷**发给目标——密钥正确 ⇒ 服务端解密+
//     反序列化成功 ⇒ 响应**不带** deleteMe；密钥错误 ⇒ 解密失败 ⇒ 响应带 deleteMe。
//   - 载荷用**空的 SimplePrincipalCollection**（与 ShiroAttack2 KeyEcho 同款，112 字节，
//     由本机 JDK + shiro-core-1.2.4 实际序列化导出——空集合不携带任何主体，只用于探密钥）。
//   - 模式两族：AES-CBC/PKCS5（shiro <1.4.2 默认）与 AES-GCM/NoPadding+128 位 tag
//     （shiro >=1.4.2 默认），IV 都是 16 字节且前置于密文（与 shiro AesCipherService 输出格式一致；
//     GCM 用 16 字节 IV 是 shiro 的真实行为，Go 侧 NewGCMWithNonceSize(16) 精确复现）。
//
// 判定纪律（防误报，与命令执行检测同一"证据不可反射"思路）：
//   1. 前置探测：Cookie 记住 rememberMe=1 发一次，响应必须出现 deleteMe 才算确认 Shiro 特征；
//   2. oracle 有效性对照：发一条"必然错误的密钥"（全 0x00 密钥）加密载荷，必须**触发** deleteMe——
//      否则说明该目标不会对解密失败回 deleteMe，爆破判定不可信，直接终止（不发剩余字典）；
//   3. 候选命中复核：换新 IV 重发一遍命中密钥（仍不得出现 deleteMe）+ 对照组重发
//      （必须重新出现 deleteMe），两项都成立才上报——排除"响应偶尔不带 Cookie"的抖动。
//
// 请求口径：全部走 sqliRequest 汇聚点（门禁/Hook/快照/计数/健康度），与其它特权检测一致。
// 快照窗口：字典可达千级请求，lastSnapshots 用"探针 + 最近 N 条"的滚动窗口控制内存
//（命中那条永远在窗口内，证明链完整）。
// ============================================================

//go:embed shiro_keys.txt
var shiroKeysRaw string

// shiroSerializedPrincipalB64 空 SimplePrincipalCollection 的 Java 序列化字节（base64）。
// 由 JDK 1.8 + shiro-core-1.2.4 执行 `oos.writeObject(new SimplePrincipalCollection())` 导出
//（112 字节；生成器存 TestSecScan/out/GenShiroPayload.java 供复现）。不要手改——改了服务端
// 反序列化会失败，所有密钥都会被判"错误"。
const shiroSerializedPrincipalB64 = "rO0ABXNyADJvcmcuYXBhY2hlLnNoaXJvLnN1YmplY3QuU2ltcGxlUHJpbmNpcGFsQ29sbGVjdGlvbqh/WCXGowhKAwABTAAPcmVhbG1QcmluY2lwYWxzdAAPTGphdmEvdXRpbC9NYXA7eHBwdwEAeA=="

// shiroDefaultKey Shiro <=1.2.4 的硬编码默认密钥（字典第一条，也是历史上命中率最高的一条）
const shiroDefaultKey = "kPH+bIxk5D2deZiIxcaaaA=="

// shiroRememberMeMarker 服务端"解密失败"的响应特征（小写比对；真实形态 Set-Cookie: rememberMe=deleteMe）
const shiroRememberMeMarker = "rememberme=deleteme"

// shiroSnapshotWindow 爆破过程中 lastSnapshots 的滚动窗口大小（探针快照恒保留 + 最近 N 条）
const shiroSnapshotWindow = 4

// shiroKeyDict 内置密钥字典（保持文件顺序；空行、非法 base64、非合法 AES 密钥长度的行跳过——
// ShiroAttack2 原版字典实测混有一条 19 字节脏条目 YTM0NZomIzI2OTsmIzM0NTueYQ==；
// 不去重——文件本身已去重，顺序即"常见度"优先级，命中即停所以顺序影响速度）。
func shiroKeyDict() []string {
	return shiroKeyDictFrom(shiroKeysRaw)
}

// shiroKeyDictFrom 从原始文本解析密钥字典（纯函数，供内嵌字典与专项规则字典共用）：
// 每行一个 base64 密钥；空行、非法 base64、非合法 AES 密钥长度（16/24/32 字节）跳过；
// 顺序即"常见度"优先级（命中即停，顺序影响速度）。
func shiroKeyDictFrom(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	// 兼容两种形态：yaml 块标量的真实换行，与 GUI 单行编辑约定里的字面 `\n` 转义
	//（confType.SpecialRule 的转义口径："值里的 \n 表示换行"）。
	if !strings.Contains(raw, "\n") && strings.Contains(raw, `\n`) {
		raw = strings.ReplaceAll(raw, `\n`, "\n")
	}
	var keys []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(raw, "\n") {
		// TrimSpace 去首尾；再剥**内部**空白——同源字典实测混有 "…prsdag ==" 这种中间带空格的
		// 脏行（base64 里空白无意义，剥掉即是合法密钥，剥后仍非法才跳过）
		k := strings.TrimSpace(strings.TrimRight(line, "\r"))
		k = strings.Join(strings.Fields(k), "")
		if k == "" || seen[k] {
			continue
		}
		rawKey, err := base64.StdEncoding.DecodeString(k)
		if err != nil {
			continue
		}
		if len(rawKey) != 16 && len(rawKey) != 24 && len(rawKey) != 32 {
			continue // 不是合法 AES 密钥长度（128/192/256 位），目标侧不可能配置
		}
		seen[k] = true
		keys = append(keys, k)
	}
	return keys
}

// shiroRuleKeyDict 模板专项规则里的用户自定义字典（vuln-000020.yaml 的 SpecialRules.shiroKeys，
// 用户可直接编辑 yaml 增减密钥）。规则里没配或配的条目全部非法时返回 nil（调用方回落内置字典）。
func (s *Scanner) shiroRuleKeyDict() []string {
	raw := s.optVulnSpecialRule("shiroKeys")
	if raw == "" {
		return nil
	}
	return shiroKeyDictFrom(raw)
}

// shiroPKCS7Pad PKCS7 填充（AES 块 16 字节；PKCS5 与 PKCS7 在 16 字节块下等价）
func shiroPKCS7Pad(data []byte) []byte {
	pad := aes.BlockSize - len(data)%aes.BlockSize
	return append(data, bytes.Repeat([]byte{byte(pad)}, pad)...)
}

// shiroBuildCBC 构造 CBC 模式的 rememberMe Cookie 值：base64(IV(16) || AES-CBC(PKCS5(载荷)))。
// 与 shiro AesCipherService.encrypt 的输出格式一致（IV 前置）。
func shiroBuildCBC(key, iv, payload []byte) (string, error) {
	if len(key) != 16 && len(key) != 24 && len(key) != 32 {
		return "", fmt.Errorf("非法 AES 密钥长度 %d", len(key))
	}
	if len(iv) != aes.BlockSize {
		return "", fmt.Errorf("非法 IV 长度 %d", len(iv))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	padded := shiroPKCS7Pad(payload)
	out := make([]byte, aes.BlockSize+len(padded))
	copy(out, iv)
	mode := cipher.NewCBCEncrypter(block, iv)
	mode.CryptBlocks(out[aes.BlockSize:], padded)
	return base64.StdEncoding.EncodeToString(out), nil
}

// shiroBuildGCM 构造 GCM 模式的 rememberMe Cookie 值：base64(IV(16) || AES-GCM(载荷)||tag)。
// shiro >=1.4.2 的 AesCipherService 默认 GCM/NoPadding + 16 字节 IV + 128 位 tag；
// Go 的 gcm.Seal 输出自带 16 字节 tag，NewGCMWithNonceSize(16) 对齐 shiro 的 IV 口径。
func shiroBuildGCM(key, iv, payload []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, aes.BlockSize)
	if err != nil {
		return "", err
	}
	out := make([]byte, 0, len(iv)+len(payload)+gcm.Overhead())
	out = append(out, iv...)
	out = gcm.Seal(out, iv, payload, nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// shiroRandomIV 生成 16 字节随机 IV（每次请求独立——与真实 shiro 行为一致，
// 也保证同一密钥两次请求的 Cookie 不同，防目标侧缓存干扰判定）
func shiroRandomIV() []byte {
	iv := make([]byte, aes.BlockSize)
	_, _ = rand.Read(iv)
	return iv
}

// shiroRespHasDeleteMe 判断响应是否带 rememberMe=deleteMe 特征（响应头文本小写比对，
// 兼容 Set-Cookie 在多行/多值头部下的各种形态）
func shiroRespHasDeleteMe(resp *T.HttpResponse) bool {
	if resp == nil {
		return false
	}
	if strings.Contains(strings.ToLower(resp.RawHeaders), shiroRememberMeMarker) {
		return true
	}
	for _, v := range resp.Headers["Set-Cookie"] {
		if strings.Contains(strings.ToLower(v), shiroRememberMeMarker) {
			return true
		}
	}
	return false
}

// mergeRememberMeCookie 把 rememberMe=<value> 合并进既有 Cookie 串（纯函数，便于单测）：
// 先移除已有的 rememberMe 项（探测/爆破值不与会话 Cookie 冲突），再追加新值。
// 会话认证态（JSESSIONID 等）原样保留——打登录后的目标必须带着会话打。
func mergeRememberMeCookie(existing, value string) string {
	kept := make([]string, 0, 8)
	for _, part := range strings.Split(strings.TrimSpace(existing), ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name := part
		if i := strings.IndexByte(part, '='); i > 0 {
			name = strings.TrimSpace(part[:i])
		}
		if strings.EqualFold(name, "rememberMe") {
			continue
		}
		kept = append(kept, part)
	}
	kept = append(kept, "rememberMe="+value)
	return strings.Join(kept, "; ")
}

// shiroSpecialRuleInt 从模板专项规则里读整数参数（缺省/非法返回 def）
func (s *Scanner) shiroSpecialRuleInt(name string, def int) int {
	v := s.optVulnSpecialRule(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return def
	}
	return n
}

// optVulnSpecialRule 读当前漏洞模板专项规则里**最后一个**同名键（与 vuln-000016 的
// PathScanTplId 同款"遍历取值"口径；模板侧通常只配一条）
func (s *Scanner) optVulnSpecialRule(name string) string {
	if s.opt.VulnForm == nil {
		return ""
	}
	v := ""
	for _, mr := range s.opt.VulnForm.MatchRules {
		for _, rule := range mr.SpecialRules {
			if val, ok := rule[name]; ok {
				v = strings.TrimSpace(val)
			}
		}
	}
	return v
}

// shiroKeyBruteScan vuln-000020 Shiro rememberMe 密钥爆破检测入口
func (s *Scanner) shiroKeyBruteScan() (int64, bool) {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}

	// 字典来源优先级：模板专项规则 shiroKeys（用户编辑 vuln-000020.yaml 即可增减）→ 内置 1109 条。
	// 两侧都为空才放弃（规则字典条目非法时逐条过滤，剩余空 = 视为未配置）。
	dict := s.shiroRuleKeyDict()
	dictFromRule := len(dict) > 0
	if !dictFromRule {
		dict = shiroKeyDict()
	}
	if len(dict) == 0 {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.shiroKey-07"}, "")
		return s.privReqNum, false
	}
	payload := shiroSerializedPayload()
	if len(payload) == 0 {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.shiroKey-08"}, "")
		return s.privReqNum, false
	}
	// 请求预算：默认 = 字典 × 2 模式 + 探测/对照/复核开销；专项规则 maxRequests 可收紧
	budget := s.shiroSpecialRuleInt("maxRequests", len(dict)*2+16)
	keepFrom := len(s.lastSnapshots)

	// ── 1. 前置探测：rememberMe=1 → 响应须出现 deleteMe ──────────────────────────
	probe := *baseReq
	probe.Cookie = mergeRememberMeCookie(baseReq.Cookie, "1")
	probeResp, _ := s.sqliRequest(&probe)
	budget--
	if probeResp == nil {
		return s.privReqNum, false
	}
	if !shiroRespHasDeleteMe(probeResp) {
		// 不是 Shiro rememberMe 特征（或 rememberMe 管理器未启用）→ 爆破没有判定依据，跳过
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.shiroKey-01"}, "",
			s.baseURL)
		s.shiroTrimSnapshots(keepFrom)
		return s.privReqNum, false
	}
	// 探针快照永久保留（命中后它是"确认 Shiro 特征"的证明包之一）

	// ── 2. oracle 有效性对照：必然错误的密钥必须触发 deleteMe ─────────────────────
	zeroKey := make([]byte, 16) // 全 0x00 密钥：真实目标不可能配置它
	ctrl, err := shiroBuildCBC(zeroKey, shiroRandomIV(), payload)
	if err != nil {
		return s.privReqNum, false
	}
	if !s.shiroTryCookie(baseReq, ctrl, &budget, keepFrom) {
		// 对照组没有触发 deleteMe ⇒ 该目标对"解密失败"不回 deleteMe ⇒ 爆破判定不可信，
		// 继续跑只会把每个密钥都误判成命中
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.shiroKey-06"}, "",
			s.baseURL)
		s.shiroTrimSnapshots(keepFrom)
		return s.privReqNum, false
	}

	// ── 3. 密钥爆破：CBC（shiro <1.4.2 与自配静态密钥的主力）→ GCM（shiro >=1.4.2）────
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.shiroKey-02"}, "",
		s.baseURL, len(dict))
	for _, mode := range []struct {
		Name  string
		Build func(key, iv, payload []byte) (string, error)
	}{
		{"AES-CBC", shiroBuildCBC},
		{"AES-GCM", shiroBuildGCM},
	} {
		for _, key := range dict {
			if s.isClosed.Load() || budget <= 0 {
				conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.shiroKey-05"}, "",
					s.baseURL, budget, len(dict))
				s.shiroTrimSnapshots(keepFrom)
				return s.privReqNum, false
			}
			kb, _ := base64.StdEncoding.DecodeString(key)
			value, err := mode.Build(kb, shiroRandomIV(), payload)
			if err != nil {
				continue
			}
			budget--
			if s.shiroTryCookie(baseReq, value, nil, keepFrom) {
				continue // deleteMe ⇒ 密钥错误，下一把
			}
			// 候选命中：响应没有 deleteMe —— 复核两步（防抖动误报）
			if !s.shiroConfirmKey(baseReq, kb, mode.Build, payload, &budget, keepFrom) {
				continue
			}
			// 命中成立：留证据、上报（onVulnFound 由 runPrivilegeVulnScan 统一调用）
			s.addPrivHitKeyword(key, "rememberMe=deleteMe")
			s.privHitMatchRule = "Shiro rememberMe 反序列化密钥命中：前置探测 rememberMe=1 触发 " +
				"rememberMe=deleteMe 确认 Shiro 特征；用该密钥加密合法序列化载荷发送后响应不再带 " +
				"deleteMe（错误密钥对照组仍会触发），即服务端能以该密钥完成 AES 解密+反序列化。" +
				"命中密钥[" + key + "] 模式[" + mode.Name + "]"
			conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.shiroKey-03"}, "",
				s.baseURL, key, mode.Name, s.privReqNum)
			// 判定规则留痕必须在最终快照 trim 之后落——trim 会移动下标，
			// MatchEvidence.HitResponseIndex 要对准 buildVulnDetail 时的最终快照位置。
			s.shiroTrimSnapshots(keepFrom)
			s.shiroAppendEvidence(key, mode.Name, dictFromRule, keepFrom, value)
			return s.privReqNum, true
		}
	}

	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.shiroKey-04"}, "",
		s.baseURL, len(dict), s.privReqNum)
	s.shiroTrimSnapshots(keepFrom)
	return s.privReqNum, false
}

// shiroSerializedPayload 返回内嵌的合法序列化载荷字节（每次独立解码，调用方可自由持有）
func shiroSerializedPayload() []byte {
	b, err := base64.StdEncoding.DecodeString(shiroSerializedPrincipalB64)
	if err != nil {
		return nil
	}
	return b
}

// shiroTryCookie 用给定 rememberMe Cookie 值发一次请求，返回"响应是否带 deleteMe"。
// budget 非 nil 时扣减预算并检查余量（余量不足直接按"错误密钥"处理，避免超额发包）。
func (s *Scanner) shiroTryCookie(baseReq *T.HttpRequest, rememberMeValue string, budget *int, keepFrom int) bool {
	if budget != nil {
		if *budget <= 0 {
			return true // 无预算 = 视为失败路径，不发包
		}
		*budget--
	}
	req := *baseReq
	req.Cookie = mergeRememberMeCookie(baseReq.Cookie, rememberMeValue)
	resp, _ := s.sqliRequest(&req)
	if keepFrom >= 0 {
		s.shiroTrimSnapshots(keepFrom)
	}
	return shiroRespHasDeleteMe(resp)
}

// shiroConfirmKey 候选命中复核：① 换新 IV 重发命中密钥（不得出现 deleteMe）；
// ② 对照组（全 0x00 密钥 CBC）重发（必须重新出现 deleteMe，证明 oracle 仍然可信）。
// 任一步失败按未命中处理（继续爆破下一把）。
func (s *Scanner) shiroConfirmKey(baseReq *T.HttpRequest, key []byte, build func(key, iv, payload []byte) (string, error), payload []byte, budget *int, keepFrom int) bool {
	if budget != nil && *budget <= 0 {
		return false
	}
	// ① 命中密钥换新 IV 重发
	value, err := build(key, shiroRandomIV(), payload)
	if err != nil {
		return false
	}
	if s.shiroTryCookie(baseReq, value, budget, keepFrom) {
		return false // 复核时出现了 deleteMe ⇒ 上一次是抖动，密钥不可信
	}
	// ② 对照组必须重新触发 deleteMe（oracle 仍可信）
	zeroKey := make([]byte, 16)
	ctrl, err := shiroBuildCBC(zeroKey, shiroRandomIV(), payload)
	if err != nil {
		return false
	}
	return s.shiroTryCookie(baseReq, ctrl, budget, keepFrom)
}

// shiroTrimSnapshots 爆破期间的快照滚动窗口：保留 keepFrom 之前的既有快照 + 探针快照
//（keepFrom 处）+ 最近 shiroSnapshotWindow 条（命中那条永远在窗口内，证明链完整）。
// 千级请求全量留快照会把内存吃爆——这是与"目录扫描"同类的高请求量检测器必须自己管的账。
func (s *Scanner) shiroTrimSnapshots(keepFrom int) {
	if keepFrom < 0 || keepFrom >= len(s.lastSnapshots) {
		return
	}
	extra := len(s.lastSnapshots) - keepFrom - 1 // 探针之外的新增快照数
	if extra <= shiroSnapshotWindow {
		return
	}
	probe := s.lastSnapshots[keepFrom]
	tail := s.lastSnapshots[len(s.lastSnapshots)-shiroSnapshotWindow:]
	trimmed := make([]RequestResponseSnapshot, 0, keepFrom+1+len(tail))
	trimmed = append(trimmed, s.lastSnapshots[:keepFrom]...)
	trimmed = append(trimmed, probe)
	trimmed = append(trimmed, tail...)
	s.lastSnapshots = trimmed
}

// ============================================================================
// 判定规则留痕（2026-11-19 用户需求）：vuln-000020 没有 yaml MatchRules 可走 evalSingleRule
// 的自动留痕链路，检测器在命中时**手工补写 MatchEvidence**——GUI 漏洞详情「判定规则」区块
// 逐条展示，其中"命中密钥"单独成行（Evidence 就是 key 原文），用户不用去请求报文里翻 Cookie。
// ============================================================================

// shiroSnapshotIndexByCookie 在当前快照窗口里找"请求 Cookie 含指定片段"的快照下标
//（从后往前找，命中请求是最近发送的之一；找不到返回 -1）。
// 必须在**最终 trim 之后**调用——trim 会改变下标，留痕要在位置稳定后落。
func (s *Scanner) shiroSnapshotIndexByCookie(fragment string) int {
	if fragment == "" {
		return -1
	}
	for i := len(s.lastSnapshots) - 1; i >= 0; i-- {
		if strings.Contains(s.lastSnapshots[i].Cookie, fragment) {
			return i
		}
	}
	return -1
}

// shiroAppendEvidence 把整条判定链写成 4 条 MatchEvidence（index 从 1 起，与模板规则序号口径一致）：
//  1. 前置探测（探针包）：rememberMe=1 → 响应出现 deleteMe ⇒ 确认 Shiro 特征；
//  2. oracle 对照：全 0x00 错误密钥加密载荷 → 仍触发 deleteMe ⇒ 判定 oracle 可信；
//  3. **命中密钥**（Evidence = key 原文 + 模式）：合法载荷用该密钥加密发送 → 响应不带 deleteMe；
//  4. 复核：换 IV 重发仍不带 deleteMe + 错误密钥对照组重新触发 deleteMe。
//
// probeIdx = 探针快照下标（trim 后恒为 keepFrom）；必须在最终 trim 之后调用。
// hitValue = 命中那次请求的 rememberMe Cookie 值（加密载荷的 base64，**不是密钥**）——
// 用它从快照窗口反查命中包下标（对准 buildVulnDetail 时的最终快照位置）。
func (s *Scanner) shiroAppendEvidence(key, modeName string, dictFromRule bool, probeIdx int, hitValue string) {
	base := len(s.matchEvidence)
	hitIdx := s.shiroSnapshotIndexByCookie("rememberMe=" + hitValue)
	dictSrc := "内置字典（shiro_keys.txt）"
	if dictFromRule {
		dictSrc = "模板专项规则 shiroKeys（vuln-000020.yaml）"
	}
	s.matchEvidence = append(s.matchEvidence,
		conf.MatchEvidence{
			Index: base + 1, MatchType: "text", Target: "header", Condition: "contains",
			Content: "Set-Cookie: rememberMe=deleteMe（探针 Cookie: rememberMe=1）",
			Logic:   "", ResponseIndex: -1, HitResponseIndex: probeIdx, Hit: true,
			Evidence: "响应触发 rememberMe=deleteMe ⇒ 目标启用 Shiro rememberMe",
		},
		conf.MatchEvidence{
			Index: base + 2, MatchType: "text", Target: "header", Condition: "contains",
			Content: "全 0x00 错误密钥加密的合法载荷 ⇒ 响应必须出现 deleteMe（oracle 对照）",
			Logic:   "and", ResponseIndex: -1, HitResponseIndex: -1, Hit: true,
			Evidence: "错误密钥触发 deleteMe ⇒ 解密失败必回 deleteMe，判定 oracle 可信" +
				"（对照包不进快照窗口——千级请求只保留探针+最近几条，结论由探针与复核包共同佐证）",
		},
		conf.MatchEvidence{
			Index: base + 3, MatchType: "text", Target: "header", Condition: "not_contains",
			Content: "命中密钥加密的合法序列化载荷 ⇒ 响应不再出现 rememberMe=deleteMe",
			Logic:   "and", ResponseIndex: -1, HitResponseIndex: hitIdx, Hit: true,
			Evidence: "命中密钥[" + key + "] 加密模式[" + modeName + "] 字典来源[" + dictSrc + "]：" +
				"服务端以该密钥完成 AES 解密+反序列化（响应无 deleteMe）",
		},
		conf.MatchEvidence{
			Index: base + 4, MatchType: "text", Target: "header", Condition: "contains",
			Content: "复核：命中密钥换 IV 重发仍不带 deleteMe；错误密钥对照组重新触发 deleteMe",
			Logic:   "and", ResponseIndex: -1, HitResponseIndex: hitIdx, Hit: true,
			Evidence: "复核通过：命中密钥两次请求均无 deleteMe，错误密钥对照组均触发 deleteMe",
		},
	)
}
