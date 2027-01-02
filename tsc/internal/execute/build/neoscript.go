package build

import (
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/execute/watchmanager"
	"github.com/microsoft/TypeScript/tsc/internal/fswatch"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func (o *Orchestrator) neoscriptInputsChanged(task *BuildTask, paths map[tspath.PathKey]fswatch.EventKind) bool {
	for path := range paths {
		if compiler.NeoscriptInputAffectsPath(task.neoscriptInputs, path, o.caseSensitivity) {
			return true
		}
	}
	return false
}

func (o *Orchestrator) addNeoscriptWatches(task *BuildTask, dirs *watchmanager.DirWatchSet) {
	for _, input := range task.neoscriptInputs {
		if input.Path == "" {
			continue
		}
		o.addProgramFileWatchDir(dirs, input.Path.Directory())
		if input.Kind == "directory" && !input.Exists {
			dirs.Set(tspath.RootedDirectoryPathFromPath(input.Path), true)
		}
	}
}
