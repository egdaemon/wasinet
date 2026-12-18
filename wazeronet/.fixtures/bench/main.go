// benchmark guest. dials an echo server and exercises it according to BENCH_MODE.
//
//	stream:   write BENCH_BYTES while concurrently reading them back.
//	pingpong: BENCH_ROUNDS single byte round trips.
//	idle:     hold a connection with a goroutine blocked in Read for BENCH_IDLE.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/egdaemon/wasinet/wasinet"
)

func main() {
	conn, err := wasinet.DialContext(context.Background(), "tcp", os.Getenv("DIAL_ADDR"))
	if err != nil {
		fmt.Println("dial failed:", err)
		os.Exit(1)
	}
	defer conn.Close()

	switch os.Getenv("BENCH_MODE") {
	case "stream":
		total, _ := strconv.Atoi(os.Getenv("BENCH_BYTES"))
		go func() {
			chunk := make([]byte, 32*1024)
			for sent := 0; sent < total; {
				n := min(len(chunk), total-sent)
				if _, err := conn.Write(chunk[:n]); err != nil {
					fmt.Println("write failed:", err)
					os.Exit(1)
				}
				sent += n
			}
		}()
		if _, err := io.CopyN(io.Discard, conn, int64(total)); err != nil {
			fmt.Println("read failed:", err)
			os.Exit(1)
		}
	case "pingpong":
		rounds, _ := strconv.Atoi(os.Getenv("BENCH_ROUNDS"))
		buf := make([]byte, 1)
		for range rounds {
			if _, err := conn.Write(buf); err != nil {
				fmt.Println("write failed:", err)
				os.Exit(1)
			}
			if _, err := io.ReadFull(conn, buf); err != nil {
				fmt.Println("read failed:", err)
				os.Exit(1)
			}
		}
	case "idle":
		d, _ := time.ParseDuration(os.Getenv("BENCH_IDLE"))
		go func() { _, _ = conn.Read(make([]byte, 1)) }()
		time.Sleep(d)
	default:
		fmt.Println("unknown BENCH_MODE")
		os.Exit(2)
	}
}
