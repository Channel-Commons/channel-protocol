---
id: network-key-change
status: draft
---

# Changing the network's key

## Problem

One key signs every token of a network. `describe` shows that one key, and a service keeps it from its first registration. The draft has no way to replace it.

A service that kept the old key cannot tell a planned change from an impostor. The reference refuses the new key until someone deletes the service's state, and its grants and queues go with it. So a key is never changed, although good practice is to change it, and a move away from a key service that does not give keys back is impossible.

## Example

Ana's network signs with a key that stays inside a cloud provider's key service. She moves to another provider. She announces the new key, waits a day and switches. Her services and Ben's take the new key by themselves. No grant is lost and no stream ends.

## Proposed change

1. A new signed object, `channel-succession`, signed by the current key. Its claims are `iss` (the network's name), `key` (the next key) and `iat`.
2. The network object gets an optional list `successions`, oldest first.
3. The network SHOULD show a succession for at least 24 hours before it signs with the next key. It MUST keep showing it afterwards, so that a service that was away can follow.
4. A service that finds a succession signed by the key it trusts MUST accept tokens signed by either key. Once `describe` shows the next key as `key`, it MUST stop accepting the old one after 11 minutes, when the last token has expired.
5. A service MUST NOT take a new key without a valid succession from the key it trusts, unless its owner confirms it.

A lost key has no succession. Then every owner confirms the new key by hand, as today.

## Alternatives

- **No change of key.** Nothing to build. One leak or one lost account ends the network.
- **A list of valid keys, trusted because it came over HTTPS.** Common for web sign-in. Whoever takes over the address could then add a key, and today that is not enough.
- **A second key, named in advance and kept offline, that alone may name the next one.** It also covers theft and loss. Every operator must then keep a secret safe for years. It could be added later in the same form.

## Compatibility

Nothing is released. Older services ignore `successions` and refuse the new key, as now. The change is safe only when every service on a network knows the rule, so it is easier before a release than after.

## Security and privacy

Whoever steals the key can also sign a succession. They can already act as anyone, so the thief gains time and not rights. The operator then needs the slow way, by hand.

A key service that never gives a key back lowers the risk of theft and raises the cost of leaving. With this change both are possible.

## Evidence

None yet. `reference/service` compares the key at each heartbeat and refuses a changed one, which shows the problem. The planned check has two services, one of them stopped during the change. Both must accept new tokens, refuse old ones after 11 minutes, and refuse a key that has no succession.

## Review

Pending.

## Decision

## Follow-up
