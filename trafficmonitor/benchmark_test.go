package trafficmonitor

import (
	"strconv"
	"testing"
	"time"
)

func benchmarkConnections() []Connection {
	connections := make([]Connection, 1000)
	for i := range connections {
		id := strconv.Itoa(i)
		connections[i] = Connection{ID: id, Domain: id + ".example", Node: "HK-01", Route: RouteProxy}
	}
	return connections
}

func BenchmarkSample(b *testing.B) {
	source := &fakeSource{connections: benchmarkConnections()}
	now := time.Now()
	m := &Monitor{
		source: source, lastCleanup: now,
		previous: make(map[string]connectionCounter),
		buckets:  make(map[bucketKey]*aggregateBucket),
	}
	m.sample(b.Context(), now)
	b.ReportAllocs()
	for b.Loop() {
		for i := range source.connections {
			source.connections[i].DownloadTotal++
		}
		m.sample(b.Context(), now)
	}
}

func BenchmarkNewBuckets(b *testing.B) {
	connections := benchmarkConnections()
	b.ReportAllocs()
	for b.Loop() {
		m := Monitor{buckets: make(map[bucketKey]*aggregateBucket)}
		for _, c := range connections {
			m.addToBucket(60, c, 1, 2)
		}
	}
}

func BenchmarkFlushBuckets(b *testing.B) {
	m, err := New(Options{DatabasePath: ":memory:"}, &fakeSource{})
	if err != nil {
		b.Fatal(err)
	}
	defer m.Close()
	for _, c := range benchmarkConnections() {
		m.addToBucket(60, c, 1, 2)
	}
	buckets := m.buckets
	b.ReportAllocs()
	for b.Loop() {
		m.buckets = buckets
		if err := m.flushBuckets(b.Context(), 120); err != nil {
			b.Fatal(err)
		}
	}
}
