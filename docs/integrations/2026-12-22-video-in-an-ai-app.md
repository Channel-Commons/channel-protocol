# Video and controls inside an AI app

- **Date and reviewer:** 2026-12-22, an AI agent of this project. A person used the app and pressed the buttons
- **Result:** pass in the ChatGPT desktop app, on the second attempt, for picture, sound, Play, Pause, Stop and seek. The first attempt passed for Play, Pause and Stop only
- **Protocol revision and source:** `draft-2026-12-21.3`, with views and two trial changes, `c3f1e99` and `83990fa`, from the pull request that adds this record
- **Proposals:** [views that an AI app shows](../../proposals/views.md) and, written after the trial, [what a network can see and carry](../../proposals/network-content.md). **This trial broke a rule of the draft on purpose**
- **Participants:** the reference network root and service, which share their code; Codex in the ChatGPT desktop app 26.1215.61830, which is independent
- **Environment:** network and service in containers on one server, the app on a Mac, all on one Tailscale network. The app signed in to the network as usual. One service with a generated ten-minute test pattern and tone, listed in the network's `views`
- **Earlier result:** [a player view in two AI apps](2026-12-22-player-view-in-ai-apps.md), where no shipped desktop app had been seen showing the view

## The rule it broke

At the time, the draft said that a root must not carry the content of another service's channels. [What a network can see and carry](../../proposals/network-content.md), accepted later the same day, changed that text. Here the video passed through the root. The page asked the app to call an operation, `next_part`, about once a second. The app sent the call to the network, and the network passed it to the service. Each answer held about a second of picture and sound as text. The page had no credential and no connection of its own.

## Reproduce

1. Run a network with a service that has a player, and name the service in `views`.
2. Give the service an operation that returns the newest second of its channel, for the page only (`"visibility": ["app"]`).
3. In a new conversation, ask the app to call the service's `player_status`.
4. Press Play, wait, and press Stop.

## Observations

| Check | First page, a `<video>` element | Second page, decoded by the page |
| --- | --- | --- |
| The app draws the page | Pass | Pass |
| Buttons reach the service as the person's app | Pass: Play, Pause, Play, Stop | Pass: Play, Pause, Stop and two seeks, over five runs. The service's position moved with the seeks |
| Picture | **Fail.** The app's rules for pages refuse `blob:` media (`media-src`) | Pass. The person saw it moving |
| Sound, after the person pressed Sound on | Not checked | Pass. The person heard the tone |
| Video through the app | Stopped by the page after 2 parts | One part a second in all five runs, none refused, no gap over 1.1 seconds. The first run was 15 parts, 2.2 MB from the service to the network |
| Video kept from the model | Not checked | Pass. The model listed the network's tools without `next_part`, and the conversation's record does not contain it |

The second page takes the fragments apart itself, decodes them with WebCodecs, draws on a canvas and plays sound with Web Audio. It loads nothing, so `media-src` does not apply. The picture was about two seconds behind the position that the page showed.

The second page was first run in Chrome, in a frame that allowed no media and no connections. There it drew 30 frames a second without a stall. Play, Pause, Stop, seek and sound worked, and the tone had no gaps.

## What it cost

Measured the same day with a program that asked as the page does.

**For the root.** The network ran in a container on a server with 12 threads, reached through Tailscale over the internet. The video was the test pattern, about 112 KB a second. That is easy to compress: the television on the same network sends 308 to 650 KB a second.

| Viewers | Sent by the root | Processor | Memory | Longest wait for a part | Middle time of a status request |
| --- | --- | --- | --- | --- | --- |
| None | | 0.1% of a core | 50 MB | | 73 ms |
| 1 | 0.40 MB/s | 6.5% | 50 MB | 1.0 s | 71 ms |
| 4 | 1.51 MB/s | 24% | 59 MB | 1.6 s | 97 ms |
| 8 | 2.68 MB/s | 41% | 78 MB | 4.2 s | 173 ms |

- **Each second of video left the root as about 310 KB, nearly three times its size.** Results are text, which adds a third, and an MCP answer held the same data twice.
- At that rate, one viewer of the television would take roughly 13 to 30% of a core and 0.9 to 1.8 MB a second. This is an estimate, not a measurement.
- With eight viewers the picture would have stopped, because the page keeps about two seconds in hand. The connection was probably the limit. On one computer, without Tailscale, eight viewers of a heavier video took 19 MB a second and 18% of a core, and waited at most 1.1 seconds.

**For the person's computer.** In Chrome on an Apple M5 laptop, with everything local, the page used 16% of a core for the test pattern and 11% for a video of about 650 KB a second. It drew 29 to 30 pictures a second and never waited. The app itself was not measured.

## Limits and next action

- One app, one version, one person, five short runs, the longest 54 seconds. Not checked in the app: how fast the picture follows a seek, long play, sound in step with the picture, several viewers, a slow connection.
- The app may change its rules for pages at any time. It publishes none that promise a page can decode video.
- An app that ignores `visibility`, or a network without `views`, still lists `next_part` to the model.
- Not seen: OpenCode's desktop app and Claude desktop. The page needs an H.264 decoder in the app.

- One owner had the network, the service and the app, so nothing here tests whether a root may see another owner's content.

Next: a longer run, and a network whose services have different owners. After the trial, the reference stopped repeating a page's data as text. Measured again on the same server, one viewer took 0.21 MB a second and 6.0% of a core, and four took 0.78 MB and 19%. The traffic halved, and the processor time fell only a little. The person then tried this version in the app, in two runs of 10 and 14 seconds with Play, Stop and two seeks. The page fetched 24 seconds of video in answers of about 160 KB, one a second, and none was refused.
