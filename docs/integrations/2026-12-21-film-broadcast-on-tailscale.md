# Film broadcast between two machines on Tailscale

- 2026-12-21. Not yet reviewed by a maintainer
- **Result:** pass for the observations below, after one failed attempt. One implementation held every role, so this is not evidence of interoperability
- **Revision:** `draft-2026-12-21`. Observations ran on source commit `330801d6332a486c369cdc84bc70b1a7862e0985`. The certificate fix is `f41d4bb6ba5f1114f37b146f5d9ce8001d18644d`
- **Proposals:** [first exchange](../../proposals/first-exchange.md), [stream types](../../proposals/stream-types.md), [identity and access](../../proposals/identity-and-access.md) and [delivery](../../proposals/delivery.md)
- **Related cases:** REG-1, SVC-1, SVC-8, SVC-10, IDN-1, ACC-3, ACC-5, MED-1, MED-2, MED-3, MED-5 and MED-6 in the [conformance list](../../spec/conformance/README.md)

| Participant | Role | Ran on |
| --- | --- | --- |
| Network root | Registration, lookup, tokens | Container on a Debian server |
| `jarvis` | Service with one `/video` channel, `broadcast` and `audiovideo` | Second container on the same server |
| Owner | Registers an identity, owns `jarvis`, watches | macOS laptop |
| Guest | Second identity without a grant | Same laptop, separate client state |

All four used this repository's [reference implementation](../../reference/README.md) over REST. Each container joined one private tailnet as its own device with HTTPS. Nothing was open to the internet. The network and the client started with no stored state.

## Reproduce

Follow [Run it on a Tailscale network](../../reference/README.md#run-it-on-a-tailscale-network). The service reads *Big Buck Bunny* (© 2008 Blender Foundation, CC BY 3.0) from the public Internet Archive item `BigBuckBunny_124`. Then:

1. Watch before registering the service, and again after.
2. Watch twice at once, take each part alone, then leave and rejoin.
3. Watch as the guest. Grant access, then withdraw it during playback.
4. Cut the client's connection for three seconds with a local proxy.
5. Restart both containers during playback.
6. Use one token at once, at another recipient, and again after ten minutes.

## Observations

| Expected | Observed |
| --- | --- |
| Registration needs only the network address and an identifier | Passed |
| The owner can register the service | **Failed at first.** The TLS handshake timed out. A later retry passed |
| An unregistered service refuses use | `unavailable` |
| Picture and sound both arrive and decode | H.264 and AAC, both decoded. The film played in a window |
| Two viewers see the same moment | Same first timestamp, 80.006 s, and the same 908,800 bytes |
| `video` or `audio` alone contains only that part | Passed. 712,078 and 199,209 bytes in the same ten seconds |
| Rejoining continues at the current moment | Joined at 90.0 s |
| Media does not pass through the network root | The root's largest logged response was 3,841 bytes. `jarvis` logged all media |
| The guest needs approval | `pending`, then usable once granted |
| Withdrawal ends the stream within 5 seconds | Ended in about 0.1 s. Rejoining gave `access_denied` |
| A dropped connection recovers | Rejoined by itself, skipping what was missed. The recording decoded |
| Restarting keeps records | Identity, ownership, channel and withdrawal all remained. Playback resumed on a new timeline |
| A token works only for its recipient, until it expires | Accepted at once. `unauthenticated` at another recipient, and again after 10 minutes 5 seconds |

The first registration probably failed because `jarvis` was still obtaining its first HTTPS certificate. Both programs now obtain it before they serve. The fixed build ran and played the film, but only with certificates that already existed, so a first start has not been repeated.

## Limits and next action

- MCP, queues and text channels were tested on one machine only.
- The run was short, with at most four streams at once on one local network.
- The film starts only when the Internet Archive answers. After one restart that took 12 seconds, and viewers got `unavailable` until then.
- After a withdrawal the client printed a TLS error before `access_denied`. The stream ended correctly, but the message does not explain why.
- Nobody has built a client or service from the draft alone. That is the next test that could support an interoperability claim. No one is assigned to it.
