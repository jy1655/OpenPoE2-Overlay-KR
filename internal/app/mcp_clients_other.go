//go:build !windows

package app

import "os/exec"

func hideClientConsole(*exec.Cmd) {}
