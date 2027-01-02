package project

import (
	"cmp"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/ls/lsconv"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
)

// NeoscriptWatchInput is a read-only, detached filesystem watch record derived from
// a project's retained neoscript inputs, configuration, membership scopes, and symlinks.
type NeoscriptWatchInput struct {
	Kind      string            `json:"kind"`
	Path      tspath.RootedPath `json:"path"`
	Exists    *bool             `json:"exists,omitempty"`
	Target    tspath.RootedPath `json:"target,omitempty"`
	Recursive *bool             `json:"recursive,omitempty"`
}

type neoscriptWatchInputKey struct {
	kind      string
	path      tspath.RootedPath
	hasExists bool
	exists    bool
	target    tspath.RootedPath
	hasRec    bool
	recursive bool
}

type neoscriptWatchInputCollector struct {
	seen  map[neoscriptWatchInputKey]struct{}
	items []NeoscriptWatchInput
}

func newNeoscriptWatchInputCollector() *neoscriptWatchInputCollector {
	return &neoscriptWatchInputCollector{seen: make(map[neoscriptWatchInputKey]struct{})}
}

func (c *neoscriptWatchInputCollector) addFile(path tspath.RootedPath, exists bool) {
	if path == "" {
		return
	}
	key := neoscriptWatchInputKey{kind: "file", path: path, hasExists: true, exists: exists}
	if _, ok := c.seen[key]; ok {
		return
	}
	c.seen[key] = struct{}{}
	c.items = append(c.items, NeoscriptWatchInput{Kind: "file", Path: path, Exists: new(exists)})
}

func (c *neoscriptWatchInputCollector) addDirectory(path tspath.RootedPath, exists bool) {
	if path == "" {
		return
	}
	key := neoscriptWatchInputKey{kind: "directory", path: path, hasExists: true, exists: exists}
	if _, ok := c.seen[key]; ok {
		return
	}
	c.seen[key] = struct{}{}
	c.items = append(c.items, NeoscriptWatchInput{Kind: "directory", Path: path, Exists: new(exists)})
}

func (c *neoscriptWatchInputCollector) addAlias(path, target tspath.RootedPath) {
	if path == "" || target == "" || path == target {
		return
	}
	key := neoscriptWatchInputKey{kind: "alias", path: path, target: target}
	if _, ok := c.seen[key]; ok {
		return
	}
	c.seen[key] = struct{}{}
	c.items = append(c.items, NeoscriptWatchInput{Kind: "alias", Path: path, Target: target})
}

func (c *neoscriptWatchInputCollector) addMembership(path tspath.RootedPath, recursive bool) {
	if path == "" {
		return
	}
	key := neoscriptWatchInputKey{kind: "membership", path: path, hasRec: true, recursive: recursive}
	if _, ok := c.seen[key]; ok {
		return
	}
	c.seen[key] = struct{}{}
	c.items = append(c.items, NeoscriptWatchInput{Kind: "membership", Path: path, Recursive: new(recursive)})
}

func (c *neoscriptWatchInputCollector) addInputs(inputs []compiler.NeoscriptInput) {
	for _, input := range inputs {
		if input.Path == "" {
			continue
		}
		switch input.Kind {
		case "read", "file":
			c.addFile(input.Path, input.Exists)
		case "directory":
			c.addDirectory(input.Path, input.Exists)
		case "realpath":
			if input.Version != "" {
				target := tspath.RootedPathFromNormalized(input.Version)
				if target != input.Path {
					c.addAlias(input.Path, target)
				}
			}
		}
	}
}

func (c *neoscriptWatchInputCollector) addFileWithAlias(fs vfs.FS, path tspath.RootedFilePath, existsHint *bool) {
	if path == "" {
		return
	}
	exists := true
	if existsHint != nil {
		exists = *existsHint
	} else if fs != nil {
		exists = fs.FileExists(path)
	}
	c.addFile(path.AsPath(), exists)
	if fs != nil {
		if resolved := resolveInputRealpath(fs, path.AsPath(), exists); resolved != path.AsPath() {
			c.addAlias(path.AsPath(), resolved)
			c.addFile(resolved, exists)
		}
	}
}

func (c *neoscriptWatchInputCollector) finish() []NeoscriptWatchInput {
	slices.SortFunc(c.items, compareNeoscriptWatchInputs)
	return c.items
}

func compareBoolPtr(a, b *bool) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	if *a == *b {
		return 0
	}
	if !*a && *b {
		return -1
	}
	return 1
}

func compareNeoscriptWatchInputs(a, b NeoscriptWatchInput) int {
	if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Path, b.Path); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Target, b.Target); c != 0 {
		return c
	}
	if c := compareBoolPtr(a.Exists, b.Exists); c != 0 {
		return c
	}
	return compareBoolPtr(a.Recursive, b.Recursive)
}

// resolveInputRealpathWith resolves path directly when it exists, or resolves its
// nearest existing parent and preserves the unresolved suffix for missing leaves.
func resolveInputRealpathWith(
	path tspath.RootedPath,
	exists bool,
	dirExists func(tspath.RootedDirectoryPath) bool,
	realpath func(tspath.RootedPath) tspath.RootedPath,
) tspath.RootedPath {
	resolved := realpath(path)
	if exists || resolved != path {
		return resolved
	}
	for directory := path.Directory(); ; {
		if dirExists(directory) {
			suffix, ok := path.RelativeTo(directory)
			if !ok {
				return path
			}
			parent := tspath.RootedDirectoryPathFromNormalized(realpath(directory.AsPath()).AsString())
			return parent.ResolveRelativeFile(suffix).AsPath()
		}
		parent := directory.AsPath().Directory()
		if parent == directory {
			return path
		}
		directory = parent
	}
}

// resolveInputRealpath resolves path directly when it exists, or resolves its
// nearest existing parent and preserves the unresolved suffix for missing leaves.
func resolveInputRealpath(fs vfs.FS, path tspath.RootedPath, exists bool) tspath.RootedPath {
	return resolveInputRealpathWith(path, exists, fs.DirectoryExists, fs.Realpath)
}

// NeoscriptWatchInputs returns a detached, deduplicated, deterministically sorted
// projection of the project's retained neoscript inputs, configuration files,
// membership scopes, and symlink aliases.
func (p *Project) NeoscriptWatchInputs() []NeoscriptWatchInput {
	if p == nil {
		return nil
	}
	if p.neoscriptWatchInputs != nil {
		return cloneNeoscriptWatchInputs(p.neoscriptWatchInputs)
	}
	return p.buildNeoscriptWatchInputs(nil)
}

func cloneNeoscriptWatchInputs(inputs []NeoscriptWatchInput) []NeoscriptWatchInput {
	out := make([]NeoscriptWatchInput, len(inputs))
	for i, input := range inputs {
		if input.Exists != nil {
			v := *input.Exists
			input.Exists = &v
		}
		if input.Recursive != nil {
			v := *input.Recursive
			input.Recursive = &v
		}
		out[i] = input
	}
	return out
}

func (p *Project) buildNeoscriptWatchInputs(fs vfs.FS) []NeoscriptWatchInput {
	if p == nil || p.Kind != KindConfigured {
		return nil
	}
	collector := newNeoscriptWatchInputCollector()
	collector.addInputs(p.neoscriptInputs)
	collector.addInputs(p.resolutionInputs)
	collector.addInputs(p.configResolutionInputs)

	if fs == nil && p.host != nil && p.host.sourceFS != nil && p.host.sourceFS.source != nil {
		fs = p.host.sourceFS.source.FS()
	}

	if p.configFileName != "" {
		collector.addFileWithAlias(fs, p.configFileName, nil)
	}
	if p.CommandLine != nil {
		for _, ext := range p.CommandLine.ExtendedSourceFiles() {
			collector.addFileWithAlias(fs, ext, nil)
		}
		for _, lit := range p.CommandLine.LiteralFileNames() {
			collector.addFileWithAlias(fs, lit, nil)
		}
		for dir, recursive := range p.CommandLine.WildcardDirectories() {
			collector.addMembership(dir.AsPath(), recursive)
		}
		if options := p.CommandLine.CompilerOptions(); options != nil && options.UsesWildcardTypes() {
			typeRoots, _ := options.GetEffectiveTypeRoots(p.CommandLine.BaseDirectory())
			for _, root := range typeRoots {
				collector.addMembership(root.AsPath(), false)
			}
		}
	}
	if p.Program != nil {
		for _, sf := range p.Program.GetSourceFiles() {
			if sf == nil || bundled.IsBundled(sf.FileName().AsString()) {
				continue
			}
			exists := true
			collector.addFileWithAlias(fs, sf.FileName(), &exists)
		}
	}

	return collector.finish()
}

func newNeoscriptWatch(builder *ProjectCollectionBuilder, id ID) *WatchedFiles[[]compiler.NeoscriptInput] {
	workspace := builder.sessionOptions.CurrentDirectory
	sensitivity := builder.fs.fs.CaseSensitivity()
	useRelativePattern := lsproto.GetClientCapabilities(builder.ctx).Workspace.DidChangeWatchedFiles.RelativePatternSupport
	return NewWatchedFiles("neoscript inputs for "+string(id),
		lsproto.WatchKindCreate|lsproto.WatchKindChange|lsproto.WatchKindDelete,
		useRelativePattern,
		func(inputs []compiler.NeoscriptInput) PatternsAndIgnored {
			var result PatternsAndIgnored
			for _, input := range inputs {
				path := input.Path
				// Program watches cover workspace inputs. Exact external globs
				// cover shallow lookups without recursively watching a root.
				if path == "" || sensitivity.PathKey(workspace.AsPath()).ContainsPath(sensitivity.PathKey(path)) {
					continue
				}
				if useRelativePattern {
					result.exactPathsOutsideWorkspace = append(result.exactPathsOutsideWorkspace, path, path.Directory().AsPath())
				} else {
					result.patternsInsideWorkspace = append(result.patternsInsideWorkspace, path.AsString(), path.Directory().AsString())
				}
				if input.Kind == "directory" && !input.Exists {
					dir := tspath.RootedDirectoryPathFromPath(path)
					if !useRelativePattern {
						result.patternsInsideWorkspace = append(result.patternsInsideWorkspace, getRecursiveGlobPattern(dir))
					} else if path != path.Directory().AsPath() {
						result.directoriesOutsideWorkspace = append(result.directoriesOutsideWorkspace, dir)
					}
				}
			}
			return result
		})
}

func (p *Project) automaticTypeRootAffectsPath(path tspath.PathKey, sensitivity tspath.CaseSensitivity) bool {
	if p == nil || p.CommandLine == nil {
		return false
	}
	options := p.CommandLine.CompilerOptions()
	if options == nil || !options.UsesWildcardTypes() {
		return false
	}
	typeRoots, _ := options.GetEffectiveTypeRoots(p.CommandLine.BaseDirectory())
	for _, root := range typeRoots {
		key := sensitivity.PathKey(root.AsPath()).RemoveTrailingDirectorySeparator()
		if path == key || path.ContainsPath(key) || key.ContainsPath(path) {
			return true
		}
	}
	return false
}

func (p *Project) neoscriptInputAffectsPath(path tspath.PathKey, sensitivity tspath.CaseSensitivity) bool {
	return compiler.NeoscriptInputAffectsPath(p.neoscriptInputs, path, sensitivity) ||
		compiler.NeoscriptInputAffectsPath(p.resolutionInputs, path, sensitivity) ||
		compiler.NeoscriptInputAffectsPath(p.configResolutionInputs, path, sensitivity) ||
		p.automaticTypeRootAffectsPath(path, sensitivity)
}

// Expand target events to the logical paths used as snapshot cache keys.
func (s *Snapshot) expandNeoscriptInputAliases(changes FileChangeSummary) FileChangeSummary {
	for _, events := range []*collections.Set[lsproto.DocumentUri]{&changes.Changed, &changes.Deleted, &changes.Created} {
		var aliases []lsproto.DocumentUri
		for uri := range events.Keys() {
			path := uri.PathKey(s.CaseSensitivity())
			for _, project := range s.ProjectCollection.Projects() {
				for _, list := range [][]compiler.NeoscriptInput{project.neoscriptInputs, project.resolutionInputs, project.configResolutionInputs} {
					for _, input := range list {
						if input.Kind == "realpath" && input.Version != "" {
							resolved := s.CaseSensitivity().PathKey(tspath.RootedPathFromNormalized(input.Version))
							if path == resolved || path.ContainsPath(resolved) {
								aliases = append(aliases, lsconv.FileNameToDocumentURI(tspath.RootedFilePathFromPath(input.Path)))
							}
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

func (s *Snapshot) neoscriptInputAffectsPath(path tspath.PathKey) bool {
	for _, project := range s.ProjectCollection.Projects() {
		if project.neoscriptInputAffectsPath(path, s.CaseSensitivity()) {
			return true
		}
	}
	return false
}
