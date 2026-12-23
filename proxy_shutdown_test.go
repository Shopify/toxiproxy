package toxiproxy

import (
	"context"
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

func TestStopCancelsUpstreamDial(t *testing.T) {
	proxy := NewProxy(NewServer(nil, zerolog.Nop()), "test", "127.0.0.1:0", "127.0.0.1:1")
	started := make(chan struct{})
	release := make(chan struct{})
	proxy.dialer.ControlContext = func(ctx context.Context, _, _ string, _ syscall.RawConn) error {
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return errors.New("test cleanup")
		}
	}

	if err := proxy.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(proxy.Stop)
	defer close(release)

	client, err := net.Dial("tcp", proxy.Listen)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream dial did not start")
	}

	stopped := make(chan struct{})
	go func() {
		proxy.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop blocked on the upstream dial")
	}

	if err := client.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected the accepted connection to close, got %v", err)
	}
}
