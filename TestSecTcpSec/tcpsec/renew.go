package tcpsec

// renew.go —— 证书主动续签（2026-09-19 新增）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 原来的续签只在 `EnsureCertificate` 里做，而它只在**每次重连前**被调用。于是有一个
// 很难排查的偶发故障：某台节点连续在线 30 天**一次都没断过**，证书在连接期间静默过期
// （TLS 不会在连接中途复查有效期），等它终于重连时走的是"已过期 → 重新注册"分支 ——
// 而重新注册**需要注册令牌**，于是它需要运维重新开一次开放注册窗口才能回来。
//
// 本文件用一个后台定时器在**剩余有效期低于阈值（默认 7 天）时主动续签**，不再依赖重连：
// 只要进程活着、控制器可达，证书就会被持续续上，永远不会走到"过期后要令牌"那条路。
//
// 与既有逻辑的关系：`EnsureCertificate` 里的续签**保留**（重连时顺手检查一次，双保险）；
// 本定时器是**主动补充**，两者都调用同一个 `renew()`，不会产生两条不同的续签路径。

import (
	"context"
	"sync"
	"time"
)

// DefaultRenewCheckInterval 主动续签的检查间隔。取 1 小时：续签窗口是 7 天，
// 每小时检查一次足够及时，又不会给控制器带来可感知的负担。
const DefaultRenewCheckInterval = time.Hour

var (
	renewLoopMu sync.Mutex
	// 每个 Client 只允许一个续签循环（重复 StartAutoRenew 是幂等的）
	renewLoops = map[*Client]chan struct{}{}
)

// StartAutoRenew 启动后台主动续签循环（幂等：重复调用只生效一次）。
//
// interval <= 0 用 DefaultRenewCheckInterval。返回值用于诊断（是否本次真的启动了循环）。
// 各端在首次注册/连接成功后调用一次即可；`Connect` 也会惰性启动，因此不改各端代码也能生效。
func (c *Client) StartAutoRenew(interval time.Duration) bool {
	if interval <= 0 {
		interval = DefaultRenewCheckInterval
	}
	renewLoopMu.Lock()
	if _, ok := renewLoops[c]; ok {
		renewLoopMu.Unlock()
		return false
	}
	stop := make(chan struct{})
	renewLoops[c] = stop
	renewLoopMu.Unlock()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				c.renewIfNeeded()
			}
		}
	}()
	return true
}

// StopAutoRenew 停止主动续签循环（进程退出或客户端弃用时调用）。
func (c *Client) StopAutoRenew() {
	renewLoopMu.Lock()
	stop, ok := renewLoops[c]
	if ok {
		delete(renewLoops, c)
	}
	renewLoopMu.Unlock()
	if ok {
		close(stop)
	}
}

// renewIfNeeded 到点就续签一次。**任何失败都不致命**（证书可能还没到期），只记日志：
// 下一轮还会再试，而重连时的 `EnsureCertificate` 也会再兜一次。
func (c *Client) renewIfNeeded() {
	leaf, err := c.loadLeaf()
	if err != nil {
		// 没有证书/证书损坏：说明还没注册或文件被破坏，续签无从谈起（注册需要令牌，由调用方处理）
		return
	}
	remaining := time.Until(leaf.NotAfter)
	if remaining > c.cfg.RenewBefore {
		return
	}
	key, kerr := c.loadOrCreateKey()
	if kerr != nil {
		c.log.Warn("TcpSec.Client-13", kerr)
		return
	}
	if remaining <= 0 {
		// 已过期：续签走不通（mTLS 会拒绝过期证书），必须重新注册 —— 这正是本定时器要避免的局面，
		// 出现说明进程睡了很久或控制器长时间不可达，明确提示而不是静默重试。
		c.log.Warn("TcpSec.Client-14", leaf.NotAfter.Format(time.RFC3339))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if rerr := c.renew(ctx, key); rerr != nil {
		c.log.Warn("TcpSec.Client-15", remaining.Truncate(time.Minute).String(), rerr)
		return
	}
	c.log.Info("TcpSec.Client-16", remaining.Truncate(time.Minute).String())
}
