# Operations

Unreleased draft. See the [draft index](README.md) for status and conventions.

## Two interfaces

Every service, including the network root, MUST offer each operation of its role through REST and MCP. The two MUST accept the same input and give the same result or error code.

- **REST.** JSON over HTTPS. `GET` operations take input from the query string, and others from a JSON body. A name in braces is taken from the path.
- **MCP.** Streamable HTTP at `/mcp`. Each operation is a tool with the same name. The result is the tool's structured content.

Both use `Authorization: Bearer <credential>` with a credential from [identity and access](identity-and-access.md). `describe` needs none.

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
| `issue_token` | `POST /v1/tokens` | Proof | Token for one service |
| `search` | `GET /v1/services` | Identity or service key | Services and channels matching `q`, or all |
| `get_service` | `GET /v1/services/{name}` | Identity or service key | One service record |
| `request_access` | `POST /v1/access` | Identity | Forward to `service` |
| `connect` | `POST /v1/connections` | Identity | Forward to `service` |

A forwarded request MUST have the outcome of the same request sent directly. If the target cannot be reached, the root MUST answer `unavailable`. The root MUST NOT carry the content of another service's channels.

A listing gives no access. The root MUST list every registered service and channel to every identity unless the network documents a narrower rule.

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

A refusal has `"ok": false` and an `error`. Only the addressed key can inspect or pull a reply. An empty pull gives no hint about replies held for others.

## Retries

`write_item` and `publish` take an `id` chosen by the client. If the same sender repeats an `id` with the same content, the service MUST NOT add a second item. For a registration message, the network MUST offer the original reply again. The same `id` with other content is `conflict`. A service MAY forget the `id` of a broadcast item after 24 hours.

`describe`, `search`, `get_service`, `list_access`, `inspect_queue`, `connect` and `issue_token` are safe to repeat. Repeating `request_access` returns the current grant. Repeating `ack_item` for a lease already acknowledged succeeds. For `pull_item`, see [lost replies](delivery.md#lost-replies).

## Service status

A service SHOULD send a heartbeat every 30 seconds. After 90 seconds without one, the network MUST show it as `stale` and MUST keep listing it. After `service.withdraw`, lookups return `not_found`. The name stays reserved for the same owner.
