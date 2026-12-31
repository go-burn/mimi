package main

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/rules"
)

type domainFallback struct {
	Domain   string        `yaml:"domain"`
	Targets  []string      `yaml:"targets"`
	Path     string        `yaml:"path"`
	Status   int           `yaml:"expectedStatus"`
	Interval int           `yaml:"interval"`
	Timeout  int           `yaml:"timeout"`
	Passive  passiveConfig `yaml:"passiveCheck"`
}

type domainTarget struct {
	*outbound.Direct
	domain, target string
}

func (p *domainTarget) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	if m.NetWork != C.TCP || m.DstPort != 443 || !strings.EqualFold(m.RuleHost(), p.domain) {
		return nil, fmt.Errorf("%s 仅接受 %s:443", p.Name(), p.domain)
	}
	// 只替换拨号地址，保留原连接元数据和客户端的 TLS 握手。
	dst := m.Clone()
	if err := dst.SetRemoteAddress(net.JoinHostPort(p.target, "443")); err != nil {
		return nil, err
	}
	return p.Direct.DialContext(ctx, dst)
}

var fallbackHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// 只在探测完成时计数，避免一次网络抖动或多次选路查询触发切换。
type stableTarget struct {
	C.Proxy
	probe   string
	mu      sync.Mutex
	alive   bool
	changes int
	passive *passiveMonitor
}

func (p *stableTarget) URLTest(ctx context.Context, rawURL string, status utils.IntRanges[uint16]) (uint16, error) {
	delay, err := p.Proxy.URLTest(ctx, rawURL, status)
	if rawURL == p.probe {
		ok := p.Proxy.AliveForTestUrl(rawURL)
		p.mu.Lock()
		if ok == p.alive {
			p.changes = 0
		} else {
			p.changes++
			if p.changes == 3 {
				p.alive, p.changes = ok, 0
			}
		}
		p.mu.Unlock()
	}
	return delay, err
}

func (p *stableTarget) AliveForTestUrl(rawURL string) bool {
	if rawURL != p.probe {
		return p.Proxy.AliveForTestUrl(rawURL)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.alive && (p.passive == nil || !time.Now().Before(p.passive.until))
}

func addDomainFallbacks(cfg *config.Config, data []byte) error {
	var options struct {
		Groups []domainFallback `yaml:"domainFallback"`
	}
	if err := yaml.Unmarshal(data, &options); err != nil {
		return err
	}
	for _, group := range options.Groups {
		if err := group.install(cfg); err != nil {
			return fmt.Errorf("domainFallback %q: %w", group.Domain, err)
		}
	}
	return nil
}

func (g domainFallback) install(cfg *config.Config) error {
	domain := strings.ToLower(g.Domain)
	name := "fallback:" + domain
	if !fallbackHost.MatchString(domain) || len(domain) > 253 || cfg.Proxies[name] != nil || len(g.Targets) < 2 {
		return fmt.Errorf("需要唯一域名和至少两条线路")
	}
	if g.Path == "" {
		g.Path = "/"
	}
	if g.Status == 0 {
		g.Status = 200
	}
	if g.Interval == 0 {
		g.Interval = 30
	}
	if g.Timeout == 0 {
		g.Timeout = 5000
	}
	if _, err := url.ParseRequestURI(g.Path); err != nil || !strings.HasPrefix(g.Path, "/") {
		return fmt.Errorf("健康检查路径必须以 / 开头且为有效路径")
	}
	if g.Status < 100 || g.Status > 599 {
		return fmt.Errorf("expectedStatus 必须是 HTTP 状态码")
	}
	if g.Interval < 1 || g.Interval > 86400 || g.Timeout < 1 || g.Timeout > 86400000 {
		return fmt.Errorf("interval（秒）和 timeout（毫秒）必须为正且不超过一天")
	}

	if g.Passive.Enabled {
		if err := g.Passive.prepare(); err != nil {
			return err
		}
	}

	// 独立构造出站，避免被订阅的 include-all 分组用来转发其他流量。
	probe := "https://" + domain + g.Path
	nodes := map[string]C.Proxy{"COMPATIBLE": cfg.Proxies["COMPATIBLE"]}
	var order []string
	for _, target := range g.Targets {
		target = strings.ToLower(target)
		_, ipErr := netip.ParseAddr(target)
		if ipErr != nil && (!fallbackHost.MatchString(target) || len(target) > 253) {
			return fmt.Errorf("无效线路地址 %q", target)
		}
		label := domain + " → " + target
		if nodes[label] != nil || cfg.Proxies[label] != nil {
			return fmt.Errorf("重复线路 %q", target)
		}
		direct := outbound.NewDirectWithOption(outbound.DirectOption{Name: label})
		node := &stableTarget{Proxy: adapter.NewProxy(&domainTarget{direct, domain, target}), probe: probe, alive: true}
		if g.Passive.Enabled {
			node.passive = &passiveMonitor{passiveConfig: g.Passive, sockets: make(map[*net.TCPConn]tcpBytes)}
		}
		nodes[label] = node
		order = append(order, label)
	}

	group, err := outboundgroup.ParseProxyGroup(map[string]any{
		"name": name, "type": "fallback", "proxies": order, "disable-udp": true,
		"url": probe, "expected-status": strconv.Itoa(g.Status),
		"interval": g.Interval, "timeout": g.Timeout, "lazy": false,
	}, nodes, cfg.Providers, nil, nil)
	if err != nil {
		return err
	}
	rule, err := rules.ParseRule("AND", "((DOMAIN,"+domain+"),(NETWORK,TCP),(DST-PORT,443))", name, nil, nil)
	if err != nil {
		return err
	}
	cfg.Proxies[name] = adapter.NewProxy(group)
	cfg.Rules = append([]C.Rule{rule}, cfg.Rules...)
	return nil
}
