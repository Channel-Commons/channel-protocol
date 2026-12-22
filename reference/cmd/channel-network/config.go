package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/Channel-Commons/channel-protocol/reference/listen"
	"github.com/Channel-Commons/channel-protocol/reference/network"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// config says who the network recognises. It names real accounts and devices,
// so keep the file out of any public repository.
type config struct {
	People []person `json:"people"`
	Apps   []string `json:"apps,omitempty"` // client identifiers of apps that may ask to sign in
	Keys   bool     `json:"keys,omitempty"` // whether anyone else may register an identity with a key
	// Views lists the services whose views AI apps are offered. A view's page
	// can have an app call that service's tools, with the person's rights.
	Views []string `json:"views,omitempty"`
}

type person struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Tailscale accepts connections from these devices while they are signed
	// in as this login. Every device must be listed, because a server that is
	// signed in as a person would otherwise act as them. A device is its name,
	// or its Tailscale node ID, which no other device can take over later.
	Tailscale struct {
		Login   string   `json:"login"`
		Devices []string `json:"devices"`
	} `json:"tailscale,omitzero"`
	// Local accepts every program on this machine. It only works with -local.
	Local bool `json:"local,omitempty"`
}

type whoFunc func(ctx context.Context, remote string) (listen.Peer, error)

func recognise(cfg *network.Config, path string, who whoFunc, tailscale bool) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var c config
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	locals := 0
	cfg.People, cfg.Closed = []protocol.Identity{}, !c.Keys
	for _, p := range c.People {
		cfg.People = append(cfg.People, protocol.Identity{ID: p.ID, DisplayName: p.Name})
		if p.Local {
			locals++
		}
		if p.Local && tailscale || !p.Local && (p.Tailscale.Login == "" || len(p.Tailscale.Devices) == 0) {
			return fmt.Errorf("%s: %s needs a Tailscale login and a list of devices", path, p.ID)
		}
	}
	if locals > 1 {
		return errors.New("only one person can be local")
	}
	cfg.Apps, cfg.Views = c.Apps, c.Views
	cfg.Identify = func(ctx context.Context, remote string) (string, error) {
		peer, err := who(ctx, remote)
		if err != nil {
			return "", err
		}
		return find(c.People, peer), nil
	}
	return nil
}

func find(people []person, peer listen.Peer) string {
	for _, p := range people {
		if peer.Local && p.Local || !peer.Local && peer.Login != "" && strings.EqualFold(peer.Login, p.Tailscale.Login) &&
			(slices.Contains(p.Tailscale.Devices, peer.Device) || slices.Contains(p.Tailscale.Devices, peer.Node)) {
			return p.ID
		}
	}
	return ""
}
