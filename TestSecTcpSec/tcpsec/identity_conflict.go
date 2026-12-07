package tcpsec

// identity_conflict.go —— 同 UUID 多机器冲突检测（2026-09-19 新增）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 用户把扫描节点/GUI/AiAgent 的**整个目录**拷到新机器部署时，`certs/` 里的
// `node.key` + `node.crt` 也一起被拷走了 —— 两台机器于是持有**同一把私钥、同一个 UUID**。
// 证书绑定的是公钥而不是机器，所以这在密码学上就是**同一个身份**，控制器无法"给它换一个身份"
// （要换必须由新机器自己生成新密钥对并带令牌重新注册）。
//
// 原来的行为是**静默故障**：控制器按 UUID 登记连接，后连上的直接覆盖前一个，
// 两台机器反复互顶、任务派给"最后连上的那台"，而两侧都不报任何错，极难排查。
//
// 现在：**同 UUID 已在线且来源 IP 不同 → 拒绝新连接**（保留两种合法接管：同 IP 接管、
// 旧连接已断开后的接管）。拒绝时返回可区分的标记，节点据此给出"删 certs 目录重新注册"的指引。

import (
	"net"
	"sort"
	"strings"
	"time"
)

// DuplicateIdentityMarker 同 UUID 冲突时返回的响应体标记（与白名单标记同样是可区分的拒绝）。
const DuplicateIdentityMarker = "duplicate_identity"

// IsDuplicateIdentity 判断响应体是否为同 UUID 冲突标记。
func IsDuplicateIdentity(body string) bool {
	return strings.Contains(strings.ToLower(body), DuplicateIdentityMarker)
}

// registerConnStrict 登记控制连接；返回 (旧连接来源地址, 是否被拒)。
//
// 判定规则（只有"两台不同机器同时在线"才拒绝）：
//   - 该 UUID 当前没有在线连接 → 登记，允许；
//   - 已在线但来源 IP **相同** → 允许接管（同机重启、旧 TCP 连接半开）；
//   - 已在线且来源 IP **不同** → **拒绝**（几乎必然是整份目录拷贝；也可能是本机换了 IP
//     而旧连接尚未释放，节点会在旧连接释放后自动接管）。
func (s *Server) registerConnStrict(uuid, remoteAddr string, conn net.Conn) (oldAddr string, rejected bool) {
	ip := ipOfAddr(remoteAddr)
	s.connMu.Lock()
	defer s.connMu.Unlock()
	if cur, ok := s.conns[uuid]; ok && cur != nil {
		curIP := remoteIPOf(cur)
		if curIP != "" && ip != "" && curIP != ip {
			return cur.RemoteAddr().String(), true
		}
	}
	s.conns[uuid] = conn
	return "", false
}

// ipOfAddr 从 "ip:port" 或裸 IP 里取出 IP（取不到返回空串）。
func ipOfAddr(addr string) string {
	if addr == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

// remoteIPOf 取连接的来源 IP（无端口）；取不到返回空串。
func remoteIPOf(conn net.Conn) string {
	if conn == nil || conn.RemoteAddr() == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		return conn.RemoteAddr().String()
	}
	return host
}

// ============================================================================
// 待确认冲突（2026-11-10 新增）：把"被拒"变成"可人工处理"
// ============================================================================
//
// 原来的行为是：409 拒绝，节点报 TcpSec.Client-18（"你可能拷了整个目录，删 certs 重注册"）。
// 但"换机器"是**合法**场景——用户就是想让新机器顶上，只是旧机器还在跑。这时让用户去删
// certs 重新注册是错的（UUID 相同，旧机器在线照样 409），他只能先去停掉旧机器。
//
// 现在把这次拒绝**记下来**，在控制器 GUI 里显示"该身份正从新地址尝试接入"，给一个
// 「允许切换」按钮：点了就踢掉旧连接、放新连接进来。仍然需要人确认（不放开静默接管），
// 这是"防两台机器互顶、任务乱派"与"换机器要能用"之间唯一站得住的折中。
//
// 记录只存内存、5 分钟过期：它描述的是"此刻有台机器在门外等着"，久留没有意义。

// ConflictTTL 待确认冲突记录的留存时间。
const ConflictTTL = 5 * time.Minute

// IdentityConflict 一次"同 UUID 从不同来源 IP 接入被拒"的记录。
type IdentityConflict struct {
	UUID    string    `json:"uuid"`
	Role    string    `json:"role"`
	OldAddr string    `json:"oldAddr"` // 已在线那台的来源地址（ip:port）
	NewAddr string    `json:"newAddr"` // 被拒的新来源地址（ip:port）
	Since   time.Time `json:"since"`
	Count   int       `json:"count"` // 同一 UUID 连续被拒次数（新机器会一直重试）
}

// noteIdentityConflict 记录/累加一次冲突。同一 UUID 只留一条（更新新来源与计数）。
func (s *Server) noteIdentityConflict(role, uuid, oldAddr, newAddr string) {
	if uuid == "" {
		return
	}
	now := time.Now()
	s.conflictMu.Lock()
	defer s.conflictMu.Unlock()
	if s.conflicts == nil {
		s.conflicts = map[string]IdentityConflict{}
	}
	// 顺手清理过期项，避免长期运行的控制器攒一堆陈旧记录。
	for k, v := range s.conflicts {
		if now.Sub(v.Since) > ConflictTTL {
			delete(s.conflicts, k)
		}
	}
	c, ok := s.conflicts[uuid]
	c.UUID = uuid
	c.Role = role
	c.OldAddr = oldAddr
	c.NewAddr = newAddr
	c.Count++
	if !ok || c.Since.IsZero() {
		c.Since = now
	}
	// Since 保持首次时间（GUI 展示"已等待多久"），只更新其余字段。
	s.conflicts[uuid] = c
}

// IdentityConflicts 返回未过期的冲突记录（按首次出现时间倒序，新的在前）。
func (s *Server) IdentityConflicts() []IdentityConflict {
	now := time.Now()
	s.conflictMu.Lock()
	defer s.conflictMu.Unlock()
	out := make([]IdentityConflict, 0, len(s.conflicts))
	for k, v := range s.conflicts {
		if now.Sub(v.Since) > ConflictTTL {
			delete(s.conflicts, k)
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since.After(out[j].Since) })
	return out
}

// ClearIdentityConflict 清除某 UUID 的冲突记录（接管完成、或节点已自行连上）。
func (s *Server) ClearIdentityConflict(uuid string) {
	if uuid == "" {
		return
	}
	s.conflictMu.Lock()
	delete(s.conflicts, uuid)
	s.conflictMu.Unlock()
}

// TakeOverIdentity 允许"同一身份的新地址接管"：踢掉该 UUID 的旧控制流并清除待确认记录。
//
// 返回 kicked=true 表示确实踢掉了一条在线旧连接（被踢的那台会重连，随后又会被 409 挡；
// 用户应当把旧机器停掉或删掉它的 certs）。kicked=false 表示旧连接已自行断开，
// 新机器下一轮重连即可成功（无需再做什么）。
func (s *Server) TakeOverIdentity(uuid string) bool {
	kicked := s.DisconnectNode(uuid)
	s.ClearIdentityConflict(uuid)
	return kicked
}
