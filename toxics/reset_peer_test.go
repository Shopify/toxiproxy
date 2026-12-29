package toxics_test

import (
	"bufio"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/Shopify/toxiproxy/v2/toxics"
)

const msg = "reset toxic payload\n"

func TestResetToxicNoTimeout(t *testing.T) {
	resetTCPHelper(t, ToxicToJson(t, "resettcp", "reset_peer", "upstream", &toxics.ResetToxic{}))
}

func TestResetToxicWithTimeout(t *testing.T) {
	start := time.Now()
	resetToxic := toxics.ResetToxic{Timeout: 100}
	resetTCPHelper(t, ToxicToJson(t, "resettcp", "reset_peer", "upstream", &resetToxic))
	AssertDeltaTime(t,
		"Reset after timeout",
		time.Since(start),
		time.Duration(resetToxic.Timeout)*time.Millisecond,
		time.Duration(resetToxic.Timeout+10)*time.Millisecond,
	)
}

func TestResetToxicWithTimeoutDownstream(t *testing.T) {
	start := time.Now()
	resetToxic := toxics.ResetToxic{Timeout: 100}
	resetTCPHelper(t, ToxicToJson(t, "resettcp", "reset_peer", "downstream", &resetToxic))
	AssertDeltaTime(t,
		"Reset after timeout",
		time.Since(start),
		time.Duration(resetToxic.Timeout)*time.Millisecond,
		time.Duration(resetToxic.Timeout+10)*time.Millisecond,
	)
}

func checkConnectionState(t *testing.T, listenAddress string) {
	conn, err := net.Dial("tcp", listenAddress)
	if err != nil {
		t.Error("Unable to dial TCP server", err)
	}
	if _, err := conn.Write([]byte(msg)); err != nil {
		t.Error("Failed writing TCP payload", err)
	}
	tmp := make([]byte, 1000)
	_, err = conn.Read(tmp)
	defer conn.Close()
	if opErr, ok := err.(*net.OpError); ok {
		syscallErr, _ := opErr.Err.(*os.SyscallError)
		if syscallErr.Err != syscall.ECONNRESET {
			t.Error("Expected: connection reset by peer. Got:", err)
		}
	} else {
		t.Error(
			"Expected: connection reset by peer. Got:",
			err, "conn:", conn.RemoteAddr(), conn.LocalAddr(),
		)
	}
	_, err = conn.Read(tmp)
	if err != io.EOF {
		t.Error("expected EOF from closed connection")
	}
}

func resetTCPHelper(t *testing.T, toxicJSON io.Reader) {
	ln, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatal("Failed to create TCP server", err)
	}
	defer ln.Close()
	proxy := NewTestProxy("test", ln.Addr().String())
	proxy.Start()
	proxy.Toxics.AddToxicJson(toxicJSON)
	defer proxy.Stop()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			t.Error("Unable to accept TCP connection", err)
		}
		defer ln.Close()
		scan := bufio.NewScanner(conn)
		if scan.Scan() {
			conn.Write([]byte(msg))
		}
	}()
	checkConnectionState(t, proxy.Listen)
}

func TestResetToxicAddedToExistingConnection(t *testing.T) {
	ln, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatal("Failed to create TCP server", err)
	}
	defer ln.Close()

	proxy := NewTestProxy("test-dynamic-reset", ln.Addr().String())
	if err := proxy.Start(); err != nil {
		t.Fatal(err)
	}
	defer proxy.Stop()

	serverDone := make(chan struct{})
	trigger := make(chan struct{})
	go func() {
		defer close(serverDone)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		<-trigger
		_, _ = conn.Write([]byte(msg))
	}()

	// Connect BEFORE adding reset_peer.
	conn, err := net.Dial("tcp", proxy.Listen)
	if err != nil {
		t.Fatal("Unable to dial proxy", err)
	}
	defer conn.Close()

	// Ensure the link is established.
	if _, err := conn.Write([]byte("ping\n")); err != nil {
		t.Fatal("Failed initial write", err)
	}
	time.Sleep(50 * time.Millisecond)

	// Now dynamically add reset_peer to the already-open connection.
	if _, err := proxy.Toxics.AddToxicJson(
		ToxicToJson(t, "dynamic_reset", "reset_peer", "downstream", &toxics.ResetToxic{Timeout: 0}),
	); err != nil {
		t.Fatal(err)
	}

	close(trigger)

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err = conn.Read(make([]byte, 1000))
	opErr, ok := err.(*net.OpError)
	if !ok {
		t.Fatalf("Expected ECONNRESET after dynamic reset_peer, got %v", err)
	}
	syscallErr, ok := opErr.Err.(*os.SyscallError)
	if !ok || syscallErr.Err != syscall.ECONNRESET {
		t.Fatalf("Expected ECONNRESET after dynamic reset_peer, got %v", err)
	}
	<-serverDone
}
