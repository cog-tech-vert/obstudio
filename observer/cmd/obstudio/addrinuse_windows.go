//go:build windows

package main

import "golang.org/x/sys/windows"

// On Windows a bind collision surfaces as WSAEADDRINUSE (10048), not the
// invented syscall.EADDRINUSE, and syscall.Errno.Is does not map one to the
// other.
var platformAddrInUse error = windows.WSAEADDRINUSE
