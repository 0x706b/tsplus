package compiler

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// HasNeoscriptSemantics identifies programs whose implicit semantic edges cannot
// be represented by the ordinary module dependency graph.
func (p *Program) HasNeoscriptSemantics() bool {
	if p.Options().NeoscriptEnabled == core.TSFalse {
		return false
	}
	if p.Options().NeoscriptConfig != "" || len(p.Options().NeoscriptTypes) != 0 {
		return true
	}
	for record := range p.NeoscriptAnnotations().Declarations() {
		if !p.IsSourceFileDefaultLibrary(record.ID.File.Source.PathKey()) {
			return true
		}
	}
	for _, file := range p.GetSourceFiles() {
		if !p.IsSourceFileDefaultLibrary(file.PathKey()) && strings.Contains(file.Text(), "__neoscriptTrace") {
			return true
		}
	}
	return false
}

// RetainNeoscriptInputAliases preserves watch-only alias information for dangling
// symlinks. Realpath implementations may return the logical spelling while a
// target is absent; forgetting the previous target would miss its recreation.
func RetainNeoscriptInputAliases(inputs, previous []NeoscriptInput) []NeoscriptInput {
	missing := make(map[tspath.RootedPath]bool)
	seen := make(map[NeoscriptInput]bool)
	for _, input := range inputs {
		seen[input] = true
		if input.Path != "" && !input.Exists {
			missing[input.Path] = true
		}
	}
	for _, input := range previous {
		if input.Kind == "realpath" && input.Version != "" && missing[input.Path] {
			for _, retained := range []NeoscriptInput{input, {Kind: "file", Path: tspath.RootedPathFromNormalized(input.Version), Context: input.Context}} {
				if !seen[retained] {
					inputs = append(inputs, retained)
					seen[retained] = true
				}
			}
		}
	}
	return inputs
}

// NeoscriptInputAffectsPath includes ancestor events, such as deletion or creation
// of a directory containing a previously observed lookup. Positive directory
// probes do not make every descendant a dependency: their contents were not read.
func NeoscriptInputAffectsPath(inputs []NeoscriptInput, path tspath.PathKey, sensitivity tspath.CaseSensitivity) bool {
	for _, input := range inputs {
		if input.Path == "" {
			continue
		}
		key := sensitivity.PathKey(input.Path).RemoveTrailingDirectorySeparator()
		if path == key || path.ContainsPath(key) || input.Kind == "directory" && !input.Exists && key.ContainsPath(path) {
			return true
		}
		if input.Kind == "realpath" && input.Version != "" {
			resolved := sensitivity.PathKey(tspath.RootedPathFromNormalized(input.Version)).RemoveTrailingDirectorySeparator()
			if path == resolved || path.ContainsPath(resolved) {
				return true
			}
		}
	}
	return false
}
