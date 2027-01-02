// Package neoscriptbaseline keeps host-injected neoscript defaults out of inherited test presentations.
package neoscriptbaseline

import (
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/fsbaselineutil"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// Projection records resolved option provenance without changing compiler inputs or emitted files.
// Explicit neoscript fixtures are presented verbatim, including explicitly disabled fixtures.
type Projection struct {
	mu             sync.Mutex
	disabled       bool
	seen           map[*tsoptions.ParsedCommandLine]bool
	buildInfoFiles map[string]tspath.CaseSensitivity
	showConfig     bool
}

func New() *Projection {
	return &Projection{seen: make(map[*tsoptions.ParsedCommandLine]bool), buildInfoFiles: make(map[string]tspath.CaseSensitivity)}
}

func (p *Projection) Disable() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.disabled = true
}

// Observe records whether the resolved option came from the host rather than config or CLI.
func (p *Projection) Observe(config *tsoptions.ParsedCommandLine, injected bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.seen[config] {
		return
	}
	p.seen[config] = true
	options := config.CompilerOptions()
	syntheticFalse := injected && options.NeoscriptEnabled == core.TSFalse
	if options.NeoscriptEnabled != core.TSUnknown && !syntheticFalse || options.NeoscriptConfig != "" || len(options.NeoscriptTypes) != 0 {
		p.disabled = true
	}
	if syntheticFalse {
		if path := config.GetBuildInfoFileName(); path != "" {
			p.buildInfoFiles[path.AsString()] = config.CaseSensitivity()
		}
		p.showConfig = options.ShowConfig.IsTrue()
	}
}

// FormatContent projects only recorded artifacts using the captured, unmodified snapshot.
// Both artifact matching and compact-counterpart lookup follow the resolved filesystem's case rules.
func (p *Projection) FormatContent(path, text string, snapshot *fsbaselineutil.Snapshot) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.disabled {
		return text
	}
	filePath, ok := tspath.TryRootedPathFromAbsolute(path)
	if !ok {
		return text
	}
	for recorded, sensitivity := range p.buildInfoFiles {
		key := sensitivity.PathKey(filePath)
		compactKey := sensitivity.PathKey(tspath.RootedPathFromNormalized(recorded))
		if key == compactKey {
			return projectBuildInfo(text, "")
		}
		if key == sensitivity.PathKey(tspath.RootedPathFromNormalized(recorded+".readable.baseline.txt")) && snapshot != nil {
			for candidate, entry := range snapshot.Snap {
				if sensitivity.PathKey(tspath.RootedPathFromNormalized(candidate)) == compactKey {
					return projectBuildInfo(text, entry.Content)
				}
			}
		}
	}
	return text
}

type object = collections.OrderedMap[string, json.Value]

func removeFalseOption(value *object, key string, omitEmpty bool) bool {
	raw, ok := value.Get(key)
	if !ok {
		return false
	}
	var options object
	if json.Unmarshal(raw, &options) != nil {
		return false
	}
	flag, ok := options.Get("neoscriptEnabled")
	if !ok || string(flag) != "false" {
		return false
	}
	options.Delete("neoscriptEnabled")
	if options.Size() == 0 && omitEmpty {
		value.Delete(key)
	} else {
		encoded, err := json.Marshal(&options)
		if err != nil {
			panic(err)
		}
		value.Set(key, encoded)
	}
	return true
}

func projectBuildInfo(text, compact string) string {
	start := strings.IndexByte(text, '{')
	if start < 0 {
		return text
	}
	body := strings.TrimRight(text[start:], "\r\n")
	var value object
	if json.Unmarshal([]byte(body), &value) != nil || !removeFalseOption(&value, "options", true) {
		return text
	}
	if compact != "" {
		rawSize, ok := value.Get("size")
		var originalSize int
		if !ok || json.Unmarshal(rawSize, &originalSize) != nil || originalSize != len(compact) {
			return text
		}
		projected := projectBuildInfo(compact, "")
		if projected == compact {
			return text
		}
		size, _ := json.Marshal(len(projected))
		value.Set("size", size)
	}
	var encoded []byte
	var err error
	if strings.Contains(body, "\n") {
		encoded, err = json.MarshalIndent(&value, "", "  ")
	} else {
		encoded, err = json.Marshal(&value)
	}
	if err != nil {
		panic(err)
	}
	return text[:start] + string(encoded) + text[start+len(body):]
}

// Output hides only the inherited suite's public neoscript additions and synthetic showConfig option.
// Callers must retain unprojected output for semantic/incremental comparisons.
func (p *Projection) Output(text string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.disabled {
		return text
	}
	if p.showConfig {
		var value object
		trimmed := strings.TrimSpace(text)
		if json.Unmarshal([]byte(trimmed), &value) == nil && removeFalseOption(&value, "compilerOptions", false) {
			var encoded []byte
			var err error
			if strings.Contains(trimmed, "\n") {
				encoded, err = json.MarshalIndent(&value, "", "    ")
			} else {
				encoded, err = json.Marshal(&value)
			}
			if err != nil {
				panic(err)
			}
			start := strings.Index(text, trimmed)
			text = text[:start] + string(encoded) + text[start+len(trimmed):]
		}
	}
	return projectPublicOutput(text)
}
