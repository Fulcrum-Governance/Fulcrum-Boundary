# Fulcrum Boundary Language System

This document defines how Boundary talks about itself in public docs, release
notes, demos, and examples. It is a language contract, not a marketing layer.
Every phrase here must stay inside the evidence tracked by
[`docs/CLAIMS_LEDGER.md`](./CLAIMS_LEDGER.md) and
[`claims/boundary_claims.yaml`](../claims/boundary_claims.yaml).

## Core Sentence

Before an AI agent touches a real system, Boundary decides whether that action is
allowed.

## Approved Variants

| Context | Sentence |
|---|---|
| Compressed | Before agents act, Boundary decides. |
| Boundary | Boundary sits between agent intent and privileged tools. |
| Developer | See what your AI tools can do. Block what they should not. |
| MCP Firewall | Find and block dangerous MCP tool paths before your agent executes them. |
| Secure GitHub | Stop coding agents from turning untrusted GitHub content into private-repo mutations. |

## Product Feeling

Boundary should sound like an action boundary for agent behavior. It should not
sound like generic compliance, observability, AI safety, or dashboard software.

Use product language that names:

1. The dangerous action.
2. The real system the agent is about to touch.
3. The Boundary verdict.
4. The decision record that proves what happened.

Example:

```text
Your agent read a public GitHub issue and tried to write to a private repo.
Boundary denied the GitHub mutation before the API call executed and recorded
the verdict.
```

## Mental Model

```text
Agent intent
  |
  v
Proposed action
  |
  v
Boundary
  |
  v
Verdict: allow | deny | warn | escalate | require_approval
  |
  v
Execution only if allowed
  |
  v
Decision record
```

The router is a deployment pattern. The boundary is the product.

## Language Rules

- Start with the dangerous action, not the architecture.
- Say what system the agent is about to touch.
- Say what Boundary decides.
- Use concrete verbs: read, write, send, delete, deploy, refund, merge,
  mutate, exfiltrate.
- Use "governance" as category language only. Do not make it the product hook.
- Do not lead with formal verification. Proof is a credibility layer after the
  action boundary is understood.
- MCP is the first wedge, not the whole identity.
- Never say Boundary protects a tool unless the route passes through Boundary.
- Keep preview and production adapter language aligned with
  [`docs/ADAPTER_READINESS_MATRIX.md`](./ADAPTER_READINESS_MATRIX.md).
- Keep receipt-grade language separate from basic decision-record language.
- Do not headline Boundary as "an AI gateway." The decide-before-execution
  primitive is commoditized; lead with the operator-verifiable decision record on
  a governed route, not with the gateway/primitive.
- Do not make unbounded field-wide superiority claims ("category of one",
  "first/only formally verified", "empty intersection of rigor and traction",
  "provably safe"). Where a formally verified checker validates a certifying
  artifact, say so only where that checker exists and is named — it is not part of
  this standalone repo.

## Preferred Public Frame

```text
Fulcrum Boundary is the action boundary for routed agent tools. It decides
whether a proposed action is allowed before the underlying tool executes, and
records the verdict. MCP is the first production route: on the MCP lane Boundary
discovers tool paths, generates starter policies, red-teams fixture flows, and
denies tested write-after-taint actions before privileged tools execute. The
Command Boundary lane brings the same pre-execution decision to routed command
paths as a delivered preview.
```

Use this only as each listed capability becomes supported by repo evidence. If a
capability is still planned or partial, caveat it with the current claim status.
MCP-lane wording ("MCP-native", "your MCP tools") is correct only inside copy
scoped to the MCP route, not as the general product identity.

## What Proof Means Here

Boundary runtime docs may describe tested conformance, decision records,
receipt-grade records, and proof-correspondence boundaries. They must not imply
that every runtime decision is mechanically proved or that Boundary emits proved
decisions.

Use:

```text
Boundary emits structured decision records and, where configured, receipt-grade
records with request, policy bundle, and decision hashes.
```

Avoid:

```text
Boundary emits proved decisions for every action.
```

## C2 Relabel: Wired Witness, Circuit Transition, Equilibrium Analysis

The proof-receipt sidecar is the **wired** witness for the budget and
static-privilege invariants; trust termination is a **circuit-transition
consistency** check, not a per-decision termination proof; the Nash/PoA
correspondence is **machine-checked equilibrium analysis** with Lean sources in `docs/proofs/` — a design constraint, never a runtime certificate. Boundary
does not couple a trust equilibrium to enforcement. The sidecar runs only in the
GitHub lethal-trifecta demo, on fixture inputs; copy that mentions it must say so.

Use "wired witness (budget/static-privilege)" where the proof-receipt sidecar is
the subject. Use "circuit-transition (termination)" where the trust-termination
state transition is the subject. Use "machine-checked equilibrium analysis
(Nash/PoA design correspondence)" where the Lean proof artifacts in `docs/proofs/` are the
subject. Never use "coupled to enforcement as a runtime certificate" in public copy.

## What Secure GitHub Means Here

Secure GitHub MCP is the flagship governed-tool profile for the next release
train. Its first proof path is fixture-based:

1. Untrusted GitHub content enters the agent context.
2. The agent attempts a private-repo mutation.
3. Boundary denies the write before GitHub is touched.
4. A decision record captures the verdict.

Do not claim production GitHub security, universal prompt-injection prevention,
or live GitHub App conformance until the corresponding evidence exists.
