---
id: on-wake
status: accepted
---

# Where a channel starts when it wakes

## Problem

An accepted decision lets a broadcast go [offline](channel-state.md) when nobody listens and wake for the next listener. It leaves open what that listener will find. A film can wait where it stopped, move on as if it had never stopped, or begin again. All three are reasonable, and all three look the same: `offline`, then `live`.

A person choosing a channel cannot tell whether they will miss anything by coming back later. An app cannot tell them. Today a service can only say so in its description, which apps cannot act on, or through an operation of its own, which other clients do not know. `connect` cannot help either, because asking may already wake the channel.

## Example

Ana's cinema has three channels. Each went offline at minute 10. Ben looks at them 20 minutes later.

| Channel | Ben's app says today | With this proposal | When he opens it |
| --- | --- | --- | --- |
| `/film` | Offline | Offline. Continues where it stopped | Minute 10 |
| `/tv` | Offline | Offline. Keeps to its schedule | Minute 30 |
| `/welcome` | Offline | Offline. Starts from the beginning | The beginning |

**Success.** Ben's app shows the third column from the search result alone, and no channel wakes. Each channel then starts at the place in the last column, within the few seconds that joining a stream already takes.

## Proposed change

1. A broadcast channel's [record](../spec/draft/records.md#channel) can have a field `on_wake`, set by the owner. It says where the channel starts when it goes from `offline` to `live`.

   | Value | The channel starts |
   | --- | --- |
   | `resume` | Where it went offline |
   | `skip_ahead` | Where it would be if it had never gone offline |
   | `restart` | At its beginning |

2. The field is optional. Without it, or with a value the client does not know, the client makes no promise to the listener.
3. A service that sets it must wake that way unless someone with `write` has chosen another place in the meantime. A service that cannot keep its place, for example across a restart, must not say `resume`.
4. A queue must not have the field.

It describes waking and nothing else. Someone who opens a channel that is already `live` joins what the others are receiving, whatever the value. `resume` is one place shared by everyone, not a bookmark for each person.

These stay outside the proposal: when a channel goes offline, what is showing now, the exact position, and a personal place for each listener.

## Alternatives

- **Keep the current behavior.** It costs nothing, and a description can say it in words. Every client then shows the same "offline" for three different experiences.
- **Return it from `connect`.** It could be exact, such as "minute 30". `connect` needs `read` and may wake the channel, so nobody could use it to decide whether to open one.
- **Standardise the current position.** It answers more. It needs a shared idea of a title and a length, which a camera or a conversation does not have, and changes too often for a record.
- **Require one behavior.** Clients need nothing new. A serial, a television channel and a welcome screen each need a different one.

A small service can leave the field out. The cost falls on services that set it, which must keep the promise, and on networks, which must store it.

## Compatibility

Nothing is released.

| Service | Network | Client | Result |
| --- | --- | --- | --- |
| Sets the field | Knows it | Older | Ignores the field, as the draft requires. Shows "offline" as today |
| Leaves it out | Either | Newer | Shows "offline" as today |
| Sets the field | Older | Either | Registration is refused with `invalid_request`, because a network must refuse unknown fields |

The last row sets the order: networks change first. A service can register without the field until then. Changing the value later changes the record, so the owner has to register it again.

## Security and privacy

A network lists records to every identity by default, so people without access would learn how a channel behaves. They would not learn whether anyone is watching or how far they got.

With `resume`, a listener can see roughly where earlier listeners stopped, and one listener's viewing moves the place for everyone. The behavior exists today. The field makes it visible, and an app should not present it as private to one person.

The field has fixed values and no free text, so it gives a hostile service no new way to instruct an AI app. A service can still make a false claim. The harm is a disappointed listener.

## Evidence

On 2026-12-21 three services built on the [reference implementation](../reference/README.md) ran on a private network, one for each behavior. A listener watched for 12 seconds and left. A second came after the channel had gone offline.

| Behavior | First listener left at | Offline after | Second listener started at |
| --- | --- | --- | --- |
| `resume` | 10.8 s | 60 s | 10.8 s |
| `skip_ahead` | 190.4 s | 30 s | 227.8 s, the place by the clock |
| `restart` | 72.2 s, in a later scene | 11 s | The first scene |

The `resume` service freezes the film as soon as the last listener leaves, so it goes offline at the place where they left.

This shows that the three behaviors work and that the standard answers cannot tell them apart. It does not test the field, which no service, network or client has yet. The program is not published, so others cannot repeat the trial. One person ran it, with one implementation in every role.

**Planned check.** For each value, let a channel go offline at a known place, wait, open it and compare the first picture with the table above. Confirm that reading the record wakes nothing, that a client without the field still plays, and that a queue with the field is refused.

**What would change this.** A real service that fits none of the three values, or listeners who are told and still get a surprise.

## Review

The gap was found while building the three services. No objections recorded.

One correction, found while building it: the example says that Ben's app shows "Offline" from the search result alone. A record does not say whether a channel is offline. The app can show the rest of that column, and the rule is unaffected.

Open questions:

- Is the field useful enough on its own, or do people first need to know what is showing now?
- Should a channel that never goes offline, such as a camera, say `skip_ahead` or leave the field out? This proposal allows both.

## Decision

2026-12-21. Neal Riley accepted this proposal before the field was built. No reasons beyond the case made above were recorded. No dissent was raised, and nobody outside the project has reviewed the design. The open questions above remain. It adds to [channel state](channel-state.md) and changes nothing decided there.

## Follow-up

- [Channel record](../spec/draft/records.md#channel) and [where a channel starts](../spec/draft/delivery.md#where-a-channel-starts), in revision `draft-2026-12-21.3`
- [Example](../spec/examples/README.md#say-where-a-channel-starts) and [conformance cases](../spec/conformance/README.md#channel-state)
