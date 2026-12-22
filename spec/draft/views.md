# Views

Unreleased draft. See the [draft index](README.md) for status and conventions. **The [proposal](../../proposals/views.md) behind this page is not accepted yet.**

A **view** is a page that a service offers, and that an AI app can show beside a result. For example, a player with buttons. The app shows it as [MCP Apps](https://github.com/modelcontextprotocol/ext-apps/blob/28501ce9f6db6f3adf170915ebdbb2dac6915da3/specification/2026-01-26/apps.mdx), version 2026-01-26, describes. This page says what a channel network adds to that.

Views are optional for every role. Every operation works the same without them, and a client that does not show views ignores the marks below.

## What a service offers

A service with views MUST answer two more requests. They are not operations. They need no credential and have no MCP form.

| Request | Answer |
| --- | --- |
| `GET /v1/views` | `views`, a list of [view objects](#view-object) |
| `GET /v1/views/{name}` | The view's [page](#the-page) |

A service without views answers the first with an empty list or `not_found`.

### View object

| Field | Meaning |
| --- | --- |
| `name` | 1 to 40 lowercase letters, digits and underscores, starting with a letter. Unique in the service |
| `description` | What the page adds, in 1 to 200 characters. AI models can read it |
| `operations` | A list of the operations that the page may call. It can be empty |
| `shows` | A list of the operations whose result the page shows. It can be empty |
| `page_only` | Optional. Those of `operations` whose result is of no use to a model, such as a piece of video |

The lists MUST name only [operations that the service adds](operations.md#a-services-own-operations). An operation MUST NOT be in `shows` of two views. One that any view shows MUST NOT be in `page_only` of any.

### The page

A page is an HTML document in UTF-8, sent as `text/html`.

- It MUST be the same for everyone and hold nothing private. Anyone who can reach the service can read it.
- It MUST work without loading anything from an address or connecting to one.
- If it calls operations, it MUST contain this element once, written exactly like this: `<meta name="channel-tool-prefix" content="">`. To call an operation, it asks the app for the tool named by the `content` of that element followed by the operation's name.
- The answer MUST have the header `Content-Security-Policy: sandbox`. A page that someone opens in a browser then cannot act as the service's own site.

## Over MCP

These rules hold at the MCP endpoint of a service with views, and at that of a root [that offers any](#what-a-root-passes-on).

Each view is a resource at `ui://SERVICE/NAME`, with the type `text/html;profile=mcp-app` and the page as its text.

Every tool MUST have `visibility` in its `_meta.ui`:

| Tool | `visibility` |
| --- | --- |
| An operation in `page_only` of any view | `["app"]` |
| Any other operation in `operations` of any view | `["model", "app"]` |
| Every other tool | `["model"]` |

The tool of an operation in `shows` MUST also have the view's address as `resourceUri` there. The result of an operation in `page_only` is in the structured content as always. Its text MAY be a short note instead.

## What a root passes on

A root MAY offer views. **Its operator chooses the services.** The root MUST NOT offer a view of any other service.

- **Reading.** The root reads views at the service's registered `url`, and MUST NOT follow a redirect.
- **Names.** The names of a service's tools MUST be one prefix, the same for all of them, followed by the operation's name. The root MUST write this prefix into the `content` of the element above, and change nothing else in the page. At a service's own endpoint it stays empty.
- **Reach.** The root MUST NOT declare an origin or a permission for a page. The page can then reach only the app that shows it.
- **Limits.** The root MUST accept at least 4 views of a service, and pages of up to 262,144 bytes. It MAY leave out what goes beyond either.
- **Mistakes.** The root MUST leave out a view that it cannot read or whose name, description or page breaks the rules above. It MUST ignore a name in a list that is not an operation it would forward. If two views show the same operation, the first one counts. `page_only` does not count for an operation that a view shows. The service's operations and its other views MUST stay available.
- **Absence.** While the operator has chosen any service, every tool keeps its `visibility`, also when no view can be offered. An app can still show a page after its service has gone.

## Calls from a page

A page asks the app to call a tool. The app sends the call with its own sign-in, and the page never gets a credential. As MCP Apps requires, the app refuses if `visibility` lacks `"app"`. The root forwards the call [like any other](identity-and-access.md#apps).

**Marks are requests to the app, and give no protection by themselves.** A service cannot tell a page's call from the model's or from a program's. It MUST decide all of them in the same way, and MUST NOT count on `page_only` to keep a result from anyone who has the right to it.

An app treats the root as one server. A page can therefore call every operation that any offered view names, also at another service, with the rights of the person who uses the app. An operator SHOULD choose only services that they trust to press each other's buttons. The root keeps [some operations from apps](operations.md#what-an-app-gets-over-mcp) altogether.
