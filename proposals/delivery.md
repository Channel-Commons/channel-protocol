---
id: delivery
status: accepted
---

# Queue and broadcast delivery

## Problem

Two readers of a queue can lose or repeat work if nobody defines when an item is consumed. A listener who joins a broadcast late does not know whether to expect earlier content. An independent client needs the same answer from every provider.

## Example

A queue holds A then B. Reader 1 pulls A and disconnects before confirming it. Reader 2 pulls B. After the lease ends, the next reader gets A again. On a broadcast that sent three items before a listener joined, that listener receives the fourth.

## Proposed change

**Queue.** The service sets one mode for the whole channel. With `remove`, readers compete and each item is consumed once. With `retain`, every reader moves through all items at its own pace. Pulling leases an item. Acknowledging the lease consumes it. An item whose lease ends without acknowledgement becomes available again in its original place. Delivery is therefore at least once, and a reader may see an item twice. Inspecting a queue changes nothing.

**Broadcast.** The service sends whether or not anyone listens. A listener receives what is sent after it joins, and nothing earlier. Numbered items let a listener notice a gap. A listener that cannot keep up is disconnected so that it never slows the sender.

**Media.** A media broadcast is one HTTPS response that starts at the next point where decoding can begin. Channels cut from one source share a timeline so a client can line them up. A queued clip is a queue item, and it is consumed by acknowledgement however it was transferred.

## Alternatives

- **Consume on read.** One step fewer. A dropped connection loses the item.
- **Reader chooses the mode on each pull.** Flexible. One reader could remove items that another expected to keep.
- **Replay recent broadcast items to late listeners.** Friendlier for chat. It blurs the line between the two delivery types. A service that wants history can offer a queue.
- **HLS or WebRTC for media.** HLS suits large audiences and browsers but turns push into repeated pulls. WebRTC has lower delay and needs session negotiation. Either could be added as another way to connect.

## Compatibility

Nothing is deployed. `connect` names the transport, so a client can refuse one it does not know.

## Security and privacy

A reader who never acknowledges can hold an item for the length of a lease. Leases are limited to five minutes. Inspecting a queue shows who wrote each item, so it requires `read`. Slow listeners and long streams use service resources. Limits per identity are left to the service.

## Evidence

The [conformance cases](../spec/conformance/README.md) cover competing readers, separate readers, a lost acknowledgement, late joining and a slow listener. A workload that cannot tolerate repeats would need a stronger guarantee than this one.

## Review

No objections recorded. Open question: should a reader be able to return an item early, before its lease ends?

## Decision

2026-12-21. Neal Riley accepted this proposal. He recorded no reasons beyond the case made above. No dissent was raised, and nobody outside the project has reviewed the design. The open question above remains.

## Follow-up

- [Delivery draft](../spec/draft/delivery.md)
- [Trial between two machines](../docs/integrations/2026-12-21-film-broadcast-on-tailscale.md)
- 2026-12-21, answer to the open question. Nothing is added. If a reader fails, its lease ends and the item is available again. A reader that is running but cannot handle an item leaves others waiting for the rest of the lease, 30 seconds by default. Handing it back early would save that wait, and every service would have to implement it. No service here has readers that compete. Reopen this when one does. Sending a result back is separate: write a new item that names the original, as registration replies do
- [Channel state](channel-state.md) proposes a change to the rule that a broadcast always runs
