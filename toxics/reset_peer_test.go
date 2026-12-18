package toxics_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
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

// A reset_peer toxic with toxicity 0 must never fire, so when the upstream
// closes normally the client should see a clean EOF, not a connection reset.
// Regression test for https://github.com/Shopify/toxiproxy/issues/603.
func TestResetToxicZeroToxicityClosesCleanly(t *testing.T) {
	ln, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatal("Failed to create TCP server", err)
	}
	defer ln.Close()

	proxy := NewTestProxy("test", ln.Addr().String())
	proxy.Start()
	defer proxy.Stop()

	toxicJSON, err := json.Marshal(map[string]interface{}{
		"name":       "reset_zero",
		"type":       "reset_peer",
		"stream":     "downstream",
		"toxicity":   0,
		"attributes": &toxics.ResetToxic{},
	})
	if err != nil {
		t.Fatal("Failed to marshal toxic", err)
	}
	if _, err := proxy.Toxics.AddToxicJson(bytes.NewReader(toxicJSON)); err != nil {
		t.Fatal("Failed to add toxic", err)
	}

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			t.Error("Unable to accept TCP connection", err)
			return
		}
		scan := bufio.NewScanner(conn)
		if scan.Scan() {
			conn.Write([]byte(msg))
		}
		conn.Close() // upstream closes normally, like an idle keep-alive timeout
	}()

	conn, err := net.Dial("tcp", proxy.Listen)
	if err != nil {
		t.Fatal("Unable to dial TCP server", err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))

	if _, err := conn.Write([]byte(msg)); err != nil {
		t.Fatal("Failed writing TCP payload", err)
	}
	got, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || got != msg {
		t.Fatalf("Expected payload %q, got %q (err: %v)", msg, got, err)
	}

	tmp := make([]byte, 100)
	_, err = conn.Read(tmp)
	if errors.Is(err, syscall.ECONNRESET) {
		t.Fatal("toxicity 0 reset_peer reset the connection on a normal close")
	}
	if err != io.EOF {
		t.Fatalf("Expected EOF from a normal close, got: %v", err)
	}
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
