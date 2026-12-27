# Integration evidence

No independent services or clients of this protocol have been tested together. An example, reference implementation or passed repository check alone cannot demonstrate interoperability.

| Date | Trial | Result |
| --- | --- | --- |
| 2026-12-27 | [The conformance cases on AWS](2026-12-27-cases-on-aws.md) | Pass for the cases that can run from outside, with two copies of each program. One implementation in every role |
| 2026-12-22 | [Video and controls inside an AI app](2026-12-22-video-in-an-ai-app.md) | Pass in the ChatGPT desktop app, for picture, sound, Play, Pause, Stop and seek. It broke a rule that the draft had then |
| 2026-12-22 | [A player view in two AI apps](2026-12-22-player-view-in-ai-apps.md) | Inconclusive. The network passed with OpenCode and Codex; no shipped desktop app was seen showing the view |
| 2026-12-21 | [A client and a service written from the draft alone](2026-12-21-two-programs-from-the-draft.md) | Pass, with gaps found in the draft. Both were written by AI agents of this project |
| 2026-12-21 | [AI app controls a film through the network](2026-12-21-controlled-film-on-tailscale.md) | Pass with Codex and Claude Code, after two fixes |
| 2026-12-21 | [Film broadcast between two machines](2026-12-21-film-broadcast-on-tailscale.md) | Pass. One implementation in every role |

## Record a result

For a real trial, copy [the record template](TEMPLATE.md) into a new file in this directory. Use a date and a short, public description. Add a link here and from the relevant [proposal](../../proposals/README.md). Update [current context](../context.md) if a claim, blocker or next action changes.

Record failures and incomplete tests as carefully as successes. A blocked run supplies no passing evidence. A passing case supports only the tested revision, participants, roles and conditions. For a later retest, link the old record and explain the difference. Keep historical results intact.

Use synthetic inputs. Redact identifiers and private endpoints. Name a provider only with permission. Keep raw traces, credentials and confidential implementation details outside the repository. If reproduction requires restricted data, describe the limitation and provide a public equivalent when possible.
