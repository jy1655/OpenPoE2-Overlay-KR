package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"testing"
)

// The tests reach servers of their own only. Setting up the app starts loading
// the trade lists, and each such test used to ask the trade site for them: its
// limit is per address and shared with the player's game.
func TestMain(m *testing.M) {
	local := http.DefaultTransport.(*http.Transport).Clone()
	local.Proxy = nil
	dial := local.DialContext
	local.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, _, _ := net.SplitHostPort(addr); host != "localhost" && !net.ParseIP(host).IsLoopback() {
			return nil, fmt.Errorf("a test may not reach %s", addr)
		}
		return dial(ctx, network, addr)
	}
	http.DefaultTransport = local
	os.Exit(m.Run())
}
