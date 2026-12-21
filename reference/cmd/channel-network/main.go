// Command channel-network runs a network root.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/listen"
	"github.com/Channel-Commons/channel-protocol/reference/network"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	dir := flag.String("state", "state/network", "directory for keys and records")
	local := flag.String("local", "", "loopback address, such as 127.0.0.1:8700")
	hostname := flag.String("tailscale", "", "Tailscale device name, such as channel")
	name := flag.String("name", "local.test", "network name when using -local")
	people := flag.String("config", "", "JSON file that says who the network recognises and which apps may ask to sign in")
	stale := flag.Duration("stale", 90*time.Second, "time without a heartbeat before a service is stale")
	flag.Parse()

	cfg := network.Config{Name: *name, Dir: *dir, StaleAfter: *stale, Log: log}
	var site *listen.Site
	var err error
	if *hostname != "" {
		site, err = listen.Tailscale(ctx, *hostname, *dir, log)
	} else {
		cfg.AllowURL = true
		site, err = listen.Local(*local)
	}
	if err != nil {
		return err
	}
	if *hostname != "" {
		// Tailscale cannot serve the bare tailnet domain, so the root has its own name.
		cfg.Name, cfg.Address = site.Suffix, site.Address
	}
	cfg.URL, cfg.HTTP = site.URL, site.HTTP
	if *people != "" {
		if err := recognise(&cfg, *people, site.Who, *hostname != ""); err != nil {
			return err
		}
	}
	n, err := network.New(cfg)
	if err != nil {
		return err
	}
	return site.Serve(ctx, n.Handler(), log)
}
