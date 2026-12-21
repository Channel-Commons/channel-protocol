# Working on Channel Protocol

1. Read [project context](docs/context.md) and inspect the working tree. Preserve unrelated edits. Follow the links for the task at hand.
2. Read [contribution guidance](CONTRIBUTING.md), [governance](GOVERNANCE.md) and the relevant [proposals](proposals/README.md). Only the founding maintainer can record a decision as accepted. Never infer approval from a merge, test or discussion.
3. Keep the [authoring guide](spec/README.md) separate from protocol rules. A proposal is a design record. A released rule comes from a published specification at its recorded revision. Never fill gaps with assumptions from MCP or another protocol.
4. For an observable change, update the proposal, draft, examples, conformance cases and [changelog](CHANGELOG.md) together as applicable. For new evidence, update [integration notes](docs/integrations/README.md). Update the context index whenever the next action, status or canonical path changes.
5. Use [local research](docs/research/README.md) first. Recheck upstream revisions before relying on changing facts. Label borrowed practices, recommendations and settled decisions.
6. Run `ruby scripts/check.rb` and the affected [rehearsals](docs/maintainers/rehearsal.md). Report exact checks, failures and remaining live verification. Verify Git author and committer against the operator's instructions before committing.

Keep public records concise. Exclude private notes, credentials, transcripts, personal settings and provider payloads. Follow [security guidance](SECURITY.md). Confirm authority before publishing, changing repository settings, assigning license terms or issuing a release.
