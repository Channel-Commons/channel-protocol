package main

import (
	"testing"

	"github.com/Channel-Commons/channel-protocol/reference/listen"
)

func TestFindNeedsLoginAndDevice(t *testing.T) {
	ana, ben := person{ID: "ana"}, person{ID: "ben", Local: true}
	ana.Tailscale.Login, ana.Tailscale.Devices = "ana@example.com", []string{"laptop", "nPHONE"}
	for peer, want := range map[listen.Peer]string{
		{Login: "ana@example.com", Device: "laptop"}:                      "ana",
		{Login: "Ana@example.com", Device: "laptop"}:                      "ana",
		{Login: "ana@example.com", Device: "server"}:                      "",
		{Login: "ana@example.com", Device: "renamed", Node: "nPHONE"}:     "ana",
		{Login: "ana@example.com", Device: "laptop.other-tailnet.ts.net"}: "",
		{Login: "cal@example.com", Device: "laptop"}:                      "",
		{Device: "laptop"}: "", // tagged, so nobody's
		{}:                 "",
		{Local: true}:      "ben",
	} {
		if got := find([]person{ana, ben}, peer); got != want {
			t.Errorf("%+v is %q, want %q", peer, got, want)
		}
	}
}
