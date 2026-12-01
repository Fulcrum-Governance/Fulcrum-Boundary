package boundarycli

import (
	"bytes"
	"net"
	"strings"
	"testing"
)

func TestResolveServeRequireAgentID(t *testing.T) {
	cases := []struct {
		name            string
		explicitRequire bool
		allowMissing    bool
		want            bool
		wantErr         bool
	}{
		{name: "default requires an agent id", want: true},
		{name: "explicit require stays on", explicitRequire: true, want: true},
		{name: "allow-missing turns the default off", allowMissing: true, want: false},
		{name: "both flags are an error", explicitRequire: true, allowMissing: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveServeRequireAgentID(tc.explicitRequire, tc.allowMissing)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got require=%v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("require=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestRun_ServeHelpListsAllowMissingAgentID(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"serve", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	combined := stdout.String() + stderr.String()
	for _, want := range []string{
		"--allow-missing-agent-id",
		"required by default",
		"header is not authenticated",
	} {
		if !strings.Contains(combined, want) {
			t.Fatalf("serve help missing %q:\n%s", want, combined)
		}
	}
}

func TestRun_ServeRejectsRequireAndAllowMissingTogether(t *testing.T) {
	policyDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"serve",
		"--policies", policyDir,
		"--require-agent-id",
		"--allow-missing-agent-id",
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1, got %d; stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), errRequireAndAllowMissingAgentID.Error()) {
		t.Fatalf("stderr missing mutual-exclusion error:\n%s", stderr.String())
	}
	if strings.Contains(stderr.String(), "listening on") || strings.Contains(stderr.String(), "server error") {
		t.Fatalf("serve reached listen despite conflicting flags:\n%s", stderr.String())
	}
}

func TestRun_ServeAllowMissingAgentIDPrintsWarning(t *testing.T) {
	policyDir := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer ln.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"serve",
		"--policies", policyDir,
		"--upstream", "http://127.0.0.1:9/mcp",
		"--listen", ln.Addr().String(),
		"--allow-missing-agent-id",
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1 from bind failure, got %d; stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), allowMissingAgentIDWarning) {
		t.Fatalf("stderr missing allow-missing warning:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "server error") && !strings.Contains(stderr.String(), "listening on") {
		// ListenAndServe should have been reached and failed to bind.
		t.Fatalf("expected serve to reach listen and fail to bind:\n%s", stderr.String())
	}
}

func TestRun_ServeConfigCannotTurnOffAgentIDRequirement(t *testing.T) {
	// security.require_agent_id: false is the zero value and must not
	// disable the new default. Confirmed by resolveServeRequireAgentID:
	// only --allow-missing-agent-id turns it off. This test keeps that
	// contract visible next to the warning test.
	if got, err := resolveServeRequireAgentID(false, false); err != nil || !got {
		t.Fatalf("zero-value require flag must still require an agent id, got %v, %v", got, err)
	}
}
