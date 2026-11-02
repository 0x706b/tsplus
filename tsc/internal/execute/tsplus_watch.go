package execute

import (
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func (w *Watcher) tsPlusInputAffectsPath(path tspath.RootedPath) bool {
	return w.program != nil && compiler.TsPlusInputAffectsPath(w.tsPlusInputs, w.caseSensitivity().PathKey(path), w.caseSensitivity())
}

func (w *Watcher) addTsPlusWatches(dirs map[tspath.RootedDirectoryPath]bool) {
	if w.program == nil {
		return
	}
	for _, input := range w.tsPlusInputs {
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

func (w *Watcher) seenFilePaths() []tspath.RootedPath {
	var paths []tspath.RootedPath
	for path := range w.seenFiles.Keys() {
		paths = append(paths, tspath.RootedPath(path))
	}
	return paths
}
