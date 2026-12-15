//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
)

// relaunch runs the binary at exe in this console with the same arguments,
// telling it it was updated to tag, and exits with its exit code once it
// exits. Windows has no exec, so this process waits meanwhile.
func relaunch(exe, tag string) error {
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), updatedToEnv+"="+tag)
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.ExitCode())
	}
	if err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
