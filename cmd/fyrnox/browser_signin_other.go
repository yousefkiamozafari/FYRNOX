//go:build !windows

package main

import (
	"errors"
	"os/exec"
)

func launchBrowserSignInProcess(apiPort int, state, signInURL, proxyAddr string) (*exec.Cmd, error) {
	return nil, errors.New("embedded browser sign-in is only supported on Windows")
}

func runBrowserSignInWindow(apiPort int, state, signInURL, proxyAddr string) {}
