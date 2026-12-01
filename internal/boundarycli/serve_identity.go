package boundarycli

import "errors"

var errRequireAndAllowMissingAgentID = errors.New("--require-agent-id and --allow-missing-agent-id cannot both be set")

// allowMissingAgentIDWarning is printed to stderr when the operator turns off
// the default agent-ID requirement. The header is still not authenticated.
const allowMissingAgentIDWarning = "WARNING: boundary serve: --allow-missing-agent-id is set. Requests that omit X-Governance-Agent-ID are not rejected at the identity check. If the loaded policy bundle contains a revoked: rule, a missing agent ID still returns check_indeterminate and is not forwarded. The header is not authenticated."
