package printer

import (
	"github.com/0x706b/tsplus/tsc/internal/ast"
	"github.com/0x706b/tsplus/tsc/internal/tspath"
)

type SourceFileMetaDataProvider interface {
	GetSourceFileMetaData(path tspath.PathKey) *ast.SourceFileMetaData
}
