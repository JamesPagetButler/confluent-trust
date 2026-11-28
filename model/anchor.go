package model

import "fmt"

// TheoremRef references a single theorem inside a proof file.
// status discriminates verified / written / not_started states; the
// not_started value is the §I4 Invariant 5 phantom-artifact rule's
// declaration of intent without artifact (theorem name must not appear
// in proof_file on disk until status transitions to written).
type TheoremRef struct {
	Name     string        `json:"name"`
	Blockers string        `json:"blockers,omitempty"`
	Status   TheoremStatus `json:"status"`
}

// LibraryRef captures library-pin information for verification reproducibility.
// SHA is the immutable ground truth; ref is a human-readable tag/branch; url
// is the source URL (in case the library is forked).
type LibraryRef struct {
	Ref string `json:"ref"`
	SHA string `json:"sha"`
	URL string `json:"url,omitempty"`
}

// VerificationRecord captures the complete reproducibility context of a
// verified or partially-verified proof. Per design §5 + Invariant 2, the
// Toolchain + Libraries[*].SHA + VerifiedAt + Verifier + Result fields are
// all required when proof_state is verified or partial.
type VerificationRecord struct {
	Libraries  map[string]LibraryRef `json:"libraries"`
	Toolchain  string                `json:"toolchain"`
	VerifiedAt string                `json:"verified_at"`
	Verifier   string                `json:"verifier"`
	Result     string                `json:"result"`
}

// AdditionalVerification captures the v0.3 §E mixed-language-proof fallback:
// when a claim is verified in multiple proof languages, the primary surfaces
// at Anchor-level; additional verifications ride here.
type AdditionalVerification struct {
	Verification  *VerificationRecord `json:"verification"`
	ProofLanguage string              `json:"proof_language"`
	ProofFile     string              `json:"proof_file"`
	Theorems      []TheoremRef        `json:"theorems"`
}

// Axiom is a Tier 0 anchor: a programme's underivable assumption.
// In merged programmes an axiom may be marked Derivable=true with
// DerivedFromAxioms populated; in that case it is "stated as an axiom
// for architectural convenience" and the Validate() invariant relaxes.
type Axiom struct {
	ID                string               `json:"id"`
	Name              string               `json:"name"`
	Statement         string               `json:"statement"`
	InheritedFrom     string               `json:"inherited_from,omitempty"`
	Notes             string               `json:"notes,omitempty"`
	DerivedFromAxioms []string             `json:"derived_from_axioms,omitempty"`
	KillCondition     []KillConditionEntry `json:"kill_condition,omitempty"`
	Layer             int                  `json:"layer,omitempty"`
	Derivable         bool                 `json:"derivable"`
	DecisionState     DecisionState        `json:"decision_state,omitempty"`
}

// KillConditionEntry is one Impasse Record on a root (v0.3.4, #654 D3): the
// ledger-observable falsifier that fires the kill, plus how the open question
// would close. Array-only per confluent-trust #102 — one entry per open
// question, a single question is a one-element list. Closure is one of
// "derivation" | "measurement" | "ruling-rescope"; Discharge is required (and
// names a resolving id/issue) when Closure is derivation/measurement, and is
// legitimately absent for ruling-rescope (schema-enforced).
type KillConditionEntry struct {
	Kill         string `json:"kill"`
	Closure      string `json:"closure"`
	Discharge    string `json:"discharge,omitempty"`
	Question     string `json:"question,omitempty"`
	TriggerIssue string `json:"trigger_issue,omitempty"`
}

// MetaPrinciple is an epistemic root beyond the single meta_axiom (v0.3.4,
// #654 D3; META-*). The canonical meta_axiom is one object; further epistemic
// roots live in the top-level meta_principles list. May carry an Impasse Record.
type MetaPrinciple struct {
	ID            string               `json:"id"`
	Name          string               `json:"name"`
	Statement     string               `json:"statement"`
	Notes         string               `json:"notes,omitempty"`
	KillCondition []KillConditionEntry `json:"kill_condition,omitempty"`
	Derivable     bool                 `json:"derivable,omitempty"`
	DecisionState DecisionState        `json:"decision_state,omitempty"`
}

// Interpretation is a programme-level interpretation record (v0.3.4, #654 D3;
// INTERP-*): an interpretive/semantic claim, ProvenanceKind Philosophy (no new
// provenance_kind). Distinct from BranchInterpretation, a fork-point sub-record.
type Interpretation struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	Statement      string               `json:"statement"`
	Notes          string               `json:"notes,omitempty"`
	DerivedFrom    []string             `json:"derived_from,omitempty"`
	KillCondition  []KillConditionEntry `json:"kill_condition,omitempty"`
	ProvenanceKind ProvenanceKind       `json:"provenance_kind,omitempty"`
	DecisionState  DecisionState        `json:"decision_state,omitempty"`
}

// RetiredRecord is a root or principle retired by an editorial/re-rooting move
// (v0.3.4, #654 D3 bucket-4), kept verbatim with a dated Notes saying where its
// content went — nothing is deleted; the record is the audit trail. Used for
// both retired_axioms and retired_principles.
type RetiredRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Statement string `json:"statement,omitempty"`
	Notes     string `json:"notes"`
}

// Validate enforces the Tier 0 derivability invariant: an axiom marked
// derivable=true must list its parent axioms.
func (a Axiom) Validate() error {
	if a.ID == "" {
		return fmt.Errorf("axiom: empty id")
	}
	if a.Derivable && len(a.DerivedFromAxioms) == 0 {
		return fmt.Errorf("axiom %s: derivable=true requires derived_from_axioms", a.ID)
	}
	return nil
}

// ProofAssistant is a proof-assistant attestation on a proof or derivation
// record (confluent-trust#108 AC1 / inter#150 PA grading): which assistant
// checked the claim and a pointer to its re-executable evidence. The PA count
// is DERIVED by the engine from the evidence at EvidenceRef — never from this
// record alone; TrustCheck ("pass"/"fail") is veto-only. Richer notary-emitted
// fields ride as the evidence format (testdata/pa/), not on this ledger record.
type ProofAssistant struct {
	Assistant   string `json:"assistant"`    // lean4 | coq | agda
	EvidenceRef string `json:"evidence_ref"` // pinned, re-executable: path@sha#theorem
	TrustCheck  string `json:"trust_check"`  // pass | fail (veto-only)
}

// DerivedPrinciple is a Tier 1 named derivation, conventionally with id DERIV-*.
// It is a high-level corollary of axioms and proofs that gets a stable name
// rather than being buried in a chain.
type DerivedPrinciple struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Statement       string           `json:"statement"`
	DerivedFrom     []string         `json:"derived_from"`
	ProofAssistants []ProofAssistant `json:"proof_assistants,omitempty"`
	Layer           int              `json:"layer,omitempty"`
}

// Anchor is a Tier 1–3 node: a proof, measurement, prediction, or observation.
// Computed quantities (Domain, ResidualEntropy, ConfirmatoryInfo) are not
// stored here; package compute produces them on demand.
//
// v0.3 fields (ProvenanceKind, ProofState, ProofLanguage, Theorems,
// Verification, TheoryCitation, TheoryDOI, TheoryURL,
// AdditionalVerifications) are additive. Legacy fields (Provenance,
// ProofFile, ProofSystem, SorryCount, LeanTheorem, LeanCompanionTheorems)
// are preserved for transitional dual-field reading per design §7.
//
// v0.3.1 fields (all additive-optional, schema-change-propagation §4 minor):
// KilledBy/KilledNote/ReviewFlag formalize the disposition fields that
// landed in QBP inventory data via the additionalProperties catch-all
// (#93, flow-direction 3); FoundationBatch carries the QBP #474
// property-matrix row id for proven-foundation-theorem anchors (#96 Q1 —
// it both marks the foundation set and names the batch sign-off covering
// the anchor).
type Anchor struct {
	// Pointer fields first (8 bytes each) for optimal struct alignment.
	PredictedValue *float64            `json:"predicted_value,omitempty"`
	SorryCount     *int                `json:"sorry_count,omitempty"`
	LastTestedAt   *string             `json:"last_tested_at,omitempty"`
	DiscrepancyPct *float64            `json:"discrepancy_pct,omitempty"`
	MeasuredError  *float64            `json:"measured_error,omitempty"`
	MeasuredValue  *float64            `json:"measured_value,omitempty"`
	Verification   *VerificationRecord `json:"verification,omitempty"`
	// v0.3 sheaf trust: per-axis scores (inter#41 Decision 2).
	AxisTrust *AxisTrust `json:"axis_trust,omitempty"`
	// String fields (16 bytes each: pointer + length).
	LeanTheorem    string `json:"lean_theorem,omitempty"`
	BridgeRole     string `json:"bridge_role,omitempty"`
	TheoryURL      string `json:"theory_url,omitempty"`
	TheoryDOI      string `json:"theory_doi,omitempty"`
	ProofFile      string `json:"proof_file,omitempty"`
	InheritedAt    string `json:"inherited_at,omitempty"`
	PredictedUnit  string `json:"predicted_unit,omitempty"`
	BranchID       string `json:"branch_id,omitempty"`
	Notes          string `json:"notes,omitempty"`
	MeasuredSource string `json:"measured_source,omitempty"`
	TestableWhen   string `json:"testable_when,omitempty"`
	// v0.3.1 disposition + foundation fields (#93 / #96 Q1).
	KilledBy        string `json:"killed_by,omitempty"`
	KilledNote      string `json:"killed_note,omitempty"`
	ReviewFlag      string `json:"review_flag,omitempty"`
	FoundationBatch string `json:"foundation_batch,omitempty"`
	Description     string `json:"description"`
	InheritedFrom   string `json:"inherited_from,omitempty"`
	TheoryCitation  string `json:"theory_citation,omitempty"`
	ProofSystem     string `json:"proof_system,omitempty"`
	Name            string `json:"name"`
	ID              string `json:"id"`
	ProofLanguage   string `json:"proof_language,omitempty"`
	// v0.3 sheaf trust: locale domain identifier (Sprint 3 minimum viable locale topology).
	LocaleDomain string `json:"locale_domain,omitempty"`
	// Slice fields (24 bytes each).
	LeanCompanionTheorems   []string                 `json:"lean_companion_theorems,omitempty"`
	PredictionChain         []string                 `json:"prediction_chain"`
	AdditionalVerifications []AdditionalVerification `json:"additional_verifications,omitempty"`
	Theorems                []TheoremRef             `json:"theorems,omitempty"`
	ProofAssistants         []ProofAssistant         `json:"proof_assistants,omitempty"`
	// Small enum fields (int8/uint8) at the tail.
	Tier           Tier           `json:"tier"`
	Provenance     Provenance     `json:"provenance"`
	Status         Status         `json:"status"`
	ProvenanceKind ProvenanceKind `json:"provenance_kind,omitempty"`
	ProofState     ProofState     `json:"proof_state,omitempty"`
	// v0.3 sheaf trust: coverage-based cluster state (inter#41 Decision 2).
	ClusterState ClusterState `json:"cluster_state,omitempty"`
}

// Validate enforces anchor-level invariants.
func (a Anchor) Validate() error {
	if a.ID == "" {
		return fmt.Errorf("anchor: empty id")
	}
	if a.Tier < TierProof || a.Tier > TierPrediction {
		return fmt.Errorf("anchor %s: tier %d out of range [1,3]", a.ID, a.Tier)
	}

	// Invariant 4 (design §6): provenance_kind ∉ {"proof", "derivation"} ⟹ proof-*
	// fields absent. Restored to PR #74 form; CTH #88 P-legacy maps to theory (no
	// proof_state) by default per the design-invariant-preserving rule. Decisions-file
	// override can set provenance_kind="proof" + proof_state="written" + synthesize a
	// stub verification record for legacy P-with-proof-file anchors.
	//
	// PR #101 (9bf78a0, beekeeper-approved) added ProvenanceKindDerivation so a
	// kernel-verified derived result can show its verified Lean without over-claiming
	// provenance_kind="proof" (never eligible for PROVEN, per the enum's own comment).
	// #101 widened the JSON schema and doc/SCHEMA-GUIDE.md accordingly; this Go
	// invariant was never updated to match, so every real derivation anchor with
	// verification evidence failed Validate() (confluent-trust#144).
	if a.ProvenanceKind != ProvenanceKindProof && a.ProvenanceKind != ProvenanceKindDerivation && a.ProvenanceKind != ProvenanceKindUnknown {
		if a.ProofState != ProofStateUnknown {
			return fmt.Errorf("anchor %s: provenance_kind %s cannot carry proof_state", a.ID, a.ProvenanceKind)
		}
		if a.ProofLanguage != "" {
			return fmt.Errorf("anchor %s: provenance_kind %s cannot carry proof_language", a.ID, a.ProvenanceKind)
		}
		if len(a.Theorems) > 0 {
			return fmt.Errorf("anchor %s: provenance_kind %s cannot carry theorems", a.ID, a.ProvenanceKind)
		}
		if a.Verification != nil {
			return fmt.Errorf("anchor %s: provenance_kind %s cannot carry verification", a.ID, a.ProvenanceKind)
		}
	}

	// Invariant 3 (design §6): proof_state == "verified" ⟹ all theorems verified.
	if a.ProofState == ProofStateVerified {
		for _, t := range a.Theorems {
			if t.Status != TheoremStatusVerified {
				return fmt.Errorf("anchor %s: proof_state verified requires all theorems verified, got %s for %s", a.ID, t.Status, t.Name)
			}
		}
	}

	// Invariant 5 (inter#41 Decision 2): axis_trust values, when present, must be in [0.0, 1.0].
	if a.AxisTrust != nil {
		if err := a.AxisTrust.Validate(); err != nil {
			return fmt.Errorf("anchor %s: %w", a.ID, err)
		}
	}

	// Invariant 2 (design §6): proof_state ∈ {verified, partial} ⟹ verification non-null
	// + toolchain non-empty + each library has non-empty sha.
	if a.ProofState == ProofStateVerified || a.ProofState == ProofStatePartial {
		if a.Verification == nil {
			return fmt.Errorf("anchor %s: proof_state %s requires verification record", a.ID, a.ProofState)
		}
		if a.Verification.Toolchain == "" {
			return fmt.Errorf("anchor %s: verification requires non-empty toolchain", a.ID)
		}
		for lib, ref := range a.Verification.Libraries {
			if ref.SHA == "" {
				return fmt.Errorf("anchor %s: verification.libraries[%s] requires non-empty sha", a.ID, lib)
			}
		}
	}

	return nil
}

// Input is an underived parameter — an "eddy" in the river metaphor (§4.6).
// Its entropy contribution is 3.32 * SignificantFigures bits.
type Input struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Type               string `json:"type"`
	Status             string `json:"status"`
	Notes              string `json:"notes,omitempty"`
	SignificantFigures int    `json:"significant_figures,omitempty"`
}

// Validate enforces input-level invariants.
func (i Input) Validate() error {
	if i.ID == "" {
		return fmt.Errorf("input: empty id")
	}
	if i.Type != "input" {
		return fmt.Errorf("input %s: type must be \"input\", got %q", i.ID, i.Type)
	}
	return nil
}
