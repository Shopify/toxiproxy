package toxiproxy

import (
	"bytes"
	"encoding/json"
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

func TestMaxBodyMiddlewareRejectsOversizedPayload(t *testing.T) {
	server := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	router := server.Routes()

	oversized := `{"name":"` + strings.Repeat("a", maxRequestBodySize+1024) + `","upstream":"127.0.0.1:1"}`
	req := httptest.NewRequest(http.MethodPost, "/proxies", strings.NewReader(oversized))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 for oversized request body, got %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "http: request body too large") {
		t.Fatalf("expected body-too-large error message, got %q", rec.Body.String())
	}
}

func TestVersionEndpointValidJSON(t *testing.T) {
	server := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	router := server.Routes()

	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	var payload struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON from /version: %v (%q)", err, rec.Body.String())
	}
	if payload.Version != Version {
		t.Fatalf("got version %q; want %q", payload.Version, Version)
	}
}
