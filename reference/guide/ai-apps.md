# Connect AI apps

The network root is also an MCP server, at `/mcp` on its address. An AI app that connects there sees every online service's operations as tools, such as `cinema__play` or `loop__play_address`, and the network's own, such as `search`. Each call goes through the network to the service, which checks the person's rights as for any other client.

This works with Claude Code, Codex and OpenCode, running on a device that the network recognises. Claude's Chat tab and other apps that connect from the internet cannot reach a tailnet.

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
| "This device is not recognised" | The browser runs on a device that is not in `devices` | Sign in from a listed device, or add this one |
| No tools from a service | The service is offline, or the session started before the service registered | `./channel find`, then start a new session |
| `access_denied` from a tool | You have no right on that channel, or only `read` | The owner grants it with `./channel access grant` |
| A tool takes about 15 seconds and fails | The service did not answer in time | Look at the service's log |
| Signed out after a while | You removed the app or the person, or restarted after changing `network.json` | Sign in again |

## A new app

Any MCP client that signs in with a client ID metadata document can use the network. Add the address of its description to `apps`. The description must list return addresses on the person's own computer. An app that only registers dynamically, without such a document, cannot sign in yet.
