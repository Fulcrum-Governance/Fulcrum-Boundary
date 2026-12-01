// install_drift_test.go pins every CANONICAL install / version reference in the
// user-facing docs to the current release, so the install docs cannot silently
// drift behind a published tag again (the failure this guard is built for: the
// install docs kept pinning a superseded release tag long after a newer release
// shipped).
//
// After publication, the published release is the "Current release: `vX.Y.Z`"
// line in docs/RELEASE_TRUTH_PUBLIC.md. During a pre-tag stamp window the
// document instead carries "Current release target" / "Release-stamp target"
// and a "not published" stamp section; published facts stay on the previous
// release. Copy-pasteable install commands and publication facts stay aligned
// with the published release, except the stamped surfaces named by the release
// PR (CITATION, plugin.json, BOUNDARY_SPEC go-install pins, and the stamp
// section itself).
//
// Only genuinely historical surfaces are exempt (per-version release notes,
// archived internal reconciliations, the append-only changelog, the LOCKED spec
// authoring baseline, and the version-titled v0.9.0 launch artifact). Every
// active install/usage doc — including the ones this lane fixes — is GOVERNED,
// which is the whole point of the guard.
package docs

import (
	"io/fs"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	currentReleaseAnchor       = regexp.MustCompile("(?m)^Current release: `(v[0-9]+\\.[0-9]+\\.[0-9]+)`")
	currentReleaseTargetAnchor = regexp.MustCompile("(?m)^Current release target: `(v[0-9]+\\.[0-9]+\\.[0-9]+)`")
	publishedReleaseAnchor     = regexp.MustCompile("(?m)^Published release: `(v[0-9]+\\.[0-9]+\\.[0-9]+)`$")
	currentReleaseDateAnchor   = regexp.MustCompile("(?m)^Current release date: `([0-9]{4}-[0-9]{2}-[0-9]{2})`$")
	releaseStampAnchor         = regexp.MustCompile("(?m)^Release-stamp target: `(v[0-9]+\\.[0-9]+\\.[0-9]+)` — \\*\\*not published\\*\\*$")
	publishedBaselineHeading   = regexp.MustCompile(`(?m)^## Published baseline before this release stamp: (v[0-9]+[.][0-9]+[.][0-9]+)$`)
	publicInstallSmokeAnchor   = regexp.MustCompile(`The public install smoke passed on ([0-9]{4}-[0-9]{2}-[0-9]{2})[ .]`)
	stalePublicInstallSmoke    = regexp.MustCompile("(?i)public-install smoke(?: against the published `v[0-9]+\\.[0-9]+\\.[0-9]+` channels)? has not run")

	// Canonical, copy-pasteable install / version references that must track the
	// current release. Each capturing group yields the pinned version.
	canonicalInstallRefs = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"go install cmd/boundary", regexp.MustCompile(`github\.com/fulcrum-governance/fulcrum-boundary/cmd/boundary@(v[0-9]+\.[0-9]+\.[0-9]+)`)},
		{"go install verify-witnessed", regexp.MustCompile(`github\.com/Fulcrum-Governance/Fulcrum-Boundary/verify-witnessed@(v[0-9]+\.[0-9]+\.[0-9]+)`)},
		{"actions/mcp-audit ref", regexp.MustCompile(`Fulcrum-Governance/Fulcrum-Boundary/actions/mcp-audit@(v[0-9]+\.[0-9]+\.[0-9]+)`)},
		{"ghcr.io container tag", regexp.MustCompile(`ghcr\.io/fulcrum-governance/boundary:(v[0-9]+\.[0-9]+\.[0-9]+)`)},
		{"surface-status diagram node", regexp.MustCompile(`\[Boundary (v[0-9]+\.[0-9]+\.[0-9]+)\]`)},
	}
	prePublicationConditionals = []string{
		"when the approved",
		"once both approved",
		"once the approved",
		"until then",
		"tags publish",
		"will publish",
		"not yet published",
		"once published",
		"next tagged release",
	}
	staleMarketplaceAvailability = []string{
		"planned marketplace repository",
		"marketplace repository does not exist",
		"they do not work yet",
		"marketplace scaffold in this repository remains unpublished",
	}
)

// historical surfaces that legitimately pin an older tag; exempt from the guard.
func isHistoricalSurface(rel string) bool {
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, "docs/internal/") || strings.HasPrefix(rel, "docs/releases/") {
		return true
	}
	switch rel {
	case "CHANGELOG.md", // append-only history + compare links
		"docs/LAUNCH_README.md": // version-titled v0.9.0 launch artifact
		return true
	}
	return false
}

func stampWindowOpen(releaseTruth string) bool {
	return releaseStampAnchor.MatchString(releaseTruth)
}

func publishedReleaseVersion(t *testing.T, releaseTruth string) string {
	t.Helper()
	if stampWindowOpen(releaseTruth) {
		return oneAnchor(t, "published baseline before the release stamp", publishedBaselineHeading, releaseTruth)
	}
	return oneAnchor(t, "current release", currentReleaseAnchor, releaseTruth)
}

func TestCanonicalInstallRefsTrackCurrentRelease(t *testing.T) {
	root := repoRoot(t)
	releaseTruth := read(t, root, "docs/RELEASE_TRUTH_PUBLIC.md")
	wantPublished := publishedReleaseVersion(t, releaseTruth)
	wantSpec := wantPublished
	if stampWindowOpen(releaseTruth) {
		wantSpec = oneAnchor(t, "not-published release-stamp target", releaseStampAnchor, releaseTruth)
		if wantSpec == wantPublished {
			t.Fatalf("release-stamp target %s must not equal the published baseline while the stamp window is open", wantSpec)
		}
	}

	refsFound := 0
	tracked, trackedErr := trackedMarkdownSurfaces(root)
	if trackedErr != nil {
		t.Skipf("skipping tracked markdown install-drift guard: git tracked-file list unavailable outside a git checkout: %v", trackedErr)
	}
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor", "dist":
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); ext != ".md" && ext != ".mmd" {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if !tracked[filepath.ToSlash(rel)] {
			return nil
		}
		if isHistoricalSurface(rel) || filepath.ToSlash(rel) == "docs/RELEASE_TRUTH_PUBLIC.md" {
			return nil
		}
		body := read(t, root, rel)
		for _, ref := range canonicalInstallRefs {
			for _, m := range ref.re.FindAllStringSubmatch(body, -1) {
				refsFound++
				want := wantPublished
				if filepath.ToSlash(rel) == "docs/BOUNDARY_SPEC.md" {
					want = wantSpec
				}
				if got := m[1]; got != want {
					t.Errorf("install drift in %s: %s pins %s but the expected release is %s — bump it (or, if genuinely historical, add the file to isHistoricalSurface)", rel, ref.name, got, want)
				}
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walking the repo for install references: %v", walkErr)
	}
	if refsFound == 0 {
		t.Fatal("found zero canonical install references across the non-historical docs — the scan scope or patterns broke, so this guard is vacuous")
	}

	if stampWindowOpen(releaseTruth) {
		stampStart := strings.Index(releaseTruth, "## Release-stamp status — not published")
		stampBaseline := strings.Index(releaseTruth, "## Published baseline before this release stamp:")
		if stampStart == -1 || stampBaseline == -1 || stampStart >= stampBaseline {
			t.Fatal("docs/RELEASE_TRUTH_PUBLIC.md: release-stamp section must precede its published baseline")
		}
		assertInstallRefsEqual(t, "docs/RELEASE_TRUTH_PUBLIC.md release-stamp section", releaseTruth[stampStart:stampBaseline], wantSpec)
		publishedStart := strings.Index(releaseTruth, "## Published "+wantPublished+" release")
		baselineStart := strings.Index(releaseTruth, "## Published baseline before "+wantPublished+":")
		if publishedStart == -1 || baselineStart == -1 || publishedStart >= baselineStart || publishedStart < stampBaseline {
			t.Fatal("docs/RELEASE_TRUTH_PUBLIC.md: published-release section must remain intact beneath the stamp")
		}
		assertInstallRefsEqual(t, "docs/RELEASE_TRUTH_PUBLIC.md published-release section", releaseTruth[publishedStart:baselineStart], wantPublished)
		return
	}
	publishedStart := strings.Index(releaseTruth, "## Published "+wantPublished+" release")
	baselineStart := strings.Index(releaseTruth, "## Published baseline before "+wantPublished+":")
	if publishedStart == -1 || baselineStart == -1 || publishedStart >= baselineStart {
		t.Fatal("docs/RELEASE_TRUTH_PUBLIC.md: published-release section must precede its published baseline")
	}
	assertInstallRefsEqual(t, "docs/RELEASE_TRUTH_PUBLIC.md published-release section", releaseTruth[publishedStart:baselineStart], wantPublished)
}

func TestNoPrePublicationConditionals(t *testing.T) {
	root := repoRoot(t)
	if stampWindowOpen(read(t, root, "docs/RELEASE_TRUTH_PUBLIC.md")) {
		// A release-stamp window is open: maintained docs may carry
		// pre-publication conditionals for the stamped target. The post-tag
		// reconciliation removes the stamp anchor, which re-arms this guard.
		t.Skip("release-stamp window open (Release-stamp target anchor present); pre-publication conditionals are expected until the reconciliation lands")
	}
	tracked, trackedErr := trackedMarkdownSurfaces(root)
	if trackedErr != nil {
		t.Skipf("skipping tracked markdown pre-publication conditional guard: git tracked-file list unavailable outside a git checkout: %v", trackedErr)
	}
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor", "dist":
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); ext != ".md" && ext != ".mmd" {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if !tracked[rel] {
			return nil
		}
		if isHistoricalSurface(rel) || rel == "docs/RELEASE_TRUTH_PUBLIC.md" {
			return nil
		}
		body := read(t, root, rel)
		bodyLower := strings.ToLower(body)
		for _, phrase := range prePublicationConditionals {
			searchFrom := 0
			for {
				idx := strings.Index(bodyLower[searchFrom:], phrase)
				if idx == -1 {
					break
				}
				offset := searchFrom + idx
				line := 1 + strings.Count(body[:offset], "\n")
				t.Errorf("%s:%d: stale pre-publication conditional %q was written for a release-publication window that has closed; reword the maintained doc instead of exempting it", rel, line, phrase)
				searchFrom = offset + len(phrase)
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walking the repo for pre-publication conditionals: %v", walkErr)
	}
}

func TestPublishedMarketplaceTruthIsCurrent(t *testing.T) {
	root := repoRoot(t)
	releaseTruth := read(t, root, "docs/RELEASE_TRUTH_PUBLIC.md")
	current := publishedReleaseVersion(t, releaseTruth)
	publishedStart := strings.Index(releaseTruth, "## Published "+current+" release")
	baselineStart := strings.Index(releaseTruth, "## Published baseline before "+current+":")
	if publishedStart == -1 || baselineStart == -1 || publishedStart >= baselineStart {
		t.Fatal("docs/RELEASE_TRUTH_PUBLIC.md: published-release section must precede its historical baseline")
	}
	currentSection := releaseTruth[publishedStart:baselineStart]

	// The public boundary-plugins repository was updated and validated for the
	// current release; the current section and README must carry those executed
	// facts. Each earlier release's own validation record must stay intact.
	const (
		currentCommit     = "487082d7c39bb8a81f19e758ee5c853321c5e1e3"
		currentClaude     = "Claude Code `2.1.318`"
		publicRepo        = "https://github.com/Fulcrum-Governance/boundary-plugins"
		marketplaceAdd    = "/plugin marketplace add fulcrum-governance/boundary-plugins"
		pluginInstall     = "/plugin install boundary@boundary-plugins"
		marketplaceAddCLI = "claude plugin marketplace add Fulcrum-Governance/boundary-plugins --scope user"
		pluginInstallCLI  = "claude plugin install boundary@boundary-plugins --scope user --yes"
	)
	validatedReleases := []struct {
		release string
		commit  string
		claude  string
	}{
		{"v0.14.0", "a64f4f67c22e1416a4a20fdeb4b3c2d54af44379", "Claude Code `2.1.318`"},
		{"v0.13.1", "8a5762888be8404f8a4a0e64a2ad6206667b71b6", "Claude Code `2.1.258`"},
	}
	validatedSections := make([]string, 0, len(validatedReleases))
	floor := baselineStart
	for _, validated := range validatedReleases {
		start := strings.Index(releaseTruth, "## Published "+validated.release+" release")
		end := strings.Index(releaseTruth, "## Published baseline before "+validated.release+":")
		if start == -1 || end == -1 || start >= end || start < floor {
			t.Fatalf("docs/RELEASE_TRUTH_PUBLIC.md: the %s published record must remain intact beneath the current release", validated.release)
		}
		floor = end
		validatedSections = append(validatedSections, releaseTruth[start:end])
	}

	for _, want := range []string{publicRepo, "marketplace repository was updated for `" + current + "`", currentClaude, currentCommit, marketplaceAddCLI, pluginInstallCLI, "installed plugin reported version `" + strings.TrimPrefix(current, "v") + "`"} {
		if !strings.Contains(currentSection, want) {
			t.Errorf("docs/RELEASE_TRUTH_PUBLIC.md current release section is missing executed marketplace validation fact %q", want)
		}
	}
	activeSurfaces := map[string]string{
		"README.md": read(t, root, "README.md"),
		"docs/RELEASE_TRUTH_PUBLIC.md current release": currentSection,
	}
	for i, validated := range validatedReleases {
		activeSurfaces["docs/RELEASE_TRUTH_PUBLIC.md "+validated.release+" release"] = validatedSections[i]
	}
	for name, body := range activeSurfaces {
		if !strings.Contains(body, publicRepo) {
			t.Errorf("%s is missing the public marketplace repository %q", name, publicRepo)
		}
		bodyLower := strings.ToLower(body)
		for _, stale := range staleMarketplaceAvailability {
			if strings.Contains(bodyLower, stale) {
				t.Errorf("%s retains stale marketplace availability claim %q", name, stale)
			}
		}
	}
	readme := activeSurfaces["README.md"]
	for _, want := range []string{marketplaceAdd, pluginInstall, currentClaude, currentCommit, "pinned to `" + current + "`"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README.md is missing marketplace fact %q", want)
		}
	}
	for i, validated := range validatedReleases {
		for _, want := range []string{validated.claude, validated.commit, marketplaceAddCLI, pluginInstallCLI} {
			if !strings.Contains(validatedSections[i], want) {
				t.Errorf("docs/RELEASE_TRUTH_PUBLIC.md %s section is missing executed marketplace validation fact %q", validated.release, want)
			}
		}
	}
}

func trackedMarkdownSurfaces(root string) (map[string]bool, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "*.md", "*.mmd").Output()
	if err != nil {
		return nil, err
	}
	tracked := make(map[string]bool)
	for _, rel := range strings.Fields(string(out)) {
		tracked[filepath.ToSlash(rel)] = true
	}
	return tracked, nil
}

func TestPublishedReleaseTruthIsInternallyConsistent(t *testing.T) {
	root := repoRoot(t)
	releaseTruth := read(t, root, "docs/RELEASE_TRUTH_PUBLIC.md")
	if stampWindowOpen(releaseTruth) {
		testReleaseStampWindowConsistency(t, root, releaseTruth)
		return
	}
	current := oneAnchor(t, "current release", currentReleaseAnchor, releaseTruth)
	published := oneAnchor(t, "published release", publishedReleaseAnchor, releaseTruth)
	releaseDate := oneAnchor(t, "current release date", currentReleaseDateAnchor, releaseTruth)
	if published != current {
		t.Fatalf("published release %s must match current release %s", published, current)
	}

	publishedStart := strings.Index(releaseTruth, "## Published "+published+" release")
	baselineStart := strings.Index(releaseTruth, "## Published baseline before "+published+":")
	if publishedStart == -1 || baselineStart == -1 || publishedStart >= baselineStart {
		t.Fatal("docs/RELEASE_TRUTH_PUBLIC.md: published-release section must precede its published baseline")
	}
	publishedSection := releaseTruth[publishedStart:baselineStart]
	rootRef := "refs/tags/" + published
	nestedRef := "refs/tags/verify-witnessed/" + published
	if !strings.Contains(publishedSection, "The annotated root tag object") ||
		!strings.Contains(publishedSection, "(`"+rootRef+"`)") ||
		!strings.Contains(publishedSection, "(`"+nestedRef+"`)") ||
		!strings.Contains(publishedSection, "both peel to the approved release commit") {
		t.Fatal("docs/RELEASE_TRUTH_PUBLIC.md: published-release section must name both actual tag refs and state that both annotated tags peel to the approved commit")
	}
	assertInstallRefsEqual(t, "docs/RELEASE_TRUTH_PUBLIC.md published-release section", publishedSection, published)

	// Earlier published records stay intact beneath the current one, newest
	// first: v0.14.0, then v0.13.1.
	const prior = "v0.14.0"
	floor := baselineStart
	for _, earlier := range []string{prior, "v0.13.1"} {
		start := strings.Index(releaseTruth, "## Published "+earlier+" release")
		end := strings.Index(releaseTruth, "## Published baseline before "+earlier+":")
		if start == -1 || end == -1 || start >= end || start < floor {
			t.Fatalf("docs/RELEASE_TRUTH_PUBLIC.md: the published %s record must remain intact beneath the current release", earlier)
		}
		floor = end
		section := releaseTruth[start:end]
		if !strings.Contains(section, "The annotated root tag object") ||
			!strings.Contains(section, "(`refs/tags/"+earlier+"`)") ||
			!strings.Contains(section, "(`refs/tags/verify-witnessed/"+earlier+"`)") ||
			!strings.Contains(section, "both peel to the approved release commit") {
			t.Fatalf("docs/RELEASE_TRUTH_PUBLIC.md: the published %s section must keep both actual tag refs and the peel statement", earlier)
		}
		assertInstallRefsEqual(t, "docs/RELEASE_TRUTH_PUBLIC.md published "+earlier+" section", section, earlier)
	}

	citation := read(t, root, "CITATION.cff")
	if !strings.Contains(citation, `version: "`+strings.TrimPrefix(published, "v")+`"`) {
		t.Fatalf("CITATION.cff must match published release version %s", published)
	}
	if !strings.Contains(citation, `date-released: "`+releaseDate+`"`) {
		t.Fatalf("CITATION.cff must match published release date %s", releaseDate)
	}

	changelog := read(t, root, "CHANGELOG.md")
	releaseHeading := "## [" + strings.TrimPrefix(published, "v") + "] - " + releaseDate
	releaseLink := "[" + strings.TrimPrefix(published, "v") + "]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/" + prior + "..." + published
	if !strings.Contains(changelog, releaseHeading) || !strings.Contains(changelog, releaseLink) {
		t.Fatalf("CHANGELOG.md must carry the %s published-release heading and compare link", published)
	}
	if !strings.Contains(changelog, "[Unreleased]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/"+published+"...HEAD") {
		t.Fatalf("CHANGELOG.md: [Unreleased] must start from published release %s", published)
	}

	releaseNotes := read(t, root, "docs/releases/"+published+".md")
	normalizedReleaseNotes := strings.Join(strings.Fields(strings.ReplaceAll(releaseNotes, "\n>", "\n")), " ")
	normalizedPublishedSection := strings.Join(strings.Fields(publishedSection), " ")
	if !strings.Contains(normalizedReleaseNotes, "**Published release — "+releaseDate+".**") ||
		!strings.Contains(normalizedReleaseNotes, "not a draft or prerelease") {
		t.Fatalf("docs/releases/%s.md must identify the public release state", published)
	}
	truthSmokeDate := oneAnchor(t, "public release-truth smoke date", publicInstallSmokeAnchor, normalizedPublishedSection)
	notesSmokeDate := oneAnchor(t, "current release-note smoke date", publicInstallSmokeAnchor, normalizedReleaseNotes)
	if truthSmokeDate != notesSmokeDate {
		t.Fatalf("public-install smoke date differs between release truth (%s) and current release notes (%s)", truthSmokeDate, notesSmokeDate)
	}
	for surface, body := range map[string]string{
		"docs/RELEASE_TRUTH_PUBLIC.md": strings.Join(strings.Fields(releaseTruth), " "),
		"current release notes":        normalizedReleaseNotes,
	} {
		if stalePublicInstallSmoke.MatchString(body) {
			t.Fatalf("%s retains a stale claim that the current public-install smoke has not run", surface)
		}
	}
	assertInstallRefsEqual(t, "release notes", releaseNotes, published)
}

func testReleaseStampWindowConsistency(t *testing.T, root, releaseTruth string) {
	t.Helper()
	stamp := oneAnchor(t, "not-published release-stamp target", releaseStampAnchor, releaseTruth)
	target := oneAnchor(t, "current release target", currentReleaseTargetAnchor, releaseTruth)
	if stamp != target {
		t.Fatalf("release-stamp target %s must match current release target %s", stamp, target)
	}
	published := oneAnchor(t, "published baseline before the release stamp", publishedBaselineHeading, releaseTruth)
	releaseDate := oneAnchor(t, "current release date", currentReleaseDateAnchor, releaseTruth)

	stampStart := strings.Index(releaseTruth, "## Release-stamp status — not published")
	stampBaseline := strings.Index(releaseTruth, "## Published baseline before this release stamp: "+published)
	if stampStart == -1 || stampBaseline == -1 || stampStart >= stampBaseline {
		t.Fatal("docs/RELEASE_TRUTH_PUBLIC.md: release-stamp section must precede its published baseline")
	}
	stampSection := releaseTruth[stampStart:stampBaseline]
	if !strings.Contains(stampSection, "The public release remains `"+published+"` until both approved tags publish.") {
		t.Fatalf("docs/RELEASE_TRUTH_PUBLIC.md: release-stamp status must preserve the %s published baseline until both tags publish", published)
	}
	assertInstallRefsEqual(t, "docs/RELEASE_TRUTH_PUBLIC.md release-stamp section", stampSection, stamp)

	publishedStart := strings.Index(releaseTruth, "## Published "+published+" release")
	publishedEnd := strings.Index(releaseTruth, "## Published baseline before "+published+":")
	if publishedStart == -1 || publishedEnd == -1 || publishedStart >= publishedEnd || publishedStart < stampBaseline {
		t.Fatalf("docs/RELEASE_TRUTH_PUBLIC.md: the published %s record must remain intact beneath the stamp", published)
	}
	publishedSection := releaseTruth[publishedStart:publishedEnd]
	if !strings.Contains(publishedSection, "The annotated root tag object") ||
		!strings.Contains(publishedSection, "(`refs/tags/"+published+"`)") ||
		!strings.Contains(publishedSection, "(`refs/tags/verify-witnessed/"+published+"`)") ||
		!strings.Contains(publishedSection, "both peel to the approved release commit") {
		t.Fatalf("docs/RELEASE_TRUTH_PUBLIC.md: the published %s section must keep both actual tag refs and the peel statement", published)
	}
	assertInstallRefsEqual(t, "docs/RELEASE_TRUTH_PUBLIC.md published "+published+" section", publishedSection, published)

	// Earlier published records stay intact beneath the current published one.
	floor := publishedEnd
	for _, earlier := range []string{"v0.14.0", "v0.13.1"} {
		start := strings.Index(releaseTruth, "## Published "+earlier+" release")
		end := strings.Index(releaseTruth, "## Published baseline before "+earlier+":")
		if start == -1 || end == -1 || start >= end || start < floor {
			t.Fatalf("docs/RELEASE_TRUTH_PUBLIC.md: the published %s record must remain intact beneath %s", earlier, published)
		}
		floor = end
		section := releaseTruth[start:end]
		if !strings.Contains(section, "The annotated root tag object") ||
			!strings.Contains(section, "(`refs/tags/"+earlier+"`)") ||
			!strings.Contains(section, "(`refs/tags/verify-witnessed/"+earlier+"`)") ||
			!strings.Contains(section, "both peel to the approved release commit") {
			t.Fatalf("docs/RELEASE_TRUTH_PUBLIC.md: the published %s section must keep both actual tag refs and the peel statement", earlier)
		}
		assertInstallRefsEqual(t, "docs/RELEASE_TRUTH_PUBLIC.md published "+earlier+" section", section, earlier)
	}

	citation := read(t, root, "CITATION.cff")
	if !strings.Contains(citation, `version: "`+strings.TrimPrefix(stamp, "v")+`"`) {
		t.Fatalf("CITATION.cff must match release-stamp version %s", stamp)
	}
	if !strings.Contains(citation, `date-released: "`+releaseDate+`"`) {
		t.Fatalf("CITATION.cff must match release-stamp date %s", releaseDate)
	}

	plugin := read(t, root, ".claude-plugin/plugin.json")
	if !strings.Contains(plugin, `"version": "`+strings.TrimPrefix(stamp, "v")+`"`) {
		t.Fatalf(".claude-plugin/plugin.json must match release-stamp version %s", stamp)
	}

	// CHANGELOG and docs/releases stay on the published release during this
	// stamp window; the v0.15.0 notes live in a separate draft PR and are
	// not a publication record.
	changelog := read(t, root, "CHANGELOG.md")
	releaseHeading := "## [" + strings.TrimPrefix(published, "v") + "] - 2026-11-05"
	releaseLink := "[" + strings.TrimPrefix(published, "v") + "]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/v0.14.0..." + published
	if !strings.Contains(changelog, releaseHeading) || !strings.Contains(changelog, releaseLink) {
		t.Fatalf("CHANGELOG.md must keep the %s published-release heading and compare link during the stamp window", published)
	}
	if !strings.Contains(changelog, "[Unreleased]: https://github.com/Fulcrum-Governance/Fulcrum-Boundary/compare/"+published+"...HEAD") {
		t.Fatalf("CHANGELOG.md: [Unreleased] must start from published release %s during the stamp window", published)
	}

	publishedNotes := read(t, root, "docs/releases/"+published+".md")
	normalizedPublishedNotes := strings.Join(strings.Fields(strings.ReplaceAll(publishedNotes, "\n>", "\n")), " ")
	normalizedPublishedSection := strings.Join(strings.Fields(publishedSection), " ")
	if !strings.Contains(normalizedPublishedNotes, "**Published release — ") ||
		!strings.Contains(normalizedPublishedNotes, "not a draft or prerelease") {
		t.Fatalf("docs/releases/%s.md must identify the public release state", published)
	}
	truthSmokeDate := oneAnchor(t, "public release-truth smoke date", publicInstallSmokeAnchor, normalizedPublishedSection)
	notesSmokeDate := oneAnchor(t, "published release-note smoke date", publicInstallSmokeAnchor, normalizedPublishedNotes)
	if truthSmokeDate != notesSmokeDate {
		t.Fatalf("public-install smoke date differs between release truth (%s) and published release notes (%s)", truthSmokeDate, notesSmokeDate)
	}
	for surface, body := range map[string]string{
		"docs/RELEASE_TRUTH_PUBLIC.md published section": normalizedPublishedSection,
		"published release notes":                        normalizedPublishedNotes,
	} {
		if stalePublicInstallSmoke.MatchString(body) {
			t.Fatalf("%s retains a stale claim that the published public-install smoke has not run", surface)
		}
	}
	assertInstallRefsEqual(t, "published release notes", publishedNotes, published)
}

func assertInstallRefsEqual(t *testing.T, name, body, want string) {
	t.Helper()
	refsFound := 0
	for _, ref := range canonicalInstallRefs {
		for _, match := range ref.re.FindAllStringSubmatch(body, -1) {
			refsFound++
			if got := match[1]; got != want {
				t.Errorf("%s: %s pins %s, want %s", name, ref.name, got, want)
			}
		}
	}
	if refsFound == 0 {
		t.Fatalf("%s: found zero canonical install references; guard would be vacuous", name)
	}
}

func oneAnchor(t *testing.T, name string, re *regexp.Regexp, body string) string {
	t.Helper()
	matches := re.FindAllStringSubmatch(body, -1)
	if len(matches) != 1 {
		t.Fatalf("expected exactly one %s anchor, found %d", name, len(matches))
	}
	return matches[0][1]
}

func TestREADMEDoesNotPipeUnpinnedMainInstaller(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{"README.md", "docs-site/quickstart.md"} {
		body := read(t, root, rel)
		if strings.Contains(body, "/main/scripts/") {
			t.Errorf("%s must not point the installer at the mutable main branch", rel)
		}
	}
}
