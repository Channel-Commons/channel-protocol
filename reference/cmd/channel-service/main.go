// Command channel-service runs a service described by a JSON file.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Channel-Commons/channel-protocol/reference/listen"
	"github.com/Channel-Commons/channel-protocol/reference/service"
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
	file := flag.String("config", "", "service description")
	dir := flag.String("state", "state/service", "directory for keys, grants and queues")
	local := flag.String("local", "", "loopback address, such as 127.0.0.1:8701")
	tailscale := flag.Bool("tailscale", false, "join the tailnet as a device with the service's name")
	entry := flag.String("network", "", "entry URL of the network root, or its device name with -tailscale")
	flag.Parse()

	raw, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	var cfg service.Config
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&cfg); err != nil {
		return fmt.Errorf("%s: %w", *file, err)
	}
	var site *listen.Site
	if *tailscale {
		site, err = listen.Tailscale(ctx, cfg.Name, *dir, log)
	} else {
		site, err = listen.Local(*local)
	}
	if err != nil {
		return err
	}
	cfg.Network = *entry
	if *tailscale && !strings.Contains(*entry, "/") {
		cfg.Network = "https://" + *entry + "." + site.Suffix
	}
	cfg.URL, cfg.Dir, cfg.HTTP, cfg.Log = site.URL, *dir, site.HTTP, log
	s, err := service.New(cfg)
	if err != nil {
		return err
	}
	go s.Run(ctx)
	return site.Serve(ctx, s.Handler(), log)
}
