// Command loop is a small service to copy when you write your own: one channel
// that plays a video from a web address on a loop, a status channel, and two
// operations that people and AI apps can call.
//
//	loop -config loop.json -local 127.0.0.1:8702 -network http://127.0.0.1:8700
//	loop -config loop.json -tailscale -network channel -state /state
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/listen"
	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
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

// Settings is this program's own part of the description file.
type Settings struct {
	Address     string `json:"address"`      // the first video
	IdleSeconds int    `json:"idle_seconds"` // offline after this long without viewers
}

const source = "loop" // the channels that show it name this source

func run(ctx context.Context, log *slog.Logger) error {
	file := flag.String("config", "", "service description")
	dir := flag.String("state", "state", "directory for keys, grants and what the loop remembers")
	local := flag.String("local", "", "loopback address, such as 127.0.0.1:8702")
	tailscale := flag.Bool("tailscale", false, "join the tailnet as a device with the service's name")
	entry := flag.String("network", "", "entry URL of the network root, or its device name with -tailscale")
	flag.Parse()

	cfg, err := load(*file, log)
	if err != nil {
		return err
	}
	if *tailscale == (*local != "") || *entry == "" {
		return errors.New("give -network, and either -tailscale or -local")
	}

	var site *listen.Site
	if *tailscale {
		site, err = listen.Tailscale(ctx, cfg.Name, *dir, log) // the device takes the service's name
	} else {
		site, err = listen.Local(*local)
	}
	if err != nil {
		return err
	}
	cfg.Network = *entry
	if *tailscale && !strings.Contains(*entry, "/") {
		cfg.Network = "https://" + *entry + "." + site.Suffix // a device name in the same tailnet
	}
	cfg.URL, cfg.Dir, cfg.HTTP, cfg.Log = site.URL, *dir, site.HTTP, log
	s, err := service.New(cfg.Config)
	if err != nil {
		return err
	}
	go s.Run(ctx) // registers, renews and keeps the feeds running
	return site.Serve(ctx, s.Handler(), log)
}

type description struct {
	service.Config
	Loop Settings `json:"loop"`
}

// load reads the description and adds what only code can give: the feed and
// the operations.
func load(file string, log *slog.Logger) (*description, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var cfg description
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields() // a misspelt field is an error, not a silent default
	if err := d.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if cfg.Loop.Address == "" || cfg.Loop.IdleSeconds < 1 {
		return nil, errors.New("loop needs an address and idle_seconds of at least 1")
	}
	video := ""
	for _, c := range cfg.Channels {
		if c.Source == source && c.Stream != protocol.Text {
			video = c.Path
		}
	}
	if video == "" {
		return nil, errors.New("no channel shows the loop")
	}
	l := NewLoop(source, cfg.Loop.Address, time.Duration(cfg.Loop.IdleSeconds)*time.Second, log)
	cfg.Feeds = map[string]media.Feed{source: l}
	cfg.Operations = []service.Operation{
		// The service checks the caller's right on the channel before each call.
		// Over MCP they become tools such as loop__now_playing.
		service.Own("now_playing", video, protocol.Read, true, "What the loop plays",
			func(context.Context, protocol.Empty) (Playing, error) { return l.Now(), nil }),
		service.Own("play_address", video, protocol.Write, false, "Play another video, from a web address, for everyone",
			func(ctx context.Context, in Playing) (Playing, error) {
				if !strings.HasPrefix(in.Address, "https://") && !strings.HasPrefix(in.Address, "http://") {
					return Playing{}, protocol.Errorf(protocol.InvalidRequest, "the address must start with http:// or https://")
				}
				p, err := l.Play(ctx, in.Address)
				if err != nil {
					return Playing{}, protocol.Errorf(protocol.InvalidRequest, "that address has no video that can be played")
				}
				return p, nil
			}),
	}
	return &cfg, nil
}
