package toxiproxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"
)

func TestWarnIfUnauthenticatedAndExposed(t *testing.T) {
	testCases := []struct {
		name      string
		addr      string
		authToken string
		warns     bool
	}{
		{"localhost", "localhost:8474", "", false},
		{"ipv4 loopback", "127.0.0.1:8474", "", false},
		{"ipv6 loopback", "[::1]:8474", "", false},
		{"all interfaces", "0.0.0.0:8474", "", true},
		{"empty host", ":8474", "", true},
		{"hostname", "toxiproxy.internal:8474", "", true},
		{"all interfaces with token", "0.0.0.0:8474", "secret", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			server := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.New(&buf))
			server.AuthToken = tc.authToken

			server.warnIfUnauthenticatedAndExposed(tc.addr)

			warned := strings.Contains(buf.String(), "unauthenticated")
			if warned != tc.warns {
				t.Errorf("got warning %t; expected %t (log: %q)", warned, tc.warns, buf.String())
			}
		})
	}
}

func TestProxyHandlersConcurrentAccess(t *testing.T) {
	server := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	proxy := NewProxy(server, "race-proxy", "127.0.0.1:0", "127.0.0.1:9999")
	if err := server.Collection.Add(proxy, true); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Collection.Clear() }()

	ts := httptest.NewServer(server.Routes())
	defer ts.Close()

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				var req *http.Request
				if j%2 == 0 {
					body := `{"enabled":false}`
					if (id+j)%4 == 0 {
						body = `{"enabled":true,"listen":"127.0.0.1:0"}`
					}
					req, _ = http.NewRequest(
						http.MethodPatch,
						ts.URL+"/proxies/race-proxy",
						strings.NewReader(body),
					)
				} else {
					req, _ = http.NewRequest(http.MethodGet, ts.URL+"/proxies/race-proxy", nil)
				}
				resp, err := http.DefaultClient.Do(req)
				if err == nil {
					resp.Body.Close()
				}
			}
		}(i)
	}
	wg.Wait()
}
