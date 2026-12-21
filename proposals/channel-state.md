---
id: channel-state
status: accepted
---

# Live and offline channels

## Problem

The accepted [delivery](delivery.md) design says that a broadcast runs whether or not anyone listens. A service that plays files on request must then encode video all day for an empty room. A viewer who opens the channel while nothing is playing gets `unavailable`, which also means that something is broken, so a client cannot tell whether to wait or to report a fault.

## Example

Ana's cinema plays a film on `/film`. The last viewer leaves, and after a while the channel goes offline. Ben opens it the next morning. The service wakes the channel and Ben sees the film. If Ana has stopped it on purpose, Ben's client says that the channel is offline, waits, and shows the picture when she starts it again. Cal has no access. His request changes nothing.

## Proposed change

1. A broadcast channel is `live` or `offline`. `live` means it is sending. `offline` means it is working as intended and sending nothing.
2. `connect` returns the `state`. Both are successful answers.
3. A listener can open an offline channel. The response stays open and carries nothing until the channel is live.
4. A service can wake a channel when an authenticated listener with access connects. A request without access must never wake it.
5. `unavailable` keeps its meaning: something is wrong and retrying may help.

When and why a channel goes offline or wakes is the service's choice. Pausing a film is not a protocol state. A paused channel can stay live and send a still picture.

## Alternatives

- **Keep every broadcast running.** One state. It wastes the most on the channels nobody uses.
- **Use `unavailable` for both.** No change. Clients must guess whether to wait.
- **Add `paused`.** Matches a player's buttons. It has no meaning for a camera or a conversation, and a listener needs to do nothing different.
- **Close the request and have clients poll.** No idle connections. The picture then arrives a polling interval late.

## Compatibility

Nothing is released. An older client ignores `state`, opens the URL and waits for data, which is correct. It would fail only if it gives up on a quiet response.

## Security and privacy

`state` reveals whether something is being sent, so `connect` still requires `read`. Waking uses resources. A service should limit how often an identity can do it, and an idle channel should go offline again. Quiet connections also use resources and end when access does.

## Evidence

The [conformance cases](../spec/conformance/README.md#channel-state) cover waking, waiting, going offline and a request without access. An intermediary that closes quiet connections would make waiting unreliable and argue for a periodic signal.

## Review

Neal described the offline state on 2026-12-21 and left the trigger to each service. No objections recorded.

## Decision

2026-12-21. Neal Riley accepted this proposal, after it was built and [tried with two AI apps](../docs/integrations/2026-12-21-controlled-film-on-tailscale.md). No reasons beyond the case made above were recorded. No dissent was raised, and nobody outside the project has reviewed the design. It changes one rule of [delivery](delivery.md). The rest of that decision stands.

## Follow-up

- [Delivery draft](../spec/draft/delivery.md#channel-state)
- [Trial with an AI app](../docs/integrations/2026-12-21-controlled-film-on-tailscale.md)
- Changes one rule of [delivery](delivery.md)
- [Where a channel starts when it wakes](on-wake.md) adds to it
