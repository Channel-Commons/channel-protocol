# Proposals and decisions

## Index

- [First exchange on a network](first-exchange.md)
- [Channel stream types](stream-types.md)
- [Identity, ownership and access](identity-and-access.md)
- [Queue and broadcast delivery](delivery.md)
- [How a network recognises people](identification.md)
- [Live and offline channels](channel-state.md)
- [Operations that a service adds](service-operations.md)
- [Where a channel starts when it wakes](on-wake.md)
- [Views that an AI app shows](views.md)
- [What a network can see and carry](network-content.md)
- [Filler on a quiet stream](quiet-streams.md)
- [A page where a person acts for themselves](person-page.md)
- [Changing the network's key](network-key-change.md)
- [Limits on a public network](request-limits.md)
- [Leaving a network](leaving.md)
- [Bytes that a proxy still holds](held-bytes.md)

Add a Markdown link here for each new proposal. Use its title and a link relative to this directory. Keep closed records visible. Each file owns its status and decision, so the index need not repeat either.

## Write a proposal

Start with [the template](TEMPLATE.md) and [local instructions](../CONTRIBUTING.md#draft-a-proposal-locally). Use one file per proposal. For example, a proposal about review timing might use `review-window.md` with `id: review-window`. A short, stable name works offline and survives title changes. Never reuse an ID.

YAML metadata is delimited by lines containing three hyphens. Keep the headings in the template. Replace the prompts with evidence as the design matures. Give an observable old and new result for each affected role. If nothing is deployed yet, say so. Link related records with relative Markdown links. Do not require a numbered issue to start a draft.

## Status and authority

| Status | Meaning | Next action |
| --- | --- | --- |
| `draft` | An author is exploring a problem | Fill out the tradeoffs and example |
| `in-review` | All design sections are ready | Seek evidence and record objections. Return to draft for revision |
| `accepted` | Neal approved a design | Update draft text and track evidence separately |
| `rejected` | Neal declined a proposal | Keep the record and reason accessible |
| `withdrawn` | The author ended the proposal | Record why and who withdrew it |
| `superseded` | A later decision replaced the design | Link the successor and retain the old rationale |

The last four statuses require a dated decision with the responsible person and reasons. Use an ISO date such as `2026-12-21` and record dissent, including when none was raised. For supersession, link to the replacing proposal in the decision and link back from the new record. Never edit history to suggest an earlier decision was different.

An approved proposal can remain unimplemented. See [governance](../GOVERNANCE.md) for disputes and [release policy](../docs/maintainers/releases.md) for publication.
