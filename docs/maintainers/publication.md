# Opening external contributions

**Status at the foundation review on 2026-12-21.** The repository is public. Issues and Actions are enabled. Discussions and private vulnerability reporting are disabled. GitHub detected no license. No active rules protected `main`. Recheck these facts before activation. This is an initial snapshot, not a live dashboard.

Local drafting can start now. The following decisions and live checks remain before inviting external patches.

## 1. Choose terms with the maintainer

No license has been selected. [Public visibility](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/licensing-a-repository) does not by itself grant broad reuse rights. Ask Neal to approve the scope of the license, contribution policy and any patent commitments. Obtain appropriate legal review, especially for claims concerning independent implementations.

| Option to evaluate | Why consider it | What to resolve |
| --- | --- | --- |
| [Apache-2.0](https://www.apache.org/licenses/LICENSE-2.0) for specification, examples and tooling | One set of terms and an express contributor patent license within its defined scope | Identify the covered work, notice obligations and what the grant covers for independent implementations |
| [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) for prose, Apache-2.0 for code and reusable examples | Makes documentation adaptation and attribution expectations explicit | Mark boundaries for embedded code and schemas. CC BY does not supply a patent grant |
| [MIT](https://opensource.org/license/mit) for tooling and example code with separately chosen prose terms | A short permission notice is familiar to implementers | Preserve notices and review patent questions separately. The MIT text has no explicit patent grant |

Start the discussion with a single license if it fits the intended rights. Use split terms if prose and copyable artifacts need different treatment. A project copyright license and a standards patent policy answer different questions. Review the [W3C Patent Policy, 15 May 2025](https://www.w3.org/policies/patent-policy/20250515/) as a comparison, without assuming its commitments apply.

For incoming work, compare explicit contributions under the same terms as the affected files, a [DCO 1.1](https://developercertificate.org/) sign-off to attest origin, and a separate contributor agreement if further permissions are necessary. A sign-off is an attestation, not a substitute for choosing a license. Record the decision, clarify earlier contributions and third-party notices, then update the repository license files, README, contributor guide and templates together. Do not add sign-offs on behalf of others.

## 2. Confirm a private route

With authorization, [enable private vulnerability reporting](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/configure-vulnerability-reporting/configure-for-a-repository) or designate a monitored private contact. Verify a reporter can access the form without posting a test report and confirm notification recipients with the maintainer. If unavailable, leave the warning in [SECURITY.md](../../SECURITY.md). Confirm moderation and escalation arrangements separately.

## 3. Publish and check the contribution path

The committed files are the configuration for forms, pull request text and CI. They cannot grant permissions, activate repository rules or change project visibility. Confirm authorization before publishing or editing settings. Record the existing values and who can restore them.

1. Recheck repository and organization policy, Issues, Actions, default branch and merge access. Confirm that pull requests from forks can run without secrets. Review [GitHub's security guidance](https://docs.github.com/en/actions/reference/security/secure-use). Pin action dependencies to reviewed full commits and check release provenance when updating them.
2. After approval, open a draft pull request. Verify the **Check documentation and proposals** job completes on the reviewed revision. Check that third-party submissions trigger the [pull request event](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#pull_request) with read-only access. Review first-time contributor runs before allowing them. Avoid privileged execution of pull request code.
3. After merge to the default branch, inspect the [issue chooser](https://github.com/Channel-Commons/channel-protocol/issues/new/choose) and start a pull request preview without submitting dummy data. Confirm both forms, required prompts and the pull request checklist. See [template locations](https://docs.github.com/en/communities/using-templates-to-encourage-useful-issues-and-pull-requests/about-issue-and-pull-request-templates) and [form syntax](https://docs.github.com/en/communities/using-templates-to-encourage-useful-issues-and-pull-requests/syntax-for-issue-forms).
4. With explicit permission, configure a [ruleset](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) for `main` requiring a pull request and the exact check reported by Actions. Use zero mandatory approvals while Neal is the sole maintainer. [Authors cannot approve their own pull requests](https://docs.github.com/en/pull-requests/how-tos/review-pull-requests/approving-a-pull-request-with-required-reviews). Avoid path filters that leave required checks waiting.
5. Inspect effective rules and merge eligibility on a real reviewed change. Verify the job runs on updates and cannot be skipped by changing only documentation. If a rule blocks legitimate merges, have the authorized administrator restore the recorded values and confirm the effective rule set. Revert faulty tracked configuration through a reviewed change. Preserve private handling of existing reports.

## 4. Record readiness

Record dates, reviewer, observed results, outstanding checks and links to public evidence in [project context](../context.md). Remove the external patch warning only after approval and verification. Do not publish permission dumps or private settings.

Source note, 2026-12-21. The GitHub links above are rolling product documentation. Recheck before applying settings. License links refer to the cited editions or named texts. Consult the originals and their notices before redistributing them.
