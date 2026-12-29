package toxiproxy

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"

	"github.com/Shopify/toxiproxy/v2/collectors"
	"github.com/Shopify/toxiproxy/v2/stream"
)

func TestProxyMetricsReceivedSentBytes(t *testing.T) {
	srv := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	srv.Metrics.ProxyMetrics = collectors.NewProxyMetricCollectors()

	proxy := NewProxy(srv, "test_proxy_metrics_received_sent_bytes", "localhost:0", "upstream")

	r := bufio.NewReader(bytes.NewBufferString("hello"))
	w := &testWriteCloser{
		bufio.NewWriter(bytes.NewBuffer([]byte{})),
	}
	linkName := "testupstream"
	proxy.Toxics.StartLink(srv, linkName, r, w, stream.Upstream)
	proxy.Toxics.RemoveLink(linkName)

	actual := prometheusOutput(t, srv, "toxiproxy_proxy")

	expected := []string{
		`toxiproxy_proxy_received_bytes_total{` +
			`direction="upstream",listener="localhost:0",` +
			`proxy="test_proxy_metrics_received_sent_bytes",upstream="upstream"` +
			`} 5`,

		`toxiproxy_proxy_sent_bytes_total{` +
			`direction="upstream",listener="localhost:0",` +
			`proxy="test_proxy_metrics_received_sent_bytes",upstream="upstream"` +
			`} 5`,
	}

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf(
			"\nexpected:\n  [%v]\ngot:\n  [%v]",
			strings.Join(expected, "\n  "),
			strings.Join(actual, "\n  "),
		)
	}
}

func TestRuntimeMetricsBuildInfo(t *testing.T) {
	srv := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	srv.Metrics.RuntimeMetrics = collectors.NewRuntimeMetricCollectors()

	expected := `go_build_info{checksum="[^"]*",path="[^"]*",version="[^"]*"} 1`

	actual := prometheusOutput(t, srv, "go_build_info")

	if len(actual) != 1 {
		t.Fatalf(
			"\nexpected: 1 item\ngot: %d item(s)\nmetrics:\n  %+v",
			len(actual),
			strings.Join(actual, "\n  "),
		)
	}

	matched, err := regexp.MatchString(expected, actual[0])
	if err != nil {
		t.Fatalf("Unexpected error: %s", err)
	}
	if !matched {
		t.Fatalf("\nexpected:\n  %v\nto match:\n  %v", actual[0], expected)
	}
}

type testWriteCloser struct {
	*bufio.Writer
}

func (t *testWriteCloser) Close() error {
	return t.Flush()
}

func prometheusOutput(t *testing.T, apiServer *ApiServer, prefix string) []string {
	t.Helper()

	testServer := httptest.NewServer(apiServer.Metrics.handler())
	defer testServer.Close()

	resp, err := http.Get(testServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var selected []string
	s := bufio.NewScanner(resp.Body)
	for s.Scan() {
		if strings.HasPrefix(s.Text(), prefix) {
			selected = append(selected, s.Text())
		}
	}
	return selected
}

func TestProxyMetricsUpdatedWhileConnectionIsOpen(t *testing.T) {
	srv := NewServer(NewMetricsContainer(prometheus.NewRegistry()), zerolog.Nop())
	srv.Metrics.ProxyMetrics = collectors.NewProxyMetricCollectors()
	proxy := NewProxy(srv, "live_metrics", "localhost:0", "upstream")

	srcR, srcW := io.Pipe()
	dstR, dstW := io.Pipe()
	defer srcW.Close()
	defer dstR.Close()

	proxy.Toxics.StartLink(srv, "live_link", srcR, dstW, stream.Upstream)

	// Send 5 bytes and read them out while keeping the link open.
	if _, err := srcW.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(dstR, buf); err != nil {
		t.Fatal(err)
	}

	// Give the goroutines a moment to record metrics.
	time.Sleep(20 * time.Millisecond)

	actual := prometheusOutput(t, srv, "toxiproxy_proxy")
	expected := []string{
		`toxiproxy_proxy_received_bytes_total{` +
			`direction="upstream",listener="localhost:0",` +
			`proxy="live_metrics",upstream="upstream"` +
			`} 5`,
		`toxiproxy_proxy_sent_bytes_total{` +
			`direction="upstream",listener="localhost:0",` +
			`proxy="live_metrics",upstream="upstream"` +
			`} 5`,
	}

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf(
			"\nexpected:\n  [%v]\ngot:\n  [%v]",
			strings.Join(expected, "\n  "),
			strings.Join(actual, "\n  "),
		)
	}
}
