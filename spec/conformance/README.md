# Conformance cases

Cases for the [unreleased draft](../draft/README.md). Each starts from an empty network with synthetic data. **Run each case over REST and over MCP.** It fails if either run differs from the expected result or from the other, unless the case names one of them. Text streams over MCP use `listen`. Media streams are opened from `connect` in both runs.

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
| SVC-11 | Register a broadcast with each `on_wake` value, then one with an unknown value, then a queue with one | Search shows the first three. `invalid_request` for the others |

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

## Channel state

Role: service. Rules: [channel state](../draft/delivery.md#channel-state).

| Case | Steps | Expected |
| --- | --- | --- |
| STA-1 | `connect` to a live channel | `live`, with a timeline |
| STA-2 | `connect` to a channel that was stopped on purpose | `offline`, without a timeline or an error |
| STA-3 | Open the offline channel, wait, then start it | No data, then a stream that decodes from the start |
| STA-4 | Take the channel offline while `ben` watches | His stream ends. Opening it again waits |
| STA-5 | Leave an on-demand channel idle, then connect with access | It wakes and plays |
| STA-6 | Connect to the same idle channel without access, and with no credential | `access_denied` and `unauthenticated`. It stays offline |
| STA-7 | For each `on_wake` value, let the channel go offline at a known place, look it up, wait, then open it | Looking it up wakes nothing. It starts where it went offline, where it would be by now, or at its beginning |

## Media

Role: service. Rules: [media](../draft/delivery.md#media), [timelines](../draft/delivery.md#timelines), [clips](../draft/delivery.md#clips).

| Case | Steps | Expected |
| --- | --- | --- |
| MED-1 | Open an `audiovideo` broadcast | Decodable picture and sound |
| MED-2 | Ask for `video`, then `audio`, then `text` | Only that part each time, then `invalid_request` |
| MED-3 | Join twice, some seconds apart | The second starts later on the timeline |
| MED-4 | Open separate `video`, `audio` and caption channels | One timeline `id`. Captions match media time |
| MED-5 | Withdraw access during playback | The stream ends within 5 seconds |
| MED-6 | Make the source fail | `unavailable`, then recovery with a new timeline |
| MED-7 | Pull a clip, break the transfer, and do not acknowledge | The item is delivered again |
| MED-8 | Pull a clip by download and by stream, then acknowledge | Both transfers work. Only acknowledging consumes it |
| MED-9 | Withdraw access from a listener that reads slowly, and during a clip | Both transfers end within 5 seconds |

## Service operations

Roles: service and network root. Rules: [a service's own operations](../draft/operations.md#a-services-own-operations). Each case runs directly and through `call_service`, with the same outcome.

| Case | Steps | Expected |
| --- | --- | --- |
| OPS-1 | Read `describe` | Each operation has its input, channel, right and `read_only` |
| OPS-2 | The owner controls a channel that `ben` is watching | The effect shows in his stream, which never breaks |
| OPS-3 | `ben` has `read` only and calls an operation that needs `write` | `access_denied`. Nothing changes |
| OPS-4 | `ben` calls one that needs `read`, before and after a grant | `access_denied`, then a result |
| OPS-5 | Send an unknown field, then a value out of range | `invalid_request` twice |
| OPS-6 | Ask the root to forward `decide_access`, `pull_item` and an unknown name | `not_found` each time. The service receives nothing |
| OPS-7 | Forward to a stopped service | `unavailable` |
| OPS-8 | `ben` calls an operation that answers with a channel's content, before and after a grant of `read` | `access_denied`, then the same content |
| OPS-9 | Ask the root for an answer larger than its limit, then for a small one | `unavailable`, then the answer. Asked directly, the service gives both |

## Identification

Roles: network root and service. Rules: [identification](../draft/identity-and-access.md#identification), [apps](../draft/identity-and-access.md#apps). Cases that need a way the network does not offer do not apply.

| Case | Steps | Expected |
| --- | --- | --- |
| SGN-1 | `issue_token` from a recognised connection, without a credential | A token for that identity |
| SGN-2 | The same from an unknown device, and from a page of another site | `unauthenticated` both times |
| SGN-3 | Any other operation from a recognised connection without a credential | `unauthenticated` |
| SGN-4 | An app signs in and calls an operation through the root | It succeeds. The service sees the identity and the app |
| SGN-5 | The app calls `decide_access` at a service, and sends the root a registration message over REST | `access_denied` both times |
| SGN-6 | The app uses its token for the root at a service | `unauthenticated` |
| SGN-7 | Sign in with a changed return address, a wrong verifier, or a code used twice | Refused each time. A reused code also ends the first sign-in |
| SGN-8 | Renew, wait until a repeat is no longer accepted, then use the first renewal token again | The second attempt fails and ends the app's sign-in |
| SGN-9 | Remove the app, then renew | Refused |
| SGN-10 | Over MCP, the app lists the root's tools and calls each one that [it does not get](../draft/operations.md#what-an-app-gets-over-mcp). Then it calls `issue_token` over REST | None is listed. Each call fails like a call to an unknown tool. REST gives a token |

## Views

Roles: service and network root. Rules: [views](../draft/views.md), whose proposal is not accepted yet. Tools and resources are read over MCP in both runs. The service has a view whose page calls operations, and one of these is in `page_only`.

| Case | Steps | Expected |
| --- | --- | --- |
| VIE-1 | Read the list and each page at the service, without a credential | The list follows the rules. Each page is HTML, has the header `Content-Security-Policy: sandbox` and holds the prefix element once |
| VIE-2 | List tools and resources at the service's MCP endpoint, and read each resource | The pages are those of VIE-1. Every tool has the right `visibility`, and each operation in `shows` has the view's address |
| VIE-3 | The operator chooses one of two services with views. Do the same at the root | Only its views are there. In the page only the prefix has changed, and it matches the names of the service's tools. No origin or permission is declared |
| VIE-4 | Stop the chosen service until the root no longer offers its view | Every tool that remains is for the model only |
| VIE-5 | The operator chooses no service | No view is offered, and no tool has a `resourceUri` |
| VIE-6 | An app for `ana`, then one for `ben` who has only `read`, call a tool of the page that needs `write` | It works for `ana`. `access_denied` for `ben`, and nothing changes |
| VIE-7 | A chosen service offers a good view among others that break one rule each. A list in the good view names `decide_access` and an unknown operation | Only the good view is offered. `decide_access` is not offered to pages. The service's operations work |
| VIE-8 | Two views show the same operation | Its tool has the address of the first |
| VIE-9 | A chosen service offers 4 views with pages of 262,144 bytes | All are offered, whole |
| VIE-10 | Call the operation in `page_only` without the page, directly and through the root, with and without `read` | The same results and errors as for any other operation |
