# Research library

Use these notes to design the process of making a standard. They summarize outside practice. [Governance](../../GOVERNANCE.md) and [project decisions](../../proposals/README.md) determine what Channel Protocol adopts.

## Compare the approaches

| Question | Practice worth borrowing | Cost or limit | What we do now |
| --- | --- | --- | --- |
| How do newcomers find a rule? | [MCP](mcp.md) separates onboarding, learning material, specification and change records | Parallel documents drift | A short README links to one source for each fact |
| Which ideas deserve a proposal? | MCP asks for a design record for observable changes. [CloudEvents](standards.md#cloudevents) offers a lightweight issue and pull request flow | A formal sponsor for every change assumes active reviewers | Start with a problem. Reserve a proposal for consequential choices |
| How do two providers know what counts as correct? | [IETF and W3C](standards.md) distinguish obligations, profiles and observable conformance | A schema alone misses timing and failure behavior | Pair each proposed rule with success and failure cases |
| When can we say an implementation works? | W3C asks for implementation experience. A project can publish an evidence matrix | Two clients using one library may repeat one mistake | Record independent implementation details and untested combinations |
| How does a revision reach users? | MCP distinguishes compatibility changes from editorial updates | A date alone may refer to evolving text | Preserve an exact commit for every tested snapshot and explain the migration |
| How do we keep the repository useful? | CloudEvents runs its verification tools in CI | Automation can turn style preferences into entry barriers | Gate only reproducible offline checks. Humans assess substance |

## Apply the research

- To write a proposal, start with the [MCP case study](mcp.md) and [proposal template](../../proposals/TEMPLATE.md).
- To test a requirement, use the [standards notes](standards.md) and [authoring exercise](../../spec/README.md).
- To choose release conventions, use the [version comparison](../maintainers/releases.md).
- To review licensing or GitHub configuration, use the [publication guide](../maintainers/publication.md).
- To weigh views, media and access for AI apps, use the [MCP Apps notes](mcp-apps.md).
- To run a network on a public address, use the [notes on AWS](aws.md).

## Maintain these notes

All source checks in this initial library were made on **2026-12-21**. Each linked edition, section or commit identifies the evidence used. For a rolling page, the date identifies the observation. Prefer immutable references for behavior.

When a source changes, record the new revision and retrieval date beside the affected entry. Explain what the source actually says, how it affects an existing choice and what would prompt a change. Follow the proposal process before changing policy. Keep old decision links usable. Check external links separately from local validation.

These are original summaries. Do not mirror source trees or copy examples into the specification by default. Check the exact file, applicable notices and license first. Cite the upstream source even when summarizing.
