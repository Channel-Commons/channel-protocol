# Start the network

The network root is the first thing to run. It holds the list of people and services, issues tokens, and is where AI apps sign in. This guide starts it in Docker on your tailnet and signs you in from your own computer. [Run services in Docker](docker.md) explains the Docker parts in more detail.

## 1. Make your own folder

On the server, next to a checkout of this repository:

```sh
git clone https://github.com/Channel-Commons/channel-protocol.git
mkdir my-channel
cp channel-protocol/reference/deploy/{compose.yaml,network.json,cinema.json} my-channel/
cd my-channel
```

Keep `my-channel` in Git of its own if you like, but not in a public repository: it will hold your login and device names. In `compose.yaml`, change the build `context` from `..` to `../channel-protocol/reference`.

## 2. Say who you are

`network.json` maps Tailscale logins and devices to identities:

```json
{
  "people": [
    {"id": "ana", "name": "Ana", "tailscale": {"login": "ana@example.com", "devices": ["nAbC123CNTRL"]}}
  ],
  "apps": [
    "https://claude.ai/oauth/claude-code-client-metadata",
    "https://chatgpt.com/oauth/codex/client.json",
    "https://opencode.ai/oauth/opencode/client.json"
  ]
}
```

- `id` is your identity on this network. Services name it as their `owner`.
- `login` is the account your devices are signed in to Tailscale with.
- `devices` are the devices whose programs may act as you. Use node IDs: `tailscale status --json` shows each one as `ID`. A device name also works, but a name passes to another device once it is free.
- List only your own computers and phones. The server is signed in with the same login, and so are the containers, because you approve them. Anything running there could act as you if it were listed.
- `apps` are the AI apps that may ask to sign in. [Connect AI apps](ai-apps.md) explains them. Leave the list empty if you want none.

Without `-config` in `compose.yaml`, the network recognises nobody by device, and everyone registers a key with `channel register` instead.

## 3. Start it

For now, start only the network. The example service comes in the next guide.

```sh
docker compose up -d --build network
docker compose logs -f network
```

The first build takes a few minutes. The log then shows a Tailscale login link. Open it and approve the device: it joins your tailnet as `channel`. When the log says `serving`, the network is at `https://channel.example.ts.net`, with your tailnet's name in place of `example.ts.net`.

To approve devices without opening links, make an auth key in the admin console and give it to the container as the environment variable `TS_AUTHKEY`, from a file that is not in Git. It is only read the first time.

## 4. Join from your computer

On a device you listed:

```sh
cd channel-protocol/reference
go build -o channel ./cmd/channel
./channel join -network https://channel.example.ts.net
./channel whoami
```

`join` stores the network's address in `~/.config/channel`, and no key: the network knows you from your device. `whoami` shows the identity from `network.json`.

## Change who is allowed

Edit `network.json`, then:

```sh
docker compose restart network
```

Clients reconnect by themselves. Removing a person or an app signs their apps out.

## What can go wrong

| You see | Why | Do |
| --- | --- | --- |
| No login link, or `serving` never comes | The container cannot reach Tailscale | `docker compose logs network`, and check the server's internet connection |
| `the tailnet named this device channel-1 because channel is taken` | Another device, perhaps an old one, has the name | Remove that device in the admin console, then restart the container |
| `join` says the device is not recognised | The device is not in `devices`, or Tailscale is off on it | Check `tailscale status --json`, edit `network.json`, restart |
| `HTTPS is not enabled for this tailnet` | Certificates are off | Turn them on in the admin console's DNS page, then restart |

## Keep it

- The volume `network` holds the network's key, every identity and the Tailscale device. Deleting it starts a new network: every service must then delete its own state too.
- `docker compose down` stops it and keeps the volume. Never add `-v` unless you mean to start again.
- A device signs in again after 180 days unless you turn off key expiry for it in the admin console.

Next: [Run services in Docker](docker.md).
