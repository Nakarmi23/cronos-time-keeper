//go:build !windows

package main

import (
	"os"
	"syscall"
)

// relaunch replaces this process with the binary at exe, run with the same
// arguments in the same terminal, telling it it was updated to tag.
func relaunch(exe, tag string) error {
	return syscall.Exec(exe, os.Args, append(os.Environ(), updatedToEnv+"="+tag))
}
