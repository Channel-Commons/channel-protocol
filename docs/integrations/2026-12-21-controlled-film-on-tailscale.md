# AI app controls a film through the network

- 2026-12-21. Not yet reviewed by a maintainer
- **Result:** pass with Codex and Claude Code, after two fixes. The AI apps are independent software. One implementation held every other role
- **Revision:** `draft-2026-12-21.2`, in review. Observations ran on source commits `19f1f81` and `0625fff`. The Mac player's restart fix is in [pull request 11](https://github.com/Channel-Commons/channel-protocol/pull/11)
- **Proposals:** [identification](../../proposals/identification.md), [channel state](../../proposals/channel-state.md) and [service operations](../../proposals/service-operations.md)
- **Related cases:** STA-1 to STA-6, OPS-1 to OPS-6 and SGN-1 to SGN-6 in the [conformance list](../../spec/conformance/README.md)

| Participant | Role | Ran on |
| --- | --- | --- |
| Network root | Recognises devices, signs apps in, passes operations on | Container on a Debian server |
| `jarvis` | Player with `/video` and `/status`, reading four films from a folder | Second container on the same server |
| Codex 0.177 | AI app, not made by this project | macOS laptop |
| Claude Code 2.1 | AI app, not made by this project | Same laptop |
| Mac player and command line | Viewers, and a guest identity with `read` only | Same laptop |

The network, service and viewers are this repository's [reference implementation](../../reference/README.md). The AI apps used only its MCP endpoint and standard MCP sign-in. Everything stayed on one private tailnet.

## Reproduce

Follow [Run it on a Tailscale network](../../reference/README.md#run-it-on-a-tailscale-network), [connect an AI app](../../reference/README.md#let-the-network-recognise-people) and [watch on a Mac](../../reference/README.md#watch-on-a-mac). The films are *Big Buck Bunny*, *Elephants Dream*, *Sintel* and *Tears of Steel* by the Blender Foundation. Then:

1. Ask for a token, and open the sign-in page, from the listed laptop and from the server. The server uses the same Tailscale account but is not on the list.
2. Sign in from each AI app and allow it.
3. With a viewer connected, ask the AI app in words to put a film on and skip to a time.
4. Pause, seek and change film from the Mac player.
5. As the guest with `read` only, try every control.
6. Watch for 15 minutes, then restart both containers during playback.

## Observations

| Expected | Observed |
| --- | --- |
| The listed device needs no key | `channel join` and the Mac player worked with no stored credential |
| Another device of the same account is refused | HTTP 401 for a token and 403 for the sign-in page |
| Each AI app finds the sign-in by itself | Both did, from the network's address alone, and both needed one click |
| A request in words changes the film | Codex: "put Sintel on and skip to two minutes" led to `list_videos`, then `play` with a position. Claude Code: the same request started the paused film at two minutes |
| The request passes through the network | `jarvis` logged each change with `act` as the network and the app's name |
| Viewers stay connected through a change | One recording ran through it, and the Mac player followed |
| The picture follows soon | 1.75 to 1.78 seconds after each of six commands |
| Read access does not allow control | The guest saw the status. `play`, `pause` and `stop` gave `access_denied`, directly and through the network |
| Watching is steady for 15 minutes | No stall. The player stayed 0.4 to 1.6 seconds behind what had arrived, and its memory stayed near 115 MB |
| Playback and control survive a restart of both containers | **Failed at first.** The picture came back by itself, but the Mac player's position and controls did not follow later changes. After the fix, both recovered about 10 seconds after the restart |
| Sign-ins survive the restart | Codex controlled the film again without a new sign-in |

After the restart, the connection that carried status changes had died without any sign to the player. It now compares its status with the service every ten seconds. A client that relies on a quiet connection needs some check like this, and the draft does not say so.

An independent read of the sign-in code, before the last restart, found gaps that the test suite had missed. [Pull request 10](https://github.com/Channel-Commons/channel-protocol/pull/10) lists and closes them.

## Limits and next action

- Claude Code started and moved a film that was already chosen. Only Codex changed from one film to another.
- Neither app was asked to pause or stop.
- Removing an app was tested only by the automated suite, not with a real app.
- One person, one laptop and one server on a local network. Delay over a slower link was not measured.
- One implementation held every role except the AI apps, so this supports no claim about independent services or clients.
