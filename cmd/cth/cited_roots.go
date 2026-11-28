package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/JamesPagetButler/confluent-trust/internal/leanlink"
	"github.com/JamesPagetButler/confluent-trust/store"
)

// citedRootsFlags holds the parsed flags for the cited-roots subcommand.
type citedRootsFlags struct {
	// out is the optional -o <path> for the markdown report.
	out string
	// jsonOut is the optional --json <path> for the machine-readable list
	// (the before-dump root set a ClosureDump run consumes).
	jsonOut string
}

// parseCitedRootsFlags parses flags for cth cited-roots:
//   - -o <path>     write the markdown report to path (default: stdout)
//   - --json <path> also write the full resolution list as JSON to path
//
// Positional arguments (inventory path + corpus root) are returned separately.
func parseCitedRootsFlags(args []string) (crf citedRootsFlags, positional []string, err error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", flagO:
			if i+1 >= len(args) {
				return citedRootsFlags{}, nil, fmt.Errorf("cited-roots: -o requires a path argument")
			}
			crf.out = args[i+1]
			i++
		case "--json":
			if i+1 >= len(args) {
				return citedRootsFlags{}, nil, fmt.Errorf("cited-roots: --json requires a path argument")
			}
			crf.jsonOut = args[i+1]
			i++
		default:
			positional = append(positional, args[i])
		}
	}
	return crf, positional, nil
}

// runCitedRoots implements `cth cited-roots <inventory.json> <lean-corpus-root> [flags]`.
//
// For every proof-bearing anchor's cited theorem name (lean_theorem,
// lean_companion_theorems, theorems[].name), resolves the fully-qualified
// declaration it names within the anchor's own proof_file, flagging any
// name that resolves to zero or more than one declaration rather than
// guessing (cartan, live-test seq6172 — ClosureDump needs real constant
// names, and a toolchain-bump reviewed-diff gate can't be built on a
// silently-wrong root list).
func runCitedRoots(args []string) error {
	crf, pos, err := parseCitedRootsFlags(args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return errors.New("cited-roots: expects two arguments: <inventory.json> <lean-corpus-root>")
	}
	invPath := pos[0]
	corpusRoot := pos[1]

	inv, err := store.LoadInventory(invPath)
	if err != nil {
		return err
	}

	theorems, warnings, err := leanlink.WalkCorpus(corpusRoot)
	if err != nil {
		return fmt.Errorf("cited-roots: walk corpus %s: %w", corpusRoot, err)
	}
	// confluent-trust#146: surface any unbalanced namespace/section/mutual
	// nest so a silently-wrong FQName (and therefore root list) can't hide
	// behind a clean exit.
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "cited-roots: warning: %s\n", w)
	}

	results := leanlink.ResolveCitedNames(inv, theorems)

	if crf.jsonOut != "" {
		data, jsonErr := json.MarshalIndent(results, "", "  ")
		if jsonErr != nil {
			return fmt.Errorf("cited-roots: marshal json: %w", jsonErr)
		}
		if writeErr := writeOutput(crf.jsonOut, string(data)+"\n"); writeErr != nil {
			return writeErr
		}
	}

	return writeOutput(crf.out, leanlink.FormatCitedNameResolutions(results))
}
