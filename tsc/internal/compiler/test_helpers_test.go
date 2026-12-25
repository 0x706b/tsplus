package compiler_test

import (
	"github.com/0x706b/tsplus/tsc/internal/core"
	"github.com/0x706b/tsplus/tsc/internal/tspath"
)

func testFileNames(fileNames ...string) []tspath.RootedFilePath {
	return core.Map(fileNames, tspath.RootedFilePathFromNormalized)
}
