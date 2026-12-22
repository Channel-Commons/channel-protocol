# Write a service

A service is a description file, and sometimes a Go program of your own. Many services need only the file. When the built-in kinds are not enough, write a program on top of the reference packages, in its own folder, and run it in Docker like any other.

## First decide: file or program

| You want | Use |
| --- | --- |
| Questions in, answers out, messages between people or programs | A description only, with queue and broadcast channels. See [`examples/helpdesk.json`](../examples/helpdesk.json) |
| Films from a folder, with play, pause and seek | A description with a `folder` source. See [`deploy/cinema.json`](../deploy/cinema.json) |
| One file or address, played once or on a loop | A description with an `input` source |
| Anything else: your own playlist, a queue of videos, a camera, operations of your own | A program. Start from [`examples/loop`](../examples/loop/main.go) |

## The description

Every service has one. The program reads it with `-config`.

| Field | Meaning |
| --- | --- |
| `name` | The service's name, and its Tailscale device's. Lower case, digits and hyphens |
| `description` | One sentence that search shows |
| `owner` | Your identity from `network.json`. Only the owner can register the service and let people in |
| `channels` | What people open. Each has the fields below |
| `sources` | Built-in media: `folder` and `idle_seconds`, or `input` and `loop` |

Each channel has:

| Field | Values |
| --- | --- |
| `name`, `description` | What people see |
| `path` | Such as `/video`. Unique within the service |
| `delivery` | `broadcast`: everyone gets the same, live. `queue`: items wait until someone pulls them |
| `stream` | `text`, `audio`, `video` or `audiovideo` |
| `queue_mode` | Queues only: `remove` when pulled, or `retain` |
| `source` | The source or feed that sends on this channel |
| `on_wake` | Media only: where a viewer comes in after a break. `resume`, `skip_ahead` or `restart` |
| `access` | `read` and `write`, each `open` (anyone), `ask` (the owner decides) or `closed` (the owner only) |

A text channel that names the same source as a media channel carries its status as JSON, for apps. Apps watch it to follow changes at once.

## A program of your own

[`examples/loop`](../examples/loop/main.go) is a complete service in about 250 lines: one video from a web address on a loop, a status channel, and two operations, `now_playing` and `play_address`. Copy it as a start.

| File | What to change |
| --- | --- |
| `main.go` | Flags and start-up, which stay the same, and `load`, which adds your feed and operations to the description |
| `loop.go` | The program that decides what is shown. Replace it with yours |
| `loop.json` | The description, with a section of your own (`loop`) for the program's settings |
| `loop_test.go` | Tests that play real video made by ffmpeg |

### The parts you write

- **A `media.Program`**, which decides what is on. `Open` prepares the first picture when someone starts watching. `Next` returns the next picture and sound, 30 times a second, and must never wait. `Close` is called when nobody has watched for `idle_seconds`. `Wakes` says whether a viewer may start it.
- **A `media.Stage`** from `media.NewStage`, which turns the program into a feed: it encodes H.264 and AAC at 1280 by 720, and stops when nobody watches. Pass it in `Config.Feeds` under the name that channels give as `source`.
- **`Report` and `Restore`**, optional. With them the service announces your status on the text channel and keeps your memory across restarts. Call `Announce` after each change.
- **Its own queues,** optional. `Take` waits for the next item on one of the service's text queues and consumes it, as the owner would. `Put` adds text to one, with the service's name as writer. A service that answers questions takes them from one queue and puts its answers on another.
- **Operations** from `service.Own`, in `Config.Operations`. Each names a channel and the right it needs there, `read` or `write`. The service checks the caller first, so your code only runs for people who may. Over MCP each becomes a tool named `SERVICE__OPERATION`, and the `jsonschema` tags on your input fields become its help.

`media.Examine` and `media.Decode` read a video at a web address. `media.OpenLibrary` reads a folder. Both convert any video to the stage's format, so changing video never interrupts a viewer.

### Its own folder

Keep your service outside this repository, next to a checkout of it:

```text
channel-protocol/          a checkout of this repository
my-service/
  go.mod
  main.go  loop.go  loop_test.go
  loop.json
  Dockerfile  .dockerignore
  compose.yaml
```

`go.mod` points at the checkout:

```text
module example.com/my-service

go 1.27.4

require github.com/Channel-Commons/channel-protocol/reference v0.0.0

replace github.com/Channel-Commons/channel-protocol/reference => ../channel-protocol/reference
```

Run `go mod tidy` once. Then `go test ./...` and `go build` work as usual.

### Build it in Docker

`Dockerfile`:

```dockerfile
# docker compose passes the checkout of the reference as a second context.
FROM golang:1.27.4-bookworm AS build
WORKDIR /src/service
COPY --from=reference . /src/channel-protocol/reference
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/service . && mkdir -p /out/state

FROM alpine:3.23
RUN apk add --no-cache ca-certificates ffmpeg && adduser -D -u 10001 channel
COPY --from=build /out/service /usr/local/bin/service
COPY --from=build --chown=channel:channel /out/state /state
USER channel
VOLUME /state
```

`.dockerignore`, so the state and videos stay out of the image:

```text
*
!go.mod
!go.sum
!*.go
```

`compose.yaml`:

```yaml
name: my-service

services:
  loop:
    build: {context: ., additional_contexts: {reference: ../channel-protocol/reference}}
    image: my-service:local
    command: [service, -tailscale, -config, /etc/channel/loop.json, -network, channel, -state, /state]
    volumes: ["state:/state", "./loop.json:/etc/channel/loop.json:ro"]
    restart: unless-stopped
    init: true
    read_only: true
    tmpfs: [/tmp]
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    mem_limit: 1g
    cpus: 2
    logging:
      driver: json-file
      options: {max-size: 10m, max-file: "3"}

volumes:
  state:
```

To run it in the same Compose project as your network instead, add the entry to that `compose.yaml` and adjust the paths. Either way, start it, approve its device and register it, as [Run services in Docker](docker.md) shows.

## Try it on one machine first

You do not need Tailscale or Docker to try a service. Run a network that trusts this machine, then your service beside it:

```sh
cd channel-protocol/reference
go build -o .local/bin/ ./cmd/channel ./cmd/channel-network ./examples/loop
echo '{"people": [{"id": "ana", "local": true}]}' > .local/people.json
.local/bin/channel-network -local 127.0.0.1:8700 -config .local/people.json -state .local/try/network &
.local/bin/loop -config examples/loop/loop.json -local 127.0.0.1:8702 -network http://127.0.0.1:8700 -state .local/try/loop &
sleep 3   # until the service has reached the network
alias channel=".local/bin/channel -home .local/try/ana"
channel join -network http://127.0.0.1:8700
channel service register http://127.0.0.1:8702
sleep 3   # the service notices within two seconds
channel call loop now_playing
channel watch loop/video
```

`.local/try` holds everything this makes. Stop both programs with `kill %1 %2` and delete it to start again. A video from Archive.org can take more than ten seconds to start. `watch` keeps trying until it does.

## Before you share it

- Run your tests with `-race`. Play real video in them: ffmpeg's `testsrc2` and `sine` make clips in a second.
- Check what an operation does with a bad input. Return `protocol.Errorf(protocol.InvalidRequest, …)` with a sentence the caller can act on.
- Remember that controls act for everyone watching. Give `write` only to people who may change what others see.
- An operation that fetches an address the caller gave reaches whatever that address names, inside your tailnet too. Check addresses if callers are not people you trust.
- Watch it for a while with `docker stats`. A live video channel uses about one core; an idle one, almost nothing.

Next: [Connect AI apps](ai-apps.md).
