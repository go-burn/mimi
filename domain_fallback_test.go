package main

import (
	"context"
	"testing"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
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
		{Domain: "api.example.org", Targets: []string{"api.example.org", "https://bad.example.org"}},
		{Domain: "api.example.org", Targets: []string{"api.example.org", "192.0.2.10"}, Interval: -1},
		{Domain: "*.example.org", Targets: []string{"api.example.org", "192.0.2.10"}},
	} {
		if err := g.install(cfg); err == nil {
			t.Errorf("accepted %+v", g)
		}
	}
}
