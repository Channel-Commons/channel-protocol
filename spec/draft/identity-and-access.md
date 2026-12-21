# Identity and access

Unreleased draft. See the [draft index](README.md) for status and conventions.

## Keys

Each identity, service and network root has an Ed25519 key. A public key is written `ed25519:` followed by its 32 bytes in unpadded base64url. The identifier names a participant. Only the key proves it.

Signed objects are JSON Web Tokens ([RFC 7519](https://www.rfc-editor.org/rfc/rfc7519.html)) using `alg` `EdDSA`. The `typ` header states the kind. A receiver MUST refuse a kind it did not expect. Receivers MAY allow 30 seconds of clock difference.

| `typ` | Signed by | Claims |
| --- | --- | --- |
| `channel-proof` | Participant | `key`, `aud` network name, `iat`, `exp` |
| `channel-token` | Network | `iss` network name, `sub` identity, `aud` service address, `iat`, `exp`, and `act` when forwarded |
| `channel-consent` | Service | `key`, `aud` network name, `sub` service name, `owner` |

## Proofs

A proof authenticates a key to the network root. It MUST expire within 60 seconds of `iat`. The root accepts a proof from any key for `write_item`, `inspect_queue`, `pull_item` and `ack_item` on `/`. That is how an applicant registers and reads its reply before it has an identity. Other operations need a key that belongs to a registered identity, or to a registered service where the [operation table](operations.md#network-root) says so.

Services other than the root MUST NOT accept proofs.

## Tokens

`issue_token` takes `audience`, a service address, and returns a token for the identity that owns the proving key. A token MUST expire within 10 minutes. The root also accepts a token addressed to itself.

A service MUST check the signature with the network's key, the issuer, its own address as audience, and expiry. Any failure is `unauthenticated`. Expiry stops new requests. It does not end a stream already open.

`act` holds `network` when the root forwards a request. The service decides exactly as it would for a direct request.

## Ownership

A service cannot be registered without an owner. The service process signs a consent naming its owner and its name, and shows it in `describe` while unregistered. Once registered, `describe` shows the registered record, and adds `offered` if the service now offers something else that its owner has not yet registered. The owner sends it in `service.register`.

The network MUST refuse with `access_denied` when the sender has no identity, when the consent was not signed by the key it names, or when it names another owner. One identity can own many services.

Until its registration is visible at the network, a service MUST refuse every operation except `describe` with `unavailable`.

The owner has every right on every channel, and is the only identity that can decide access. This cannot be withdrawn.

## Grants

A grant covers one identity, one channel and one right. `read` allows inspecting, pulling, acknowledging, connecting and listening. `write` allows adding items and publishing. Neither implies the other.

| Status | Meaning |
| --- | --- |
| `granted` | In force until `expires_at`, or until withdrawn if that is absent |
| `pending` | Waiting for the owner |
| `refused` | Declined |
| `withdrawn` | Was granted and has been removed |
| `expired` | Reached `expires_at` |

Any identity can request access to any channel. The service answers with a grant in one of these states. How it decides is its own choice. A request MUST NOT turn `refused` or `withdrawn` into `granted` without a decision by the owner.

When a grant is withdrawn or expires, the service MUST refuse new requests that rely on it and MUST end open streams that rely on it within 5 seconds.
