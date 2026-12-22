# Worked examples

Informative examples for the [unreleased draft](../draft/README.md). Names and values are invented, and `…` marks shortened values.

## From an address to a stream

Ben knows only `https://example.net`, and his network recognises his connection.

1. `GET https://example.net/.well-known/channel` gives `"role": "network"`, and `"address": "example.net"` in `service`.
2. `POST https://example.net/v1/tokens` with `Channel-Revision` and `{"audience": "example.net"}` gives a token for the root.

   ```json
   {"token": "eyJ…", "identity": "ben", "expires_at": "2026-12-21T12:10:00Z"}
   ```

3. `GET https://example.net/v1/services?q=film` with that token gives the cinema's record, with its `url` and `address`.

   ```json
   {"services": [{"name": "cinema", "description": "Plays films", "address": "cinema.example.net", "url": "https://cinema.example.net", "owner": "ana", "status": "online", "channels": ["…"]}]}
   ```

4. `POST https://example.net/v1/tokens` with `{"audience": "cinema.example.net"}` gives a token for the cinema.
5. `POST https://cinema.example.net/v1/access` with `{"channel": "/film", "right": "read"}` gives the grant.
6. `POST https://cinema.example.net/v1/connections` with `{"channel": "/film"}` gives a `url`. He opens it with the same token.

With a key instead, he sends a proof in step 2.

**Failure.** The token from step 2 is `unauthenticated` at the cinema, because it was issued for the root.

## Register an identity

Ben creates a key and writes to the root with a proof. He has no identity yet.

```http
POST /v1/queue/items HTTP/1.1
Host: example.net
Authorization: Bearer <channel-proof>

{"channel": "/", "id": "m-1", "content": "{\"type\":\"identity.register\",\"body\":{\"id\":\"ben\"}}"}
```

He pulls the reply with the same key and acknowledges it.

```json
{"item": {"id": "r-…", "sequence": 8, "content": "{\"in_reply_to\":\"m-1\",\"ok\":true,\"identity\":{\"id\":\"ben\"}}"}, "lease": "l-…"}
```

**Failure.** If `ben` is taken by another key, the reply has `"ok": false` and the code `conflict`. Nothing is registered. Another applicant who pulls at the same moment receives no item.

## Register a service

The owner reads `describe` from the unregistered service, which shows its proposed channels and a consent naming `ana`. Ana sends `service.register` with that consent. The reply holds the full record.

```json
{"in_reply_to": "m-2", "ok": true, "service": {"name": "helpdesk", "address": "helpdesk.example.net", "owner": "ana", "status": "online", "channels": [
  {"path": "/questions", "address": "helpdesk.example.net/questions", "delivery": "queue", "stream": "text", "queue_mode": "remove"},
  {"path": "/answers", "address": "helpdesk.example.net/answers", "delivery": "broadcast", "stream": "text"}]}}
```

**Failure.** Ben sends the same message. The consent names `ana`, so the reply is `access_denied`. A sender with no identity gets the same code.

## Look up a service

`GET /v1/services?q=questions` returns `helpdesk`, because search covers channels too.

**Failure.** `GET /v1/services/missing` is `not_found`. The same request with a token from another network is `unauthenticated`.

## Ask for access

```http
POST /v1/access HTTP/1.1
Host: helpdesk.example.net

{"channel": "/answers", "right": "read"}
```

```json
{"grant": {"identity": "ben", "channel": "/answers", "right": "read", "status": "granted"}}
```

Through MCP, Ben calls the tool `request_access` with the same input and gets the same object. He can also ask the root and add `"service": "helpdesk"`.

**Failure.** Ben asks for `read` on `/questions`. The service does not offer that to others, and the status is `refused`. This is a successful request with a negative answer. Pulling from `/questions` anyway is `access_denied`.

## Write, inspect, pull and consume

1. Ben calls `write_item` with `{"channel": "/questions", "id": "q-1", "content": "What is a channel?"}`.
2. Ana calls `inspect_queue`. It shows `q-1` as `available`. She calls it again and nothing has changed.
3. Ana calls `pull_item` and receives the content with a lease.
4. Ana calls `ack_item` with that lease. The queue is empty.

**Failure.** Ana's connection drops after step 3. The item shows as `leased`, then as `available` when the lease ends. Her next pull returns it again. An acknowledgement with the old lease is `conflict`.

## Follow a broadcast

Ben opens the URL from `connect`. Ana publishes an answer.

```text
id: 4
data: {"id":"a-1","sequence":4,"writer":"ana","content":"A place to send or receive one kind of stream."}
```

Items 1 to 3 were sent before Ben joined, so he does not receive them.

**Failure.** Ana withdraws Ben's grant. His stream ends, and opening it again is `access_denied`.

## Play a film's sound only

`connect` with `{"channel": "/film", "parts": "audio"}` returns:

```json
{"url": "https://cinema.example.net/film?parts=audio", "transport": "http-fmp4", "media_type": "audio/mp4", "parts": ["audio"], "state": "live", "timeline": {"id": "t-…", "epoch": "2026-12-21T12:00:00Z"}}
```

**Failure.** `"parts": "text"` is `invalid_request`. If the film's source is down, the answer is `unavailable`.

## Open a channel that is offline

Ana stopped the film. Ben's `connect` succeeds with `"state": "offline"` and no `timeline`. He opens the URL and gets a `200` response with no data. When Ana plays the film again, data arrives on the same response.

**Failure.** Cal has no access. He gets `access_denied`, and the channel stays offline.

## Say where a channel starts

`GET /v1/services?q=cinema` returns the film's record, which wakes nothing.

```json
{"path": "/film", "address": "cinema.example.net/film", "delivery": "broadcast", "stream": "audiovideo", "on_wake": "resume"}
```

Ben's client tells him that after a break the film continues where it stopped. It went offline at minute 10, so he opens it 20 minutes later and sees minute 10. With `skip_ahead` he would see minute 30, and with `restart` the beginning.

**Failure.** A queue with `on_wake`, or `"on_wake": "later"`, is `invalid_request`.

## Control a film through the network

The cinema lists its operation `play` in `describe`.

```json
{"name": "play", "method": "POST", "path": "/v1/operations/play", "channel": "/film", "right": "write", "read_only": false, "input": {"type": "object", "properties": {"video": {"type": "string"}}}}
```

An app that is signed in to the network as Ana calls it there.

```http
POST /v1/calls HTTP/1.1
Host: example.net

{"service": "cinema", "operation": "play", "input": {"video": "sintel.mp4"}}
```

The network issues a new token for the cinema and forwards the call. The answer is the cinema's own.

**Failure.** An app acting for Ben, who can only watch, gets `access_denied`. An app acting for Ana that asks for `decide_access` gets `not_found` from `call_service`, and `access_denied` from the cinema.

## Show a player in an AI app

The cinema has one view. `GET https://cinema.example.net/v1/views` gives:

```json
{"views": [{"name": "player", "description": "controls for the player", "operations": ["player_status", "pause", "next_part"], "shows": ["player_status"], "page_only": ["next_part"]}]}
```

`GET https://cinema.example.net/v1/views/player` gives the page. It contains:

```html
<meta name="channel-tool-prefix" content="">
```

Ana runs the network and has chosen the cinema. An app that is signed in there lists these tools, among others.

```json
{"tools": [
  {"name": "cinema__player_status", "_meta": {"ui": {"resourceUri": "ui://cinema/player", "visibility": ["model", "app"]}}},
  {"name": "cinema__pause", "_meta": {"ui": {"visibility": ["model", "app"]}}},
  {"name": "cinema__next_part", "_meta": {"ui": {"visibility": ["app"]}}},
  {"name": "call_service", "_meta": {"ui": {"visibility": ["model"]}}}]}
```

1. Ben asks the app what is playing. It calls `cinema__player_status`, reads the resource `ui://cinema/player` and shows the page. The element now has `content="cinema__"`.
2. The app gives the page the result, and the page shows the title and the position.
3. Ben presses Pause. The page asks the app to call `cinema__pause`, and the root forwards the call.

**Failure.** Ben can only watch, so step 3 is `access_denied`, as it would be without the page. If the page asks for `call_service`, the app refuses. The cinema's page is not offered at all on a network whose operator has not chosen the cinema.

## Malformed input and an unavailable service

`{"channel": "/questions", "contnet": "typo"}` is `invalid_request` and names the unknown field. Nothing is written. If `helpdesk` has stopped, asking the root to forward an access request is `unavailable`. The service still appears in search, and turns `stale` after 90 seconds.
