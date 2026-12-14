//go:build windows

package otlp

import (
	"net"
	"syscall"

	"golang.org/x/sys/windows"
)

func setReuseSockopts(_, _ string, c syscall.RawConn) error {
	var sockErr error
	err := c.Control(func(fd uintptr) {
		sockErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	})
	if err != nil {
		return err
	}
	return sockErr
}

func listenWithoutReuseAddr(addr string) (net.Listener, error) {
	return net.Listen("tcp", addr)
}

var errAddrInUse error = windows.WSAEADDRINUSE
