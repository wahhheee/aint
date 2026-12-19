//go:build !windows

package app

import "os/exec"

func configureWorker(*exec.Cmd) {}
