# Maintaining Channel Protocol

Read [current context](../context.md) first. Neal owns decisions under [governance](../../GOVERNANCE.md). Keep decisions discoverable in Git even when discussion happens elsewhere.

## Triage an idea

1. Check for sensitive content first. Follow the [security policy](../../SECURITY.md) without repeating the report. For a duplicate, link the earlier decision and preserve new evidence.
2. Ask for a problem, a concrete example and an observable success condition. Identify the smallest independently useful change. If the premise is uncertain, try a reversible experiment and record what would disprove it.
3. Use the [contribution paths](../../CONTRIBUTING.md#choose-the-smallest-useful-change). For an ambiguous requirement, compare two readers' expected results. A difference in behavior calls for a proposal.
4. Link discussion, proposal and related decisions. Keep reasons and dissent in the file. If rejecting an unmerged contribution, use a separate decision record in Git. Never copy private correspondence or attribute comments without permission.

## Review a change

- Verify scope, authority and impact. Check old and new participants in both directions. Look for hidden mandatory features, implicit shared state and unclear error cases.
- Ask which evidence would change the decision. Distinguish the author's experiment from independent [implementation evidence](../integrations/README.md). Document missing results.
- Inspect dependency updates and workflow permissions before allowing a new contributor's run. Treat proposed workflow and script changes as untrusted. Do not grant secrets or write access to run a check.
- Run `ruby scripts/check.rb` and `ruby scripts/rehearse.rb`. The first validates structure, the second exercises temporary examples. Inspect suggested fixes. A green run cannot decide fairness, compatibility or security.
- Before merging, verify the decision and any affected [context](../context.md), rules, examples, evidence and [changelog](../../CHANGELOG.md). Review new files as well as modified files. If a claim cannot be verified, qualify it.

## Operate the repository

- [Release and compatibility guide](releases.md) covers drafts, evidence, upgrades and corrections.
- [Publication checklist](publication.md) separates tracked configuration from GitHub settings and terms.
- [Rehearsal](rehearsal.md) gives the expected results and manual checks.

Keep routine checks offline. When a source changes, follow its link manually, confirm its title, revision and applicable passage, and update [research notes](../research/README.md). If the live page disappears, retain the pinned revision and flag the missing reference. An external outage should not block an unrelated pull request.
