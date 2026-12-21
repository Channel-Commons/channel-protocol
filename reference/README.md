# Reference implementation

A network root, a service and a command-line client for the [unreleased draft](../spec/draft/README.md). It exists to test the draft. It is not a product, and it has no license yet.

You need Go 1.27 or newer. Media also needs `ffmpeg`, and watching needs `ffplay`, which comes with it.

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

`tests` runs each [conformance case](../spec/conformance/README.md) over REST and over MCP. Test names carry the case numbers. The media cases play in real time and take about 25 seconds. `go test -short ./...` skips them.

## Run it on a Tailscale network

`deploy/compose.yaml` runs a network root and an example service, `jarvis`, that broadcasts a film from the Internet Archive. Each container joins your tailnet as its own device with HTTPS, and nothing is published on the host. The tailnet needs MagicDNS and HTTPS certificates turned on. Certificates put both device names in public certificate logs.

1. Set `owner` in `deploy/jarvis.json` to the identity you will register.
2. On the server, run `docker compose -f deploy/compose.yaml up -d --build`.
3. Run `docker compose -f deploy/compose.yaml logs` and open the Tailscale login link from each container.
4. When both logs show `serving`, continue on another device with your own tailnet name:

```sh
go build -o channel ./cmd/channel
./channel register -network https://channel.example.ts.net -id neal
./channel service register jarvis
./channel watch jarvis/video
```

Register the owner's identity as soon as the network is up. The first participant to claim an identifier gets it.

To stop, run `docker compose -f deploy/compose.yaml down`. Add `-v` to delete all identities, keys and grants, then remove the two devices from your tailnet. By default a device must sign in again after 180 days.

## Where things are

| Directory | Holds |
| --- | --- |
| `protocol` | Records, errors, keys, credentials, and operation inputs and results |
| `rpc` | One operation table served as REST and MCP |
| `network` | Registration, lookup, tokens and forwarding |
| `service` | Access, queues and broadcasts |
| `queue`, `media`, `store` | Queue rules, ffmpeg and MP4 fragments, saved state |
| `client`, `cmd` | Client library and programs |
| `listen` | Loopback and Tailscale listeners |

## Limits

- State is one JSON file for each process, rewritten on every change. That suits small tests only.
- There are no limits on requests, registrations or streams for each identity. Do not expose it to the internet.
- A lost key cannot be replaced. If a network root's state is deleted, its services refuse to use the new root until their state is deleted too.
- A media source must have picture and sound. All channels are encoded as H.264 and AAC.
- If a source fails, the film starts again from the beginning.
- Over MCP, `listen` returns all its items in one result, so a long call with large items can exceed a client's limit.
