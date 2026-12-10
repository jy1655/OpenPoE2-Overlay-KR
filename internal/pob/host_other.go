//go:build !windows

package pob

import "errors"

type host struct{}

func newHost() (*host, error) { return nil, errors.New("PoB comparison requires Windows") }
func (*host) close()          {}
func (*host) invoke(string, ...string) (string, error) {
	return "", errors.New("PoB comparison requires Windows")
}
