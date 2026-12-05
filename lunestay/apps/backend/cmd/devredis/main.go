// Command devredis runs an in-memory Redis-compatible server for local
// development and end-to-end tests on machines without Docker.
//
// It is never used in production: the real service talks to REDIS_URL.
// Everything it holds is lost when it exits.
//
//	go run ./cmd/devredis -addr 127.0.0.1:6379
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/alicebob/miniredis/v2"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:6379", "address to listen on")
	flag.Parse()

	server := miniredis.NewMiniRedis()
	if err := server.StartAddr(*addr); err != nil {
		fmt.Fprintln(os.Stderr, "devredis:", err)
		os.Exit(1)
	}
	defer server.Close()

	log.Printf("devredis listening on %s", server.Addr())

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Print("devredis stopped")
}
