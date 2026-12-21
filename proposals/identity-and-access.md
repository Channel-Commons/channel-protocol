---
id: identity-and-access
status: accepted
---

# Identity, ownership and access

## Problem

A new participant has no identity, so the network cannot address a private reply to it. A service meeting a client for the first time needs to know which identity it is, without asking the network about every request. A service process also needs an owner, and the owner should not have to copy a private key onto the machine that runs it.

## Example

Ana registers from a laptop. Her service runs on a server. She becomes its owner without her key leaving the laptop. Ben asks to watch a channel and waits. Ana approves him, then withdraws the approval while he is watching, and his stream ends. A third participant cannot read Ana's registration reply and cannot claim her service.

## Proposed change

1. A participant creates an Ed25519 key. A short **proof** signed by that key authenticates it to the network root before and after registration. Replies are addressed to the key.
2. `identity.register` binds an identifier to the key. One key holds one identity in a network.
3. The network issues a **token** naming the identity and one service. It lasts ten minutes at most. The service checks it with the network's public key. A token for one service is useless at another.
4. A service has its own key and signs a **consent** naming its owner and name. The network registers the service only when the sender is that owner. The service stays closed until then.
5. The service decides access. Each grant covers one identity, one channel and one right, `read` or `write`. It can expire or be withdrawn, and either one ends open streams.
6. The network can forward an access request. The token it presents records that the network acted for the identity.

How a service decides, and any roles beyond owner, stay with the service.

## Alternatives

- **Shared secret issued at registration.** Simple. The reply that carries it still needs a private address, and anyone holding a copy is the identity.
- **Sign every request.** Stolen tokens would be useless. General MCP clients can send a bearer header but cannot sign each request.
- **OAuth.** Widely supported and a good fit for a public network. It needs an existing sign-in, which a blank network does not have. Revisit before a public deployment.
- **Use the private network's own identities.** Free on Tailscale. It would tie the protocol to one product.

## Compatibility

Nothing is deployed. Proofs and tokens state their kind, so another kind can be added and refused clearly by older services.

## Security and privacy

A stolen token works at one service until it expires. Connections must be encrypted outside a single machine. A lost key loses the identity, since recovery and key replacement are undefined. The first participant to claim an identifier gets it, so an owner should register before configuring a service to trust that name. The network can issue a token for any of its identities and must be trusted to that extent. Token expiry does not end a stream that is already open. Withdrawal does.

## Evidence

The [conformance cases](../spec/conformance/README.md) cover tokens that are expired, for another service or from another network, a claim by a non-owner, and withdrawal during a stream. A common client that cannot supply a bearer token would change the design.

## Review

No objections recorded. Open questions: how to replace a lost key, and whether an open stream should also end when its token expires.

## Decision

2026-12-21. Neal Riley accepted this proposal. He recorded no reasons beyond the case made above. No dissent was raised, and nobody outside the project has reviewed the design. The open questions above remain.

## Follow-up

- [Identity and access draft](../spec/draft/identity-and-access.md)
- [Trial between two machines](../docs/integrations/2026-12-21-film-broadcast-on-tailscale.md)
- 2026-12-21, answers to the open questions. Neal: how people are identified, and how a lost key is replaced, is for each network to decide. A stream needs an authenticated request to start. [Identification](identification.md) proposes the change
