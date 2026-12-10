//go:build !windows

package feedback

import "runtime"

// WindowsVersion names the system; the app is built for Windows only.
func WindowsVersion() string { return runtime.GOOS }
