package compiler

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/module"
	"github.com/microsoft/TypeScript/tsc/internal/neoscript"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
)

// NeoscriptInput describes reads and discovery probes for the project invalidator.
// A false Exists records a failed lookup that must be watched for creation.
type NeoscriptInput struct {
	Kind    string
	Path    tspath.RootedPath
	Exists  bool
	Version string
	Context string
}

type neoscriptInputData struct {
	inputs          []NeoscriptInput
	diagnostics     []*ast.Diagnostic
	imports, traces []neoscript.Mapping
}

type neoscriptInputs struct {
	vfs.FS
	neoscriptInputData
	program         *Program
	seen            map[string]bool
	json            map[tspath.PathKey]*ast.SourceFile
	externalModules map[tspath.PathKey][]neoscriptExternalModule
	resolver        *module.DefaultResolver
	jsonResolver    *module.DefaultResolver
	optionsVersion  string
	context         string
	packagePaths    map[tspath.PathKey]tspath.RootedFilePath
	packageRoots    []neoscriptPackageRoot
}

type neoscriptPackageRoot struct {
	physical, logical tspath.RootedDirectoryPath
}

type neoscriptExternalModule struct {
	name              string
	nameSpan          core.TextRange
	unreadDefinitions *ast.Node
	definitions       []neoscript.ExternalDefinition
}

func newNeoscriptInputs(p *Program) *neoscriptInputs {
	options, err := json.Marshal(p.Options(), json.Deterministic(true))
	if err != nil {
		panic(err)
	}
	l := &neoscriptInputs{
		FS:              p.Host().FS(),
		program:         p,
		seen:            make(map[string]bool),
		json:            make(map[tspath.PathKey]*ast.SourceFile),
		externalModules: make(map[tspath.PathKey][]neoscriptExternalModule),
		optionsVersion:  fmt.Sprintf("%x", sha256.Sum256(options)),
	}
	l.inputs = append(l.inputs, NeoscriptInput{Kind: "options", Version: l.optionsVersion, Exists: true})
	if p.Options().ConfigFilePath != "" {
		if config := p.CommandLine().ConfigFile; config != nil {
			version := fmt.Sprintf("%x", sha256.Sum256([]byte(config.SourceFile.Text())))
			l.record("read", p.Options().ConfigFilePath.AsPath(), true, version)
		} else {
			l.ReadFile(p.Options().ConfigFilePath)
		}
	}
	l.resolver = module.NewResolver(module.ResolverOptions{Host: neoscriptResolutionHost{l}, CompilerOptions: p.Options()})
	opts := *p.Options()
	opts.ResolveJsonModule = core.TSTrue
	l.jsonResolver = module.NewResolver(module.ResolverOptions{Host: neoscriptResolutionHost{l}, CompilerOptions: &opts})
	l.packagePaths = make(map[tspath.PathKey]tspath.RootedFilePath)
	for _, containing := range p.GetSourceFiles() {
		for _, specifier := range containing.Imports() {
			resolved := p.GetResolvedModuleFromModuleSpecifier(containing, specifier)
			if resolved.IsResolved() && resolved.OriginalPath != "" && resolved.OriginalPath.ContainsLowercaseDirectorySequence("/node_modules/") {
				key := l.CaseSensitivity().PathKey(resolved.ResolvedFileName.AsPath())
				if _, exists := l.packagePaths[key]; !exists {
					l.packagePaths[key] = resolved.OriginalPath
					logical, _ := neoscriptPackageDirectory(resolved.OriginalPath)
					physical := tspath.RootedDirectoryPathFromNormalized(l.Realpath(logical.AsPath()).AsString())
					alias := neoscriptPackageRoot{physical: physical, logical: logical}
					if !slices.Contains(l.packageRoots, alias) {
						l.packageRoots = append(l.packageRoots, alias)
					}
				}
			}
		}
	}
	return l
}

// A separate adapter avoids colliding with the embedded filesystem field.
type neoscriptResolutionHost struct{ loader *neoscriptInputs }

func (h neoscriptResolutionHost) FS() vfs.FS { return h.loader }
func (h neoscriptResolutionHost) GetCurrentDirectory() tspath.RootedDirectoryPath {
	return h.loader.program.GetCurrentDirectory()
}

func (l *neoscriptInputs) version() string {
	encoded, err := json.Marshal(l.inputs, json.Deterministic(true))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(encoded))
}

func (l *neoscriptInputs) record(kind string, path tspath.RootedPath, exists bool, version string) {
	key := kind + "\x00" + string(l.CaseSensitivity().PathKey(path)) + "\x00" + l.context
	if l.seen[key] {
		return
	}
	l.seen[key] = true
	l.inputs = append(l.inputs, NeoscriptInput{kind, path, exists, version, l.context})
	if kind != "realpath" {
		if resolved := l.inputRealpath(path, exists); resolved != path {
			l.record("realpath", path, true, resolved.AsString())
			l.record(kind, resolved, exists, version)
		}
	}
}

// Missing leaves cannot always be realpathed. Resolve their nearest existing
// parent instead, preserving the unresolved suffix as an exact dependency.
// Probe through the underlying FS so positive parents do not become dependencies.
func (l *neoscriptInputs) inputRealpath(path tspath.RootedPath, exists bool) tspath.RootedPath {
	resolved := l.FS.Realpath(path)
	if exists || resolved != path {
		return resolved
	}
	for directory := path.Directory(); ; {
		if l.FS.DirectoryExists(directory) {
			suffix, ok := path.RelativeTo(directory)
			if !ok {
				return path
			}
			parent := tspath.RootedDirectoryPathFromNormalized(l.FS.Realpath(directory.AsPath()).AsString())
			return parent.ResolveRelativeFile(suffix).AsPath()
		}
		parent := directory.AsPath().Directory()
		if parent == directory {
			return path
		}
		directory = parent
	}
}

func (l *neoscriptInputs) ReadFile(path tspath.RootedFilePath) (string, bool) {
	text, ok := l.FS.ReadFile(path)
	version := ""
	if ok {
		version = fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	}
	l.record("read", path.AsPath(), ok, version)
	return text, ok
}

func (l *neoscriptInputs) FileExists(path tspath.RootedFilePath) bool {
	ok := l.FS.FileExists(path)
	l.record("file", path.AsPath(), ok, "")
	return ok
}

func (l *neoscriptInputs) DirectoryExists(path tspath.RootedDirectoryPath) bool {
	ok := l.FS.DirectoryExists(path)
	l.record("directory", path.AsPath(), ok, "")
	return ok
}

func (l *neoscriptInputs) Realpath(path tspath.RootedPath) tspath.RootedPath {
	resolved := l.FS.Realpath(path)
	l.record("realpath", path, true, resolved.AsString())
	return resolved
}

func (l *neoscriptInputs) report(file *ast.SourceFile, span core.TextRange, message string) {
	l.diagnostics = append(l.diagnostics, ast.NewDiagnostic(file, span, diagnostics.Invalid_neoscript_input_Colon_0, message))
}

func (l *neoscriptInputs) readJSON(path tspath.RootedFilePath, required bool) *ast.SourceFile {
	key := l.CaseSensitivity().PathKey(path.AsPath())
	if file, ok := l.json[key]; ok {
		return file
	}
	text, ok := l.ReadFile(path)
	if !ok {
		if required {
			l.report(nil, core.TextRange{}, "cannot read "+path.AsString())
		}
		l.json[key] = nil
		return nil
	}
	file := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, PathKey: key}, text, core.ScriptKindJSON)
	l.json[key] = file
	if !json.Value(text).IsValid(json.AllowDuplicateNames(true), json.AllowInvalidUTF8(true)) {
		l.report(file, core.NewTextRange(0, len(text)), "expected strict JSON")
		l.json[key] = nil
		return nil
	}
	return file
}

func neoscriptJSONRoot(file *ast.SourceFile) *ast.Node {
	if file == nil || len(file.Statements.Nodes) == 0 {
		return nil
	}
	return file.Statements.Nodes[0].AsExpressionStatement().Expression
}

// JSON.parse keeps the last value of duplicate properties but the original
// insertion position, then Object.keys enumerates array-index keys numerically.
func neoscriptJSONProperties(node *ast.Node) []*ast.Node {
	if node == nil || node.Kind != ast.KindObjectLiteralExpression {
		return nil
	}
	var properties []*ast.Node
	indices := make(map[string]int)
	for _, property := range node.AsObjectLiteralExpression().Properties.Nodes {
		name := property.Name().Text()
		if index, ok := indices[name]; ok {
			properties[index] = property
		} else {
			indices[name] = len(properties)
			properties = append(properties, property)
		}
	}
	arrayIndex := func(name string) (uint64, bool) {
		n, err := strconv.ParseUint(name, 10, 32)
		return n, err == nil && n < 4294967295 && strconv.FormatUint(n, 10) == name
	}
	slices.SortStableFunc(properties, func(a, b *ast.Node) int {
		x, xok := arrayIndex(a.Name().Text())
		y, yok := arrayIndex(b.Name().Text())
		if xok && yok {
			if x < y {
				return -1
			}
			if x > y {
				return 1
			}
			return 0
		}
		if xok {
			return -1
		}
		if yok {
			return 1
		}
		return 0
	})
	return properties
}

func neoscriptJSONProperty(node *ast.Node, name string) *ast.Node {
	for _, p := range neoscriptJSONProperties(node) {
		if p.Name().Text() == name {
			return p.AsPropertyAssignment().Initializer
		}
	}
	return nil
}

func neoscriptJSONString(node *ast.Node) (string, bool) {
	if node != nil && node.Kind == ast.KindStringLiteral {
		return node.Text(), true
	}
	return "", false
}

func (l *neoscriptInputs) resolve(name string, containing tspath.RootedFilePath, source *ast.SourceFile, jsonModule bool) *module.ResolvedModule {
	resolver := l.resolver
	if jsonModule {
		resolver = l.jsonResolver
	}
	mode := core.ResolutionModeNone
	if source != nil {
		mode = l.program.GetDefaultResolutionModeForFile(source)
	}
	l.context = fmt.Sprintf("%s|%s|%d|%t", containing, name, mode, jsonModule)
	result, _, err := resolver.ResolveModuleName(name, containing, mode, nil)
	if err != nil {
		l.report(nil, core.TextRange{}, err.Error())
	}
	return result
}

func (l *neoscriptInputs) sameFile(a, b tspath.RootedFilePath) bool {
	return l.CaseSensitivity().PathKey(l.Realpath(a.AsPath())) == l.CaseSensitivity().PathKey(l.Realpath(b.AsPath()))
}

func (l *neoscriptInputs) externalPaths(file *ast.SourceFile) []tspath.RootedFilePath {
	var paths []tspath.RootedFilePath
	options := l.program.Options()
	base := l.program.GetCurrentDirectory()
	config := options.ConfigFilePath
	if config != "" {
		base = config.Directory()
	} else {
		config = base.ResolveFile("tsconfig.json")
	}
	for _, entry := range options.NeoscriptTypes {
		if tspath.IsExternalModuleNameRelative(entry) {
			paths = append(paths, base.ResolveFile(entry))
			continue
		}
		resolved := l.resolve(entry, config, file, false)
		if !resolved.IsResolved() {
			resolved = l.resolve(entry, file.FileName(), file, false)
		}
		if resolved.IsResolved() {
			paths = append(paths, resolved.ResolvedFileName)
			break
		}
		l.report(nil, core.TextRange{}, "cannot resolve annotation module "+entry)
	}
	packagePath := l.packagePath(file)
	if packagePath.ContainsLowercaseDirectorySequence("/node_modules/") {
		l.context = packagePath.AsString()
		packageDirectory, name := neoscriptPackageDirectory(packagePath)
		scope := l.resolver.GetPackageScopeForPath(packageDirectory)
		if scope != nil && scope.Exists() && scope.PackageDirectory.PathKey() == l.CaseSensitivity().PathKey(packageDirectory.AsPath()) {
			pkg := l.readJSON(scope.PackageDirectory.ResolveFile("package.json"), true)
			field := neoscriptJSONProperty(neoscriptJSONRoot(pkg), "neoscriptTypes")
			if field != nil {
				entries := []*ast.Node{field}
				if field.Kind == ast.KindArrayLiteralExpression {
					entries = field.AsArrayLiteralExpression().Elements.Nodes
				}
				for _, entry := range entries {
					if path, ok := neoscriptJSONString(entry); ok {
						paths = append(paths, scope.PackageDirectory.ResolveFile(path))
					} else {
						l.report(pkg, entry.Loc, "package neoscriptTypes must be a string or array of strings")
					}
				}
			}
		}
		name = strings.ReplaceAll(strings.TrimPrefix(name, "@"), "/", "__")
		resolved := l.resolve("@neoscript-types/"+name, packagePath, file, true)
		if resolved.IsResolved() {
			paths = append(paths, resolved.ResolvedFileName)
		}
	}
	return paths
}

func neoscriptPackageDirectory(path tspath.RootedFilePath) (tspath.RootedDirectoryPath, string) {
	const marker = "/node_modules/"
	text := path.AsString()
	start := strings.LastIndex(text, marker) + len(marker)
	parts := strings.Split(text[start:], "/")
	name := parts[0]
	if strings.HasPrefix(name, "@") && len(parts) > 1 {
		name += "/" + parts[1]
	}
	return tspath.RootedDirectoryPathFromNormalized(text[:start] + name), name
}

func (l *neoscriptInputs) packagePath(file *ast.SourceFile) tspath.RootedFilePath {
	if file.FileName().ContainsLowercaseDirectorySequence("/node_modules/") {
		return file.FileName()
	}
	// Resolved files can have a physical path outside node_modules after symlink
	// canonicalization. Retain the import's logical package path for discovery.
	if logical, ok := l.packagePaths[file.PathKey()]; ok {
		return logical
	}
	for _, alias := range l.packageRoots {
		if relative, ok := file.FileName().RelativeTo(alias.physical); ok && relative != "" {
			return alias.logical.ResolveFile(relative.AsString())
		}
	}
	return file.FileName()
}

func (l *neoscriptInputs) external(file *ast.SourceFile) ([]neoscript.Annotation, string) {
	if file.ScriptKind == core.ScriptKindJSON {
		return nil, ""
	}
	for _, path := range l.externalPaths(file) {
		metadata := l.readJSON(path, true)
		if metadata == nil {
			return nil, ""
		}
		modules, ok := l.externalModules[metadata.PathKey()]
		if !ok {
			root := neoscriptJSONRoot(metadata)
			if root == nil || root.Kind != ast.KindObjectLiteralExpression {
				l.report(metadata, core.NewTextRange(0, len(metadata.Text())), "annotations must be an object")
				return nil, ""
			}
			properties := neoscriptJSONProperties(root)
			modules = make([]neoscriptExternalModule, len(properties))
			for i, property := range properties {
				modules[i] = neoscriptExternalModule{
					name:              property.Name().Text(),
					nameSpan:          property.Name().Loc,
					unreadDefinitions: property.AsPropertyAssignment().Initializer,
				}
			}
			l.externalModules[metadata.PathKey()] = modules
		}
		for i := range modules {
			entry := &modules[i]
			if entry.unreadDefinitions != nil {
				entry.definitions = l.definitions(metadata, entry.unreadDefinitions)
				entry.unreadDefinitions = nil
			}
			resolved := l.resolve(entry.name, path, file, false)
			if !resolved.IsResolved() {
				resolved = l.resolve(entry.name, file.FileName(), file, false)
			}
			if resolved.IsResolved() && l.sameFile(resolved.ResolvedFileName, file.FileName()) {
				records, ds := parser.ExtractNeoscriptExternalAnnotations(file, metadata, entry.name, entry.nameSpan, entry.definitions)
				l.diagnostics = append(l.diagnostics, ds...)
				return records, fmt.Sprintf("%s:%x", path, sha256.Sum256([]byte(metadata.Text())))
			}
		}
	}
	return nil, ""
}

func (l *neoscriptInputs) definitions(file *ast.SourceFile, node *ast.Node) []neoscript.ExternalDefinition {
	if node.Kind != ast.KindArrayLiteralExpression {
		l.report(file, node.Loc, "module annotations must be an array")
		return nil
	}
	var result []neoscript.ExternalDefinition
	for _, definition := range node.AsArrayLiteralExpression().Elements.Nodes {
		name, nok := neoscriptJSONString(neoscriptJSONProperty(definition, "definitionName"))
		kind, kok := neoscriptJSONString(neoscriptJSONProperty(definition, "definitionKind"))
		extensions := neoscriptJSONProperty(definition, "extensions")
		if !nok || !kok || !slices.Contains([]string{"const", "function", "interface", "class", "type"}, kind) || extensions == nil || extensions.Kind != ast.KindArrayLiteralExpression {
			l.report(file, definition.Loc, "invalid declaration definition")
			continue
		}
		record := neoscript.ExternalDefinition{Name: name, Kind: kind}
		for _, extension := range extensions.AsArrayLiteralExpression().Elements.Nodes {
			command, cok := neoscriptJSONString(neoscriptJSONProperty(extension, "kind"))
			target, tok := neoscriptJSONString(neoscriptJSONProperty(extension, "typeName"))
			if !cok || !tok {
				l.report(file, extension.Loc, "extension kind and typeName must be strings")
				continue
			}
			var payload strings.Builder
			payload.WriteString(command)
			payload.WriteByte(' ')
			payload.WriteString(target)
			valid := true
			for _, key := range []string{"name", "priority"} {
				if value := neoscriptJSONProperty(extension, key); value != nil {
					if text, ok := neoscriptJSONString(value); ok {
						payload.WriteByte(' ')
						payload.WriteString(text)
					} else {
						l.report(file, value.Loc, key+" must be a string")
						valid = false
					}
				}
			}
			if valid {
				record.Tags = append(record.Tags, neoscript.ExternalTag{Payload: payload.String(), Span: extension.Loc})
			}
		}
		result = append(result, record)
	}
	return result
}

func (l *neoscriptInputs) loadMaps() {
	options := l.program.Options()
	if options.NeoscriptConfig == "" {
		return
	}
	base := l.program.GetCurrentDirectory()
	if options.ConfigFilePath != "" {
		base = options.ConfigFilePath.Directory()
	}
	file := l.readJSON(base.ResolveFile(options.NeoscriptConfig), true)
	if file == nil {
		return
	}
	root := neoscriptJSONRoot(file)
	if root == nil || root.Kind != ast.KindObjectLiteralExpression {
		l.report(file, core.NewTextRange(0, len(file.Text())), "mapping configuration must be an object")
		return
	}
	for _, kind := range []string{"importMap", "traceMap"} {
		object := neoscriptJSONProperty(root, kind)
		if object == nil {
			continue
		}
		if object.Kind != ast.KindObjectLiteralExpression {
			l.report(file, object.Loc, kind+" must be an object")
			continue
		}
		var mappings []neoscript.Mapping
		for _, property := range neoscriptJSONProperties(object) {
			replacement, ok := neoscriptJSONString(property.AsPropertyAssignment().Initializer)
			if !ok {
				l.report(file, property.Loc, "mapping replacements must be strings")
				continue
			}
			mapping, err := neoscript.CompileMapping(property.Name().Text(), replacement)
			if err != nil {
				l.report(file, property.Name().Loc, err.Error())
				continue
			}
			mappings = append(mappings, mapping)
		}
		if kind == "importMap" {
			l.imports = mappings
		} else {
			l.traces = mappings
		}
	}
}

func (p *Program) NeoscriptInputs() []NeoscriptInput {
	p.NeoscriptAnnotations()
	if p.neoscriptInputs == nil {
		return nil
	}
	return slices.Clone(p.neoscriptInputs.inputs)
}

func (p *Program) NeoscriptImportLocation(path string) (string, *ast.Diagnostic) {
	p.NeoscriptAnnotations()
	if p.neoscriptInputs == nil {
		return path, nil
	}
	if result, ok := neoscript.ApplyMappings(p.neoscriptInputs.imports, path); ok {
		return result, nil
	}
	return "", ast.NewCompilerDiagnostic(diagnostics.Invalid_neoscript_input_Colon_0, "cannot get import path for file: "+path+" (add an importMap entry to neoscriptConfig)")
}

func (p *Program) NeoscriptTraceLocation(path string) string {
	p.NeoscriptAnnotations()
	if p.neoscriptInputs == nil {
		return path
	}
	result, _ := neoscript.ApplyMappings(p.neoscriptInputs.traces, path)
	return result
}
