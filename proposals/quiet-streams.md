---
id: quiet-streams
status: draft
---

# Filler on a quiet stream

## Problem

A listener may open an offline channel. The service "MUST accept the request and send nothing until the channel is live" ([channel state](../spec/draft/delivery.md#channel-state)). Between them there is often a load balancer or a content network, and these close a response that carries no bytes for a while. On AWS that is after 120 seconds with CloudFront, unless AWS raises it, and after 4,000 at most with a load balancer ([sources](../docs/research/aws.md#options)).

The listener then sees a broken transfer. It cannot tell this from a fault, although [channel state](channel-state.md) was added to make that difference clear. The service cannot prevent it, because the rule forbids the one thing that would help.

## Example

Ana's cinema is offline. Ben opens it and waits. After two minutes the content network cuts the response, and his player reports an error or starts again, every two minutes, all evening.

With this change the service sends a few empty bytes every half minute. Ben's player shows that it is waiting. Ana starts the film an hour later and the picture appears in the same response.

## Proposed change

1. While an open broadcast has nothing to send, the service SHOULD send filler at least every 30 seconds.
2. Filler has a fixed form for each transport, and nothing else is allowed.
   - `sse`: a comment line, which begins with a colon.
   - `http-fmp4`: an empty `free` box, before the initialisation segment or between two whole fragments.
3. A client MUST ignore filler. It does not mean that the channel is live, it does not start a timeline and it does not change `sequence`.
4. "Send nothing until the channel is live" becomes "send no item and no media until the channel is live".

Case STA-3 then expects "no item and no media" where it says "no data".

## Alternatives

- **Keep the rule and have clients open the channel again.** Works today. Every client must treat a broken transfer as normal, and a real fault then looks the same.
- **Close the response on purpose after a time and say so.** Clear, but it needs a new message, and the picture can arrive late.
- **Rely on keepalive packets of the connection.** They cost nothing. They do not help with anything that counts bytes, such as CloudFront or an Application Load Balancer.
- **Ask providers for longer limits.** Only for those who can, and there is always a limit.

## Compatibility

Nothing is released. No field or error changes. A service that sends no filler still conforms.

A client that hands the bytes to a decoder needs no change if the decoder skips `free` boxes, as the MP4 format allows. A client that takes the first byte as proof that the channel is live would be wrong for as long as it waits. Whether this needs a new revision is part of the decision.

## Security and privacy

Filler shows someone who can watch the encrypted traffic that a listener is still connected. The open connection shows that already. It carries nothing else. A waiting stream still ends within 5 seconds when access does.

## Evidence

Tried on 2026-12-26 on one computer:

- A proxy that closes silent responses cut the stream. `curl` reported an incomplete transfer, and Go `unexpected EOF`.
- An MP4 with empty `free` boxes before the start and between fragments gave the same 180 frames in `ffmpeg`, with the same hash and no warning. `reference/` and its Mac player read the same fragments and times.
- A `free` box inside a fragment moves the media data and breaks decoding. That is why point 2 allows it only between fragments.
- The reference already sends a comment every 15 seconds on text streams.

- On 2026-12-27, through CloudFront, a response that sent its headers and then nothing was cut after 120 seconds. `curl` reported an error over HTTP/1 and over HTTP/2. With a comment every 100 seconds the same response finished normally.

Missing: browsers. A browser that refuses a `free` box before the initialisation segment would count against point 2.

## Review

Pending.

## Decision

## Follow-up
