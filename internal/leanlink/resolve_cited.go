package leanlink

import (
	"fmt"
	"strings"

	"github.com/JamesPagetButler/confluent-trust/model"
)

// CitedNameStatus discriminates the outcome of resolving one anchor's cited
// theorem name against the parsed corpus, within the anchor's own proof_file.
type CitedNameStatus string

const (
	// CitedNameResolved means exactly one declaration in proof_file matches
	// the cited bare name; Resolved carries its FQName.
	CitedNameResolved CitedNameStatus = "resolved"
	// CitedNameUnresolved means no declaration in proof_file matches.
	CitedNameUnresolved CitedNameStatus = "unresolved"
	// CitedNameAmbiguous means more than one distinct FQName in proof_file
	// matches the cited bare name (e.g. the same short name declared under
	// two different reopened namespaces in the same file).
	CitedNameAmbiguous CitedNameStatus = "ambiguous"
)

// CitedNameResolution records the resolution outcome for one
// (anchor, proof_file, cited name) triple.
type CitedNameResolution struct {
	// AnchorID is the inventory anchor identifier.
	AnchorID string
	// ProofFile is the anchor's proof_file, exactly as stored.
	ProofFile string
	// CitedName is the name as it appears in the inventory (lean_theorem,
	// lean_companion_theorems, or theorems[].name) — bare, or a
	// "<module>::<theorem>" join key.
	CitedName string
	// Resolved is the fully-qualified declaration name. Populated only
	// when Status == CitedNameResolved.
	Resolved string
	// Status is one of CitedNameResolved / CitedNameUnresolved / CitedNameAmbiguous.
	Status CitedNameStatus
	// Candidates lists every distinct FQName match found, for
	// Status == CitedNameAmbiguous.
	Candidates []string
}

// ResolveCitedNames computes, for every proof-bearing anchor's cited
// theorem name, the fully-qualified declaration it resolves to within the
// anchor's own proof_file — the same within-file bare-name match Reconcile
// already performs (CTH #124), but emitting the FQName (namespace-prefixed,
// see TheoremDecl.FQName) instead of a proven/stale-ref/... classification,
// and flagging ambiguity rather than silently taking the first match the
// way Reconcile's findByName does. This is the input ClosureDump needs:
// a real constant name, not a bare identifier that may resolve to nothing
// or to more than one declaration (cartan, live-test seq6172).
//
// A "<module>::<theorem>" join key's module part is not re-validated here
// (Reconcile.joinKeyModuleMismatch already does that); only the bare
// theorem part is resolved.
//
// Output order is deterministic: anchors in inventory order, cited names
// in collectTheoremRefs order (theorems[], then lean_theorem, then
// lean_companion_theorems, each deduplicated).
func ResolveCitedNames(inv model.Inventory, theorems []TheoremDecl) []CitedNameResolution {
	var out []CitedNameResolution
	for i := range inv.Anchors {
		a := &inv.Anchors[i]
		if !isProofBearing(a) || a.ProofFile == "" {
			continue
		}
		fileTheorems := filterByFile(theorems, a.ProofFile)
		for _, ref := range collectTheoremRefs(a) {
			out = append(out, resolveOne(a.ID, a.ProofFile, ref, fileTheorems))
		}
	}
	return out
}

// resolveOne resolves a single cited name against the declarations already
// filtered to the anchor's proof_file. A candidate matches either by its
// bare written name (the common case: a bare citation against a decl
// whichever namespace it happens to sit in — Reconcile's own convention)
// or, when the citation already arrives namespace-qualified (no "::" join
// key, just Lean dots — e.g. "QBP.GaugeBosons.eigenvalue_ratios"), by an
// exact FQName match. Checking only d.Name (as Reconcile's findByName
// does) would leave every already-qualified citation unresolved, since
// TheoremDecl.Name never carries its enclosing namespace.
func resolveOne(anchorID, proofFile, ref string, fileTheorems []TheoremDecl) CitedNameResolution {
	bare := bareTheoremName(ref)
	var candidates []string
	seen := make(map[string]bool)
	for _, d := range fileTheorems {
		if d.Name != bare && d.FQName != ref {
			continue
		}
		if !seen[d.FQName] {
			seen[d.FQName] = true
			candidates = append(candidates, d.FQName)
		}
	}

	res := CitedNameResolution{AnchorID: anchorID, ProofFile: proofFile, CitedName: ref}
	switch len(candidates) {
	case 0:
		res.Status = CitedNameUnresolved
	case 1:
		res.Status = CitedNameResolved
		res.Resolved = candidates[0]
	default:
		res.Status = CitedNameAmbiguous
		res.Candidates = candidates
	}
	return res
}

// FormatCitedNameResolutions renders a slice of CitedNameResolution as a
// markdown report, grouped by status with unresolved/ambiguous surfaced
// first — those are the ones that need a human decision before a
// ClosureDump root list can be built from them.
func FormatCitedNameResolutions(results []CitedNameResolution) string {
	var b strings.Builder
	var unresolved, ambiguous, resolved []CitedNameResolution
	for _, r := range results {
		switch r.Status {
		case CitedNameUnresolved:
			unresolved = append(unresolved, r)
		case CitedNameAmbiguous:
			ambiguous = append(ambiguous, r)
		case CitedNameResolved:
			resolved = append(resolved, r)
		}
	}

	fmt.Fprintf(&b, "# Cited-name resolution\n\n")
	fmt.Fprintf(&b, "- Total cited names: %d\n", len(results))
	fmt.Fprintf(&b, "- Resolved: %d\n", len(resolved))
	fmt.Fprintf(&b, "- Unresolved: %d\n", len(unresolved))
	fmt.Fprintf(&b, "- Ambiguous: %d\n\n", len(ambiguous))

	if len(unresolved) > 0 {
		fmt.Fprint(&b, "## Unresolved\n\n")
		fmt.Fprint(&b, "| Anchor ID | proof_file | Cited name |\n|---|---|---|\n")
		for _, r := range unresolved {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", r.AnchorID, r.ProofFile, r.CitedName)
		}
		fmt.Fprint(&b, "\n")
	}

	if len(ambiguous) > 0 {
		fmt.Fprint(&b, "## Ambiguous\n\n")
		fmt.Fprint(&b, "| Anchor ID | proof_file | Cited name | Candidates |\n|---|---|---|---|\n")
		for _, r := range ambiguous {
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", r.AnchorID, r.ProofFile, r.CitedName, strings.Join(r.Candidates, ", "))
		}
		fmt.Fprint(&b, "\n")
	}

	fmt.Fprint(&b, "## Resolved\n\n")
	fmt.Fprint(&b, "| Anchor ID | proof_file | Cited name | Resolved |\n|---|---|---|---|\n")
	for _, r := range resolved {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", r.AnchorID, r.ProofFile, r.CitedName, r.Resolved)
	}
	return b.String()
}
