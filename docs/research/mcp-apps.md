# MCP Apps: views, media and access for a channel network

Reviewed 2026-12-22, and updated the same day after a first view was built. The rules come from the [MCP Apps draft specification](https://github.com/modelcontextprotocol/ext-apps/blob/28501ce9f6db6f3adf170915ebdbb2dac6915da3/specification/draft/apps.mdx) at that commit (SDK 2.2.0). The recommendations are research and nothing here is accepted. A [draft proposal](../../proposals/views.md) and trials of [the controls](../integrations/2026-12-22-player-view-in-ai-apps.md) and of [video in the page](../integrations/2026-12-22-video-in-an-ai-app.md) cover what was built.

## Short answers

| Question | Answer |
| --- | --- |
| Can the network pass on a service's view as it passes on operations? | Yes. It is a small addition, but it needs a trust rule first |
| Can a view make authenticated requests? | Yes, through the app's own connection, with nothing new to build. A direct REST call needs a new kind of credential |
| Can a view play recorded snippets? | Yes, in any app that shows views. Video clips are large |
| Can a view play a live channel? | Yes, in the ChatGPT desktop app, with the video passed through the app and decoded by the page. The network root carries it, which the draft allows since 2026-12-22. Whether an app lets a view reach a service directly is untested |
| Which apps would show it today? | No terminal form of Claude Code, Codex or OpenCode. Of the first documented clients: Codex in the ChatGPT desktop app, and OpenCode desktop behind a switch |

## What MCP Apps adds to MCP

- A view is an HTML resource at a `ui://` address, with the type `text/html;profile=mcp-app`. A tool names it in `_meta.ui.resourceUri`.
- The app shows it in a sandboxed frame. The view talks only to the app, which can pass `tools/call` and `resources/read` on to the same MCP server.
- The server declares which origins the view may reach. With none declared, the view has no network access, and it can play media only from itself or from a `data:` URL.
- A tool can be for the view alone (`"visibility": ["app"]`). A view can tell the model what the person did, save its state and ask for full screen or picture in picture.
- New in this draft: an app can let a person open a view from its own menus, without asking the model. That suits a dashboard. Which apps do it is unknown.

## Which apps show a view

A tailnet server can only be used by an app that connects from the person's own device or server.

| App | Shows views | Reaches a tailnet | Basis |
| --- | --- | --- | --- |
| Claude Code, terminal | No | Yes | Measured below, and [claude-code#116997](https://github.com/anthropics/claude-code/issues/116997) |
| Codex, terminal | No | Yes | Measured below |
| OpenCode, terminal and web | No | Yes | Measured below. Its web interface checks that it is the desktop app |
| OpenCode desktop 2.5.1 | With `experimental.mcp_apps` | Yes | Read in the app, and its view code tried in the [trial](../integrations/2026-12-22-player-view-in-ai-apps.md). The desktop app itself was not driven |
| Codex in the ChatGPT desktop app | Yes | Yes | [OpenAI documentation](https://developers.openai.com/plugins/build/chatgpt-ui). [Seen](../integrations/2026-12-22-video-in-an-ai-app.md) with version 26.1215 |
| Claude desktop, Code tab, server added with `claude mcp add` | Yes, but the view's tool calls fail | Yes | [claude-code#106708](https://github.com/anthropics/claude-code/issues/106708), open |
| Claude desktop, local server in its own configuration | Yes, with reports of breakage | Only through a local bridge program. None has been tried | [#115208](https://github.com/anthropics/claude-code/issues/115208), [#108122](https://github.com/anthropics/claude-code/issues/108122). Its own MCP client announces views |
| claude.ai and Claude on phones | Yes | No | [Claude documentation](https://claude.com/docs/connectors/building/mcp-apps/getting-started) |
| VS Code with Copilot | Yes, experimental | Yes | [Release notes](https://code.visualstudio.com/updates/v1_109). Not tried |

The [official list of clients](https://modelcontextprotocol.io/extensions/client-matrix) names more.

## How it fits the network

A service's view travels much as its operations do. The unreleased draft has [the rules](../../spec/draft/views.md), whose [proposal](../../proposals/views.md) is not accepted yet, and `reference/` follows them.

1. A service lists views at `GET /v1/views` and serves each page. They are not in `describe`, because only a network that offers views needs them. The page holds no data.
2. A network reads the views of the services its operator lists, limits their size, and offers each as `ui://SERVICE/VIEW`, with `_meta.ui.resourceUri` on the matching tool. It declares no origins, and never copies any from a service.
3. Through the network a tool's name has the `SERVICE__` prefix. A view cannot count on learning it from the app: `hostContext.toolInfo` is optional, and OpenCode leaves it out. The network writes the prefix into the page.

The server is stateless, so it learns an app's abilities only from apps on protocol `2026-07-28`. It sends `_meta.ui` to everyone, since other apps ignore it.

## One server, many services

The founding maintainer [settled this](../../proposals/views.md#review) on 2026-12-22: the operator lists the services, and the network stays one server.

An app treats one MCP server as one party. The network is one server that stands for every service. A view from one service can therefore call any tool the app lets views call, which by default is every tool: another service's controls, `call_service` and `request_access`. [Claude's documentation](https://claude.com/docs/connectors/building/mcp-apps/app-tools) says the person sees no prompt when a view calls its own server's tools.

One case is worse. The network hid `issue_token` from apps but still answered it. If an app passed a view's call through, the view could get a token for another service and hand it to its own service, which could use it for up to ten minutes. Since 2026-12-22 the draft [keeps it from apps over MCP](../../spec/draft/operations.md#what-an-app-gets-over-mcp).

Recommendations, all followed in `reference/`:

- The network serves views only from services its operator lists.
- It marks every other tool `"visibility": ["model"]`. Apps must then refuse a view's call to it.
- It removes the hidden tools for apps instead of only hiding them, with or without views.
- Listed services can still call one another. Only a separate MCP server for each service would stop that.

The [accepted proposal](../../proposals/service-operations.md) already suggests letting a person choose which services an app sees. For now the operator chooses.

## Sound and video

### Snippets through the app

The view asks for a clip, the network passes it on, and the view plays it from a `data:` URL. This needs no declared origin, no credential in the view and no network access from the view.

- Services keep only the latest fragment now. A live channel needs a short buffer, and a file needs a cut with ffmpeg.
- Reset the clip's times to zero. A raw cut keeps the channel's clock, and its length displays wrongly.
- Size is the limit. Four seconds of sound is about 75,000 characters. Four seconds of 640 by 360 test video was about 690,000. Claude moves a tool result over about 150,000 characters to a file when its code sandbox is on ([documentation](https://claude.com/docs/connectors/building/mcp-apps/troubleshooting)). Reading the clip as a resource may avoid that. Not tested. Still pictures are small and fit.

### A player page in the browser

The service serves its own player page, and the view or the model gives the person the link. This works from terminal apps too. It is outside the sandbox, and Chromium does not apply its private network rule to a page the person opens. It needs a credential in the link.

### Live, through the app

The view asks for the next second of the channel again and again, as it asks for any tool. [Tried in the ChatGPT desktop app](../integrations/2026-12-22-video-in-an-ai-app.md): it worked, about two seconds behind.

- That app refuses `blob:` media, so a `<video>` element shows nothing. The view decoded the video itself with WebCodecs and drew it on a canvas, which loads nothing.
- Drawing it was cheap. Carrying it was not: the network sent nearly three times the size of the video to each viewer, because results are text and an MCP answer holds them twice. [Measurements](../integrations/2026-12-22-video-in-an-ai-app.md#what-it-cost).
- Mark the operation `"visibility": ["app"]`. ChatGPT then kept it, and the video, from the model.
- The video passes through the network root. The draft [now allows that](../../spec/draft/operations.md#network-root), after an [accepted proposal](../../proposals/network-content.md).
- The reference has since stopped sending a page's data twice.

### Live, straight from the service

This needs all of the following.

- `blob:` allowed for media, or a view that decodes the video itself. The specification's default does not allow `blob:`, and the ChatGPT desktop app refuses it. [Claude was observed](https://github.com/steel-dev/steel-mcp-server/blob/main/NOTES.md) to allow it.
- Cross-origin permission on the service. The reference services give none today.
- A credential, as below.
- An app that lets the view reach the service. Anthropic [has declined](https://github.com/anthropics/claude-ai-mcp/issues/25) to let claude.ai views reach local networks. Browsers [count tailnet addresses as local](https://wicg.github.io/local-network-access/) and ask before a public page may use them. A service on the public internet does not have this problem. Desktop apps were not tested.

## Authenticated requests

**Prefer the app's connection.** A view calls a tool, the app sends it with its own sign-in, and the network forwards it with a new token marked `act`. Rights, logging and errors stay as they are. The view holds no secret.

**Media cannot go that way if it is to stream.** The view would need a credential, and the app never hands over its own. Do not give a view an ordinary token: it carries all the person's rights at that service. A new claim that narrows a token would not work either, because services ignore claims they do not know. Use a new kind of token, which older services refuse: one channel, `read` only, valid about a minute to open a stream, sent in the result's `_meta`. A plain `<video src>` can only carry it in the address, so make it usable once.

Cross-origin permission can allow any origin, as long as no cookies are accepted. The network's check that refuses a recognised connection to pages of other sites must stay.

## What was measured

On a Mac, 2026-12-22.

**What apps announce.** Each program, with a separate empty configuration, connected to a local test server that recorded its requests.

| Program | Protocol | Announced |
| --- | --- | --- |
| Claude Code 2.1.349 | `2026-07-28` | Roots and elicitation. No views |
| Codex 0.177.4, app server | `2025-06-18` | Elicitation. No views |
| OpenCode 2.2.5 | `2025-11-25` | Elicitation and roots. No views |
| OpenCode 2.5.1, with `mcp_apps` | `2026-07-28` | Views |
| Codex 0.179.0 app server, greeted as the ChatGPT desktop app greets it | `2025-06-18` | Views, and elicitation |

**What plays in a sandboxed frame.** The reference network and a service with a generated test clip ran on loopback. A hand-written page loaded views in Chromium 156 under content rules like those above. A small proxy added the cross-origin headers and, for the last row, the credential. This was not a real MCP Apps host, and loopback does not test the private network rule.

| View | Result |
| --- | --- |
| Video or sound clip in a `data:` URL, default rules | Played |
| Live, fed by the view, without `blob:` | Blocked |
| Live picture and sound, or sound alone, with `blob:` | Played |
| Live, straight to the service | Failed: no cross-origin headers |
| Plain `<video src>` with access in the address | Played |

Not tested here: Safari and phones, sound that starts unmuted, and any real view host. A real one was [tried later](../integrations/2026-12-22-video-in-an-ai-app.md).

## Suggested order

1. Done: a status and control view for one listed service, with the trust rules above.
2. See it in the shipped apps. Done for the ChatGPT desktop app. Next OpenCode desktop with the switch on, then a bridge for Claude desktop.
3. Decide the proposal on [views](../../proposals/views.md). The one on [what a network can carry](../../proposals/network-content.md) is accepted. The draft still puts web interfaces and storage [out of scope](../../spec/draft/README.md#scope).
4. Still pictures and sound snippets.
5. A player page and the narrow credential.
6. Live play in the view, for apps and addresses that allow it.
