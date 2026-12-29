package toxiproxy

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestProxyUpdateRefreshesLoggerFields(t *testing.T) {
	var buf syncBuffer
	server := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.New(&buf))
	proxy := NewProxy(server, "logger-proxy", "127.0.0.1:0", "127.0.0.1:1111")
	if err := proxy.Start(); err != nil {
		t.Fatal(err)
	}
	defer proxy.Stop()

	err := proxy.Update(&Proxy{
		Listen:   "127.0.0.1:0",
		Upstream: "127.0.0.1:2222",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}

	buf.Reset()
	proxy.Logger.Info().Msg("updated")
	out := buf.String()
	if !strings.Contains(out, "127.0.0.1:2222") {
		t.Fatalf("expected updated upstream in logger output, got %q", out)
	}
	if strings.Contains(out, "127.0.0.1:1111") {
		t.Fatalf("expected old upstream not to appear in logger output, got %q", out)
	}
}
