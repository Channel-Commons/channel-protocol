---
id: stream-types
status: accepted
---

# Channel stream types

## Problem

A provider with a film or a camera has picture and sound that belong together. If each channel carries only video or only audio, every viewer must open two channels and line them up, and the simplest use becomes the hardest. A viewer should be able to play a film from one channel.

## Example

A service broadcasts a film on `/video`. One client plays picture and sound. A second client, on a slow connection, takes only the sound. Success means both clients use the same channel and the second receives no picture data.

## Proposed change

Each channel has exactly one stream type.

| Type | Carries |
| --- | --- |
| `audiovideo` | Picture and sound on one timeline |
| `video` | Picture only |
| `audio` | Sound only |
| `text` | Text, including captions and application messages |

A client of an `audiovideo` channel can ask for `video` or `audio` alone. The service then sends only that part. Asking for a part that the channel does not carry is `invalid_request`. Codecs and containers stay outside the protocol. A service states the media type it sends.

## Alternatives

- **Three types, no combined type.** The earlier working model. Smallest vocabulary, but every film needs two channels and client-side synchronisation.
- **Let `video` include sound.** No new type. A client could not tell from the record whether to expect sound.
- **Any set of types per channel.** Most flexible. Clients would need to handle every combination, including captions, before playing anything.

## Compatibility

Nothing is deployed. A client that meets an unknown stream type can still list the channel and should not try to play it. Separate `video` and `audio` channels remain valid and can share a timeline.

## Security and privacy

One grant covers both parts of an `audiovideo` channel. A provider that must allow sound but not picture needs separate channels.

## Evidence

The [conformance cases](../spec/conformance/README.md) check that each part contains only its own tracks. Finding that clients commonly need separate grants for picture and sound would argue for keeping them apart.

## Review

Neal proposed the combined type and the names on 2026-12-21, replacing the earlier three-type model. No objections recorded.

## Decision

2026-12-21. Neal Riley accepted this proposal. He recorded no reasons beyond the case made above. No dissent was raised, and nobody outside the project has reviewed the design.

## Follow-up

- [Records](../spec/draft/records.md#channel) and [delivery](../spec/draft/delivery.md#media)
- [Trial between two machines](../docs/integrations/2026-12-21-film-broadcast-on-tailscale.md)
