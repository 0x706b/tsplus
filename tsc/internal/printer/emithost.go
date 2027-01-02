package printer

import (
	"github.com/0x706b/neoscript/tsc/internal/ast"
	"github.com/0x706b/neoscript/tsc/internal/core"
	"github.com/0x706b/neoscript/tsc/internal/tspath"
)

// NOTE: EmitHost operations must be thread-safe
type EmitHost interface {
	Options() *core.CompilerOptions
	SourceFiles() []*ast.SourceFile
	ContentMapperExtensionRewrites() []tspath.ExtensionRewrite
	ContentMapperExtensionForFileName(fileName tspath.RootedFilePath) string
	CaseSensitivity() tspath.CaseSensitivity
	CommonSourceDirectory() tspath.RootedDirectoryPath
	IsEmitBlocked(file tspath.RootedFilePath) bool
	WriteFile(fileName tspath.RootedFilePath, text string) error
	GetEmitModuleFormatOfFile(file ast.HasFileName) core.ModuleKind
	NewEmitResolver(emitContext *EmitContext) EmitResolver
	IsSourceFileFromExternalLibrary(file *ast.SourceFile) bool
}
