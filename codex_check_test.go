package main

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/metacubex/mihomo/config"
)

func TestCodexFallback(t *testing.T) {
	data := []byte(`
proxies:
  - {name: relay, type: socks5, server: 127.0.0.1, port: 1080}
domainFallback:
  - domain: api.example.org
    targets: [edge.example.org, api.example.org, 192.0.2.1, {target: 192.0.2.1, proxy: relay}]
    codexCheck:
      enabled: true
      baseURL: http://localhost:17892/__cam/routes/example/
      servers: [ESA, cloudflare, openresty, ""]
`)
	cfg, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = addDomainFallbacks(cfg, data); err != nil {
		t.Fatal(err)
	}
	const group = "fallback:api.example.org"
	nodes := cfg.Providers[group].Proxies()
	first := nodes[0].(*stableTarget)
	m := first.codex
	now := time.Now()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TABLE logs(id INTEGER PRIMARY KEY,ts INTEGER,ts_nanos INTEGER,target TEXT,feedback_log_body TEXT)"); err != nil {
		t.Fatal(err)
	}
	add := func(offset int64, route, server string, status int) {
		t.Helper()
		line := fmt.Sprintf(`trace: Request completed method=POST url=http://localhost:17892/__cam/routes/%s/responses status=%d response headers={"server": "%s"}`, route, status, server)
		if _, err := db.Exec("INSERT INTO logs(ts,ts_nanos,target,feedback_log_body) VALUES(?,0,'codex_http_client::client',?)", now.Unix()+offset, line); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int) {
		t.Helper()
		if err := m.check(t.Context(), db, now); err != nil {
			t.Fatal(err)
		}
		if got := cfg.Proxies[group].Unwrap(nil, false); got != nodes[want] {
			t.Fatalf("got %s, want %s", got.Name(), nodes[want].Name())
		}
	}
	m.use(first, now.Add(-3*time.Minute))
	add(-121, "example", "ESA", 504)
	add(-4, "other", "ESA", 521)
	add(-4, "example", "cloudflare", 524)
	add(-3, "example", "ESA", 429)
	add(-2, "example", "ESA", 504)
	check(0)
	check(0)
	add(-1, "example", "ESA", 200)
	add(0, "example", "esa", 521)
	check(1)
	if !first.codexUntil.Equal(now.Add(300 * time.Second)) {
		t.Fatal("unexpected cooldown")
	}
	for i, server := range []string{"cloudflare", "openresty", ""} {
		now = now.Add(time.Second)
		m.use(nodes[i+1].(*stableTarget), now)
		add(0, "example", "ESA", 504)
		add(0, "example", "ESA", 521)
		check(i + 1)
		add(0, "example", server, 502)
		check(i + 1)
		add(0, "example", server, 522)
		check(min(i+2, 3))
	}
	first.codexUntil = time.Now().Add(-time.Second)
	check(0)
	m.use(first, now.Add(time.Second))
	check(0)
}

func TestCodexConfiguration(t *testing.T) {
	if m, err := (codexConfig{}).prepare("example.org", 2); err != nil || m != nil {
		t.Fatal("must be opt-in")
	}
	c := codexConfig{Enabled: true, Servers: []string{"ESA", ""}}
	for _, base := range []string{"", "https://other.org/v1", "http://example.org/v1", "https://user@example.org/v1", "http://localhost:1234", "https://example.org/v1?q=secret"} {
		c.BaseURL = base
		if _, err := c.prepare("example.org", 2); err == nil {
			t.Errorf("accepted %q", base)
		}
	}
	c.BaseURL = "https://example.org/v1"
	if _, err := c.prepare("example.org", 2); err != nil {
		t.Fatal(err)
	}
	for _, servers := range [][]string{{"ESA"}, {"ESA", "esa"}, {"", ""}} {
		c.Servers = servers
		if _, err := c.prepare("example.org", 2); err == nil {
			t.Errorf("accepted %v", servers)
		}
	}
}
