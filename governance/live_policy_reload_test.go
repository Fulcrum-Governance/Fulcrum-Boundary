package governance

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const livePolicyAllowYAML = `name: base
version: v1
rules:
  - name: allow-tools
    tool: "*"
    action: allow
`

func writeLivePolicy(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestActivePolicies_MidReloadChangeIsCheckIndeterminate(t *testing.T) {
	dir := t.TempDir()
	writeLivePolicy(t, dir, "base.yaml", livePolicyAllowYAML)

	p := NewPipeline(PipelineConfig{PolicyDir: dir}, nil, nil, nil)
	duringPolicyReload = func(d string) {
		if d != dir {
			return
		}
		writeLivePolicy(t, d, "extra.yaml", `name: extra
version: v1
rules:
  - name: extra-allow
    tool: "*"
    action: allow
`)
	}
	t.Cleanup(func() { duringPolicyReload = nil })

	first, err := p.Evaluate(context.Background(), &GovernanceRequest{
		ToolName:  "create_issue",
		Transport: TransportMCP,
		AgentID:   "agent-7",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if first.Action != ActionCheckIndeterminate {
		t.Fatalf("mid-reload: action=%q reason=%q, want %q", first.Action, first.Reason, ActionCheckIndeterminate)
	}
	if first.Check == nil || first.Check.Category != FailureMissingConfig {
		t.Fatalf("mid-reload: check=%+v, want missing_config", first.Check)
	}
	if !strings.Contains(first.Reason, "policy reload failed") && !strings.Contains(first.Check.Detail, "policy bundle changed during reload") {
		t.Fatalf("mid-reload: reason=%q detail=%q, want mid-reload wording", first.Reason, first.Check.Detail)
	}
	if first.Check != nil && !strings.Contains(first.Check.Detail, "policy bundle changed during reload") {
		t.Fatalf("mid-reload: detail=%q, want 'policy bundle changed during reload'", first.Check.Detail)
	}

	// The mid-reload error is not cached, so the next evaluation reloads.
	duringPolicyReload = nil
	second, err := p.Evaluate(context.Background(), &GovernanceRequest{
		ToolName:  "create_issue",
		Transport: TransportMCP,
		AgentID:   "agent-7",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if second.Action != "allow" {
		t.Fatalf("after mid-reload settles: action=%q reason=%q, want allow", second.Action, second.Reason)
	}
}

func TestActivePolicies_UnchangedReloadAllows(t *testing.T) {
	dir := t.TempDir()
	writeLivePolicy(t, dir, "base.yaml", livePolicyAllowYAML)
	p := NewPipeline(PipelineConfig{PolicyDir: dir}, nil, nil, nil)

	called := 0
	duringPolicyReload = func(string) { called++ }
	t.Cleanup(func() { duringPolicyReload = nil })

	d, err := p.Evaluate(context.Background(), &GovernanceRequest{
		ToolName:  "create_issue",
		Transport: TransportMCP,
		AgentID:   "agent-7",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if called != 1 {
		t.Fatalf("hook calls=%d, want 1 (first evaluation always reloads)", called)
	}
	if d.Action != "allow" {
		t.Fatalf("unchanged reload: action=%q reason=%q, want allow", d.Action, d.Reason)
	}
}
