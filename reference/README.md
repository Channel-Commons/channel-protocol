# Reference implementation

A network root, a service and a command-line client for the [unreleased draft](../spec/draft/README.md), revision `draft-2026-12-21.2`. Identification other than `key`, apps and `call_service` are not built yet. It exists to test the draft. It is not a product, and it has no license yet.

You need Go 1.27 or newer. Media also needs `ffmpeg` 6.0 or newer, and watching needs `ffplay`, which comes with it.

## Try the first exchange on one machine

```sh
cd reference
scripts/local.sh start
alias channel=.local/bin/channel
channel -home .local/homes/ana register -network http://127.0.0.1:8700 -id ana
channel -home .local/homes/ben register -network http://127.0.0.1:8700 -id ben
channel -home .local/homes/ana service register http://127.0.0.1:8701
```

The service names `ana` as its owner, so nobody else can register it. Wait two seconds for it to open. Run `listen` in one terminal and the rest in another.

```sh
channel -home .local/homes/ben find answers
channel -home .local/homes/ben listen helpdesk/answers
channel -home .local/homes/ben write helpdesk/questions "What is a channel?"
channel -home .local/homes/ana pull helpdesk/questions
channel -home .local/homes/ana publish helpdesk/answers "One kind of stream."
```

Add `-mcp` before a command to use MCP instead of REST. `scripts/local.sh stop` keeps all records. `scripts/local.sh reset` deletes them and the test identities.

## Test

```sh
go vet ./...
go test -race ./...
```

`tests` runs each [conformance case](../spec/conformance/README.md) over REST and over MCP. Test names carry the case numbers. The media cases play in real time and take about 30 seconds. `go test -short ./...` skips them.

## Run it on a Tailscale network

`deploy/compose.yaml` runs a network root and an example service, `cinema`, that plays films from a folder. Each container joins your tailnet as its own device with HTTPS, and nothing is published on the host. The tailnet needs MagicDNS and HTTPS certificates turned on. Certificates put both device names in public certificate logs.

Copy `deploy/` to a folder of your own first, and keep your names, accounts and files there. This repository holds only the example.

1. Put your films in a folder `videos` beside `compose.yaml`. The service can read everything in it.
2. Set `owner` in `cinema.json` to the identity you will register.
3. In `compose.yaml`, point the build `context` at this directory.
4. On the server, run `docker compose up -d --build` in your folder.
5. Run `docker compose logs` and open the Tailscale login link from each container.
6. When both logs show `serving`, continue on another device with your own tailnet name:

```sh
go build -o channel ./cmd/channel
./channel register -network https://channel.example.ts.net -id ana
./channel service register cinema
./channel call cinema list_videos
./channel call cinema play video="Big Buck Bunny" position=60
./channel watch cinema/film
```

Register the owner's identity as soon as the network is up. The first participant to claim an identifier gets it.

To stop, run `docker compose down`. Add `-v` to delete all identities, keys and grants, then remove the two devices from your tailnet. By default a device must sign in again after 180 days.

## Play files on request

A source with a `folder` is a player. It adds the operations `list_videos`, `player_status`, `play`, `pause`, `seek` and `stop` to the service.

- Every video is converted to 1280 by 720 at 30 frames a second, so viewers stay connected when the film changes. On a 12-thread desktop processor that takes a little over one core while the channel is live.
- The channel goes offline on `stop`, and after five minutes without viewers (`idle_seconds`). A viewer with access wakes it, except after `stop`. The position survives a restart.
- Files that start with a dot, links that lead out of the folder and files that ffmpeg cannot read are left out.

A source with an `input` always plays one file or URL. `channel describe SERVICE` lists what a service adds.

## Where things are

| Directory | Holds |
| --- | --- |
| `protocol` | Records, errors, keys, credentials, and operation inputs and results |
| `rpc` | One operation table served as REST and MCP |
| `network` | Registration, lookup, tokens and forwarding |
| `service` | Access, queues and broadcasts |
| `queue`, `media`, `store` | Queue rules, player, ffmpeg and MP4 fragments, saved state |
| `client`, `cmd` | Client library and programs |
| `listen` | Loopback and Tailscale listeners |

## Limits

- State is one JSON file for each process, rewritten on every change. That suits small tests only.
- There are no limits on requests, registrations or streams for each identity. Do not expose it to the internet.
- A lost key cannot be replaced. If a network root's state is deleted, its services refuse to use the new root until their state is deleted too.
- An `input` must have picture and sound. All channels are encoded as H.264 and AAC.
- If an `input` fails, it starts again from the beginning.
- A service can have one player, and it shows one video to everyone.
- Over MCP, `listen` returns all its items in one result, so a long call with large items can exceed a client's limit.
