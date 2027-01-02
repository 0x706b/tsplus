package execute

import (
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func (w *Watcher) neoscriptInputAffectsPath(path tspath.RootedPath) bool {
	return w.program != nil && compiler.NeoscriptInputAffectsPath(w.neoscriptInputs, w.caseSensitivity().PathKey(path), w.caseSensitivity())
}

func (w *Watcher) addNeoscriptWatches(dirs map[tspath.RootedDirectoryPath]bool) {
	if w.program == nil {
		return
	}
	for _, input := range w.neoscriptInputs {
		if input.Path == "" {
			continue
		}
		path := input.Path
		if _, exists := dirs[path.Directory()]; !exists {
			dirs[path.Directory()] = false
		}
		if input.Kind == "directory" && !input.Exists {
			dirs[tspath.RootedDirectoryPathFromPath(path)] = true
		}
	}
}
