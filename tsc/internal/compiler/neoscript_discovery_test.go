package compiler

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func TestNeoscriptPackageDiscovery(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, packageField, scopedJSON string }{
		{"string", `"neoscriptTypes":"./annotations.json"`, ""},
		{"list", `"neoscriptTypes":["./annotations.json"]`, ""},
		{"scoped", `"name":"@scope/pkg"`, `{"main":"index.json"}`},
		{"scoped without package", "", `{"main":"index.json"}`},
		{"bundler", `"neoscriptTypes":"./annotations.json"`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			metadata := `{"@scope/pkg":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"package/Box"}]}]}`
			files := map[string]string{
				"/app/main.ts": `import {Box} from "@scope/pkg"; export const x:Box={};`,
				"/app/node_modules/@scope/pkg/package.json":     `{"types":"index.d.ts",` + tc.packageField + `}`,
				"/app/node_modules/@scope/pkg/index.d.ts":       "export interface Box {}",
				"/app/node_modules/@scope/pkg/annotations.json": metadata,
			}
			if tc.packageField == "" {
				delete(files, "/app/node_modules/@scope/pkg/package.json")
			}
			if tc.scopedJSON != "" {
				files["/app/node_modules/@neoscript-types/scope__pkg/package.json"] = tc.scopedJSON
				files["/app/node_modules/@neoscript-types/scope__pkg/index.json"] = metadata
			}
			fs := vfstest.FromMap(files, tspath.CaseSensitive)
			options := &core.CompilerOptions{NoLib: core.TSTrue, Module: core.ModuleKindNodeNext, ConfigFilePath: "/app/tsconfig.json"}
			if tc.name == "bundler" {
				options.Module = core.ModuleKindPreserve
				options.ModuleResolution = core.ModuleResolutionKindBundler
			}
			p := neoscriptInputProgram(t, fs, options, "/app/main.ts")
			records := neoscriptExternalRecords(p)
			if !slices.ContainsFunc(records, func(r neoscript.Annotation) bool {
				return r.Kind == neoscript.AnnotationType && r.Target == "package/Box"
			}) {
				t.Fatalf("records=%+v diagnostics=%v", records, p.GetProgramDiagnostics())
			}
			if ds := p.GetProgramDiagnostics(); len(ds) != 0 {
				t.Fatal(ds)
			}
			if !slices.ContainsFunc(p.NeoscriptInputs(), func(i NeoscriptInput) bool {
				return (i.Kind == "read" || i.Kind == "file" && !i.Exists) && strings.HasSuffix(i.Path.AsString(), "/pkg/package.json")
			}) {
				t.Fatal("package input not reported")
			}
		})
	}
}

func TestNeoscriptConfiguredModuleStopAndOrder(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/app/model.ts": "export interface Box {}",
		"/app/node_modules/metadata/package.json": `{"main":"index.json"}`,
		"/app/node_modules/metadata/index.json":   `{"../../model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"selected"}]}]}`,
		"/app/later.json":                         `{"./model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"later"}]}]}`,
	}, tspath.CaseSensitive)
	p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"metadata", "./later.json"}, ResolveJsonModule: core.TSTrue, ConfigFilePath: "/app/tsconfig.json"}, "/app/model.ts")
	records := neoscriptExternalRecords(p)
	if len(records) != 2 || records[0].Target != "selected" {
		t.Fatalf("records=%+v diagnostics=%v", records, p.GetProgramDiagnostics())
	}
	if slices.ContainsFunc(p.NeoscriptInputs(), func(i NeoscriptInput) bool { return i.Path == "/app/later.json" }) {
		t.Fatal("continued configured list after nonrelative resolution")
	}
}

func TestNeoscriptSymlinkPackageDiscovery(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]any{
		"/app/main.ts":                    `import {Box} from "pkg"; export const x:Box={}`,
		"/app/node_modules/pkg":           vfstest.Symlink("/workspace/pkg"),
		"/workspace/pkg/package.json":     `{"name":"pkg","types":"index.d.ts","neoscriptTypes":"./annotations.json"}`,
		"/workspace/pkg/index.d.ts":       `export { Box } from "./util";`,
		"/workspace/pkg/util.d.ts":        "export interface Box {}",
		"/workspace/pkg/annotations.json": `{"./util":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"symlink/Box"}]}]}`,
	}, tspath.CaseSensitive)
	p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, Module: core.ModuleKindNodeNext}, "/app/main.ts")
	if !slices.ContainsFunc(neoscriptExternalRecords(p), func(r neoscript.Annotation) bool {
		return r.Kind == neoscript.AnnotationType && r.Target == "symlink/Box"
	}) {
		t.Fatalf("records=%+v diagnostics=%v", neoscriptExternalRecords(p), p.GetProgramDiagnostics())
	}
	if !slices.ContainsFunc(p.NeoscriptInputs(), func(i NeoscriptInput) bool { return i.Kind == "realpath" && i.Path == "/app/node_modules/pkg" }) {
		t.Fatal("symlink path not tracked")
	}
}

func TestNeoscriptCaseSensitiveModuleMatching(t *testing.T) {
	t.Parallel()

	for _, sensitivity := range []tspath.CaseSensitivity{tspath.CaseSensitive, tspath.CaseInsensitive} {
		fs := vfstest.FromMap(map[string]string{"/model.ts": "export interface Box {}", "/annotations.json": `{"./MODEL":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Case"}]}]}`}, sensitivity)
		p := neoscriptInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, NeoscriptTypes: []string{"./annotations.json"}}, "/model.ts")
		if got := len(neoscriptExternalRecords(p)) > 0; got != (sensitivity == tspath.CaseInsensitive) {
			t.Fatalf("case=%v got=%v diagnostics=%v", sensitivity, got, p.GetProgramDiagnostics())
		}
	}
}

func TestNeoscriptConfigAndCommandLineOptions(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/base.json":     `{"compilerOptions":{"neoscriptEnabled":false,"neoscriptTypes":["./annotations.json"],"neoscriptConfig":"./maps.json","lib":[]}}`,
		"/tsconfig.json": `{"extends":"./base.json","files":["model.ts"],"compilerOptions":{"neoscriptEnabled":true}}`,
		"/model.ts":      "export interface Box {}",
	}, tspath.CaseSensitive)
	parsed, errors := tsoptions.GetParsedCommandLineOfConfigFile("/tsconfig.json", nil, nil, tsoptions.NewDefaultParseConfigHost(fs), nil)
	if len(errors) != 0 || len(parsed.Errors) != 0 {
		t.Fatalf("parse=%v config=%v", errors, parsed.Errors)
	}
	options := parsed.CompilerOptions()
	if options.NeoscriptEnabled != core.TSTrue || options.NeoscriptConfig != "./maps.json" || !slices.Equal(options.NeoscriptTypes, []string{"./annotations.json"}) || options.Lib == nil {
		t.Fatalf("options=%+v", options)
	}
	cli := tsoptions.ParseCommandLine([]string{"--neoscriptConfig", "maps.json", "--neoscriptTypes", "a,b", "--neoscriptEnabled", "false", "--lib", "neoscript"}, fs, "/")
	if len(cli.Errors) != 0 || cli.CompilerOptions().NeoscriptConfig != "maps.json" || !slices.Equal(cli.CompilerOptions().NeoscriptTypes, []string{"a", "b"}) || !slices.Equal(cli.CompilerOptions().Lib, []string{"lib.neoscript.d.ts"}) {
		t.Fatalf("CLI=%+v errors=%v", cli.CompilerOptions(), cli.Errors)
	}
	original := &core.CompilerOptions{NeoscriptTypes: []string{"a"}}
	same := &core.CompilerOptions{NeoscriptTypes: []string{"a"}}
	changed := &core.CompilerOptions{NeoscriptTypes: []string{"b"}}
	if tsoptions.CompilerOptionsAffectEmit(original, same) || !tsoptions.CompilerOptionsAffectEmit(original, changed) || !tsoptions.CompilerOptionsAffectSemanticDiagnostics(original, changed) {
		t.Fatal("list invalidation is not value based")
	}
}
