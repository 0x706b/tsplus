package compiler

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func TestNeoscriptDeferredTransformerConfig(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, config string
		wantError    bool
	}{
		{"omitted", `{}`, false},
		{"empty", `{"compilerOptions":{"transformers":[]}}`, false},
		{"null", `{"compilerOptions":{"transformers":null}}`, false},
		{"configured", `{"compilerOptions":{"transformers":[{"name":"./missing.js","position":"before","debug":true}]}}`, true},
		{"unnamed", `{"compilerOptions":{"transformers":[{}]}}`, true},
		{"null entry", `{"compilerOptions":{"transformers":[null]}}`, true},
		{"disabled", `{"compilerOptions":{"neoscriptEnabled":false,"transformers":[{"name":"./missing.ts"}]}}`, true},
		{"inherited", `{"extends":"./base.json"}`, true},
		{"override", `{"extends":"./base.json","compilerOptions":{"transformers":[]}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fs := vfstest.FromMap(map[string]string{
				"/tsconfig.json": tc.config,
				"/base.json":     `{"compilerOptions":{"transformers":[{"name":"missing-plugin"}]}}`,
				"/a.ts":          "export const x = 1;",
			}, tspath.CaseSensitive)
			config, errors := tsoptions.GetParsedCommandLineOfConfigFile("/tsconfig.json", nil, nil, tsoptions.NewDefaultParseConfigHost(fs), nil)
			if len(errors) != 0 || len(config.Errors) != 0 {
				t.Fatalf("config errors=%v, %v", errors, config.Errors)
			}
			p := newNeoscriptTestProgram(t, ProgramOptions{Config: config, Host: NewCompilerHost(fs, "/", nil, nil, nil)})
			diagnostics := p.GetProgramDiagnostics()
			if len(diagnostics) != 0 && !tc.wantError || tc.wantError && (len(diagnostics) != 1 || diagnostics[0].Code() != 50104) {
				t.Fatalf("diagnostics=%v", diagnostics)
			}
			if tc.wantError {
				if !strings.Contains(diagnostics[0].String(), "TypeScript Program and AST plugins cannot run") {
					t.Fatal(diagnostics[0])
				}
				if tc.name != "inherited" && (diagnostics[0].File() == nil || diagnostics[0].File().FileName() != "/tsconfig.json") {
					t.Fatalf("expected config-located error: %v", diagnostics[0])
				}
				result := p.Emit(t.Context(), EmitOptions{})
				if result == nil || !result.EmitSkipped || len(result.Diagnostics) != 1 || result.Diagnostics[0] != diagnostics[0] {
					t.Fatalf("emit=%+v", result)
				}
			}
		})
	}
}

func TestNeoscriptDeferredTransformerDirectEmit(t *testing.T) {
	t.Parallel()

	for _, enabled := range []core.Tristate{core.TSUnknown, core.TSTrue, core.TSFalse} {
		for _, noCheck := range []core.Tristate{core.TSUnknown, core.TSTrue} {
			for _, emitOnly := range []EmitOnly{EmitAll, EmitOnlyJs, EmitOnlyDts, EmitOnlyBuilderSignature} {
				for _, force := range []bool{false, true} {
					options := &core.CompilerOptions{NeoscriptEnabled: enabled, NoCheck: noCheck, NoLib: core.TSTrue, Declaration: core.TSTrue, Transformers: []core.PluginImport{{Name: "missing-plugin"}}}
					fs := vfstest.FromMap(map[string]string{"/a.ts": "export const x = 1;"}, tspath.CaseSensitive)
					p := neoscriptInputProgram(t, fs, options, "/a.ts")
					writes := 0
					result := p.Emit(t.Context(), EmitOptions{EmitOnly: emitOnly, ForceEmit: force, WriteFile: func(tspath.RootedFilePath, string, *WriteFileData) error { writes++; return nil }})
					if result == nil || !result.EmitSkipped || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code() != 50104 || len(result.EmittedFiles) != 0 || writes != 0 {
						t.Fatalf("enabled=%v noCheck=%v emitOnly=%v force=%v result=%+v writes=%d", enabled, noCheck, emitOnly, force, result, writes)
					}
				}
			}
		}
	}
}

func TestNeoscriptDeferredTransformerObjectConfig(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{"/a.ts": "export const x = 1;"}, tspath.CaseSensitive)
	options := &collections.OrderedMap[string, any]{}
	options.Set("transformers", []any{nil})
	config := &collections.OrderedMap[string, any]{}
	config.Set("compilerOptions", options)
	parsed := tsoptions.ParseJsonConfigFileContent(config, tsoptions.NewDefaultParseConfigHost(fs), "/", nil, "/tsconfig.json", nil, nil)
	if len(parsed.Errors) != 0 || len(parsed.CompilerOptions().Transformers) != 1 {
		t.Fatalf("null transformer entry lost: %+v, errors=%v", parsed.CompilerOptions(), parsed.Errors)
	}
	p := newNeoscriptTestProgram(t, ProgramOptions{Config: parsed, Host: NewCompilerHost(fs, "/", nil, nil, nil)})
	if ds := p.GetProgramDiagnostics(); len(ds) != 1 || ds[0].Code() != 50104 {
		t.Fatalf("diagnostics=%v", ds)
	}
}

func TestNeoscriptDeferredTransformerOptionParsing(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{}, tspath.CaseSensitive)
	cli := tsoptions.ParseCommandLine([]string{"--transformers", "plugin"}, fs, "/")
	if !slices.ContainsFunc(cli.Errors, func(d *ast.Diagnostic) bool { return d.Code() == 6064 }) {
		t.Fatalf("expected tsconfig-only diagnostic: %v", cli.Errors)
	}
	original := &core.CompilerOptions{}
	configured := &core.CompilerOptions{Transformers: []core.PluginImport{{Name: "plugin"}}}
	if !tsoptions.CompilerOptionsAffectEmit(original, configured) || !tsoptions.CompilerOptionsAffectSemanticDiagnostics(original, configured) {
		t.Fatal("transformer configuration must invalidate diagnostics and emit")
	}
	same := configured.Clone()
	if !same.Equals(configured) || tsoptions.CompilerOptionsAffectEmit(same, configured) {
		t.Fatal("equal transformer lists must compare by value")
	}
}
