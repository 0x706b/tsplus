package tsoptions

import "github.com/0x706b/tsplus/tsc/internal/core"

// ApplyTsPlusDefault supplies a host fallback after configuration inheritance and
// command-line overrides have been resolved. Explicit options remain authoritative.
func (p *ParsedCommandLine) ApplyTsPlusDefault(value core.Tristate) {
	if p == nil || value == core.TSUnknown || p.CompilerOptions().TsPlusEnabled != core.TSUnknown {
		return
	}
	options := *p.CompilerOptions()
	options.TsPlusEnabled = value
	p.SetCompilerOptions(&options)
}
