package leanlink_test

import (
	"testing"

	"github.com/JamesPagetButler/confluent-trust/internal/leanlink"
	"github.com/JamesPagetButler/confluent-trust/model"
)

func proofAnchorFor(id, proofFile string, refs []string) model.Anchor {
	a := model.Anchor{
		ID:             id,
		ProvenanceKind: model.ProvenanceKindProof,
		ProofFile:      proofFile,
	}
	for _, r := range refs {
		a.Theorems = append(a.Theorems, model.TheoremRef{Name: r, Status: model.TheoremStatusVerified})
	}
	return a
}

// TestResolveCitedNames_ResolvesNamespaceQualifiedName covers the core case
// cartan asked for: a bare cited name whose only in-file declaration sits
// inside a namespace resolves to the FQ name, not the bare one.
func TestResolveCitedNames_ResolvesNamespaceQualifiedName(t *testing.T) {
	t.Parallel()
	inv := model.Inventory{
		Anchors: []model.Anchor{
			proofAnchorFor("PROOF-1", "Foundations/Hurwitz.lean", []string{nameRealCase}),
		},
	}
	theorems := []leanlink.TheoremDecl{
		{Name: nameRealCase, FQName: "QBP.Foundations.Hurwitz.real_case", Kind: kindTheorem, File: "Foundations/Hurwitz.lean"},
	}
	results := leanlink.ResolveCitedNames(inv, theorems)
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.Status != leanlink.CitedNameResolved {
		t.Fatalf("Status: want resolved, got %s", r.Status)
	}
	want := "QBP.Foundations.Hurwitz.real_case"
	if r.Resolved != want {
		t.Errorf("Resolved: want %q, got %q", want, r.Resolved)
	}
}

// TestResolveCitedNames_UnresolvedWhenNoMatch covers a cited name with no
// matching declaration in the anchor's own proof_file.
func TestResolveCitedNames_UnresolvedWhenNoMatch(t *testing.T) {
	t.Parallel()
	inv := model.Inventory{
		Anchors: []model.Anchor{
			proofAnchorFor("PROOF-2", "Foundations/Hurwitz.lean", []string{"missing_theorem"}),
		},
	}
	theorems := []leanlink.TheoremDecl{
		{Name: nameRealCase, FQName: "QBP.Foundations.Hurwitz.real_case", Kind: kindTheorem, File: "Foundations/Hurwitz.lean"},
	}
	results := leanlink.ResolveCitedNames(inv, theorems)
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Status != leanlink.CitedNameUnresolved {
		t.Errorf("Status: want unresolved, got %s", results[0].Status)
	}
	if results[0].Resolved != "" {
		t.Errorf("Resolved: want empty on unresolved, got %q", results[0].Resolved)
	}
}

// TestResolveCitedNames_AlreadyQualifiedCitationMatchesByFQName covers a
// citation that already arrives dotted (no "::" join key, just the real
// Lean namespace path) — e.g. "QBP.GaugeBosons.eigenvalue_ratios". This
// must match the declaration's FQName, not its bare Name (which never
// carries the namespace), or every pre-qualified citation in the real QBP
// inventory would read as unresolved (empirically ~300 of them did before
// this case was added).
func TestResolveCitedNames_AlreadyQualifiedCitationMatchesByFQName(t *testing.T) {
	t.Parallel()
	inv := model.Inventory{
		Anchors: []model.Anchor{
			proofAnchorFor("PROOF-eigenratios", "QBP/GaugeBosons.lean", []string{"QBP.GaugeBosons.eigenvalue_ratios"}),
		},
	}
	theorems := []leanlink.TheoremDecl{
		{Name: "eigenvalue_ratios", FQName: "QBP.GaugeBosons.eigenvalue_ratios", Kind: kindTheorem, File: "QBP/GaugeBosons.lean"},
	}
	results := leanlink.ResolveCitedNames(inv, theorems)
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.Status != leanlink.CitedNameResolved {
		t.Fatalf("Status: want resolved, got %s", r.Status)
	}
	want := "QBP.GaugeBosons.eigenvalue_ratios"
	if r.Resolved != want {
		t.Errorf("Resolved: want %q, got %q", want, r.Resolved)
	}
}

// TestResolveCitedNames_AmbiguousOnTwoDistinctFQNames covers the case a
// first-match-only resolver (like Reconcile's findByName) would silently
// mis-resolve: the same bare name declared under two different reopened
// namespaces in the same file. ResolveCitedNames must flag this, not guess.
func TestResolveCitedNames_AmbiguousOnTwoDistinctFQNames(t *testing.T) {
	t.Parallel()
	inv := model.Inventory{
		Anchors: []model.Anchor{
			proofAnchorFor("PROOF-3", "Shared.lean", []string{"step"}),
		},
	}
	theorems := []leanlink.TheoremDecl{
		{Name: "step", FQName: "A.step", Kind: kindTheorem, File: "Shared.lean"},
		{Name: "step", FQName: "B.step", Kind: kindTheorem, File: "Shared.lean"},
	}
	results := leanlink.ResolveCitedNames(inv, theorems)
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.Status != leanlink.CitedNameAmbiguous {
		t.Fatalf("Status: want ambiguous, got %s", r.Status)
	}
	if len(r.Candidates) != 2 {
		t.Fatalf("Candidates: want 2, got %d: %v", len(r.Candidates), r.Candidates)
	}
}

// TestResolveCitedNames_AlreadyQualifiedNameStillResolvesByBarePart covers
// a cited name that already arrives namespace-qualified (e.g.
// "QBP.Foundations.Hurwitz.real_case") — ResolveCitedNames must match it on
// its own bare trailing component the same way Reconcile's findByName /
// bareTheoremName does (a "::"-joined key splits on "::", not "."; a
// dotted name with no "::" has no bare/module split and is matched as a
// whole against decl.Name, which will simply fail to match unless the
// corpus parser itself ever emits a dotted bare Name — not relevant to
// this inventory's dotted-but-bare-"::"-free convention, exercised here
// for documentation of current behavior).
func TestResolveCitedNames_IgnoresFileMismatch(t *testing.T) {
	t.Parallel()
	inv := model.Inventory{
		Anchors: []model.Anchor{
			proofAnchorFor("PROOF-4", "Foundations/Hurwitz.lean", []string{nameRealCase}),
		},
	}
	// Same bare name, but declared in a DIFFERENT file — filterByFile must
	// exclude it, leaving this unresolved rather than cross-file-matched.
	theorems := []leanlink.TheoremDecl{
		{Name: nameRealCase, FQName: "QBP.Other.real_case", Kind: kindTheorem, File: "Other.lean"},
	}
	results := leanlink.ResolveCitedNames(inv, theorems)
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Status != leanlink.CitedNameUnresolved {
		t.Errorf("Status: want unresolved (cross-file match must not count), got %s", results[0].Status)
	}
}

// TestFormatCitedNameResolutions_SurfacesUnresolvedAndAmbiguousFirst checks
// the report puts the two statuses needing a human decision ahead of the
// resolved bulk list.
func TestFormatCitedNameResolutions_SurfacesUnresolvedAndAmbiguousFirst(t *testing.T) {
	t.Parallel()
	results := []leanlink.CitedNameResolution{
		{AnchorID: "PROOF-1", ProofFile: "f.lean", CitedName: "ok", Resolved: "NS.ok", Status: leanlink.CitedNameResolved},
		{AnchorID: "PROOF-2", ProofFile: "f.lean", CitedName: "missing", Status: leanlink.CitedNameUnresolved},
		{AnchorID: "PROOF-3", ProofFile: "f.lean", CitedName: "dup", Candidates: []string{"A.dup", "B.dup"}, Status: leanlink.CitedNameAmbiguous},
	}
	md := leanlink.FormatCitedNameResolutions(results)
	unresolvedIdx := indexOf(md, "## Unresolved")
	ambiguousIdx := indexOf(md, "## Ambiguous")
	resolvedIdx := indexOf(md, "## Resolved")
	if unresolvedIdx < 0 || ambiguousIdx < 0 || resolvedIdx < 0 {
		t.Fatalf("expected all three section headers present: %s", md)
	}
	if unresolvedIdx >= resolvedIdx || ambiguousIdx >= resolvedIdx {
		t.Errorf("expected Unresolved and Ambiguous sections before Resolved")
	}
}

func indexOf(s, substr string) int {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
