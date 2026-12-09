package main

import (
	"flag"
	"net"
	"os"
	"testing"
	"time"
)

func TestRunReturnsErrorOnBindFailure(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	origArgs := os.Args
	origFlag := flag.CommandLine
	defer func() {
		os.Args = origArgs
		flag.CommandLine = origFlag
	}()

	flag.CommandLine = flag.NewFlagSet("toxiproxy-server", flag.ContinueOnError)
	os.Args = []string{"toxiproxy-server", "-host", "127.0.0.1", "-port", port}

	done := make(chan error, 1)
	go func() {
		done <- run()
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected bind error from run(), got nil")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run() hung waiting for signals instead of returning server.Listen() bind error")
	}
}
