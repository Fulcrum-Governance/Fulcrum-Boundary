package claims

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/fulcrum-governance/fulcrum-boundary/"

// budgetCaveat is the sentence every document that describes Boundary's budget
// checks must carry while the pipeline does not call them.
const budgetCaveat = "the pipeline does not call it yet"

// TestBudgetWordingMatchesCode keeps the public budget and proof-receipt wording
// tied to what the code does. TestBudgetSeamHasNoProductionCaller pins the code
// side: when the seam is wired, that test fails first and this wording changes
// in the same pull request.
func TestBudgetWordingMatchesCode(t *testing.T) {
	const demoOnly = "github lethal-trifecta demo"
	cases := []struct {
		path      string
		required  []string
		forbidden []string
	}{
		{
			path:      "docs/INTEGRATION.md",
			required:  []string{"library interface", budgetCaveat},
			forbidden: []string{"in-process trust, in-process budget checks"},
		},
		{
			path:      "docs/STANDALONE_VS_KERNEL.md",
			required:  []string{"library interface", budgetCaveat},
			forbidden: []string{"| budget enforcement |", "it uses fulcrum-owned services"},
		},
		{
			path:      "docs/PROOF_BOUNDARY.md",
			required:  []string{"library interface", budgetCaveat, demoOnly},
			forbidden: []string{"| budget check denies when"},
		},
		{
			path:      "LIMITATIONS.md",
			required:  []string{"library interface", budgetCaveat, demoOnly},
			forbidden: []string{"is a wired witness"},
		},
		{
			path:      "docs/FAQ.md",
			required:  []string{"library interface", budgetCaveat},
			forbidden: []string{"optional in-process budget tracking"},
		},
		{
			path:      "docs/ENFORCEMENT_REPORT.md",
			required:  []string{"library interface", budgetCaveat},
			forbidden: []string{"synchronous policy, budget, or trust check"},
		},
		{
			path:     "docs/adapters/MANAGED_AGENTS.md",
			required: []string{"library interface", budgetCaveat},
		},
		{path: "docs/PROOF_RECEIPT.md", required: []string{demoOnly}},
		{
			path:      "docs/LEXICON.md",
			required:  []string{demoOnly},
			forbidden: []string{"where the proof-receipt sidecar is configured"},
		},
		{path: "docs/LANGUAGE_SYSTEM.md", required: []string{demoOnly}},
		{path: "claims/boundary_claims.yaml", required: []string{"library interface", budgetCaveat, demoOnly}},
		{path: "docs/CLAIMS_LEDGER.md", required: []string{"library interface", budgetCaveat, demoOnly}},
		{path: "docs/RELEASE_TRUTH_PUBLIC.md", required: []string{"library interface", budgetCaveat, demoOnly}},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			raw := readFile(t, filepath.Join(mustAbs(t), filepath.FromSlash(tc.path)))
			text := strings.ToLower(strings.Join(strings.Fields(raw), " "))
			for _, want := range tc.required {
				if !strings.Contains(text, want) {
					t.Errorf("%s must say %q", tc.path, want)
				}
			}
			for _, bad := range tc.forbidden {
				if strings.Contains(text, bad) {
					t.Errorf("%s must not say %q", tc.path, bad)
				}
			}
		})
	}
}

// TestBudgetSeamHasNoProductionCaller checks the facts the wording rests on: no
// non-test code outside the seam's own packages uses the budget interfaces, and
// only the demo runs the proof-receipt checkers.
func TestBudgetSeamHasNoProductionCaller(t *testing.T) {
	root := mustAbs(t)
	seamCalls := map[string]bool{"CheckBudget": true, "RecordSpend": true, "PredictCost": true}
	seamDirs := map[string]bool{"governance/standalone": true, "governance/kernel": true, "governance/proofreceipt": true}
	importers := map[string][]string{}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "tests" || rel == ".git" || d.Name() == "testdata" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		for _, imp := range file.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			pkg := strings.TrimPrefix(name, modulePath)
			if seamDirs[pkg] && pkg != dir {
				importers[pkg] = append(importers[pkg], dir)
			}
		}
		if seamDirs[dir] {
			return nil
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !seamCalls[sel.Sel.Name] {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "proofreceipt" {
				return true // the receipt checker, covered by the import check below
			}
			t.Errorf("%s calls %s: update the budget wording in TestBudgetWordingMatchesCode", rel, sel.Sel.Name)
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk repository: %v", err)
	}

	for _, tc := range []struct{ pkg, want string }{
		{"governance/standalone", "governance/kernel"},
		{"governance/kernel", ""},
		{"governance/proofreceipt", "internal/demo"},
	} {
		sort.Strings(importers[tc.pkg])
		if got := strings.Join(importers[tc.pkg], ","); got != tc.want {
			t.Errorf("non-test importers of %s = %q, want %q: update the wording in TestBudgetWordingMatchesCode", tc.pkg, got, tc.want)
		}
	}
}
