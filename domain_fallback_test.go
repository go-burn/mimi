package main

import (
	"context"
	"errors"
	"testing"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func TestDomainFallback(t *testing.T) {
	data := []byte(`
rules: ["MATCH,REJECT"]
domainFallback:
  - domain: api.example.org
    targets: [127.0.0.1, api.example.org, 192.0.2.10]
    path: /v1/models
    expectedStatus: 401
`)
	cfg, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := addDomainFallbacks(cfg, data); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Rules) != 2 || cfg.Rules[1].Adapter() != "REJECT" {
		t.Fatal("original rule changed")
	}
	const name = "fallback:api.example.org"
	for _, tc := range []struct {
		host    string
		port    uint16
		network C.NetWork
		want    bool
	}{
		{"api.example.org", 443, C.TCP, true},
		{"api.example.org", 80, C.TCP, false},
		{"api.example.org", 443, C.UDP, false},
		{"other.api.example.org", 443, C.TCP, false},
	} {
		m := &C.Metadata{Host: tc.host, DstPort: tc.port, NetWork: tc.network}
		if ok, target := cfg.Rules[0].Match(m, C.RuleMatchHelper{}); ok != tc.want || ok && target != name {
			t.Errorf("%+v: got %v %s", tc, ok, target)
		}
	}
	pd := cfg.Providers[name]
	if pd.Proxies()[0].(*stableTarget).passive != nil {
		t.Fatal("passive checks should be opt-in")
	}
	if pd.HealthCheckURL() != "https://api.example.org/v1/models" || pd.Count() != 3 {
		t.Fatal("incorrect probe")
	}
	group := cfg.Proxies[name]
	if group.Unwrap(nil, false) != pd.Proxies()[0] {
		t.Fatal("wrong primary")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range 3 {
		if group.Unwrap(nil, false) != pd.Proxies()[0] {
			t.Fatal("switched before three failed probes")
		}
		if _, err := pd.Proxies()[0].URLTest(ctx, pd.HealthCheckURL(), nil); err == nil {
			t.Fatal("expected cancelled probe")
		}
	}
	if group.Unwrap(nil, false) != pd.Proxies()[1] {
		t.Fatal("failed to switch")
	}
	if err := addDomainFallbacks(cfg, data); err == nil {
		t.Fatal("accepted duplicate group")
	}
}

func TestBadDomainFallback(t *testing.T) {
	cfg, err := config.Parse([]byte("mode: rule"))
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []domainFallback{
		{Domain: "api.example.org", Targets: []fallbackTarget{{Target: "api.example.org"}, {Target: "https://bad.example.org"}}},
		{Domain: "api.example.org", Targets: []fallbackTarget{{Target: "api.example.org"}, {Target: "192.0.2.10"}}, Interval: -1},
		{Domain: "*.example.org", Targets: []fallbackTarget{{Target: "api.example.org"}, {Target: "192.0.2.10"}}},
	} {
		if err := g.install(cfg); err == nil {
			t.Errorf("accepted %+v", g)
		}
	}
}

type testSubscription struct {
	P.ProxyProvider
	nodes []C.Proxy
}

func (s *testSubscription) Proxies() []C.Proxy         { return s.nodes }
func (s *testSubscription) VehicleType() P.VehicleType { return P.HTTP }

type recordingNode struct {
	C.Proxy
	dst string
}

func (n *recordingNode) DialContext(_ context.Context, m *C.Metadata) (C.Conn, error) {
	n.dst = m.RemoteAddress()
	return nil, errors.New("test dial")
}

func TestDomainFallbackProxy(t *testing.T) {
	data := []byte(`
proxies:
  - {name: edge, type: socks5, server: 127.0.0.1, port: 1080}
domainFallback:
  - domain: api.example.org
    targets:
      - {target: 192.0.2.10, proxy: edge}
      - 192.0.2.10
    passiveCheck: {enabled: true}
`)
	cfg, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	node := &recordingNode{Proxy: cfg.Proxies["edge"]}
	delete(cfg.Proxies, "edge")
	sub := &testSubscription{}
	cfg.Providers["subscription"] = sub
	if err = addDomainFallbacks(cfg, data); err != nil {
		t.Fatal(err)
	}
	const name = "fallback:api.example.org"
	g := cfg.Proxies[name]
	nodes := cfg.Providers[name].Proxies()
	first, second := nodes[0].(*stableTarget), nodes[1].(*stableTarget)
	if first.passive != nil || second.passive == nil {
		t.Fatal("shared proxy sockets must not be sampled")
	}
	if g.Unwrap(nil, false) != second {
		t.Fatal("missing subscription node should be skipped")
	}
	sub.nodes = []C.Proxy{node}
	if g.Unwrap(nil, false) != first {
		t.Fatal("subscription not picked up")
	}
	m := &C.Metadata{Host: "api.example.org", DstPort: 443, NetWork: C.TCP}
	_, err = first.DialContext(t.Context(), m)
	if err == nil || node.dst != "192.0.2.10:443" || m.Host != "api.example.org" || m.DstIP.IsValid() {
		t.Fatalf("unexpected route %q, metadata %v", node.dst, m)
	}
	replacement := &recordingNode{Proxy: node.Proxy}
	sub.nodes = []C.Proxy{replacement}
	_, _ = first.URLTest(t.Context(), first.probe, nil)
	if replacement.dst != "192.0.2.10:443" {
		t.Fatal("probe did not use refreshed subscription")
	}
	sub.nodes = []C.Proxy{node, replacement}
	if g.Unwrap(nil, false) != second {
		t.Fatal("ambiguous name should be skipped")
	}
	sub.nodes = nil
	if g.Unwrap(nil, false) != second {
		t.Fatal("removed node should be skipped")
	}
}

func TestDomainFallbackInvalidRoutes(t *testing.T) {
	for _, route := range []string{
		"{target: 192.0.2.1}", "{target: 192.0.2.1, proxy: ''}",
		"{target: 192.0.2.1, proxy: DIRECT}", "{target: 192.0.2.1, proxy: GLOBAL}",
		"{target: 192.0.2.1, proxy: edge}, {target: 192.0.2.1, proxy: edge}",
	} {
		cfg, err := config.Parse([]byte("mode: rule"))
		if err != nil {
			t.Fatal(err)
		}
		data := []byte("domainFallback: [{domain: api.example.org, targets: [api.example.org, " + route + "]}]")
		if err = addDomainFallbacks(cfg, data); err == nil {
			t.Errorf("accepted %s", route)
		}
	}
}
