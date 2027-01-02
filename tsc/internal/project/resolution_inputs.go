package project

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/module"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
)

// probeRecordingFS wraps a vfs.FS and records filesystem probes (read, file,
// directory, realpath) in a concurrency-safe, deduplicated slice of NeoscriptInput
// records without modifying directory tracking on the underlying sourceFS.
type probeRecordingFS struct {
	vfs.FS
	rawFS         vfs.FS
	recordVersion bool
	mu            sync.Mutex
	seen          map[probeKey]struct{}
	inputs        []compiler.NeoscriptInput
	dirExists     map[tspath.RootedDirectoryPath]bool
	dirRealpath   map[tspath.RootedDirectoryPath]tspath.RootedDirectoryPath
}

type probeKey struct {
	kind    string
	path    tspath.PathKey
	exists  bool
	version string
}

func newProbeRecordingFS(fs vfs.FS, recordVersion bool) *probeRecordingFS {
	raw := fs
	for {
		nested, ok := raw.(*probeRecordingFS)
		if !ok {
			break
		}
		raw = nested.FS
	}
	return &probeRecordingFS{
		FS:            fs,
		rawFS:         raw,
		recordVersion: recordVersion,
		seen:          make(map[probeKey]struct{}),
		dirExists:     make(map[tspath.RootedDirectoryPath]bool),
		dirRealpath:   make(map[tspath.RootedDirectoryPath]tspath.RootedDirectoryPath),
	}
}

func (p *probeRecordingFS) cachedDirExists(dir tspath.RootedDirectoryPath) bool {
	p.mu.Lock()
	exists, ok := p.dirExists[dir]
	p.mu.Unlock()
	if ok {
		return exists
	}
	exists = p.rawFS.DirectoryExists(dir)
	p.mu.Lock()
	p.dirExists[dir] = exists
	p.mu.Unlock()
	return exists
}

func (p *probeRecordingFS) cachedDirRealpath(dir tspath.RootedDirectoryPath) tspath.RootedDirectoryPath {
	p.mu.Lock()
	resolved, ok := p.dirRealpath[dir]
	p.mu.Unlock()
	if ok {
		return resolved
	}
	resolved = tspath.RootedDirectoryPathFromNormalized(p.rawFS.Realpath(dir.AsPath()).AsString())
	p.mu.Lock()
	p.dirRealpath[dir] = resolved
	p.mu.Unlock()
	return resolved
}

func (p *probeRecordingFS) resolveRealpath(path tspath.RootedPath, exists bool) tspath.RootedPath {
	if exists {
		return p.rawFS.Realpath(path)
	}
	return resolveInputRealpathWith(
		path,
		false,
		p.cachedDirExists,
		func(target tspath.RootedPath) tspath.RootedPath {
			if target == path {
				return target
			}
			return p.cachedDirRealpath(tspath.RootedDirectoryPathFromNormalized(target.AsString())).AsPath()
		},
	)
}

func (p *probeRecordingFS) record(kind string, path tspath.RootedPath, exists bool, version string) {
	if path == "" {
		return
	}
	sensitivity := p.FS.CaseSensitivity()
	key := probeKey{
		kind:    kind,
		path:    sensitivity.PathKey(path),
		exists:  exists,
		version: version,
	}
	p.mu.Lock()
	if _, ok := p.seen[key]; ok {
		p.mu.Unlock()
		return
	}
	p.seen[key] = struct{}{}
	p.inputs = append(p.inputs, compiler.NeoscriptInput{
		Kind:    kind,
		Path:    path,
		Exists:  exists,
		Version: version,
	})
	p.mu.Unlock()

	if kind != "realpath" {
		if resolved := p.resolveRealpath(path, exists); resolved != path {
			p.record("realpath", path, exists, resolved.AsString())
			p.record(kind, resolved, exists, version)
		}
	}
}

func (p *probeRecordingFS) addAll(inputs []compiler.NeoscriptInput) {
	if len(inputs) == 0 {
		return
	}
	sensitivity := p.FS.CaseSensitivity()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, input := range inputs {
		if input.Path == "" {
			continue
		}
		key := probeKey{
			kind:    input.Kind,
			path:    sensitivity.PathKey(input.Path),
			exists:  input.Exists,
			version: input.Version,
		}
		if _, ok := p.seen[key]; ok {
			continue
		}
		p.seen[key] = struct{}{}
		p.inputs = append(p.inputs, input)
	}
}

func (p *probeRecordingFS) Inputs() []compiler.NeoscriptInput {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.inputs)
}

func (p *probeRecordingFS) ReadFile(path tspath.RootedFilePath) (string, bool) {
	text, ok := p.FS.ReadFile(path)
	version := ""
	if ok && p.recordVersion {
		version = fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	}
	p.record("read", path.AsPath(), ok, version)
	return text, ok
}

func (p *probeRecordingFS) FileExists(path tspath.RootedFilePath) bool {
	ok := p.FS.FileExists(path)
	p.record("file", path.AsPath(), ok, "")
	return ok
}

func (p *probeRecordingFS) DirectoryExists(path tspath.RootedDirectoryPath) bool {
	ok := p.FS.DirectoryExists(path)
	p.record("directory", path.AsPath(), ok, "")
	return ok
}

func (p *probeRecordingFS) Realpath(path tspath.RootedPath) tspath.RootedPath {
	resolved := p.FS.Realpath(path)
	if resolved != path {
		p.record("realpath", path, true, resolved.AsString())
	}
	return resolved
}

type resolutionHostAdapter struct {
	host module.ResolutionHost
	fs   *probeRecordingFS
}

func (h resolutionHostAdapter) FS() vfs.FS { return h.fs }

func (h resolutionHostAdapter) GetCurrentDirectory() tspath.RootedDirectoryPath {
	return h.host.GetCurrentDirectory()
}

type configProbeHost struct {
	registry *configFileRegistryBuilder
	fs       *probeRecordingFS
}

func (h *configProbeHost) FS() vfs.FS {
	return h.fs
}

func (h *configProbeHost) IsContentMapperPackageAllowed(packageDirectory tspath.RootedDirectoryPath) bool {
	return h.registry.IsContentMapperPackageAllowed(packageDirectory)
}

func (h *configProbeHost) GetExtendedConfig(fileName tspath.RootedFilePath, path tspath.PathKey, resolutionStack []tspath.PathKey, fs vfs.FS) *tsoptions.ExtendedConfigCacheEntry {
	entry := h.registry.getExtendedConfigEntry(fileName, path, resolutionStack, fs)
	h.fs.addAll(entry.ResolutionInputs)
	return entry.ExtendedConfigCacheEntry
}
