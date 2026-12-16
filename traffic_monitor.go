package main

import (
	"context"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	appConfig "mimi/config"
	"mimi/trafficmonitor"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

var trafficMonitor atomic.Pointer[trafficmonitor.Monitor]

type trafficProxyRouteTable map[string]trafficmonitor.Route

var trafficProxyRoutes atomic.Pointer[trafficProxyRouteTable]

type mihomoTrafficSource struct {
	manager *statistic.Manager
}

func (s mihomoTrafficSource) Range(visit func(trafficmonitor.Connection)) {
	if s.manager == nil {
		return
	}
	// 同一轮中相邻连接常共享代理链或 GeoIP 标签，仅保留上一组格式化结果。
	var lastChain, lastLabels []string
	var chain, country string
	s.manager.Range(func(c statistic.Tracker) bool {
		tracker := c.Info()
		if tracker == nil || tracker.Metadata == nil {
			return true
		}
		metadata := tracker.Metadata
		domain := metadata.Host
		if domain == "" {
			domain = metadata.SniffHost
		}
		domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
		destinationIP := ""
		if metadata.DstIP.IsValid() {
			destinationIP = metadata.DstIP.String()
		}
		node := tracker.Chain.Last()
		if !slices.Equal(lastChain, tracker.Chain) {
			lastChain = tracker.Chain
			chain = displayProxyChain(lastChain)
		}
		if !slices.Equal(lastLabels, metadata.DstGeoIP) {
			lastLabels = metadata.DstGeoIP
			country = normalizeGeoIPLabels(lastLabels)
		}
		visit(trafficmonitor.Connection{
			ID:            tracker.UUID.String(),
			Domain:        domain,
			DestinationIP: destinationIP,
			Country:       country,
			ASN:           metadata.DstIPASN,
			Node:          node,
			ProxyChain:    chain,
			Rule:          tracker.Rule,
			RulePayload:   tracker.RulePayload,
			Network:       metadata.NetWork.String(),
			Process:       metadata.Process,
			Route:         classifyRoute(node),
			UploadTotal:   tracker.UploadTotal.Load(),
			DownloadTotal: tracker.DownloadTotal.Load(),
		})
		return true
	})
}

func startTrafficMonitor() error {
	if trafficMonitor.Load() != nil {
		return nil
	}
	appDataDir, err := appConfig.GetAppDataDir()
	if err != nil {
		return err
	}
	monitor, err := trafficmonitor.New(trafficmonitor.Options{
		DatabasePath:   filepath.Join(appDataDir, "traffic.sqlite"),
		ListenAddress:  "127.0.0.1:0",
		SampleInterval: time.Second,
		Retention:      30 * 24 * time.Hour,
		Logger:         MLog,
	}, mihomoTrafficSource{manager: statistic.DefaultManager})
	if err != nil {
		return err
	}
	if err := monitor.Start(context.Background()); err != nil {
		_ = monitor.Close()
		return err
	}
	if !trafficMonitor.CompareAndSwap(nil, monitor) {
		_ = monitor.Close()
	}
	return nil
}

func stopTrafficMonitor() error {
	monitor := trafficMonitor.Swap(nil)
	if monitor == nil {
		return nil
	}
	return monitor.Close()
}

func displayProxyChain(chain []string) string {
	switch len(chain) {
	case 0:
		return ""
	case 1:
		return chain[0]
	}
	const separator = " → "
	size := (len(chain) - 1) * len(separator)
	for _, name := range chain {
		size += len(name)
	}
	var display strings.Builder
	display.Grow(size)
	display.WriteString(chain[len(chain)-1])
	for i := len(chain) - 2; i >= 0; i-- {
		display.WriteString(separator)
		display.WriteString(chain[i])
	}
	return display.String()
}

func classifyRoute(node string) trafficmonitor.Route {
	switch strings.ToUpper(node) {
	case "", "DIRECT", "PASS", "COMPATIBLE":
		return trafficmonitor.RouteDirect
	case "REJECT", "REJECT-DROP":
		return trafficmonitor.RouteReject
	}
	if routes := trafficProxyRoutes.Load(); routes != nil {
		if route, exists := (*routes)[node]; exists {
			return route
		}
	}
	return trafficmonitor.RouteProxy
}

func setTrafficProxyRoutes(proxies map[string]C.Proxy) {
	routes := make(trafficProxyRouteTable)
	for name, proxy := range proxies {
		if proxy == nil {
			continue
		}
		if route, ok := routeForAdapterType(proxy.Type()); ok {
			routes[name] = route
		}
	}
	trafficProxyRoutes.Store(&routes)
}

func routeForAdapterType(adapterType C.AdapterType) (trafficmonitor.Route, bool) {
	switch adapterType {
	case C.Direct, C.Compatible, C.Pass, C.PassRule:
		return trafficmonitor.RouteDirect, true
	case C.Reject, C.RejectDrop:
		return trafficmonitor.RouteReject, true
	default:
		return "", false
	}
}

// DstGeoIP is populated only when Mihomo has queried GeoIP during rule
// matching. Normalize the observed labels so case and ordering do not split
// the same label set into separate report groups.
func normalizeGeoIPLabels(labels []string) string {
	switch len(labels) {
	case 0:
		return ""
	case 1:
		return strings.ToUpper(strings.TrimSpace(labels[0]))
	}
	unique := make(map[string]struct{}, len(labels))
	for _, label := range labels {
		label = strings.ToUpper(strings.TrimSpace(label))
		if label != "" {
			unique[label] = struct{}{}
		}
	}
	if len(unique) == 0 {
		return ""
	}
	normalized := make([]string, 0, len(unique))
	for label := range unique {
		normalized = append(normalized, label)
	}
	sort.Strings(normalized)
	return strings.Join(normalized, "/")
}
