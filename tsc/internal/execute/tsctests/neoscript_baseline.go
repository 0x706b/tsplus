package tsctests

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/fsbaselineutil"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/neoscriptbaseline"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
)

// GetFileMapWithBuildAndNeoscriptBaseline carries artifact provenance into a caller's baseline renderer.
func GetFileMapWithBuildAndNeoscriptBaseline(files FileMap, args []string, fallback core.Tristate, projection *neoscriptbaseline.Projection) FileMap {
	return getFileMapWithBuildAndNeoscriptDefault(files, args, fallback, projection)
}

// OnNeoscriptConfig retains the origin of resolved test-host defaults for presentation only.
func (s *TestSys) OnNeoscriptConfig(config *tsoptions.ParsedCommandLine, injected bool) {
	if s.neoscriptBaseline != nil {
		if s.defaultNeoscriptEnabled != core.TSFalse {
			s.neoscriptBaseline.Disable()
		}
		s.neoscriptBaseline.Observe(config, injected)
	}
}

func (s *TestSys) prepareNeoscriptBaseline(args []string) {
	if s.neoscriptBaseline == nil {
		return
	}
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "--neoscriptenabled", "--neoscriptconfig", "--neoscripttypes":
			s.neoscriptBaseline.Disable()
		}
	}
}

func (s *TestSys) projectNeoscriptBaselineFile(path, content string, snapshot *fsbaselineutil.Snapshot) string {
	if s.neoscriptBaseline == nil {
		return content
	}
	return s.neoscriptBaseline.FormatContent(path, content, snapshot)
}
