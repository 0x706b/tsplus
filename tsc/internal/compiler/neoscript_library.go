package compiler

import "github.com/microsoft/TypeScript/tsc/internal/core"

func (p *fileLoader) addNeoscriptLibraryTask() {
	options := p.opts.Config.CompilerOptions()
	if options.NeoscriptEnabled == core.TSFalse {
		return
	}
	for _, lib := range options.Lib {
		if lib == "lib.neoscript.d.ts" || lib == "neoscript" {
			return
		}
	}
	lib := p.pathForLibFile("lib.neoscript.d.ts")
	p.addRootTask(lib.path, lib, &FileIncludeReason{kind: fileIncludeKindLibFile, isDefaultLib: true})
}
