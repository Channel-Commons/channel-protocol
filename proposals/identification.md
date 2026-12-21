---
id: identification
status: accepted
---

# How a network recognises people

## Problem

[Identity and access](identity-and-access.md) requires every participant to hold a key and sign with it. That works on a blank network. It fails for a common AI app, which can send a token and open a sign-in page but cannot sign with a stored key. It also ignores recognition that a network already has, such as a private network that knows whose device is calling. The accepted text says a lost key loses the identity, although a network that knows its members could recover it.

## Example

Ana's private network knows which devices are hers. She opens a player on one of them. The network recognises her and issues a token, with no key on that device. Later an AI app asks to use the network. Ana allows it on a page served by the network, and the app gets tokens that name both her and the app. She asks it to approve Ben's access, and the service refuses, because an app cannot do that for her. A device that the network does not know gets no token.

## Proposed change

1. A network chooses how it recognises people, how it replaces a lost credential and which devices or accounts belong to an identity. It lists the ways it offers in `describe` as `identification`.
2. Three ways have defined meanings. `key` is the existing proof. `connection` means the network recognises the caller from the connection itself, and `issue_token` then needs no credential. `oauth` means that apps can use [MCP authorization](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization). A network can offer others.
3. Whichever way is used, a service sees the same thing: a short token naming one identity and one service, signed by the network. Services need no change when a network adds a way to sign in.
4. A token given to an app names the app. It can use whatever the identity can use. It cannot perform an owner's decisions or change registrations.
5. Expiry of a token stops new requests. A stream needs an authenticated request to start, and then runs until it ends, access is withdrawn or the listener leaves.

Services and the network root keep their keys. This replaces points 1 and 2 of [identity and access](identity-and-access.md) for people only. The rest of that decision stands.

## Alternatives

- **Require keys everywhere.** One way to test. Apps that cannot sign would each need a local helper holding the user's key.
- **Require OAuth everywhere.** Widely supported. A small private network would have to run a sign-in service it does not need.
- **Let services recognise connections themselves.** No token to steal. Every service would depend on one kind of network, and forwarded requests would lose the caller.
- **Give apps the full identity.** Simpler. An app misled by something it read could then let a stranger in.

## Compatibility

Nothing is released. A client that only knows `key` still works on a network that lists it. A client that finds no way it knows can say so before asking for anything. A service that does not check for the app name would let an app decide access, so the revision changes.

## Security and privacy

`connection` is only as good as the private network behind it. Any program on a recognised device acts as its owner, so a network should name the devices it accepts instead of accepting every device of an account. A web page open in a browser on that device must not gain the same power, so recognition alone grants nothing except a token, and never to a request made by another site. Sign-in pages must show which app is asking and where it will be sent. Tokens for apps last ten minutes and can be renewed until the identity removes the app.

## Evidence

The [conformance cases](../spec/conformance/README.md#identification) cover an unknown device, an app that tries to decide access, a removed app and a token for another service. A network whose members cannot be recognised in any listed way would need another one.

## Review

Neal asked on 2026-12-21 that identification be left to each network, and that a stream need authentication to start. No objections recorded. Open question: should an identity be able to give an app fewer channels than it has itself?

## Decision

2026-12-21. Neal Riley accepted this proposal, after it was built and [tried with two AI apps](../docs/integrations/2026-12-21-controlled-film-on-tailscale.md). No reasons beyond the case made above were recorded. No dissent was raised, and nobody outside the project has reviewed the design. It replaces the part of [identity and access](identity-and-access.md) that requires a key from every person. The rest of that decision stands. The open question above remains.

## Follow-up

- [Identity and access draft](../spec/draft/identity-and-access.md)
- [Trial with an AI app](../docs/integrations/2026-12-21-controlled-film-on-tailscale.md)
- Replaces part of [identity and access](identity-and-access.md)
