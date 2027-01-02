package project

import (
	"crypto/sha256"
	"fmt"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
	"github.com/zeebo/xxh3"
)

type ExtendedConfigParseArgs struct {
	FileName        tspath.RootedFilePath
	Content         string
	FS              FileSource
	ConfigFS        vfs.FS
	ResolutionStack []tspath.PathKey
	Cache           tsoptions.ExtendedConfigCache
}

type ExtendedConfigCacheEntry struct {
	*tsoptions.ExtendedConfigCacheEntry
	Hash             xxh3.Uint128
	ResolutionInputs []compiler.NeoscriptInput
}

type ExtendedConfigCache = OwnerCache[tspath.PathKey, *ExtendedConfigCacheEntry, ExtendedConfigParseArgs]

func NewExtendedConfigCache() *ExtendedConfigCache {
	return NewOwnerCache(
		func(path tspath.PathKey, args ExtendedConfigParseArgs) *ExtendedConfigCacheEntry {
			probeFS := newProbeRecordingFS(args.ConfigFS, true)
			cache := args.Cache
			if registry, ok := args.Cache.(*configFileRegistryBuilder); ok {
				cache = &configProbeHost{registry: registry, fs: probeFS}
			}
			result := &ExtendedConfigCacheEntry{
				ExtendedConfigCacheEntry: tsoptions.ParseExtendedConfig(args.FileName, path, args.ResolutionStack, probeFS, cache),
				ResolutionInputs:         probeFS.Inputs(),
			}
			result.Hash = hash(result, args)
			return result
		},
		func(path tspath.PathKey, entry *ExtendedConfigCacheEntry, args ExtendedConfigParseArgs) bool {
			return entry.Hash == xxh3.Uint128{} || entry.Hash != hash(entry, args)
		},
	)
}

func hash(entry *ExtendedConfigCacheEntry, args ExtendedConfigParseArgs) xxh3.Uint128 {
	hasher := xxh3.New()
	_, _ = hasher.WriteString(args.Content)
	for _, fileName := range entry.ExtendedFileNames() {
		fh := args.FS.GetFile(fileName)
		if fh == nil {
			return xxh3.Uint128{}
		}
		_, _ = hasher.WriteString(fh.Content())
	}
	fs := args.FS.FS()
	sensitivity := fs.CaseSensitivity()
	for _, input := range entry.ResolutionInputs {
		if input.Path == "" {
			continue
		}
		switch input.Kind {
		case "file":
			if args.FS.FileExists(tspath.RootedFilePathFromPath(input.Path), sensitivity.PathKey(input.Path)) != input.Exists {
				return xxh3.Uint128{}
			}
		case "read":
			fileName := tspath.RootedFilePathFromPath(input.Path)
			exists := args.FS.FileExists(fileName, sensitivity.PathKey(input.Path))
			if exists != input.Exists {
				return xxh3.Uint128{}
			}
			if exists {
				fh := args.FS.GetFile(fileName)
				if fh == nil {
					return xxh3.Uint128{}
				}
				version := fmt.Sprintf("%x", sha256.Sum256([]byte(fh.Content())))
				if version != input.Version {
					return xxh3.Uint128{}
				}
			}
		case "directory":
			if fs.DirectoryExists(tspath.RootedDirectoryPathFromPath(input.Path)) != input.Exists {
				return xxh3.Uint128{}
			}
		case "realpath":
			if resolveInputRealpath(fs, input.Path, input.Exists).AsString() != input.Version {
				return xxh3.Uint128{}
			}
		}
	}
	return hasher.Sum128()
}
