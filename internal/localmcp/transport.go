// Package localmcp connects a stdio client to the opted-in desktop application.
package localmcp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"poe2filter/internal/session"
)

const keyFile = "mcp.key"
const portFile = "mcp.port"
const keySize = 32

var ErrUnavailable = errors.New("OpenPoE2 Overlay KR MCP is unavailable")

func Enabled(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, keyFile))
	return err == nil
}

func readKey(dir string) ([]byte, error) {
	sealed, err := os.ReadFile(filepath.Join(dir, keyFile))
	if err != nil {
		return nil, err
	}
	key, err := session.UnprotectSecret(sealed)
	if err != nil || len(key) != keySize {
		return nil, ErrUnavailable
	}
	return key, nil
}

func createKey(dir string) ([]byte, error) {
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	sealed, err := session.ProtectSecret(key)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, keyFile)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(sealed)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return key, nil
}

func listenLocal() (net.Listener, error) { return net.Listen("tcp4", "127.0.0.1:0") }

// Start never creates an opt-in credential unless called by the settings action.
func Start(dir string, enable bool, server *mcp.Server) (func(), error) {
	ln, err := listenLocal()
	if err != nil {
		return nil, err
	}
	key, err := readKey(dir)
	create := enable && os.IsNotExist(err)
	if create {
		key, err = createKey(dir)
	}
	if err != nil {
		ln.Close()
		return nil, ErrUnavailable
	}
	err = os.WriteFile(filepath.Join(dir, portFile), []byte(strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)), 0600)
	if err != nil {
		ln.Close()
		if create {
			_ = Disable(dir)
		}
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				stop := context.AfterFunc(ctx, func() { conn.Close() })
				defer stop()
				if handshake(conn, key, true) == nil {
					_ = server.Run(ctx, &mcp.IOTransport{Reader: conn, Writer: conn, MaxLineLength: 65536})
				}
			}()
		}
	}()
	return func() { cancel(); ln.Close(); _ = os.Remove(filepath.Join(dir, portFile)) }, nil
}

func Disable(dir string) error {
	err := os.Remove(filepath.Join(dir, keyFile))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Authenticate both ends with fresh nonces. A stale port or another local
// listener cannot collect the credential or impersonate the running overlay.
func handshake(c net.Conn, key []byte, server bool) error {
	c.SetDeadline(time.Now().Add(3 * time.Second))
	defer c.SetDeadline(time.Time{})
	nonce := make([]byte, keySize)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	peer := make([]byte, keySize)
	if server {
		if _, err := io.ReadFull(c, peer); err != nil {
			return err
		}
		if _, err := c.Write(nonce); err != nil {
			return err
		}
	} else {
		if _, err := c.Write(nonce); err != nil {
			return err
		}
		if _, err := io.ReadFull(c, peer); err != nil {
			return err
		}
	}
	clientNonce, serverNonce := nonce, peer
	if server {
		clientNonce, serverNonce = peer, nonce
	}
	proof := func(role string) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte(role))
		h.Write(clientNonce)
		h.Write(serverNonce)
		return h.Sum(nil)
	}
	check := func(role string) error {
		data := make([]byte, sha256.Size)
		if _, err := io.ReadFull(c, data); err != nil || !hmac.Equal(data, proof(role)) {
			return ErrUnavailable
		}
		return nil
	}
	if server {
		if _, err := c.Write(proof("server")); err != nil {
			return err
		}
		return check("client")
	}
	if err := check("server"); err != nil {
		return err
	}
	_, err := c.Write(proof("client"))
	return err
}

func Relay(dir string, in io.Reader, out io.Writer) error {
	key, err := readKey(dir)
	if err != nil || len(key) != keySize {
		return ErrUnavailable
	}
	data, err := os.ReadFile(filepath.Join(dir, portFile))
	if err != nil {
		return ErrUnavailable
	}
	port, err := strconv.ParseUint(string(data), 10, 16)
	if err != nil || port == 0 {
		return ErrUnavailable
	}
	c, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), 3*time.Second)
	if err != nil {
		return ErrUnavailable
	}
	defer c.Close()
	if err = handshake(c, key, false); err != nil {
		return ErrUnavailable
	}
	go func() { _, _ = io.Copy(c, in); _ = c.(*net.TCPConn).CloseWrite() }()
	_, err = io.Copy(out, c)
	return err
}
