# Reference implementation

A network root, a service and a command-line client for the [unreleased draft](../spec/draft/README.md), revision `draft-2026-12-21.3`. It also works with programs that use revision `.2`. It exists to test the draft. It is not a product, and it has no license yet.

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
go test -race -count=1 ./...
```

`tests` runs each [conformance case](../spec/conformance/README.md) over REST and over MCP. Test names carry the case numbers. `TestDraftNamesEveryField` fails when an operation has a field that [the draft](../spec/draft/messages.md) does not name, or the other way round. `-count=1` is there because Go does not notice a change in the draft. The media cases play in real time and take about 30 seconds. `go test -short ./...` skips them.

## Run it on a Tailscale network

`deploy/compose.yaml` runs a network root and an example service, `cinema`, that plays films from a folder. Each container joins your tailnet as its own device with HTTPS, and nothing is published on the host. The tailnet needs MagicDNS and HTTPS certificates turned on. Certificates put both device names in public certificate logs.

Copy `deploy/` to a folder of your own first, and keep your names, accounts and files there. This repository holds only the example.

1. Put your films in a folder `videos` beside `compose.yaml`. The service can read everything in it.
2. Set `owner` in `cinema.json` to the identity you will register.
3. In `network.json`, set your login and devices, or remove `-config` from `compose.yaml` to use keys only.
4. In `compose.yaml`, point the build `context` at this directory.
5. On the server, run `docker compose up -d --build` in your folder.
6. Run `docker compose logs` and open the Tailscale login link from each container.
7. When both logs show `serving`, continue on another device with your own tailnet name:

```sh
go build -o channel ./cmd/channel
./channel join -network https://channel.example.ts.net
./channel service register cinema
./channel call cinema list_videos
./channel call cinema play video="Big Buck Bunny" position=60
./channel watch cinema/film
```

With keys only, use `register -id ana` instead of `join`, as soon as the network is up. The first participant to claim an identifier gets it.

To stop, run `docker compose down`. Add `-v` to delete all identities, keys and grants, then remove the two devices from your tailnet. By default a device must sign in again after 180 days.

## Play files on request

A source with a `folder` is a player. It adds the operations `list_videos`, `player_status`, `play`, `pause`, `seek` and `stop` to the service.

- Every video is converted to 1280 by 720 at 30 frames a second, so viewers stay connected when the film changes. On a 12-thread desktop processor that takes a little over one core while the channel is live.
- The channel goes offline on `stop`, and after five minutes without viewers (`idle_seconds`). A viewer with access wakes it, except after `stop`. The position survives a restart, so the channel can say `"on_wake": "resume"`, as `deploy/cinema.json` does. A player refuses any other value.
- Files that start with a dot, links that lead out of the folder and files that ffmpeg cannot read are left out.

### Add a feed of your own

A Go program that imports `service` can supply a feed and operations that this repository doesn't have, such as a playlist or a camera.

- Write a `media.Program`, which returns the next picture and sound when asked. `media.NewStage` turns it into a feed: it encodes, stops when nobody has watched for a while, and calls `Open` again when a viewer returns. `Open` decides where that viewer comes in. Say which it is with `on_wake` on the channel. The service cannot check this for you.
- `media.OpenLibrary` lists and decodes the videos of a folder. `media.Examine` and `media.Decode` do the same for a video at a web address.
- Pass the feed in `Config.Feeds` and name it as a channel's `source`. A feed that is a `media.Reporter` also has its changes announced and its memory kept.
- Pass operations from `service.Own` in `Config.Operations`. The service checks the caller's right on the channel first.

`tests/feeds_test.go` has two complete small examples.

A source with an `input` always plays one file or URL. `channel describe SERVICE` lists what a service adds.

## Let the network recognise people

By default, everyone needs a key. With `-config`, the network also recognises people from their Tailscale device, and AI apps can sign in. See [`deploy/network.json`](deploy/network.json).

- `login` is a Tailscale account and `devices` are names in your tailnet. List only devices whose programs may act as that person. A server signed in with the same account must not be on the list. A name can pass to another of your devices when it becomes free, so prefer the device's node ID, which `tailscale status --json` shows as `ID`.
- Nobody else can register an identity with a key, unless you add `"keys": true`. Services keep using their keys.
- Remove a person or an app from the file and restart to sign their apps out.
- `apps` holds the identifiers of apps that may ask to sign in. Each is the URL of the app's own description, and the network reads no other. The example lists Claude Code and Codex.
- On a listed device, `channel join -network URL` is enough. No key is stored.

To connect an AI app that runs on a listed device:

```sh
claude mcp add --transport http --scope user channel https://channel.example.ts.net/mcp
codex mcp add channel --url https://channel.example.ts.net/mcp
```

Start the sign-in from the app (`/mcp` in Claude Code, `codex mcp login channel`). A page of your network asks whether to allow it. The app then sees each service's operations as tools, such as `cinema__play`. It cannot give anyone access. `channel app list` and `channel app remove ID` manage what you have allowed.

To try this without Tailscale, run `channel-network -local` with `{"people": [{"id": "ana", "local": true}]}`, which accepts every program on the machine.

## Watch on a Mac

`apps/mac` is a player for macOS 14 or later. It needs Xcode, and a network that recognises the Mac from its connection.

```sh
apps/mac/build.sh
open apps/mac/.local/Channel.app
```

Enter the address of your network once. The app lists the channels that send video or sound and plays them with Apple's decoders. Where a service offers `play`, `pause`, `seek` and `list_videos` on a channel, it shows controls for them. If the status names a `next` video, it shows that, and a button where the service offers `skip`. If the service offers `show_queue`, it lists the queue, and lets you choose and remove where the service offers `play_entry` and `remove_from_queue`. These names are a habit of these programs, not part of the protocol. A channel with `on_wake` says what to expect after a break. Controls act for everyone watching. Volume is yours alone. The picture follows a command after about two seconds.

The app has no key, asks for no password, and stores only the network's address, your last channel and the volume. `build.sh` signs it for this Mac only, unless you set `SIGN_AS`.

If you may not watch a channel yet, you can ask its owner. The picture starts by itself when they agree. The app shows only the controls that you may use.

The parts without an interface are in the `ChannelKit` library, which also builds for iPad. Add `apps/mac` as a local package to make your own app.

## Where things are

| Directory | Holds |
| --- | --- |
| `protocol` | Records, errors, keys, credentials, and operation inputs and results |
| `rpc` | One operation table served as REST and MCP |
| `network` | Registration, lookup, tokens, apps and forwarding |
| `service` | Access, queues and broadcasts |
| `queue`, `media`, `store` | Queue rules, player, ffmpeg and MP4 fragments, saved state |
| `client`, `cmd` | Client library and programs |
| `listen` | Loopback and Tailscale listeners |
| `apps/mac` | Player for the Mac, in Swift |

## Limits

- State is one JSON file for each process, rewritten on every change. That suits small tests only.
- There are no limits on requests, registrations or streams for each identity. Do not expose it to the internet.
- A lost key cannot be replaced, but a person that the network recognises does not need one. If a network root's state is deleted, its services refuse to use the new root until their state is deleted too.
- An `input` must have picture and sound. All channels are encoded as H.264 and AAC.
- If an `input` fails, it starts again from the beginning.
- A service can have one built-in player, and it shows one video to everyone.
- Over MCP, `listen` returns all its items in one result, so a long call with large items can exceed a client's limit.
