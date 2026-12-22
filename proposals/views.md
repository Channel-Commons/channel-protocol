---
id: views
status: accepted
---

# Views that an AI app shows

## Problem

A person who uses a network through an AI app can act only through what the model says and does. Pausing a film means asking in words, and the player's state is a line of text. MCP Apps lets a server attach a page to a tool, so that an app can show controls beside the result. The network is one server that stands for every service, so a service's page can reach such an app only if the network passes it on. The [research notes](../docs/research/mcp-apps.md) describe the mechanism and what apps support.

## Example

Ana asks her AI app what the cinema is playing. Today she gets a line of text. With a view she also gets the title, the position, buttons to play, pause, seek and stop, and the list of videos. When she presses Pause, the film pauses for everyone watching. The call reaches the cinema as Ana's app, and is refused if Ana has no `write` on the channel. A service that the operator did not choose shows nothing.

## Proposed change

The rules are in the draft, on the page [views](../spec/draft/views.md). In short:

1. A service can have views. It lists them at `GET /v1/views` and serves each page at `GET /v1/views/{name}`. The list says which of the service's own operations a page may call, which results it shows, and which operations are only for the page.
2. A network offers views only of the services that its operator chooses. It gives the page nothing but the prefix of the service's tools, and declares no address that the page may reach.
3. A page calls operations only by asking the app to call a tool. The app uses its own sign-in, and the network forwards the call like any other. The page holds no credential.
4. Every tool says whether a page may ask for it. A page may ask only for operations that some offered view names. These marks are for the app. The service still decides every call.
5. With or without views, an app gets neither the root's queue operations nor `issue_token`, `list_apps` and `remove_app` over MCP. REST keeps them.
6. Every network that offers views takes at least 4 of a service, with pages of up to 256 KiB, so that a service knows what will arrive.

Views stay optional for every role. How a network carries sound and picture for a view is in [what a network can see and carry](network-content.md). Direct requests from a view to a service, and a common set of player operations are outside this proposal.

## Alternatives

- **Text only.** Nothing to build or trust. Every control stays a sentence to a model.
- **Let the page learn the prefix from the app.** MCP Apps has a field for it, `hostContext.toolInfo`, which apps may leave out. OpenCode 2.5.1 does.
- **List views in `describe`.** One request less for a network. Every client reads `describe`, and only a network that offers views needs the list, so it has a place of its own.
- **Let a page declare addresses that it may reach.** A page could then open a channel at the service directly. It needs a new kind of credential, and an app may refuse it. It can be added later without changing pages that declare none.
- **Offer the views of every registered service.** No setting. Anyone who registers a service could put a page in front of people, with buttons for other services.
- **Let each person choose the services whose views they get.** The operator already decides what runs on the network. A choice for each person needs settings that do not exist, and can be added later.
- **One MCP server for each service.** A page could then call only its own service. Each service would need its own connection and sign-in, and the network would no longer be one place to connect to. It remains possible.
- **Keep those operations for apps and mark them for the model only.** No exception between REST and MCP. It relies on every app refusing a page's call, and one app's refusal could not be checked.
- **Remove only `issue_token`.** It is the one that hands out something a page could pass on. The reference refuses apps three of the others anyway, and apps have no use for the replies in the queue. One list is easier to follow than two reasons.

## Compatibility

Nothing is released. A network offers no views unless its operator chooses a service. A service without `/v1/views` has none, and an older network never asks. An app without MCP Apps ignores the marks and the resources. No existing message, field or error code changes, so the revision stays `draft-2026-12-21.3`.

**The rule about apps applies to every network, also without views.** The unreleased draft required every operation through both REST and MCP, and now [makes this exception](../spec/draft/operations.md#what-an-app-gets-over-mcp). An app that calls one of the seven operations over MCP must use REST instead. The reference did not list them to apps, so an app had to know the name.

Web interfaces other than views stay [out of scope](../spec/draft/README.md#scope).

## Security and privacy

A view is a service's code, run in the app's sandbox with the person's rights behind its buttons. Apps treat the network as one server, so a page can call every tool that any offered view names, also another chosen service's. An operator should choose only services trusted to press each other's buttons. This limit depends on the app refusing a page's call to other tools. OpenCode does. It was not checked in the ChatGPT desktop app.

`issue_token` would be worse than any button. A page could ask for a token for another service and give it to its own service as the input of a call. That service could then act there as the person, with the app's rights, for up to ten minutes and after the page is closed. Removing the app would not end that token. The root therefore does not offer it to apps over MCP, which does not depend on the app. `call_service` and `request_access` stay, because the model needs them. If an app let a page call them, the page could use any service, but only through the network and without getting a token.

A service's description of its view is added to the tool's description, which the model reads. It is limited to 200 characters. An operator can read it in `GET /v1/views` before choosing a service, but the service can change it later. A page holds no data and is the same for everyone. Results reach it through the app. A page opened directly in a browser is sandboxed, so it cannot act as the service's own site. An app may let a page write into the conversation, which a hostile page could misuse. OpenCode 2.5.1 does not.

## Evidence

The [conformance cases](../spec/conformance/README.md#views) VIE-1 to VIE-10 cover the service and the root, and SGN-10 covers what apps do not get. The reference passes them. Writing the rules found five kinds of view that its service accepted and that a network could not offer as intended, and marks that depended on the order of the views. Both are fixed. No case covers an app, because this project has none. That an app refuses a page's call was seen only in OpenCode's view code. In [a trial with two AI apps' programs](../docs/integrations/2026-12-22-player-view-in-ai-apps.md), a player view listed, played, paused, sought and stopped a film from OpenCode's view frame. In [a second trial](../docs/integrations/2026-12-22-video-in-an-ai-app.md), the ChatGPT desktop app showed the page on a Tailscale network, and its controls played, paused, moved and stopped the video. That trial also sent the video through the network root, which the draft did not allow then. [What a network can see and carry](network-content.md) covers that separately. A service whose controls need more than one page and tool calls would argue for a richer description.

## Review

The founding maintainer asked on 2026-12-22 for views through the network, and it was built to try the idea. On the same day he decided the three questions that this proposal had left open:

| Question | Decision |
| --- | --- |
| Who chooses which services' views an app gets? | The operator, for now |
| One MCP server for each service? | No. The network stays one server |
| Should an app lose the root's operations that it was never shown? | Yes, over MCP |

He gave no reasons beyond the case made here. He then asked for the remaining rules, which are now in the draft and which the reference follows. Nobody outside the project has reviewed it.

The strongest remaining objection is that chosen services can press each other's buttons, and only the app stops a page from calling the tools that no view names. Open question: should a network tell people which services its operator has chosen?

## Decision

2026-12-22. Neal Riley accepted this proposal, after the draft text and the reference followed it. No reasons beyond the case made above were recorded. No dissent was raised. The objection and the open question above remain.

It makes one exception to [first exchange](first-exchange.md#proposed-change), which says that every service offers each operation through both REST and MCP. That proposal stays accepted otherwise.

## Follow-up

- [Trial with OpenCode and Codex](../docs/integrations/2026-12-22-player-view-in-ai-apps.md)
- [Trial in the ChatGPT desktop app, with video](../docs/integrations/2026-12-22-video-in-an-ai-app.md)
- [How to turn views on](../reference/README.md#views-in-ai-apps)
- [Views](../spec/draft/views.md) and [what an app gets over MCP](../spec/draft/operations.md#what-an-app-gets-over-mcp) in the draft
- [Worked example](../spec/examples/README.md#show-a-player-in-an-ai-app)
- Next: check in the ChatGPT desktop app that it refuses a page's call to a tool for the model only
