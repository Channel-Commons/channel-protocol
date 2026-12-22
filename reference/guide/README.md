# Build a Channel network on Tailscale

These guides take you from an empty tailnet to a network with services of your own, which people watch in an app and AI apps control. They use the [reference implementation](../README.md) and Docker. Names such as `ana`, `cinema` and `example.ts.net` are invented: use your own.

| Step | Guide | You end with |
| --- | --- | --- |
| 1 | [Start the network](network.md) | A network root on your tailnet that knows who you are |
| 2 | [Run services in Docker](docker.md) | The example service running and registered, and a routine for changing it |
| 3 | [Write a service](service.md) | A service of your own, with its own channels and operations |
| 4 | [Connect AI apps](ai-apps.md) | Claude Code, Codex and OpenCode calling your services as tools |

Do them in order the first time. Afterwards, step 3 is the one you repeat.

## The parts

| Part | What it does | Where it runs |
| --- | --- | --- |
| Network root | Knows people and services, issues short-lived tokens, lets AI apps sign in, passes their calls on | One container, one Tailscale device |
| Service | Offers channels and operations, decides who may use them, sends the media itself | One container and one device each, on any machine in the tailnet |
| Client | Finds services and opens channels: the `channel` command, the Mac app, an AI app | A device of a person |

A player asks the network root for a token, then gets the picture from the service directly. A page inside an AI app cannot do that, so its picture passes through the root.

**Whoever runs the network can see everything in its channels.** Offer something private only on a network whose operator you trust.

## What you need

- A Tailscale account. On the [DNS page](https://login.tailscale.com/admin/dns) of the admin console, turn on MagicDNS and HTTPS certificates. Certificates put each device's name in public certificate logs, so choose names you are happy to publish.
- A server with Docker and the Compose plugin, signed in to nothing in particular: each container joins the tailnet by itself.
- Your own computer, in the tailnet, with Go 1.27 or newer to build the `channel` command. Watching also needs `ffplay` from ffmpeg, or the Mac app.

## Keep three things apart

| What | Where it lives |
| --- | --- |
| Rules of the protocol | `spec/` and `proposals/` in this repository |
| Code anyone can run | `reference/` in this repository |
| Your names, logins, devices, films and keys | A folder of your own, outside this repository |

Copy what you need from `reference/deploy` and `reference/examples` into your own folder and change it there. Nothing in this repository should need your details.
