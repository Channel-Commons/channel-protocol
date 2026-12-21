# Inputs and results

Unreleased draft. See the [draft index](README.md) for status and conventions. This page lists the fields of each operation in [operations](operations.md). Both interfaces use the same ones.

A field is required unless its row says optional. An optional field without a value is left out. Times are [RFC 3339](https://www.rfc-editor.org/rfc/rfc3339.html) in UTC, such as `2026-12-21T12:00:00Z`. Durations are whole seconds. A successful REST request answers `200`.

`describe` gives the JSON Schema of every input, so a client can also read inputs from the service it uses.

## Every service

### describe

No input.

| Result | Meaning |
| --- | --- |
| `role` | `network` for a network root, `service` for any other service |
| `revisions` | Supported revisions, newest first |
| `network` | The [network](#network-object) this service belongs to |
| `service` | The [service record](records.md#service). For a root, its `address` is the `audience` of tokens for the root. Before registration it is what the service proposes: `name`, `description`, `channels` and `owner`. Other fields mean nothing yet |
| `key` | Public key of this service or root |
| `registered` | `true` once the network lists the service. Always `true` for a root |
| `consent` | Optional. A signed [consent](identity-and-access.md#ownership), while the service is not registered |
| `offered` | Optional. A service record, when the service now offers something that its owner has not registered |
| `interfaces` | Where the [interfaces](#interfaces-object) are |
| `operations` | A list of [operations](#operation-object) |

### request_access

| Input | Meaning |
| --- | --- |
| `channel` | Channel path, such as `/film` |
| `right` | `read` or `write` |

| Result | Meaning |
| --- | --- |
| `grant` | The caller's [grant](#grant-object) after the request |

### list_access

| Input | Meaning |
| --- | --- |
| `channel` | Optional. Only this channel |

| Result | Meaning |
| --- | --- |
| `grants` | A list of [grants](#grant-object). It can be empty |

The owner's own rights are not listed, because no grant holds them. `request_access` still answers the owner with `granted`. A client recognises the owner from `owner` in the service record.

### decide_access

| Input | Meaning |
| --- | --- |
| `identity` | `id` of the identity that the decision is about |
| `channel` | Channel path |
| `right` | `read` or `write` |
| `decision` | `grant`, `refuse` or `withdraw` |
| `expires_in` | Optional. Seconds until a grant ends. Without it, the grant has no end |

| Result | Meaning |
| --- | --- |
| `grant` | The [grant](#grant-object) after the decision |

The owner's own rights cannot be decided, so naming the owner is `invalid_request`. The owner can decide without a request, and can change a decision by making another.

### connect

| Input | Meaning |
| --- | --- |
| `channel` | Channel path |
| `parts` | Optional. `video`, `audio` or both, separated by a comma. See [media](delivery.md#media) |

The result has the fields in [broadcast](delivery.md#broadcast).

### listen

Over REST, a client opens the `url` from `connect`. The input and result below are for MCP.

| Input | Meaning |
| --- | --- |
| `channel` | Channel path |
| `max_items` | Optional. Return after this many items, at most 1000. The default is 1 |
| `timeout_seconds` | Optional. Return after this long, at most 300. The default is 30 |

| Result | Meaning |
| --- | --- |
| `items` | A list of [items](#item-object) in the order they were sent. It can be empty |

The client asks for progress with a progress token. The `message` of each notification is one item as JSON text. The result repeats all of them.

### publish

| Input | Meaning |
| --- | --- |
| `channel` | Channel path |
| `id` | 1 to 200 characters, chosen by the sender. See [retries](operations.md#retries) |
| `content` | The text |

| Result | Meaning |
| --- | --- |
| `item` | The [item](#item-object) without its content |

### inspect_queue

| Input | Meaning |
| --- | --- |
| `channel` | Channel path |
| `limit` | Optional. At most this many items, 1 to 1000. The default is 100 |

| Result | Meaning |
| --- | --- |
| `items` | A list of [items](#item-object) from the first, without content |

### write_item

| Input | Meaning |
| --- | --- |
| `channel` | Channel path |
| `id` | 1 to 200 characters, chosen by the sender. See [retries](operations.md#retries) |
| `content` | The text. Required for a `text` queue, and refused by others |
| `content_base64` | Bytes in padded standard base64. Required for a queue of another stream type, and refused by `text` queues |
| `media_type` | Required with `content_base64`. Optional with `content`, where the default is `text/plain` |

| Result | Meaning |
| --- | --- |
| `item` | The [item](#item-object) without its content |

### pull_item

| Input | Meaning |
| --- | --- |
| `channel` | Channel path |
| `lease_seconds` | Optional. 1 to 300. The default is 30 |

| Result | Meaning |
| --- | --- |
| `item` | The [item](#item-object) with its content. Left out if there is none |
| `lease` | What to give to `ack_item`. Left out if there is no item |
| `lease_expires_at` | When the lease ends. Left out if there is no item |

### ack_item

| Input | Meaning |
| --- | --- |
| `channel` | Channel path |
| `lease` | From `pull_item` |

| Result | Meaning |
| --- | --- |
| `consumed` | `true` |

A service chooses how large an item can be. A larger one is `invalid_request`.

## Network root only

The four queue operations on the root's channel `/` are as above. `content` is a [registration message](operations.md#registration-messages), and the item's `media_type` is `application/json`.

### issue_token

| Input | Meaning |
| --- | --- |
| `audience` | `address` of the service that will receive the token. For the root, the `address` of the service record in its `describe` |

| Result | Meaning |
| --- | --- |
| `token` | The credential to send as `Authorization: Bearer` |
| `identity` | `id` of the identity that the network recognised |
| `expires_at` | When the token ends |

An `audience` that is not a registered service is `not_found`.

### search

| Input | Meaning |
| --- | --- |
| `q` | Optional. Words separated by spaces. Without it, everything matches |

| Result | Meaning |
| --- | --- |
| `services` | A list of whole [service records](records.md#service), including the channels that did not match |

How a network matches words is its own choice.

### get_service

| Input | Meaning |
| --- | --- |
| `name` | Service name. In the path over REST |

| Result | Meaning |
| --- | --- |
| `service` | The [service record](records.md#service) |
| `operations` | Optional. The [operations](#operation-object) that the service adds, if the root could read them |

### request_access at the root

| Input | Meaning |
| --- | --- |
| `service` | Service name |
| `channel` | Channel path |
| `right` | `read` or `write` |

The result is the service's own.

### connect at the root

| Input | Meaning |
| --- | --- |
| `service` | Service name |
| `channel` | Channel path |
| `parts` | Optional, as above |

The result is the service's own. To open its `url`, the client needs its own token for that service.

### call_service

| Input | Meaning |
| --- | --- |
| `service` | Service name |
| `operation` | Name of an operation that the service adds |
| `input` | Optional. The input object of that operation |

The result is the service's own.

### list_apps

No input.

| Result | Meaning |
| --- | --- |
| `apps` | A list of [apps](#app-object). It can be empty |

### remove_app

| Input | Meaning |
| --- | --- |
| `app` | `id` of the app |

| Result | Meaning |
| --- | --- |
| `apps` | A list with the removed [app](#app-object) |

## Objects

### Network object

| Field | Meaning |
| --- | --- |
| `name` | The network's name. It is the `aud` of proofs and the `iss` of tokens |
| `key` | Public key that signs the network's tokens |
| `identification` | The [ways](identity-and-access.md#identification) it recognises people |

### Interfaces object

| Field | Meaning |
| --- | --- |
| `rest` | Base URL. The paths of operations follow it |
| `mcp` | URL of the MCP endpoint |

### Operation object

| Field | Meaning |
| --- | --- |
| `name` | Name of the operation, and of its MCP tool |
| `description` | What it does |
| `method` | HTTP method |
| `path` | Path after the base URL. A name in braces is replaced by that input. For `listen` it is `{channel}`, and its other inputs are only for MCP |
| `input` | JSON Schema of the input |
| `channel` | Only for [an operation that the service adds](operations.md#a-services-own-operations) |
| `right` | Only for such an operation |
| `read_only` | Only for such an operation |

### Grant object

| Field | Meaning |
| --- | --- |
| `identity` | Who it is for |
| `channel` | Channel path |
| `right` | `read` or `write` |
| `status` | One of the [statuses](identity-and-access.md#grants) |
| `expires_at` | Optional. When it ends |

### Item object

| Field | Meaning |
| --- | --- |
| `id` | Chosen by the sender |
| `sequence` | A whole number, given by the service |
| `writer` | `id` of the sender. On the root's channel, the applicant's key or the network's name |
| `media_type` | What the content is |
| `size` | Of the content, in bytes |
| `written_at` | When the service accepted it |
| `state` | Only from `inspect_queue`. `available` or `leased` |
| `content` | Only when an item is delivered. The text |
| `url` | Only for a pulled [clip](delivery.md#clips) |
| `stream_url` | Optional, only for a pulled clip |
| `timeline` | Optional. `id` of the [timeline](delivery.md#timelines) that the item belongs to |
| `media_time` | With `timeline`. Seconds from its start |

### Reply object

The JSON text in the `content` of the network's answer to a [registration message](operations.md#registration-messages).

| Field | Meaning |
| --- | --- |
| `in_reply_to` | `id` that the message was written with |
| `ok` | `true` if the network did what the message asks |
| `identity` | Only after `identity.register`. The [identity](records.md#identity) |
| `service` | Only after a message about a service. The [service record](records.md#service) |
| `error` | Only if `ok` is `false`. The [error](records.md#errors) without its outer object |

### App object

| Field | Meaning |
| --- | --- |
| `id` | What to give to `remove_app` |
| `name` | What the app calls itself |
| `client` | The app's OAuth client identifier |
| `for` | The resource that it can use |
| `allowed` | When the person allowed it |
| `used` | When it last got a token |
