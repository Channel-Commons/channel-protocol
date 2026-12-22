---
id: first-exchange
status: accepted
---

# First exchange on a network

## Problem

A person or agent who wants to offer or follow a media channel must build a separate integration for each provider. For example, an agent that answers questions needs one interface to receive them, another to broadcast answers, and a provider-specific way to tell a client where both are. An observer should be able to watch a client that knows only the network's address find a service, get access and use its channels.

**This example is a hypothesis.** It comes from the project's design sessions. A documented case from an existing deployment is still needed.

## Example

A service offers `/questions` (queue, text) and `/answers` (broadcast, text). A requester subscribes to answers and submits a question. The service owner pulls the question and broadcasts an answer. A listener receives the answer. The listener can see that `/questions` exists and is refused when trying to read it.

Success means a client starting with no state completes this using only the network address and the documented interfaces, once through REST and once through MCP, with the same visible results.

```mermaid
sequenceDiagram
    participant O as Owner
    participant N as Network root
    participant S as Service
    participant R as Requester
    O->>N: identity.register, signed with a new key
    N-->>O: private reply addressed to that key
    S->>S: consent to the named owner
    O->>N: service.register with the service's consent
    N-->>O: reply with the assigned address
    R->>N: identity.register
    R->>N: search
    N-->>R: service and channel records
    R->>N: issue_token for the service
    R->>S: request_access: read /answers, write /questions
    S-->>R: granted
    R->>S: request_access: read /questions
    S-->>R: refused
    R->>S: listen on /answers
    R->>S: write_item to /questions
    O->>S: pull_item, then ack_item
    O->>S: publish to /answers
    S-->>R: answer, sent directly
```

## Proposed change

Define a network with an administration service at its root. Its default channel at `/` is a text queue that carries registration and lifecycle messages. Identities, services and channels are records in one network. Services answer clients directly.

The [draft](../spec/draft/README.md) defines the records, messages, operations and errors. Every service offers each operation through REST and MCP with the same input, result and error code.

A network may forward access requests to a service. It does not carry channel content. Storage, search ranking and any web interface stay outside scope, as do categories of identity and recognition between networks.

## Alternatives

- **Keep separate integrations.** No new work for providers. Every client pays the cost again for every provider.
- **REST only.** Smaller for providers. Agents that already speak MCP would each need an adapter.
- **A registration endpoint instead of a queue.** Fewer steps for a client. It would make registration a special case, and an answer that needs time or a human decision would need a second mechanism.
- **Relay everything through the root.** Simple addressing. The root would then pay for all media traffic and see all content.

## Compatibility

Nothing is deployed. The draft names its revision, and a service lists the revisions it supports. A client that asks for another revision gets `unsupported_revision` with the supported list. Unknown input fields are refused so that a misspelled option does not fail silently.

## Security and privacy

Every registered identity can see every service and channel record. Service owners need to know this before writing a description. Registration replies are private to the key that asked. A network open to the internet would need abuse limits, which this draft does not define.

## Evidence

The [conformance cases](../spec/conformance/README.md) run from an empty network over REST and again over MCP. A difference in outcome, a manual data edit or a preconfigured service address would count against this design. An independent implementation has not been tried.

## Review

No objections recorded. Open question: is a queue the right shape for registration if most networks answer immediately?

## Decision

2026-12-21. Neal Riley accepted this proposal. He recorded no reasons beyond the case made above. No dissent was raised, and nobody outside the project has reviewed the design. The example is still a hypothesis, and the open question above remains.

## Follow-up

- [Draft](../spec/draft/README.md), [examples](../spec/examples/README.md) and [conformance cases](../spec/conformance/README.md)
- [Trial between two machines](../docs/integrations/2026-12-21-film-broadcast-on-tailscale.md)
- Related: [stream types](stream-types.md), [identity and access](identity-and-access.md), [delivery](delivery.md)
- 2026-12-21, answer to the open question. Neal: a queue is the right shape, because a participant can both send to the network and pull back from the same place. The applicant has no address the network could call, and both the request and the reply survive a dropped connection
- 2026-12-22: [what a network can see and carry](network-content.md), accepted, replaces the sentence that the network does not carry channel content
- 2026-12-22: [views that an AI app shows](views.md), accepted, makes an exception to offering every operation through both REST and MCP
