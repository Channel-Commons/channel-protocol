---
id: views
status: draft
---

# Views that an AI app shows

## Problem

A person who uses a network through an AI app can act only through what the model says and does. Pausing a film means asking in words, and the player's state is a line of text. MCP Apps lets a server attach a page to a tool, so that an app can show controls beside the result. The network is one server that stands for every service, so a service's page can reach such an app only if the network passes it on. The [research notes](../docs/research/mcp-apps.md) describe the mechanism and what apps support.

## Example

Ana asks her AI app what the cinema is playing. Today she gets a line of text. With a view she also gets the title, the position, buttons to play, pause, seek and stop, and the list of videos. When she presses Pause, the film pauses for everyone watching. The call reaches the cinema as Ana's app, and is refused if Ana has no `write` on the channel. A service whose views the operator did not list shows nothing.

## Proposed change

1. A service MAY have views. It lists them at `GET /v1/views`, each with a name, a description, the operations its page may call and the operations whose result it shows. It serves each page at `GET /v1/views/NAME`, and as an MCP resource `ui://SERVICE/NAME`.
2. A network offers views only for the services its operator lists. It reads them with the service's description, limits their number and size, and puts `SERVICE__` before the operation names. It declares no origins for a page, so the page can reach nothing but the app that shows it.
3. A page calls operations only by asking the app to call a tool. The app sends the call with its own sign-in, and the network forwards it as before, with a new token marked `act`. The page holds no credential.
4. While views are on, every tool that no view declared is for the model only (`"visibility": ["model"]`). With or without views, an app gets neither the root's queue operations nor `issue_token`, `list_apps` and `remove_app` over MCP. A call to one of them fails like a call to an unknown tool. REST keeps them.
5. A network puts the tool prefix into the page where the page has `<meta name="channel-tool-prefix" content="">`.

Views stay optional for every role. How a network carries sound and picture for a view is in [what a network can see and carry](network-content.md). Direct requests from a view to a service, and a common set of player operations are outside this proposal.

## Alternatives

- **Text only.** Nothing to build or trust. Every control stays a sentence to a model.
- **Let the page learn the prefix from the app.** MCP Apps has a field for it, `hostContext.toolInfo`, which apps may leave out. OpenCode 2.5.1 does.
- **List views in `describe`.** One request less. The draft names every field of that record, so this belongs with acceptance.
- **Offer the views of every registered service.** No setting. Anyone who registers a service could put a page in front of people, with buttons for other services.
- **Let each person choose the services whose views they get.** The operator already decides what runs on the network. A choice for each person needs settings that do not exist, and can be added later.
- **One MCP server for each service.** A page could then call only its own service. Each service would need its own connection and sign-in, and the network would no longer be one place to connect to. It remains possible.
- **Keep those operations for apps and mark them for the model only.** No exception between REST and MCP. It relies on every app refusing a page's call, and one app's refusal could not be checked.
- **Remove only `issue_token`.** It is the one that hands out something a page could pass on. The reference refuses apps three of the others anyway, and apps have no use for the replies in the queue. One list is easier to follow than two reasons.

## Compatibility

Nothing is released. A network lists no views unless told to, and then behaves as before. A service without `/v1/views` has none. An older network never asks for it. An app without MCP Apps ignores the added metadata and resources. The reference limits are 4 views for each service and 256 KiB for each page.

**The rule about apps applies to every network, also without views.** The unreleased draft required every operation through both REST and MCP, and now [makes this exception](../spec/draft/operations.md#what-an-app-gets-over-mcp). An app that calls one of the seven operations over MCP must use REST instead. The reference did not list them to apps, so an app had to know the name. No message, field or error code changes, so the revision stays the same.

The rest of this proposal is not in the draft, which leaves web interfaces [out of scope](../spec/draft/README.md#scope). Accepting it means changing that.

## Security and privacy

A view is a service's code, run in the app's sandbox with the person's rights behind its buttons. Apps treat the network as one server, so a page can call every tool that any offered view declared, also another listed service's. An operator should list only services trusted to press each other's buttons. This limit depends on the app refusing a page's call to other tools. OpenCode does. It was not checked in the ChatGPT desktop app.

`issue_token` would be worse than any button. A page could ask for a token for another service and give it to its own service as the input of a call. That service could then act there as the person, with the app's rights, for up to ten minutes and after the page is closed. Removing the app would not end that token. The root therefore does not offer it to apps over MCP, which does not depend on the app. `call_service` and `request_access` stay, because the model needs them. If an app let a page call them, the page could use any service, but only through the network and without getting a token.

A service's description of its view is added to the tool's description, which the model reads. It is limited to 200 characters. A page holds no data and is the same for everyone. Results reach it through the app. A page opened directly in a browser is sandboxed, so it cannot act as the service's own site. An app may let a page write into the conversation, which a hostile page could misuse. OpenCode 2.5.1 does not.

## Evidence

`reference/tests/views_test.go` checks the offer, the list, the guard and the refusals. The rule about apps has a [conformance case](../spec/conformance/README.md#identification), SGN-10, which fails on the earlier reference without views. In [a trial with two AI apps' programs](../docs/integrations/2026-12-22-player-view-in-ai-apps.md), a player view listed, played, paused, sought and stopped a film from OpenCode's view frame. In [a second trial](../docs/integrations/2026-12-22-video-in-an-ai-app.md), the ChatGPT desktop app showed the page on a Tailscale network, and its controls played, paused, moved and stopped the video. That trial also sent the video through the network root, which the draft did not allow then. [What a network can see and carry](network-content.md) covers that separately. A service whose controls need more than one page and tool calls would argue for a richer description.

## Review

The founding maintainer asked on 2026-12-22 for views through the network, and it was built to try the idea. On the same day he decided the three questions that this proposal had left open:

| Question | Decision |
| --- | --- |
| Who chooses which services' views an app gets? | The operator, for now |
| One MCP server for each service? | No. The network stays one server |
| Should an app lose the root's operations that it was never shown? | Yes, over MCP |

He gave no reasons beyond the case made here. The draft and the reference follow the third decision. These answers do not accept the proposal, whose review is pending. Nobody outside the project has reviewed it.

The strongest remaining objection is that listed services can press each other's buttons, and only the app stops a page from calling the tools that no view declared.

## Decision

## Follow-up

- [Trial with OpenCode and Codex](../docs/integrations/2026-12-22-player-view-in-ai-apps.md)
- [Trial in the ChatGPT desktop app, with video](../docs/integrations/2026-12-22-video-in-an-ai-app.md)
- [How to turn views on](../reference/README.md#views-in-ai-apps)
- [What an app gets over MCP](../spec/draft/operations.md#what-an-app-gets-over-mcp) in the draft
- If accepted: the rest of the draft, its examples and conformance cases
