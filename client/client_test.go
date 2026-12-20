package toxiproxy_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"

	server "github.com/Shopify/toxiproxy/v2"
	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
)

func TestClientNamesWithURLCharacters(t *testing.T) {
	names := []string{
		"redis", "redis?primary", "redis#replica", "redis%blue", "redis cache", "redis+caché",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			api := server.NewServer(server.NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
			t.Cleanup(func() {
				if err := api.Collection.Clear(); err != nil {
					t.Error(err)
				}
			})
			httpServer := httptest.NewServer(api.Routes())
			defer httpServer.Close()
			client := toxiproxy.NewClient(httpServer.URL)

			if _, err := client.CreateProxy(name, "127.0.0.1:0", "127.0.0.1:9"); err != nil {
				t.Fatal(err)
			}
			proxy, err := client.Proxy(name)
			if err != nil {
				t.Fatal(err)
			}
			if err := proxy.Disable(); err != nil {
				t.Fatal(err)
			}
			const toxicName = "latency?#% slow+caché"
			_, err = proxy.AddToxic(
				toxicName, "latency", "downstream", 1, toxiproxy.Attributes{"latency": 10},
			)
			if err != nil {
				t.Fatal(err)
			}
			toxics, err := proxy.Toxics()
			if err != nil || len(toxics) != 1 || toxics[0].Name != toxicName {
				t.Fatalf("Toxics() = %v, %v", toxics, err)
			}
			updated, err := proxy.UpdateToxic(toxicName, 0.5, toxiproxy.Attributes{"latency": 20})
			if err != nil {
				t.Fatal(err)
			}
			if updated.Name != toxicName || updated.Toxicity != 0.5 ||
				updated.Attributes["latency"] != float64(20) {
				t.Fatalf("unexpected updated toxic: %+v", updated)
			}
			if err := proxy.RemoveToxic(toxicName); err != nil {
				t.Fatal(err)
			}
			if err := proxy.Delete(); err != nil {
				t.Fatal(err)
			}
			proxies, err := client.Proxies()
			if err != nil || len(proxies) != 0 {
				t.Fatalf("Proxies() after deletion = %v, %v", proxies, err)
			}
		})
	}
}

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
