package project

import (
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/ls/lsconv"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func newTsPlusWatch(builder *ProjectCollectionBuilder, id ID) *WatchedFiles[[]compiler.TsPlusInput] {
	workspace := builder.sessionOptions.CurrentDirectory
	sensitivity := builder.fs.fs.CaseSensitivity()
	return NewWatchedFiles("ts-plus inputs for "+string(id),
		lsproto.WatchKindCreate|lsproto.WatchKindChange|lsproto.WatchKindDelete,
		lsproto.GetClientCapabilities(builder.ctx).Workspace.DidChangeWatchedFiles.RelativePatternSupport,
		func(inputs []compiler.TsPlusInput) PatternsAndIgnored {
			var result PatternsAndIgnored
			for _, input := range inputs {
				if input.Path == "" {
					continue
				}
				path := input.Path
				// Program watches cover workspace inputs. Exact external globs
				// also cover shallow lookups without recursively watching a root
				// just because a resolver probed /node_modules.
				if !sensitivity.PathKey(workspace.AsPath()).ContainsPath(sensitivity.PathKey(path)) {
					result.patternsInsideWorkspace = append(result.patternsInsideWorkspace, path.AsString(), path.Directory().AsString())
					if input.Kind == "directory" && !input.Exists {
						result.patternsInsideWorkspace = append(result.patternsInsideWorkspace, getRecursiveGlobPattern(tspath.RootedDirectoryPathFromPath(path)))
					}
				}
			}
			return result
		})
}

func (p *Project) tsPlusInputAffectsPath(path tspath.PathKey, sensitivity tspath.CaseSensitivity) bool {
	return compiler.TsPlusInputAffectsPath(p.tsPlusInputs, path, sensitivity)
}

// Expand target events to the logical paths used as snapshot cache keys.
func (s *Snapshot) expandTsPlusInputAliases(changes FileChangeSummary) FileChangeSummary {
	for _, events := range []*collections.Set[lsproto.DocumentUri]{&changes.Changed, &changes.Deleted, &changes.Created} {
		var aliases []lsproto.DocumentUri
		for uri := range events.Keys() {
			path := uri.PathKey(s.CaseSensitivity())
			for _, project := range s.ProjectCollection.Projects() {
				for _, input := range project.tsPlusInputs {
					if input.Kind == "realpath" && input.Version != "" {
						resolved := s.CaseSensitivity().PathKey(tspath.RootedPathFromNormalized(input.Version))
						if path == resolved || path.ContainsPath(resolved) {
							aliases = append(aliases, lsconv.FileNameToDocumentURI(tspath.RootedFilePathFromPath(input.Path)))
						}
					}
				}
			}
		}
		for _, alias := range aliases {
			events.Add(alias)
		}
	}
	return changes
}

func (s *Snapshot) tsPlusInputAffectsPath(path tspath.PathKey) bool {
	for _, project := range s.ProjectCollection.Projects() {
		if project.tsPlusInputAffectsPath(path, s.CaseSensitivity()) {
			return true
		}
	}
	return false
}
