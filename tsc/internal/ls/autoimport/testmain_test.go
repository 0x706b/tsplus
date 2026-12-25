package autoimport_test

import (
	"testing"

	"github.com/0x706b/tsplus/tsc/internal/core"
	"github.com/0x706b/tsplus/tsc/internal/testutil/baseline"
)

func TestMain(m *testing.M) {
	core.ApplyDebugStackLimit()
	defer baseline.Track()()
	m.Run()
}
