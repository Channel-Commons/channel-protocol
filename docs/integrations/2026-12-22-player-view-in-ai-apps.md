# A player view in two AI apps

- **Date and reviewer:** 2026-12-22, an AI agent of this project
- **Result:** inconclusive. The network's part passed with both programs. No shipped desktop app was seen showing the view
- **Protocol revision and source:** `draft-2026-12-21.3`, with the change that adds this record, made on top of `5a56ece`
- **Proposal:** [views that an AI app shows](../../proposals/views.md), a draft. Views are not part of the draft specification
- **Participants:** the reference network root and service; OpenCode 2.5.1; the Codex app server 0.179.0 from the ChatGPT desktop app 26.1215.61830. The network and service share their code. The apps are independent
- **Environment:** one Mac, everything on loopback, each app with a separate empty configuration and a stand-in for the model. A small proxy added the person's token to the app's requests, so sign-in was not part of this trial. One service with two generated videos, listed in the network's `views`

## Reproduce

1. Run `channel-network -local` with a person and `"views": ["cinema"]`, and `channel-service` for a source with a `folder`, named `cinema`.
2. In OpenCode, set `"experimental": {"mcp_apps": true}`, add the network as an MCP server and have the model call `player_status`.
3. Open the session and use the view's buttons.
4. Start the Codex app server, name `io.modelcontextprotocol/ui` in the extensions of `initialize`, read the view and call a tool through it.

**The OpenCode view was not the desktop app's.** OpenCode's web interface never shows views. The trial served it through a local proxy that switched that check off, and removed the page's content rule, which the desktop page does not have and which a view's frame would inherit. The frame, its own content rules, the messages to the view and the server's handling of its calls were OpenCode's.

## Observations

| Check | OpenCode | Codex |
| --- | --- | --- |
| Tells the network it shows views | Yes, with the switch on | Yes, when the client passes it on, as the desktop app does |
| Reads the page through the network | Pass | Pass |
| Draws the page | Pass in the web interface as described above | Not checked. The item for the model's call names the view |
| Page calls tools through the app | Pass: list, play, pause, seek, stop, status | A call through the app server passed |
| Refuses a page's call to other tools | Pass: `search` and `connect` answered with 403 | Not checked |

The page had to take its tool prefix from the network: OpenCode sends no `toolInfo`. It could not send messages to the model there.

## Limits and next action

Not tried: the desktop apps themselves, Claude desktop (which needs a bridge program for a tailnet address), sign-in together with views, a real model, a network on Tailscale, phones, and more than one service with views. Next: turn the switch on in OpenCode desktop against a real network and press the buttons, and look at the same view in the ChatGPT desktop app.
