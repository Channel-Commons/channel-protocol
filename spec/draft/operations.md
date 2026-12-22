# Operations

Unreleased draft. See the [draft index](README.md) for status and conventions.

## Two interfaces

Every service, including the network root, MUST offer each operation of its role through REST and MCP, except [what the root keeps from apps](#what-an-app-gets-over-mcp). The two MUST accept the same input and give the same result or error code.

- **REST.** JSON over HTTPS. `GET` operations take input from the query string, and others from a JSON body. A name in braces is taken from the path.
- **MCP.** Streamable HTTP at `/mcp`. The two sides agree on an MCP version as MCP describes. Each operation is a tool with the same name. The result is the tool's structured content.

Both use the HTTP header `Authorization: Bearer <credential>` with a credential from [identity and access](identity-and-access.md). `describe` needs no credential. [`Channel-Revision`](README.md#revisions) is an HTTP header on both too. The fields of each operation are in [inputs and results](messages.md).

## Every service

| Operation | REST | Needs | Purpose |
| --- | --- | --- | --- |
| `describe` | `GET /.well-known/channel` | Nothing | Service record, supported revisions, interfaces and operations |
| `request_access` | `POST /v1/access` | Identity | Ask for `read` or `write` on a channel |
| `list_access` | `GET /v1/access` | Identity | Own grants. The owner sees all |
| `decide_access` | `POST /v1/access/decisions` | Owner | Grant, refuse or withdraw |
| `connect` | `POST /v1/connections` | `read` | Where and how to receive a broadcast |
| `listen` | `GET <channel path>` | `read` | Receive a broadcast |
| `publish` | `POST /v1/broadcast/items` | `write` | Send an item to a text broadcast |
| `inspect_queue` | `GET /v1/queue` | `read` | Queue metadata without content |
| `write_item` | `POST /v1/queue/items` | `write` | Add an item |
| `pull_item` | `POST /v1/queue/pulls` | `read` | Lease the next item |
| `ack_item` | `POST /v1/queue/acknowledgements` | `read` | Consume a leased item |

`listen` over REST is a stream that stays open. Over MCP it returns after `max_items` or `timeout_seconds`, and sends each item as a progress notification as it arrives. It covers text only. For media, an MCP client calls `connect` and opens the returned URL.

## Network root

The root offers `describe`, the four queue operations on its channel `/`, and these.

| Operation | REST | Needs | Purpose |
| --- | --- | --- | --- |
| `issue_token` | `POST /v1/tokens` | Proof, or a [recognised connection](identity-and-access.md#identification) | Token for one service |
| `search` | `GET /v1/services` | Identity or service key | Services and channels matching `q`, or all |
| `get_service` | `GET /v1/services/{name}` | Identity or service key | One service record, and the operations the service adds |
| `request_access` | `POST /v1/access` | Identity | Forward to `service` |
| `connect` | `POST /v1/connections` | Identity | Forward to `service` |
| `call_service` | `POST /v1/calls` | Identity | Forward one of the service's own operations |
| `list_apps` | `GET /v1/apps` | Identity | Your [apps](identity-and-access.md#apps). Only on a network that offers `oauth` |
| `remove_app` | `POST /v1/apps/removals` | Identity | Stop renewing an app's tokens |

A forwarded request MUST have the outcome of the same request sent directly, apart from the limit below. If the target cannot be reached, the root MUST answer `unavailable`.

The root MAY carry the content of a service's channels in the requests and answers that it forwards. The service decides who gets it, as for a direct request. The root MAY limit the size of an answer that it passes on, and MUST answer `unavailable` for a larger one. A client that can reach the service SHOULD open media there, with `connect`. [What a network can see](identity-and-access.md#what-a-network-can-see) applies whether or not the root carries content.

A listing gives no access. The root MUST list every registered service and channel to every identity unless the network documents a narrower rule.

### What an app gets over MCP

When a request to the root's MCP endpoint carries a token with [`app`](identity-and-access.md#keys), the root MUST NOT list `write_item`, `inspect_queue`, `pull_item`, `ack_item`, `issue_token`, `list_apps` or `remove_app`. It MUST answer a call to one of them as it answers a call to a tool that does not exist. REST still offers them, with the [refusals for apps](identity-and-access.md#apps).

An app can show a page that comes from a service, and that page can ask the app to call any tool by name. A token that reached such a page could be passed on and used elsewhere until it expires.

## A service's own operations

A service MAY offer operations that this draft does not define. It MUST list each one in `describe`, among its `operations`, with these fields.

| Field | Meaning |
| --- | --- |
| `name` | 1 to 40 lowercase letters, digits and underscores, starting with a letter. It MUST NOT be a name from the tables above |
| `description` | What it does, for people and AI apps |
| `method`, `path` | `POST` and `/v1/operations/` followed by the name |
| `input` | JSON Schema of the input object |
| `channel` | Path of the channel it acts on |
| `right` | `read` or `write`, the right it needs on that channel |
| `read_only` | `true` if it changes nothing |

The listing does not describe the result, so `description` is where a service says what it returns.

Every other rule for operations applies, including both interfaces, unknown input fields, errors and [grants](identity-and-access.md#grants). `write` on a broadcast channel covers operations that control what it sends.

Through `call_service`, a client gives `service`, `operation` and an `input` object. The root MUST forward only operations that carry a `right` in the service's description, and MUST answer `not_found` for others. The result or error is the service's own. A root MAY also present each operation as an MCP tool of its own, named after the service and the operation.

A client SHOULD ask the person before calling an operation that is not `read_only`.

A service can also offer [views](views.md): pages that AI apps show, with buttons that call these operations.

## Registration messages

A participant writes a message to the root's `/` queue with `write_item`. The `content` is a JSON text.

| `type` | Sender | `body` |
| --- | --- | --- |
| `identity.register` | Any key | `id`, `display_name` |
| `service.register` | Identity | `description`, `channels`, `consent`, and `url` where the network allows it |
| `service.update` | Owner | `name`, then `description` or `channels` or both |
| `service.withdraw` | Owner | `name` |
| `service.heartbeat` | Service key | `name`. No reply |

The network answers with an item on the same queue, addressed to the sender's key.

```json
{"in_reply_to": "5b0c…", "ok": true, "identity": {"id": "ana"}}
```

A refusal has `"ok": false` and an `error`. The reply can arrive later than the answer to `write_item`, so a client pulls until it has it. Only the addressed key can inspect or pull a reply. An empty pull gives no hint about replies held for others.

## Retries

`write_item` and `publish` take an `id` chosen by the client. If the same sender repeats an `id` with the same content, the service MUST NOT add a second item. For a registration message, the network MUST offer the original reply again. The same `id` with other content is `conflict`. A service MAY forget the `id` of a broadcast item after 24 hours.

`describe`, `search`, `get_service`, `list_access`, `inspect_queue`, `connect` and `issue_token` are safe to repeat. Repeating `request_access` returns the current grant. Repeating `ack_item` for a lease already acknowledged succeeds. For `pull_item`, see [lost replies](delivery.md#lost-replies).

## Service status

A service SHOULD send a heartbeat every 30 seconds. After 90 seconds without one, the network MUST show it as `stale` and MUST keep listing it. After `service.withdraw`, lookups return `not_found`. The name stays reserved for the same owner.
