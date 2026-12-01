package governance

import (
	"context"
	"strings"
	"testing"
)

func TestHasRevocationRule(t *testing.T) {
	if HasRevocationRule(nil) || HasRevocationRule([]StaticPolicyRule{{Name: "allow-tools"}}) {
		t.Fatal("expected no revocation")
	}
	if !HasRevocationRule([]StaticPolicyRule{
		{Name: "allow-tools"},
		{Name: "revoked:agent-7"},
	}) {
		t.Fatal("expected revocation")
	}
}

func TestPipeline_MissingAgentID_RevocationBundleFailsClosed(t *testing.T) {
	rules := []StaticPolicyRule{
		{Name: "allow-tools", Tool: "*", Action: "allow"},
		{Name: "revoked:agent-7", Tool: "*", Action: "deny", AgentScope: []string{"agent-7"}, Reason: "revoked: test"},
	}
	p := NewPipeline(PipelineConfig{StaticPolicies: rules}, nil, nil, nil)

	missing, err := p.Evaluate(context.Background(), &GovernanceRequest{
		ToolName:  "create_issue",
		Transport: TransportMCP,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if missing.Action != ActionCheckIndeterminate {
		t.Fatalf("missing id: action=%q, want %q (reason=%q)", missing.Action, ActionCheckIndeterminate, missing.Reason)
	}
	if missing.Check == nil || missing.Check.Category != FailureMissingIdentity || missing.Check.Stage != CheckStageIdentity {
		t.Fatalf("missing id: check=%+v, want identity/missing_identity", missing.Check)
	}
	if !strings.Contains(missing.Reason, "policy bundle contains a revocation") {
		t.Fatalf("missing id: reason=%q, want revocation wording", missing.Reason)
	}

	other, err := p.Evaluate(context.Background(), &GovernanceRequest{
		ToolName:  "create_issue",
		Transport: TransportMCP,
		AgentID:   "agent-8",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if other.Action != "allow" {
		t.Fatalf("different id: action=%q, want allow (reason=%q)", other.Action, other.Reason)
	}

	matched, err := p.Evaluate(context.Background(), &GovernanceRequest{
		ToolName:  "create_issue",
		Transport: TransportMCP,
		AgentID:   "agent-7",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if matched.Action != "deny" {
		t.Fatalf("matching id: action=%q, want deny (reason=%q)", matched.Action, matched.Reason)
	}
}

func TestPipeline_MissingAgentID_NoRevocationAllowsWhenRequireOff(t *testing.T) {
	p := NewPipeline(PipelineConfig{
		StaticPolicies: []StaticPolicyRule{{Name: "allow-tools", Tool: "*", Action: "allow"}},
	}, nil, nil, nil)
	d, err := p.Evaluate(context.Background(), &GovernanceRequest{
		ToolName:  "create_issue",
		Transport: TransportMCP,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Action != "allow" {
		t.Fatalf("action=%q, want allow (reason=%q)", d.Action, d.Reason)
	}
}
