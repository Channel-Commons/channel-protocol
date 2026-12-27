// Command channel-testbed runs networks for the cases in tests, on this
// machine. Anyone who can reach its address controls them.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Channel-Commons/channel-protocol/reference/listen"
	"github.com/Channel-Commons/channel-protocol/reference/testbed"
)

func main() {
	local := flag.String("local", "127.0.0.1:8790", "loopback address for the tests")
	copies := flag.Int("copies", 1, "copies of each root and service, which answer in turn")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *local, *copies, log); err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, local string, copies int, log *slog.Logger) error {
	dir, err := os.MkdirTemp("", "channel-testbed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	site, err := listen.Local(local)
	if err != nil {
		return err
	}
	bed := testbed.New(testbed.Config{Open: testbed.Loopback, Store: testbed.Memories(), Copies: copies, Log: slog.New(slog.DiscardHandler),
		Dir: func(name string) string { return filepath.Join(dir, name) }})
	return site.Serve(ctx, bed.Handler(), log)
}
