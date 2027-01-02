package toxiproxy_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	toxiproxy "github.com/Shopify/toxiproxy/v2/client"
)

type recordedRequest struct {
	method string
	path   string
	body   map[string]interface{}
}

func newRecordedClient(t *testing.T, replyFor func(method, path string) string) (*toxiproxy.Client, *[]recordedRequest) {
	t.Helper()

	calls := []recordedRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading %s %s body: %v", r.Method, r.URL.Path, err)
		}
		var body map[string]interface{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &body)
		}
		calls = append(calls, recordedRequest{method: r.Method, path: r.URL.Path, body: body})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(replyFor(r.Method, r.URL.Path)))
	}))
	t.Cleanup(server.Close)

	client := toxiproxy.NewClient(server.URL)
	client.UserAgent = "toxiproxy-test"
	return client, &calls
}

const proxyReply = `{"name":"redis","listen":"localhost:26379","upstream":"localhost:6379","enabled":true,"toxics":[]}`

const toxicReply = `{"name":"latency_downstream","type":"latency","stream":"downstream","toxicity":1,"attributes":{"latency":100}}`

// proxyReplyFor answers the proxy endpoints with a proxy record and the toxic endpoints
// with a single toxic, so a test can exercise one method without a real server.
func proxyReplyFor(method, path string) string {
	if strings.HasSuffix(path, "/toxics") && method == http.MethodGet {
		return "[" + toxicReply + "]"
	}
	if strings.Contains(path, "/toxics") {
		return toxicReply
	}
	return proxyReply
}

func TestProxySaveCreatesThenUpdates(t *testing.T) {
	t.Parallel()

	client, calls := newRecordedClient(t, proxyReplyFor)
	proxy := client.NewProxy()
	proxy.Name = "redis"
	proxy.Listen = "localhost:26379"
	proxy.Upstream = "localhost:6379"
	proxy.Enabled = true

	if err := proxy.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := proxy.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := proxy.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}

	if len(*calls) != 3 {
		t.Fatalf("expected 3 requests, got %d: %+v", len(*calls), *calls)
	}
	if want := "/proxies"; (*calls)[0].path != want || (*calls)[0].method != http.MethodPost {
		t.Errorf("first save should create the proxy, got %s %s", (*calls)[0].method, (*calls)[0].path)
	}
	for i, wantEnabled := range []bool{false, true} {
		call := (*calls)[i+1]
		if call.method != http.MethodPost || call.path != "/proxies/redis" {
			t.Errorf("save %d should update the proxy, got %s %s", i+1, call.method, call.path)
		}
		if got := call.body["enabled"]; got != wantEnabled {
			t.Errorf("save %d sent enabled=%v, want %v", i+1, got, wantEnabled)
		}
	}
	if !proxy.Enabled {
		t.Error("Enable should leave the proxy enabled")
	}
}

func TestProxyDeleteUsesDelete(t *testing.T) {
	t.Parallel()

	client, calls := newRecordedClient(t, proxyReplyFor)
	proxy, err := client.CreateProxy("redis", "localhost:26379", "localhost:6379")
	if err != nil {
		t.Fatalf("CreateProxy: %v", err)
	}
	if err := proxy.Delete(); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	last := (*calls)[len(*calls)-1]
	if last.method != http.MethodDelete || last.path != "/proxies/redis" {
		t.Errorf("Delete sent %s %s, want DELETE /proxies/redis", last.method, last.path)
	}
}

func TestProxyToxicsDecodesTheList(t *testing.T) {
	t.Parallel()

	client, calls := newRecordedClient(t, proxyReplyFor)
	proxy, err := client.CreateProxy("redis", "localhost:26379", "localhost:6379")
	if err != nil {
		t.Fatalf("CreateProxy: %v", err)
	}

	toxics, err := proxy.Toxics()
	if err != nil {
		t.Fatalf("Toxics: %v", err)
	}
	if len(toxics) != 1 {
		t.Fatalf("expected 1 toxic, got %d", len(toxics))
	}
	if toxics[0].Name != "latency_downstream" || toxics[0].Type != "latency" || toxics[0].Stream != "downstream" {
		t.Errorf("unexpected toxic: %+v", toxics[0])
	}
	last := (*calls)[len(*calls)-1]
	if last.method != http.MethodGet || last.path != "/proxies/redis/toxics" {
		t.Errorf("Toxics sent %s %s", last.method, last.path)
	}
}

func TestProxyAddToxicDefaultsToxicity(t *testing.T) {
	t.Parallel()

	client, calls := newRecordedClient(t, proxyReplyFor)
	proxy, err := client.CreateProxy("redis", "localhost:26379", "localhost:6379")
	if err != nil {
		t.Fatalf("CreateProxy: %v", err)
	}

	toxic, err := proxy.AddToxic("latency_downstream", "latency", "downstream", -1, toxiproxy.Attributes{"latency": 100})
	if err != nil {
		t.Fatalf("AddToxic: %v", err)
	}
	if toxic.Name != "latency_downstream" {
		t.Errorf("unexpected toxic name %q", toxic.Name)
	}

	last := (*calls)[len(*calls)-1]
	if last.method != http.MethodPost || last.path != "/proxies/redis/toxics" {
		t.Errorf("AddToxic sent %s %s", last.method, last.path)
	}
	if got := last.body["toxicity"]; got != float64(1) {
		t.Errorf("AddToxic sent toxicity=%v, want 1 for the -1 default", got)
	}
}

func TestProxyUpdateToxicOmitsTheDefaultToxicity(t *testing.T) {
	t.Parallel()

	client, calls := newRecordedClient(t, proxyReplyFor)
	proxy, err := client.CreateProxy("redis", "localhost:26379", "localhost:6379")
	if err != nil {
		t.Fatalf("CreateProxy: %v", err)
	}

	if _, err := proxy.UpdateToxic("latency_downstream", -1, toxiproxy.Attributes{"latency": 200}); err != nil {
		t.Fatalf("UpdateToxic: %v", err)
	}

	last := (*calls)[len(*calls)-1]
	if last.method != http.MethodPatch || last.path != "/proxies/redis/toxics/latency_downstream" {
		t.Errorf("UpdateToxic sent %s %s", last.method, last.path)
	}
	if _, ok := last.body["toxicity"]; ok {
		t.Errorf("UpdateToxic should omit toxicity when it is -1, sent %v", last.body["toxicity"])
	}
	if _, ok := last.body["attributes"]; !ok {
		t.Error("UpdateToxic should always send attributes")
	}
}

func TestProxyRemoveToxic(t *testing.T) {
	t.Parallel()

	client, calls := newRecordedClient(t, proxyReplyFor)
	proxy, err := client.CreateProxy("redis", "localhost:26379", "localhost:6379")
	if err != nil {
		t.Fatalf("CreateProxy: %v", err)
	}

	if err := proxy.RemoveToxic("latency_downstream"); err != nil {
		t.Fatalf("RemoveToxic: %v", err)
	}

	last := (*calls)[len(*calls)-1]
	if last.method != http.MethodDelete || last.path != "/proxies/redis/toxics/latency_downstream" {
		t.Errorf("RemoveToxic sent %s %s", last.method, last.path)
	}
}

func TestApiErrorMessage(t *testing.T) {
	t.Parallel()

	err := &toxiproxy.ApiError{Message: "proxy not found", Status: http.StatusNotFound}
	if got, want := err.Error(), "HTTP 404: proxy not found"; got != want {
		t.Errorf("ApiError.Error() = %q, want %q", got, want)
	}
}
