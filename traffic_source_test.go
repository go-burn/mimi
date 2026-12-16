package main

import (
	"net/netip"
	"testing"

	"mimi/trafficmonitor"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

type testTracker struct {
	statistic.Tracker
	info statistic.TrackerInfo
}

func (t *testTracker) ID() string                   { return t.info.UUID.String() }
func (t *testTracker) Info() *statistic.TrackerInfo { return &t.info }

func TestTrafficSourceRange(t *testing.T) {
	manager := new(statistic.Manager)
	manager.Join(&testTracker{}) // 跳过缺少元数据的连接
	tracker := &testTracker{}
	tracker.info.UUID[0] = 1
	tracker.info.Chain = C.Chain{"HK-01", "自动选择", "节点选择"}
	tracker.info.Metadata = &C.Metadata{SniffHost: " Video.Example. ", DstGeoIP: []string{" cn "}}
	tracker.info.DownloadTotal.Store(42)
	manager.Join(tracker)
	source := mihomoTrafficSource{manager: manager}
	for range 2 {
		n := 0
		source.Range(func(c trafficmonitor.Connection) {
			n++
			if c.ID != tracker.ID() || c.Domain != "video.example" || c.Country != "CN" || c.DownloadTotal != 42 ||
				c.Node != "HK-01" || c.ProxyChain != "节点选择 → 自动选择 → HK-01" || c.Route != trafficmonitor.RouteProxy {
				t.Fatalf("unexpected connection: %+v", c)
			}
		})
		if n != 1 {
			t.Fatalf("visited %d connections, want 1", n)
		}
	}
}

func BenchmarkTrafficSource(b *testing.B) {
	manager := new(statistic.Manager)
	for i := range 1000 {
		tracker := &testTracker{}
		tracker.info.UUID[0], tracker.info.UUID[1] = byte(i), byte(i>>8)
		tracker.info.Chain = C.Chain{"HK-01", "节点选择"}
		tracker.info.Metadata = &C.Metadata{Host: "video.example", DstIP: netip.MustParseAddr("203.0.113.10"), DstGeoIP: []string{"cn"}}
		manager.Join(tracker)
	}
	source := mihomoTrafficSource{manager: manager}
	b.ReportAllocs()
	for b.Loop() {
		n := 0
		source.Range(func(trafficmonitor.Connection) { n++ })
		if n != 1000 {
			b.Fatal("unexpected connection count")
		}
	}
}

func TestTrafficSourceMixedMetadata(t *testing.T) {
	manager := new(statistic.Manager)
	want := make(map[string]trafficmonitor.Connection)
	for i := range 30 {
		tracker := &testTracker{}
		tracker.info.UUID[0] = byte(i)
		tracker.info.Metadata = &C.Metadata{DstGeoIP: [][]string{nil, {"hk", "cn"}, {" cn "}}[i%3]}
		tracker.info.Chain = []C.Chain{nil, {"DIRECT"}, {"HK", "A"}, {"HK", "B"}}[i%4]
		manager.Join(tracker)
		want[tracker.ID()] = trafficmonitor.Connection{
			ProxyChain: displayProxyChain(tracker.info.Chain),
			Country:    normalizeGeoIPLabels(tracker.info.Metadata.DstGeoIP),
		}
	}
	source := mihomoTrafficSource{manager: manager}
	source.Range(func(c trafficmonitor.Connection) {
		expected, ok := want[c.ID]
		if !ok || c.ProxyChain != expected.ProxyChain || c.Country != expected.Country {
			t.Fatalf("unexpected chain or country for %s: got %q %q, want %q %q", c.ID, c.ProxyChain, c.Country, expected.ProxyChain, expected.Country)
		}
		delete(want, c.ID)
	})
	if len(want) != 0 {
		t.Fatalf("missed %d connections", len(want))
	}
}
