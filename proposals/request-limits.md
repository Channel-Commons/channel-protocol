---
id: request-limits
status: draft
---

# Limits on a public network

## Problem

A public network must refuse someone who asks too often. The draft has no answer for it. `unavailable` means that something is broken and retrying may help, so a client retries, which makes it worse. `access_denied` says that a right is missing.

The root must also remember too much. Any key can write to `/`, without an identity. For a registration message, the network "MUST offer the original reply again" when it is repeated ([retries](../spec/draft/operations.md#retries)), with no end. A stranger can create keys for nothing and make the root store messages for ever.

## Example

A faulty script asks Ana's root for a token a hundred times a second. It gets `rate_limited` with 20 seconds to wait, waits, and carries on. A real fault still shows as `unavailable`.

A stranger sends a million registration messages with new keys. Each is refused, and a day later nothing of them is left.

## Proposed change

1. A new error code `rate_limited`, HTTP 429. The caller has asked too often or has too much open. The request had no effect. Retry later, unchanged.
2. The error object MAY have `retry_after_seconds`. A client MUST wait that long, or a growing time without it.
3. A client MUST treat HTTP 429 without an error object as `rate_limited`. It may come from equipment in front of the service.
4. What is limited, and how much, is the choice of each network and service. They SHOULD say it in their documentation.
5. The root MAY forget a message from a key without an identity, and its reply, 24 hours after the message arrived. It then treats a repeated message as new.
6. When the root forwards a request and the service answers `rate_limited`, the root passes that on.

## Alternatives

- **Use `unavailable` with a time to wait.** No new code. A person reading it still looks for a fault, and older clients retry at once.
- **Leave it to HTTP.** 429 and `Retry-After` exist. A call over MCP has no HTTP status of its own, so the two interfaces would differ.
- **Fix the limits in the draft.** Comparable networks. A home network and a public one have nothing in common here.
- **Refuse unknown keys before storing anything.** Possible where a network does not offer `key`. An open network needs point 5.

## Compatibility

Nothing is released. An older client that meets an unknown code should show the message and stop, which is safe. A client that repeats a registration message after more than a day may get `conflict` if the first one had succeeded, which tells it the truth.

## Security and privacy

A limit counted by address can shut out people who share one. A limit counted by identity needs a valid credential first, so a stranger must be stopped by address. A clear answer helps an attacker to find the limit. That matters less than telling an honest client to wait.

Forgetting messages also removes what strangers sent.

## Evidence

None yet. The reference root stores every registration message and its reply, also from keys without an identity, and removes none. The planned check sends too many requests over REST, over MCP and through the root, and expects the same code each time, with no effect.

## Review

Pending.

## Decision

## Follow-up
