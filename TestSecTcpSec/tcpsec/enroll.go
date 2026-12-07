package tcpsec

// enroll.go —— 注册令牌（零接触扩容的关键，2026-09-19 新增）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 「先部署 10 个节点，过几天再加 10 个」——要求新增节点**不需要任何人工操作**。
//
// 做法：控制器生成一枚**部署令牌**，运维把它一次性写进节点包模板（ScanConfig.yaml 的
// `scan.EnrollToken`，或环境变量 TSS_ENROLL_TOKEN）。此后每台新节点首启都会拿这枚令牌
// 自动换取自己的证书，**无需改配置、无需在 GUI 点审批**。
//
// 为什么令牌不像 TcpKey 那样致命（这是本方案成立的前提）：
//   · 令牌**不参与任何流量加解密** —— 各节点会话密钥由 TLS 各自协商，令牌泄露解不开既有流量；
//   · 令牌**不能冒充已有节点** —— 冒充需要那台节点的私钥；
//   · 令牌可设有效期与使用次数上限，可随时轮换；
//   · 令牌只在注册那一刻有用，注册完成后即无用。
// 它唯一的滥用面是「用令牌注册一个假节点」，由「有效期 + 次数上限 + 注册通知/审计 +
// 可选严格模式（待审批）」共同兜住。
//
// 存储：磁盘上**只存 sha256 哈希**，明文只在创建时返回一次（与密码存储同一原则）。
//
// ============================================================================
// 首次注册怎么确认"对面是真控制器"（令牌挑战-应答）
// ============================================================================
// 新节点首启时**还没有 CA**，无法用常规方式校验控制器的服务端证书；若此时直接
// `InsecureSkipVerify` 收下对方给的证书与 CA，则首连的中间人可以冒充控制器并让节点
// 永久信任它（盲 TOFU，是这类引导流程最常见的漏洞）。
//
// 做法：注册请求带一个节点生成的随机 nonce，控制器用 **HMAC-SHA256(ProofKey, nonce)** 应答；
// 节点用自己手里的令牌算出同一个 ProofKey 并比对，一致才认为对面确实持有该令牌（= 真控制器），
// 随后才信任返回的 CA 与证书。
//
// 为什么存 ProofKey 不等于存明文令牌：
//   - `ProofKey = sha256("tss-enroll-proof\x00" + 明文)`，是**单向**派生，无法反推明文；
//   - ProofKey **不能当令牌用**：令牌校验比的是 sha256(明文)，与 ProofKey 不同；
//   - 泄露 ProofKey 的人可以伪造"我是控制器"的证明，但那需要先拿到控制器上的文件——
//     而拿到控制器文件的人本来就已经拥有全部权限（不在本威胁模型内）。

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// TokenSecretPrefix 令牌明文前缀。带上它便于运维/日志识别"这是一枚注册令牌"，
// 也便于在代码与文档里被扫描到（防止误贴进公开仓库）。
const TokenSecretPrefix = "tss1_"

const enrollStoreFile = "enroll.json"

// 令牌默认有效期。取 90 天：足够覆盖"今天部署一批、过几周再补一批"的节奏，
// 又不至于让一枚泄露的令牌长期可用。
const DefaultTokenTTL = 90 * 24 * time.Hour

// EnrollToken 令牌记录。**不含明文**，只有哈希与派生证明密钥。
type EnrollToken struct {
	ID       string `json:"id"`
	Hash     string `json:"hash"`     // sha256(明文) 的 hex
	ProofKey string `json:"proofKey"` // 派生自令牌的 HMAC 密钥（hex）——见下方「首次注册怎么确认对面是真控制器」
	Role     string `json:"role"`     // 绑定角色（gui/scan/ai）；空串 = 任意角色
	Note     string `json:"note"`     // 备注（运维标注用途，如"2026Q4 新增扫描节点"）
	// Kind 令牌种类："" = 手工创建的长期令牌；"window" = **开放注册窗口**令牌
	// （由设置页那个开关创建，短有效期、随窗口关闭而吊销，见 server.go 的 OpenEnrollWindow）
	Kind string `json:"kind,omitempty"`

	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	MaxUses   int       `json:"maxUses"` // 0 = 不限次数
	Uses      int       `json:"uses"`
	Revoked   bool      `json:"revoked"`
}

// Usable 该令牌当前是否可用（不校验角色）。
func (t *EnrollToken) Usable(now time.Time) error {
	if t.Revoked {
		return errors.New("令牌已被吊销")
	}
	if now.After(t.ExpiresAt) {
		return fmt.Errorf("令牌已于 %s 过期", t.ExpiresAt.Format(time.RFC3339))
	}
	if t.MaxUses > 0 && t.Uses >= t.MaxUses {
		return fmt.Errorf("令牌使用次数已达上限（%d/%d）", t.Uses, t.MaxUses)
	}
	return nil
}

// tokenDoc enroll.json 的结构。
type tokenDoc struct {
	Tokens []*EnrollToken `json:"tokens"`
}

// TokenStore 令牌存储（并发安全，落盘持久化）。
//
// **必须能感知外部改动**：运维用命令行（`TestSecController tcpsec token new|revoke`）改的是**文件**，
// 而运行中的控制器内存里是启动时加载的副本——若不重载，命令行创建的令牌对运行中的控制器无效
// （实测踩到：节点拿新令牌注册被回 403 invalid token）。故每次校验/列举前按 mtime+size 判断是否重载。
type TokenStore struct {
	mu     sync.Mutex
	path   string
	tokens []*EnrollToken
	mtime  time.Time
	size   int64
}

// LoadOrCreateTokenStore 加载令牌存储；文件不存在则视为空存储（不报错——
// 没有令牌时注册会被拒，这是安全默认值，而不是启动失败）。
func LoadOrCreateTokenStore(dir string) (*TokenStore, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("令牌存储目录不能为空")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建令牌存储目录失败: %w", err)
	}
	s := &TokenStore{path: filepath.Join(dir, enrollStoreFile)}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("读取令牌存储失败: %w", err)
	}
	var doc tokenDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("解析令牌存储失败: %w", err)
	}
	s.tokens = doc.Tokens
	if st, serr := os.Stat(s.path); serr == nil {
		s.mtime = st.ModTime()
		s.size = st.Size()
	}
	return s, nil
}

// reloadIfChanged 文件被外部改动时重新加载。**调用方必须已持有 s.mu**。
// 用 mtime+size 判断，避免每次注册都读盘；重载失败时保留旧列表（宁可用旧数据也不清空）。
func (s *TokenStore) reloadIfChanged() {
	st, err := os.Stat(s.path)
	if err != nil {
		return
	}
	if st.ModTime().Equal(s.mtime) && st.Size() == s.size {
		return
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var doc tokenDoc
	if json.Unmarshal(raw, &doc) != nil {
		return
	}
	s.tokens = doc.Tokens
	s.mtime = st.ModTime()
	s.size = st.Size()
}

// Create 生成一枚新令牌，返回**明文**（只此一次）与记录。
//
// role 为空表示不绑定角色（该令牌可为任意角色注册）；生产建议绑定，缩小滥用面。
func (s *TokenStore) Create(role string, ttl time.Duration, maxUses int, note string) (secret string, tok *EnrollToken, err error) {
	return s.CreateWithKind(role, ttl, maxUses, note, "")
}

// CreateWithKind 与 Create 相同，但可指定令牌种类（见 EnrollToken.Kind）。
func (s *TokenStore) CreateWithKind(role string, ttl time.Duration, maxUses int, note, kind string) (secret string, tok *EnrollToken, err error) {
	if role != "" && !ValidRole(role) {
		return "", nil, fmt.Errorf("未知角色 %q", role)
	}
	if ttl <= 0 {
		ttl = DefaultTokenTTL
	}
	if maxUses < 0 {
		maxUses = 0
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("生成令牌随机数失败: %w", err)
	}
	secret = TokenSecretPrefix + base64.RawURLEncoding.EncodeToString(raw)
	idRaw := make([]byte, 6)
	if _, err := rand.Read(idRaw); err != nil {
		return "", nil, fmt.Errorf("生成令牌 ID 失败: %w", err)
	}
	now := time.Now()
	tok = &EnrollToken{
		ID:        hex.EncodeToString(idRaw),
		Hash:      hashSecret(secret),
		ProofKey:  ProofKeyHex(secret),
		Role:      role,
		Note:      note,
		Kind:      kind,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
		MaxUses:   maxUses,
	}
	s.mu.Lock()
	// 2026-11-04：写前先感知外部改动。控制器运行期间运维用命令行新增令牌时，
	// 若这里直接用启动时的内存列表 append + 整表落盘，会把命令行刚写入的令牌覆盖掉
	// （真机场景：GUI 注册一个节点触发 Consume，恰好把 CLI 新令牌写丢）。
	s.reloadIfChanged()
	s.tokens = append(s.tokens, tok)
	if err := s.persistLocked(); err != nil {
		// 落盘失败：回滚内存里的新增项，避免"内存有、磁盘没有"的假成功
		s.tokens = s.tokens[:len(s.tokens)-1]
		s.mu.Unlock()
		return "", nil, err
	}
	s.mu.Unlock()
	return secret, tok, nil
}

// Validate 校验明文令牌并返回对应记录。
//
// 用**常量时间比较**逐条比对哈希：令牌数量很少（个位数），代价可忽略；
// 用 map 直接查哈希虽然更快，但会引入"命中与否的时序差异"。
func (s *TokenStore) Validate(secret, role string) (*EnrollToken, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return nil, errors.New("未提供注册令牌")
	}
	want := hashSecret(secret)
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChanged()

	var hit *EnrollToken
	for _, t := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(want)) == 1 {
			hit = t
			break
		}
	}
	if hit == nil {
		return nil, errors.New("注册令牌无效")
	}
	if err := hit.Usable(now); err != nil {
		return nil, err
	}
	if hit.Role != "" && hit.Role != role {
		return nil, fmt.Errorf("该令牌仅可用于角色 %s，不能用于 %s", hit.Role, role)
	}
	return hit, nil
}

// Consume 记录一次成功使用（次数 +1 并落盘）。
func (s *TokenStore) Consume(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChanged()
	for _, t := range s.tokens {
		if t.ID == id {
			t.Uses++
			return s.persistLocked()
		}
	}
	return nil
}

// Revoke 吊销令牌（已注册的节点不受影响，只是不能再注册新节点）。
func (s *TokenStore) Revoke(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChanged()
	found := false
	for _, t := range s.tokens {
		if t.ID == id {
			t.Revoked = true
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("未找到令牌 %s", id)
	}
	return s.persistLocked()
}

// TokenKindWindow 开放注册窗口令牌的种类标记。
const TokenKindWindow = "window"

// RevokeAllOfKind 吊销某一种类的全部令牌，返回被吊销的条数。
// 控制器启动时用它清理上次残留的窗口令牌——**重启即关窗**是更安全的默认
// （否则窗口会在进程重启后"看不见地"继续有效到 TTL）。
func (s *TokenStore) RevokeAllOfKind(kind string) int {
	return s.RevokeAllOfKindExcept(kind, "")
}

// RevokeAllOfKindExcept 与 RevokeAllOfKind 相同，但**保留 keepID 这一枚**不吊销。
//
// 用途（2026-11-04）：`TestSecController enroll open` 在启动控制器前生成窗口令牌，
// 随后控制器启动时的"重启即关窗"清理会把刚打印给用户的口令一并吊销。启动方把
// 本次进程内生成的令牌 ID 传进来，即可只清理历史残留、保留现场生成的这一枚。
// keepID 为空等价于 RevokeAllOfKind。
func (s *TokenStore) RevokeAllOfKindExcept(kind, keepID string) int {
	if kind == "" {
		return 0
	}
	keepID = strings.TrimSpace(keepID)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChanged()
	n := 0
	for _, t := range s.tokens {
		if t.Kind != kind || t.Revoked {
			continue
		}
		if keepID != "" && t.ID == keepID {
			continue
		}
		t.Revoked = true
		n++
	}
	if n > 0 {
		_ = s.persistLocked()
	}
	return n
}

// UsableByID 指定 ID 的令牌当前是否可用（未吊销/未过期/次数未耗尽）。
// 控制器启动时用它确认"命令行刚生成的窗口令牌"确实还在，再决定跳过自动开窗。
func (s *TokenStore) UsableByID(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChanged()
	now := time.Now()
	for _, t := range s.tokens {
		if t.ID == id {
			return t.Usable(now) == nil
		}
	}
	return false
}

// OwnsSecret 判断一枚明文令牌是否是**本控制器签发的**（不论种类/角色/是否仍可用）。
//
// 用途（2026-11-15）：控制器补写循环对"托管端"重写引导令牌前，用它保护运维通过
// CLI/设置页创建的每节点令牌——只要端配置里的令牌是本控制器的（哪怕已过期），
// 一律不动，那是运维意志；只有**别的控制器的**令牌（多套部署串写/控制器重装遗留）
// 才会被 BootstrapToken 接管。
//
// 与 Validate 的区别：Validate 校验"可用且角色匹配"，本函数只回答"是不是我签的"。
func (s *TokenStore) OwnsSecret(secret string) bool {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return false
	}
	want := hashSecret(secret)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChanged()
	for _, t := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(want)) == 1 {
			return true
		}
	}
	return false
}

// TokenKindBootstrap 预共享引导令牌（控制器生成并写进三端配置，见控制器 dispatch/TcpSecBootstrap.go）。
const TokenKindBootstrap = "bootstrap"

// EnsureSecret 登记一枚**已存在**的令牌明文（与 Create 的区别：明文不由本函数生成，
// 而是调用方（控制器）自己生成并持久化在配置里，重启后仍是同一枚）。
//
// 幂等：哈希已存在则直接返回 false；已存在但被吊销过则**不复活**（吊销优先）。
func (s *TokenStore) EnsureSecret(secret, role, note, kind string, ttl time.Duration) (created bool, err error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return false, errors.New("令牌明文不能为空")
	}
	if ttl <= 0 {
		ttl = 10 * 365 * 24 * time.Hour // 引导令牌默认长期有效（部署级共享秘密，由运维轮换）
	}
	want := hashSecret(secret)
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChanged()
	for _, t := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(want)) == 1 {
			return false, nil
		}
	}
	idRaw := make([]byte, 6)
	if _, rerr := rand.Read(idRaw); rerr != nil {
		return false, fmt.Errorf("生成令牌 ID 失败: %w", rerr)
	}
	s.tokens = append(s.tokens, &EnrollToken{
		ID:        hex.EncodeToString(idRaw),
		Hash:      want,
		ProofKey:  ProofKeyHex(secret),
		Role:      role,
		Note:      note,
		Kind:      kind,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
	})
	if perr := s.persistLocked(); perr != nil {
		s.tokens = s.tokens[:len(s.tokens)-1]
		return false, perr
	}
	return true, nil
}

// List 返回令牌清单（**不含明文**），供 GUI 展示与排障。
func (s *TokenStore) List() []EnrollToken {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChanged()
	out := make([]EnrollToken, 0, len(s.tokens))
	for _, t := range s.tokens {
		out = append(out, *t)
	}
	return out
}

// persistLocked 落盘（**调用方必须已持有 s.mu**）。
//
// 2026-11-04 起：序列化与写入都在锁内完成，且写临时文件后 rename 原子替换。
// 旧实现是"锁内拷贝 → 解锁 → 写盘"，两个并发写者可能各自基于旧快照落盘，
// 后写者把先写者的新增令牌整表覆盖掉。
func (s *TokenStore) persistLocked() error {
	doc := tokenDoc{Tokens: s.tokens}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化令牌存储失败: %w", err)
	}
	if err := writeFile0600Atomic(s.path, raw); err != nil {
		return fmt.Errorf("写入令牌存储失败: %w", err)
	}
	if st, err := os.Stat(s.path); err == nil {
		s.mtime = st.ModTime()
		s.size = st.Size()
	}
	return nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// proofKeyBytes 由令牌明文派生挑战-应答用的 HMAC 密钥（单向，不可反推明文）。
func proofKeyBytes(secret string) []byte {
	h := sha256.New()
	h.Write([]byte("tss-enroll-proof\x00"))
	h.Write([]byte(secret))
	return h.Sum(nil)
}

// ProofKeyHex 令牌证明密钥的 hex 形式（控制器侧存储用）。
func ProofKeyHex(secret string) string {
	return hex.EncodeToString(proofKeyBytes(secret))
}

// Proof 计算挑战应答：HMAC-SHA256(ProofKey, nonce)。
// 控制器侧用存储的 ProofKey 计算；节点侧用自己手里的令牌算出同样的 ProofKey 再比对。
func (t *EnrollToken) Proof(nonce []byte) []byte {
	key, err := hex.DecodeString(t.ProofKey)
	if err != nil || len(key) == 0 {
		return nil
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(nonce)
	return mac.Sum(nil)
}

// VerifyProof 节点侧校验控制器返回的证明（用令牌明文复算）。
func VerifyProof(secret string, nonce, proof []byte) bool {
	if len(proof) == 0 || len(nonce) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, proofKeyBytes(secret))
	mac.Write(nonce)
	want := mac.Sum(nil)
	return hmac.Equal(want, proof)
}
