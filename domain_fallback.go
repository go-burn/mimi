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
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/rules"
	"github.com/metacubex/mihomo/tunnel"
)

type domainFallback struct {
	Domain   string           `yaml:"domain"`
	Targets  []fallbackTarget `yaml:"targets"`
	Path     string           `yaml:"path"`
	Status   int              `yaml:"expectedStatus"`
	Interval int              `yaml:"interval"`
	Timeout  int              `yaml:"timeout"`
	Passive  passiveConfig    `yaml:"passiveCheck"`
	Codex    codexConfig      `yaml:"codexCheck"`
}

type fallbackTarget struct {
	Target, Proxy string
}

func (t *fallbackTarget) UnmarshalYAML(decode func(any) error) error {
	var value any
	if err := decode(&value); err != nil {
		return err
	}
	switch v := value.(type) {
	case string:
		t.Target = v
	case map[string]any:
		t.Target, _ = v["target"].(string)
		t.Proxy, _ = v["proxy"].(string)
		if len(v) == 2 && t.Target != "" && strings.TrimSpace(t.Proxy) != "" {
			return nil
		}
		return fmt.Errorf("代理线路需要 target 和 proxy 两个非空字符串")
	default:
		return fmt.Errorf("线路必须是地址字符串或 {target, proxy} 对象")
	}
	return nil
}

type domainTarget struct {
	*outbound.Direct
	domain, target string
	proxyName      string
	fixed          C.Proxy
	providers      []P.ProxyProvider
}

func isProxyNode(node C.Proxy) bool {
	switch node.Type() {
	case C.Direct, C.Compatible, C.Pass, C.PassRule, C.Reject, C.RejectDrop, C.Dns, C.Rematch:
		return false
	}
	_, group := node.Adapter().(outboundgroup.ProxyGroup)
	return !group
}

// 订阅在配置解析后才加载，且刷新时可能替换同名节点。
func (p *domainTarget) outboundNode() C.ProxyAdapter {
	if p.proxyName == "" {
		return p.Direct
	}
	node := p.fixed
	for _, provider := range p.providers {
		for _, candidate := range provider.Proxies() {
			if candidate.Name() == p.proxyName {
				if node != nil {
					return nil // 同名节点有歧义，跳过该线路。
				}
				node = candidate
			}
		}
	}
	if node == nil || !isProxyNode(node) {
		return nil
	}
	return node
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
	node := p.outboundNode()
	// Mihomo 并发启动订阅和首次健康检查，订阅还在加载时沿用本次探测的超时。
	for node == nil && tunnel.Status() == tunnel.Inner {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
			node = p.outboundNode()
		}
	}
	if node == nil {
		return nil, fmt.Errorf("代理节点 %q 不可用或重名", p.proxyName)
	}
	conn, err := node.DialContext(ctx, dst)
	if err != nil {
		return nil, err
	}
	if p.proxyName != "" {
		conn.AppendToChains(p)
	}
	return conn, nil
}

var fallbackHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// 只在探测完成时计数，避免一次网络抖动或多次选路查询触发切换。
type stableTarget struct {
	C.Proxy
	probe      string
	mu         sync.Mutex
	alive      bool
	changes    int
	passive    *passiveMonitor
	codex      *codexMonitor
	server     string
	codexUntil time.Time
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
	if route, ok := p.Adapter().(*domainTarget); ok && route.outboundNode() == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	return p.alive && !now.Before(p.codexUntil) && (p.passive == nil || !now.Before(p.passive.until))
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

	monitor, err := g.Codex.prepare(domain, len(g.Targets))
	if err != nil {
		return err
	}

	// 独立构造出站，避免被订阅的 include-all 分组用来转发其他流量。
	probe := "https://" + domain + g.Path
	var providers []P.ProxyProvider
	for _, provider := range cfg.Providers {
		if provider.VehicleType() != P.Compatible {
			providers = append(providers, provider)
		}
	}
	nodes := map[string]C.Proxy{"COMPATIBLE": cfg.Proxies["COMPATIBLE"]}
	var order []string
	for i, route := range g.Targets {
		target := strings.ToLower(route.Target)
		_, ipErr := netip.ParseAddr(target)
		if ipErr != nil && (!fallbackHost.MatchString(target) || len(target) > 253) {
			return fmt.Errorf("无效线路地址 %q", target)
		}
		label := domain + " → " + target
		if route.Proxy != "" {
			label = domain + " → " + route.Proxy + " → " + target
		}
		if nodes[label] != nil || cfg.Proxies[label] != nil {
			return fmt.Errorf("重复线路 %q", target)
		}
		direct := outbound.NewDirectWithOption(outbound.DirectOption{Name: label})
		dest := &domainTarget{Direct: direct, domain: domain, target: target, proxyName: route.Proxy}
		if route.Proxy != "" {
			dest.fixed = cfg.Proxies[route.Proxy]
			dest.providers = providers
			if dest.fixed != nil && !isProxyNode(dest.fixed) {
				return fmt.Errorf("请指定具体代理节点，不能使用 %q", route.Proxy)
			}
		}
		node := &stableTarget{Proxy: adapter.NewProxy(dest), probe: probe, alive: true}
		if monitor != nil {
			node.codex, node.server = monitor, g.Codex.Servers[i]
		}
		// 代理可能复用底层连接，不能把共享隧道的重传归给某条业务线路。
		if g.Passive.Enabled && route.Proxy == "" {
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
