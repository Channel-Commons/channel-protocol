# Run services in Docker

Every part runs in its own container, and every container joins the tailnet as its own device, named after the service. Nothing is published on the server's own network. This guide explains the files in `reference/deploy`, starts the example service, and gives the routine for changing a service later.

## How the files fit together

| File | Holds |
| --- | --- |
| `Dockerfile` | Builds `channel-network` and `channel-service` from `reference/` in a Go image, then copies them into a small Alpine image with ffmpeg |
| `compose.yaml` | One entry for the network and one for each service, with their volumes and limits |
| `network.json` | People, devices and apps. Read-only in the container |
| `cinema.json` | The example service's description: its name, owner and channels. Read-only in the container |

Each entry in `compose.yaml` runs one program with a few flags:

```yaml
command: [channel-service, -tailscale, -config, /etc/channel/cinema.json, -network, channel, -state, /state]
```

- `-tailscale` joins the tailnet. The device takes the service's `name` from its description, and the program stops if the tailnet gives it another name.
- `-network channel` is the network root's device name. A service on a machine in another tailnet, or reached another way, takes the full address instead, such as `https://channel.example.ts.net`.
- `-state /state` is where the service keeps its key, grants, queues, what its feeds remember, and its Tailscale device. It is a named volume.

## Settings every entry shares

`compose.yaml` gives every container the same settings with `x-common`:

| Setting | Why |
| --- | --- |
| `read_only: true`, `tmpfs: [/tmp]` | Only the volume can be written. A fault cannot change the program |
| `cap_drop: [ALL]`, `no-new-privileges` | The program needs no special rights. Tailscale runs inside it, in user space |
| `init: true` | Stops ffmpeg properly when the container stops |
| `restart: unless-stopped` | Comes back after a crash or a reboot |
| `logging` with `max-size` | Logs cannot fill the disk |
| `mem_limit`, `cpus` | One busy service cannot starve the others. A live video channel uses about one core |

No entry has `ports`. Viewers reach the service on its own tailnet address over HTTPS, which Tailscale provides.

## Start the example service

1. Put a few videos in a folder `videos` next to `compose.yaml`. The service can read everything in it, and nothing else.
2. In `cinema.json`, set `owner` to your identity from `network.json`.
3. Start it and approve its device from the log, as for the network:

   ```sh
   docker compose up -d cinema
   docker compose logs -f cinema
   ```

4. When the log says `serving`, register it from your computer. Only the owner can:

   ```sh
   ./channel service register cinema
   ./channel find
   ./channel call cinema list_videos
   ./channel watch cinema/film
   ```

A service waits, offline, until its owner registers it, and notices within two seconds. After that it renews by itself, and starts again by itself after a restart.

## Change a service

| You changed | Run | What happens |
| --- | --- | --- |
| The description file | `docker compose restart cinema` | Read at the start |
| The channels in the description | Restart, then `./channel service update cinema` | The network's search shows the new channels |
| The code | `docker compose up -d --build cinema` | Rebuilt and replaced. Other containers keep running |
| `network.json` | `docker compose restart network` | Clients reconnect. Services carry on |
| The service's `name` | Restart, `./channel service withdraw OLD`, then `./channel service register NEW` | The same device is renamed by Tailscale. No new approval |

Viewers lose the picture for a few seconds while their service restarts. Apps connect again by themselves.

## Remove a service

1. `./channel service withdraw cinema`, so that it leaves the search.
2. Remove its entry from `compose.yaml` and run `docker compose up -d --remove-orphans`.
3. Remove its device in the Tailscale admin console. Until then the name stays taken.
4. Its volume is kept. `docker volume rm` deletes its key and grants for good.

## Run a service on another machine

A service does not have to run beside the network. On any machine with Docker, in the same tailnet:

- Build an image from its own folder, as [Write a service](service.md) shows, or with `reference/deploy/Dockerfile`.
- Use `-network channel`, or the network's full address.
- Approve its device, then register it from your computer.

Players get the picture from the service, so the service's machine needs the bandwidth. The network's machine needs it only for people who watch in a [page inside an AI app](../README.md#views-in-ai-apps): about 1.4 times the video for each of them, in and out.

## Look at what runs

```sh
docker compose ps
docker compose logs --since 10m cinema
docker stats --no-stream
./channel find
./channel access list cinema
```

Each log line is JSON. An `operation` line names who changed something, with which operation, and from which app. Reading is not logged by name.

Next: [Write a service](service.md).
