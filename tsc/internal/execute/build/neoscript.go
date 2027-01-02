package build

import (
	"github.com/0x706b/neoscript/tsc/internal/compiler"
	"github.com/0x706b/neoscript/tsc/internal/execute/watchmanager"
	"github.com/0x706b/neoscript/tsc/internal/fswatch"
	"github.com/0x706b/neoscript/tsc/internal/tspath"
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
