# MCP as a model for maintaining a standard

Reviewed 2026-12-21 against the **2026-07-28** edition, source revision [5f5440b](https://github.com/modelcontextprotocol/modelcontextprotocol/tree/5f5440bb26a62e2cf3440b92da5a667efa03b267). The current community process is a separate, rolling source. Protocol mechanics here describe MCP only.

## Four readers, four routes

1. A newcomer reads the [introduction](https://modelcontextprotocol.io/docs/2026-07-28/getting-started/intro) to understand the problem and the participants.
2. An implementer goes to the [specification](https://modelcontextprotocol.io/specification/2026-07-28) to find obligations by feature, role and version.
3. A contributor reads the [proposal guidelines](https://modelcontextprotocol.io/community/sep-guidelines) to decide whether a change needs design review.
4. A maintainer follows the [changelog](https://modelcontextprotocol.io/specification/2026-07-28/changelog) and [version policy](https://modelcontextprotocol.io/docs/2026-07-28/learn/versioning) to assess migration and compatibility.

A tutorial can show a convenient sequence that the specification does not require. Link to the binding clause wherever a reader might mistake a tutorial choice for an obligation.

## Follow one change through the record

**Problem.** The [review of SEP-2575](https://github.com/modelcontextprotocol/modelcontextprotocol/pull/2575) explains why tying session state to a server instance complicated load balancing and recovery. The author moved an earlier issue into a proposal. The [final design record](https://github.com/modelcontextprotocol/modelcontextprotocol/blob/5f5440bb26a62e2cf3440b92da5a667efa03b267/seps/2575-stateless-mcp.md) preserves motivation, ownership and tradeoffs.

**Rule.** The [2026-07-28 versioning section](https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning) moves version information into each request. Servers provide discovery. Clients can use discovery up front or send a request and handle a version mismatch. The distinction between what a server provides and what a client calls matters for interoperability.

**Release and upgrade.** Items 2 and 3 under [major changes](https://modelcontextprotocol.io/specification/2026-07-28/changelog) connect the removal of the initialization handshake and addition of discovery to that same proposal. Earlier clients may still expect a handshake. The compatibility section describes mixed-version behavior and fallback. Protocol-level session removal also has a separate proposal, SEP-2567. One release entry should not be taken as the entire design history.

**Review exercise.** A provider reads only an example that starts with discovery and rejects every first request that omits it. Compare the example to the actual client obligation. A useful test would submit a valid request directly and check that the omitted optional step alone does not trigger rejection. This is a derived exercise, not a claim that an implementation was tested.

## What to carry forward

Use an issue to explore, a proposal to decide, specification prose to define behavior, evidence to test it and release notes to explain upgrades. Under MCP's current proposal guidelines, acceptance precedes final completion. Observable changes need conformance work. Editorial corrections can follow a shorter path.

A single founding maintainer can preserve a decision and dissent without operating working groups or a sponsorship queue. Revisit sponsorship if proposals start competing for reviewers. Revisit automated indexing if an index falls behind. Do not infer that Channel Protocol needs the same transports, roles, dependencies or version negotiation.

## Reuse

The [license at the reviewed revision](https://github.com/modelcontextprotocol/modelcontextprotocol/blob/5f5440bb26a62e2cf3440b92da5a667efa03b267/LICENSE) describes a transition. It distinguishes new specification and code contributions under Apache-2.0, non-specification documentation under CC BY 4.0 and older MIT material without relicensing consent. Check the actual material before adapting it. No MCP text or code is vendored here.
