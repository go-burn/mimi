package main

import (
	"context"
	"fmt"
	"math"
	"net"
	"time"

	"github.com/metacubex/mihomo/common/callback"
	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
)

type passiveConfig struct {
	Enabled           bool    `yaml:"enabled"`
	Interval          int     `yaml:"interval"`
	MinBytes          int64   `yaml:"minBytes"`
	MaxRetransmitRate float64 `yaml:"maxRetransmitRate"`
	FailThreshold     int     `yaml:"failThreshold"`
	Cooldown          int     `yaml:"cooldown"`
}

func (c *passiveConfig) prepare() error {
	if c.Interval == 0 {
		c.Interval = 5
	}
	if c.MinBytes == 0 {
		c.MinBytes = 256 << 10
	}
	if c.MaxRetransmitRate == 0 {
		c.MaxRetransmitRate = .05
	}
	if c.FailThreshold == 0 {
		c.FailThreshold = 3
	}
	if c.Cooldown == 0 {
		c.Cooldown = 120
	}
	if c.Interval < 1 || c.Interval > 86400 || c.Cooldown < 1 || c.Cooldown > 86400 {
		return fmt.Errorf("passiveCheck 的 interval 和 cooldown 应为 1～86400 秒")
	}
	if c.MinBytes < 1 || c.FailThreshold < 1 {
		return fmt.Errorf("passiveCheck 的 minBytes 和 failThreshold 应为正数")
	}
	if math.IsNaN(c.MaxRetransmitRate) || c.MaxRetransmitRate <= 0 || c.MaxRetransmitRate > 1 {
		return fmt.Errorf("passiveCheck 的 maxRetransmitRate 应大于 0 且不超过 1")
	}
	return nil
}

// 同一线路共享采样窗口，所有可变状态由 stableTarget.mu 保护。
type passiveMonitor struct {
	passiveConfig
	sockets  map[*net.TCPConn]tcpBytes
	window   tcpBytes
	timer    *time.Timer
	failures int
	until    time.Time
	warned   bool
}

func (p *stableTarget) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	// 主动探测由内层 Proxy.URLTest 拨号，不经过这里。
	conn, err := p.Proxy.DialContext(ctx, m)
	if err == nil && p.codex != nil {
		p.codex.use(p, time.Now())
	}
	if err != nil || p.passive == nil {
		return conn, err
	}
	return p.observe(conn), nil
}

func (p *stableTarget) observe(conn C.Conn) C.Conn {
	tcp, ok := N.FindUpstream[*net.TCPConn](conn, nil)
	if !ok {
		return conn
	}
	initial, err := readTCPBytes(tcp)
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.passive
	if err != nil {
		if !s.warned && MLog != nil {
			MLog.Warn("无法读取 TCP 计数，本连接跳过被动监测", "线路", p.Name(), "error", err)
			s.warned = true
		}
		return conn
	}
	s.sockets[tcp] = initial
	if s.timer == nil {
		s.timer = time.AfterFunc(time.Duration(s.Interval)*time.Second, p.sampleWindow)
	}
	return callback.NewCloseCallbackConn(conn, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		// 短连接可能在第一次定时采样前就关闭。
		s.collect(tcp)
		delete(s.sockets, tcp)
	})
}

func (s *passiveMonitor) collect(tcp *net.TCPConn) {
	prev := s.sockets[tcp]
	cur, err := readTCPBytes(tcp)
	if err != nil {
		return
	}
	s.sockets[tcp] = cur
	if cur.sent >= prev.sent && cur.retrans >= prev.retrans {
		s.window.sent += cur.sent - prev.sent
		s.window.retrans += cur.retrans - prev.retrans
	}
}

func (p *stableTarget) sampleWindow() {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.passive
	for tcp := range s.sockets {
		s.collect(tcp)
	}
	if s.evaluate(time.Now(), s.window) && MLog != nil {
		MLog.Warn("TCP 重传比例过高，线路进入冷却", "线路", p.Name(), "发送字节", s.window.sent, "重传字节", s.window.retrans, "截止", s.until)
	}
	s.window = tcpBytes{}
	if len(s.sockets) == 0 {
		s.timer = nil
	} else {
		s.timer.Reset(time.Duration(s.Interval) * time.Second)
	}
}

func (s *passiveMonitor) evaluate(now time.Time, b tcpBytes) bool {
	if now.Before(s.until) || b.sent < uint64(s.MinBytes) {
		return false
	}
	if float64(b.retrans)/float64(b.sent) <= s.MaxRetransmitRate {
		s.failures = 0
		return false
	}
	s.failures++
	if s.failures < s.FailThreshold {
		return false
	}
	s.failures = 0
	s.until = now.Add(time.Duration(s.Cooldown) * time.Second)
	return true
}
