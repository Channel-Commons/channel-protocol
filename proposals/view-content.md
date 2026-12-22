---
id: view-content
status: draft
---

# Channel content in a view

## Problem

A [view](views.md) can control a film but cannot show it. The page can reach only the app, and the app reaches only the network. The draft says that the root [MUST NOT carry the content of another service's channels](../spec/draft/operations.md#network-root), so the picture has to be somewhere else.

The rule has two recorded reasons. [First exchange](first-exchange.md#alternatives) rejected relaying because the root "would then pay for all media traffic and see all content". [Operations that a service adds](service-operations.md#proposed-change) kept the rule. Neither gives the cost of drawing the picture as a reason.

## Example

Ana asks her AI app what the cinema is playing. The page shows the film with its buttons, and she watches in the conversation. Ben runs a larger network and leaves this off. His members get the same page with the buttons only, and watch in a player that connects to the cinema directly.

## Proposed change

1. A network MAY carry a channel's content in the answer to an operation that a view declares for its page only. It is off unless the operator turns it on, for each service. Everything else about the rule stays.
2. The service decides as if it had been asked directly. The person needs `read` on the channel.
3. The network sets a limit on how much it carries, and refuses more with an error that the page can show. The page MUST keep its controls without the picture.
4. An answer SHOULD hold the content once. The trial's answers held it twice.
5. A network that carries content says so in `describe`, so that a service's owner can know before listing it there.
6. Clients that can reach a service still connect to it directly.

The sentence in the draft would become:

> The root MUST NOT carry the content of another service's channels, except in the answer to an operation that a view declares for its page only, for services whose content the network's operator has chosen to carry.

**This depends on [views](views.md), which is also a draft.** The specification has no views yet, so the sentence cannot change before that proposal is accepted.

## Alternatives

- **Keep the rule.** The root stays small and sees nothing. A page is a remote control, and people watch on another device or in a player.
- **Drop the rule.** Shorter. Every client could then use the root for everything, which brings back both reasons against it.
- **Let the page reach the service directly.** No cost for the root. It needs a new narrow credential, cross-origin permission and an app that lets a page reach a private address. [Untested in any app](../docs/research/mcp-apps.md#live-straight-from-the-service).
- **Still pictures or short clips only.** Far less traffic. It would still need this exception.

## Compatibility

Nothing is released. A network that does not turn this on behaves as before. The rule is not enforced today: the reference network passes on whatever a service answers to its own operation, up to 4 MiB, without knowing whether it is content.

## Security and privacy

**The root sees what it carries**, and so does the app that shows the page. In the trial one person owned the network and the service. Where they differ, the service's owner has to trust the operator with the content, which the rule avoids today. The network should not log or keep it.

One viewer can use as much of the root as many ordinary requests, so without a limit a few pages could slow the network for everyone. An app that ignores the page-only mark could put the content in front of the model.

## Evidence

[One trial](../docs/integrations/2026-12-22-video-in-an-ai-app.md) in the ChatGPT desktop app, with its [cost](../docs/integrations/2026-12-22-video-in-an-ai-app.md#what-it-cost).

| Question | Answer so far |
| --- | --- |
| Can it work? | Yes, for one person on one app, for up to 54 seconds |
| Is drawing it expensive? | No. 11 to 16% of one processor core on a laptop |
| Is carrying it expensive for the root? | For one or two viewers, no. It grows with every viewer, and eight viewers of an easy picture used 41% of a core |
| Is it acceptable that the root sees the content? | Not tested. Both had one owner |

It would count against this design if a few viewers slowed other requests on a small server, or if owners of services on someone else's network objected.

## Review

The founding maintainer asked on 2026-12-22 whether the trial shows that the rule can change. Review is pending. Open questions: what limit suits a small network? Should the service's owner, and not only the operator, have to agree? Is the exception worth its cost if pages can later reach services directly?

## Decision

## Follow-up

- [Trial in the ChatGPT desktop app](../docs/integrations/2026-12-22-video-in-an-ai-app.md)
- If accepted: the sentence in the [draft](../spec/draft/operations.md#network-root), the field in `describe`, conformance cases for the limit and for content that a page did not ask for, and answers that hold the content once
