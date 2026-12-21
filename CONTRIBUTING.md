# Contributing to Channel Protocol

Ideas and discussion are welcome. External patches await [published terms](docs/maintainers/publication.md). The local path below works now. Please use only information that can be shared publicly. Follow [SECURITY.md](SECURITY.md) for sensitive concerns.

## Start an idea

Read the [context](docs/context.md) and search [proposals](proposals/README.md) and [existing issues](https://github.com/Channel-Commons/channel-protocol/issues) for earlier work. Add evidence to an existing discussion if it covers the same problem.

Describe the problem in three sentences.

1. Who is trying to do what?
2. What goes wrong today? Include one concrete, anonymized example.
3. What result could another observer verify?

Write this locally or use [New issue](https://github.com/Channel-Commons/channel-protocol/issues/new/choose) when the forms are live. Choose **New idea** or **Clarify a rule**. If forms are unavailable, the three prompts above work in a plain issue. For a clarification, add a revision, a section link and the two readings that disagree.

## Choose the smallest useful change

| Situation | Path | Review evidence |
| --- | --- | --- |
| Fix a link, spelling or wording with identical meaning | Direct pull request | Confirm that no provider behavior changes |
| Explore a possibility | Short experiment linked to the problem | Hypothesis, result, limits and what would disprove it |
| Change an obligation, interoperability, compatibility or governance | [Proposal](proposals/README.md) before changing the rules | Alternatives, dissent, risks and a testable example |
| Clarification changes how a provider acts | Treat as a behavior change | Old and new outcomes, including failure |

A useful experiment can rule an idea out. Record that result. Keep experiments away from published requirements.

## Draft a proposal locally

Use Git and Ruby 3.3 or later with the standard YAML library. No gems, GitHub token or live service are needed for the checks. Start from an up-to-date checkout of the foundation. For a new checkout after publication, use `git clone https://github.com/Channel-Commons/channel-protocol.git` and enter `channel-protocol`.

```sh
git status --short --branch
git switch -c proposal/short-description
cp proposals/TEMPLATE.md proposals/short-description.md
```

Choose a unique lowercase name instead of `short-description`. Match the file stem in the `id` field. Write the title, problem, example and success condition. Keep the status `draft`. Add a relative link from the [index](proposals/README.md), update [current context](docs/context.md) and run the checks.

```sh
ruby scripts/check.rb
git diff --check
git status --short
```

The check reads files on disk, including new proposals. Review new files as well as the diff. Before review, complete all sections and explain why any topic does not apply. A draft can stay local or be discussed in a draft pull request once external patches open.

## Request review

Once submissions open, contributors without write access can fork the repository and open a pull request against `main`. Link the discussion if one exists. Keep unrelated changes separate. Include the checks run and any evidence still missing. First-time contributors may need a maintainer to authorize the workflow run.

A reviewer should be able to reproduce the example, distinguish a proposal from an approved rule and locate the rationale without a chat transcript. See [who decides and how to challenge a decision](GOVERNANCE.md). A successful check cannot approve a proposal.
