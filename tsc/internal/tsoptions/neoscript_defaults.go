package tsoptions

import "github.com/microsoft/TypeScript/tsc/internal/core"

// ApplyNeoscriptDefault supplies a host fallback after configuration inheritance and
// command-line overrides have been resolved. Explicit options remain authoritative.
func (p *ParsedCommandLine) ApplyNeoscriptDefault(value core.Tristate) {
	if p == nil || value == core.TSUnknown || p.CompilerOptions().NeoscriptEnabled != core.TSUnknown {
		return
	}
	options := *p.CompilerOptions()
	options.NeoscriptEnabled = value
	p.SetCompilerOptions(&options)
}
