package governance

import (
	"context"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/fulcrum-governance/fulcrum-boundary/policyeval"
)

// NonEnforcingTransport declares a single transport as a non-enforcing
// surface — ADR-047's can_deny=false. On a required-check failure it records
// the would-have-blocked CHECK_INDETERMINATE context and continues instead of
// blocking. It is the ONLY way a transport may continue after a check
// failure, and it is deliberately heavyweight: opting out of enforcement must
// be an explicit, reasoned operator choice, never the side effect of an
// incomplete enforcing list or an unknown transport name.
//
// Surfaces that legitimately cannot deny (e.g. an informational-mode webhook
// sink that observes traffic it did not originate) are the intended entries.
type NonEnforcingTransport struct {
	// Transport is the transport declared non-enforcing. Required:
	// PipelineConfig.Validate rejects an entry that names no transport.
	Transport TransportType
	// Reason is the operator's recorded justification for the can_deny=false
	// posture (e.g. "informational webhook sink; cannot block upstream").
	// Required: a non-enforcing declaration with no recorded reason fails
	// configuration validation. It travels into the warning log emitted when
	// a would-have-blocked failure is recorded on this transport.
	Reason string
}

// PipelineConfig holds configuration for the governance pipeline.
type PipelineConfig struct {
	// StaticPolicies are simple allow/deny rules evaluated before the full engine.
	StaticPolicies []StaticPolicyRule

	// GatewayVersion is copied into decisions and audit records so operators
	// can tie runtime verdicts to the released boundary build.
	GatewayVersion string

	// PolicyBundleHash is copied into receipt-grade decision records.
	PolicyBundleHash string

	// PolicyDir, when set, makes StaticPolicies live (FUL-771). Before every
	// evaluation the pipeline re-hashes the directory; when the hash differs
	// from the active bundle it reloads, so a policy change (including a
	// `boundary revoke` rule) decides the next evaluation without a restart.
	// StaticPolicies and PolicyBundleHash label the pipeline until the first
	// evaluation, which always reads the directory. A reload that
	// fails, or a bundle that changes mid-reload, makes that evaluation
	// CHECK_INDETERMINATE/missing_config: it blocks rather than falling back to
	// the previous rules.
	PolicyDir string

	// RequiredRules are rules every bundle loaded from PolicyDir must contain
	// unchanged (policy_file aside). A bundle missing or altering one is
	// treated as a failed reload, so an operator directory can add rules but
	// cannot delete or weaken a route's built-in ones. Ignored without
	// PolicyDir.
	RequiredRules []StaticPolicyRule

	// BuildDigest identifies the Boundary binary or image that emitted the record.
	BuildDigest string

	// TopologyProfile is the named deployment posture asserted into every
	// schema_version "2" decision record this pipeline emits. It is asserted,
	// not attested: setting it does not verify that the running deployment
	// matches the named posture. Empty leaves the field unset (records stay
	// schema_version "1" unless other route-context is present).
	TopologyProfile string

	// RequireAgentID denies protected adapter requests that do not carry an
	// agent identity. This is intended for production trust-aware deployments.
	RequireAgentID bool

	// NonEnforcingTransports declares the transports that are explicitly
	// NON-enforcing (ADR-047 can_deny=false): on a required-check failure
	// (policy evaluation, trust lookup, trust update, interceptor, or
	// identity) the decision and record carry the would-have-blocked
	// CHECK_INDETERMINATE context and the allow-compatible action stands.
	//
	// The model is inverted from a fail-closed list because ADR-047 requires
	// the safe default: a transport is non-enforcing ONLY when named here,
	// with a recorded Reason. There is no opt-out by omission.
	//
	// Semantics:
	//   - nil or empty → every transport enforces. A required-check failure
	//     returns CHECK_INDETERMINATE and blocks execution on all of them —
	//     including transports added after this config was written.
	//   - populated → only the listed transports are non-enforcing; every
	//     other transport — including an empty, unknown, or misspelled
	//     request transport — enforces.
	//   - an entry with an empty Transport or empty Reason → invalid:
	//     PipelineConfig.Validate returns ErrInvalidNonEnforcingTransport,
	//     and a pipeline built with it records the configuration error and
	//     returns CHECK_INDETERMINATE for every request rather than silently
	//     failing open. (ADR-047: emergency bypass beyond a named
	//     non-enforcing surface would require an explicit, time-bounded,
	//     identity-attributed, audited break-glass setting, which this
	//     package does not offer.)
	NonEnforcingTransports []NonEnforcingTransport

	// DryRun enables audit-only mode. When true, any decision that would
	// otherwise deny or block as check_indeterminate is converted to allow
	// before Evaluate returns, with GovernanceDecision.DryRun set to true and
	// the original action recorded in the decision reason. The audit event is
	// emitted with the ORIGINAL action, so logs reflect what governance would
	// have blocked. Dry-run is an explicit non-enforcing mode; it is never
	// selected implicitly by a check failure.
	DryRun bool

	// RequireAudit declares this pipeline an enforcing surface whose decision
	// records must be delivered: passing a nil AuditPublisher to NewPipeline
	// is a configuration error (ErrMissingAuditPublisher), recorded on the
	// pipeline and surfaced as CHECK_INDETERMINATE/missing_config on every
	// decision. Hermetic tooling that intentionally runs without an audit
	// sink (replay, demos, tests) leaves this false.
	RequireAudit bool

	// ReceiptSigner, when non-nil, signs every emitted decision record: the
	// audit event carries signature and signature_key_id populated from this
	// signer over the record's decision_hash. It is opt-in integrity for key
	// holders, not authenticity of the verdict — see ReceiptSigner. Nil (the
	// default) leaves records unsigned and byte-identical to the unsigned path.
	ReceiptSigner ReceiptSigner

	// Escalation, when non-nil, is invoked for PolicyEval ActionEscalate
	// decisions to resolve the escalation out-of-band (kernel mode) and adopt
	// its returned verdict. Nil (the default) preserves the relabel-and-return
	// behavior byte-for-byte: the decision is marked escalate/classified and
	// returned without any await. This is a kernel-mode seam; the standalone
	// path leaves it nil.
	Escalation EscalationHandler
}

// Validate reports configuration errors that would make the pipeline unable
// to enforce required checks. Call it at startup to fail fast; NewPipeline
// runs it too and records any error so a pipeline built from an invalid
// configuration returns CHECK_INDETERMINATE/missing_config for every request
// instead of silently failing open.
func (cfg PipelineConfig) Validate() error {
	for i, d := range cfg.NonEnforcingTransports {
		if strings.TrimSpace(string(d.Transport)) == "" {
			return fmt.Errorf("%w: entry %d names no transport", ErrInvalidNonEnforcingTransport, i)
		}
		if strings.TrimSpace(d.Reason) == "" {
			return fmt.Errorf("%w: entry %d (transport %q) carries no reason", ErrInvalidNonEnforcingTransport, i, d.Transport)
		}
	}
	for i, rule := range cfg.StaticPolicies {
		if rule.Action != strings.ToLower(strings.TrimSpace(rule.Action)) || !policyeval.IsRuleAction(rule.Action) {
			return fmt.Errorf("%w: rule %d (%q) has action %q", ErrInvalidStaticRuleAction, i, rule.Name, rule.Action)
		}
	}
	return nil
}

// PolicyEvaluator is the abstract dependency the pipeline has on the policy
// evaluation engine. The concrete *policyeval.Evaluator in this repo
// satisfies it; tests and alternate implementations can substitute any type
// with the same method.
//
// Keeping this as an interface (rather than a concrete type) is what makes
// the fail-closed-vs-fail-open branch in Evaluate reachable from tests — a
// stub evaluator can return a synthetic error that the stock evaluator
// cannot produce.
type PolicyEvaluator interface {
	Evaluate(ctx context.Context, req *policyeval.EvaluationRequest) (*policyeval.Decision, error)
}

// Pipeline evaluates governance requests against trust state, static policies,
// domain interceptors, and the portable policy evaluator.
//
// This is the shared core of Boundary: all transport adapters call Pipeline.Evaluate().
type Pipeline struct {
	trustChecker    TrustChecker
	interceptors    *InterceptorRegistry
	evaluator       PolicyEvaluator
	auditor         AuditPublisher
	policies        atomic.Pointer[policyBundle]
	policyDir       string
	requiredRules   []StaticPolicyRule
	gatewayVersion  string
	buildDigest     string
	topologyProfile string
	requireAgentID  bool
	nonEnforcing    map[TransportType]string
	dryRun          bool
	signer          ReceiptSigner
	escalation      EscalationHandler
	configErr       error
	auditFailures   atomic.Int64
	// Audit-degradation accounting (ADR-047): every publish draws a
	// monotonic ticket from auditSeq; auditFailSeq and auditOKSeq are the
	// high-water marks of tickets whose deliveries failed and succeeded.
	// Degraded() compares the two marks instead of reading a flag, so a
	// success whose publish began BEFORE the latest failure cannot mask it
	// — only a publish sequenced after the last failure clears the
	// degraded state.
	auditSeq     atomic.Int64
	auditFailSeq atomic.Int64
	auditOKSeq   atomic.Int64
}

// NewPipeline creates a governance pipeline.
// All parameters are optional — pass nil for components that are not
// available, with one caveat: PipelineConfig.RequireAudit makes a nil
// AuditPublisher a configuration error.
//
// An invalid configuration (see PipelineConfig.Validate and RequireAudit) is
// recorded on the pipeline and makes every Evaluate return
// CHECK_INDETERMINATE/missing_config: a configuration that cannot enforce
// required checks fails closed rather than silently failing open (ADR-047).
// ConfigError exposes the stored error.
func NewPipeline(cfg PipelineConfig, trust TrustChecker, evaluator PolicyEvaluator, auditor AuditPublisher) *Pipeline {
	configErr := cfg.Validate()
	if auditor == nil {
		if configErr == nil && cfg.RequireAudit {
			configErr = ErrMissingAuditPublisher
		}
		auditor = noopAuditPublisher{}
	}
	if evaluator == nil {
		// No caller evaluator: use a strict evaluator with an empty policy
		// set. An empty set has no rules to fault, so outcomes match the
		// former non-strict fallback; strict mode guarantees that if the set
		// is ever replaced with an invalid one, evaluation reports
		// StrictValidationFailed (CHECK_INDETERMINATE below) instead of
		// silently skipping rules (FUL-732, ADR-047).
		strict, err := policyeval.NewEvaluatorStrict(nil)
		if err != nil && configErr == nil {
			configErr = fmt.Errorf("governance: default strict evaluator: %w", err)
		}
		evaluator = strict
	}

	// Every transport enforces by default; only the transports explicitly
	// declared in NonEnforcingTransports (each with a recorded reason) are
	// non-enforcing. Omission — including an empty or unknown transport name
	// on the request — never disables enforcement (ADR-047). Malformed
	// entries are reported via configErr above.
	nonEnforcing := make(map[TransportType]string, len(cfg.NonEnforcingTransports))
	for _, d := range cfg.NonEnforcingTransports {
		nonEnforcing[d.Transport] = d.Reason
	}

	p := &Pipeline{
		trustChecker:    trust,
		interceptors:    NewInterceptorRegistry(),
		evaluator:       evaluator,
		auditor:         auditor,
		policyDir:       cfg.PolicyDir,
		requiredRules:   cfg.RequiredRules,
		gatewayVersion:  cfg.GatewayVersion,
		buildDigest:     cfg.BuildDigest,
		topologyProfile: cfg.TopologyProfile,
		requireAgentID:  cfg.RequireAgentID,
		nonEnforcing:    nonEnforcing,
		dryRun:          cfg.DryRun,
		signer:          cfg.ReceiptSigner,
		escalation:      cfg.Escalation,
		configErr:       configErr,
	}
	p.policies.Store(&policyBundle{rules: cfg.StaticPolicies, hash: cfg.PolicyBundleHash})
	return p
}

// ConfigError returns the configuration error recorded at construction, or
// nil when the pipeline configuration is valid. While it is non-nil every
// Evaluate returns CHECK_INDETERMINATE/missing_config.
func (p *Pipeline) ConfigError() error { return p.configErr }

// Degraded reports the pipeline's evidence-delivery health: true when the
// most recently sequenced audit emission failed to reach the configured
// auditor (reported error or recovered panic). A delivery sequenced after
// that failure that succeeds clears it; a success sequenced before the
// failure does not, so concurrent emission cannot report a live outage as
// healthy. Audit delivery failure never changes a decision; it is the
// surface's degraded-state signal (ADR-047).
func (p *Pipeline) Degraded() bool { return p.auditFailSeq.Load() > p.auditOKSeq.Load() }

// AuditFailures returns the cumulative count of failed audit emissions since
// construction. Unlike Degraded it never decreases, so an operator can see
// that an outage happened even after delivery recovers.
func (p *Pipeline) AuditFailures() int64 { return p.auditFailures.Load() }

// RegisterInterceptor adds a domain-specific interceptor for a tool name.
func (p *Pipeline) RegisterInterceptor(toolName string, fn Interceptor) {
	p.interceptors.Register(toolName, fn)
}

// toolMatches reports whether a static policy pattern matches a tool name.
// Empty pattern and "*" match everything; otherwise exact match is tried
// first, then path.Match for glob syntax ("*", "?", "[abc]"). Malformed
// patterns are treated as non-matching rather than crashing the pipeline.
func toolMatches(pattern, toolName string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	if pattern == toolName {
		return true
	}
	matched, _ := path.Match(pattern, toolName)
	return matched
}

// Evaluate runs the full governance pipeline for a request. It executes four
// stages in order. The most restrictive verdict wins (deny > require_approval
// > escalate > warn > allow): a deny or CHECK_INDETERMINATE ends evaluation,
// and any other verdict is kept while later stages run and may raise it.
//
//  1. Trust Check — the configured TrustChecker (in-process Beta evaluator in
//     standalone mode, or the Redis-backed backend in kernel mode). Skipped
//     when no checker is set or AgentID is empty. Isolated/Terminated → deny;
//     Evaluating → score 0.5; a checker error or panic is a required-check
//     failure (ADR-047 CHECK_INDETERMINATE, category from the error kind).
//  2. Static Policy Rules — every rule is matched; the most restrictive
//     matching rule decides and every match is listed in MatchedRules.
//  3. Domain Interceptors — per-tool hooks; an interceptor error, panic, or
//     invalid blocking result is a required-check failure.
//  4. PolicyEval Engine — the portable evaluator. An evaluator error, panic,
//     nil decision, or out-of-vocabulary action is a required-check failure.
//
// A required-check failure is CHECK_INDETERMINATE (ADR-047): it blocks
// execution — it is neither allow nor a substantive policy denial — on every
// transport except one explicitly declared non-enforcing in
// PipelineConfig.NonEnforcingTransports (with a recorded reason), where it is
// the recorded would-have-blocked result. Enforcement does not depend on the
// request transport being recognized: an empty, unknown, or misspelled
// transport enforces like any other. The deferred trust update is a fifth
// required check: a backend error or panic flips an otherwise-allowed
// decision to check_indeterminate on enforcing transports. Evaluator, trust,
// interceptor, and trust-update panics are recovered at the pipeline boundary
// and classified category "panic".
//
// Audit is emitted exactly once per call via a deferred hook (plus a
// trust_transition event when the trust state changes). Dry-run conversion
// happens AFTER audit so logs always reflect the real decision.
func (p *Pipeline) Evaluate(ctx context.Context, req *GovernanceRequest) (*GovernanceDecision, error) {
	if p == nil {
		return unconfiguredDecision(req), nil
	}
	start := time.Now()

	if req.EnvelopeID == "" {
		req.EnvelopeID = uuid.New().String()
	}
	if req.RequestID == "" {
		req.RequestID = uuid.New().String()
	}

	decision := &GovernanceDecision{
		RequestID:      req.RequestID,
		Action:         "allow",
		TrustScore:     1.0,
		EnvelopeID:     req.EnvelopeID,
		GatewayVersion: p.gatewayVersion,
		// Deterministic is the correct label for every Boundary pipeline outcome
		// except PolicyEval ActionEscalate (which flips to classified, and —
		// when an EscalationHandler resolves it out-of-band — may further carry
		// the upstream human_approved verdict the handler RELAYS). The PRD-002
		// taxonomy reserves "proved" and "human_approved" for upstream Foundry
		// decisions; the pipeline never mints either from its own logic — it
		// only relays a resolution the EscalationHandler returns.
		DecisionMode: DecisionModeDeterministic,
		TrustState:   TrustStateTrusted.String(),
	}
	bundle := p.activePolicies()
	trustState := TrustStateTrusted
	var trustUpdate *TrustDecisionUpdate

	defer func() {
		decision.Duration = time.Since(start)
		if update, err := p.recordTrustDecisionSafe(ctx, req, decision); err == nil && update != nil {
			trustUpdate = update
			decision.TrustScore = update.After.Score
			decision.TrustState = update.After.State.String()
			if update.After.State == TrustStateIsolated && decision.Allowed() {
				decision.Action = "deny"
				decision.Reason = fmt.Sprintf("agent %s is ISOLATED", req.AgentID)
			} else if update.After.State == TrustStateEvaluating && decision.Allowed() {
				decision.Action = "require_approval"
				decision.Reason = fmt.Sprintf("agent %s is degraded", req.AgentID)
			}
		} else if err != nil {
			p.markCheckFailure(decision, req, &CheckFailure{
				Stage:    CheckStageTrustUpdate,
				Class:    CheckClassTrust,
				Category: classifyFailure(err),
				Cause:    "trust update failed",
				Detail:   fmt.Sprintf("trust update failed: %v", err),
			})
		}
		p.emitAudit(ctx, req, decision, bundle.hash)
		if trustUpdate != nil && trustUpdate.Transition {
			p.emitTrustTransition(ctx, req, decision, *trustUpdate, bundle.hash)
		}
		// A configuration-error outcome is never laundered through dry-run:
		// an invalid enforcement posture cannot distinguish allow from deny,
		// so its check_indeterminate stands even in audit-only mode.
		if p.dryRunConverts(decision) {
			original := decision.Reason
			if original == "" {
				original = "(no reason)"
			}
			decision.DryRun = true
			if decision.Action == ActionCheckIndeterminate {
				decision.Reason = "DRY-RUN would block: " + original
			} else {
				decision.Reason = "DRY-RUN would deny: " + original
			}
			decision.Action = "allow"
		}
	}()

	// An invalid configuration cannot distinguish allow from deny: every
	// request is CHECK_INDETERMINATE/missing_config (ADR-047) rather than
	// failing open. Config validation is the contract; the runtime outcome is
	// what keeps an ignored validation error safe.
	if p.configErr != nil {
		p.markCheckFailureEnforced(decision, req, &CheckFailure{
			Stage:    CheckStageConfig,
			Class:    CheckClassConfig,
			Category: FailureMissingConfig,
			Cause:    p.configErr.Error(),
		}, true)
		return decision, nil
	}

	// A live policy bundle that could not be reloaded cannot say which rules
	// apply now, so the request blocks rather than running on stale rules.
	if bundle.err != nil {
		p.markCheckFailureEnforced(decision, req, &CheckFailure{
			Stage:    CheckStageConfig,
			Class:    CheckClassConfig,
			Category: FailureMissingConfig,
			Cause:    "policy reload failed",
			Detail:   bundle.err.Error(),
		}, true)
		return decision, nil
	}

	// When the live bundle contains a revocation, a missing agent ID cannot
	// be matched against revoked:<id>, so the request blocks even if
	// RequireAgentID is off. The header is still not authenticated.
	if req.AgentID == "" && HasRevocationRule(bundle.rules) {
		p.markCheckFailure(decision, req, &CheckFailure{
			Stage:    CheckStageIdentity,
			Class:    CheckClassIdentity,
			Category: FailureMissingIdentity,
			Cause:    "agent identity is required because the policy bundle contains a revocation",
		})
		if !decision.Allowed() {
			return decision, nil
		}
		trustState = TrustStateUnknown
	}

	// Stage 1: Trust Check
	if p.requireAgentID && req.AgentID == "" {
		p.markCheckFailure(decision, req, &CheckFailure{
			Stage:    CheckStageIdentity,
			Class:    CheckClassIdentity,
			Category: FailureMissingIdentity,
			Cause:    "agent identity is required for protected adapter",
		})
		if !decision.Allowed() {
			return decision, nil
		}
		// Declared non-enforcing transport: evaluation continues with no
		// established trust posture, so the Stage-4 projection must carry
		// UNKNOWN rather than the TRUSTED default the pipeline started from
		// (mirroring the failed-lookup branch below).
		trustState = TrustStateUnknown
	}
	if p.trustChecker != nil && req.AgentID != "" {
		state, err := p.checkAgentState(ctx, req.AgentID)
		if err != nil {
			p.markCheckFailure(decision, req, &CheckFailure{
				Stage:    CheckStageTrust,
				Class:    CheckClassTrust,
				Category: classifyFailure(err),
				Cause:    "trust check failed",
				Detail:   fmt.Sprintf("trust check failed: %v", err),
			})
			if !decision.Allowed() {
				return decision, nil
			}
			// Declared non-enforcing transport: the failed check is recorded
			// on the decision and evaluation continues — but the projection
			// must not present a trust posture the lookup never obtained.
			trustState = TrustStateUnknown
		} else {
			trustState = state
			decision.TrustState = state.String()
			if state.Blocked() {
				decision.Action = "deny"
				decision.Reason = fmt.Sprintf("agent %s is %s", req.AgentID, state)
				decision.TrustScore = 0.0
				decision.TrustState = state.String()
				return decision, nil
			}
			if state == TrustStateEvaluating {
				decision.TrustScore = 0.5
				decision.TrustState = state.String()
			}
		}
	}

	// Stage 2: Static Policy Rules. Every rule is checked against the request;
	// the most restrictive match decides, so rule order and file order never
	// let a warn hide a deny.
	var winner *StaticPolicyRule
	for i := range bundle.rules {
		rule := &bundle.rules[i]
		if !rule.matchesRequest(req) {
			continue
		}
		decision.MatchedRules = append(decision.MatchedRules, rule.Name)
		if winner == nil || staticRuleRank(rule.Action) > staticRuleRank(winner.Action) {
			winner = rule
		}
	}
	if winner != nil {
		decision.PolicyID = winner.Name
		decision.MatchedRule = winner.Name
		decision.PolicyFile = winner.PolicyFile
		// Use the same adoptable-mode allow-set as the escalation seam so a
		// mis-set or hostile policy mode (e.g. "proved") cannot make the
		// standalone pipeline emit a non-deterministic or proof-grade decision.
		if isAdoptableEscalationMode(winner.DecisionMode) {
			decision.DecisionMode = winner.DecisionMode
		}
		switch winner.Action {
		case "deny":
			decision.Action = "deny"
			decision.Reason = winner.Reason
			if decision.Reason == "" {
				decision.Reason = fmt.Sprintf("denied by policy %q", winner.Name)
			}
			return decision, nil
		case "warn", "audit":
			decision.Action = "warn"
			decision.Reason = winner.Reason
		case "escalate":
			decision.Action = "escalate"
			decision.Reason = winner.Reason
			decision.DecisionMode = DecisionModeClassified
		case "require_approval":
			decision.Action = "require_approval"
			decision.Reason = winner.Reason
		}
	}

	// Stage 3: Domain Interceptors
	interceptResult, err := p.runInterceptor(ctx, req)
	if err != nil {
		p.markCheckFailure(decision, req, &CheckFailure{
			Stage:    CheckStageInterceptor,
			Class:    CheckClassPolicy,
			Category: classifyFailure(err),
			Cause:    "interceptor error",
			Detail:   fmt.Sprintf("interceptor error: %v", err),
		})
		if !decision.Allowed() {
			return decision, nil
		}
	} else if interceptResult != nil && !interceptResult.Allowed {
		action := interceptResult.Action
		if action == "" {
			action = "deny"
		}
		if action == "allow" || !isValidEscalatedAction(action) {
			// A blocking result outside the verdict vocabulary is an
			// invalid required-check result, not an adoptable verdict.
			p.markCheckFailure(decision, req, &CheckFailure{
				Stage:    CheckStageInterceptor,
				Class:    CheckClassPolicy,
				Category: FailureInvalidResult,
				Cause:    "interceptor returned invalid blocking action",
				Detail:   fmt.Sprintf("interceptor returned invalid blocking action %q", interceptResult.Action),
			})
			if !decision.Allowed() {
				return decision, nil
			}
		} else if adoptStricter(decision, action, interceptResult.Reason) && decision.Action == "deny" {
			return decision, nil
		}
	}

	// Stage 4: PolicyEval Engine
	evalReq := ProjectPolicyEvalRequest(req, &decision.TrustScore, trustState, p.gatewayVersion)
	evalDecision, err := p.evaluatePolicy(ctx, evalReq)
	if err != nil {
		p.markCheckFailure(decision, req, &CheckFailure{
			Stage:    CheckStagePolicyEval,
			Class:    CheckClassPolicy,
			Category: classifyFailure(err),
			Cause:    "policy evaluation failed",
			Detail:   fmt.Sprintf("policy evaluation failed: %v", err),
		})
		return decision, nil
	}
	if evalDecision == nil {
		p.markCheckFailure(decision, req, &CheckFailure{
			Stage:    CheckStagePolicyEval,
			Class:    CheckClassPolicy,
			Category: FailureInvalidResult,
			Cause:    "policy evaluation returned no decision",
		})
		return decision, nil
	}
	// A strict evaluator that refused an invalid policy set reports a
	// deny-shaped result; it is a fault, not a substantive denial, so it is
	// CHECK_INDETERMINATE (ADR-047). On a declared non-enforcing transport the
	// would-have-blocked context is recorded and the default allow stands.
	if evalDecision.StrictValidationFailed {
		p.markCheckFailure(decision, req, &CheckFailure{
			Stage:    CheckStagePolicyEval,
			Class:    CheckClassPolicy,
			Category: FailureMissingConfig,
			Cause:    "policy set failed strict validation",
			Detail:   evalDecision.Reason,
		})
		return decision, nil
	}
	// A policy or rule whose evaluation faulted was skipped, so a deny it
	// carries never fired: the verdict cannot be trusted unless the evaluator
	// still denied. Anything short of deny becomes CHECK_INDETERMINATE.
	var deniedDespiteFault *CheckFailure
	if len(evalDecision.EvaluationErrors) > 0 {
		category := FailureInvalidResult
		if evalDecision.EvaluationTimedOut {
			category = FailureTimeout
		}
		cf := &CheckFailure{
			Stage:    CheckStagePolicyEval,
			Class:    CheckClassPolicy,
			Category: category,
			Cause:    "policy or rule evaluation faulted and was skipped",
			Detail:   strings.Join(evalDecision.EvaluationErrors, "; "),
		}
		if evalDecision.Action != policyeval.ActionDeny {
			p.markCheckFailure(decision, req, cf)
			if !decision.Allowed() {
				return decision, nil
			}
		} else {
			deniedDespiteFault = cf
		}
	}
	{
		adopted := false
		switch evalDecision.Action {
		case policyeval.ActionDeny:
			adopted = adoptStricter(decision, "deny", evalDecision.Reason)
		case policyeval.ActionEscalate:
			prior := *decision
			if !adoptStricter(decision, "escalate", evalDecision.EscalationReason) {
				break
			}
			adopted = true
			// Escalation implies a semantic condition the evaluator could not
			// resolve deterministically (see pipeline_coverage_test.go
			// newSemanticEscalatePolicy). Relabel the decision so downstream
			// sinks know this row needs semantic follow-up.
			decision.DecisionMode = DecisionModeClassified
			// Out-of-band resolution seam. With no handler configured this case
			// is a pure relabel-and-return (byte-identical to the pre-seam
			// behavior). With a handler (kernel await mode) the pipeline RELAYS
			// the handler's resolved verdict (an upstream human review's
			// approve/deny, or a mechanical expiry deny) and never mints that
			// verdict itself. Skipped under dry-run (audit-only must not block
			// on a human).
			if p.escalation != nil && !p.dryRun {
				p.resolveEscalation(ctx, req, decision)
				// An approval cannot lower an earlier warn: restore it and its
				// attribution. A stricter resolution (deny) stands.
				if verdictRank[decision.Action] < verdictRank[prior.Action] {
					restoreVerdict(decision, &prior)
					adopted = false
				}
			} else if p.escalation != nil && p.dryRun {
				decision.Reason = decision.Reason + " (dry-run: escalation await skipped)"
			}
		case policyeval.ActionRequireApproval:
			adopted = adoptStricter(decision, "require_approval", evalDecision.Reason)
		case policyeval.ActionWarn:
			adopted = adoptStricter(decision, "warn", evalDecision.Reason)
		case policyeval.ActionAllow:
			// Explicit allow: the decision keeps its allow default.
		default:
			// An evaluator result outside the verdict vocabulary is an
			// invalid required-check result, not an implicit allow.
			p.markCheckFailure(decision, req, &CheckFailure{
				Stage:    CheckStagePolicyEval,
				Class:    CheckClassPolicy,
				Category: FailureInvalidResult,
				Cause:    "policy evaluation returned unknown action",
				Detail:   fmt.Sprintf("policy evaluation returned unknown action %q", evalDecision.Action.String()),
			})
		}
		if evalDecision.MatchedPolicy != nil && (adopted || decision.MatchedRule == "") {
			decision.PolicyID = evalDecision.MatchedPolicy.PolicyId
		}
	}
	// The deny stands; the skipped faults are still recorded on Check.
	p.markCheckFailure(decision, req, deniedDespiteFault)
	// The deny stood on a rule that evaluated cleanly, so it is still a real
	// policy outcome for trust scoring even though a sibling check faulted.
	decision.trustCountableDespiteCheck = deniedDespiteFault != nil && decision.Action == "deny"

	return decision, nil
}

// markCheckFailure records an ADR-047 CHECK_INDETERMINATE context on the
// decision and, unless the request's transport is explicitly declared
// non-enforcing (PipelineConfig.NonEnforcingTransports), blocks: the action
// becomes ActionCheckIndeterminate — never allow, never a substantive policy
// deny. Enforcement is the default: an empty, unknown, or misspelled request
// transport is not in the declared non-enforcing set and therefore enforces —
// a check failure can never fail open by omission or by an unrecognized
// transport name. On a declared non-enforcing transport the action is left
// untouched and the failure is the recorded would-have-blocked result, with
// the warning log the fail-open path always promised but never emitted. An
// already-blocked decision keeps its verdict; the failed check is still
// recorded.
func (p *Pipeline) markCheckFailure(decision *GovernanceDecision, req *GovernanceRequest, cf *CheckFailure) {
	_, declaredNonEnforcing := p.nonEnforcing[req.Transport]
	p.markCheckFailureEnforced(decision, req, cf, !declaredNonEnforcing)
}

// markCheckFailureEnforced is markCheckFailure with the enforcement choice
// made explicit; construction-stage callers (invalid configuration) pass
// enforcing=true because a configuration that cannot enforce is never a
// non-enforcing surface.
func (p *Pipeline) markCheckFailureEnforced(decision *GovernanceDecision, req *GovernanceRequest, cf *CheckFailure, enforcing bool) {
	if cf == nil {
		return
	}
	if decision.Check == nil {
		decision.Check = cf
	}
	if !decision.Allowed() {
		// A substantive verdict (deny, etc.) already stands; the failed check
		// is recorded on Check without rewriting it.
		return
	}
	if cf.Stage == CheckStageTrust || cf.Stage == CheckStageIdentity || cf.Stage == CheckStageConfig {
		// No trust posture was obtained; on either branch the record must
		// not claim one. A trust_update failure is different: the lookup
		// posture was genuinely obtained earlier, so it is preserved.
		decision.TrustScore = 0.0
		decision.TrustState = TrustStateUnknown.String()
	}
	if enforcing {
		if decision.Action == "warn" && decision.MatchedRule != "" {
			// The failed check decided, not the earlier warn rule. MatchedRules
			// still lists every static match.
			decision.MatchedRule = ""
			decision.PolicyFile = ""
			decision.PolicyID = ""
			decision.DecisionMode = DecisionModeDeterministic
		}
		decision.Action = ActionCheckIndeterminate
		decision.Reason = fmt.Sprintf("check indeterminate (%s/%s): %s", cf.Stage, cf.Category, cf.Cause)
		return
	}
	slog.WarnContext(context.Background(), "governance: required check indeterminate on non-enforcing transport; recording would-have-blocked",
		slog.String("transport", string(req.Transport)),
		slog.String("non_enforcing_reason", p.nonEnforcing[req.Transport]),
		slog.String("check_stage", cf.Stage),
		slog.String("check_class", cf.Class),
		slog.String("failure_category", string(cf.Category)),
		slog.String("check_detail", cf.Detail),
		slog.String("request_id_hash", auditLogDigest(req.RequestID)),
		slog.String("agent_id_hash", auditLogDigest(req.AgentID)),
		slog.String("tenant_id_hash", auditLogDigest(req.TenantID)),
	)
}

// checkAgentState calls the configured TrustChecker, recovering a panic at
// the pipeline boundary as a panic-category check failure.
func (p *Pipeline) checkAgentState(ctx context.Context, agentID string) (state TrustState, err error) {
	defer func() {
		if r := recover(); r != nil {
			state = TrustStateUnknown
			err = &CheckError{Category: FailurePanic, Err: fmt.Errorf("trust check panic: %v", r)}
		}
	}()
	return p.trustChecker.CheckAgentState(ctx, agentID)
}

// runInterceptor runs the registered domain interceptor, recovering a panic
// at the pipeline boundary as a panic-category check failure.
func (p *Pipeline) runInterceptor(ctx context.Context, req *GovernanceRequest) (result *InterceptorResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			result = nil
			err = &CheckError{Category: FailurePanic, Err: fmt.Errorf("interceptor panic: %v", r)}
		}
	}()
	return p.interceptors.Run(ctx, req)
}

// evaluatePolicy calls the configured PolicyEvaluator, recovering a panic at
// the pipeline boundary as a panic-category check failure.
func (p *Pipeline) evaluatePolicy(ctx context.Context, evalReq *policyeval.EvaluationRequest) (dec *policyeval.Decision, err error) {
	defer func() {
		if r := recover(); r != nil {
			dec = nil
			err = &CheckError{Category: FailurePanic, Err: fmt.Errorf("evaluator panic: %v", r)}
		}
	}()
	return p.evaluator.Evaluate(ctx, evalReq)
}

// recordTrustDecisionSafe calls recordTrustDecision, recovering a panic from
// the trust backend at the pipeline boundary as a panic-category check
// failure.
func (p *Pipeline) recordTrustDecisionSafe(ctx context.Context, req *GovernanceRequest, decision *GovernanceDecision) (update *TrustDecisionUpdate, err error) {
	// A verdict dry-run will let through was never enforced, so it must not
	// change the agent's live trust.
	if p.dryRunConverts(decision) {
		return nil, nil
	}
	defer func() {
		if r := recover(); r != nil {
			update = nil
			err = &CheckError{Category: FailurePanic, Err: fmt.Errorf("trust update panic: %v", r)}
		}
	}()
	return p.recordTrustDecision(ctx, req, decision)
}

// resolveEscalation invokes the configured EscalationHandler for an escalate
// decision and folds its resolved verdict into decision. A handler error, a
// nil decision, or a decision whose Action is not one of the recognized
// verdicts is a fault and denies fail-closed with the
// "escalation fault (fail-closed):" reason prefix; fault denies carry
// DecisionModeDeterministic, matching the pipeline's other fail-closed fault
// paths (a local fault is a mechanical outcome, not a relayed resolution).
// On success it adopts the handler's Action, Reason, and DecisionMode — and
// only those fields: trust posture stays pipeline-owned. The adopted mode is
// vetted by isAdoptableEscalationMode so a buggy or hostile handler cannot
// stamp "proved" or any non-recognized mode onto a Boundary decision; an
// unadoptable (or empty) returned DecisionMode leaves the relabel's classified
// in place. This mirrors the action guard: the pipeline never originates
// "proved"/"human_approved" itself and only relays a mode the handler is
// permitted to return (see governance/decision_mode.go and
// docs/PROOF_BOUNDARY.md).
func (p *Pipeline) resolveEscalation(ctx context.Context, req *GovernanceRequest, decision *GovernanceDecision) {
	resolved, err := p.escalation.Escalate(ctx, *req, decision.Reason)
	if err != nil {
		decision.Action = "deny"
		decision.Reason = "escalation fault (fail-closed): " + err.Error()
		decision.DecisionMode = DecisionModeDeterministic
		return
	}
	if resolved == nil {
		decision.Action = "deny"
		decision.Reason = "escalation fault (fail-closed): handler returned no decision"
		decision.DecisionMode = DecisionModeDeterministic
		return
	}
	if !isValidEscalatedAction(resolved.Action) {
		decision.Action = "deny"
		decision.Reason = fmt.Sprintf("escalation fault (fail-closed): handler returned invalid action %q", resolved.Action)
		decision.DecisionMode = DecisionModeDeterministic
		return
	}
	decision.Action = resolved.Action
	decision.Reason = resolved.Reason
	if isAdoptableEscalationMode(resolved.DecisionMode) {
		decision.DecisionMode = resolved.DecisionMode
	}
}

// isValidEscalatedAction reports whether a is one of the decision actions an
// EscalationHandler may resolve to (the GovernanceDecision action vocabulary).
// Anything else — including an empty action — is treated as a handler fault so
// a buggy or hostile handler cannot inject an out-of-vocabulary action into a
// decision record.
// verdictRank orders pipeline verdicts by restrictiveness. A verdict outside
// the table ranks as allow.
var verdictRank = map[string]int{"allow": 0, "warn": 1, "escalate": 2, "require_approval": 3, "deny": 4}

// staticRuleRank orders static rule actions; audit ranks just below warn so a
// warn rule names the decision when both match.
func staticRuleRank(action string) int {
	switch action {
	case "audit":
		return 1
	case "warn":
		return 2
	case "escalate":
		return 3
	case "require_approval":
		return 4
	case "deny":
		return 5
	}
	return 0
}

// adoptStricter replaces the decision's verdict with action when action is
// more restrictive, and reports whether it did. A verdict that replaces a
// static rule's verdict did not come from that rule, so the rule attribution
// and its decision mode are cleared; MatchedRules keeps every static match.
func adoptStricter(decision *GovernanceDecision, action, reason string) bool {
	if verdictRank[action] <= verdictRank[decision.Action] {
		return false
	}
	decision.Action = action
	decision.Reason = reason
	if decision.MatchedRule != "" {
		decision.MatchedRule = ""
		decision.PolicyFile = ""
		decision.PolicyID = ""
		decision.DecisionMode = DecisionModeDeterministic
	}
	return true
}

// restoreVerdict puts back the verdict and attribution saved in prior.
func restoreVerdict(decision, prior *GovernanceDecision) {
	decision.Action = prior.Action
	decision.Reason = prior.Reason
	decision.MatchedRule = prior.MatchedRule
	decision.PolicyFile = prior.PolicyFile
	decision.PolicyID = prior.PolicyID
	decision.DecisionMode = prior.DecisionMode
}

func isValidEscalatedAction(a string) bool {
	switch a {
	case "allow", "deny", "warn", "escalate", "require_approval":
		return true
	}
	return false
}

// isAdoptableEscalationMode reports whether the pipeline may adopt a
// DecisionMode an EscalationHandler returns. The escalation seam RELAYS an
// upstream resolution, so it may legitimately carry "human_approved" (a relayed
// human-review verdict); it may also carry the pipeline-native "deterministic"
// or "classified" (the awaiting handler uses these for mechanical expiry,
// timeout, and fault outcomes). It may NOT carry "proved": Boundary never emits
// proved decisions (governance/decision_mode.go header, docs/PROOF_BOUNDARY.md,
// BND-CLAIM-010), and the escalation seam is not a proof channel. An empty mode
// or any value outside this vetted set is not adopted (the relabel's classified
// stays), so a buggy or hostile handler cannot inject "proved" or an unknown
// mode onto a decision record — the same threat model isValidEscalatedAction
// guards for the action channel.
func isAdoptableEscalationMode(m DecisionMode) bool {
	switch m {
	case DecisionModeDeterministic, DecisionModeClassified, DecisionModeHumanApproved:
		return true
	}
	return false
}

// routeID derives the governed route identifier recorded in schema_version "2"
// decision records. It is descriptive only: it names the transport+tool path
// the request traveled, not an attestation that the route is the only path to
// the tool. Returns "" when the transport is unset so the record stays V1.
func routeID(req *GovernanceRequest) string {
	if req == nil || req.Transport == "" {
		return ""
	}
	if req.ToolName == "" {
		return string(req.Transport)
	}
	return string(req.Transport) + ":" + req.ToolName
}

// dryRunConverts reports whether dry-run turns this blocking decision into
// an allow. A configuration-error outcome is never converted.
func (p *Pipeline) dryRunConverts(decision *GovernanceDecision) bool {
	return p.dryRun && p.configErr == nil && (decision.Action == "deny" || decision.Action == ActionCheckIndeterminate)
}

func (p *Pipeline) emitAudit(ctx context.Context, req *GovernanceRequest, decision *GovernanceDecision, policyBundleHash string) {
	event := AuditEvent{
		DryRun:              p.dryRunConverts(decision),
		RequestID:           req.RequestID,
		Transport:           req.Transport,
		ToolName:            req.ToolName,
		Action:              decision.Action,
		Reason:              decision.Reason,
		TrustScore:          decision.TrustScore,
		EnvelopeID:          decision.EnvelopeID,
		AgentID:             req.AgentID,
		TenantID:            req.TenantID,
		Timestamp:           time.Now(),
		PolicyBundleHash:    policyBundleHash,
		BoundaryBuildDigest: p.buildDigest,
		RequestHash:         ComputeRequestHash(req),
		TrustState:          decision.TrustState,
		DecisionMode:        decision.DecisionMode,
		Check:               decision.Check,
		MatchedRule:         decision.MatchedRule,
		MatchedRules:        decision.MatchedRules,
		PolicyFile:          decision.PolicyFile,
		GatewayVersion:      decision.GatewayVersion,
		TraceID:             req.TraceID,
		// Route-context (schema_version "2"): descriptive only. adapter_id and
		// route_id name the path the request traveled; topology_profile is the
		// asserted (not attested) deployment posture. execution_claim stays nil
		// here — the pipeline decides BEFORE execution, so a pre-execution
		// record makes no execution self-report; adapters that proxy upstream
		// attach it themselves.
		AdapterID:       string(req.Transport),
		RouteID:         routeID(req),
		TopologyProfile: p.topologyProfile,
	}
	p.signAuditEvent(&event)
	p.publishAudit(ctx, event)
}

// signAuditEvent populates event.Signature and event.SignatureKeyID when a
// ReceiptSigner is configured, so the decision record BuildDecisionRecord
// renders from this event carries the operator signature. It builds the record
// the publisher will build (with the signature fields still empty), signs over
// its decision_hash, and writes the signature back onto the event. Because
// ComputeDecisionHash blanks the signature fields, carrying the signature does
// not perturb decision_hash: a signed record verifies to the identical
// decision_hash as the unsigned record. With no signer this is a no-op and the
// event (and its record) is byte-identical to the unsigned path. A signing error
// is treated as fail-closed for the signature: the event is published unsigned
// rather than with a partial or bogus signature, so an unsigned record never
// masquerades as signed.
func (p *Pipeline) signAuditEvent(event *AuditEvent) {
	if p.signer == nil {
		return
	}
	record := BuildDecisionRecord(*event)
	signature, err := p.signer.Sign(record)
	if err != nil {
		return
	}
	event.Signature = signature
	event.SignatureKeyID = p.signer.KeyID()
}

func (p *Pipeline) recordTrustDecision(ctx context.Context, req *GovernanceRequest, decision *GovernanceDecision) (*TrustDecisionUpdate, error) {
	if req == nil || req.AgentID == "" {
		return nil, nil
	}
	backend, ok := p.trustChecker.(TrustBackend)
	if !ok {
		return nil, nil
	}
	if decision == nil || (decision.Check != nil && !decision.trustCountableDespiteCheck) || strings.HasPrefix(decision.Reason, "trust check failed") || strings.Contains(decision.Reason, " is ISOLATED") || strings.Contains(decision.Reason, " is TERMINATED") {
		return nil, nil
	}
	update, err := backend.RecordDecision(ctx, req, decision)
	if err != nil {
		return nil, err
	}
	return &update, nil
}

func (p *Pipeline) emitTrustTransition(ctx context.Context, req *GovernanceRequest, decision *GovernanceDecision, update TrustDecisionUpdate, policyBundleHash string) {
	event := AuditEvent{
		EventType:           "trust_transition",
		RequestID:           req.RequestID,
		Transport:           req.Transport,
		ToolName:            req.ToolName,
		Action:              decision.Action,
		Reason:              fmt.Sprintf("trust %s -> %s after %s", update.Before.State, update.After.State, update.Outcome),
		TrustScore:          update.After.Score,
		EnvelopeID:          decision.EnvelopeID,
		AgentID:             req.AgentID,
		TenantID:            req.TenantID,
		Timestamp:           time.Now(),
		PolicyBundleHash:    policyBundleHash,
		BoundaryBuildDigest: p.buildDigest,
		RequestHash:         ComputeRequestHash(req),
		TrustState:          update.After.State.String(),
		DecisionMode:        DecisionModeDeterministic,
		MatchedRule:         decision.MatchedRule,
		MatchedRules:        decision.MatchedRules,
		PolicyFile:          decision.PolicyFile,
		GatewayVersion:      decision.GatewayVersion,
		TraceID:             req.TraceID,
		AdapterID:           string(req.Transport),
		RouteID:             routeID(req),
		TopologyProfile:     p.topologyProfile,
		Metadata: map[string]interface{}{
			"trust_before": update.Before.State.String(),
			"trust_after":  update.After.State.String(),
			"outcome":      string(update.Outcome),
		},
	}
	p.signAuditEvent(&event)
	p.publishAudit(ctx, event)
}

// publishAudit delivers one audit event to the configured publisher and
// accounts for the delivery. When the auditor implements
// CheckedAuditPublisher its returned error is the delivery signal; otherwise
// Publish is assumed delivered. A recovered panic counts as a delivery
// failure for either method. A delivery failure never changes the decision:
// it increments AuditFailures, raises the failed-delivery high-water mark,
// and logs once with structured fields. A successful delivery raises the
// succeeded mark; Degraded() clears only when the success was sequenced
// after the latest failure, so a stale success resolving after a later
// failure cannot mask the outage.
func (p *Pipeline) publishAudit(ctx context.Context, event AuditEvent) {
	seq := p.auditSeq.Add(1)
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("audit publisher panic: %v", r)
			}
		}()
		if checked, ok := p.auditor.(CheckedAuditPublisher); ok {
			return checked.PublishChecked(ctx, event)
		}
		p.auditor.Publish(ctx, event)
		return nil
	}()
	if err == nil {
		storeMaxInt64(&p.auditOKSeq, seq)
		return
	}
	p.auditFailures.Add(1)
	storeMaxInt64(&p.auditFailSeq, seq)
	// One structured log per failure; caller-controlled identifiers are
	// emitted as digests, matching the SlogAuditPublisher redaction posture.
	attrs := []any{
		slog.String("transport", string(event.Transport)),
		slog.String("action", event.Action),
		slog.String("request_id_hash", auditLogDigest(event.RequestID)),
		slog.String("agent_id_hash", auditLogDigest(event.AgentID)),
		slog.String("tenant_id_hash", auditLogDigest(event.TenantID)),
		slog.String("error", err.Error()),
	}
	if event.Check != nil {
		attrs = append(attrs,
			slog.String("check_stage", event.Check.Stage),
			slog.String("failure_category", string(event.Check.Category)),
		)
	}
	slog.WarnContext(ctx, "governance: audit delivery failed; record may be lost", attrs...)
}

// storeMaxInt64 raises *v to n when n exceeds the current value; a stale
// update never lowers the high-water mark.
func storeMaxInt64(v *atomic.Int64, n int64) {
	for {
		cur := v.Load()
		if n <= cur || v.CompareAndSwap(cur, n) {
			return
		}
	}
}
