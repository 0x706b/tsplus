package autoimport_test

import (
	"testing"

	"github.com/0x706b/neoscript/tsc/internal/core"
	"github.com/0x706b/neoscript/tsc/internal/testutil/baseline"
)

func TestMain(m *testing.M) {
	core.ApplyDebugStackLimit()
	defer baseline.Track()()
	m.Run()
}
