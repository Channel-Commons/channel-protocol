---
id: service-operations
status: accepted
---

# Operations that a service adds

## Problem

The draft can deliver a film but cannot pause it. Every service with something to control must invent an interface outside the protocol, and an AI app that has found the service through the network still needs a separate connection and sign-in for each one.

## Example

Ana's cinema adds the operations `play` and `pause`, which act on `/film`. An AI app connected only to the network finds them, sees what input they take, and asks the network to call `play`. The network passes the request to the cinema as Ana. The film starts for everyone who is watching. Ben can watch but has no `write` on `/film`. His `pause` is refused with the same code whether he asks the cinema or the network.

## Proposed change

1. A service can offer its own operations. It lists them in `describe` beside the standard ones, with their input, the channel they act on, the right they need and whether they only read.
2. They follow the existing rules. They work the same through REST and MCP, use the same tokens and give the same errors.
3. `write` on a broadcast channel covers controlling what it sends. No new right is added.
4. The network gains `call_service`. It passes one of a service's own operations on for the caller and returns the answer unchanged. The service decides exactly as if it had been asked directly.
5. The network still carries no channel content. Standard operations that read or decide are not passed on, except the access and connection requests that already are.

The meaning of a service's operations is outside the protocol. A later proposal can standardise a set, such as players, once several exist.

## Alternatives

- **Send commands through a queue.** No new idea. The caller needs an immediate answer, and a command that waits for an hour is worse than one that fails.
- **Standardise a player now.** Any client could show buttons. One service is not enough to know what players share.
- **Connect apps to every service directly.** No forwarding. Each service means another sign-in and another connection to maintain. It remains possible.
- **Let the network pass on everything.** Shorter rule. The network would see queue content and could be asked to decide access.

## Compatibility

Nothing is released. A client that does not know an operation ignores it. An operation name cannot be one that the draft uses, so a later standard operation could collide with an existing one. Such a change needs a new revision.

## Security and privacy

The network already issues tokens for its identities, so passing a request on gives it no new power. It must issue a new token for the service and never pass on the one it received. Descriptions come from the service and are read by AI apps, so a hostile service could try to instruct the app through them. Apps should ask before calling anything that is not read-only, and a network should let an identity choose which services its apps see once it hosts services that the identity does not trust.

## Evidence

The [conformance cases](../spec/conformance/README.md#service-operations) compare direct and passed-on calls, including refusals. A service whose operations cannot be described by an input schema and one channel would argue for a richer description.

## Review

Neal asked on 2026-12-21 for a stream that an AI app can control through the network. No objections recorded. Open question: should operations be able to report progress?

## Decision

2026-12-21. Neal Riley accepted this proposal, after it was built and [tried with two AI apps](../docs/integrations/2026-12-21-controlled-film-on-tailscale.md). No reasons beyond the case made above were recorded. No dissent was raised, and nobody outside the project has reviewed the design. The open question above remains.

## Follow-up

- [Trial with an AI app](../docs/integrations/2026-12-21-controlled-film-on-tailscale.md)
- [Operations draft](../spec/draft/operations.md#a-services-own-operations)
- 2026-12-22: [what a network can see and carry](network-content.md), in review, would replace the first sentence of point 5
