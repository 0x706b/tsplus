package fourslash

import (
	"strings"

	"github.com/0x706b/tsplus/tsc/internal/testutil/tsplusbaseline"
)

func newTsPlusBaselineProjection(options map[string]string) *tsplusbaseline.Projection {
	projection := tsplusbaseline.New()
	for name := range options {
		switch strings.ToLower(name) {
		case "tsplusenabled", "tsplusconfig", "tsplustypes":
			projection.Disable()
		}
	}
	return projection
}
