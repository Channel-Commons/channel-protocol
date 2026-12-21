# Rehearse the contribution process

From the root of a clean checkout on the reviewed branch, run with Ruby 3.3 or newer. Both commands work offline without credentials.

```sh
ruby scripts/check.rb
ruby scripts/rehearse.rb
```

The second command runs the checker against temporary copies and reports each case. It never creates a public issue, release, tag or provider claim. It should succeed only when the good examples pass and the bad examples fail for the expected reason.

## Review the human steps

1. Start with the [README](../../README.md) and separately with [agent guidance](../../AGENTS.md). Find the same status, next action, draft instructions and validation command. Confirm no fabricated release or integration appears.
2. In a disposable checkout, walk a sample review-process change through the template. Compare that with a spelling fix. Confirm that the first has an explicit rationale and the second needs no proposal. Exercise the missing-field and broken-link cases. Read each error and repair it.
3. Follow a decision from context to the index, proposal, related draft and test record. Then inspect a rejected decision. Confirm that a rejected or pending proposal cannot be mistaken for a published requirement. Verify the evidence identifies the exact revision, expected outcome, observed result, gap and next action.
4. Rehearse a release note against a real commit without creating a tag. Contrast a spelling clarification with removing an allowed input. For the latter, require a migration path and check the previous revision remains recoverable. Use the [release guide](releases.md).
5. Inspect workflow permissions, pinned actions and triggers. If available, run `actionlint .github/workflows/checks.yml` as an independent syntax check. Confirm changes in a fork do not need secrets. Only a real GitHub run can verify hosted behavior.
6. Remove rehearsal data. Check the diff, staged files and effective author and committer. From a fresh checkout, repeat both commands. Record the revision, checks, limitations and [activation items](publication.md) separately.

## What the check covers

Use inline relative Markdown links for local references and simple, unique headings for anchors. The offline checker covers that convention, proposal structure, form keys and workflow safeguards. It skips fenced examples and web links. It cannot assess the truth of a decision, render GitHub UI, fully parse arbitrary Markdown or establish that two providers interoperate. Always inspect substantive changes.
