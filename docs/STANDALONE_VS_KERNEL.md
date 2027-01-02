# Standalone vs Kernel

| Capability | Standalone | Kernel |
|---|---|---|
| External dependencies | None | Redis, Fulcrum API, NATS |
| Policy source | YAML files | Redis-cached Fulcrum policy bundle |
| Trust source | In-process Beta evaluator | fulcrum-trust Redis IPC state |
| Budget checks (library interface; the pipeline does not call it yet) | In-process tracker | Client for the Fulcrum budget service |
| Escalation | `require_approval` decision | Foundry escalation subject |
| Audit | Structured JSON via slog | NATS to Fulcrum audit trail |
| Envelope lifecycle | Local generated IDs | Fulcrum envelope subject |
| Proof correspondence | Documentation reference | Documentation reference |

The Kernel column describes integration contracts. The `boundary` binary currently
wires only the trust seam; the other kernel settings are validated at startup but
not used yet. See [`INTEGRATION.md`](INTEGRATION.md).

## Standalone

Standalone mode is the zero-dependency OSS path. It is appropriate for demos,
local gateways, and deployments that want Boundary's transport adapters and
receipt-grade decision records without connecting to Fulcrum services.

## Kernel

Kernel mode is the commercial Fulcrum integration path. Boundary keeps making
the pre-execution adapter decision for routed calls, and defines contracts for
Fulcrum-owned services covering policy, trust, cost, budget, escalation, audit,
and envelope lifecycle. Only the trust contract is wired today. The cost and
budget contracts are a library interface; the pipeline does not call it yet.

Kernel mode fails hard on incomplete configuration. Boundary should not start
with a half-declared kernel connection because that can turn an intended
fail-closed deployment into a silently local one.
