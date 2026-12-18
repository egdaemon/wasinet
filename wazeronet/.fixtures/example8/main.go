// regression: a goroutine blocked reading an idle connection must not stop other dials from completing.
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/egdaemon/wasinet/wasinet"
	"github.com/egdaemon/wasinet/wasinet/wasipoll"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Println("usage: <idle address> <dial address>")
		os.Exit(2)
	}

	// several readers, so more than one waiter wakes in the same tick.
	var idles []net.Conn
	for range 4 {
		idle, err := wasinet.DialContext(context.Background(), "tcp", os.Args[1])
		if err != nil {
			fmt.Println("dial idle failed:", err)
			os.Exit(2)
		}
		defer idle.Close()
		idles = append(idles, idle)
	}

	for _, idle := range idles {
		go func() {
			// blocks until the host closes the connection.
			_, _ = idle.Read(make([]byte, 1))
		}()
	}

	time.Sleep(50 * time.Millisecond) // let the reader block

	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()

	start := time.Now()
	conn, err := wasinet.DialContext(ctx, "tcp", os.Args[2])
	elapsed := time.Since(start)
	if err != nil {
		fmt.Println("dial failed after", elapsed, ":", err)
		os.Exit(1)
	}
	defer conn.Close()

	if elapsed > time.Second {
		fmt.Println("dial took", elapsed, "while another goroutine was blocked reading")
		os.Exit(1)
	}

	// the readers' waits expire together, the host then hands the guest several handles at once.
	time.Sleep(3 * wasipoll.Frequency)

	fmt.Println("dial took", elapsed)
}
