package localmcp

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBindLoopbackOnly(t *testing.T) {
	l, err := listenLocal()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if ip := l.Addr().(*net.TCPAddr).IP; !ip.Equal(net.IPv4(127, 0, 0, 1)) {
		t.Fatal("listener is not IPv4 loopback")
	}
}

func TestAuthenticationRequiresMatchingKey(t *testing.T) {
	for _, match := range []bool{true, false} {
		server, client := net.Pipe()
		key := bytes.Repeat([]byte{1}, keySize)
		done := make(chan error, 1)
		go func() { defer server.Close(); done <- handshake(server, key, true) }()
		clientKey := bytes.Clone(key)
		if !match {
			clientKey[0]++
		}
		err := handshake(client, clientKey, false)
		client.Close()
		if serverErr := <-done; (err == nil) != match || (serverErr == nil) != match {
			t.Fatal("wrong authentication outcome")
		}
	}
}

func TestStdioRelayAndRevocation(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI-backed install credential")
	}
	dir := t.TempDir()
	if Enabled(dir) || Relay(dir, bytes.NewReader(nil), io.Discard) == nil {
		t.Fatal("fresh install was accessible")
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	stop, err := Start(dir, true, srv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	client, stdio := net.Pipe()
	done := make(chan error, 1)
	go func() { defer stdio.Close(); done <- Relay(dir, stdio, stdio) }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := c.Connect(ctx, &mcp.IOTransport{Reader: client, Writer: client}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.InitializeResult().ServerInfo.Name != "fixture" {
		t.Fatal("unexpected server identity")
	}
	stop()
	stop = nil
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("active relay survived stop")
	}
	if !Enabled(dir) {
		t.Fatal("quit lost opt-in")
	}
	stop, err = Start(dir, false, srv)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	stop = nil
	if err := Disable(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, keyFile)); !os.IsNotExist(err) {
		t.Fatal("opt-out kept credential")
	}
	if _, err := Start(dir, false, srv); err == nil {
		t.Fatal("restart re-enabled MCP")
	}
}
