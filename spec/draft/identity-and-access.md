# Identity and access

Unreleased draft. See the [draft index](README.md) for status and conventions.

## Identification

A network decides how it recognises people, how it replaces a lost credential, and which accounts or devices belong to an identity. It MUST list the ways it offers in `describe`, as `identification` in its `network` object. A client MUST ignore ways it does not know.

| Way | Meaning |
| --- | --- |
| `key` | A [proof](#proofs) signed by the identity's key |
| `connection` | The network recognises the caller from the connection. `issue_token` needs no credential |
| `oauth` | Apps use [MCP authorization](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization), as described in [apps](#apps) |

Recognising a connection MUST give nothing except a token or a page on which the person decides about an app. A network MUST NOT accept it for a request made by a page of another site. The request for a token MUST carry `Channel-Revision`, which such a page cannot add without permission. Every other request needs a credential.

## Keys

Each service and network root has an Ed25519 key. So does each identity on a network that offers `key`. A public key is written `ed25519:` followed by its 32 bytes in unpadded base64url. The identifier names a participant. Only the key proves it.

Signed objects are JSON Web Tokens ([RFC 7519](https://www.rfc-editor.org/rfc/rfc7519.html)) using `alg` `EdDSA`. The `typ` header states the kind. A receiver MUST refuse a kind it did not expect, and ignores claims that it does not know. Receivers MAY allow 30 seconds of clock difference.

| `typ` | Signed by | Claims |
| --- | --- | --- |
| `channel-proof` | Participant | `key`, `aud` network name, `iat`, `exp` |
| `channel-token` | Network | `iss` network name, `sub` identity, `aud` service address, `iat`, `exp`, `act` when forwarded, and `app` when issued to an app |
| `channel-consent` | Service | `key`, `aud` network name, `sub` service name, `owner` |

## Proofs

A proof authenticates a key to the network root. It MUST expire within 60 seconds of `iat`. The root accepts a proof from any key for `write_item`, `inspect_queue`, `pull_item` and `ack_item` on `/`. That is how an applicant registers and reads its reply before it has an identity. Other operations need a key that belongs to a registered identity, or to a registered service where the [operation table](operations.md#network-root) says so.

Services other than the root MUST NOT accept proofs.

## Tokens

`issue_token` takes `audience`, a service address, and returns a [token](messages.md#issue_token) for the identity that the network recognised. A token MUST expire within 10 minutes. The root also accepts a token addressed to itself. If a token was used to ask for one of those, the new one MUST NOT outlast it.

A service MUST check the signature with the network's key, the issuer, its own address as audience, and expiry. Any failure is `unauthenticated`. Expiry stops new requests. A stream needs a valid token to start and does not end when that token expires.

`act` holds `network` when the root forwards a request. The service decides exactly as it would for a direct request.

## What a network can see

The people who run a network control it. It signs every token, so they can act as any identity at any service, and read every channel. This draft gives no protection from them. Before offering or sending something private, a participant should decide whether to trust them with it.

## Apps

An app acts for an identity after the person has allowed it. On a network that offers `oauth`, the root is the authorization server, and each service and the root is a resource. A service MUST publish protected resource metadata that names the root. At the MCP endpoint on such a network, a request that carries neither a valid token nor `Channel-Revision` gets HTTP `401` with a link to that metadata, so that an app that does not know this draft can find where to sign in. The access token is a `channel-token` whose `aud` is the address of the requested resource, with the app's name in `app`.

A service MUST refuse `decide_access` with `access_denied` when the token has `app`. The root MUST refuse registration messages and changes to apps in the same way, and [offers an app fewer operations over MCP](operations.md#what-an-app-gets-over-mcp). Otherwise an app has the rights of the identity. When the root forwards a request, it MUST issue a new token that keeps `app`, and MUST NOT pass on the one it received.

An identity MUST be able to list its apps and remove them. After removal, the network MUST NOT renew that app's tokens, and the root SHOULD refuse those it has issued, even if the person still allows the same app elsewhere. A service accepts one until it expires.

A network MAY accept a renewal token again for a short time after its first use, because the answer may have been lost. Any later use MUST end the app's sign-in.

## Ownership

A service cannot be registered without an owner. The service process signs a consent naming its owner and its name, and shows it in `describe` while unregistered. Once registered, `describe` shows the registered record, and adds `offered` if the service now offers something else that its owner has not yet registered. The owner sends it in `service.register`.

The network MUST refuse with `access_denied` when the sender has no identity, when the consent was not signed by the key it names, or when it names another owner. One identity can own many services.

Until its registration is visible at the network, a service MUST refuse every operation except `describe` with `unavailable`. It can look up its own name with `get_service` and a proof. The root answers `access_denied` to the key of a service that is not registered, or no longer is.

The owner has every right on every channel, and is the only identity that can decide access. This cannot be withdrawn.

## Grants

A grant covers one identity, one channel and one right. `read` allows inspecting, pulling, acknowledging, connecting and listening. `write` allows adding items, publishing and [operations that control the channel](operations.md#a-services-own-operations). Neither implies the other.

| Status | Meaning |
| --- | --- |
| `granted` | In force until `expires_at`, or until withdrawn if that is absent |
| `pending` | Waiting for the owner |
| `refused` | Declined |
| `withdrawn` | Was granted and has been removed |
| `expired` | Reached `expires_at` |

Any identity can request access to any channel. The service answers with a grant in one of these states. How it decides is its own choice. A request MUST NOT turn `refused` or `withdrawn` into `granted` without a decision by the owner.

When a grant is withdrawn or expires, the service MUST refuse new requests that rely on it and MUST end open streams that rely on it within 5 seconds.
