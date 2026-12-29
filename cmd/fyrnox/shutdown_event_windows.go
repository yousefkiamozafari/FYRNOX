//go:build windows

package main

import (
	"syscall"

	"golang.org/x/sys/windows"
)

const gracefulShutdownEventName = `Local\FYRNOX_GracefulShutdown`

// watchGracefulShutdownEvent listens on a named Win32 event so the installer
// can trigger a clean shutdown (tearing down proxy, TUN, and WFP) before upgrading.
func watchGracefulShutdownEvent(onShutdown func(reason string)) func() {
	namePtr, err := syscall.UTF16PtrFromString(gracefulShutdownEventName)
	if err != nil {
		return func() {}
	}
	evt, err := windows.CreateEvent(nil, 1, 0, namePtr)
	if err != nil || evt == 0 {
		LogWarn("Could not create graceful shutdown event: %v", err)
		return func() {}
	}

	go func() {
		defer windows.CloseHandle(evt)
		res, _ := windows.WaitForSingleObject(evt, windows.INFINITE)
		if res == windows.WAIT_OBJECT_0 {
			onShutdown("installer upgrade")
		}
	}()

	return func() {
		_ = windows.SetEvent(evt)
	}
}
