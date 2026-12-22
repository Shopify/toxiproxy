package toxiproxy_test

import (
	"bytes"
	"net"
	"testing"

	"github.com/Shopify/toxiproxy/v2"
)

func TestAddProxyToCollection(t *testing.T) {
	collection := toxiproxy.NewProxyCollection()
	proxy := NewTestProxy("test", "localhost:20000")

	if _, err := collection.Get(proxy.Name); err == nil {
		t.Error("Expected proxies to be empty")
	}

	err := collection.Add(proxy, false)
	if err != nil {
		t.Error("Expected to be able to add first proxy to collection")
	}

	if _, err := collection.Get(proxy.Name); err != nil {
		t.Error("Expected proxy to be added to map")
	}
}

func TestAddTwoProxiesToCollection(t *testing.T) {
	collection := toxiproxy.NewProxyCollection()
	proxy := NewTestProxy("test", "localhost:20000")

	err := collection.Add(proxy, false)
	if err != nil {
		t.Error("Expected to be able to add first proxy to collection")
	}

	err = collection.Add(proxy, false)
	if err == nil {
		t.Error("Expected to not be able to add proxy with same name")
	}
}

func TestListProxies(t *testing.T) {
	collection := toxiproxy.NewProxyCollection()
	proxy := NewTestProxy("test", "localhost:20000")

	err := collection.Add(proxy, false)
	if err != nil {
		t.Error("Expected to be able to add first proxy to collection")
	}

	proxies := collection.Proxies()
	proxy, ok := proxies[proxy.Name]
	if !ok {
		t.Error("Expected to be able to see existing proxy")
	} else if proxy.Enabled {
		t.Error("Expected proxy not to be running")
	}
}

func TestAddProxyAndStart(t *testing.T) {
	collection := toxiproxy.NewProxyCollection()
	proxy := NewTestProxy("test", "localhost:20000")

	err := collection.Add(proxy, true)
	if err != nil {
		t.Error("Expected to be able to add proxy to collection:", err)
	}

	proxies := collection.Proxies()
	proxy, ok := proxies[proxy.Name]
	if !ok {
		t.Error("Expected to be able to see existing proxy")
	} else if !proxy.Enabled {
		t.Error("Expected proxy to be running")
	}
}

func TestAddAndRemoveProxyFromCollection(t *testing.T) {
	WithTCPProxy(t, func(conn net.Conn, response chan []byte, proxy *toxiproxy.Proxy) {
		collection := toxiproxy.NewProxyCollection()

		if _, err := collection.Get(proxy.Name); err == nil {
			t.Error("Expected proxies to be empty")
		}

		err := collection.Add(proxy, false)
		if err != nil {
			t.Error("Expected to be able to add first proxy to collection")
		}

		if _, err := collection.Get(proxy.Name); err != nil {
			t.Error("Expected proxy to be added to map")
		}

		msg := []byte("go away")

		_, err = conn.Write(msg)
		if err != nil {
			t.Error("Failed writing to socket to shut down server")
		}

		conn.Close()

		resp := <-response
		if !bytes.Equal(resp, msg) {
			t.Error("Server didn't read bytes from client")
		}

		err = collection.Remove(proxy.Name)
		if err != nil {
			t.Error("Expected to remove proxy from collection")
		}

		if _, err := collection.Get(proxy.Name); err == nil {
			t.Error("Expected proxies to be empty")
		}
	})
}

func TestAddOrReplaceFailedBindKeepsConnections(t *testing.T) {
	WithTCPProxy(t, func(conn net.Conn, response chan []byte, original *toxiproxy.Proxy) {
		collection := toxiproxy.NewProxyCollection()
		if err := collection.Add(original, false); err != nil {
			t.Fatal(err)
		}
		busy, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer busy.Close()

		replacement := NewTestProxy(original.Name, original.Upstream)
		replacement.Listen = busy.Addr().String()
		if _, err := collection.AddOrReplace(replacement, true); err == nil {
			t.Fatal("expected bind failure")
		}
		got, err := collection.Get(original.Name)
		if err != nil || got != original || !original.Enabled {
			t.Fatal("failed replacement took the original proxy offline")
		}

		msg := []byte("still connected")
		if _, err := conn.Write(msg); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		if !bytes.Equal(<-response, msg) {
			t.Error("original connection did not survive the failed replacement")
		}
	})
}

func TestAddOrReplaceRunningProxy(t *testing.T) {
	for _, mode := range []string{"same", "padded", "different"} {
		collection := toxiproxy.NewProxyCollection()
		original := NewTestProxy("test", "localhost:20000")
		if err := collection.Add(original, true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(original.Stop)

		replacement := NewTestProxy(original.Name, "localhost:20001")
		switch mode {
		case "same":
			replacement.Listen = original.Listen
		case "padded":
			host, port, err := net.SplitHostPort(original.Listen)
			if err != nil {
				t.Fatal(err)
			}
			replacement.Listen = net.JoinHostPort(host, "0"+port)
		}
		got, err := collection.AddOrReplace(replacement, true)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(replacement.Stop)
		if got != replacement || !replacement.Enabled || original.Enabled {
			t.Errorf("expected only the replacement to be running (%s port)", mode)
		}
	}
}
