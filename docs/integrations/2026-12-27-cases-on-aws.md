# The conformance cases on AWS

- 2026-12-27. Not yet reviewed by a maintainer
- **Result:** pass for every case that can run from outside, after fixes. One implementation held every role, so this is not evidence of interoperability
- **Revision:** `draft-2026-12-21.3`. The networks ran `98a670a` with changes that were committed right after as part of `b0c6fd7`. That commit also refuses strangers earlier, which has run in the same process only
- **Cases:** all of the [conformance list](../../spec/conformance/README.md) but STA-7, VIE-3, VIE-9, OPS-8 and OPS-9. These need a service with parts written in Go, which only a test in the same process can give it. They pass there

| Participant | Role | Ran on |
| --- | --- | --- |
| Roots and services | One network for each case, two copies of each program. A service that plays video had one | One container in London, 4 processors, IPv6 only |
| State | One table for all copies | DynamoDB, paid by request |
| Network key | Signs every token | KMS |
| People and the cases | `ana`, `ben` and `cal`, invented for each case | A laptop in the UK |

Requests went through CloudFront and an Application Load Balancer, over HTTPS. The root reached its services at their public names, by a shorter way inside the same network. A firewall let in the laptop alone. Everything was removed after the run.

## Reproduce

[Start a test bed](../../reference/README.md#test) and give the cases its address. The program for AWS is private. It adds a [store](../../reference/store/store.go) for DynamoDB and a signer for KMS, and changes no rule.

## Observations

| Expected | Observed |
| --- | --- |
| Every case has the same result as on one machine | 134 runs over REST and MCP passed, in 67 seconds. 18 were skipped, for the cases named above |
| Copies that answer in turn act as one | Passed. Access, queues, broadcasts and sign-ins were decided by one copy and followed by the other |
| Nothing is lost or read twice when one of two copies stops | 90 items, 6 writers and 10 readers: each item read once, in 3.8 and 4.4 seconds. Listeners on the copy that stopped had to connect again |
| A listener that never reads does not hold up the sender | Passed, with a limit of 30 seconds for 120 items of 50 KB. The limit is 15 on one machine. An earlier run in a container with 1 processor, busy with video, sent 58 items in 15 seconds and failed. The time without such a listener was not measured, so the cause is not known |

Work on this trial changed the reference:

1. Questions and codes for signing in were known to one copy only. They are part of the state now.
2. A copy refused requests until it had learned by itself that its service is registered. It now looks at what the other copy saved.
3. A change that kept losing the race to the other copy ended in an internal error. It now ends in `unavailable`.
4. A closed network refused a stranger's registration, but kept the message and its reply for good. Reading the code showed this, not a case. It now keeps nothing.

## Limits and next action

- Two copies ran in one container. Each had its own connection to the table and its own memory, but they stopped only because the test said so.
- When both copies are busy, one can lose every race. With a lease of 1 second, one item was read twice, which the rules allow after a lease ends. The case now uses 5 seconds.
- The 90 items needed at least 270 saved changes, so one program saved 60 or more a second. The highest rate was not looked for.
- Through CloudFront, a listener that reads slowly [still gets bytes](../../proposals/held-bytes.md) long after access ends. No case tests that.
- Nothing ran for longer than a minute, and nobody signed in through a real sign-in service. That is next.
