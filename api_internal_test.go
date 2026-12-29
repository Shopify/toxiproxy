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

func TestInvalidProxyAddressReturns400(t *testing.T) {
	server := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	defer func() { _ = server.Collection.Clear() }()
	router := server.Routes()

	// Seed a valid proxy for the PATCH case.
	req := httptest.NewRequest(http.MethodPost, "/proxies", strings.NewReader(
		`{"name":"valid","listen":"127.0.0.1:0","upstream":"127.0.0.1:9999"}`,
	))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for valid proxy, got %d (%s)", rec.Code, rec.Body.String())
	}

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{
			name:   "ProxyCreate invalid listen",
			method: http.MethodPost,
			path:   "/proxies",
			body:   `{"name":"bad-create","listen":"not-a-valid-addr","upstream":"127.0.0.1:9999"}`,
		},
		{
			name:   "ProxyUpdate invalid listen",
			method: http.MethodPatch,
			path:   "/proxies/valid",
			body:   `{"listen":"not-a-valid-addr"}`,
		},
		{
			name:   "Populate invalid listen",
			method: http.MethodPost,
			path:   "/populate",
			body:   `[{"name":"bad-pop","listen":"not-a-valid-addr","upstream":"127.0.0.1:9999"}]`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 Bad Request, got %d (%s)", w.Code, w.Body.String())
			}
		})
	}
}
