---
id: held-bytes
status: draft
---

# Bytes that a proxy still holds

## Problem

When access is withdrawn, a service "MUST end open streams that rely on it within 5 seconds" ([grants](../spec/draft/identity-and-access.md)). Between a service and its listeners there is often a load balancer or a content network. These take bytes faster than a slow listener reads them, and go on delivering what they hold after the service has closed the stream. The service cannot see how much that is, and cannot call it back.

The rule does not say whether those bytes count. Case MED-9 looks at the listener's side, so with such a proxy it fails.

## Example

Ben watches Ana's channel over a slow connection. Ana withdraws his access. The service closes the stream at once and sends nothing more. Ben still receives about 1 MB of film from just before that moment, for 20 seconds or longer.

Success is a rule under which an observer can say whether this service conforms.

## Proposed change

1. Within 5 seconds of a withdrawal the service MUST have stopped sending, MUST throw away what it holds itself, and MUST close the stream so that it does not look like a normal end.
2. Nothing that was written to the channel after the withdrawal may reach that listener, however slow they are.
3. Bytes that the service handed to another party before the withdrawal can still arrive. An operator who puts such a party in front of a service SHOULD publish how much it can hold.

MED-9 then checks points 1 and 2, and measures the rest.

## Alternatives

- **Keep the rule as it reads, and count every byte.** The strictest, and the clearest for a listener. Services that send media then cannot use an ordinary load balancer or content network. They need a connection that reaches the service itself, which was tried and works.
- **Say it only for media.** A deliberately slow listener of text has the same effect.
- **Have listeners confirm what they received.** The service would know what is held, but `http-fmp4` is one response with no way back.
- **Encrypt each fragment and stop giving out keys.** Ends access at once anywhere. It is a new transport and new work for every client.

## Compatibility

Nothing is released. No message changes. A service that conforms today still does. Whether this needs a new revision is part of the decision.

## Security and privacy

The listener had access to everything they still receive when it was sent. Point 2 keeps it that way. What changes is the promise to the owner: "within 5 seconds" becomes "nothing new, and the rest runs out". An owner who withdraws access to stop something on screen at once would notice.

## Evidence

Measured on 2026-12-27 against one container in London. A listener with a receive buffer of 8 KB read 20 or 60 KB a second from a stream of 300 KB a second. The stream was cut after 10 seconds. ([All results](../docs/research/aws.md#measured-on-aws))

| In between | Last byte after the cut |
| --- | --- |
| CloudFront and a load balancer | 40 s, and more than 45 s |
| Application Load Balancer | 18 to 24 s, and more than 45 s |
| Network Load Balancer that handles TLS | 20 to 29 s, and more than 45 s |
| Network Load Balancer that passes TCP through | 3.7 s and 8.9 s |
| The same, with a small send buffer and a reset by the service | 1.4 s and 4.1 s |

No byte in any run had been sent after the cut. A hard reset by the service changed nothing where the party in between ends the connection itself.

Missing: other providers, and what owners expect.

## Review

Pending.

## Decision

## Follow-up
