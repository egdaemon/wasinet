package wazeronet_test

import (
	"context"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/egdaemon/wasinet/wasinet/testx"
	"github.com/egdaemon/wasinet/wasinet/wnetruntime"
	"github.com/egdaemon/wasinet/wazeronet"
	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// BenchmarkGuest measures guest tcp throughput, round trip latency and cpu cost.
// cpu is process wide (host + guest share the process): cpu-ms/op is user+sys time per iteration,
// cpu-pct is that time over wall time, 100 is one fully busy core.
func BenchmarkGuest(b *testing.B) {
	li, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(b, err)
	b.Cleanup(func() { li.Close() })

	go func() {
		for {
			c, err := li.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()

	ctx := context.Background()
	compiled := filepath.Join(b.TempDir(), "bench.wasm")
	require.NoError(b, compile(ctx, testx.Fixture("bench", "main.go"), compiled))

	wasm, err := os.ReadFile(compiled)
	require.NoError(b, err)

	cases := []struct {
		name  string
		env   map[string]string
		bytes int64
	}{
		{name: "stream", env: map[string]string{"BENCH_MODE": "stream", "BENCH_BYTES": strconv.Itoa(16 << 20)}, bytes: 2 * (16 << 20)},
		{name: "pingpong", env: map[string]string{"BENCH_MODE": "pingpong", "BENCH_ROUNDS": "500"}},
		{name: "idle", env: map[string]string{"BENCH_MODE": "idle", "BENCH_IDLE": "1s"}},
	}

	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			runtime := wazero.NewRuntime(ctx)
			defer runtime.Close(ctx)

			_, err := wasi_snapshot_preview1.NewBuilder(runtime).Instantiate(ctx)
			require.NoError(b, err)
			_, err = wazeronet.Module(runtime, wnetruntime.Unrestricted()).Instantiate(ctx)
			require.NoError(b, err)

			compiled, err := runtime.CompileModule(ctx, wasm)
			require.NoError(b, err)

			mcfg := wazero.NewModuleConfig().WithStderr(os.Stderr).WithStdout(os.Stdout).
				WithSysNanotime().WithSysWalltime().WithRandSource(rand.Reader).
				WithNanosleep(func(ns int64) { time.Sleep(time.Duration(ns)) }).
				WithEnv("DIAL_ADDR", li.Addr().String())
			for k, v := range c.env {
				mcfg = mcfg.WithEnv(k, v)
			}

			var before, after syscall.Rusage
			b.SetBytes(c.bytes)
			b.ResetTimer()
			require.NoError(b, syscall.Getrusage(syscall.RUSAGE_SELF, &before))
			start := time.Now()
			for range b.N {
				m, err := runtime.InstantiateModule(ctx, compiled, mcfg.WithName(""))
				require.NoError(b, err)
				require.NoError(b, m.Close(ctx))
			}
			wall := time.Since(start)
			require.NoError(b, syscall.Getrusage(syscall.RUSAGE_SELF, &after))
			b.StopTimer()

			cpu := time.Duration(after.Utime.Nano()-before.Utime.Nano()) + time.Duration(after.Stime.Nano()-before.Stime.Nano())
			b.ReportMetric(float64(cpu.Milliseconds())/float64(b.N), "cpu-ms/op")
			b.ReportMetric(100*float64(cpu)/float64(wall), "cpu-pct")
			if c.name == "pingpong" {
				b.ReportMetric(float64(wall.Microseconds())/float64(b.N*500), "us/rtt")
			}
		})
	}
}
