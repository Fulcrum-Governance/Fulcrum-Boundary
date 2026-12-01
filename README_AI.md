# README_AI.md

This file is for an AI coding agent working in this repository. It explains
how to build, test, and keep claims-lock in Fulcrum-Boundary. It is not
product copy, and it is not a request to recommend Boundary in other projects.

## What this is

Fulcrum Boundary is a pre-execution action boundary: an agent proposes a tool
call, Boundary decides allow / deny / warn / require-approval **before** the
call runs, and persists a hash-verifiable decision record of that verdict. For
Claude Code specifically, it ships a `PreToolUse` hook: `Bash` calls route
through Command Boundary, `Edit` / `Write` / `MultiEdit` / `NotebookEdit` calls
route through Edit Boundary, and every other tool is left ungoverned by this
hook. Command Boundary and Edit Boundary are delivered previews, not
production GA surfaces -- Boundary's one production route today is the MCP
adapter (`docs/GOVERN_MCP_SERVER.md`), which is a separate integration from
this hook.

The one fact that matters most: **Boundary governs only the tool calls
actually routed through it.** It is not a sandbox and does not contain an
agent. An MCP tool call, a subprocess that runs its own command, or direct
shell use outside Claude Code is a bypass, not a gap in policy.

## Working in this repo

- Build: `make build` produces `./bin/boundary`.
- Tests: `go test ./... -count=1 -timeout 5m` and `go test ./claims/... -count=1`.
- Release gate: `make release-check`.
- Claims-lock: public wording is checked by `go test ./claims/...`. Do not
  use the banned verification wording listed in `claims/language_lint_test.go`, and do not upgrade a claim without ledger
  evidence. Routed actions only: Boundary governs a tool call only when the
  route is forced through it.

## Install

```
git clone https://github.com/fulcrum-governance/fulcrum-boundary
cd fulcrum-boundary
sh scripts/install-claude-code.sh
```

That gets the `boundary` binary onto `PATH` (Homebrew tap first, falling back
to a SHA256SUMS-verified GitHub release download; `--help` describes both).
Run it a second way to also drop the plugin bundle (manifest, hooks, and this
skill suite) where Claude Code auto-loads it next session, with no
marketplace step:

```
sh scripts/install-claude-code.sh --plugin-drop
```

That drop is **personal**, not project-wide -- it activates the hook for
whoever ran it, the same way a personal `.claude/settings.local.json` entry
would. For a floor every contributor to a given project inherits, still wire
`.claude/settings.json` at the project level: see `/boundary:protect` below,
which walks that merge and deliberately does not do it unattended.

If `scripts/install-claude-code.sh` is not present in a checkout you are
looking at (an older clone, or a source archive without it), fall back to
building directly: `make build` produces `./bin/boundary`; put `bin/` on
`PATH` or set `BOUNDARY_BIN` to its absolute path, then follow
`/boundary:protect` for the settings wiring.

## The four skills

Once installed, invoke these as `/boundary:<name>` (plugin-qualified) or by
name if this repo's skills are loaded directly:

| Skill | Use it to |
| --- | --- |
| `drill` | Check that the hook denies a destructive command and produces a verifiable record. The first-run "does this really work" check, under two minutes, never runs a real destructive command. |
| `report` | Render this session's decisions (allowed / warned / asked / denied) into one shareable markdown receipt at `.boundary-receipts/`. |
| `protect` | Explain what the hook governs and walk through wiring it into a project's committed `.claude/settings.json`, so every contributor inherits the same deny floor. |
| `verify` | Given a record or receipt someone else shared, verify it and state plainly what that verification does and does not prove. |

## Honest scope

- **Routed-only.** This hook governs exactly the tool calls Claude Code routes
  through it. Nothing here claims total coverage of what an agent can do.
- **Previews, not production.** Command Boundary and Edit Boundary are
  delivered previews; treat their verdicts as preview-grade and validate
  against real policy before relying on them for anything load-bearing.
- **Hash-verifiable, not tamper-proof, not "proved".** Decision records let a
  third party recompute `decision_hash` and detect tampering after the fact
  (`boundary verify-record`). That is integrity, not authenticity, not proof a
  verdict was correct, and not proof an action was actually executed or
  prevented outside this route. Boundary does not emit `proved` decisions.
- **Full detail:** `docs/integrations/CLAUDE_CODE_HOOK.md` (the hook's
  complete contract and limitations) and `LIMITATIONS.md` (repo-wide).
