package sourcemap

import (
	"github.com/0x706b/tsplus/tsc/internal/core"
	"github.com/0x706b/tsplus/tsc/internal/tspath"
)

type Source interface {
	Text() string
	FileName() tspath.RootedFilePath
	ECMALineMap() []core.TextPos
}
