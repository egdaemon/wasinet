//go:build !wasip1

package wasipoll_test

import (
	"testing"
	"time"

	"github.com/egdaemon/wasinet/wasinet/wasipoll"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestPollerArm(t *testing.T) {
	socketpair := func(t *testing.T) (int, int) {
		fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_NONBLOCK, 0)
		require.NoError(t, err)
		t.Cleanup(func() { unix.Close(fds[0]); unix.Close(fds[1]) })
		return fds[0], fds[1]
	}

	t.Run("ready now arms nothing", func(t *testing.T) {
		a, _ := socketpair(t)
		p := wasipoll.New()
		defer p.Close()

		ready, err := p.Arm(time.Minute, a, wasipoll.Write, 1)
		require.NoError(t, err)
		require.True(t, ready)
		require.Empty(t, p.Drain(10))
	})

	t.Run("no timeout only checks", func(t *testing.T) {
		a, _ := socketpair(t)
		p := wasipoll.New()
		defer p.Close()

		ready, err := p.Arm(0, a, wasipoll.Read, 1)
		require.NoError(t, err)
		require.False(t, ready)
		time.Sleep(20 * time.Millisecond)
		require.Empty(t, p.Drain(10))
	})

	t.Run("queues the handle once the fd is readable", func(t *testing.T) {
		a, b := socketpair(t)
		p := wasipoll.New()
		defer p.Close()

		ready, err := p.Arm(time.Minute, a, wasipoll.Read, 7)
		require.NoError(t, err)
		require.False(t, ready)

		_, err = unix.Write(b, []byte{1})
		require.NoError(t, err)
		require.Eventually(t, func() bool { return len(p.Drain(10)) == 1 }, time.Second, time.Millisecond)

		time.Sleep(20 * time.Millisecond)
		require.Empty(t, p.Drain(10), "a watch ends exactly once")
	})

	t.Run("queues the handle when the timeout expires", func(t *testing.T) {
		a, _ := socketpair(t)
		p := wasipoll.New()
		defer p.Close()

		start := time.Now()
		ready, err := p.Arm(50*time.Millisecond, a, wasipoll.Read, 7)
		require.NoError(t, err)
		require.False(t, ready)

		var got []wasipoll.Handle
		require.Eventually(t, func() bool { got = append(got, p.Drain(10)...); return len(got) == 1 }, time.Second, time.Millisecond)
		require.Equal(t, wasipoll.Handle(7), got[0])
		require.GreaterOrEqual(t, time.Since(start), 50*time.Millisecond)
	})

	t.Run("closed ends the watches on that fd only", func(t *testing.T) {
		a, _ := socketpair(t)
		c, _ := socketpair(t)
		p := wasipoll.New()
		defer p.Close()

		_, err := p.Arm(time.Minute, a, wasipoll.Read, 1)
		require.NoError(t, err)
		_, err = p.Arm(time.Minute, c, wasipoll.Read, 2)
		require.NoError(t, err)

		p.Closed(a)
		require.Equal(t, []wasipoll.Handle{1}, p.Drain(10))
	})

	t.Run("close ends every watch and refuses more", func(t *testing.T) {
		a, _ := socketpair(t)
		p := wasipoll.New()

		_, err := p.Arm(time.Minute, a, wasipoll.Read, 1)
		require.NoError(t, err)

		p.Close()
		require.Equal(t, []wasipoll.Handle{1}, p.Drain(10))

		_, err = p.Arm(time.Minute, a, wasipoll.Read, 2)
		require.Error(t, err)
	})

	t.Run("a closed fd is an error", func(t *testing.T) {
		a, _ := socketpair(t)
		p := wasipoll.New()
		defer p.Close()

		fd, err := unix.Dup(a)
		require.NoError(t, err)
		require.NoError(t, unix.Close(fd))

		_, err = p.Arm(time.Minute, fd, wasipoll.Read, 1)
		require.ErrorIs(t, err, unix.EBADF)
	})
}
