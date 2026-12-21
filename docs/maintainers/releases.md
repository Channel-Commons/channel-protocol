# Release and compatibility guide

**Current policy for design work.** Identify the unreleased draft by a Git commit. There is no released version, wire identifier or SDK policy. This guide describes how to evaluate a first release. Record the version convention in a reviewed proposal before naming a candidate.

## Three different identifiers

- A **protocol version** tells independent providers which obligations they can rely on.
- A **Git commit** identifies exact text and fixtures. Record it for every trial even when two trials share a protocol version.
- A **package version** identifies an implementation. A package can support several protocol versions. Do not infer support from its package number.

## Compare version conventions

| Example | Dated compatibility line like [MCP](https://modelcontextprotocol.io/docs/2026-07-28/learn/versioning) | Numbered releases following [SemVer 2.0.0](https://semver.org/spec/v2.0.0.html) after 1.0 |
| --- | --- | --- |
| Correct a misleading example | Keep date and record exact correction | New documentation revision or patch for a compatible fix |
| Introduce a genuinely optional feature | Keep date if compatible. Record the new feature separately | Increment minor version for compatible functionality |
| Remove an allowed input | Assign a new date | Increment major version |

A date is useful when participants select broad compatibility lines and independently discover optional support. Numbering makes release differences more visible but requires a clearly defined public contract. Use stable, reviewed snapshots with either approach. A date alone does not say what optional behavior shipped. A version string alone cannot prove two providers interoperate.

Sources checked 2026-12-21. SemVer 2.0.0 is published under CC BY 3.0. See [MCP reuse notes](../research/mcp.md#reuse). These comparisons are guidance, not a version selection.

## Assess a change

Ask what happens when an old sender contacts a new receiver and when a new sender contacts an old receiver. Check both matched pairs as controls. For each, specify whether it succeeds, degrades in a documented way or fails with an actionable error. Test what happens with defaults, missing fields and unknown options.

A change described as “optional” can still break a strict reader that rejects unknown values. Require evidence of a supported fallback before calling it compatible. A clarification that changes a formerly valid outcome needs the same review as a behavior change.

## Move from draft to release

1. **Draft.** With an accepted design, update rules, examples, tests, migration impact and the unreleased changelog. A merge changes the draft only.
2. **Candidate.** Neal selects a specific commit. Publish the candidate scope for review only when authorized. Identify conformance roles, trial instructions, known gaps, support expectations and an objection period. Changes during review need a fresh snapshot and targeted retests.
3. **Evidence review.** Seek independent implementations of each interoperability claim. Record roles and shared code, successes, failures, negative cases and older-version results. Seek two independently developed implementations for each interaction before calling it interoperable. Document any missing evidence and narrow the claim or keep it experimental.
4. **Publication.** After Neal's explicit release decision, verify checks on the exact revision, changelog, compatibility statement, evidence links, notices and migration notes. Use an annotated tag for the reviewed commit and publish release notes linking to the tag, commit and earlier edition. Verify the tag resolves to the intended commit, the snapshot is readable and the context index identifies the release.
5. **Maintenance and retirement.** Keep earlier text and examples accessible. Announce deprecation with a replacement, affected roles, reason, earliest removal, support window and migration test. Evaluate actual provider readiness before removal. Record removal as a breaking change and state when support ends.

## Correct a published error

Keep the original tag intact. For a typo, link a dated erratum to the precise passage and state that behavior is unchanged. If the correction changes outcomes, open a proposal, rerun compatibility checks and publish a successor with clear upgrade instructions. For a harmful release, mark it withdrawn, point to a known safe revision when one exists and coordinate sensitive details privately. Do not move a published tag to conceal the change.
