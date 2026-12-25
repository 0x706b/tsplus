package build

import (
	"github.com/0x706b/tsplus/tsc/internal/compiler"
	"github.com/0x706b/tsplus/tsc/internal/execute/watchmanager"
	"github.com/0x706b/tsplus/tsc/internal/fswatch"
	"github.com/0x706b/tsplus/tsc/internal/tspath"
)

func (o *Orchestrator) tsPlusInputsChanged(task *BuildTask, paths map[tspath.PathKey]fswatch.EventKind) bool {
	for path := range paths {
		if compiler.TsPlusInputAffectsPath(task.tsPlusInputs, path, o.caseSensitivity) {
			return true
		}
	}
	return false
}

func (o *Orchestrator) addTsPlusWatches(task *BuildTask, dirs *watchmanager.DirWatchSet) {
	for _, input := range task.tsPlusInputs {
		if input.Path == "" {
			continue
		}
		o.addProgramFileWatchDir(dirs, input.Path.Directory())
		if input.Kind == "directory" && !input.Exists {
			dirs.Set(tspath.RootedDirectoryPathFromPath(input.Path), true)
		}
	}
}
