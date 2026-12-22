# Channel Protocol draft

**Revision `draft-2026-12-21.3`. Unreleased.** Nine accepted [proposals](../../proposals/README.md) are behind it. The latest is [what a network can see and carry](../../proposals/network-content.md). **[Views](views.md) and [what an app gets over MCP](operations.md#what-an-app-gets-over-mcp) come from a [proposal that is not accepted yet](../../proposals/views.md).** Nothing here is a published requirement. Identify a trial by the Git commit it used.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be interpreted as described in BCP 14, [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119.html) and [RFC 8174](https://www.rfc-editor.org/rfc/rfc8174.html), when they appear in capitals.

## Contents

| Part | Covers | Proposal |
| --- | --- | --- |
| [Records](records.md) | Identities, services, channels, addresses and errors | [First exchange](../../proposals/first-exchange.md), [stream types](../../proposals/stream-types.md) |
| [Operations](operations.md) | Every operation, with its REST and MCP form | [First exchange](../../proposals/first-exchange.md), [service operations](../../proposals/service-operations.md), [network content](../../proposals/network-content.md), [views](../../proposals/views.md) |
| [Inputs and results](messages.md) | The fields of every operation | The same as operations |
| [Identity and access](identity-and-access.md) | Identification, proofs, tokens, ownership and grants | [Identity and access](../../proposals/identity-and-access.md), [identification](../../proposals/identification.md), [network content](../../proposals/network-content.md) |
| [Delivery](delivery.md) | Queues, broadcasts and media | [Delivery](../../proposals/delivery.md), [channel state](../../proposals/channel-state.md), [where a channel starts](../../proposals/on-wake.md) |
| [Views](views.md) | Pages that AI apps show beside a result | [Views](../../proposals/views.md), not accepted yet |

[Worked examples](../examples/README.md) are informative. [Conformance cases](../conformance/README.md) check the rules.

## Scope

A **network** contains identities, services and channels. None of them has standing in another network. An **identity** is a participant. A **service** has one owning identity and offers **channels**. A **client** acts for an identity.

Out of scope are links between networks, categories of identity, roles beyond owner, public access without an identity, storage, search ranking, and web interfaces other than [views](views.md).

## Roles

An implementation can claim one or more roles.

- **Network root.** Runs the administration service: registration, tokens, lookup and forwarding.
- **Service.** Describes itself, decides access and delivers its channels.
- **Client.** Registers, finds services, gets access and uses channels.

## Revisions

A client MAY send the header `Channel-Revision`. If the service does not support that revision, it MUST answer `unsupported_revision` and list the revisions it supports. Without the header, the service uses its newest revision. `describe` lists supported revisions.
