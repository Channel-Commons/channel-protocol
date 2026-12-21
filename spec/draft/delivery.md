# Delivery

Unreleased draft. See the [draft index](README.md) for status and conventions.

## Queue

Items have a `sequence` that increases in the order the service accepted them.

`inspect_queue` returns each item's `id`, `sequence`, `writer`, `media_type`, `size`, `written_at` and whether it is `available` or `leased`. It MUST NOT change the queue or return content.

`pull_item` returns the first available item with a `lease` and `lease_expires_at`, or no item. `ack_item` takes the lease and consumes the item. The lease lasts 30 seconds unless the reader asks for 1 to 300 through `lease_seconds`.

| Mode | Readers | Acknowledging |
| --- | --- | --- |
| `remove` | Compete. A leased item is skipped by others | Removes the item from the queue |
| `retain` | Independent. Each starts at the first item | Moves that reader on. The item stays |

An unacknowledged item MUST become available again at its original position when its lease ends. Delivery is at least once. Strict order holds for one reader that acknowledges each item before pulling the next. With competing readers, a returned item can arrive after later ones.

Acknowledging a lease that ended and was not renewed is `conflict`, and the reader should expect the item to be delivered again. A lease that the reader was never given is also `conflict`.

### Lost replies

In `retain` mode, a reader that pulls again before acknowledging receives the same item with a new lease. In `remove` mode, a second pull leases the next item. An item whose reply was lost returns when its lease ends.

### Clips

An item holds text in `content`, or bytes in `content_base64` with a `media_type`. When a reader pulls an item that holds bytes, the result has a `url` instead. The URL works for that identity while the lease lasts, and opening it needs the same bearer token as other requests. A service MAY also give a `stream_url` that sends the clip at playing speed. Neither transfer consumes the item. Only `ack_item` does.

## Broadcast

A broadcast that is [live](#channel-state) sends whether or not anyone listens. A listener receives items sent after it joined and MUST NOT expect earlier ones. A listener that reconnects joins again in the same way.

A listener MUST NOT slow the sender. A service MUST disconnect a listener that falls too far behind, and chooses the limit.

`connect` returns:

| Field | Meaning |
| --- | --- |
| `url` | Where to open the stream, directly at the service |
| `transport` | `sse` for text, `http-fmp4` for media |
| `media_type` | What the stream contains. For `sse` it is `text/event-stream` |
| `state` | `live` or `offline`. See [channel state](#channel-state) |
| `parts` | For media, the parts that will be sent |
| `timeline` | For live media, the shared timeline, described below |

A client that does not support the transport MUST NOT open the URL. Opening it needs the same bearer token as other requests.

### Channel state

A channel is `live` when it is sending and `offline` when it is working as intended and sending nothing. A text broadcast that is waiting for its next item is `live`.

A listener MAY open an `offline` channel. The service MUST accept the request and send nothing until the channel is live. When a media channel goes offline, the service MUST end its open streams. A listener that still wants the channel opens it again and waits.

A service MAY wake a channel when a listener calls `connect` or opens it. It MUST check the credential and `read` first. When it takes a channel offline, and what else wakes it, is its own choice. So a channel can stay `offline` after a listener opens it, for example a film player with no film chosen. `on_wake` does not say that listening wakes it.

`unavailable` means that something is wrong. A service MUST NOT use it for a channel that is only offline.

### Where a channel starts

`on_wake` in a broadcast channel's [record](records.md#channel) says where the channel starts when it goes from `offline` to `live`.

| Value | The channel starts |
| --- | --- |
| `resume` | Where it went offline |
| `skip_ahead` | Where it would be if it had never gone offline |
| `restart` | At its beginning |

A service whose record has `on_wake` MUST start the channel there, unless someone with `write` has chosen another place since it went offline. A service that can lose its place, for example in a restart, MUST NOT use `resume`.

A client MUST NOT promise anything about the start when the field is absent or has a value that it does not know. The place is shared by everyone, so a client SHOULD NOT present `resume` as personal. A listener that opens a `live` channel joins what the others receive, whatever the value.

### Text

`sse` is a `text/event-stream`. Each event has the item's `sequence` as `id` and the item as JSON data. A gap in `sequence` means items were missed. `sequence` restarts only if the service says so in `describe`.

### Media

`http-fmp4` is one HTTP response containing fragmented MP4. It begins with the initialization section and then a fragment that can be decoded without earlier ones. That fragment SHOULD be the most recent one, so a listener starts at once and at most a few seconds behind. It continues until the listener leaves, access ends, the channel goes offline or the source fails. If the source has failed, `connect` and opening the URL give `unavailable`.

`parts` selects from what the channel carries. For `audiovideo` it can be `video`, `audio` or both, separated by a comma. The default is everything. The service MUST send only the selected parts. Asking for a part that the channel does not carry is `invalid_request`.

### Timelines

A `timeline` has an `id` and an `epoch`, the wall-clock time at which media time was zero. Channels with the same timeline `id` were cut from one source, and equal media times belong together. The timestamps in an `http-fmp4` stream are media times, so they do not start at zero for a listener who joins later. A text item that belongs to a timeline carries `timeline` and `media_time` in seconds. A new `id` means the source restarted, and earlier positions no longer apply.
