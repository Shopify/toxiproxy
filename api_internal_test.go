package toxiproxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestToxicNameWithSlash(t *testing.T) {
	server := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	proxy := NewProxy(server, "relay", "localhost:0", "localhost:0")
	if err := server.Collection.Add(proxy, false); err != nil {
		t.Fatal(err)
	}
	router := server.Routes()
	const path = "/proxies/relay/toxics"
	request := func(method, suffix, body string, status int) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path+suffix, strings.NewReader(body))
		router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, suffix, rec.Code, status, rec.Body)
		}
	}

	// All three names are distinct. Decode the path exactly once.
	for _, name := range []string{"rate", "rate/user", "rate%2Fuser"} {
		body := `{"type":"latency","name":"` + name + `"}`
		request(http.MethodPost, "", body, http.StatusOK)
	}

	const escaped = "/rate%2Fuser"
	request(http.MethodGet, escaped, "", http.StatusOK)
	request(http.MethodGet, "/rate/user", "", http.StatusOK)
	for _, method := range []string{http.MethodPatch, http.MethodPost} {
		request(method, escaped, `{"toxicity":0.5}`, http.StatusOK)
	}
	if proxy.Toxics.GetToxic("rate/user").Toxicity != 0.5 {
		t.Fatal("update did not reach the toxic containing a slash")
	}
	request(http.MethodDelete, escaped, "", http.StatusNoContent)
	request(http.MethodGet, escaped, "", http.StatusNotFound)
	request(http.MethodGet, "/rate", "", http.StatusOK)
	request(http.MethodGet, "/rate%252Fuser", "", http.StatusOK)
}
