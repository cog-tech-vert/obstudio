//go:build !windows

package main

import "syscall"

var platformAddrInUse error = syscall.EADDRINUSE
