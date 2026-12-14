//go:build !linux && !darwin && !windows

package otlp

import (
	"net"
	"syscall"
)

func setReuseSockopts(_, _ string, _ syscall.RawConn) error { return nil }

func listenWithoutReuseAddr(addr string) (net.Listener, error) {
	return net.Listen("tcp", addr)
}

var errAddrInUse error = syscall.EADDRINUSE
