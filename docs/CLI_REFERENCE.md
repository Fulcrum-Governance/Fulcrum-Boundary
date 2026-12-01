# Boundary CLI Reference

This is the canonical repository reference for the Boundary CLI. Boundary CLI
commands are intentionally local-first. Commands that use fixtures say so,
commands that mutate MCP configs support dry-run review, and preview surfaces
stay labeled preview.

## Command Status Legend

Every command below carries one of these maturity labels. They match
[docs/RELEASE_TRUTH_PUBLIC.md](./RELEASE_TRUTH_PUBLIC.md) and the per-adapter
[docs/ADAPTER_READINESS_MATRIX.md](./ADAPTER_READINESS_MATRIX.md).

| Label | Meaning |
| --- | --- |
| **Delivered** | A production or delivered route is exercised. MCP is the first production route. |
| **Preview** | A labeled preview surface (Command Boundary, Edit Boundary, Secure GitHub, and the remaining adapters). Preview does not mean production. |
| **Local-only** | A local diagnostic, inventory, evidence, or visibility command. Local-only output does not prove that any deployment route is protected. |

## Command Map

All 30 top-level commands. Sub-commands and compound entries (`demo <name>`,
`policy generate`, `mcp proxy`) are noted in the Purpose column. Status follows
[README Current Release Truth](../README.md#current-release-truth) and
[docs/ADAPTER_READINESS_MATRIX.md](./ADAPTER_READINESS_MATRIX.md).

| Command | Purpose | Status | Owning doc |
| --- | --- | --- | --- |
| `version` | Print build metadata (version, commit, date). | Local-only | This file §1 |
| `init` | Initialize a `.boundary/firewall` workspace; discovers MCP configs. | Local-only | This file §6 |
| `inventory` | Discover MCP configs (`inventory`) or ingest NDJSON records (`inventory ingest`). | Local-only | This file §2, §5 |
| `graph` | Render inventory-derived MCP risk paths (text / Mermaid). | Local-only | This file §2 |
| `dashboard` | Render a local-only firewall dashboard (HTML file or HTTP serve). | Local-only | This file §7 |
| `install` | Rewrite selected MCP config entries to route through Boundary. | Preview / production-route config | This file §6 |
| `uninstall` | Restore an MCP config from a Boundary install receipt. | Preview / production-route config | This file §6 |
| `lock` | Create a descriptor lockfile for MCP server descriptors. | Local-only | [docs/firewall/INSTALL_LOCK.md](./firewall/INSTALL_LOCK.md) |
| `verify-lock` | Verify MCP server descriptors against a lockfile; drift triggers configurable action. | Local-only | [docs/firewall/INSTALL_LOCK.md](./firewall/INSTALL_LOCK.md) |
| `redteam` | Run safe fixture-only attacks and report expected deny records. | Local-only | [docs/firewall/REDTEAM.md](./firewall/REDTEAM.md) |
| `selftest` | Run local no-credential release smoke checks. | Local-only | This file §1 |
| `secure` | Manage Secure MCP preview profiles (`secure github …`). | Preview | This file §4 |
| `command` | Classify and govern project-local command paths (`command classify`, `command run`, `command install`, `command uninstall`). | Delivered preview | [docs/command-boundary/README.md](./command-boundary/README.md) |
| `edit` | Classify proposed file mutations routed through Boundary edit envelopes (`edit inspect`, `edit apply`). | Delivered preview | [docs/edit-boundary/README.md](./edit-boundary/README.md) |
| `shell` | Launch a project-local Command Boundary subshell with `.boundary/bin` prepended to PATH. | Delivered preview | [docs/command-boundary/SHELL.md](./command-boundary/SHELL.md) |
| `hook` | Decide an agent hook event read from stdin before the tool runs, and record the verdict (`hook pretooluse`, `hook doctor`, `hook sessionend`). | Delivered preview | This file §17, [docs/integrations/CLAUDE_CODE_HOOK.md](./integrations/CLAUDE_CODE_HOOK.md) |
| `policy` | Generate starter YAML firewall policies (`policy generate`). | Local-only | This file §2 |
| `mcp` | Fail-closed generic MCP proxy entrypoint for installed routes (`mcp proxy`). | Production-route | This file §12 |
| `serve` | Start the Boundary HTTP gateway — the production MCP route. | Production-route | This file §13, [docs/adapters/MCP.md](./adapters/MCP.md) |
| `demo` | Run fixture-only or live demos (`demo action-boundary`, `demo github-lethal-trifecta`, `demo command-secret-exfil`, `demo trust-degradation`, `demo postgres`). | Mixed (see §3) | This file §3 |
| `verify` | Validate YAML policy files. | Local-only | This file §8 |
| `verify-record` | Verify a decision record's internal hash consistency. | Local-only | This file §9 |
| `explain` | Describe a decision record (read-only render, no hash recomputation). | Local-only | This file §10 |
| `replay` | Re-evaluate a recorded request and compare reproduced decision fields. | Local-only | This file §11 |
| `test` | Run local policy-as-code test cases against policy bundles. | Local-only | This file §8A |
| `doctor` | Check local routed-surface diagnostics and bypass caveats. | Local-only | This file §1, [docs/DOCTOR.md](./DOCTOR.md) |
| `evidence` | Bundle and verify local Boundary evidence artifacts (`evidence bundle`, `evidence verify`). | Local-only | This file §1, [docs/EVIDENCE_BUNDLE.md](./EVIDENCE_BUNDLE.md) |
| `audit` | Pretty-print structured decision records from a log file or stdin. | Local-only | This file §14 |
| `revoke` | Revoke an agent so its next routed action is denied (`--lift` undoes it). On `boundary serve`, the agent ID is the caller-declared header, not an authenticated identity. | Implemented, tested | This file §15A |
| `trust` | Inspect or reset trust state for an agent (`trust show`, `trust reset`). | Local-only | This file §15 |
| `completion` | Print a static shell completion script (`completion bash`, `completion zsh`, `completion fish`). | Local-only | This file §16 |

## 1. First-Run Commands

Run this exact sequence after install. It is the canonical first-run path and
matches the [README](../README.md) quickstart; the demos appear in the same
order there.

```bash
go install github.com/fulcrum-governance/fulcrum-boundary/cmd/boundary@v0.14.1
boundary selftest                                            # Local-only smoke test
boundary doctor --json                                       # Local-only diagnostics + bypass caveats
boundary doctor --report                                     # Redacted local report (published v0.14.1 release)
boundary demo github-lethal-trifecta      # Lane 1: MCP, the first production route (Delivered)
boundary demo command-secret-exfil        # Lane 2: Command Boundary, a delivered preview (Preview)
boundary evidence bundle --include-demo --out boundary-evidence   # Local-only evidence bundle
boundary evidence verify boundary-evidence                        # Local-only bundle integrity check
# when a demo or evidence step prints a decision-record path:
boundary verify-record <record.json>                              # Local-only record self-verification
```

`boundary --help` lists every command, and `boundary version` (text or `--json`)
prints build metadata. Missing release metadata is reported as `unknown` instead
of failing the command. `boundary version` is local build metadata only and is
not cryptographic release provenance.

`boundary selftest` (Local-only) runs no-credential release checks. It uses
local fixtures, does not call the network, and does not perform live mutation.

`boundary doctor --json` (Local-only) reports local routed-surface diagnostics
and bypass caveats for MCP, Command Boundary, and Edit Boundary, plus first-run
environment diagnostics for the Go toolchain, cgo / C-toolchain readiness, and
`go install` PATH resolution. It does not call the network. Doctor output is
local diagnostics, not proof that every deployment route is protected.
The published `v0.14.1` release includes `boundary doctor --report`, which emits
redacted JSON for support threads. See [docs/DOCTOR.md](./DOCTOR.md).

`boundary demo github-lethal-trifecta` (Delivered, Lane 1) is the fixture-only
MCP proof lane: untrusted GitHub issue context flows into a private-repo mutation
attempt, Boundary denies the routed action before upstream
(`upstream_called=false`), and a decision record is emitted. `boundary demo
command-secret-exfil` (Preview, Lane 2) is the Command Boundary delivered-preview
lane described in section 3. Both lanes are fixture-only: no credentials, no
network, no real mutation.

`boundary evidence bundle` (Local-only) collects local release evidence with a
manifest and SHA-256 hashes; `--include-demo` adds the action-boundary demo
artifacts. `boundary evidence verify` (Local-only) checks manifest schema,
artifact existence, artifact hashes, declared JSON schemas, parseable decision
records when present, and summary references. Evidence verification is local
integrity checking; it does not prove production route enforcement. See
[docs/EVIDENCE_BUNDLE.md](./EVIDENCE_BUNDLE.md) and
[docs/EVIDENCE_VERIFY.md](./EVIDENCE_VERIFY.md).

`boundary verify-record <record.json>` (Local-only) recomputes a decision
record's stable hashes and confirms the record is internally consistent and
unmodified since emission. Run it on a single `DecisionRecordV1` JSON object. See
section 9, [docs/DECISION_RECORDS.md](./DECISION_RECORDS.md), and
[docs/RECEIPTS.md](./RECEIPTS.md).

Example output: [examples/cli/selftest.txt](../examples/cli/selftest.txt)

## 2. Firewall Commands

```bash
boundary inventory --format markdown
boundary graph --format mermaid
boundary policy generate --out boundary-firewall-policies
boundary verify --policies boundary-firewall-policies
```

Inventory discovers MCP config files and tools that Boundary can route. Risk
graphs make potential routes visible for review. Starter policies are a review
baseline and should be inspected before production use.

Examples:

- [examples/cli/inventory-markdown.md](../examples/cli/inventory-markdown.md)
- [examples/cli/risk-graph.mmd](../examples/cli/risk-graph.mmd)

## 3. Demo Commands

```bash
boundary demo action-boundary
boundary demo action-boundary --markdown --out demo.md
boundary demo github-lethal-trifecta
boundary demo github-lethal-trifecta --markdown --out demo.md
boundary demo command-secret-exfil
boundary demo command-secret-exfil --json
boundary demo command-secret-exfil --out demo.txt
boundary demo postgres --gateway http://localhost:8080/mcp
boundary demo trust-degradation
```

The Command Boundary secret-exfil demo wraps the `command-secret-exfil`
fixture red-team pack: an untrusted task proposes posting a secret-looking
environment file with `curl`, Boundary classifies it as Class C6 and denies it
before execution (`executed=false`), and a decision record is emitted. It reads
no real `.env`, makes no network call, and executes nothing.

Both proof-lane demos print a uniform record-location pair —
`decision record id: rec_...` and, when `--out` writes a file,
`decision record path: <path>` — and land that file at a predictable
`*-artifacts/decision-record.json` location for `boundary verify-record`.
They also write a multi-record `decision-records.jsonl` audit log and print it
as `decision record log: <path>`.
`boundary demo command-secret-exfil --out demo.txt` writes
`command-secret-exfil-artifacts/decision-record.json`; without `--out` the
record is printed to stdout only and no path or log line appears.

The Action Boundary demo composes fixture-only MCP / Secure GitHub, Command
Boundary, and Edit Boundary paths. It uses no credentials, no network, and no
live mutation. The Secure GitHub demo is fixture-only as well. The Postgres demo
requires a running Boundary gateway and checks direct database bypass
separately.

Example outputs:

- [examples/cli/demo-action-boundary.txt](../examples/cli/demo-action-boundary.txt)
- [examples/cli/demo-github-lethal-trifecta.txt](../examples/cli/demo-github-lethal-trifecta.txt)

## 4. Secure GitHub Commands

```bash
boundary secure github --help
boundary secure github setup --out .boundary/secure-github
boundary secure github serve --fixture --dry-run
boundary secure github conformance --help
```

Secure GitHub is a preview profile for routed GitHub tools. Fixture mode writes
local profile and starter policy artifacts only. Live conformance is opt-in and
skips unless `BOUNDARY_GITHUB_CONFORMANCE=true` is set.

Live conformance commands:

```bash
BOUNDARY_GITHUB_CONFORMANCE=true boundary secure github conformance read
BOUNDARY_GITHUB_CONFORMANCE=true boundary secure github conformance denied-write
BOUNDARY_GITHUB_CONFORMANCE=true boundary secure github conformance all --out /tmp/boundary-secure-github
```

Stateful route to the official GitHub MCP endpoint:

```bash
boundary mcp secure-github \
  --source-owner SOURCE_OWNER --source-repo SOURCE_REPO --source-issue 123 \
  --target-owner TARGET_OWNER --target-repo TARGET_REPO --target-branch main \
  --token-env GITHUB_PERSONAL_ACCESS_TOKEN \
  --agent-id claude-code --policies .boundary/policies   # optional: live revocation
```

`--agent-id` (default `claude-code`) is the agent the route records and what
`boundary revoke --agent` names. `--policies DIR` loads DIR on every tool call
(see §15A); `--receipt-seed PATH` signs every decision record with the 64-hex
Ed25519 seed at PATH.

The denied-write path must report `actual action: DENY`,
`reason: lethal_trifecta_detected`, `upstream_called=false`, and
`github_mutation_called=false`. Secure GitHub remains preview until deployment
bypass evidence exists.

`boundary mcp secure-github` listens only on loopback, reads the upstream token
from the named environment variable, and exposes only `issue_read` and
`create_or_update_file` for one configured source issue and protected target. A
successful configured read taints the session; a protected write is denied
before forwarding with both a decision record and an independent
`blocked_before_forward` event. It does not semantically classify issue prose,
govern other tools or targets, or close direct GitHub bypasses. See
[Secure GitHub MCP](./secure-mcp/GITHUB.md#stateful-route-to-official-github-mcp).

## 5. Inventory Ingest Commands

```bash
boundary inventory ingest \
  --file fixtures/external-inventory/external-mcp-inventory.ndjson \
  --source external-mcp \
  --summary
```

External MCP inventory NDJSON is input data. Boundary promotes only records that
describe MCP clients, MCP configs, MCP servers, MCP tools, risk paths, governed
routes, or policy recommendations.

Example output:
[examples/cli/external-ingest-summary.txt](../examples/cli/external-ingest-summary.txt)

## 6. Install/Uninstall Commands

```bash
boundary install --config path/to/mcp.json --server shell --dry-run
boundary install --client repo --out .boundary/firewall
boundary uninstall --receipt .boundary/firewall/install-receipts/example.json --dry-run
```

Install rewrites selected MCP entries so routed tools execute through Boundary.
Use dry-run first. Direct upstream access remains a deployment bypass unless
operators remove that path.

## 7. Dashboard Commands

```bash
boundary dashboard --format html --out .boundary/firewall/dashboard.html
boundary dashboard --serve --listen 127.0.0.1:8942
```

The dashboard is local-only and intended for operator review. It can summarize
inventory, policies, receipts, descriptor locks, and decision records; it is not
a policy enforcement path.

## 8. Release Verification Commands

```bash
./scripts/assert-no-public-vendor-refs.sh
make docs-build
make release-check
go test ./claims/... -count=1
go test ./... -count=1 -timeout 5m
boundary test --path tests/fixtures/policy-test/cases
boundary verify --policies ./policies/ --json
boundary evidence bundle --include-demo --out /tmp/boundary-evidence
boundary evidence verify /tmp/boundary-evidence
```

`boundary verify` (Local-only) checks that a YAML policy bundle parses and
reports file/rule counts and warnings; it does not prove the policies are
correct or that any route enforces them. `--json` emits a versioned
`boundary.verify.v1` object (`ok`, `error`, `policy_files`, `rules`,
`warnings`); exit codes are unchanged.

These checks keep public language, claims, docs, examples, and release gates in
sync before shipping a Boundary release branch.

## 8A. Policy-as-Code Test Commands

> **Availability:** `boundary test` shipped in `v0.9.0` and remains included in
> the published `v0.14.1` release; the historical `@v0.8.0` install does not.

```bash
boundary test --path tests/fixtures/policy-test/cases
boundary test --path tests/fixtures/policy-test/cases --format json
boundary test --path .boundary/tests
```

`boundary test` (Local-only) runs YAML policy-as-code cases through the existing
Boundary governance pipeline. Each case names a local policy bundle, a
`GovernanceRequest` fixture, and an expected verdict. The runner exits non-zero
on any verdict mismatch, malformed case, unexpected policy-load error, or
expected `parse_rejection` that does not reject. It supports `allow`, `deny`,
`warn`, `require_approval`, `escalate`, and `parse_rejection`.

The command is fixture-only: no credentials, no network calls, and no live
mutation. JSON output emits a stable `boundary.test.v1` envelope with those
local-safety flags, a summary, one result per case, and a fixed
`does_not_prove` footer. See [docs/POLICY_TESTING.md](./POLICY_TESTING.md).

`boundary test` reports policy verdicts for routed request fixtures only. It
does **not** prove production route enforcement, does **not** prove a deployment
removed every direct or unrouted path to the same tool, and does **not** prove
the verdict was globally correct beyond the supplied fixture and local policy
bundle.

## 9. Decision-Record Verification Commands

> **Availability:** `boundary verify-record` and `schema_version "1"` records are
> baseline. The `schema_version "2"` route-context path described below, along
> with `boundary explain` / `boundary replay` in sections 10–11, shipped in
> `v0.8.0` and remains included in the published `v0.14.1` release.

```bash
boundary verify-record record.json
boundary verify-record --binary-digest fixture-only record.json
boundary verify-record --json record.json
```

`boundary verify-record` (Local-only) reads one decision-record JSON object,
recomputes its stable hashes, and confirms `schema_version` and the
self-`decision_hash` match. It accepts both `schema_version "1"` (no
route-context) and `schema_version "2"` (additive route-context: `adapter_id`,
`route_id`, `topology_profile`, `execution_claim`); the route-context fields are
covered by `decision_hash`, so altering one fails verification, but they are not
attestation — see [`docs/DECISION_RECORDS.md`](DECISION_RECORDS.md). With no
flags it confirms only that the record is internally hash-consistent and
unmodified since emission. `--json` emits a versioned
`boundary.verify_record.v1` object (`ok`, `error`, `record_id`); exit codes are
unchanged.

The first-run demos and evidence steps print a uniform `decision record path:`
line whenever they write a record file. Either proof lane produces a committable
record under `--out`:

```bash
boundary demo github-lethal-trifecta --json --out demo.json
# decision record path: github-lethal-trifecta-artifacts/decision-record.json
# decision record log:  github-lethal-trifecta-artifacts/decision-records.jsonl
boundary demo command-secret-exfil --out demo.txt
# decision record path: command-secret-exfil-artifacts/decision-record.json
# decision record log:  command-secret-exfil-artifacts/decision-records.jsonl
```

Run bare `verify-record` on the single-record JSON path. A demo without `--out`
prints its records to stdout but persists no file, so no `decision record path:`
or `decision record log:` line appears.

Optional cross-check flags bind a record to external inputs:

- `--binary-digest sha256:...` compares the record `boundary_build_digest`. The
  shipped fixture demo record carries the literal `fixture-only`, so use
  `--binary-digest fixture-only` against that record; do not pass a real build
  digest, because `boundary version` does not emit one.
- `--policies dir` recomputes a sorted canonical-YAML hash and compares the
  record `policy_bundle_hash`. The shipped fixture demo record carries a
  placeholder `policy_bundle_hash`, so `--policies` does not match it. To use
  `--policies`, supply a record whose `policy_bundle_hash` was computed from a
  committed policy directory, and commit that exact policy set alongside it.
- `--request request.json` recomputes a canonical request hash and compares the
  record `request_hash`. The fixture demo path does not export a raw request and
  its request hash derives from per-run identifiers, so `--request` does not
  match the shipped demo records.

`verify-record` checks stable hashes only; it does not verify signatures, and a
no-flag pass does not bind the record to the request, policy bundle, or build
that actually ran. See [docs/DECISION_RECORDS.md](./DECISION_RECORDS.md) and
[docs/RECEIPTS.md](./RECEIPTS.md).

## 10. Decision-Record Explanation Commands

> **Availability:** `boundary explain` (this section) and `boundary replay`
> (section 11) shipped in `v0.9.0` and remain in the published `v0.14.1` release. They join the rest of the current first-run path — `selftest`, `doctor`,
> the two proof demos, `evidence bundle`/`verify`, and `verify-record` on a
> `schema_version "1"` or `"2"` record.

```bash
boundary explain record.json
boundary explain --json record.json
boundary explain docs/examples/decision-record.example.json
boundary explain --json docs/examples/decision-record-v2.example.json
```

`boundary explain` (Local-only) reads one decision-record JSON object and prints
a human-readable account of it: the decision-defining fields (`action`,
`reason`, `decision_mode`, `matched_rule`, `policy_file`), the route-context
fields for a `schema_version "2"` record (`adapter_id`, `route_id`,
`topology_profile`, `execution_claim`), each stable hash and exactly what it
covers, and a fixed "what this does not prove" footer. It accepts both
`schema_version "1"` and `"2"` records. `--json` emits a stable
`boundary.explain.v1` object, mirroring `boundary doctor --json` and
`boundary selftest --json`; the envelope carries `requires_credentials`,
`requires_network`, and `mutates_live_systems`, all `false`.

`explain` is read-only and renders only — it does **not** evaluate policy, call
the network, mutate anything, or recompute any hash. Because it does not verify,
it renders even a record whose `decision_hash` has been altered; use
`boundary verify-record` (section 9) to recompute the hashes. `explain` does not
prove the verdict was correct and does not prove enforcement: a `deny` record is
not evidence the action was blocked, and direct access to the same tool is a
bypass a record cannot see. `topology_profile` is asserted, not attested, and
`execution_claim` is an adapter self-report, not corroborated. See
[docs/DECISION_RECORDS.md](./DECISION_RECORDS.md) and
[docs/RECEIPTS.md](./RECEIPTS.md).

## 11. Decision-Record Replay Commands

> **Availability:** like `boundary explain` (section 10), `boundary replay` is
> in the `v0.9.0` release and the published `v0.14.1` release.

```bash
boundary replay record.json --request request.json --policies ./policies/
boundary replay --json record.json --request request.json --policies ./policies/
boundary replay docs/examples/decision-record-replay.example.json \
  --request docs/examples/replay-request.example.json \
  --policies docs/examples/replay-policies/
```

`boundary replay` (Local-only) re-evaluates a recorded request and compares the
reproduced decision against the record. A record carries `request_hash` but not
the request body, so replay takes the record plus `--request` (the canonical
`GovernanceRequest` JSON that was recorded) and `--policies` (the operator's
policy directory). It (1) recomputes `request_hash` from the supplied request and
confirms it matches the record, so it is replaying *the recorded request*; (2)
when the record carries a `policy_bundle_hash`, recomputes it from `--policies`
and confirms it matches, so it is replaying against *the recorded policy bundle*,
not a stale or different one; (3) rebuilds the request and runs it through the
same pipeline in a hermetic, in-process configuration with no audit side effects;
and (4) compares the decision-defining fields — `action`, `reason`,
`decision_mode`, `matched_rule`, and `policy_file` where present — **not `action`
alone**, because a stale or different bundle can reach the same `action` through a
different rule, reason, or decision mode.

`replay` exits non-zero on any decision-field mismatch, on a `request_hash`
mismatch, or on a `policy_bundle_hash` mismatch. `--json` emits a stable
`boundary.replay.v1` object, mirroring `boundary doctor --json` and
`boundary selftest --json`; the envelope carries `requires_credentials`,
`requires_network`, and `mutates_live_systems`, all `false`.

`replay` reproduces the *decision*, not enforcement. A reproduced `deny` is
**not** evidence the action was blocked; replay does **not** prove that no
upstream bytes moved; it reproduces the decision only for routed requests, and
direct access to the same tool is a bypass a record cannot see; and a match does
**not** prove the original verdict was correct — only that the same inputs
reproduce the same decision. No upstream tool is called and nothing is mutated.
See [docs/DECISION_RECORDS.md](./DECISION_RECORDS.md) and
[docs/RECEIPTS.md](./RECEIPTS.md).

## 12. MCP Proxy Command

```bash
boundary mcp proxy \
  --install-receipt .boundary/firewall/install-receipts/example.json \
  --server my-server \
  --mode balanced
```

`boundary mcp proxy` (Production-route) is the fail-closed stdio MCP proxy
entrypoint used by installed routes. It is spawned by the MCP client as a
subprocess — not invoked interactively — and its flags are written into the MCP
config entry by `boundary install`. Operators do not typically invoke it
directly.

Flags (transcribed from `boundary mcp proxy --help`):

| Flag | Default | Description |
| --- | --- | --- |
| `--install-receipt` | _(required)_ | Path to the Boundary install receipt written by `boundary install`. |
| `--server` | _(required)_ | MCP server name from the install receipt. |
| `--mode` | `balanced` | Policy mode recorded during install; passed through for audit context. |

`mcp proxy` governs only MCP tool calls that arrive through the installed route.
Direct client access to the upstream MCP server is a bypass unless the
deployment removes that path. See [docs/adapters/MCP.md](./adapters/MCP.md) for
the adapter lifecycle and bypass model.

## 13. Serve Command

```bash
boundary serve \
  --listen :8080 \
  --policies ./policies/ \
  --upstream http://127.0.0.1:9000/mcp
```

`boundary serve` (Production-route) starts the Boundary HTTP MCP gateway — the
primary path for MCP routes forced through Boundary. It accepts HTTP JSON-RPC
MCP requests, evaluates each action through the governance pipeline, and either
returns a JSON-RPC error `-32001` before forwarding (deny) or proxies the
request to the configured upstream MCP server. The legacy Postgres demo path is
still available when `--upstream` is a Postgres DSN; production deployments use
an HTTP(S) upstream URL.

Flags (transcribed from `boundary serve --help`):

| Flag | Default | Description |
| --- | --- | --- |
| `--listen` | `:8080` | HTTP listen address for the gateway. |
| `--policies` | `./policies/` | Directory containing YAML policy files. |
| `--upstream` | _(Postgres demo DSN)_ | Upstream MCP HTTP URL or Postgres demo DSN. |
| `--config` | _(none)_ | Boundary runtime config file. |
| `--trust-mode` | `disabled` | Trust mode: `disabled`, `standalone`, or `kernel`. |
| `--trust-redis-url` | `redis://localhost:6379` | Redis URL for kernel trust mode. |
| `--require-agent-id` | on (the flag is an explicit on) | Require an agent identity on protected adapter requests. This is the default in v0.15.0. |
| `--allow-missing-agent-id` | `false` | Turn off the default agent-ID requirement and print a startup warning. If the loaded policy bundle contains any `revoked:` rule, a missing agent ID still returns `check_indeterminate` and is not forwarded. Cannot be combined with `--require-agent-id`. |
| `--dry-run` | `false` | Record every deny and `check_indeterminate` with `dry_run: true` and let the call proceed. These calls do not change the agent's trust. `escalate` and `require_approval` still hold the call. Also set by `security.dry_run` in `--config`. |
| `--receipt-seed` | _(unset)_ | Path to a 64-hex Ed25519 seed; when set, signs every emitted decision record (off by default). A missing/short/non-hex seed fails closed: error to stderr, exit 1, before the listener opens. See [docs/SIGNING.md](./SIGNING.md). |
| `--record-dir` | `.boundary/serve` | Directory for decision records. Every decision is written as a single-record JSON object under `DIR/records/` that `boundary verify-record` accepts, plus `DIR/decision-records.jsonl`. A relative path resolves against the working directory. Also set by `server.record_dir` in `--config`. The directory is kept owner-only: a missing one is created `0700`; an existing one owned by the serve user that grants group or other access is changed to `0700`, with one startup line saying so; a symlink, a non-directory, or a directory owned by another user exits 1 before the listener opens, as does a directory that cannot be created. Record files are written `0600`. A record that cannot be written counts as an audit delivery failure and does not change the decision. Records have no retention or rotation yet. |
| `--no-records` | `false` | Write no decision records; only the stdout audit log remains. Also set by `server.records: false` in `--config`. |

`boundary serve` governs only requests that arrive through the served route.
Direct access to the upstream MCP server is a deployment bypass unless network
policy, service mesh rules, or private networking blocks that path. Boundary
enforces policy only for the routed path; it does not govern what arrives at the
upstream directly. See [docs/adapters/MCP.md](./adapters/MCP.md) for the full
adapter lifecycle, bypass model, and policy shape.

**Agent identity on this route is caller-declared.** `boundary serve` reads
the agent ID from the `X-Governance-Agent-ID` header (or the legacy and
`X-MCP-Agent-ID` aliases). It does not authenticate that value. A request
that sends a different ID is not matched by `revoked:<id>`. A missing ID
returns `check_indeterminate` by default and is not forwarded.
`--allow-missing-agent-id` turns that default off and prints a startup
warning; if the loaded bundle still contains any `revoked:` rule, a missing
ID is `check_indeterminate`. Neither the default nor the flag authenticates
the header. This is a stop control for identified routes, not
authentication. Identity binding is a separate, deferred track.

## 14. Audit Command

```bash
boundary audit --file decision-records.jsonl
boundary audit --file decision-records.jsonl --filter-action deny
boundary audit --file decision-records.jsonl --filter-agent my-agent
boundary audit --file decision-records.jsonl --filter-tool create_or_update_file
# stdin: omit --file to read from stdin
boundary audit < decision-records.jsonl
```

`boundary audit` (Local-only) pretty-prints structured decision records. It
reads newline-delimited JSON records (JSONL) — one compact JSON object per line
— from a file (`--file`) or from stdin when `--file` is omitted. Each record
is rendered as a color-coded one-line summary: action (DENY in red, ALLOW in
default), tool name, agent ID, matched rule, reason, and request ID.

Behavioral observations (from running against fixture and demo logs):

- Accepts both `schema_version "1"` and `schema_version "2"` records in the
  same file.
- The demo `decision-records.jsonl` files produced by `boundary demo
  github-lethal-trifecta --out <dir>` and `boundary demo
  command-secret-exfil --out <dir>` are valid input.
- `docs/examples/decision-record.example.json` and
  `docs/examples/decision-record-v2.example.json` are single-line compact JSON
  and are valid input directly.
- Pretty-printed multi-line JSON (as produced by some tools) is not valid JSONL
  input; compact each record to one line first.
- Empty input produces no output and exits zero.

Flags (transcribed from `boundary audit --help`):

| Flag | Default | Description |
| --- | --- | --- |
| `--file` | _(stdin)_ | Decision record log file; stdin is used when empty. |
| `--filter-action` | _(all)_ | Only show records for this action (e.g. `deny`, `allow`). |
| `--filter-agent` | _(all)_ | Only show records for this `agent_id`. |
| `--filter-tool` | _(all)_ | Only show records for this `tool_name`. |

`audit` is a local read-only display utility. It does not verify hashes (use
`boundary verify-record` for that), does not recompute decisions, and does not
call the network. A `DENY` line in audit output is a record of a decision Boundary
made; it is not proof that the action was blocked — direct access to the same
tool is a bypass a record cannot see. See
[docs/DECISION_RECORDS.md](./DECISION_RECORDS.md).

## 15. Trust Command

```bash
boundary trust show <agent-id>
boundary trust show --redis-url redis://localhost:6379 <agent-id>
boundary trust show --ipc-prefix myprefix <agent-id>
boundary trust reset <agent-id>
```

`boundary trust` (Local-only) inspects or resets trust state for a named agent.
`trust show` queries the configured trust backend and prints the agent's current
trust record; it accepts `--redis-url` to target a kernel-mode Redis backend and
`--ipc-prefix` for IPC prefix override. `trust reset` clears accumulated trust
state for the agent and operates on the in-process standalone backend only — it
accepts no backend flags. These commands are diagnostic utilities; they do not
alter governance policy or affect running pipeline evaluations directly.

## 15A. Revoke Command

```bash
boundary revoke --agent agent-7 --policies ./policies/ --reason "approval withdrawn"
boundary revoke --agent agent-7 --policies ./policies/ --lift
```

`boundary revoke` writes `revoked-<agent>.yaml` into the policy directory: one
`deny` rule named `revoked:<agent>`, scoped to that agent, matching every tool.
The write is atomic (temp file, then rename). `--lift` removes the file.

- **Implemented and tested:** `boundary serve` re-hashes its policy directory
  before every evaluation and reloads it when the hash changes, so the next
  routed action from the revoked agent is denied and is not forwarded. That
  includes a request the agent queued before the revoke and a retry of a call
  that was allowed earlier. The decision record carries `matched_rule:
  revoked:<agent>` and the hash of the bundle that decided, and it verifies
  against the policy directory with `boundary verify-record`.
  (`internal/boundarycli/revoke_test.go`, `TestNextActionTest_*`.)
- **Fails closed (tested):** if the directory can't be loaded, or changes while
  it's being loaded, the evaluation returns `check_indeterminate` and nothing is
  forwarded. Boundary doesn't fall back to the previous rules.
- **Claude Code hook (implemented and tested):** `boundary hook pretooluse
  --policies DIR` reads the same directory on every call, so the revoked
  agent's next routed Bash or edit call is denied the same way, with a record
  that verifies against DIR (signed with `--receipt-seed`). The bundle can only
  make the compiled-in verdict stricter, and a bundle that can't be loaded
  denies regardless of `--failmode`.
  (`internal/boundarycli/hook_revoke_test.go`.)
- **Secure GitHub MCP route (implemented and tested):** `boundary mcp
  secure-github --policies DIR` writes the route's built-in rules to
  `DIR/secure-github-mcp.yaml` if it's missing and reads DIR on every tool
  call, so `boundary revoke --agent <id>` (matching the route's `--agent-id`)
  denies the next call before GitHub is called, with a record that verifies
  against DIR (signed with `--receipt-seed`). A directory that can't be loaded,
  or that drops or changes a built-in rule, blocks every call.
  (`internal/boundarycli/securegithub_revoke_test.go`.)
- **Identity on `boundary serve`:** revocation targets the agent ID the
  route records. On `boundary serve` that ID comes from the
  `X-Governance-Agent-ID` header (or the legacy and `X-MCP-Agent-ID`
  aliases) and is not authenticated. A request that sends a different ID
  is not matched by `revoked:<id>`. A missing ID returns
  `check_indeterminate` by default and is not forwarded.
  `--allow-missing-agent-id` turns that default off and prints a startup
  warning; if the loaded bundle still contains any `revoked:` rule, a
  missing ID is `check_indeterminate`. Neither the default nor the flag
  authenticates the header. This is a stop control for identified routes,
  not authentication. On the Claude Code hook and Secure GitHub, the ID
  comes from operator config (`--agent-id` or the hook default), so the
  same header spoof does not apply there.
- **Scope:** routed actions only. Revocation covers what goes through
  `boundary serve`, the tools the hook routes, and the Secure GitHub route when
  it's started with `--policies`. It doesn't reach tools the hook doesn't
  route, or anything that bypasses the route.
- **No undo:** revoking stops what comes next. It doesn't undo actions that
  already ran, and it doesn't cancel a call that was already forwarded before
  the policy file landed.

## 16. Completion Command

```bash
boundary completion bash   # print a static bash completion script
boundary completion zsh
boundary completion fish
```

`boundary completion <shell>` (Local-only) prints a static completion script
for `bash`, `zsh`, or `fish` covering the top-level commands and the compound
subcommands (`policy generate`, `mcp proxy`, `demo <name>`, `evidence
bundle|verify`, `trust show|reset`, and the Command/Edit Boundary
subcommands). The scripts are generated from the binary's own command table
and are static: re-run the command after upgrading Boundary (or rely on your
package manager's completion install) to pick up new commands. An unknown
shell name exits 1 and enumerates the valid options.

## 17. Agent Hook Commands

> **Availability:** the `boundary hook` family ships in the published
> `v0.14.1` release.

```bash
printf '{"tool_name":"Bash","tool_input":{"command":"rm -rf dist"}}' | boundary hook pretooluse
boundary hook pretooluse --failmode closed < event.json
boundary hook doctor
boundary hook doctor --json
printf '{"hook_event_name":"SessionEnd","session_id":"abc"}' | boundary hook sessionend
```

`boundary hook` (Delivered preview) decides one agent hook event read from stdin,
before the tool runs, and records the verdict. It is the binary behind the
`PreToolUse` and `SessionEnd` wrappers in `integrations/claude-code/`: the
wrappers parse nothing and `exec` this command, so there is no reduced shell path
that can diverge from it. The full integration is
[docs/integrations/CLAUDE_CODE_HOOK.md](./integrations/CLAUDE_CODE_HOOK.md).

### `boundary hook pretooluse`

| Flag | Default | Effect |
| --- | --- | --- |
| `--dir DIR` | `.boundary/hook` (`BOUNDARY_HOOK_DIR`) | Directory decision records are written to. |
| `--failmode open\|closed\|ask` | `ask` (`BOUNDARY_HOOK_FAILMODE`) | Posture on an internal **fault** — event unparseable, nothing to classify, classifier error. `ask` prompts, `open` allows, `closed` denies. A Boundary `deny` always blocks regardless. |
| `--agent-id ID` | `claude-code` (`BOUNDARY_HOOK_AGENT_ID`) | Advisory agent-id label written to the record. Nothing authenticates it. |
| `--policies DIR` | none (`BOUNDARY_HOOK_POLICY_DIR`) | Operator policy directory, loaded fresh on every call. Each routed call is also checked against it; it can only make the verdict stricter, and a bundle that can't be loaded denies regardless of `--failmode`. This is how `boundary revoke` reaches the hook (§15A). |
| `--receipt-seed FILE` | off | Sign every decision record with the Ed25519 seed in FILE (64 hex chars). A seed that can't be loaded exits 1. |

Reads one Claude Code `PreToolUse` event as JSON on stdin and writes the decision
as JSON on stdout. The JSON, not the exit code, is what stops a tool call: the
command exits 0 on every decided path. `Bash`/`Shell` routes to Command Boundary
and `Edit` / `Write` / `MultiEdit` / `NotebookEdit` to Edit Boundary; every other
tool is allowed silently and leaves no record, because nothing was decided. A
compound Bash line is decomposed into segments and governed by its most
restrictive one; a line the decomposer cannot model escalates to `ask` rather than
being allowed.

Verdicts map to: `deny` → `permissionDecision: "deny"` (emitted in both the legacy
`{"decision":"block"}` shape and `hookSpecificOutput`); `require_approval` and
`warn` → `ask`; `allow` → no output at all. The command never emits
`permissionDecision: "allow"` — in Claude Code's vocabulary that value skips the
host's permission system, a grant Boundary has no standing to make.

Every decided event is recorded under `--dir` **before** the decision reaches
stdout: an append-only `decision-records.jsonl` plus one
`records/<ts>-<record_id>.json` per decision, at mode `0600` inside a `0700`
directory. Verify one with `boundary verify-record` (it takes the per-record file;
it rejects a multi-record `.jsonl`), and read it with `boundary explain` or
`boundary replay`. A record that cannot be written escalates the call rather than
allowing it unrecorded, and escalation may only strengthen a verdict.

This command governs only the tool calls the hook is wired to intercept. An
un-wired tool, an MCP tool, a tool a subprocess runs on its own, and shell use
outside Claude Code are bypasses. Its records are hash-verifiable for integrity —
not authenticity, not proof the verdict was correct, and not proof the action was
executed or prevented.

### `boundary hook doctor`

| Flag | Default | Effect |
| --- | --- | --- |
| `--dir DIR` | `.boundary/hook` (`BOUNDARY_HOOK_DIR`) | Decision-record directory to inspect. |
| `--json` | off | Emit the report as JSON instead of text. |

Reports how the hook is wired, what it has recorded, and what it does not govern.
It exits 1 when a check is **broken** — nothing wired, hooks switched off,
evidence that cannot be written — so a setup script can tell "Boundary is not in
front of this agent" from "Boundary is wired with a caveat"; `ok`, `warn`, and
`unknown` all exit 0.

It is read-only except for one probe: the evidence check writes a marker file into
the record directory and removes it, because writability cannot be answered by
`stat` alone. The marker is never a decision record. Settings registrations and
plugin `hooks.json` manifests are matched by **path shape** in
`.claude/settings.json`, `.claude/settings.local.json`, `~/.claude/settings.json`,
the project root, and under `~/.claude`; nothing is executed and no command is
resolved on `PATH`. A manifest says what a plugin registers when Claude Code has
it enabled, which is not readable from the file, so it is reported as `unknown`
rather than wired, and a hook wired through an unrecognized wrapper is reported as
a peer rather than as Boundary. Other `PreToolUse` hooks are reported as merge
peers: Claude Code takes the most restrictive result, which Boundary neither
implements nor verifies. Enterprise `disableAllHooks` and `allowManagedHooksOnly`
are reported when the managed settings file can be read.

The bypass list is fixed, not discovered. Doctor never reports that Boundary is
the only route an agent has to a shell or the filesystem, because it cannot
establish that.

### `boundary hook sessionend`

| Flag | Default | Effect |
| --- | --- | --- |
| `--dir DIR` | `.boundary/hook` (`BOUNDARY_HOOK_DIR`) | Directory the session summary is written to. |

Reads one `SessionEnd` event from stdin and appends a line to
`session-summaries.jsonl`, beside the records it counts, tallying the decision
records whose `trace_id` belongs to that session. It gates nothing, writes nothing
to stdout, and exits 0 once the event is read — SessionEnd output is not a
decision, and a session that has already ended must not be disturbed by its own
bookkeeping. Only a malformed command line exits non-zero. An event it cannot
read, or one naming another hook, writes nothing rather than a summary attributed
to the wrong session, and a session in which Boundary decided nothing still gets a
line so the log has no silent gaps.

The counts are recomputable from `decision-records.jsonl`. A summary is not
hashed, not signed, and is not evidence.
