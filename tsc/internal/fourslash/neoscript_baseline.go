package fourslash

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/testutil/neoscriptbaseline"
)

func newNeoscriptBaselineProjection(options map[string]string) *neoscriptbaseline.Projection {
	projection := neoscriptbaseline.New()
	for name := range options {
		switch strings.ToLower(name) {
		case "neoscriptenabled", "neoscriptconfig", "neoscripttypes":
			projection.Disable()
		}
	}
	return projection
}
