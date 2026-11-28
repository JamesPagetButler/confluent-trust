// Package leanlink provides a regex-based Lean 4 corpus parser and
// cross-reference reconciler for the cth lean-link subcommand (CTH #54).
//
// Stdlib-only: no Lean toolchain dependency at parse time.
package leanlink

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// TheoremDecl captures one declaration found in a .lean file.
type TheoremDecl struct {
	// Name is the theorem / lemma / example / def / abbrev / structure identifier,
	// exactly as written after the keyword (no enclosing namespace prefix).
	Name string
	// FQName is Name prefixed with every enclosing `namespace ... end` block
	// active at the declaration (dot-joined), per Lean 4's actual naming rule
	// (`section` blocks do NOT contribute a prefix). Equal to Name when no
	// namespace is open. Best-effort: a namespace/end this file's own parser
	// cannot see (e.g. opened in an included file) is not reflected.
	FQName string
	// Kind is one of "theorem", "lemma", "example", "def", "abbrev", or
	// "structure". Only "theorem" and "lemma" count as an actual proof
	// obligation (see isProofKind in reconcile.go, confluent-trust#130).
	Kind string
	// File is the path relative to the corpus root.
	File string
	// AxiomUsages lists identifiers declared with the axiom keyword inside
	// the theorem body (best-effort; not a full elaboration).
	AxiomUsages []string
	// Line is the 1-indexed line where the declaration starts.
	Line int
	// SorryCount is the count of sorry tokens in the theorem body
	// (comment text excluded).
	SorryCount int
}

var (
	// reDeclStart matches the start of a theorem/lemma/example/def/abbrev/
	// structure declaration. Group 1 = kind, group 2 = name. abbrev and
	// structure were added (confluent-trust#130) so a statement declaration
	// sharing a discharge anchor's name is visible to the reconciler and can
	// be flagged as a provenance-kind mismatch, rather than silently
	// invisible to WalkCorpus. The name class uses \p{L}/\p{N} rather than
	// ASCII ranges so Lean identifiers carrying Unicode subscripts (B₁, B₂,
	// ...) or Greek letters parse as distinct names instead of truncating at
	// the first non-ASCII rune (CTH #125).
	reDeclStart = regexp.MustCompile(`(?m)^\s*(theorem|lemma|example|def|abbrev|structure)\s+([\p{L}_][\p{L}\p{N}_'.!?]*)`)

	// reSorry matches the sorry keyword as a whole word.
	reSorry = regexp.MustCompile(`\bsorry\b`)

	// reAxiomDecl matches an inline axiom declaration and captures the name.
	// Group 1 = axiom name. Same Unicode-aware class as reDeclStart (CTH #125).
	reAxiomDecl = regexp.MustCompile(`\baxiom\s+([\p{L}_][\p{L}\p{N}_'.!?]*)`)

	// reNamespaceStart matches a `namespace Foo.Bar` line. Group 1 = the
	// (possibly dotted) namespace name. Namespace blocks prefix every
	// declaration inside them with their name, per Lean 4 naming rules.
	reNamespaceStart = regexp.MustCompile(`^\s*namespace\s+(\S+)`)

	// reSectionStart matches a `section` or `section Foo` line. Group 1 is
	// the optional section name (unused for FQ naming: unlike namespace,
	// section does NOT prefix declaration names in Lean 4 — it only scopes
	// `variable`/`include`). Tracked anyway so its matching `end` pops the
	// right frame instead of a still-open namespace's. Checked against the
	// comment-stripped line, and after reNoncomputableSection, so a plain
	// `noncomputable section` line isn't double-matched (it isn't: this
	// pattern requires "section" at the very start, which "noncomputable
	// section" never is — the explicit regex is for clarity, not disambiguation).
	reSectionStart = regexp.MustCompile(`^\s*section\b\s*(\S*)`)

	// reNoncomputableSection matches a `noncomputable section` line, which
	// opens an unnamed block like a plain `section` (confluent-trust#146:
	// this opener was previously unframed, so its `end` popped whatever
	// namespace/section happened to be open instead of a frame of its own).
	reNoncomputableSection = regexp.MustCompile(`^\s*noncomputable\s+section\b`)

	// reMutualStart matches a `mutual` block opener, which — like
	// `noncomputable section` — opens an unnamed block whose `end` must pop
	// a frame of its own, not an enclosing namespace's (confluent-trust#146).
	reMutualStart = regexp.MustCompile(`^\s*mutual\b`)

	// reBlockEnd matches an `end` or `end Foo.Bar` line closing the most
	// recently opened namespace, section, noncomputable-section, or mutual
	// block.
	reBlockEnd = regexp.MustCompile(`^\s*end\b`)
)

// nsFrame is one open namespace/section/noncomputable-section/mutual block
// tracked while scanning a file top-to-bottom. isNamespace distinguishes
// namespace from the other three, since only a namespace block contributes
// to FQName. label is a human-readable description of the block, used only
// in an unbalanced-stack parse warning.
type nsFrame struct {
	name        string
	label       string
	isNamespace bool
}

// fqNameFor joins every open namespace frame's name (dot-joined, in nesting
// order) with declName. Section frames on the stack are skipped — they
// never prefix a declaration's name. Returns declName unchanged when no
// namespace is open.
func fqNameFor(stack []nsFrame, declName string) string {
	var parts []string
	for _, f := range stack {
		if f.isNamespace {
			parts = append(parts, f.name)
		}
	}
	if len(parts) == 0 {
		return declName
	}
	return strings.Join(parts, ".") + "." + declName
}

// ParseLeanFile parses one .lean file and returns all TheoremDecl entries,
// plus any parse warnings (confluent-trust#146: an unbalanced
// namespace/section/noncomputable-section/mutual nest, or a stray `end`
// with nothing open to close). corpusRoot is used to compute the relative
// File path in each TheoremDecl and in any warning.
func ParseLeanFile(path string, corpusRoot string) ([]TheoremDecl, []string, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- path is corpus-relative; no user-supplied traversal risk
	if err != nil {
		return nil, nil, fmt.Errorf("leanlink: read %s: %w", path, err)
	}

	rel, err := filepath.Rel(corpusRoot, path)
	if err != nil {
		rel = path
	}

	lines := splitLines(string(data))
	// Strip comments from lines before sorry/axiom counting.
	stripped := stripComments(lines)

	// Find all declaration start positions, tracking the open
	// namespace/section stack so each declaration can carry its FQName.
	// The four block openers and `end` are matched against the
	// comment-stripped line (confluent-trust#146): matching the raw line
	// let a comment line that happened to start with "section" or "end"
	// push or pop a phantom frame (real cases: QBP's CrystalHosting.lean:1823,
	// InFlightAlgebra.lean:559). reDeclStart still matches the raw line,
	// unaffected by this fix and not in #146's scope.
	type declPos struct {
		kind   string
		name   string
		fqName string
		line   int // 0-indexed
	}

	var positions []declPos
	var warnings []string
	var nsStack []nsFrame
	for i, line := range lines {
		sline := stripped[i]
		if reNoncomputableSection.MatchString(sline) {
			nsStack = append(nsStack, nsFrame{isNamespace: false, label: "noncomputable section"})
			continue
		}
		if reMutualStart.MatchString(sline) {
			nsStack = append(nsStack, nsFrame{isNamespace: false, label: "mutual"})
			continue
		}
		if m := reNamespaceStart.FindStringSubmatch(sline); m != nil {
			nsStack = append(nsStack, nsFrame{name: m[1], isNamespace: true, label: "namespace " + m[1]})
			continue
		}
		if m := reSectionStart.FindStringSubmatch(sline); m != nil {
			label := "section"
			if m[1] != "" {
				label = "section " + m[1]
			}
			nsStack = append(nsStack, nsFrame{name: m[1], isNamespace: false, label: label})
			continue
		}
		if reBlockEnd.MatchString(sline) {
			if len(nsStack) == 0 {
				warnings = append(warnings, fmt.Sprintf("%s:%d: end with no open namespace/section/mutual block to close", rel, i+1))
				continue
			}
			nsStack = nsStack[:len(nsStack)-1]
			continue
		}
		if m := reDeclStart.FindStringSubmatch(line); m != nil {
			positions = append(positions, declPos{kind: m[1], name: m[2], fqName: fqNameFor(nsStack, m[2]), line: i})
		}
	}
	if len(nsStack) > 0 {
		open := make([]string, len(nsStack))
		for i, f := range nsStack {
			open[i] = f.label
		}
		warnings = append(warnings, fmt.Sprintf("%s: %d block(s) still open at EOF: %s", rel, len(nsStack), strings.Join(open, ", ")))
	}

	decls := make([]TheoremDecl, 0, len(positions))
	for idx, pos := range positions {
		// Body = stripped lines from declaration start up to (but not including)
		// the next top-level declaration, or end of file.
		bodyEnd := len(stripped)
		if idx+1 < len(positions) {
			bodyEnd = positions[idx+1].line
		}
		body := strings.Join(stripped[pos.line:bodyEnd], "\n")

		sorryCount := len(reSorry.FindAllString(body, -1))

		var axiomUsages []string
		for _, m := range reAxiomDecl.FindAllStringSubmatch(body, -1) {
			axiomUsages = append(axiomUsages, m[1])
		}

		decls = append(decls, TheoremDecl{
			Name:        pos.name,
			FQName:      pos.fqName,
			Kind:        pos.kind,
			File:        rel,
			Line:        pos.line + 1, // convert to 1-indexed
			SorryCount:  sorryCount,
			AxiomUsages: axiomUsages,
		})
	}

	return decls, warnings, nil
}

// WalkCorpus walks corpusRoot for .lean files and returns all TheoremDecl
// entries, plus every file's parse warnings (confluent-trust#146; see
// ParseLeanFile). Skips .lake/, .git/, and lake-manifest.json.
func WalkCorpus(corpusRoot string) ([]TheoremDecl, []string, error) {
	var all []TheoremDecl
	var warnings []string
	err := filepath.WalkDir(corpusRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".lake" || name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if name == "lake-manifest.json" {
			return nil
		}
		if !strings.HasSuffix(name, ".lean") {
			return nil
		}
		decls, w, err := ParseLeanFile(path, corpusRoot)
		if err != nil {
			return err
		}
		all = append(all, decls...)
		warnings = append(warnings, w...)
		return nil
	})
	return all, warnings, err
}

// splitLines splits src into individual lines, preserving empty lines.
func splitLines(src string) []string {
	scanner := bufio.NewScanner(strings.NewReader(src))
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines
}

// stripComments removes Lean comment text from a slice of lines.
// Line comments (-- to end of line) and block comments (/- ... -/) are
// replaced with whitespace so line numbering is preserved.
func stripComments(lines []string) []string {
	out := make([]string, len(lines))
	inBlock := false
	for i, line := range lines {
		var sb strings.Builder
		j := 0
		for j < len(line) {
			if inBlock {
				// Look for end of block comment.
				if j+1 < len(line) && line[j] == '-' && line[j+1] == '/' {
					inBlock = false
					j += 2
					continue
				}
				sb.WriteByte(' ')
				j++
				continue
			}
			// Not in block: look for comment starts.
			if j+1 < len(line) && line[j] == '-' && line[j+1] == '-' {
				// Line comment: skip rest of line.
				break
			}
			if j+1 < len(line) && line[j] == '/' && line[j+1] == '-' {
				inBlock = true
				j += 2
				continue
			}
			sb.WriteByte(line[j])
			j++
		}
		out[i] = sb.String()
	}
	return out
}
