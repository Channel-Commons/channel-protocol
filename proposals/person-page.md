---
id: person-page
status: draft
---

# A page where a person acts for themselves

## Problem

Some things only the person may do. An app is refused when it decides access, registers a service or removes an app ([apps](../spec/draft/identity-and-access.md#apps)). The person must then be recognised in another way, and the draft has two.

- `connection` works on a private network that knows the device. On a public web address every connection looks the same.
- `key` works anywhere. But any key can register an identity there, so a network that wants only people its operator added cannot offer it.

A network on a public address that is closed to new people has neither. Its people can sign in to an app, and nobody can let anyone into a channel.

## Example

Ana runs a closed network on the web. She signs in on its page with a passkey. In her terminal she starts the client, which opens that page with its new key. The page shows the key, she compares it and presses Approve. She can now register her service and let Ben read `/questions` from the terminal.

A stranger's key gets `access_denied`. So does a person who can sign in to Ana's sign-in service but is not one of the network's people.

## Proposed change

1. A new way in `identification`: `page`. The network has a page where a person signs in and acts for themselves. How they sign in is the network's choice.
2. A network that lists `page` adds the page's URL to its network object, as `page`. It MUST be at the root's own address.
3. On the page a signed-in person can approve a key for their identity, see the approved keys and the apps, and remove any of them. The page MAY offer more, such as deciding access.
4. A program opens the page with its public key in the query field `key`. The page MUST show the key and what approving it allows, and MUST NOT approve it without a clear action by the person.
5. An approved key is one of the identity's keys. The program can use a [proof](../spec/draft/identity-and-access.md#proofs) from then on. An identity can have several keys.
6. After a key is removed, the root MUST refuse its proofs. Tokens it already has end within 10 minutes.
7. The network MUST NOT accept an approval unless it comes from a page at the root's own address. A page at any other address is refused, also one of the network's services, or one under the same parent name. The same applies to a page on which a person decides about an app, where the draft now says only "another site".
8. A network that does not list `key` MUST refuse `identity.register` with `access_denied`.

Point 8 writes down what the draft already implies.

## Alternatives

- **Let an app decide access if the person allowed that once.** No new page. An app's model, or a page shown in it, could then let people in. The draft refuses this on purpose.
- **A registration message that waits for approval.** Uses the queue at `/` as it is. Strangers could fill it, and could ask for keys in Ana's name until she presses the wrong button.
- **The [device authorization grant](https://www.rfc-editor.org/rfc/rfc8628).** Well known, and the program shows a short code. It gives a program an app's token, so the first problem remains.
- **Only the operator decides access.** Simple for one person. The owner of a service would lose the right that the draft gives to nobody else.

## Compatibility

Nothing is released. A client ignores ways that it does not know, and an older client sees a network it cannot join, which is true. Networks with `key` or `connection` do not change. The new field `page` in the network object is ignored by older clients.

## Security and privacy

**Someone could send Ana a link that carries their own key.** If she approves it they can act as her, and let others in. The page must say so, show the key in a form she can compare with her terminal, and never have approval as the preselected answer. This risk remains.

Services live on names beneath the root's name, so a browser treats them as the same site. The same is true of unrelated sites, if the network's name is part of a larger domain. A cookie limited to the same site stops none of them. The page must check the exact origin of a request, and use a cookie that other names cannot set, such as one with the `__Host-` prefix.

The page becomes the way to every right of a person. How they sign in should resist phishing.

## Evidence

Tried on 2026-12-26 with a changed copy of `reference/`, on one computer and with a stand-in for the sign-in service ([results](../docs/research/aws.md#measured-here)):

- A stranger's key could not register, under a new name or as `ana`. A stranger with a valid sign-in got no page and could not allow an app.
- An approval sent from another site was refused.
- Tried on 2026-12-27 with the unchanged sign-in page for apps: an answer from a sibling name was refused, as was one from another site. `reference/` already compares the exact address, so point 7 asks nothing new of it.
- With an approved key, the unchanged terminal client registered a service, wrote to its queue and read it, and granted access. After removal the root refused the key.

The copy differs in 20 lines of the root, besides the page. The client's profile was written by hand, because it cannot yet make a key without registering. Missing: a real sign-in service, the Mac player, and people who are asked to approve a key they did not create.

## Review

Pending.

## Decision

## Follow-up
