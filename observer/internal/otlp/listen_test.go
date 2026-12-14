package otlp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/signalfx/obstudio/observer/internal/store"
)

func startListenTestConnTracker(t *testing.T, grpcAddr, httpAddr string) *ConnTracker {
	t.Helper()
	ct, err := StartConnTracker(store.New(), grpcAddr, httpAddr, "127.0.0.1:1", nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("StartConnTracker(%s, %s): %v", grpcAddr, httpAddr, err)
	}
	return ct
}

func listenWithReuse(addr string) (net.Listener, error) {
	return (&net.ListenConfig{Control: setReuseSockopts}).Listen(context.Background(), "tcp", addr)
}

func requireBindFails(t *testing.T, what string, ln net.Listener, err error, wantAddrInUse bool) {
	t.Helper()
	if err == nil {
		ln.Close()
		t.Fatalf("%s: bind succeeded while obstudio holds the OTLP port", what)
	}
	if wantAddrInUse && !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("%s: got %v, want EADDRINUSE", what, err)
	}
	t.Logf("%s: refused as expected: %v", what, err)
}

func TestOTLPListenersAreNotShared(t *testing.T) {
	ct := startListenTestConnTracker(t, "127.0.0.1:0", "127.0.0.1:0")
	defer ct.Shutdown()

	for name, addr := range map[string]string{"gRPC": ct.grpcLn.Addr().String(), "HTTP": ct.httpLn.Addr().String()} {
		t.Run(name, func(t *testing.T) {
			ln, err := net.Listen("tcp", addr)
			requireBindFails(t, "default bind on "+addr, ln, err, true)

			// Windows reports WSAEACCES rather than WSAEADDRINUSE for an
			// SO_REUSEADDR bind over a default socket.
			ln, err = listenWithReuse(addr)
			requireBindFails(t, "SO_REUSEADDR/SO_REUSEPORT bind on "+addr, ln, err, runtime.GOOS != "windows")

			_, port, _ := net.SplitHostPort(addr)
			for _, wildcard := range []string{net.JoinHostPort("0.0.0.0", port), net.JoinHostPort("::", port)} {
				ln, err := listenWithReuse(wildcard)
				if runtime.GOOS == "linux" {
					requireBindFails(t, "wildcard bind on "+wildcard, ln, err, true)
					continue
				}
				// macOS and Windows let a wildcard socket coexist with a
				// specific loopback bind; it receives only non-loopback
				// traffic, and no option on obstudio's socket prevents it.
				if err == nil {
					ln.Close()
				}
				t.Logf("wildcard bind on %s (%s): err=%v", wildcard, runtime.GOOS, err)
			}
		})
	}
}

func TestOTLPListenersRebindImmediatelyAfterServerClosedConnections(t *testing.T) {
	ct := startListenTestConnTracker(t, "127.0.0.1:0", "127.0.0.1:0")
	grpcAddr, httpAddr := ct.grpcLn.Addr().String(), ct.httpLn.Addr().String()

	transport := &http.Transport{}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + httpAddr + "/")
	if err != nil {
		ct.Shutdown()
		t.Fatalf("GET OTLP/HTTP: %v", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	// Shutdown closes the idle keep-alive connection from the server side, so
	// the accepted socket lingers in FIN_WAIT/TIME_WAIT after the client closes.
	ct.Shutdown()
	transport.CloseIdleConnections()

	if runtime.GOOS == "linux" {
		ln, err := listenWithoutReuseAddr(httpAddr)
		if err == nil {
			ln.Close()
			t.Fatalf("bind without SO_REUSEADDR on %s succeeded; the server-closed connection did not linger, so this test proves nothing", httpAddr)
		}
		t.Logf("bind without SO_REUSEADDR on %s refused while the old connection lingers: %v", httpAddr, err)
	}

	restarted := startListenTestConnTracker(t, grpcAddr, httpAddr)
	restarted.Shutdown()
}
