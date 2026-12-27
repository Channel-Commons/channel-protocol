---
id: leaving
status: draft
---

# Leaving a network

## Problem

A person can join a network and cannot leave it. There is a message to register an identity and none to remove one. The operator could delete the record by hand, but nothing says what happens to the name. If someone else could take it, they would inherit every grant that services hold for that name.

On a public network, people may also have a right to have their data removed.

## Example

Ben leaves Ana's network. His apps and keys stop working at once, and his display name is gone. A year later somebody asks for the name `ben` and gets `conflict`. The grants that services still hold for `ben` give nobody anything.

## Proposed change

1. A new message `identity.remove` for the root's `/` queue, sent by an identity about itself, with an empty body. An app cannot send it, like every registration message.
2. The network refuses it with `conflict` while the identity owns a service that is not withdrawn.
3. Otherwise the root removes the display name, the keys and the apps, and answers. It MUST refuse the identity's credentials from then on. Tokens already issued end within 10 minutes.
4. The name MUST stay reserved, for nobody.
5. The network SHOULD say how long copies stay in its backups.

What a person wrote to a service is with that service. Its owner decides about it, and this change does not reach it. An operator can remove a person in the same way, without a message.

## Alternatives

- **Leave it to each operator.** Nothing to add. The rule about the name matters to services, which cannot see what the operator did.
- **Free the name after a time.** Names last longer. Every service would have to remove its grants first, and nobody can check that.
- **Tell every service that a person has left.** Services could remove grants and content. The root would tell every service about every person who leaves, and could not make them act.

## Compatibility

Nothing is released. Older roots answer `invalid_request` to an unknown message. Services need no change.

## Security and privacy

Someone who holds a person's key could remove the identity for good. A network can ask for a second confirmation on [its page](person-page.md), if it has one. The reserved name itself remains, so a name that identifies a person stays on record. Services and backups keep what they had.

## Evidence

None yet. The planned check removes an identity that has an app, a key and a grant. All three must stop working, a new registration of the name must be refused, and an owner of a service must get `conflict`.

## Review

Pending.

## Decision

## Follow-up
