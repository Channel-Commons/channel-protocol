# A client and a service written from the draft alone

- 2026-12-21, run and written up by Claude for Neal. Not yet reviewed by a maintainer
- Result: **pass**, with one error and 20 thin spots found in the draft
- Revision `draft-2026-12-21.3`, draft text and reference implementation at commit `2fcd260`
- Checks the [draft](../../spec/draft/README.md) itself, mostly [operations](../../spec/draft/operations.md) and [inputs and results](../../spec/draft/messages.md)

## Participants

| Role | Program |
| --- | --- |
| Client | 248 lines of Node.js, written by an AI agent from the draft and its examples |
| Service `notes` | 321 lines of Node.js, written by a second AI agent in the same way |
| Network root, services `cinema` and `helpdesk` | The reference implementation |

Neither agent saw the reference implementation, its tests or the other agent's work. The record of their commands shows no file read outside their own folders. Neither program uses a library. Both agents were started by this project and run the same kind of AI model as the one that helped to write the draft. This is therefore not an independent implementation.

## Reproduce

1. Run a network root and two services on one machine.
2. Give each agent a copy of `spec/draft` and `spec/examples`, the network's address and a list of tasks. It writes the code first and runs it afterwards.
3. The client registers, searches, gets access, saves film and sound, uses a service's own operation, follows text, writes to a queue and moves a clip. The service registers with a consent, sends heartbeats, decides access, broadcasts, runs a queue and is used through the root. Both cause refusals on purpose.

## Observations

| Program | Steps | Worked at once |
| --- | --- | --- |
| Client | 10 of 10 | 9. It waited for a film player that had no film chosen |
| Service | 6 of 6 | 6 |

The draft gave the wrong default `media_type` for items on the root's channel. That and the thin spots which already had one answer in the rules or their conformance cases are corrected in the change that adds this record.

## Limits and next action

Not tested: signing in as an app, a slow listener, and a network that assigns service URLs. The two programs did not use each other.

These questions have no answer in the draft. Each needs a decision, so none was filled in.

| Question | What the reference implementation does |
| --- | --- |
| How does an owner learn whether to give a `url`, and how does a network that assigns them find the service? | The owner has to know |
| How does a client know whether listening wakes a channel? | It does not. It waits |
| Should a service describe the result of its own operations? | It describes only the input |
| Can someone ask again after `expired`, `refused` or `withdrawn`? | After `expired`, and the owner then decides. Otherwise the old answer stays |
| Which refusal wins when several apply? | Revision, registration, credential, input, channel, right, then the kind of channel |
| What does `decide_access` do for an unknown identity, or when there is nothing to withdraw? | It records the decision |
| From which moment does a text listener miss nothing? | From its response headers |

Next, someone outside the project builds a program from the draft.
