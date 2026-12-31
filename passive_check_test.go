package main

import (
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

func TestPassiveFallback(t *testing.T) {
	cfg, err := config.Parse([]byte("mode: rule"))
	if err != nil {
		t.Fatal(err)
	}
	err = addDomainFallbacks(cfg, []byte(`
domainFallback:
  - domain: api.example.org
    targets: [edge.example.org, api.example.org]
    passiveCheck: {enabled: true, minBytes: 1000, maxRetransmitRate: 0.1, failThreshold: 2, cooldown: 20}
`))
	if err != nil {
		t.Fatal(err)
	}
	g := cfg.Proxies["fallback:api.example.org"]
	first := g.Unwrap(nil, false).(*stableTarget)
	s := first.passive
	now := time.Now()
	if s == nil || s.Interval != 5 {
		t.Fatal("passive config not loaded")
	}
	bad := tcpBytes{1000, 101}
	for _, b := range []tcpBytes{{999, 999}, bad, {1000, 100}, bad, {}} {
		if s.evaluate(now, b) || g.Unwrap(nil, false) != first {
			t.Fatal("premature fallback")
		}
	}
	if !s.evaluate(now, bad) || !s.until.Equal(now.Add(20*time.Second)) || g.Unwrap(nil, false) == first {
		t.Fatal("did not switch")
	}
	if s.evaluate(now, bad) || s.failures != 0 {
		t.Fatal("counted sample during cooldown")
	}
	s.until = now.Add(-time.Second)
	first.alive = false
	if g.Unwrap(nil, false) == first {
		t.Fatal("ignored failed active check")
	}
	first.alive = true
	if g.Unwrap(nil, false) != first {
		t.Fatal("failed to restore priority")
	}
}

func TestPassiveConfig(t *testing.T) {
	var c passiveConfig
	if c.prepare() != nil || c.MinBytes != 262144 || c.FailThreshold != 3 || c.MaxRetransmitRate != .05 || c.Cooldown != 120 {
		t.Fatal(c)
	}
	for _, bad := range []passiveConfig{{Interval: -1}, {MinBytes: -1}, {MaxRetransmitRate: 1.1}, {FailThreshold: -1}, {Cooldown: -2}} {
		if bad.prepare() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestPassiveTCPBytes(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("TCP counters unavailable")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	m := &C.Metadata{}
	if err = m.SetRemoteAddress(ln.Addr().String()); err != nil {
		t.Fatal(err)
	}
	client, err := outbound.NewDirect().DialContext(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	deadline := time.Now().Add(5 * time.Second)
	server.SetDeadline(deadline)
	client.SetDeadline(deadline)
	s := &passiveMonitor{passiveConfig: passiveConfig{Interval: 60}, sockets: make(map[*net.TCPConn]tcpBytes)}
	p := &stableTarget{passive: s}
	conn := p.observe(client)
	if len(s.sockets) != 1 {
		t.Fatal("no TCP socket registered")
	}
	defer s.timer.Stop()
	const n = 512 << 10
	done := make(chan error, 1)
	go func() { _, err := io.CopyN(io.Discard, server, n); done <- err }()
	if _, err = conn.Write(make([]byte, n)); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = conn.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("short connection sent=%d retrans=%d", s.window.sent, s.window.retrans)
	if len(s.sockets) != 0 || s.window.sent < n {
		t.Fatal("missing final sample")
	}
}
