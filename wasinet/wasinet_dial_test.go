package wasinet_test

import (
	"context"
	"net"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/egdaemon/wasinet/wasinet"
	"github.com/egdaemon/wasinet/wasinet/testx"
	"github.com/stretchr/testify/require"
)

func checkDial(ctx context.Context, t testing.TB, li addrconn) {
	conn, err := wasinet.DialContext(ctx, li.Addr().Network(), li.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})
}

func checkDialErr(ctx context.Context, t testing.TB, li addrconn, expected *net.OpError) {
	actual := new(net.OpError)
	conn, err := wasinet.DialContext(ctx, li.Addr().Network(), li.Addr().String())
	require.ErrorAs(t, err, &actual)

	require.Equal(t, expected.Net, actual.Net)
	require.Equal(t, expected.Op, actual.Op)
	// require.Equal(t, expected.Source, actual.Source)
	// require.Equal(t, expected.Addr, actual.Addr)
	require.Equal(t, expected.Err, actual.Err)
	t.Cleanup(func() {
		if conn != nil {
			require.NoError(t, conn.Close())
		}
	})
}

func TestDialTCPIPv4(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()
	checkDial(ctx, t, listenstream(t, "tcp", ":0"))
}

func TestDialTCP4IPv4(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()
	checkDial(ctx, t, listenstream(t, "tcp4", ":0"))
}

func TestDialTCPIPv6(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()
	checkDial(ctx, t, listenstream(t, "tcp", "[::]:0"))
}

func TestDialTCP6IPv6(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()
	checkDial(ctx, t, listenstream(t, "tcp6", "[::]:0"))
}

func TestDialUDPIPv4(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()
	checkDial(ctx, t, listenudp(t, "udp", ":0"))
}

func TestDialUDP4IPv4(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()
	checkDial(ctx, t, listenudp(t, "udp4", ":0"))
}

func TestDialUDPIPv6(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()
	checkDial(ctx, t, listenudp(t, "udp", "[::]:0"))
}

func TestDialUnix(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()
	checkDial(ctx, t, listenstream(t, "unix", filepath.Join(t.TempDir(), "socket")))
}

func TestDialerFallbackDelay(t *testing.T) {
	li := listenstream(t, "tcp4", "127.0.0.1:0")

	t.Run("positive delay", func(t *testing.T) {
		ctx, done := testx.WithDeadline(t)
		defer done()

		conn, err := (&wasinet.Dialer{FallbackDelay: 300 * time.Millisecond}).DialContext(ctx, "tcp", li.Addr().String())
		require.NoError(t, err)
		require.NoError(t, conn.Close())
	})

	t.Run("negative delay dials serially", func(t *testing.T) {
		ctx, done := testx.WithDeadline(t)
		defer done()

		conn, err := (&wasinet.Dialer{FallbackDelay: -1}).DialContext(ctx, "tcp", li.Addr().String())
		require.NoError(t, err)
		require.NoError(t, conn.Close())
	})

	t.Run("cancelled context fails", func(t *testing.T) {
		ctx, done := testx.WithDeadline(t)
		defer done()

		ctx, cancel := context.WithCancel(ctx)
		cancel()

		_, err := (&wasinet.Dialer{FallbackDelay: 300 * time.Millisecond}).DialContext(ctx, "tcp", li.Addr().String())
		require.Error(t, err)
	})
}

func TestDialTCPNoService(t *testing.T) {
	ctx, done := testx.WithDeadline(t)
	defer done()

	l, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	require.NoError(t, l.Close())
	// close tcp 0.0.0.0:45767: use of closed network connection
	checkDialErr(ctx, t, l, &net.OpError{Op: "dial", Net: "tcp", Addr: l.Addr(), Err: syscall.ECONNREFUSED})
}
