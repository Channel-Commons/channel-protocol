# Conformance cases

Cases for the [unreleased draft](../draft/README.md). Each starts from an empty network with synthetic data. **Run each case over REST and over MCP.** It fails if either run differs from the expected result or from the other. Text streams over MCP use `listen`. Media streams are opened from `connect` in both runs.

`ana` owns the service, `ben` is another identity, and `cal` is a third. A result code is an [error code](../draft/records.md#errors).

## Registration

Role: network root. Rules: [registration messages](../draft/operations.md#registration-messages), [retries](../draft/operations.md#retries), [ownership](../draft/identity-and-access.md#ownership).

| Case | Steps | Expected |
| --- | --- | --- |
| REG-1 | An unknown key registers `ben` and pulls | Reply to that key with the identity |
| REG-2 | Another key registers `ben` | `conflict`. The first identity is unchanged |
| REG-3 | Repeat the REG-1 message after acknowledging its reply | The same reply is offered again. One identity exists |
| REG-4 | Repeat its `id` with other content | `conflict` |
| REG-5 | Another key inspects and pulls while a reply waits | No items |
| REG-6 | Register the id `Not Valid` | `invalid_request` |
| SVC-1 | `ana` registers a service with two channels | Both appear in search with assigned addresses |
| SVC-2 | `ben` registers another service with the same name | `conflict` |
| SVC-3 | A key with no identity registers a service | `access_denied` |
| SVC-4 | `ben` uses a consent that names `ana` | `access_denied` |
| SVC-5 | Register a channel with an unknown stream type, then a queue without a mode | `invalid_request` twice |
| SVC-6 | `ben` updates the service, then `ana` does | `access_denied`, then the new description in lookup |
| SVC-7 | No heartbeat for the stale period | Still listed, as `stale` |
| SVC-8 | Restart the root | Identities, services and pending replies remain |
| SVC-9 | `ana` withdraws the service | Lookup is `not_found`. `ben` cannot take the name |
| SVC-10 | Use an unregistered service | `describe` works. Everything else is `unavailable` |

## Identity and access

Role: service. Rules: [tokens](../draft/identity-and-access.md#tokens), [grants](../draft/identity-and-access.md#grants).

| Case | Steps | Expected |
| --- | --- | --- |
| IDN-1 | Use no credential, a token from another network, one for another service, an expired one and a proof | `unauthenticated` each time |
| ACC-1 | `ben` finds `/questions` and pulls without a grant | `access_denied` |
| ACC-2 | `ben` requests an open right | `granted` |
| ACC-3 | `ben` requests a right that needs approval, then `ana` grants it | `pending`, then usable |
| ACC-4 | `ben` holds only `write` and pulls | `access_denied` |
| ACC-5 | `ana` withdraws while `ben` listens | His stream ends within 5 seconds. A new request does not restore access |
| ACC-6 | A grant expires while `ben` listens | His stream ends within 5 seconds |
| ACC-7 | `ben` decides access | `access_denied` |
| ACC-8 | `ben` asks through the root | Same grant as asking directly |
| ACC-9 | Ask through the root while the service is stopped | `unavailable` |
| ACC-10 | Ask through the root about a service that describes an operation at another host | `unavailable`. The other host receives nothing |
| REV-1 | Send an unknown revision | `unsupported_revision` with the supported list |
| INP-1 | Send an unknown input field | `invalid_request` |

## Delivery

Role: service. Rules: [queue](../draft/delivery.md#queue), [broadcast](../draft/delivery.md#broadcast).

| Case | Steps | Expected |
| --- | --- | --- |
| QUE-1 | Inspect twice, then pull | Inspecting changed nothing and returned no content |
| QUE-2 | `remove` with A and B. Two readers pull once each | A, then B |
| QUE-3 | `retain` with A and B. Two readers each read to the end | Each gets A, then B |
| QUE-4 | A reader pulls A and does not acknowledge | A is available again after the lease, before B |
| QUE-5 | Acknowledge after the lease ended | `conflict` |
| QUE-6 | Pull from an empty queue | No item and no error |
| QUE-7 | Write the same `id` twice, then with other content | One item, then `conflict` |
| BRD-1 | Publish with no listeners | Succeeds |
| BRD-2 | Join after three items | The first item received is the fourth |
| BRD-3 | Leave, miss one item and rejoin | The gap shows in `sequence` |
| BRD-4 | One listener stops reading | The sender and other listeners are not delayed |
| DEMO-1 | The [first exchange](../../proposals/first-exchange.md#example), from an empty network | `ben` and `cal` receive the answer. `cal` cannot read questions |

## Media

Role: service. Rules: [media](../draft/delivery.md#media), [timelines](../draft/delivery.md#timelines), [clips](../draft/delivery.md#clips).

| Case | Steps | Expected |
| --- | --- | --- |
| MED-1 | Open an `audiovideo` broadcast | Decodable picture and sound |
| MED-2 | Ask for `video`, then `audio`, then `text` | Only that part each time, then `invalid_request` |
| MED-3 | Join twice, some seconds apart | The second starts later on the timeline |
| MED-4 | Open separate `video`, `audio` and caption channels | One timeline `id`. Captions match media time |
| MED-5 | Withdraw access during playback | The stream ends within 5 seconds |
| MED-6 | Stop the source | `unavailable`, then recovery with a new timeline |
| MED-7 | Pull a clip, break the transfer, and do not acknowledge | The item is delivered again |
| MED-8 | Pull a clip by download and by stream, then acknowledge | Both transfers work. Only acknowledging consumes it |
| MED-9 | Withdraw access from a listener that reads slowly, and during a clip | Both transfers end within 5 seconds |
