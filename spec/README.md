# Writing the Channel Protocol specification

This directory contains authoring guidance and an [unreleased draft](draft/README.md). **There is no published Channel Protocol specification yet.** A normative statement tells implementers what they must do to conform. An informative section helps the reader understand why or how.

## Start from an observable interaction

1. Describe the problem, participants and trust boundaries in ordinary language. Distinguish the roles that can claim conformance independently.
2. Show one successful interaction and one failure. Give the starting state, action, observable result and what remains unchanged. Identify which party can observe each result.
3. Write the smallest rule that makes two independent implementations agree. Name the role and condition before the obligation. Give it a stable section anchor and link the accepted proposal.
4. Ask a second reader to derive expected outcomes without private instruction. If two reasonable readings disagree, revise the rule or document the deliberate choice.

## Distinguish requirements from examples

Use [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119.html) with [RFC 8174](https://www.rfc-editor.org/rfc/rfc8174.html) when a future draft adopts BCP 14. Cite both and declare the convention in that draft. Reserve uppercase keywords for normative text. Use MUST and MUST NOT for absolute obligations and prohibitions. For SHOULD or SHOULD NOT, identify legitimate exceptions and their consequences. For MAY, say how peers work when the option is absent.

**Teaching example only, about a fictional document review tool.** A vague rule says “Handle duplicates appropriately.” A testable version says “If two entries have the same identifier, the checker MUST reject the document and identify the repeated identifier.” This makes no choice about a Channel Protocol message.

| Case | Input | Observable result |
| --- | --- | --- |
| Valid control | Otherwise valid entries with distinct IDs | The duplicate check passes |
| Failure | Two entries with ID `blue` | Rejection names `blue` |
| Boundary | IDs `Blue` and `blue` | The author must define equality before this case is testable |

A sample answer cannot silently settle the boundary case. Amend the rule. If an example, schema or implementation conflicts with published text, file a clarification against that revision. Record which artifact is authoritative for each property before introducing machine-readable definitions.

## Organize the first draft

Create `spec/draft/` only when a real change is ready. Start with scope, non-goals, terminology, roles and the conformance claim. Then specify behavior, valid inputs, state changes, errors, compatibility and security. Keep a short introduction and worked examples outside the binding clauses. Add `spec/examples/` and `spec/conformance/` as real cases arrive. Link each case to a rule and the revision it checks.

A conformance case needs a role, preconditions, inputs, steps, expected observations and a clear failure criterion. Include at least one negative case and a capability boundary when relevant. Keep fixtures synthetic and reproducible. Record version-specific interoperability results in [integration evidence](../docs/integrations/README.md).

## Review a proposed rule

- Can a small provider implement the core without every extension? Define how an unknown or unsupported option behaves. Consider two providers adopting at different times.
- Can readers distinguish invalid input from an unsupported feature? Specify ordering, retry effects, duplicate handling and limits only where they affect observable behavior.
- What can an untrusted participant cause another to do? Describe authority, data exposure, abuse, failure containment, resource limits and residual risks. State who can observe identifiers and how long data needs to persist.
- Can two independent implementers test the same rule without a shared SDK? Document allowed variation and implementation-specific choices.
- Is there a linked [decision](../proposals/README.md), a compatibility assessment and a [release entry](../CHANGELOG.md)? If anything remains unsettled, label it as an open draft question.

See [standards research](../docs/research/README.md) for the source material and [release review](../docs/maintainers/releases.md) for evidence thresholds.
