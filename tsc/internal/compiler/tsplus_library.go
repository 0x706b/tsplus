package compiler

import "github.com/microsoft/TypeScript/tsc/internal/core"

func (p *fileLoader) addTsPlusLibraryTask() {
	options := p.opts.Config.CompilerOptions()
	if options.TsPlusEnabled == core.TSFalse {
		return
	}
	for _, lib := range options.Lib {
		if lib == "lib.tsplus.d.ts" || lib == "tsplus" {
			return
		}
	}
	lib := p.pathForLibFile("lib.tsplus.d.ts")
	p.addRootTask(lib.path, lib, &FileIncludeReason{kind: fileIncludeKindLibFile, isDefaultLib: true})
}
