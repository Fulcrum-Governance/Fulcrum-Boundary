# Changelog

All notable changes to **Fulcrum Boundary** are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.15.0] - 2026-12-01

### Added

- **Live policy reload and `boundary revoke` (FUL-771, implemented, tested).**
  `boundary serve` re-hashes its policy directory before every evaluation and
  reloads it when the contents change, so a policy write applies to the next
  routed action. `boundary revoke --agent <id>` writes an agent-scoped deny
  rule (`revoked:<id>`) into that directory; `--lift` removes it. On
  `boundary serve`, the agent's next routed action, a request queued before
  the revoke, and a retry of an earlier allowed call are each denied and are
  not forwarded. A failed or racing reload returns `check_indeterminate`.
  On `boundary serve` the agent ID is the caller-declared
  `X-Governance-Agent-ID` header and is not authenticated, so revocation is
  a stop control for identified routes, not identity binding (#293).
  Routed actions only. (`internal/boundarycli/revoke_test.go`.)
- **Hook and Secure GitHub revoke (FUL-772, implemented, tested).**
  `boundary hook pretooluse --policies DIR` (or `BOUNDARY_HOOK_POLICY_DIR`)
  and `boundary mcp secure-github --policies DIR` load the same directory on
  every routed call, so `boundary revoke` reaches those routes. The hook
  bundle can only make a verdict stricter. Secure GitHub pins its built-in
  rules and blocks if they are dropped or changed. Both remain preview.
  Routed actions only. (`internal/boundarycli/hook_revoke_test.go`,
  `internal/boundarycli/securegithub_revoke_test.go`.)

### Breaking

- **implemented, tested:** `boundary serve` requires an agent ID by
  default. Requests that omit `X-Governance-Agent-ID` (and its aliases)
  return `check_indeterminate` and are not forwarded.
  `--allow-missing-agent-id` turns the default off and prints a startup
  warning. If the loaded policy bundle contains any `revoked:` rule, a
  missing agent ID still returns `check_indeterminate`. The header is not
  authenticated; this is a stop control for identified routes, not
  identity binding. Upgrading: set `X-Governance-Agent-ID` in each
  client's MCP server headers, or start serve with
  `--allow-missing-agent-id`. (`internal/boundarycli/revoke_test.go`,
  `internal/boundarycli/serve_identity_test.go`,
  `governance/pipeline_revocation_identity_test.go`.)

### Breaking (Go API)

- **The unused `PolicyProvider` seam is removed (#287).** Removed exported
  API: `PolicyProvider`, `PolicyUpdate`, `standalone.FilePolicyProvider`,
  `kernel.RedisPolicyProvider`, `kernel.BundleConfig.PolicyStore` /
  `PolicyKeyPrefix`, and `standalone.Bundle.PolicyRules`.
  `standalone.NewBundle(ctx, policyDir)` is now `NewBundle()`. Policies load
  from the route's policy directory; there is no provider seam.

### Changed

- **Go 1.26.11 toolchain.** CI, release builds and every module now pin Go
  1.26.11 for stdlib advisory GO-2026-6859 (`net/http`).
- **Command classifier recognizes routine shell utilities.** `cd`, `true`,
  `false`, `:`, `sleep`, `test`, `[`, `wc`, `stat`, `du`, `which`, `ps`,
  `pgrep`, `lsof`, `diff`, `cut`, `tr`, `seq`, `uptime`, `basename`,
  `dirname`, `shasum`, `sha256sum`, `md5`, plain `rg` searches and
  `sed -n <range>p` now classify as C0 instead of the C7 catch-all, and
  `mkdir` as C1. `rg` flags that run another program (`--pre`,
  `--hostname-bin`, `-z`) and every other `sed` shape stay C7.
  Secret-shaped arguments still escalate to C6.
- **A `NAME=value` prefix before a command now requires review (C7)**,
  because it can make a read-only command load or run something else
  (`LD_PRELOAD=x ls`, `RIPGREP_CONFIG_PATH=x rg p`). Before this change the
  prefix was dropped and the command's own class applied. A bare
  `NAME=value;` statement earlier on the line is inspected the same way, so
  `PATH=./bin:$PATH; ls` requires review. `LANG`, `LC_*`, `TZ`, `NO_COLOR`,
  `FORCE_COLOR`, `CI` and `COLUMNS` are exempt. Variables already set in the
  environment before the line starts are not inspected.
- **`/opt/homebrew/bin` is matched by base name**, alongside `/bin`,
  `/usr/bin`, `/usr/local/bin`, `/sbin` and `/usr/sbin`. Commands invoked by
  any other path still take the catch-all. This applies only to commands
  routed through the Command Boundary hook or CLI.

## [0.14.1] - 2026-11-05

Release notes: `docs/releases/v0.14.1.md`. This
patch fixes one defect in the offline witnessed-log verifier and changes no
enforcement behavior. Boundary decides before execution only for actions
forced through a governed Boundary route; every entry below applies only to
the offline verification of records those routed decisions produced. MCP
remains the only production adapter. Decision records remain integrity-only
evidence: hash-verifiable, not signed receipts, and Boundary does not emit
`proved` decisions.

### Fixed

- implemented: `verify-witnessed` accepts every member of the decision-record
  schema. At `v0.14.0` its record type omitted `request_id`, `check`
  (`stage`, `class`, `category`, `cause`), and the schema_version "2"
  route-context members `adapter_id`, `route_id`, `topology_profile`, and
  `execution_claim` (`upstream_called`, `executed`, `source`), so its strict
  decoder rejected a witnessed-bundle record carrying any of them and the
  bundle failed `decision_record_integrity` and `manifest:decisions.jsonl`
  offline. Every decision record from the production MCP route carries
  `request_id` (`adapters/mcp/adapter.go` sets it on every request), so this
  affected effectively every real witnessed bundle. The record type now
  mirrors `governance.DecisionRecordV1` exactly, `decision_hash` is recomputed
  over all members, and `schema_version` "1" and "2" are accepted.
- implemented: the `verify-witnessed` record decoder applies the same
  member-level ingest rules as `governance.DecodeDecisionRecord`: case-folded
  duplicate-member rejection at every depth, closed exact-case member sets for
  the record, `check`, and `execution_claim`, and trailing-data rejection.
  It remains stricter than that decoder on inputs Boundary never emits (JSON
  `null` members, missing nested required members, invalid UTF-8, non-canonical
  timestamps, malformed hashes, unknown decision modes, unpaired signature
  members); see `docs/releases/v0.14.1.md`. Most of those rules predate this
  release. Rejection classes are used by the tests; the CLI reports pass or
  fail per check.

### Tested

- tested: `verify-witnessed` pins a byte-for-byte copy of the decision-record
  conformance corpus (`verify-witnessed/testdata/verifier-vectors`) and
  `TestConformanceVectors` runs every vector against its manifest verdict.
- tested: new root-module tests fail when the pinned corpus differs from
  `tests/conformance/testdata/verifier-vectors`, when the member set,
  `omitempty` flags, or nested objects of the `verify-witnessed` record type
  differ from `governance.DecisionRecordV1`, or when its accepted
  `decision_mode` and `schema_version` values differ from the `governance`
  constants, so a record field, mode, or schema version added without a
  verifier update turns CI red.
- tested: the conformance corpus gains vectors for every `decision_mode`
  value, a signed record, and a record carrying every optional member
  (`v1_mode_classified`, `v1_mode_proved`, `v1_mode_human_approved`,
  `v1_signed_record`, `v2_all_members`); integrity-only fixtures.
- tested: `TestWitnessedBundleWithEveryRecordMember` runs a complete witnessed
  bundle holding `request_id`, `check`, route-context, and signature records
  through `verify-witnessed` and requires every check to pass; it fails on the
  `v0.14.0` verifier code.

### Docs

- docs: `docs/releases/v0.14.1.md` records the known issue in `v0.14.0`. `boundary verify-record` and the Go,
  Python, TypeScript, and Rust record verifiers are unaffected.

## [0.14.0] - 2026-11-05

Release notes: `docs/releases/v0.14.0.md`. Boundary decides before execution
only for actions forced through a governed Boundary route; every entry below
applies only to those routed actions. MCP remains the only production adapter.
Each entry is labeled implemented (behavior change, with tests), tested
(test, CI, or evidence coverage only), refactor (no behavior change), or docs.

### Added

- implemented: `boundary serve` writes a verify-record decision record for
  each routed decision, on by default; `--record-dir`, `server.record_dir`,
  `--no-records`, `server.records` (#266).
- implemented: `boundary serve --dry-run` and `security.dry_run` (#265);
  dry-run lets a would-be `deny` or `check_indeterminate` through, so it is
  not for routes where enforcement is required.
- implemented: required-check failures classified `check_indeterminate`
  (ADR-047) in the shared pipeline (#226).
- implemented: strict, identical ingest across all four decision-record
  verifiers (#228).
- implemented: **CodeExec named sandbox boundary (preview adapter gap BND-CODE-001).**
  `adapters/codeexec` gains a `Sandbox` interface with a restricted OCI
  `container` implementation (`--network none`, read-only rootfs,
  size-limited tmpfs `/tmp`, non-root UID, dropped capabilities,
  `no-new-privileges`, pids/memory/CPU limits, wall-clock timeout, optional
  read-only input mount) and an explicitly non-production `local`
  implementation that `NewSandbox` refuses under `Production: true`.
  Sandbox runtime, image, and start failures return a fail-closed deny
  envelope classified `CHECK_INDETERMINATE` per ADR-047 (the pipeline-level
  decision type is tracked under FUL-464). Runtime-gated integration tests
  cover deny-before-start, output, network isolation, filesystem isolation,
  host-path reads, pids containment, and timeout kill; they run in a new
  `codeexec-sandbox` CI job on ubuntu-latest. Adapter status stays
  `preview`; deployment bypass controls are documented in
  `docs/deployment/codeexec-bypass-evidence.md`.

### Changed

- implemented: the most restrictive matching static rule decides, so a warn
  no longer masks a deny (#264).
- implemented: CLI, CodeExec, and the Secure GitHub MCP route report the
  verdict that blocked the call (#271, #273).
- implemented: `find -exec`/`xargs` forwarding classified on the
  `command run` argv path (FUL-653, #250).

### Fixed

- implemented: release builds and CI use Go 1.26.10 for stdlib advisory
  GO-2026-6809 (`crypto/x509`); `verify-witnessed` requires Go 1.26.10.
- implemented: policy-evaluation faults and the nil-evaluator fallback return
  `check_indeterminate` (FUL-732, #252); a nil pipeline returns
  `check_indeterminate` (#272); a static rule action the pipeline would skip
  fails closed (#270).
- implemented: a warn no longer lowers an agent's trust score (#261).
- implemented: unknown rule actions rejected at load in the legacy shape
  (#263).
- implemented: Secure GitHub fallback decision record carries the check
  context (#274).
- implemented: hook classifies absolute-path commands by trusted bin dirs
  (#224, #232).
- implemented: live evidence index recomputes the transcript digest from disk
  (FUL-708, #240).
- refactor: unreachable adapter `Evaluate` error branches removed (#275).

### Tests and CI

- tested: one ADR-047 parity table for every adapter and both executors
  (#268, #269, #276).
- tested: `cli-reference-v1` bypass reference topology and CI evidence job
  (#227).
- tested: Managed Agents conformance driver, stub mode only; adapter stays
  preview (#231).
- tested: A2A mock-upstream tests (#223); test-suite cleanup (#253-#260);
  CI and dependency pins (#209, #214, #215, #220, #221, #225, #230, #233,
  #235, #236, #239).

### Documentation

- docs: audit delivery wording (#277); Claims Lock wording passes
  (#234, #237, #238, #241, #242, #243, #262); warn shown executing in the
  README diagram (#267); `docs/proofs/` reference copy (#279); links
  repointed away from repos going private (#278).

## [0.13.1] - 2026-09-02

### Fixed

- **Installer direct-release checksum verification failed on every published
  static archive.** `scripts/install-claude-code.sh` selected the `SHA256SUMS`
  entry with an unanchored fixed-string match, which also captured the
  archive's `<archive>.spdx.json` SBOM line (the archive name is a prefix of
  the SBOM name); `shasum -c` then failed on the never-downloaded SBOM and the
  installer refused to install — fail-closed, nothing written. The manifest
  entry is now selected by the complete filename field and exactly one entry
  is required: zero or duplicate exact entries still refuse to install.
  Hermetic regression tests now drive the real direct-release lane against a
  collision-shaped manifest, including the receipt and uninstall round trip.
  The Homebrew lane was unaffected.

## [0.13.0] - 2026-08-31

### Added

- `boundary hook pretooluse` (`BND-CLAIM-HOOK-001`, `delivered`): a
  binary-native Claude Code `PreToolUse` boundary that replaces the previous `jq`
  shell hook. Every tool call the hook is wired to intercept — `Bash`/`Shell`
  through Command Boundary, `Edit`/`Write`/`MultiEdit`/`NotebookEdit` through Edit
  Boundary — gets a pre-execution verdict and a canonical `DecisionRecordV1`
  persisted *before* the decision reaches Claude Code, under `BOUNDARY_HOOK_DIR`
  (default `.boundary/hook`, mode `0600` inside a `0700` directory);
  `verify-record`, `explain`, and `replay` read those records directly. `deny` is
  emitted in both the legacy `{"decision":"block"}` shape and
  `hookSpecificOutput`; `warn` and `require_approval` both surface as `ask`;
  `allow` is silent. The hook never emits `permissionDecision: "allow"` — a grant
  it has no standing to make — and that invariant is pinned by test. A decision
  the sink cannot write escalates the call instead of allowing it unrecorded, and
  escalation may only strengthen a verdict, never soften one. Routed-only: a tool
  the matcher does not list, an MCP tool, a tool a subprocess runs on its own, and
  shell use outside Claude Code are bypasses and are not governed. See
  `docs/integrations/CLAUDE_CODE_HOOK.md`.

- Compound-command decomposition in Command Boundary (`BND-CLAIM-CMD-003`,
  `delivered`): `commandboundary.ClassifyLine` splits a command line on `&&`,
  `||`, `;`, `|`, `&`, and newline, decomposes subshells, command substitution,
  and `sh -c` payloads recursively, classifies a redirect target as the write it
  is, peels wrapper prefixes, and decomposes commands in argument position
  (`find -exec`, `xargs`). The most restrictive segment sets the line's verdict,
  so a destructive tail behind a benign head is no longer classified on its
  leading command. A line the decomposer cannot model — heredocs, process
  substitution, `eval`, unbalanced quotes, nesting past `MaxLineDepth` — is
  floored at `require_approval` and never allowed, and no class claim is made
  about it. `boundary command classify` takes this path when handed one unsplit
  argument containing shell operators; `boundary command run` and `boundary shell`
  receive an already-split argv and are unchanged.

- Governance control surfaces denied on both routes (`BND-CLAIM-HOOK-002`,
  `delivered`): `.boundary/**`, `.claude/settings.json`,
  `.claude/settings.local.json`, `.claude/hooks/**`, both shipped wrapper scripts,
  and `hooks/hooks.json` classify as outside the edit envelope (`E7` deny) on the
  edit route, and a command segment that writes one of those shapes is denied on
  the command route. An agent that can rewrite its own `PreToolUse` wiring can
  turn the hook off before its next tool call, so this is closed at the classifier
  rather than left to policy. It is a set of path shapes, not an inventory of
  every way governance could be disabled: a hook wired from an unlisted path, a
  settings file outside those shapes, or a path an interpreter builds at runtime
  is not matched. Project-root canonicalization also closes the absolute-path and
  symlink-escape gaps on the edit route: a target is judged where the write
  actually lands, as far as the filesystem resolves it at check time. That is a
  point-in-time answer — a symlink swapped between the check and the write is not
  caught, and case is not folded.

- Claude Code plugin, installer, skills, and hook operator surfaces
  (`BND-CLAIM-HOOK-003`, `delivered`): a repo-root `.claude-plugin/plugin.json`
  and `hooks/hooks.json` wiring `PreToolUse` and `SessionEnd`;
  `scripts/install-claude-code.sh` (Homebrew or SHA256-verified release binary,
  `--plugin-drop` into the user's Claude Code directory, and a receipt-driven
  `--uninstall` that reverses exactly what the receipt names and leaves a
  Homebrew-managed binary to Homebrew with explicit advice); `skills/` (drill,
  report, protect, verify) plus a `README_AI.md` entry point; `boundary hook
  doctor`, which reports settings and plugin-manifest discovery, shadowing,
  dormancy, the enterprise `disableAllHooks` / `allowManagedHooksOnly` states, and
  the bypasses it knows about rather than claiming it is the only thing routing
  tool calls; and `boundary hook sessionend`, a per-session summary line that
  gates nothing and stays silent on any fault. Summaries are appended to
  `session-summaries.jsonl` beside the records they count, and carry a pointer to
  `.boundary-receipts/` — the sibling directory the `report` skill writes a
  session receipt to, because `.boundary/**` is itself a denied control surface
  and no routed tool call could write there. The pointer is a hint, not an
  assertion: nothing creates that directory or checks that anything is in it. A
  marketplace scaffold sits unpublished at
  `integrations/claude-code/marketplace/`.

### Changed

- **Behavior change — `warn` now prompts instead of passing silently.** On the
  Claude Code hook route a `warn` verdict surfaces as `permissionDecision: "ask"`
  with the warning as its reason. The previous shell hook mapped
  `allow`/`warn`/`require_approval` alike to a silent allow, so a warn produced no
  prompt.
- **Behavior change — `require_approval` now surfaces as `ask`.** Command classes
  that resolve to `require_approval` — network egress `C2`, repo mutation `C3`,
  package lifecycle `C7` — prompt rather than being waved through.
- **Behavior change — `cp .claude/settings.json backup.json` now denies.** The
  control-surface check matches a path shape anywhere in a write segment's
  arguments and does not analyze argument position, so a control surface named as
  the *source* of a write is refused too. Telling source from destination would
  need a per-command table of argument grammars, and a table that is wrong about
  one command is wrong in the permissive direction.
- **Behavior change — benign `find -exec` idioms now prompt.** A command in
  argument position is decomposed and classified on its own terms, conservatively,
  so ordinary maintenance one-liners can reach `ask` where they previously ran
  unremarked. A `find` with no `-exec` / `-execdir` / `-ok` / `-okdir` payload is
  unaffected.
- **Behavior change — the hook fail-mode default moved from open to `ask`.**
  `BOUNDARY_HOOK_FAILMODE` now defaults to `ask`: on an internal fault (event
  unparseable, nothing to classify, classifier error) Boundary declines to answer
  for the operator in either direction. `open` restores the older permissive
  posture where a fault allowed silently, `closed` denies on a fault, and a
  Boundary `deny` always blocks regardless of the setting.

### Fixed

- **Split effective-binary resolution in the shipped skills.** The
  `/boundary:drill`, `/boundary:protect`, `/boundary:report`, and
  `/boundary:verify` skills invoked bare `boundary`, resolving `PATH` even when
  `BOUNDARY_BIN` named the binary the installed hook wrapper and installer
  preflight had validated — with an older `boundary` on `PATH`, the drill
  diagnosed the wrong binary and reported the decision path unavailable while
  the real hook was deciding. Every skill invocation is now spelled
  `"${BOUNDARY_BIN:-boundary}"`, the same resolution the wrapper execs and the
  preflight validates; a set-but-broken `BOUNDARY_BIN` fails visibly instead of
  silently falling back to `PATH`. Command Boundary's preview classifier
  recognizes that exact spelling as Boundary's own CLI, so the first-run verbs
  keep their C0/C1 classes through it; recognition stays exact-form and
  case-sensitive, and unknown verbs or near-miss expansions still classify C7.

### Security

- `SlogAuditPublisher` no longer writes caller-controlled request, tool, reason,
  trace, agent, tenant, envelope, or route values in clear text. It emits
  deterministic SHA-256 digests for correlation while decision records retain
  their existing schema.
- Pin every GitHub Actions dependency to an immutable commit SHA and enforce the
  policy in CI with `scripts/assert-actions-pinned.sh`.

## [0.12.0] - 2026-08-10

### Added

- Preview stateful Secure GitHub route to the official GitHub MCP endpoint
  (`BND-CLAIM-GH-021`): `boundary mcp secure-github` governs exactly one
  configured untrusted source issue and one protected target repository and
  branch. A successful `issue_read` taints the session; a later protected
  `create_or_update_file` is denied before forwarding with a full decision
  record and an independent `blocked_before_forward` event. The route does not
  semantically classify issue prose, govern the full GitHub MCP catalog, close
  direct GitHub bypasses, or change Secure GitHub's preview status.

- Publish `fulcrum-verify-witnessed` (`verify-witnessed/`, `BND-CLAIM-WITNESS-001`,
  `delivered`): relocated from Fulcrum's private repository as a standalone,
  Apache-2.0, independently-buildable Go module with zero dependencies on
  Fulcrum private code (machine-enforced by its own `independence_test.go`).
  Checks an exported witnessed-log bundle offline — decision-record integrity,
  manifest, source-hash-to-leaf, inclusion proof, tenant binding,
  signed-tree-head signature, and witness cosignatures — against locally
  supplied Ed25519 public keys, with no Fulcrum account, credential, or
  network call. Closes the code/license gate for witnessed-log verification
  (ADR-041); does not establish that any witness is operated independently of
  Fulcrum — today's witnesses remain Fulcrum-operated, on separate
  infrastructure. See `verify-witnessed/README.md`.

- Secure GitHub bypass probe ladder (L0-L3) and a fail-closed deployment
  bypass evidence packet that records operator-owned live evidence (L1) and
  operator-attested deployment-topology denials (L2). Reaching L2 is an internal
  production-candidate gate; it does not make Secure GitHub production or prove
  deployment bypass resistance, and Secure GitHub stays preview.
  Boundary decides before execution only for actions forced through a governed Boundary route.

- Add the `proof-receipt-v0.1` sidecar: checker-validated budget and
  static-privilege invariant lines bound to a decision record by `decision_hash`.
  The sidecar is invariant evidence attached to a decision, not a `proved`
  decision mode; attaching it does not change `decision_hash`, and Boundary does
  not emit proved decisions.

- Re-point public positioning onto the evidence wedge: the proof-receipt sidecar
  is the wired witness for budget and static-privilege; trust termination is a
  circuit-transition consistency check; the Nash/price-of-anarchy correspondence
  is a machine-checked equilibrium analysis (design only, not a runtime
  certificate). Boundary does not emit `proved` decisions.

- Per-host install tutorials (#138): `docs/firewall/HOST_SETUP.md` adds short
  walkthroughs for routing Claude Desktop, Claude Code, Cursor, and VS Code
  through Boundary — where each MCP config lives (per OS), the `boundary install`
  command, confirming the live route with `boundary doctor`, reversibility via
  `boundary uninstall`, and the routed-only caveat per host. Claude Code is
  documented as the repo-local `.mcp.json` client (Boundary has no dedicated
  selector). Linked from `docs/INSTALL.md` and the Route Conformance Checklist;
  the documented per-host path rows are pinned, and their components coupled to
  `internal/firewall/discover.go`, by drift tests in `tests/docs/`.
- Windows static-only stance, made explicit and pinned (#139): `docs/INSTALL.md`
  now states that Windows ships the static (`CGO_ENABLED=0`) build **only** — a
  permanent stance, not a pending gap — because the cgo SQL classifier needs a
  C/MSYS2 toolchain the Windows release path does not carry. Routed SQL on Windows
  classifies `UNKNOWN` and is denied fail-closed (it never allows SQL a cgo build
  would deny). `tests/releasebuild/` pins it: Windows stays in the static build
  and the native-cgo release matrix gains no Windows lane.
- Release supply-chain metadata (`BND-CLAIM-DIST-002`, `delivered`): the
  tag-gated release pipeline now generates an SPDX SBOM (syft) for each static
  (`.goreleaser.yaml`) and native-cgo (`cgo-binaries` job) release archive and
  records GitHub build-provenance attestations for release artifacts — static
  archives, their SBOMs, `SHA256SUMS`, and each native-cgo archive and its
  SBOM — via SHA-pinned `actions/attest-build-provenance`
  (`.github/workflows/release.yml`, with `id-token`/`attestations` OIDC
  permissions). Verify with `gh attestation verify`. This is distribution
  provenance, distinct from runtime decision-record signing (Boundary does not
  sign decision records by default; see `docs/PROOF_BOUNDARY.md`, #134). Static
  v0.12.0 exercised the tagged pipeline: all ten SBOMs parse and pass structural
  checks, and attestations verify for the configured static archives and SBOMs,
  `SHA256SUMS`, and native-cgo archives and SBOMs. The workflow does not create
  an attestation for `SHA256SUMS-cgo`. Docs: `docs/SUPPLY_CHAIN.md`; wiring
  pinned by `tests/supplychain/`.

- Kernel escalation await mode: a new `governance/kernel.AwaitingEscalationHandler`
  publishes the existing frozen escalate envelope (`{"request": …, "reason": …}`
  on `fulcrum.foundry.escalate`), then blocks for a bounded window (default
  120s via `BundleConfig.EscalateAwaitTimeout`; negative values are a
  `NewBundle` error) awaiting a resolution message on
  `fulcrum.foundry.escalate.resolved`, with the waiter registered under
  `request_id` before the publish. Resolutions map `approved` → allow and
  `denied` → deny (both `human_approved`); a resolver-side `expired`
  resolution, a local timeout, and every fault (publish/subscribe error,
  duplicate in-flight `request_id`, cancelled context) deny fail-closed as
  `deterministic`, faults with the reason prefix
  `escalation fault (fail-closed):`. The handler asserts no trust
  (`TrustScore: 0`, empty `TrustState`; trust fields stay pipeline-owned).
  Await mode is selected in `kernel.NewBundle` when the new bare
  `BundleConfig.Subscriber` seam is set (Boundary ships no NATS
  implementation in-repo); without it the routing-mode
  `NATSEscalationHandler` is built exactly as before. Also new:
  `BundleConfig.EscalateResolvedSubject` and an additive `Bundle.Close()`
  that releases the resolution subscription. The resolved-message wire
  contract and deployment notes are documented in `docs/INTEGRATION.md`.
  This is not a wired human-in-the-loop capability until the fulcrum-io resolver half lands and a resolver is deployed consuming the escalate subject — absent one, awaited escalations deny at the window; routed paths only.
- Pipeline escalation seam: optional `PipelineConfig.Escalation` is invoked
  for Stage-4 `ActionEscalate` decisions and its resolved verdict
  (`Action`/`Reason`/`DecisionMode`) is adopted; nil — the default, and
  always nil on the standalone path — preserves the relabel-and-return
  behavior byte-for-byte. A handler error, a nil decision, or a returned
  action outside `allow`/`deny`/`warn`/`escalate`/`require_approval` denies
  fail-closed with the `escalation fault (fail-closed):` reason prefix.
  Dry-run does not block on the await: the decision keeps the relabel path
  and the reason notes that the await was skipped.

### Changed

- Migrate the release configuration from GoReleaser's deprecated `dockers` /
  `docker_manifests` and `brews` pipes to `dockers_v2` and `homebrew_casks`.
  The install command and static-build capability boundary are unchanged. The
  existing tap formula must be migrated to the cask before the first v0.12.0
  tag publish; candidate preparation does not mutate the tap or publish an
  artifact.

### Security

- Bring the nested `adapters/grpc` module under the CI `security scan` job. Both
  scanners ran from the repo root only, and a root `./...` does not reach a
  separate Go module, so the gRPC adapter module shipped unscanned by the gate —
  `go list ./...` from the root returns zero packages under `adapters/grpc`. The
  job now runs `gosec` and `govulncheck` once per module as four separately named
  blocking steps, so a red names its scanner and its module, and the root `gosec`
  step gains the `GOTOOLCHAIN` pin the other steps already carried. Landing with
  it: `golang.org/x/net` moves from v0.55.0 to v0.57.0 in that module
  (GO-2026-5942, fixed in v0.56.0), which drops the finding out of the module
  graph. This closes a gap in what the gate *scans*; it is not a statement about
  vulnerabilities the scanners do not model.

- Clear the two `govulncheck` findings on the root module: `golang.org/x/text`
  moves from v0.31.0 to v0.40.0 (GO-2026-5970, infinite loop on invalid input,
  fixed in v0.39.0) and the Go toolchain floor moves from `go1.26.4` to
  `go1.26.5` for the patched `crypto/tls` (GO-2026-5856, Encrypted Client Hello
  privacy leak). The CI `security scan` job pinned `GOTOOLCHAIN=go1.26.4`, so
  the toolchain floor is raised in `.github/workflows/ci.yml` and
  `.github/workflows/release.yml` alongside the `go.mod` directive — released
  binaries are built on the patched standard library. `adapters/grpc` inherits
  x/text v0.40.0 through the root-module replace and its toolchain floor moves
  with the root. This clears the two findings the scanner reports; it is not a
  statement about vulnerabilities the scanner does not model.

## [0.11.0] - 2026-06-11

### Added

- `boundary completion bash|zsh|fish`: static shell completion scripts for the
  top-level and compound commands, generated from the binary's own command
  table. Static by design — regenerate after upgrades.
- Native Go fuzz targets for the three byte-level parse/hash surfaces:
  `FuzzDecisionRecordRoundTrip` (decision-hash canonicalization stability,
  seeded with the conformance vectors), `FuzzPolicyParse` (static-policy YAML
  load), and `FuzzSQLClassifier` (Postgres AST classifier fail-safe). Seeds
  run on every `go test ./...`; a separate CI `fuzz` job runs the mutation
  engine for 60s per target.
- Hermetic serve-boot integration test (`tests/serve_boot/`) asserting the
  governed deny (JSON-RPC `-32001`) before upstream on a real binary boot,
  and RESP codec unit tests for the kernel trust path's hand-rolled Redis
  protocol (`governance/trust_redis_codec_test.go`), covering encode/decode
  edges, partial-read boundaries, and malformed-input error paths.
- `docs/ADAPTER_PRODUCTION_BAR.md`: contributor-facing guide explaining the
  mechanical bar (lifecycle steps, bypass evidence delegation, fail-closed
  transports, on-disk test evidence) and the process for advancing an adapter
  from `preview` to `production`, with a worked `mcp`-vs-`webhook` example.
- Standalone TypeScript (`verifiers/typescript/`) and Rust (`verifiers/rust/`)
  decision-record verifiers, each recomputing `decision_hash` via a stock
  RFC 8785 / JCS implementation (`canonicalize` npm package; `serde_jcs`
  crate) and pinned to the Go implementation by the shared conformance-vector
  corpus, enforced in CI. Records now verify in Go, Python, TypeScript, or
  Rust; the verifiers check integrity only, not authenticity.
- Optional Ed25519 signing of decision records (off by default) via
  `PipelineConfig.ReceiptSigner` and `boundary serve --receipt-seed FILE`
  (the 64-hex seed in FILE), with `boundary verify-record --verify-signature
  --public-key <hex|file>` to check the signature over the recomputed
  `decision_hash`, failing closed on mismatch or missing signature. `serve`
  startup also fails closed (exit 1, error on stderr, before the listener
  opens) on a missing, short, or non-hex seed, so Boundary never serves
  unsigned when signing was requested. Signing never changes `decision_hash`;
  a signature attests who signed the record, not the verdict or execution, and
  key custody is the operator's; the Python/TypeScript/Rust verifiers remain
  integrity-only and do not check signatures. `mcp proxy` / install-time
  enablement is not yet wired (#143). See `docs/SIGNING.md` for setup and the
  key-custody caveat.

## [0.10.1] - 2026-06-11

### Fixed

- The v0.10.0 release-pipeline run failed before publishing any assets:
  goreleaser refused the runner's dirty git state because the evidence bundle
  is staged in an untracked `.release-extras/` directory. That directory is
  now gitignored, and the pipeline fails fast with a clear error when the
  Homebrew tap token secret is empty instead of failing after the full build.
  `v0.10.0` remains a valid source-install tag (it has no release assets);
  `v0.10.1` is content-identical plus this fix and is the first release
  published with prebuilt binaries.

## [0.10.0] - 2026-06-11

### Added

- Prebuilt distribution: a tag-gated release pipeline builds static
  (`CGO_ENABLED=0`) archives for macOS and Linux with checksums, publishes a
  container image, and pushes a Homebrew formula to
  `fulcrum-governance/homebrew-tap`. v0.10.0 is the first release published
  through it; releases up to and including v0.9.0 shipped source-only.
- Static `CGO_ENABLED=0` builds are now supported. Without cgo the Postgres AST
  classifier is unavailable: every routed SQL statement classifies as `UNKNOWN`
  and is denied fail-closed, so the static build never allows SQL the cgo build
  would deny. The `_cgo` release archives carry the full classifier.
- A standalone Python decision-record verifier under `verifiers/python/`
  recomputes `decision_hash` with the stock `rfc8785` package. Committed
  conformance vectors under `tests/conformance/` pin the Go and Python
  implementations to the same canonical bytes, enforced by a CI job.
- `boundary demo tamper-evidence`: a fixture-only forge-the-receipt demo —
  mutate a recorded verdict and watch `boundary verify-record` refuse it.
  Demos gained TTY color and a guided firewall narrative.
- A Claude Code `PreToolUse` hook integration routes hook-delivered tool calls
  through `boundary command classify` before execution. Routed-only: the hook
  governs only the calls Claude Code sends through it.
- CLI: `--version`/`-v` aliases; `boundary help <topic...>` routes to the leaf
  command's help (compound topics included); rich structured help on `init`,
  `lock`, `verify-lock`, `redteam`, `serve`, `verify`, `verify-record`,
  `audit`, and `trust`; `--json` on `verify` (`boundary.verify.v1`) and
  `verify-record` (`boundary.verify_record.v1`) with unchanged exit codes.
- `boundary doctor` now includes first-run environment diagnostics for the Go
  toolchain, cgo / C-toolchain readiness, and `go install` PATH resolution.
- `boundary doctor --report` emits a redacted JSON report for support threads.
  It removes the local `project_root` while preserving diagnostic statuses,
  routed-surface caveats, and the local-only/no-network/no-mutation flags.
- Docs: a skeptic's FAQ; a "Where Boundary Fits" category comparison; a
  standards and incident mapping; a "Govern Your MCP Server" guide; a "How we
  keep ourselves honest" page; and a CLI reference command map covering all 28
  top-level commands with new `mcp proxy`, `serve`, `audit`, and `trust`
  sections.

### Changed

- Decision-record canonicalization now follows RFC 8785 (JSON Canonicalization
  Scheme) instead of Go's default `encoding/json` output. The canonical
  preimage behind every stable hash — `decision_hash`, `request_hash`, the raw
  request-hash counterpart, and `policy_bundle_hash` — is now produced with
  lexicographic (UTF-16 code unit) key ordering, literal `<`, `>`, and `&` (no
  HTML escaping), and ECMAScript shortest-round-trip number formatting. This is
  a **pre-1.0 format change**: it recomputes decision hashes, so a record
  emitted by an older build no longer verifies under this build, and the
  committed `docs/examples/decision-record*.example.json` fixtures were
  regenerated to the new hashes. The on-the-wire record shape (field set and
  types) is unchanged. The benefit is reproducibility: an independent, stock
  RFC 8785 / JCS implementation can now recompute a record's `decision_hash`
  from the record bytes, and a standalone Python verifier ships under
  `verifiers/python/`.
- The README first-run and install paths now lead with prebuilt binaries and
  the record-trust loop; `docs/INSTALL.md` documents the static-vs-cgo choice.
- The gateway now bounds inbound HTTP request bodies and sets server
  read/write timeouts.
- Policy-evaluator faults are surfaced instead of silently swallowed, with
  opt-in fail-closed routing per transport; malformed static-policy match
  blocks now fail closed.
- The Go toolchain floor is `go1.26.4` for the patched standard library.
- The public-language lint now scans `docs-site/` recursively (Go's
  `filepath.Glob` has no `**`) plus the Command Boundary, Edit Boundary, and
  release-notes doc trees.

### Fixed

- `boundary help` with a compound topic (for example `help policy generate`)
  reaches the leaf command's help instead of stopping at the parent
  dispatcher.
- The CLI reference no longer claims `trust reset` accepts Redis backend
  flags; reset operates on the in-process standalone backend only.

## [0.9.0] - 2026-06-02

First release to include the Phase 1 policy-as-code testing lane. `v0.9.0`
preserves the Phase 0A record-trust loop from `v0.8.0` and adds `boundary test`
as the developer-facing CI lever: local policy fixtures, expected verdicts, and
non-zero exits on drift. It adds no new governed action surface, no new
transport adapter, and no production upgrade for preview surfaces.

### Added

- `boundary test`: a local, fixture-only policy-as-code runner over operator
  YAML policy bundles. Cases assert `allow`, `deny`, `warn`,
  `require_approval`, `escalate`, or expected `parse_rejection`; text and JSON
  output both report credentials/network/live-mutation as false.
  (Claim `BND-CLAIM-TEST-001`.)
- `docs/POLICY_TESTING.md` and the docs-site policy-testing stub: canonical
  operator guidance for committed policy-test corpora and CI usage.
- Release-check coverage for the committed `tests/fixtures/policy-test/cases`
  corpus, keeping the feature inside the standard release gate.
- `docs/releases/v0.9.0.md`: public release notes for the record-trust plus
  policy-testing release.

### Changed

- Public install and GitHub Action examples now target `@v0.9.0`.
- `CITATION.cff` set to `0.9.0`.
- Roadmap and CLI availability language now mark `boundary test` as included in
  `v0.9.0` while preserving the caveat that it proves local policy verdicts for
  routed fixtures only, not production route enforcement or bypass resistance.
- Decision-record documentation now distinguishes the single-record
  `decision record path:` artifact from the multi-record `decision record log:`
  JSONL stream.

## [0.8.0] - 2026-06-01

First release to include the Phase 0A "Trust the Record" lane: route-context
decision records (`DecisionRecordV2`), `boundary explain`, `boundary replay`, and
uniform record-location output. These add no new governed action surface and
upgrade no preview surface to production. MCP remains the only production route;
Command Boundary, Edit Boundary, and Secure GitHub remain preview.

### Added

- `DecisionRecordV2` route-context: additive `schema_version "2"` records carrying
  `adapter_id`, `route_id`, `topology_profile`, and `execution_claim`.
  `schema_version "1"` records stay valid and byte-compatible; the route-context
  fields are content covered by `decision_hash` (so tampering is detected).
  `topology_profile` is asserted, not attested; `execution_claim` is an adapter
  self-report and is not independently corroborated by the hashed record.
  (`governance/receipt_schema.go`; claim `BND-CLAIM-REC-001`.)
- `boundary explain <record>`: read-only rendering of a decision record
  (`schema_version "1"` or `"2"`) — verdict, reason, decision mode, matched rule,
  route context, and what each of the three hashes covers — with a stable
  `--format json` (`boundary.explain.v1`). It renders only; it does not re-verify
  hashes or prove the verdict was correct or enforced.
  (Claim `BND-CLAIM-EXPLAIN-001`.)
- `boundary replay <record> --request <file> --policies <dir>`: local,
  fixture-safe re-evaluation that recomputes `request_hash` and
  `policy_bundle_hash`, re-runs the recorded request through the same pipeline,
  and compares the decision-defining fields (`action`, `reason`, `decision_mode`,
  `matched_rule`, `policy_file`), failing closed on any mismatch. It reproduces
  the decision, not enforcement and not the absence of upstream side effects; it
  is routed-only. (Claim `BND-CLAIM-REPLAY-001`.)
- `boundary verify-record` now accepts `schema_version` of `"1"` or `"2"` and
  recomputes `decision_hash` per the record's own version (it previously rejected
  anything other than `"1"`).
- `docs/TROUBLESHOOTING.md`: a first-run troubleshooting guide covering the Go
  1.25+ and C-toolchain (cgo) requirements, `PATH` issues after `go install`,
  the failure modes of each first-run command, and how to read
  `boundary doctor --json`. It documents that a clean checkout reports `doctor`
  surfaces as `warn` and `evidence verify` as `parsed_records: 0` — both are
  the expected first-run states, not errors.
- `docs/ROUTE_CONFORMANCE_CHECKLIST.md`: a documented (not code) per-route
  checklist for the ten governance lifecycle steps and the
  experimental/preview/production maturity criteria, derived from the readiness
  matrix, with a caveat table distinguishing a governed route from a globally
  controlled system. It does not prove a deployment removed every bypass path.
- `docs/examples/`: committed, fixture-safe example artifacts — a
  `DecisionRecordV1` object and an evidence-bundle manifest excerpt — with a
  walkthrough showing bare `boundary verify-record` self-verification and why
  the optional cross-check flags do not match the fixture records.
- `docs-site` reference stubs for Route Conformance and Troubleshooting,
  registered in the published docs navigation and pointing at the canonical
  in-repo files.

### Changed

- README, `docs/CLI_REFERENCE.md`, and `docs/TROUBLESHOOTING.md` now share one
  canonical first-run command sequence (install, `selftest`, `doctor --json`,
  the two proof-lane demos, `evidence bundle`/`verify`, `verify-record`).
- Tightened the decision-record, receipt, evidence-bundle, and evidence-verify
  docs to state plainly that `upstream_called=false` / `executed=false` are
  adapter self-reports of their own control flow, are not fields of the hashed
  record, and are not independently corroborated by it; Boundary does not emit
  `proved` decisions.
- Uniform record-location output across the record-emitting commands (`demo`,
  `redteam`, `evidence`): a single stable record-path/`record_id` line and uniform
  `--out` semantics, so the find → verify → explain → replay loop is copy-paste.
  Wired into the `docs/examples/` walkthrough.
- Public install and GitHub Action examples now target `@v0.8.0`.
- `CITATION.cff` set to `0.8.0`.

## [0.7.0] - 2026-05-30

First open-source launch release. Launch-prep hardening over the v0.6.x utility
train; no preview surface is upgraded to production.

### Added

- A second user-facing proof lane: `boundary demo command-secret-exfil` denies a
  routed `curl -d @.env …` secret exfiltration before execution (`executed=false`,
  `class=C6`) with a decision record, alongside Lane 1 `boundary demo
  github-lethal-trifecta` (MCP). `boundary redteam --pack command-secret-exfil`
  remains the underlying fixture/evidence path.
- `docs/BOUNDARY_SPEC.md` as the authoritative in-repo launch spec and
  language-control document.
- `docs/TESTING.md` and a pull-request template documenting the test posture and
  no-`testing.Short()` full-suite convention.

### Changed

- README and public copy lead with the routed-agent-tools top-line ("the action
  boundary for routed agent tools") and the two-lane proof spine, replacing the
  narrower MCP-native framing as the identity.
- Public install and GitHub Action examples now target `@v0.7.0` for the launch
  release.
- Widened the public-surface guard (`scripts/assert-no-internal-public-artifacts`)
  to enumerate every tracked text file, so internal planning/session artifacts
  cannot re-accrete in any tracked path.
- Tightened claim and version precision across the docs, including
  `CITATION.cff` (now `0.7.0`), and reorganized internal release-truth docs under
  `docs/internal/`.

### Fixed

- Fixed the CGO/Docker build: the `Dockerfile` now builds with `CGO_ENABLED=1`
  and a C toolchain so the cgo-linked Postgres SQL classifier
  (`pganalyze/pg_query_go`) compiles, and the README documents the C-toolchain
  prerequisite.

## [0.6.1] - 2026-05-28

### Added

- `boundary version` text and JSON output for local release metadata, module
  path, Go runtime, and build-info fallback.
- `boundary demo action-boundary` fixture-only demo spanning MCP / Secure
  GitHub, Command Boundary, and Edit Boundary without credentials, network
  calls, or live mutation.
- Refitted `boundary doctor` local diagnostics for MCP, Command Boundary, and
  Edit Boundary routed-surface readiness and bypass caveats.
- `boundary evidence bundle` and `boundary evidence verify` for local evidence
  manifests, SHA-256 artifact hashes, fixture-safe utility outputs, and bundle
  integrity checks.

### Changed

- `make release-check` now covers the v0.6.x utility train: version, action
  boundary demo, doctor JSON, evidence bundle, and evidence verify.
- Public install and GitHub Action examples now target `@v0.6.1` for
  repeatable utility-train installs.

## [0.6.0] - 2026-05-28

### Added

- Filesystem/Edit Boundary preview with `boundary edit inspect`,
  `boundary edit apply`, edit decision records, and fixture-only edit redteam
  packs for selected file-mutation risk paths.

### Changed

- Public install and GitHub Action examples now target `@v0.6.0` for
  repeatable Edit Boundary preview installs.

## [0.5.0] - 2026-05-28

### Added

- Secure GitHub live conformance preview harness with GitHub App auth,
  sanitized read evidence, denied write-after-taint no-mutation proof, and
  `boundary secure github conformance` commands.

### Changed

- Public install and GitHub Action examples now target `@v0.5.0` for
  repeatable Secure GitHub live conformance preview installs.

## [0.4.0] - 2026-05-27

### Added

- Command Boundary preview with `boundary command classify`, `boundary command run`, project-local shims, `boundary shell`, command decision records, and fixture-only command redteam packs.

### Changed

- Public install and GitHub Action examples now target `@v0.4.0` for repeatable Command Boundary preview installs.

## [0.3.0] - 2026-05-27

### Added

- MCP Firewall `boundary init` and `boundary inventory` commands with read-only config discovery, capability classification, and JSON, Markdown, and SARIF reports.
- MCP Firewall `boundary graph` and `boundary policy generate` commands with inventory-derived risk paths and verifiable starter policy templates.
- MCP Firewall `boundary install`, `boundary uninstall`, `boundary lock`, and `boundary verify-lock` commands with dry-run support, byte-for-byte backup restore, install receipts, and descriptor drift checks.
- MCP Firewall `boundary redteam` command with fixture-only GitHub lethal-trifecta deny proof, decision-record output, and reserved attack-pack stubs.
- `boundary selftest` no-credential local release smoke test covering inventory, risk graph, starter policies, descriptor drift, GitHub lethal-trifecta redteam, Secure GitHub fail-closed live mode, and decision-record emission.
- `boundary demo github-lethal-trifecta` fixture command with text, JSON, Markdown, report output, and optional local dashboard artifacts for the Secure GitHub write-after-taint denial path.
- MCP Firewall `boundary inventory --format ndjson` record stream with a versioned JSON schema for tool-ingestible discovery output.
- MCP Firewall `boundary inventory ingest` command for Boundary, generic, and external MCP inventory NDJSON mapping.
- MCP Firewall GitHub Action for repo-local MCP config audits with Markdown summaries and optional SARIF output.
- MkDocs Material docs-site skeleton with GitHub Pages workflow and strict docs build target.
- CLI reference, stable example output files, and intentional help text for first-run, firewall, demo, Secure GitHub, inventory ingest, install/uninstall, dashboard, and release verification commands.
- Repository presentation guidance with description, topics, badge policy, social preview source, and static walkthrough asset plan.
- Final no-vendor repository presentation reconciliation, including README
  install copy alignment to `@main` until a post-rename release tag exists.
- Install and release workflow polish with `make selftest`, `make demo-github`, `make release-check`, and `docs/INSTALL.md`.
- Final public release truth report covering README first-run status, claims, feature status, adapter/profile maturity, install status, external inventory ingest, and forbidden release language.
- MCP Firewall `boundary dashboard` command with local-only text, JSON, HTML, and loopback server views over inventory, risk paths, policies, install receipts, descriptor locks, and local decision-record files.
- Secure GitHub MCP preview profile with fixture setup/serve commands, taint tracking, one-repo-per-session policy, W1/W2 write-after-taint denial before upstream, and decision-record output.
- Added fixture-safe demo/docs for the GitHub write-after-taint path.
- Firewall + Secure GitHub release truth reconciliation report tying claims, readiness, launch docs, and demo copy to current evidence.
- Secure MCP contract, server template, tool taxonomy, and profile docs for claim-safe governed MCP profile development.
- Fulcrum Boundary language system docs, lexicon, copy rules, product primitives, and a public-language lint gate for controlled overclaim phrases.
- Boundary claims ledger with a machine-readable release truth gate.
- Adapter readiness declarations and reusable lifecycle conformance tests.
- Release truth reconciliation report tying claims, adapter maturity, changelog, README, and launch truth freeze to current repo evidence.
- Adapter readiness matrix and release checklist linking claims and readiness gates.
- Production MCP JSON-RPC proxy path with governed forwarding, response metadata, tools/list filtering, batch handling, and lifecycle tests.
- Preview Managed Agents adapter with policy-driven tool confirmations, per-thread budget and trust tracking, and credential-bound bypass evidence docs.
- Preview A2A governed lifecycle adapter with protocol snapshot, denial shaping, governed forwarding, response inspection, governance metadata, and fail-closed handling for malformed or unsupported mandatory fields.
- Preview CLI governed command execution lifecycle with deny-before-execute behavior, `os/exec` forwarding, decision records, metadata, and direct-shell bypass limitation coverage.
- Preview CodeExec governed execution lifecycle with policy-gated forwarding, explicit execution-boundary metadata, sandbox-policy denials, output inspection, and direct-execution bypass limitation coverage.
- Preview gRPC unary lifecycle with governance response trailers, best-effort response inspection, fail-closed interceptor behavior, and explicit streaming limitations.
- Preview Webhook mode split between post-execution informational audit and pre-execution approval, with execution-mode deny-before-forwarding coverage.
- Policy schema v1 validation, richer PolicyEval request projection, and a Postgres AST guard with a 30+ case evasion corpus.
- Standalone trust integration with adaptive termination, trust transition audit events, and `boundary trust show`.
- Standalone and kernel integration contracts with runtime config validation and proof-correspondence documentation.

### Changed

- README now leads with a one-minute selftest/demo path, Mermaid diagrams,
  demo success signals, docs navigation, and release verification commands.
- Raised the root module and CI baseline to Go 1.25 to consume patched dependency releases.
- Reordered README first-run copy around install, five-minute demo, claim boundaries, MCP Firewall, and Secure GitHub preview language.
- Renamed repo and module path from `boundary` to `fulcrum-boundary` for naming consistency across the Fulcrum repo family.
- README transport adapter documentation now separates adapter maturity.

### Fixed

- Resolved active Dependabot alerts by upgrading `github.com/jackc/pgx/v5` to `v5.9.2` and removing the stale indirect `golang.org/x/crypto` dependency from the root module graph.

## [0.2.0] - 2026-05-26

### Added

- `boundary` CLI with `serve`, `demo`, `verify`, `doctor`, and `audit` subcommands.
- MCP Safety Gateway Docker demo with network topology that removes the direct path to the MCP server.
- YAML policy loading from configuration files.
- Structured decision records with `matched_rule`, `policy_file`, and `gateway_version` fields.
- Six transport adapters: MCP, CLI, CodeExec, gRPC, Webhook, and A2A (experimental).
- HTTP middleware for custom integrations.
- Release-surface documentation: `docs/DECISION_RECORDS.md`, `docs/LIMITATIONS.md`, `docs/BOUNDARY_CONDITIONS.md`, `docs/THREAT_MODEL.md`, and `docs/LAUNCH_TRUTH_FREEZE.md`.
- `DecisionMode` type with epistemic labels attached to every `GovernanceDecision` and `AuditEvent`.
- `ParseError` typed error for uniform adapter failure semantics across MCP, CLI, and code-execution transports.
- Dry-run test coverage for deny-to-allow rewrite and audit emission paths.
- Transport fail-mode matrix at `docs/security/FAIL_MODE_MATRIX.md`.

### Changed

- Renamed the OSS project and module path to Fulcrum Boundary at `github.com/fulcrum-governance/fulcrum-boundary`.
- Extracted `PolicyEvaluator` as a named interface with explicit error-path tests.
- Aligned public docs around the pre-execution action-boundary framing.
- Added README cross-links, `CITATION.cff`, and `CODE_OF_CONDUCT.md` for the Fulcrum public-surface standard.

### Fixed

- Security-critical transports now fail closed when policy evaluation errors.
- Post-v0.1.0 hardening fixes surfaced by external code review.

## [0.1.0] - 2026-04-15

Initial public release of the project now known as Fulcrum Boundary.

### Added

- Protocol-agnostic pre-execution enforcement for AI agent tool calls.
- Four-stage governance pipeline: trust, static policy, domain interceptor, and portable policy evaluator.
- Initial transport adapters for MCP, CLI, and code execution.
- Apache 2.0 license.

---

[Unreleased]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.15.0...HEAD
[0.15.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.14.1...v0.15.0
[0.14.1]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.13.1...v0.14.0
[0.13.1]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.10.1...v0.11.0
[0.10.1]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/releases/tag/v0.1.0
