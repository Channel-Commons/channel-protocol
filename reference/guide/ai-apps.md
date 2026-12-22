# Connect AI apps

The network root is also an MCP server, at `/mcp` on its address. An AI app that connects there sees every online service's operations as tools, such as `cinema__play` or `loop__play_address`, and the network's own, such as `search`. Each call goes through the network to the service, which checks the person's rights as for any other client.

This works with Claude Code, Codex and OpenCode, running on a device that the network recognises, or on a server once you approve them from such a device. Claude's Chat tab and other apps that connect from the internet cannot reach a tailnet.

## How signing in works

1. The app asks the network to sign in, naming itself with the address of its own public description.
2. The network fetches that description only if the address is in `apps` in `network.json`. Nobody can make it fetch anything else.
3. A page of the network opens in your browser: "Allow this app to use the network as Ana?". It knows you from your device, so there is no password.
4. The app receives a token for ten minutes and renews it by itself.

An app can find, watch and control whatever you can. It cannot let other people in, register services or allow other apps, so a misled AI cannot open your network to anyone.

## Allow the apps

In `network.json`:

```json
"apps": [
  "https://claude.ai/oauth/claude-code-client-metadata",
  "https://chatgpt.com/oauth/codex/client.json",
  "https://opencode.ai/oauth/opencode/client.json"
]
```

Then `docker compose restart network`.

## Add the network to each app

Use your network's address in place of `channel.example.ts.net`.

| App | Add | Sign in |
| --- | --- | --- |
| Claude Code | `claude mcp add --transport http --scope user channel https://channel.example.ts.net/mcp` | In a session, `/mcp`, choose `channel`, then Authenticate |
| Codex | `codex mcp add channel --url https://channel.example.ts.net/mcp` | `codex mcp login channel` |
| OpenCode | `opencode mcp add channel --url https://channel.example.ts.net/mcp --global` | `opencode mcp auth channel` |

Each opens the network's page in your browser. Click Allow. Start a new session afterwards, and again after a service is added: apps read the list of tools when a session starts.

Try: "Which channels are on the network?", then "Put the second video on the loop" or whatever your services offer.

## An app on a server

An app can also run on a server, such as one where your agents work. The server is not one of your devices in `network.json`, and should not be: everything on it would then act as you. Instead, you approve the one app from your own computer, and only that app gets a token.

1. **The server must find the network by name.** Check with `curl -sI https://channel.example.ts.net/`. If the name does not resolve, turn on Tailscale's DNS there with `sudo tailscale set --accept-dns=true`, or add the network's tailnet address to `/etc/hosts`.
2. **Add the network on the server,** as in the table below.
3. **Start the sign-in on the server** over SSH from your computer. The app prints a link.
4. **Open the link on your computer** and click Allow. The network knows you from your computer. Your browser then goes to a `127.0.0.1` address, which is the app's own and is on the server. Codex and OpenCode ask you to paste that address. For Claude Code, forward its port over SSH, so the browser reaches it directly.

| App | Add on the server | Sign in, from your computer |
| --- | --- | --- |
| Claude Code | `claude mcp add --transport http --scope user --callback-port 19877 channel https://channel.example.ts.net/mcp` | `ssh -t -L 19877:127.0.0.1:19877 SERVER claude`, then `/mcp`, `channel`, Authenticate |
| Codex | `codex mcp add channel --url https://channel.example.ts.net/mcp` | `ssh -t SERVER codex mcp login channel --no-browser`. After Allow, your browser cannot open the `127.0.0.1` address it returns to. Copy that address and paste it into Codex. No forwarding needed |
| OpenCode | `opencode mcp add channel --url https://channel.example.ts.net/mcp --global` | `ssh -t SERVER opencode mcp auth channel`. As with Codex, paste the `127.0.0.1` address back when it asks |

The code in the reply is valid for one minute, so return to the app soon after you click Allow.

Anyone who can use the app's files on that server can use its token, within the app's limits: never to let people in or register services. `./channel app list` shows it, and `./channel app remove ID` ends it at once.

## Show controls in the app

Some AI apps can show a page of controls beside a result. It is an experiment, off unless you name a service in `network.json`:

```json
"views": ["cinema"]
```

[Views in AI apps](../README.md#views-in-ai-apps) says which apps show it, which services it is safe to name and what it changes.

## Check and remove

```sh
./channel app list
./channel app remove ID
```

| App | Shows its connection |
| --- | --- |
| Claude Code | `claude mcp list` |
| Codex | `codex mcp list` |
| OpenCode | `opencode mcp list` |

## What can go wrong

| You see | Why | Do |
| --- | --- | --- |
| "This app cannot sign in", and that it is not on this network's list | Its description's address is missing from `apps` | Add it and restart the network |
| The name does not resolve, or `could not connect`, on a server | The server does not use Tailscale's DNS | See [An app on a server](#an-app-on-a-server) |
| "This device is not recognised" | The browser runs on a device that is not in `devices` | Sign in from a listed device, or add this one |
| No tools from a service | The service is offline, or the session started before the service registered | `./channel find`, then start a new session |
| `access_denied` from a tool | You have no right on that channel, or only `read` | The owner grants it with `./channel access grant` |
| A tool takes about 15 seconds and fails | The service did not answer in time | Look at the service's log |
| Signed out after a while | You removed the app or the person, or restarted after changing `network.json` | Sign in again |

## A new app

Any MCP client that signs in with a client ID metadata document can use the network. Add the address of its description to `apps`. The description must list return addresses on the person's own computer. An app that only registers dynamically, without such a document, cannot sign in yet.
