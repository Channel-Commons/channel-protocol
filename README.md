# Channel Protocol

The open standard for building online media networks.

**Design stage.** There is an [unreleased draft](spec/draft/README.md) under review. No protocol rules or versions have been published.

## Start here

| If you want to… | Start with… |
| --- | --- |
| Understand what has been decided | [Current context](docs/context.md) |
| Describe a problem or propose a change | [Contributor guide](CONTRIBUTING.md) |
| See why a decision was made | [Proposal index](proposals/README.md) |
| Read the current draft | [Draft](spec/draft/README.md) and [examples](spec/examples/README.md) |
| Run the reference implementation | [Reference guide](reference/README.md) |
| Build a network and services on Tailscale | [Guides](reference/guide/README.md) |
| Write a testable rule | [Specification guide](spec/README.md) |
| Understand who decides | [Governance](GOVERNANCE.md) |
| Learn from other standards | [Research library](docs/research/README.md) |
| Maintain the repository | [Maintainer guide](docs/maintainers/README.md) |

For the first idea, describe who encounters the problem, what they try today and what outcome would count as success. One real example is enough to start.

## Check a checkout

From the repository root with Ruby 3.3 or newer, run the same offline check as a pull request.

```sh
ruby scripts/check.rb
```

See [the rehearsal](docs/maintainers/rehearsal.md) for failure cases and [the changelog](CHANGELOG.md) for release history.

## Participation

The repository is public. [Licensing and contribution terms](docs/maintainers/publication.md) are pending. Hold external patches until terms are announced. Read the [security policy](SECURITY.md) before discussing a sensitive issue.
