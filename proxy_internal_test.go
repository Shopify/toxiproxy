package toxiproxy

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"
)

func TestNextConnectionNameIsUniqueForSameRemoteAddr(t *testing.T) {
	server := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	proxy := NewProxy(server, "unique-conn-key", "127.0.0.1:0", "127.0.0.1:9999")

	const addr = "127.0.0.1:54321"
	first := proxy.nextConnectionName(addr)
	second := proxy.nextConnectionName(addr)

	if first == second {
		t.Fatalf("expected unique keys for reused remote address %s, both were %q", addr, first)
	}
}
