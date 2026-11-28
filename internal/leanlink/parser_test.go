package leanlink_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JamesPagetButler/confluent-trust/internal/leanlink"
)

func TestParseLeanFile_SingleDeclaration(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.lean")
	src := `theorem foo : 1 + 1 = 2 := by ring`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(decls))
	}
	d := decls[0]
	if d.Name != "foo" {
		t.Errorf("Name: want foo, got %q", d.Name)
	}
	if d.Kind != kindTheorem {
		t.Errorf("Kind: want theorem, got %q", d.Kind)
	}
	if d.SorryCount != 0 {
		t.Errorf("SorryCount: want 0, got %d", d.SorryCount)
	}
	if d.Line != 1 {
		t.Errorf("Line: want 1, got %d", d.Line)
	}
}

func TestParseLeanFile_SorryCountMultiple(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "multi.lean")
	src := `theorem bar : True ∧ True := by
  constructor
  · sorry
  · sorry
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(decls))
	}
	if decls[0].SorryCount != 2 {
		t.Errorf("SorryCount: want 2, got %d", decls[0].SorryCount)
	}
}

func TestParseLeanFile_SkipSorriesInLineComments(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "comments.lean")
	src := `-- This is not a sorry: sorry in a line comment
theorem baz : 1 = 1 := by
  rfl -- also not a sorry here
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(decls))
	}
	if decls[0].SorryCount != 0 {
		t.Errorf("SorryCount: want 0 (sorry only in comments), got %d", decls[0].SorryCount)
	}
}

func TestParseLeanFile_SkipSorriesInBlockComments(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "block.lean")
	src := `/- This block comment says sorry -/
theorem qux : 2 = 2 := by
  /- another sorry inside a block comment -/
  rfl
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(decls))
	}
	if decls[0].SorryCount != 0 {
		t.Errorf("SorryCount: want 0 (sorry only in block comments), got %d", decls[0].SorryCount)
	}
}

func TestParseLeanFile_MultipleDeclarations(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "multi_decl.lean")
	src := `theorem alpha : True := trivial
lemma beta : 1 = 1 := rfl
def gamma := 42
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 3 {
		t.Fatalf("expected 3 decls, got %d", len(decls))
	}
	wantNames := []string{"alpha", "beta", "gamma"}
	for i, d := range decls {
		if d.Name != wantNames[i] {
			t.Errorf("decl[%d].Name: want %q, got %q", i, wantNames[i], d.Name)
		}
	}
}

func TestParseLeanFile_UnicodeSubscriptsStayDistinct(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "subscripts.lean")
	// CTH #125: B₁/B₂/B₃ used to all truncate to "Segre4SliceWitness.B".
	src := `def Segre4SliceWitness.B₁ := 1
def Segre4SliceWitness.B₂ := 2
def Segre4SliceWitness.B₃ := 3
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 3 {
		t.Fatalf("expected 3 decls, got %d: %v", len(decls), decls)
	}
	wantNames := []string{
		"Segre4SliceWitness.B₁",
		"Segre4SliceWitness.B₂",
		"Segre4SliceWitness.B₃",
	}
	seen := make(map[string]bool, len(decls))
	for _, d := range decls {
		seen[d.Name] = true
	}
	for _, want := range wantNames {
		if !seen[want] {
			t.Errorf("expected distinct declaration %q, got names: %v", want, decls)
		}
	}
	if len(seen) != 3 {
		t.Errorf("expected 3 distinct names (no subscript collapse), got %d: %v", len(seen), seen)
	}
}

func TestParseLeanFile_AxiomUsagesAcceptUnicodeSubscripts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "axioms.lean")
	// Harlequin's §I4 on #128: reAxiomDecl had the same ASCII-only class as
	// reDeclStart, but no test exercised it at all, so a mutant reverting
	// reAxiomDecl to the old class still passed every test in this package.
	src := `theorem uses_axioms : True := trivial
axiom ax₁ : True
axiom ax₂ : True
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d: %v", len(decls), decls)
	}
	want := []string{"ax₁", "ax₂"}
	got := decls[0].AxiomUsages
	if len(got) != len(want) {
		t.Fatalf("AxiomUsages: want %v, got %v", want, got)
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("AxiomUsages[%d]: want %q, got %q", i, w, got[i])
		}
	}
}

// TestParseLeanFile_FQNameFromNamespace exercises cartan's seq6172 ask: a
// theorem declared inside `namespace X.Y ... end X.Y` must carry its fully
// qualified name (X.Y.theorem), not just the bare identifier written after
// the keyword, so ClosureDump can be given a real constant name.
func TestParseLeanFile_FQNameFromNamespace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "ns.lean")
	src := `namespace QBP.Foundations.Hurwitz

theorem real_case : True := trivial

end QBP.Foundations.Hurwitz
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(decls))
	}
	if decls[0].Name != nameRealCase {
		t.Errorf("Name: want real_case, got %q", decls[0].Name)
	}
	want := "QBP.Foundations.Hurwitz.real_case"
	if decls[0].FQName != want {
		t.Errorf("FQName: want %q, got %q", want, decls[0].FQName)
	}
}

// TestParseLeanFile_FQNameNoNamespaceEqualsName covers the no-namespace
// case: FQName must equal Name, not gain a stray leading dot.
func TestParseLeanFile_FQNameNoNamespaceEqualsName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "bare.lean")
	src := `theorem standalone : True := trivial`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(decls))
	}
	if decls[0].FQName != decls[0].Name {
		t.Errorf("FQName: want equal to Name (%q), got %q", decls[0].Name, decls[0].FQName)
	}
}

// TestParseLeanFile_FQNameSectionDoesNotPrefix covers the distinction that
// gave rise to this feature: a `section` block (even a named one) never
// contributes to FQName — only `namespace` does. A regression here would
// silently mislabel every theorem inside a named section.
func TestParseLeanFile_FQNameSectionDoesNotPrefix(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "section.lean")
	src := `namespace QBP.Foundations

section Instances

theorem inside_section : True := trivial

end Instances

theorem after_section : True := trivial

end QBP.Foundations
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 2 {
		t.Fatalf("expected 2 decls, got %d: %v", len(decls), decls)
	}
	want := "QBP.Foundations.inside_section"
	if decls[0].FQName != want {
		t.Errorf("decl[0].FQName: want %q, got %q", want, decls[0].FQName)
	}
	want = "QBP.Foundations.after_section"
	if decls[1].FQName != want {
		t.Errorf("decl[1].FQName: want %q, got %q", want, decls[1].FQName)
	}
}

// TestParseLeanFile_CommentLineStartingWithSectionIsIgnored covers
// confluent-trust#146: a block-comment line that happens to start with
// "section" (the real shape found in QBP's CrystalHosting.lean:1823) must
// not push a phantom section frame — the block/section/end scan now reads
// the comment-stripped line, not the raw one.
func TestParseLeanFile_CommentLineStartingWithSectionIsIgnored(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "comment_section.lean")
	src := `namespace QBP.Foundations

/-! Some prose.
section proves the algebraic core of that statement, not a real section.
-/

theorem real_case : True := trivial

end QBP.Foundations
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, warnings, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings: want none, got %v", warnings)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d: %v", len(decls), decls)
	}
	want := "QBP.Foundations.real_case"
	if decls[0].FQName != want {
		t.Errorf("FQName: want %q, got %q", want, decls[0].FQName)
	}
}

// TestParseLeanFile_CommentLineStartingWithEndIsIgnored covers
// confluent-trust#146's second real shape (InFlightAlgebra.lean:559): a
// block-comment line starting with "end" must not pop the real enclosing
// namespace early.
func TestParseLeanFile_CommentLineStartingWithEndIsIgnored(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "comment_end.lean")
	src := `namespace QBP.Foundations

/-! Some prose about the flow.  This
end is strictly the membership statement, not a real end. -/

theorem real_case : True := trivial

end QBP.Foundations
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, warnings, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings: want none, got %v", warnings)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d: %v", len(decls), decls)
	}
	want := "QBP.Foundations.real_case"
	if decls[0].FQName != want {
		t.Errorf("FQName: want %q, got %q", want, decls[0].FQName)
	}
}

// TestParseLeanFile_NoncomputableSectionFramedOnItsOwn covers
// confluent-trust#146: `noncomputable section` was previously unframed, so
// its `end` popped the enclosing namespace instead of a frame of its own.
func TestParseLeanFile_NoncomputableSectionFramedOnItsOwn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "noncomputable_section.lean")
	src := `namespace QBP.Foundations

noncomputable section

theorem inside_noncomputable : True := trivial

end

theorem after_noncomputable : True := trivial

end QBP.Foundations
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, warnings, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings: want none, got %v", warnings)
	}
	if len(decls) != 2 {
		t.Fatalf("expected 2 decls, got %d: %v", len(decls), decls)
	}
	want := "QBP.Foundations.inside_noncomputable"
	if decls[0].FQName != want {
		t.Errorf("decl[0].FQName: want %q, got %q", want, decls[0].FQName)
	}
	want = "QBP.Foundations.after_noncomputable"
	if decls[1].FQName != want {
		t.Errorf("decl[1].FQName: want %q, got %q", want, decls[1].FQName)
	}
}

// TestParseLeanFile_MutualFramedOnItsOwn covers confluent-trust#146's other
// unframed opener: `mutual` must get its own frame so its `end` doesn't
// close the enclosing namespace early.
func TestParseLeanFile_MutualFramedOnItsOwn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "mutual.lean")
	src := `namespace QBP.Foundations

mutual
theorem mutual_a : True := trivial
theorem mutual_b : True := trivial
end

theorem after_mutual : True := trivial

end QBP.Foundations
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, warnings, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings: want none, got %v", warnings)
	}
	if len(decls) != 3 {
		t.Fatalf("expected 3 decls, got %d: %v", len(decls), decls)
	}
	wantNames := []string{
		"QBP.Foundations.mutual_a",
		"QBP.Foundations.mutual_b",
		"QBP.Foundations.after_mutual",
	}
	for i, want := range wantNames {
		if decls[i].FQName != want {
			t.Errorf("decl[%d].FQName: want %q, got %q", i, want, decls[i].FQName)
		}
	}
}

// TestParseLeanFile_UnbalancedNamespaceWarnsAtEOF covers confluent-trust#146:
// a namespace left open at EOF must fail loudly (a warning), not silently.
func TestParseLeanFile_UnbalancedNamespaceWarnsAtEOF(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "unbalanced.lean")
	src := `namespace QBP.Foundations

theorem onlyDecl : True := trivial
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, warnings, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d: %v", len(decls), decls)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning for the still-open namespace, got %d: %v", len(warnings), warnings)
	}
}

// TestParseLeanFile_StrayEndWarns covers confluent-trust#146: an `end` with
// nothing open to close must warn, not silently no-op.
func TestParseLeanFile_StrayEndWarns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "stray_end.lean")
	src := `theorem oneDecl : True := trivial

end
`
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, warnings, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 1 {
		t.Fatalf("expected 1 decl, got %d: %v", len(decls), decls)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning for the stray end, got %d: %v", len(warnings), warnings)
	}
}

func TestWalkCorpus_FindsAllTheorems(t *testing.T) {
	t.Parallel()
	// Use the checked-in testdata/lean fixture corpus.
	corpusRoot := "../../testdata/lean"
	decls, _, err := leanlink.WalkCorpus(corpusRoot)
	if err != nil {
		t.Fatalf("WalkCorpus: %v", err)
	}
	// We expect to find at least 4 theorems across the fixture files.
	if len(decls) < 4 {
		t.Errorf("WalkCorpus: expected >= 4 theorems, got %d", len(decls))
	}
	// Verify known theorems are present.
	names := make(map[string]bool, len(decls))
	for _, d := range decls {
		names[d.Name] = true
	}
	for _, want := range []string{"hurwitz_theorem", "sedenion_assoc", "phantom_proof", "unreferenced_orphan"} {
		if !names[want] {
			t.Errorf("WalkCorpus: expected theorem %q to be found", want)
		}
	}
}

func TestWalkCorpus_SedenionHasOneSorry(t *testing.T) {
	t.Parallel()
	corpusRoot := "../../testdata/lean"
	decls, _, err := leanlink.WalkCorpus(corpusRoot)
	if err != nil {
		t.Fatalf("WalkCorpus: %v", err)
	}
	for _, d := range decls {
		if d.Name == "sedenion_assoc" {
			if d.SorryCount != 1 {
				t.Errorf("sedenion_assoc: SorryCount want 1, got %d", d.SorryCount)
			}
			return
		}
	}
	t.Error("sedenion_assoc not found in corpus")
}

// TestParseLeanFile_AbbrevAndStructureKinds exercises confluent-trust#130:
// abbrev and structure must be recognized as declaration kinds (so a
// provenance-kind mismatch against them is detectable at all), and must
// never be confused with theorem/lemma.
func TestParseLeanFile_AbbrevAndStructureKinds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.lean")
	src := "abbrev T_O := Nat\n\nstructure Foo where\n  x : Nat\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, _, err := leanlink.ParseLeanFile(path, dir)
	if err != nil {
		t.Fatalf("ParseLeanFile: %v", err)
	}
	if len(decls) != 2 {
		t.Fatalf("expected 2 decls, got %d: %v", len(decls), decls)
	}
	if decls[0].Name != "T_O" || decls[0].Kind != "abbrev" {
		t.Errorf("decl 0: want T_O/abbrev, got %s/%s", decls[0].Name, decls[0].Kind)
	}
	if decls[1].Name != "Foo" || decls[1].Kind != "structure" {
		t.Errorf("decl 1: want Foo/structure, got %s/%s", decls[1].Name, decls[1].Kind)
	}
}
