# Change history

There are no published Channel Protocol releases.

## Unreleased

### Repository and process

- Added the proposal process, contributor guidance, research library, checks and release rehearsal.

### Reference implementation

- Added a [network root, service and client](reference/README.md) for testing the draft. It has no version of its own yet. It has [broadcast a film between two machines](docs/integrations/2026-12-21-film-broadcast-on-tailscale.md).
- Added a player that shows files from a folder on request, as a test of channel state and service operations. Services with an `input` work as before.
- Added recognition of people from their Tailscale device, sign-in for AI apps, and `call_service`. A network without a `-config` file keeps asking for keys. [Codex and Claude Code have controlled a film](docs/integrations/2026-12-21-controlled-film-on-tailscale.md) this way.
- Added a [player for the Mac](reference/README.md#watch-on-a-mac).
- Added videos at a web address for feeds of your own, and a queue in the player for the Mac where a service has one.
- Added support for two draft revisions at once. Clients use the newest that both sides know.
- Added [guides](reference/guide/README.md) from an empty tailnet to services of your own in Docker, and [`examples/loop`](reference/examples/loop/main.go), a service program to copy. OpenCode can sign in like Claude Code and Codex. `channel watch -for` now fails, with a message, when nothing arrived in that time.
- A service's own program can take items from its text queues and put text on them, with `Take` and `Put`.
- Added [views](reference/README.md#views-in-ai-apps) to try what became the proposal [views that an AI app shows](proposals/views.md). A service with a player now serves a page of controls and marks its MCP tools for apps that show pages. A network offers pages only for the services listed in `views`, and nothing changes without that list. [Tried with OpenCode and Codex](docs/integrations/2026-12-22-player-view-in-ai-apps.md), and [seen in the ChatGPT desktop app](docs/integrations/2026-12-22-video-in-an-ai-app.md).
- State can be kept in a [store of your own](reference/README.md#keep-state-somewhere-else), which several copies of a program share, and the network can sign with a key that it cannot read. The default is still a file. Files that earlier versions saved are read as before. An earlier version cannot read a file with queued items that this one saved.
- The cases can run against [a network somewhere else](reference/README.md#test), through a test bed that they control. They [pass on AWS](docs/integrations/2026-12-27-cases-on-aws.md).
- A closed network now refuses every registration message of an unknown key at once, and keeps nothing of it. Before, it kept the message and its reply.
- The page of a player also shows the picture and plays the sound, where the app can decode H.264. They pass through the network, about once a second, and are kept from the model by apps that follow the page-only mark.

### Protocol

- Added [views](spec/draft/views.md), pages that an AI app can show beside a result, with a [worked example](spec/examples/README.md#show-a-player-in-an-ai-app) and conformance cases VIE-1 to VIE-10. The [proposal](proposals/views.md) is accepted. The draft is not released. Views are optional for every role. No existing message, field or error code changes, so the revision stays the same. **A service that already had views** in the reference no longer starts if one has no description or a long one, names a standard operation, or calls operations without the prefix element.
- Changed: over MCP, the root [no longer offers an app](spec/draft/operations.md#what-an-app-gets-over-mcp) `write_item`, `inspect_queue`, `pull_item`, `ack_item`, `issue_token`, `list_apps` and `remove_app`. An app can show a service's page, and if the app let it, that page could have used `issue_token` to act at another service. This is part of the accepted proposal [views that an AI app shows](proposals/views.md). The draft is not released. **An app that calls one of these over MCP must use REST instead.** The reference did not list them to apps. No message, field or error code changes, so the revision stays the same.
- Changed: the root [may carry the content](spec/draft/operations.md#network-root) of a service's channels in what it forwards, which the draft did not allow before. The draft now also says [what a network can see](spec/draft/identity-and-access.md#what-a-network-can-see): everything. The [proposal](proposals/network-content.md) is accepted. The draft is not released. No message, field or error changes, so the revision stays the same. **If you offer something private on a network that someone else runs, read it.**
- Added an unreleased [draft](spec/draft/README.md) with examples and conformance cases. It covers [the first exchange](proposals/first-exchange.md), [stream types](proposals/stream-types.md), [identity and access](proposals/identity-and-access.md) and [delivery](proposals/delivery.md). All four proposals are accepted. The draft is not released.
- Added, in revision `draft-2026-12-21.2`: [identification](proposals/identification.md) chosen by each network, [live and offline channels](proposals/channel-state.md) and [operations that a service adds](proposals/service-operations.md). All three proposals are accepted. The draft is not released. A service that follows the earlier revision would let an app decide access.
- Added, in revision `draft-2026-12-21.3`: [where a channel starts when it wakes](proposals/on-wake.md), as an optional field `on_wake` in a channel's record. The proposal is accepted. The draft is not released. A network that follows an earlier revision refuses a registration with the field, so update networks first. Everything else works between the two revisions.
- Added [inputs and results](spec/draft/messages.md), which lists the fields of every operation. They were implied by the accepted proposals and used by the reference implementation, but the draft did not name them. No behavior changes, so the revision stays the same.
- Clarified details that [two programs written from the draft alone](docs/integrations/2026-12-21-two-programs-from-the-draft.md) had to guess.

There is no earlier behavior to migrate from.

For future changes, link each entry to its proposal, affected rule, compatibility impact, evidence and migration path. Follow the [release guide](docs/maintainers/releases.md).
