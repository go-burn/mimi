package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/config"
	_ "modernc.org/sqlite"
)

type codexConfig struct {
	Enabled  bool     `yaml:"enabled"`
	BaseURL  string   `yaml:"baseURL"`
	Servers  []string `yaml:"servers"`
	Cooldown int      `yaml:"cooldown"`
}

type codexMonitor struct {
	prefix   string
	cooldown time.Duration
	mu       sync.Mutex
	active   *stableTarget
	since    time.Time
}

func (c codexConfig) prepare(domain string, count int) (*codexMonitor, error) {
	if !c.Enabled {
		return nil, nil
	}
	if c.Cooldown == 0 {
		c.Cooldown = 300
	}
	if c.Cooldown < 1 || c.Cooldown > 86400 || len(c.Servers) != count {
		return nil, fmt.Errorf("codexCheck 需要逐条对应 targets 的 servers，cooldown 应为 1～86400 秒")
	}
	base := strings.TrimRight(c.BaseURL, "/")
	u, err := url.Parse(base)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery ||
		!(u.Scheme == "https" && u.Host == domain || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1") && u.Path != "") {
		return nil, fmt.Errorf("codexCheck.baseURL 必须是本域名 HTTPS 或带路由的本机 HTTP 地址，不可包含凭据、查询或片段")
	}
	seen := map[string]bool{}
	for _, s := range c.Servers {
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if seen[key] || strings.TrimSpace(s) != s || strings.ContainsAny(s, "\r\n\"") {
			return nil, fmt.Errorf("codexCheck.servers 请使用不同的 Server 响应头，不能区分的线路留空")
		}
		seen[key] = true
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("codexCheck.servers 需要至少一条可识别线路")
	}
	return &codexMonitor{prefix: "Request completed method=POST url=" + base + "/responses status=", cooldown: time.Duration(c.Cooldown) * time.Second}, nil
}

// 仅业务拨号更新当前线路，避免把上一条线路的迟到响应归给新线路。
func (m *codexMonitor) use(p *stableTarget, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != p {
		m.active, m.since = p, now
	}
}

func (m *codexMonitor) check(ctx context.Context, db *sql.DB, now time.Time) error {
	m.mu.Lock()
	p, since := m.active, m.since
	m.mu.Unlock()
	if p == nil || p.server == "" {
		return nil
	}
	// SQL 只返回第二次网关失败的状态码，不取出日志正文或其他响应头。
	var status string
	err := db.QueryRowContext(ctx, `
        SELECT substr(feedback_log_body,instr(feedback_log_body,?1)+length(?1),3) AS code
        FROM logs WHERE ts BETWEEN ?2 AND ?3 AND target='codex_http_client::client'
        AND instr(feedback_log_body,?1)>0 AND code IN ('502','503','504','521','522','523','524')
        AND instr(lower(feedback_log_body),?4)>0
        ORDER BY ts DESC,ts_nanos DESC,id DESC LIMIT 1 OFFSET 1`,
		m.prefix, max(since.Unix(), now.Unix()-120), now.Unix(), `"server": "`+strings.ToLower(p.server)+`"`).Scan(&status)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != p || m.since != since {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if now.Before(p.codexUntil) {
		return nil
	}
	p.codexUntil = now.Add(m.cooldown)
	m.active = nil
	if MLog != nil {
		MLog.Warn("Codex 网关错误，线路进入冷却", "线路", p.Name(), "状态码", status, "截止", p.codexUntil)
	}
	return nil
}

func (m *codexMonitor) run(ctx context.Context) {
	home, err := os.UserHomeDir()
	if err != nil {
		MLog.Warn("无法定位 Codex 日志", "error", err)
		return
	}
	path := filepath.ToSlash(filepath.Join(home, ".codex", "logs_2.sqlite"))
	dsn := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(path, "/"), RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		MLog.Warn("无法打开 Codex 日志", "error", err)
		return
	}
	defer db.Close()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	warned := false
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			err := m.check(ctx, db, now)
			if err != nil && !warned && ctx.Err() == nil {
				MLog.Warn("无法查询 Codex 日志，保留原有检查并稍后重试", "error", err)
			}
			warned = err != nil
		}
	}
}

var codexChecks struct {
	sync.Mutex
	cancel context.CancelFunc
}

func setCodexChecks(cfg *config.Config) {
	codexChecks.Lock()
	defer codexChecks.Unlock()
	if codexChecks.cancel != nil {
		codexChecks.cancel()
		codexChecks.cancel = nil
	}
	if cfg == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	codexChecks.cancel = cancel
	for name, provider := range cfg.Providers {
		if !strings.HasPrefix(name, "fallback:") {
			continue
		}
		nodes := provider.Proxies()
		if len(nodes) == 0 {
			continue
		}
		if first, ok := nodes[0].(*stableTarget); ok && first.codex != nil {
			go first.codex.run(ctx)
		}
	}
}
