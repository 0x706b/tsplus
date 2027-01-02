package project

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/contentmapper"
	"github.com/0x706b/neoscript/tsc/internal/core"
	"github.com/0x706b/neoscript/tsc/internal/locale"
	"github.com/0x706b/neoscript/tsc/internal/tsoptions"
	"github.com/0x706b/neoscript/tsc/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestContentMapperProjectsWithClosedHost(t *testing.T) {
	t.Parallel()
	host := contentmapper.NewHost(t.Context(), nil, locale.Default)
	assert.NilError(t, host.Close())

	config := tsoptions.NewParsedCommandLine(&core.CompilerOptions{}, nil, nil, "/project", tspath.CaseSensitive)
	config.ParsedConfig.ContentMappers = []*contentmapper.Mapper{{}}
	assert.Assert(t, newContentMapperProjects(host, config, nil) == nil)
}
