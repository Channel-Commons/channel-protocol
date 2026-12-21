# Standards and adoption notes

Checked 2026-12-21. These comparisons explain why the repository uses a small number of processes. They do not claim endorsement by another project.

## CloudEvents

At [revision 71ff3fe](https://github.com/cloudevents/spec/tree/71ff3feb715c1b4fec8ef2b7e647ae1fa4b13089), the [contributor guide](https://github.com/cloudevents/spec/blob/71ff3feb715c1b4fec8ef2b7e647ae1fa4b13089/docs/CONTRIBUTING.md) distinguishes a rough idea in an issue from a complete change in a pull request. Its [verification workflow](https://github.com/cloudevents/spec/blob/71ff3feb715c1b4fec8ef2b7e647ae1fa4b13089/.github/workflows/verify.yaml) runs project checks, including [document verification](https://github.com/cloudevents/spec/blob/71ff3feb715c1b4fec8ef2b7e647ae1fa4b13089/tools/verify.py).

Borrow the small first step and reproducible checks. A newcomer can describe a failure without learning repository conventions. A reviewer can ask them to run one command to reproduce a broken reference. CloudEvents also requires sign-off. That is a separate contribution decision. [Apache-2.0 applies to the source repository](https://github.com/cloudevents/spec/blob/71ff3feb715c1b4fec8ef2b7e647ae1fa4b13089/LICENSE).

## IETF and IAB

- [RFC 2119, sections 1–6](https://www.rfc-editor.org/rfc/rfc2119.html) and [RFC 8174, section 2](https://www.rfc-editor.org/rfc/rfc8174.html) define BCP 14. Use the uppercase vocabulary deliberately. A recommendation needs a reason to deviate. Explain what a peer can count on when an option is absent.
- [RFC 5218, section 2](https://www.rfc-editor.org/rfc/rfc5218.html#section-2) examines protocol adoption. Ask who benefits before every provider upgrades and how existing systems participate. A first implementation that needs a simultaneous industry migration is hard to trial.
- [RFC 3552, section 5](https://www.rfc-editor.org/rfc/rfc3552.html#section-5) and [RFC 6973, section 7](https://www.rfc-editor.org/rfc/rfc6973.html#section-7) help reviewers ask what can go wrong and whose information is involved. Consider linkability and disclosure even when a message is delivered as designed.

Apply those questions while exploring a proposal. If a feature needs sensitive information, compare a smaller design that omits the data. Revisit assumptions when roles or trust boundaries change. For reuse, consult each RFC's notices and the [IETF Trust provisions](https://trustee.ietf.org/documents/trust-legal-provisions/). Older editions can have different terms.

## W3C

The [QA Framework, 17 August 2005](https://www.w3.org/TR/2005/REC-qaframe-spec-20050817/) covers the scope of conformance, classes of products, variability and extensions. Its practical lesson is to state exactly what component a claim covers. If an option is unknown, specify what observable result is expected before writing a positive test.

The [W3C Process, 18 August 2025, implementation experience](https://www.w3.org/policies/process/20250818/) describes the value of implementation evidence and interoperability. A single implementation can show feasibility. Different implementations trying the same interaction reveal assumptions shared by the original authors. Document common dependencies before calling results independent.

Keep the evidence discipline. Formal standards body procedures would assume members and review capacity this project does not yet have. Revisit broader review when independent operators depend on the same rules. Follow the notices on the exact publication and check [W3C document terms](https://www.w3.org/copyright/document-license-2023/) before copying or adapting content.
