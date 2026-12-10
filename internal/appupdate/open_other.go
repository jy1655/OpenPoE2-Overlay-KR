//go:build !windows

package appupdate

import "os"

// Installation is only enabled on Windows.
func openStaged(path string) (*os.File, error) { return os.Open(path) }
