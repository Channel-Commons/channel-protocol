# Reference implementation

A network root, a service and a command-line client for the [unreleased draft](../spec/draft/README.md), revision `draft-2026-12-21.3`. It also works with programs that use revision `.2`. It exists to test the draft. It is not a product, and it has no license yet. To build a network of your own on Tailscale, follow [the guides](guide/README.md).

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

The networks of the cases run on a [test bed](testbed/testbed.go), which the cases control over HTTP. By default it's in the same process, with one copy of each program and state in files. It can also run elsewhere, or with several copies that share their state and answer in turn:

```sh
CHANNEL_COPIES=2 go test -count=1 ./tests
go run ./cmd/channel-testbed -local 127.0.0.1:8790 -copies 2
CHANNEL_TESTBED=http://127.0.0.1:8790 go test -count=1 ./tests
```

`CHANNEL_COPIES` also turns on two cases in which one copy stops while others read, write and listen. For a bed elsewhere it only says how many copies that bed has. A bed elsewhere gets the videos that it plays from the tests, and needs ffmpeg for them.

By address, the cases that give a service a part written in Go are skipped: STA-7, VIE-3, VIE-9, OPS-8 and OPS-9. Whoever can reach the control address controls the test networks, so never run one beside a network that is in use.

## Keep state somewhere else

A root and a service each keep their state as one value in a [store](store/store.go). The default is a file, for one copy of the program. A program that imports `network` or `service` can set `Store` to one that several copies share, and `Key` to a key that the program can use but not read. With a shared store:

- a change is refused if another copy was first, and is then tried again on the new state
- each copy looks for changes with every request and every second, so a withdrawal ends streams on all of them within 5 seconds
- a copy that cannot read the store for 3 seconds ends its streams
- broadcast items stay in the store for a few seconds, so that every copy can pass them on

The whole state is in memory and is written out on each change. That suits a network of tens of people, not thousands: on DynamoDB, one program saved [60 or more changes a second](../docs/integrations/2026-12-27-cases-on-aws.md#limits-and-next-action), and the highest rate is not known. Clips stay in `Dir`, and a source plays in one place, so a service with either of them runs as one copy.

## Run it on a Tailscale network

[The guides](guide/README.md) go step by step: [start a network](guide/network.md), [run services in Docker](guide/docker.md), [write a service of your own](guide/service.md) and [connect AI apps](guide/ai-apps.md). `deploy/` holds the files they start from.

## Play files on request

A source with a `folder` is a player. It adds the operations `list_videos`, `player_status`, `play`, `pause`, `seek` and `stop` to the service.

- Every video is converted to 1280 by 720 at 30 frames a second, so viewers stay connected when the film changes. On a 12-thread desktop processor that takes a little over one core while the channel is live.
- The channel goes offline on `stop`, and after five minutes without viewers (`idle_seconds`). A viewer with access wakes it, except after `stop`. The position survives a restart, so the channel can say `"on_wake": "resume"`, as `deploy/cinema.json` does. A player refuses any other value.
- Files that start with a dot, links that lead out of the folder and files that ffmpeg cannot read are left out.

### Add a feed of your own

A Go program that imports `service` can supply a feed and operations that this repository doesn't have, such as a playlist or a camera. [`examples/loop`](examples/loop/main.go) is a complete one to copy, and [Write a service](guide/service.md) explains it. `tests/feeds_test.go` has two smaller examples.

A source with an `input` always plays one file or URL. `channel describe SERVICE` lists what a service adds.

## Let the network recognise people

By default, everyone needs a key. With `-config`, the network also recognises people from their Tailscale device, and AI apps such as Claude Code, Codex and OpenCode can sign in. [Start the network](guide/network.md#2-say-who-you-are) explains [`deploy/network.json`](deploy/network.json), and [Connect AI apps](guide/ai-apps.md) the apps. `channel app list` and `channel app remove ID` manage what you have allowed.

To try this without Tailscale, run `channel-network -local` with `{"people": [{"id": "ana", "local": true}]}`, which accepts every program on the machine.

## Views in AI apps

Some AI apps can show a page beside a tool's result, as [MCP Apps](https://github.com/modelcontextprotocol/ext-apps/blob/28501ce9f6db6f3adf170915ebdbb2dac6915da3/specification/draft/apps.mdx) describes. It follows the draft's [rules for views](../spec/draft/views.md).

A service with a player has one view, with the picture and sound, its state, play, pause, seek, stop and the list of videos. The picture passes through the network. Where an app cannot decode it, the page says so and keeps its controls. A network offers views only for the services you name, in the file you give `-config`:

```json
"views": ["cinema"]
```

Then restart the network and start a new session in the app. The page appears when the app calls `cinema__player_status`.

| App | Shows the view |
| --- | --- |
| OpenCode desktop | Behind a switch: Settings, Experimental, MCP Apps, or `"experimental": {"mcp_apps": true}` in its configuration. OpenCode's web and terminal interfaces never do |
| Codex in the ChatGPT desktop app | Yes, seen with version 26.1215 |
| Claude desktop | Only through a local bridge program. None has been tried |
| Claude Code and Codex in a terminal | No |

Two trials say what was and was not seen: [the controls](../docs/integrations/2026-12-22-player-view-in-ai-apps.md) and [video in the page](../docs/integrations/2026-12-22-video-in-an-ai-app.md).

**Name only services that you trust to press each other's buttons.** A page can call, with your rights, every tool that any offered view names, if the app keeps it to those. With or without `views`, apps [do not get](../spec/draft/operations.md#what-an-app-gets-over-mcp) some of the root's operations over MCP, such as `issue_token`.

To give a service of your own a view, add it to `Views` in `service.Config`: a page of at most 256 KiB, the operations it may call and those whose result it shows. The page speaks to the app with `postMessage` and reaches nothing else. If it calls operations, it needs `<meta name="channel-tool-prefix" content="">` once, written exactly so. A network fills in the prefix of the tools there. The service does not start with a view that breaks a rule, and says which. `service/player.html` is an example.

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
| `examples` | Descriptions of services, and `loop`, a service program to copy |
| `guide` | Step by step from an empty tailnet to services of your own |

## Limits

- State is one JSON file for each process, rewritten on every change. That suits small tests only.
- There are no limits on requests, registrations or streams for each identity. Do not expose it to the internet.
- A lost key cannot be replaced, but a person that the network recognises does not need one. If a network root's state is deleted, its services refuse to use the new root until their state is deleted too.
- An `input` must have picture and sound. All channels are encoded as H.264 and AAC.
- If an `input` fails, it starts again from the beginning.
- A service can have one built-in player, and it shows one video to everyone.
- Over MCP, `listen` returns all its items in one result, so a long call with large items can exceed a client's limit.
