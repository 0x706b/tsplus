package tsctests

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/fsbaselineutil"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/tsplusbaseline"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
)

// GetFileMapWithBuildAndTsPlusBaseline carries artifact provenance into a caller's baseline renderer.
func GetFileMapWithBuildAndTsPlusBaseline(files FileMap, args []string, fallback core.Tristate, projection *tsplusbaseline.Projection) FileMap {
	return getFileMapWithBuildAndTsPlusDefault(files, args, fallback, projection)
}

// OnTsPlusConfig retains the origin of resolved test-host defaults for presentation only.
func (s *TestSys) OnTsPlusConfig(config *tsoptions.ParsedCommandLine, injected bool) {
	if s.tsPlusBaseline != nil {
		if s.defaultTsPlusEnabled != core.TSFalse {
			s.tsPlusBaseline.Disable()
		}
		s.tsPlusBaseline.Observe(config, injected)
	}
}

func (s *TestSys) prepareTsPlusBaseline(args []string) {
	if s.tsPlusBaseline == nil {
		return
	}
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "--tsplusenabled", "--tsplusconfig", "--tsplustypes":
			s.tsPlusBaseline.Disable()
		}
	}
}

func (s *TestSys) projectTsPlusBaselineFile(path, content string, snapshot *fsbaselineutil.Snapshot) string {
	if s.tsPlusBaseline == nil {
		return content
	}
	return s.tsPlusBaseline.FormatContent(path, content, snapshot)
}
