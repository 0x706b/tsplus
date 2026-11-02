package compiler

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/tsplus"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func TestTsPlusPackageDiscovery(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, packageField, scopedJSON string }{
		{"string", `"tsPlusTypes":"./annotations.json"`, ""},
		{"list", `"tsPlusTypes":["./annotations.json"]`, ""},
		{"scoped", `"name":"@scope/pkg"`, `{"main":"index.json"}`},
		{"scoped without package", "", `{"main":"index.json"}`},
		{"bundler", `"tsPlusTypes":"./annotations.json"`, ""},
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
				files["/app/node_modules/@tsplus-types/scope__pkg/package.json"] = tc.scopedJSON
				files["/app/node_modules/@tsplus-types/scope__pkg/index.json"] = metadata
			}
			fs := vfstest.FromMap(files, tspath.CaseSensitive)
			options := &core.CompilerOptions{NoLib: core.TSTrue, Module: core.ModuleKindNodeNext, ConfigFilePath: "/app/tsconfig.json"}
			if tc.name == "bundler" {
				options.Module = core.ModuleKindPreserve
				options.ModuleResolution = core.ModuleResolutionKindBundler
			}
			p := tsPlusInputProgram(t, fs, options, "/app/main.ts")
			records := tsPlusExternalRecords(p)
			if !slices.ContainsFunc(records, func(r tsplus.Annotation) bool { return r.Kind == tsplus.AnnotationType && r.Target == "package/Box" }) {
				t.Fatalf("records=%+v diagnostics=%v", records, p.GetProgramDiagnostics())
			}
			if ds := p.GetProgramDiagnostics(); len(ds) != 0 {
				t.Fatal(ds)
			}
			if !slices.ContainsFunc(p.TsPlusInputs(), func(i TsPlusInput) bool {
				return (i.Kind == "read" || i.Kind == "file" && !i.Exists) && strings.HasSuffix(i.Path.AsString(), "/pkg/package.json")
			}) {
				t.Fatal("package input not reported")
			}
		})
	}
}

func TestTsPlusConfiguredModuleStopAndOrder(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/app/model.ts": "export interface Box {}",
		"/app/node_modules/metadata/package.json": `{"main":"index.json"}`,
		"/app/node_modules/metadata/index.json":   `{"../../model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"selected"}]}]}`,
		"/app/later.json":                         `{"./model":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"later"}]}]}`,
	}, tspath.CaseSensitive)
	p := tsPlusInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, TsPlusTypes: []string{"metadata", "./later.json"}, ResolveJsonModule: core.TSTrue, ConfigFilePath: "/app/tsconfig.json"}, "/app/model.ts")
	records := tsPlusExternalRecords(p)
	if len(records) != 2 || records[0].Target != "selected" {
		t.Fatalf("records=%+v diagnostics=%v", records, p.GetProgramDiagnostics())
	}
	if slices.ContainsFunc(p.TsPlusInputs(), func(i TsPlusInput) bool { return i.Path == "/app/later.json" }) {
		t.Fatal("continued configured list after nonrelative resolution")
	}
}

func TestTsPlusSymlinkPackageDiscovery(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]any{
		"/app/main.ts":                    `import {Box} from "pkg"; export const x:Box={}`,
		"/app/node_modules/pkg":           vfstest.Symlink("/workspace/pkg"),
		"/workspace/pkg/package.json":     `{"name":"pkg","types":"index.d.ts","tsPlusTypes":"./annotations.json"}`,
		"/workspace/pkg/index.d.ts":       `export { Box } from "./util";`,
		"/workspace/pkg/util.d.ts":        "export interface Box {}",
		"/workspace/pkg/annotations.json": `{"./util":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"symlink/Box"}]}]}`,
	}, tspath.CaseSensitive)
	p := tsPlusInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, Module: core.ModuleKindNodeNext}, "/app/main.ts")
	if !slices.ContainsFunc(tsPlusExternalRecords(p), func(r tsplus.Annotation) bool { return r.Kind == tsplus.AnnotationType && r.Target == "symlink/Box" }) {
		t.Fatalf("records=%+v diagnostics=%v", tsPlusExternalRecords(p), p.GetProgramDiagnostics())
	}
	if !slices.ContainsFunc(p.TsPlusInputs(), func(i TsPlusInput) bool { return i.Kind == "realpath" && i.Path == "/app/node_modules/pkg" }) {
		t.Fatal("symlink path not tracked")
	}
}

func TestTsPlusCaseSensitiveModuleMatching(t *testing.T) {
	t.Parallel()

	for _, sensitivity := range []tspath.CaseSensitivity{tspath.CaseSensitive, tspath.CaseInsensitive} {
		fs := vfstest.FromMap(map[string]string{"/model.ts": "export interface Box {}", "/annotations.json": `{"./MODEL":[{"definitionName":"Box","definitionKind":"interface","extensions":[{"kind":"type","typeName":"Case"}]}]}`}, sensitivity)
		p := tsPlusInputProgram(t, fs, &core.CompilerOptions{NoLib: core.TSTrue, TsPlusTypes: []string{"./annotations.json"}}, "/model.ts")
		if got := len(tsPlusExternalRecords(p)) > 0; got != (sensitivity == tspath.CaseInsensitive) {
			t.Fatalf("case=%v got=%v diagnostics=%v", sensitivity, got, p.GetProgramDiagnostics())
		}
	}
}

func TestTsPlusConfigAndCommandLineOptions(t *testing.T) {
	t.Parallel()

	fs := vfstest.FromMap(map[string]string{
		"/base.json":     `{"compilerOptions":{"tsPlusEnabled":false,"tsPlusTypes":["./annotations.json"],"tsPlusConfig":"./maps.json","lib":[]}}`,
		"/tsconfig.json": `{"extends":"./base.json","files":["model.ts"],"compilerOptions":{"tsPlusEnabled":true}}`,
		"/model.ts":      "export interface Box {}",
	}, tspath.CaseSensitive)
	parsed, errors := tsoptions.GetParsedCommandLineOfConfigFile("/tsconfig.json", nil, nil, tsoptions.NewDefaultParseConfigHost(fs), nil)
	if len(errors) != 0 || len(parsed.Errors) != 0 {
		t.Fatalf("parse=%v config=%v", errors, parsed.Errors)
	}
	options := parsed.CompilerOptions()
	if options.TsPlusEnabled != core.TSTrue || options.TsPlusConfig != "./maps.json" || !slices.Equal(options.TsPlusTypes, []string{"./annotations.json"}) || options.Lib == nil {
		t.Fatalf("options=%+v", options)
	}
	cli := tsoptions.ParseCommandLine([]string{"--tsPlusConfig", "maps.json", "--tsPlusTypes", "a,b", "--tsPlusEnabled", "false", "--lib", "tsplus"}, fs, "/")
	if len(cli.Errors) != 0 || cli.CompilerOptions().TsPlusConfig != "maps.json" || !slices.Equal(cli.CompilerOptions().TsPlusTypes, []string{"a", "b"}) || !slices.Equal(cli.CompilerOptions().Lib, []string{"lib.tsplus.d.ts"}) {
		t.Fatalf("CLI=%+v errors=%v", cli.CompilerOptions(), cli.Errors)
	}
	original := &core.CompilerOptions{TsPlusTypes: []string{"a"}}
	same := &core.CompilerOptions{TsPlusTypes: []string{"a"}}
	changed := &core.CompilerOptions{TsPlusTypes: []string{"b"}}
	if tsoptions.CompilerOptionsAffectEmit(original, same) || !tsoptions.CompilerOptionsAffectEmit(original, changed) || !tsoptions.CompilerOptionsAffectSemanticDiagnostics(original, changed) {
		t.Fatal("list invalidation is not value based")
	}
}
