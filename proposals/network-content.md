---
id: network-content
status: accepted
---

# What a network can see and carry

## Problem

The draft said that the root "MUST NOT carry the content of another service's channels". It had two recorded reasons: the root "would then pay for all media traffic and see all content" ([first exchange](first-exchange.md#alternatives)).

**The rule did not keep content from the network.** The network signs every token, and a service accepts any token with that signature. The operator could always act as any identity at any service, also as its owner, and read every channel. The rule suggested a protection that nobody had.

It also stopped something useful. A page inside an AI app can reach only the app, and the app only the network, so the page could control a film but not show it.

## Example

Ana asks her AI app what the cinema is playing. A page shows the film with its buttons, and she watches in the conversation. The picture comes through the network, because the app has no other way to the cinema. On the Mac she opens a player, which connects to the cinema directly.

Ben wants to offer a private channel on Ana's network. The draft tells him that Ana, who runs it, can see what passes through. He decides whether he trusts her with it.

## Proposed change

1. The people who run a network can see everything that passes through its channels. The draft says so plainly, and offers no protection from them.
2. The root MAY carry the content of a service's channels in the requests and answers that it forwards.
3. The service still decides who gets the content, exactly as for a direct request.
4. The root MAY limit the size of an answer that it passes on. A larger one gives `unavailable`.
5. A client that can reach the service SHOULD open media there. `connect` works as before.

This replaces one sentence of [first exchange](first-exchange.md#proposed-change) ("It does not carry channel content") and the first sentence of point 5 in [operations that a service adds](service-operations.md#proposed-change). The rest of both stays: the root forwards access requests, `connect` and a service's own operations, and nothing else.

## Alternatives

- **Keep the rule.** The root stays small. It still implies a privacy that the design does not have, and a page in an AI app can never show a channel.
- **Allow it only for pages, service by service.** An earlier version of this proposal, on 2026-12-22. It treated carrying content as an exception that needs protection, when the network can see the content anyway.
- **Protect content from the network.** Encrypt between the service and each client, with keys that the network does not hold. This would be a real protection. It needs a way to exchange keys that the network cannot interfere with, and an AI app could not take part. Nothing here prevents it later.
- **Forward every standard operation.** A client could then read any channel through the root. The root would be asked to pass on access decisions, and no client needs it yet.

## Compatibility

Nothing is released. No message, field or error changes, so the revision stays `draft-2026-12-21.3`. A root that carries no content still conforms. Clients and services need no change.

A service's owner who relied on the old sentence was not protected by it. They should read the new one before they offer something private on a network that someone else runs.

## Security and privacy

**Joining a network means trusting the people who run it with everything said there.** This was true before. Now the draft says it.

Content in the root can also reach its logs, its memory and anyone who breaks into it. Before, an attacker needed to use the root's key first. The reference root does not log or keep what it passes on. An app that shows a page sees the content too.

One person watching through the root uses as much of it as many ordinary requests. A busy network can slow down for everyone, so an operator should watch the load.

## Evidence

- `reference/` passes content on, and the cases [OPS-8 and OPS-9](../spec/conformance/README.md#service-operations) cover rights and the size limit.
- [One trial](../docs/integrations/2026-12-22-video-in-an-ai-app.md): a person watched video with sound inside the ChatGPT desktop app.
- [What it cost](../docs/integrations/2026-12-22-video-in-an-ai-app.md#what-it-cost): 6.5% of a processor core for one viewer of an easy picture, and 41% for eight. Drawing the picture was cheap for the person's computer.

The trial had one owner for everything, and at most eight viewers. A network where owners of services object to the operator's view, or where a few viewers slow everyone, would count against this design.

## Review

On 2026-12-22 the founding maintainer rejected the narrower version. His reasons: whoever runs the network has a level of control over all of it, so the draft should assume that the network can and should see the traffic in its channels, and the cost is acceptable. The draft text follows that direction. Nobody outside the project has reviewed it.

The strongest objection is that a rule against carrying content, even without protection behind it, discourages an operator from looking. Open questions: should a network have to tell people when it keeps or inspects content? Should a client say who runs a network before a person joins?

## Decision

2026-12-22. Neal Riley accepted this proposal, after the draft text and the reference followed it. His reasons are the ones recorded in the review: the people who run a network control it, so it should be assumed to see the traffic in its channels, and the cost of carrying it is acceptable. No dissent was raised. The objection and the open questions above remain.

It replaces one sentence of [first exchange](first-exchange.md) and the first sentence of point 5 in [operations that a service adds](service-operations.md). Both stay accepted otherwise.

## Follow-up

- [Operations](../spec/draft/operations.md#network-root) and [what a network can see](../spec/draft/identity-and-access.md#what-a-network-can-see) in the draft
- [Trial in the ChatGPT desktop app](../docs/integrations/2026-12-22-video-in-an-ai-app.md)
- Related: [views that an AI app shows](views.md)
