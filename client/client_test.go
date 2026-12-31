package toxiproxy_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
)

func TestClient_Headers(t *testing.T) {
	t.Parallel()

	expected := "toxiproxy-cli/v1.25.0 (darwin/arm64)"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		ua := r.Header.Get("User-Agent")

		if ua != expected {
			t.Errorf("User-Agent for %s %s is expected `%s', got: `%s'",
				r.Method,
				r.URL,
				expected,
				ua)
		}

		contentType := r.Header.Get("Content-Type")
		if contentType != "application/json" {
			t.Errorf("Content-Type for %s %s is expected `application/json', got: `%s'",
				r.Method,
				r.URL,
				contentType)
		}
		w.Write([]byte(`foo`))
	}))
	defer server.Close()

	client := toxiproxy.NewClient(server.URL)
	client.UserAgent = expected

	cases := []struct {
		name string
		fn   func(c *toxiproxy.Client)
	}{
		{"get version", func(c *toxiproxy.Client) { c.Version() }},
		{"get proxies", func(c *toxiproxy.Client) { c.Proxies() }},
		{"create proxy", func(c *toxiproxy.Client) {
			c.CreateProxy("foo", "example.com:0", "example.com:0")
		}},
		{"get proxy", func(c *toxiproxy.Client) { c.Proxy("foo") }},
		{"post populate", func(c *toxiproxy.Client) {
			c.Populate([]toxiproxy.Proxy{{}})
		}},
		{"create toxic", func(c *toxiproxy.Client) {
			c.AddToxic(&toxiproxy.ToxicOptions{})
		}},
		{"update toxic", func(c *toxiproxy.Client) {
			c.UpdateToxic(&toxiproxy.ToxicOptions{})
		}},
		{"delete toxic", func(c *toxiproxy.Client) {
			c.RemoveToxic(&toxiproxy.ToxicOptions{})
		}},
		{"reset state", func(c *toxiproxy.Client) {
			c.ResetState()
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.fn(client)
		})
	}
}

func TestClient_AuthToken(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		token    string
		expected string
	}{
		{"without token", "", ""},
		{"with token", "secret", "Bearer secret"},
		{"with surrounding whitespace", " secret\n", "Bearer secret"},
		{"with only whitespace", " \n", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var authorization string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				authorization = r.Header.Get("Authorization")
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			client := toxiproxy.NewClient(server.URL)
			client.AuthToken = tc.token
			_, err := client.Version()
			if err != nil {
				t.Fatal("Failed to get version:", err)
			}

			if authorization != tc.expected {
				t.Errorf("got Authorization %q; expected %q", authorization, tc.expected)
			}
		})
	}
}

func TestClient_ToxicErrors(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		failLookup bool
	}{
		{"proxy lookup", true},
		{"toxic operation", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && !tc.failLookup {
					w.Write([]byte(`{"name":"example"}`))
					return
				}
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"error":"not found","status":404}`))
			}))
			defer server.Close()

			client := toxiproxy.NewClient(server.URL)
			opts := &toxiproxy.ToxicOptions{ProxyName: "example", ToxicName: "delay", ToxicType: "latency"}
			_, addErr := client.AddToxic(opts)
			_, updateErr := client.UpdateToxic(opts)
			removeErr := client.RemoveToxic(opts)

			for op, err := range map[string]error{"add": addErr, "update": updateErr, "remove": removeErr} {
				var apiErr *toxiproxy.ApiError
				if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
					t.Errorf("%s: expected a wrapped 404 ApiError, got %v", op, err)
				}
			}
		})
	}
}
