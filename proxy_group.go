package main

import (
	"fmt"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

type ProxyGroupInfo struct {
	Name         string
	All          []string
	Now          string
	ProxyAdapter outboundgroup.ProxyGroup
}

func getProxyGroups(proxies map[string]constant.Proxy, mode tunnel.TunnelMode) []*ProxyGroupInfo {
	global := readProxyGroup(proxies["GLOBAL"])
	if global == nil {
		return nil
	}
	var groups []*ProxyGroupInfo
	if mode == tunnel.Global {
		groups = append(groups, global)
	}
	for _, name := range global.All {
		if group := readProxyGroup(proxies[name]); group != nil && !group.ProxyAdapter.Hidden() {
			groups = append(groups, group)
		}
	}
	return groups
}

func readProxyGroup(proxy constant.Proxy) *ProxyGroupInfo {
	if proxy == nil {
		return nil
	}
	group, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
	if !ok {
		return nil
	}
	children := group.Proxies()
	names := make([]string, len(children))
	for i, child := range children {
		names[i] = child.Name()
	}
	return &ProxyGroupInfo{Name: proxy.Name(), All: names, Now: group.Now(), ProxyAdapter: group}
}

type AllProxyMap map[string]constant.Proxy

func getAllProxy() AllProxyMap {
	proxies := tunnel.Proxies()
	allProxies := make(AllProxyMap, len(proxies))
	for name, proxy := range proxies {
		allProxies[name] = proxy
	}
	for _, p := range tunnel.Providers() {
		for _, proxy := range p.Proxies() {
			allProxies[proxy.Name()] = proxy
		}
	}
	return allProxies
}

func (m AllProxyMap) Get(name string) constant.Proxy {
	return m[name]
}

func (m AllProxyMap) Delay(groupName string) string {
	groupProxy := m[groupName]
	groupDelayHistory := groupProxy.DelayHistory()
	var res string
	if len(groupDelayHistory) > 0 {
		delay := groupDelayHistory[len(groupDelayHistory)-1].Delay
		if delay <= 0 {
			res = "  (timeout)"
		} else {
			res = fmt.Sprintf("  (%dms)", delay)
		}
	}
	return res
}

func (m AllProxyMap) FinalProxy(name string) string {
	visited := make(map[string]bool)
	for !visited[name] {
		visited[name] = true
		proxy := m[name]
		if proxy == nil {
			return ""
		}
		group, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
		if !ok {
			return name
		}
		next := group.Now()
		if next == "" {
			return name
		}
		name = next
	}
	return ""
}

type proxyName struct {
	original string
	display  string
}

func proxyGroupNames(groups []*ProxyGroupInfo) (map[string][]proxyName, map[string]string) {
	groupAll := make(map[string][]proxyName, len(groups))
	var maxGroupSize int
	for _, group := range groups {
		maxGroupSize = max(maxGroupSize, len(group.All))
	}
	renameMap := make(map[string]string, maxGroupSize)
	for _, group := range groups {
		names := executeProxiesScript(group.All)
		groupAll[group.Name] = names
		for _, name := range names {
			renameMap[name.original] = name.display
		}
	}
	return groupAll, renameMap
}

func executeProxiesScript(names []string) []proxyName {
	// 普通节点排在订阅节点之前。只有传给脚本的节点才需要构造 JS 对象。
	result := make([]proxyName, 0, len(names))
	for _, name := range names {
		if name != "" && name[0] != '[' {
			result = append(result, proxyName{original: name, display: name})
		}
	}
	hasScripts := proxyProcessService != nil && proxyProcessService.GetScriptCount() > 0
	var inputs []any
	for _, name := range names {
		if name == "" || name[0] != '[' {
			continue
		}
		if !hasScripts {
			result = append(result, proxyName{original: name, display: name})
			continue
		}
		inputs = append(inputs, map[string]any{"name": name, "_originalName": name})
	}
	if len(inputs) == 0 {
		return result
	}

	processed, err := proxyProcessService.ProcessProxies(inputs)
	if err != nil {
		MLog.Warn("处理代理节点失败, 使用原始节点名", "error", err)
		processed = inputs
	}
	for _, item := range processed {
		if fields, ok := item.(map[string]any); ok {
			result = append(result, proxyName{original: fields["_originalName"].(string), display: fields["name"].(string)})
		}
	}
	return result
}
