package main

import (
	"slices"
	"strconv"
	"testing"

	"github.com/dop251/goja"
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

func BenchmarkProxyMenu(b *testing.B) {
	previous := proxyProcessService
	proxyProcessService = &ProxyProcessService{}
	b.Cleanup(func() { proxyProcessService = previous })

	children := make([]C.Proxy, 1000)
	proxies := make(AllProxyMap)
	for i := range children {
		name := "[sub] HK-" + strconv.Itoa(i)
		children[i] = adapter.NewProxy(outbound.NewRejectWithOption(outbound.RejectOption{Name: name}))
		proxies[name] = children[i]
	}
	group := newSelectionTestGroup(b, "select", "节点选择", "", children...)
	proxies[group.Name()] = group
	proxies["GLOBAL"] = newSelectionTestGroup(b, "select", "GLOBAL", "", group)
	b.ReportAllocs()
	for b.Loop() {
		groups := getProxyGroups(proxies, tunnel.Rule)
		all, names := proxyGroupNames(groups)
		if len(all[group.Name()]) != len(children) || names[proxies.FinalProxy(group.Name())] != children[0].Name() {
			b.Fatal("unexpected proxy menu")
		}
	}
}

func TestProxyMenuNames(t *testing.T) {
	previous := proxyProcessService
	t.Cleanup(func() { proxyProcessService = previous })
	proxyProcessService = nil
	names := []string{"[sub] one", "", "LOCAL", "[sub] two", "DIRECT"}
	want := []proxyName{{"LOCAL", "LOCAL"}, {"DIRECT", "DIRECT"}, {"[sub] one", "[sub] one"}, {"[sub] two", "[sub] two"}}
	if got := executeProxiesScript(names); !slices.Equal(got, want) {
		t.Fatalf("plain names = %v, want %v", got, want)
	}

	vm := &OverwriteVm{goja.New()}
	_, err := vm.RunString(`function operator(nodes) {
		return nodes.reverse().map(node => ({name: node.name.slice(6), _originalName: node._originalName}))
	}`)
	if err != nil {
		t.Fatal(err)
	}
	operator, ok := goja.AssertFunction(vm.Get("operator"))
	if !ok {
		t.Fatal("missing operator")
	}
	proxyProcessService = &ProxyProcessService{vm: vm, scripts: []ProcessProxyScript{{Operator: operator}}}
	all, renamed := proxyGroupNames([]*ProxyGroupInfo{{Name: "group", All: names}})
	want = []proxyName{{"LOCAL", "LOCAL"}, {"DIRECT", "DIRECT"}, {"[sub] two", "two"}, {"[sub] one", "one"}}
	if !slices.Equal(all["group"], want) || renamed["[sub] one"] != "one" {
		t.Fatalf("script names = %v, renames = %v", all, renamed)
	}
}

func TestFinalProxyNestedAndCycle(t *testing.T) {
	leaf := adapter.NewProxy(outbound.NewDirect())
	child := newSelectionTestGroup(t, "select", "child", "", leaf)
	parent := newSelectionTestGroup(t, "select", "parent", "", child)
	proxies := AllProxyMap{parent.Name(): parent, child.Name(): child, leaf.Name(): leaf}
	if got := proxies.FinalProxy(parent.Name()); got != leaf.Name() {
		t.Fatalf("final proxy = %q, want %q", got, leaf.Name())
	}
	delete(proxies, leaf.Name())
	if got := proxies.FinalProxy(parent.Name()); got != "" {
		t.Fatalf("missing node resolved to %q", got)
	}
	proxies[leaf.Name()] = parent
	if got := proxies.FinalProxy(parent.Name()); got != "" {
		t.Fatalf("cycle resolved to %q", got)
	}
}
