# Current project context

**Next action.** Build and test the three [proposals](../proposals/README.md) in review: identification, channel state and service operations. Neal then decides on them. Later, someone outside the project builds a client from the [draft](../spec/draft/README.md) alone. The [reference implementation](../reference/README.md) passes the [conformance cases](../spec/conformance/README.md) of the earlier revision `draft-2026-12-21` on one machine and has [broadcast a film between two](integrations/2026-12-21-film-broadcast-on-tailscale.md).

## What is settled

- The project aims to create an open standard for building online media networks. [Neal is the founding maintainer](../GOVERNANCE.md). Anyone can suggest an idea and discuss it.
- Git holds the working record. The [proposal index](../proposals/README.md) points to decisions and their reasons. A decision to pursue a design does not publish a standard.
- Use a [curated research library](research/README.md). Its conclusions guide the process and impose no wire format, architecture or transport.

## Where work stands

| Question | Authoritative record | Current position |
| --- | --- | --- |
| Which problem and roles are in scope? | [Proposals](../proposals/README.md) | Four proposals accepted and three in review. The example is a hypothesis |
| Which rules apply? | [Specification area](../spec/README.md) | Unreleased draft, revision `draft-2026-12-21.2` |
| Which version can a provider implement? | [Release history](../CHANGELOG.md) | None |
| What works between providers? | [Integration evidence](integrations/README.md) | One trial, with one implementation in every role |
| What remains before external patches? | [Publication checklist](maintainers/publication.md) | Terms, private contact and live checks pending |

## Pass work to the next person

When a change moves a decision forward, update this page in the same pull request. Prefer stable titles as link labels. Compare each status and next action with the linked record. Keep detailed arguments in the proposal and measurements in the evidence record. Use Git history for older states.

A reader should be able to follow a claim from here to a decision, the affected revision and the evidence behind it. If evidence is missing, state what needs testing. Do not treat a planned integration as a successful one.
