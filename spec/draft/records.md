# Records

Unreleased draft. See the [draft index](README.md) for status and conventions. Records are JSON objects.

## Identity

| Field | Set by | Meaning |
| --- | --- | --- |
| `id` | Applicant | Required. Unique in the network |
| `display_name` | Applicant | Optional. At most 100 characters |

An `id`, and a service `name`, MUST be 1 to 63 lowercase letters, digits or hyphens, starting and ending with a letter or digit. Comparison is exact.

## Service

| Field | Set by | Meaning |
| --- | --- | --- |
| `name` | Owner | Required. Unique in the network |
| `description` | Owner | Required. At most 500 characters |
| `address` | Network | Where the service is, such as `cinema.example.net` |
| `url` | Network | Base URL for its interfaces |
| `owner` | Network | `id` of the owning identity, taken from the sender |
| `channels` | Owner | One or more [channels](#channel) |
| `status` | Network | `online` or `stale` |

## Channel

| Field | Set by | Meaning |
| --- | --- | --- |
| `name` | Owner | Required |
| `description` | Owner | Required. At most 500 characters |
| `path` | Owner | Required. `/` followed by lowercase letters, digits, hyphens and further `/` segments. Unique in the service |
| `address` | Network | Service address followed by the path |
| `delivery` | Owner | `broadcast` or `queue` |
| `stream` | Owner | `audiovideo`, `video`, `audio` or `text` |
| `queue_mode` | Owner | `remove` or `retain`. Required for a queue and absent for a broadcast |
| `on_wake` | Owner | `resume`, `skip_ahead` or `restart`. Optional for a broadcast and absent for a queue. See [where a channel starts](delivery.md#where-a-channel-starts) |

`audiovideo` carries picture and sound. `video` carries picture only. `audio` carries sound only. `text` carries text, including captions and application messages.

A service MUST NOT register the path `/`, or a path whose first segment is `v1`, `mcp` or `.well-known`. The network root's own channel is at `/`.

## Addresses

A network assigns each service one address. The recommended form is `<service>.<network>`, with channel paths beneath it. The network root SHOULD answer at the bare network name. Where naming does not allow this, it MAY answer at another name, which clients are given as their entry point.

## Errors

A failed operation returns one error object.

```json
{"error": {"code": "access_denied", "message": "ben has no read access to /questions"}}
```

| Code | HTTP | Meaning | Retry |
| --- | --- | --- | --- |
| `invalid_request` | 400 | Input is malformed, has an unknown field, breaks a limit or does not fit the channel, such as `connect` on a queue | After correcting it |
| `unsupported_revision` | 400 | The revision is not supported. `supported`, beside `code`, lists those that are | With a listed revision |
| `unauthenticated` | 401 | The credential is missing, expired, for another service or from another network | With a new credential |
| `access_denied` | 403 | The identity is known and lacks the right | After access changes |
| `not_found` | 404 | No such service, channel, operation or record | No |
| `conflict` | 409 | A name is taken, a message ID was reused with other content, or a lease has ended | After changing the request |
| `unavailable` | 503 | The service or its source cannot be reached now | Later, unchanged |

Clients MUST act on `code`. `message` is for people and can change. Through MCP, the same object is the structured content of a tool result marked as an error.

A service MUST refuse a request with unknown input fields. A client MUST ignore unknown fields in results.
