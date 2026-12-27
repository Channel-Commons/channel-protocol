# Running a network on AWS

Reviewed 2026-12-26, and updated the next day, against draft `draft-2026-12-21.3`. This is research, not a rule and not a recommendation of a provider. Temporary networks have [run on AWS](#measured-on-aws) and passed [the cases](../integrations/2026-12-27-cases-on-aws.md).

Each claim is marked. **Read**: in AWS documentation on 2026-12-26 or 27, with a link. **Measured**: tried on one computer without AWS, or on AWS where it says so. **Assumed**: neither.

## Short answers

| Question | Answer |
| --- | --- |
| Can AWS run the draft as written? | Yes, in containers behind a load balancer, with one exception below |
| What conflicts with the draft? | "Send nothing until live". A silent response is cut after 120 seconds by CloudFront, and after 4,000 at most by the load balancer |
| Which managed parts fit? | DynamoDB for state and queues, KMS for the network's key, Cognito for signing a person in |
| Which do not? | Every managed token check, SQS for queues, API Gateway and Lambda for media, IVS for video |
| What must change in `reference/`? | State, streams across copies, keys, listeners and recognising people. [The list](#what-the-reference-assumes) |
| What does the draft lack? | Five things, each with a proposal. [The list](#gaps-in-the-draft) |

## Requirements

One row for each duty of the platform. Cases are in the [conformance list](../../spec/conformance/README.md).

| Duty | Rule | Cases | Numbers | What would break it on AWS |
| --- | --- | --- | --- | --- |
| Addresses | Each service at `<service>.<network>`, the root at the bare name, paths beneath. A withdrawn name stays reserved. [Records](../../spec/draft/records.md) | SVC-1, 2, 9 | Names of 1 to 63 characters | A certificate or a rule for each service. A wildcard covers one level. A load balancer has [100 rules](https://docs.aws.amazon.com/elasticloadbalancing/latest/application/load-balancer-limits.html) (read) |
| Two interfaces | Same input, result and error over REST and MCP. `describe` without a credential. Unknown input fields refused. [Operations](../../spec/draft/operations.md) | INP-1, REV-1, all | None | A gateway or firewall that answers with its own error body, or changes headers |
| Registration | A queue at the root's `/`. Replies only for the sender's key. A repeated message gets its first reply. [Operations](../../spec/draft/operations.md#registration-messages) | REG, SVC-1 to 6 | No time limit on repeats | Any store that forgets. SQS FIFO remembers for [5 minutes](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/FIFO-queues-exactly-once-processing.html) (read) |
| Proofs and tokens | Ed25519 throughout. Each token is for one service. [Identity](../../spec/draft/identity-and-access.md#tokens) | IDN-1, ACC | Proof 60 s, token 10 min, 30 s of clock difference | No managed check accepts Ed25519. [Load balancer](https://docs.aws.amazon.com/elasticloadbalancing/latest/application/listener-verify-jwt.html): RS256. API Gateway: [RSA](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-jwt-authorizer.html), or [RSA and ECDSA](https://docs.aws.amazon.com/apigateway/latest/developerguide/rest-api-jwt-authorizer.html) (read) |
| Recognising people | `key`, `connection` or `oauth`, or a way of the network's own. [Identification](../../spec/draft/identity-and-access.md#identification) | SGN-1 to 3 | None | Behind a load balancer every connection comes from the load balancer. A name inside a larger domain shares its site with strangers |
| AI apps | The root is the OAuth authorization server. Apps can be listed and removed, and get fewer operations over MCP. [Apps](../../spec/draft/identity-and-access.md#apps) | SGN-4 to 10 | None | Sign-ins in progress held by one copy. A managed OAuth server signs its own tokens, not `channel-token` |
| Access | `read` and `write` for each identity and channel. Withdrawal ends open streams. [Grants](../../spec/draft/identity-and-access.md) | ACC, MED-5, MED-9 | **5 seconds** | A copy that does not hear of it. A proxy that still holds bytes for a slow listener |
| Forwarding | A new token for each forwarded request. Same outcome as calling directly, or `unavailable`. [Root](../../spec/draft/operations.md#network-root) | ACC-8 to 10, OPS-6 to 9 | The root's own size limit | A service address that points inside the network. One slow service |
| Queues | Ordered. A lease, then back to the original position. Two modes. Inspecting changes nothing. [Queue](../../spec/draft/delivery.md#queue) | QUE | Lease 1 to 300 s, default 30 | SQS FIFO [holds back the whole group](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/FIFO-queues-understanding-logic.html) while one message is in flight (read) |
| Clips | An item can be a file, opened with the same token while the lease lasts. [Clips](../../spec/draft/delivery.md#clips) | MED-7 to 9 | None | [400 KB](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/Constraints.html) for an item in DynamoDB (read). A signed S3 link is a second credential that outlives a withdrawn grant |
| Live text | Server-sent events that stay open. A slow listener never slows the sender. [Broadcast](../../spec/draft/delivery.md#broadcast) | BRD | None | Limits on time or silence. Copies that do not share new items |
| Live media | One response of fragmented MP4 that goes on for hours. [Media](../../spec/draft/delivery.md#media) | MED | None | [15 minutes](https://docs.aws.amazon.com/apigateway/latest/developerguide/response-transfer-mode.html) in API Gateway. [200 MB](https://docs.aws.amazon.com/lambda/latest/dg/gettingstarted-limits.html) from a Lambda function (read) |
| Channel state | An offline channel accepts a listener and sends nothing until live. [Channel state](../../spec/draft/delivery.md#channel-state) | STA | None | **Every limit on silence** |
| Own operations | The root offers them as tools named after the service. [Own operations](../../spec/draft/operations.md#a-services-own-operations) | OPS | None | A managed MCP gateway with its own naming, and no REST |
| Views | Pages for AI apps, only from services the operator chose. [Views](../../spec/draft/views.md) | VIE | Page 262,144 bytes, 4 views | A proxy that replaces the page's security header |
| Service status | A heartbeat, then `stale`. [Operations](../../spec/draft/operations.md) | SVC-7 | 30 s, 90 s | A write every 30 s for each service. A service that is switched off when idle |

The draft leaves these to whoever runs a network. A public address needs them.

| Duty | What it takes |
| --- | --- |
| Limits for each identity | Requests, registrations and streams, counted across copies |
| Protection from strangers | A limit before any work is done. In a network that is closed to new people, a stranger can still write to the root's `/` |
| Logs | No token, no content, no query string. Sign-in codes travel in the query string |
| Backups | State that can be restored, and a restore that has been tried |
| Keys | A way to change the network's key. See [gaps](#gaps-in-the-draft) |
| A person's data | A way to remove it everywhere, backups included |

## What the reference assumes

As it was on 2026-12-26. Since then, state, sign-ins in progress and the network's key can live elsewhere, and the cases take an address. [How](../../reference/README.md#keep-state-somewhere-else).

| Assumption | Where | On AWS |
| --- | --- | --- |
| State is one JSON file for each process, rewritten on every change, heartbeats included | `store`, used by `network` and `service` | A shared table with conditional writes |
| Listeners, waiting readers and media fragments are in one process | `service` | Each copy must learn of new items and withdrawn access |
| Sign-ins in progress and used codes are in one process | `network/signin.go` | The same table, with an expiry checked on reading |
| Clips are files on a local disk | `service` | Object storage |
| Private keys are inside the state file | `protocol/keys.go` | A signer that can be a key in KMS |
| It listens on this computer or on Tailscale | `listen` | A public listener behind a load balancer |
| A person is recognised from the remote address | `Identify` in `network` | A session of the network's own pages |
| Stopping cuts every stream at once | `server.Close` | Stop taking new requests, then end streams |
| Tests start their servers in the same process | `tests` | A runner that takes the address of a network |
| Nobody asks too often. There are [no limits](../../reference/README.md) on requests, registrations or streams | Everywhere | Limits counted in the shared table, and a [clear refusal](#gaps-in-the-draft) |

## Options

Compared for one small network. "First limit" is what a growing network meets first.

| Duty | Option | Meets the rule | First limit | Still to write | Leaving |
| --- | --- | --- | --- | --- | --- |
| Front door | Application Load Balancer | Up to 4,000 s of silence. It [holds about 1 MB](#measured-on-aws) for a slow listener | [100 rules](https://docs.aws.amazon.com/elasticloadbalancing/latest/application/load-balancer-limits.html) | Little | Easy |
| | The same behind CloudFront | [120 s](https://docs.aws.amazon.com/AmazonCloudFront/latest/DeveloperGuide/cloudfront-limits.html) of silence, unless AWS raises it | The silence | Filler | Easy |
| | Network Load Balancer | Yes. [Keepalive packets count](https://docs.aws.amazon.com/elasticloadbalancing/latest/network/update-idle-timeout.html) as activity | No routing by name, [no firewall](https://docs.aws.amazon.com/waf/latest/developerguide/how-aws-waf-works-resources.html) | Routing and certificates | Easy |
| | API Gateway | Not for media | 15 minutes | A second path | Medium |
| Compute | Our program in a container on Fargate | Yes | [120 s](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/task_definition_parameters.html) to finish when stopped | Nothing special | Easy |
| | Lambda functions | Not for media | 15 minutes or 200 MB | A second path | Medium |
| | [Lambda Web Functions](https://docs.aws.amazon.com/lambda/latest/dg/web-functions-runtimes.md) | Not for media | 15 minutes for a stream. Node.js and Python only | All of it again | Medium |
| | One small server | Yes | One machine, one zone | Updates and backups | Easiest |
| State and queues | DynamoDB | Yes, measured below | 400 KB for an item | The queue's rules | Medium |
| | PostgreSQL | Yes (assumed) | Its smallest size | The queue's rules | Easy |
| | SQS FIFO | No | The group | Leases by position | Medium |
| Telling every copy | Each copy reads one row a second | Yes, measured below | Cost with many services | Little | Easy |
| | DynamoDB Streams | Yes (assumed) | [Two readers](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/Streams.html) for each shard | A reader | Medium |
| | A Redis-compatible cache | Yes (assumed) | A server that is always on | A fallback for lost messages | Easy |
| | [AppSync Events](https://docs.aws.amazon.com/appsync/latest/eventapi/event-api-welcome.html) | Only as a new transport | WebSocket only | A proposal | Hard |
| Network's key | KMS | Yes, by [its documentation](https://docs.aws.amazon.com/kms/latest/APIReference/API_Sign.html) and the check below | [1,000 a second](https://docs.aws.amazon.com/kms/latest/developerguide/requests-per-second.html), shared | A signer | Needs a [change of key](#gaps-in-the-draft), or a key that was [imported](https://docs.aws.amazon.com/kms/latest/developerguide/importing-keys.html) |
| | A secret that the program reads | Yes | None | Little | Easy |
| Signing a person in | Cognito, for the root's own pages | Yes | None at this size | A session | Hard. Passkeys stay behind (assumed) |
| | Cognito as the authorization server | No. It signs with [RS256](https://docs.aws.amazon.com/cognito/latest/developerguide/amazon-cognito-user-pools-using-the-access-token.html) | None | None | None |
| MCP | The root's own `/mcp` | Yes | None | Nothing | Easy |
| | AgentCore Gateway in front | No REST, none of our tokens. Its [names for tools](https://docs.aws.amazon.com/bedrock-agentcore/latest/devguide/gateway-tool-naming.html) differ from ours, and nothing was found on marks for views | None at this size (assumed) | A translation | Medium |
| Video | Our program sends it | Yes | Data transfer | Nothing | Easy |
| | [IVS](https://docs.aws.amazon.com/ivs/latest/LowLatencyUserGuide/private-channels.html) | Not today. It delivers HLS and checks a token at the start | The 5-second rule. Its [call to end sessions](https://docs.aws.amazon.com/ivs/latest/LowLatencyUserGuide/private-channels-start-session-revocation.html) states no speed | A new transport | Hard |

### Combinations

Idle cost is for the root and one text service, computed from public list prices in London. It has no tax and nobody has paid it.

| Shape | Idle, a month | Busy | How it fails | Verdict |
| --- | --- | --- | --- | --- |
| A. Load balancer, containers, DynamoDB, S3, KMS, Cognito | $60 with a firewall | $0.09 for each GB sent, after 100 GB a month | A stopped container cuts its streams. State survives | Runs the draft as written, except for silence over 4,000 s |
| A with CloudFront in front, on a [flat-rate plan](https://docs.aws.amazon.com/AmazonCloudFront/latest/DeveloperGuide/flat-rate-pricing-plan.html) | $39 without IPv4, $53 with | The plan includes transfer and a firewall | The same, and silence is cut after 120 s | **Best fit for a small public network**, once there is an answer on silence and on [held bytes](#measured-on-aws). Text can start without |
| B. Short operations on Lambda, streams in containers | About $8 less than A | The same | The two halves can fail apart | Two paths that must behave the same, to save one small container |
| C. Managed video | A or B | IVS: about $0.07 for each viewer-hour | Withdrawn access may not end a stream in time | Worth a look for many viewers. Not at ten |
| D. AgentCore Gateway in front of MCP | A, and little more | A price for each call | One more party that must know our rules for apps | Only if agents that can use nothing else must reach the network |
| E. One small server | $20 | $0.09 for each GB sent, after 100 GB | One failure or update stops everything | The cheapest, and closest to `reference/` as it is |

## Measured here

On one computer, without AWS. "Two copies" are two instances that share only a table.

| Question | Result | Limits |
| --- | --- | --- |
| Do the queue rules hold on DynamoDB? | Against DynamoDB Local, 24 random runs of 250 steps gave the same results as `reference/queue` in both modes. With 10 competing readers, 1 in 5 of which never acknowledged, every item was consumed once and never held twice, in 10 runs. With the lease condition removed the same test reported 839 errors | Local [never reports a conflict between transactions](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/DynamoDBLocal.UsageNotes.html) |
| Can two copies end a stream in 5 seconds? | 24 streams ended 77 to 994 ms after access was withdrawn elsewhere. With the table out of reach, both copies ended their streams after 3.8 s | No proxy in between. [With one](#measured-on-aws) a slow listener gets more |
| Does a signature in the form KMS gives pass our check? | Yes for `ED25519_SHA_512`. The prehashed form is refused. The largest signing input was 905 of 4,096 bytes | Made locally, not by KMS |
| What does a listener see when a silent stream is cut? | An error, not a normal end: `curl` exits 18 over HTTP/1 and 16 over HTTP/2, and Go returns `unexpected EOF`. The service sees the listener leave | The proxy stood in for a load balancer |
| Do keepalive packets save a silent stream? | Through a connection tracker with a 20 s limit, a stream that was silent for 50 s arrived with them, and never arrived without. Without them the sender saw no error | A load balancer that counts bytes ignores them |
| Can an MP4 stream carry filler? | Empty `free` boxes before the start and between fragments changed nothing for `ffmpeg`, the reference and its Mac player: same frames, same times | Not tried in browsers |
| Can AI apps sign in to a root that knows people from a browser session? | Codex 0.177.4 and Claude Code 2.1.349 did, with the root unchanged behind a small layer | On one computer, with a stand-in for Cognito and for the person's browser |
| Can one signed-in person be one identity everywhere, and everyone else be refused? | Yes, with a page where the person approves a key. An unknown key, a stranger with a valid sign-in and a page of another site were refused | The page is a trial, and not in `reference/`. The Mac player cannot use it yet |
| What does one prepared video cost to send? | Copying took 0.14 s of processor time for 20 s of video. Encoding took 10.7 s | 1280×720, on an Apple M5 |

## Measured on AWS

On 2026-12-27 in London, with one test program in the smallest container, behind the load balancer and CloudFront. The listener was one computer in the UK.

| Question | Result | Limits |
| --- | --- | --- |
| Do containers work with IPv6 alone? | Yes: fetching the image, logs, DynamoDB and KMS. The image needs the registry's `on.aws` name, and the programs need dual-stack endpoints | Only these services |
| Does a signature made by KMS pass our check? | Yes, with `ED25519_SHA_512` and the message as it is. It took 4 to 5 ms | A few calls |
| How long does a silent stream live? | Through CloudFront it was cut after 120 s, with an error for the listener. A comment every 100 s kept it alive. Through the load balancer, 90 s of silence passed | The load balancer's limit of 4,000 s was not reached |
| Does a slow listener stop getting bytes within 5 s after access ends? | **No**, through CloudFront or any load balancer that ends the connection itself. They hold about 1 MB or more and deliver it: 18 s to more than 45 s. Yes, 1.4 to 4.1 s, through a Network Load Balancer that passes TCP on, if the service keeps a small send buffer and resets the connection | One listener reading 20 or 60 KB a second. [Table](../../proposals/held-bytes.md#evidence) |
| Do the rules hold with state in DynamoDB and several copies? | Yes. [All cases that can run from outside](../integrations/2026-12-27-cases-on-aws.md) pass, also while one of two copies stops | One container, short runs |
| How many changes a second can one program save? | 60 at least, with two copies competing. Each change is one transaction that must find the version it read, so only one can succeed at a time | Worked out from 90 items written, leased and acknowledged by 16 clients in 3.8 to 4.5 s. The highest rate was not looked for |
| May an ordinary account use CloudFront's free plan? | Yes, also inside a company's organisation. The one who subscribes needs a few more read permissions, as in AWS's policy `CloudFrontFullAccess`. Its firewall cannot limit requests by name or path, only for all of them | One account |

## Before you start

- **Look at the limits of the account first.** A region allows [5 networks (VPCs)](https://docs.aws.amazon.com/vpc/latest/userguide/amazon-vpc-limits.html) until AWS raises it (read). An account that others use may have none left.
- If the network's name is part of a larger domain, browsers treat every site under that domain as the same site, unless it is on the [public suffix list](https://publicsuffix.org/). Compare exact addresses, and keep cookies to one host.
- A certificate for each service puts its name in public logs. A wildcard certificate shows only the network's name.

## To test on AWS

Each needs an account and costs cents, if it is removed the same day.

1. Conflicts between transactions in real DynamoDB.
2. Ten viewers on the smallest container.

## Gaps in the draft

Each has a proposal in `draft`. None is decided.

| Gap | Proposal |
| --- | --- |
| A listener who waits in silence is cut off by common servers | [Filler on a quiet stream](../../proposals/quiet-streams.md) |
| On a web address, nothing recognises a person outside an app, so nobody can decide access | [A page where a person acts for themselves](../../proposals/person-page.md) |
| The network has one key, and services keep it for good | [Changing the network's key](../../proposals/network-key-change.md) |
| A refusal for asking too often looks like a fault, and the root must remember strangers' messages for ever | [Limits on a public network](../../proposals/request-limits.md) |
| An identity cannot be removed | [Leaving a network](../../proposals/leaving.md) |
| Servers in between go on delivering what they hold after a service ends a stream | [Bytes that a proxy still holds](../../proposals/held-bytes.md) |

Closing a network to unknown keys needs no new rule. A network [chooses its ways](../../spec/draft/identity-and-access.md#identification) of recognising people. If `key` is not among them, it refuses `identity.register`, and `reference/` answers `access_denied`. Such a network cannot run the cases that register with a key, so test with a separate, temporary one.
