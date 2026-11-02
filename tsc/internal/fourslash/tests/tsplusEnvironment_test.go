package fourslash_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/fourslash"
	"github.com/microsoft/TypeScript/tsc/internal/testutil"
)

func verifyTsPlusEnvironment(t *testing.T, f *fourslash.FourslashTest, enabled bool) {
	t.Helper()
	for _, test := range []struct {
		marker string
		names  []fourslash.CompletionsExpectedItem
	}{
		{"values", []fourslash.CompletionsExpectedItem{"Derive", "Do", "Pipeable"}},
		{"types", []fourslash.CompletionsExpectedItem{"PipeableFirst", "PipeableShift"}},
	} {
		items := &fourslash.CompletionsExpectedItems{}
		if enabled {
			items.Includes = test.names
		} else {
			for _, name := range test.names {
				items.Excludes = append(items.Excludes, name.(string))
			}
		}
		f.VerifyCompletions(t, test.marker, &fourslash.CompletionsExpectedList{
			ItemDefaults: &fourslash.CompletionsExpectedItemDefaults{
				CommitCharacters: &[]string{".", ",", ";"},
				EditRange:        fourslash.Ignored{},
			},
			Items: items,
		})
	}
	f.VerifyNoErrors(t)
}

func TestTsPlusFourslashEnvironment(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, directive, config, base string
		enabled                       bool
	}{
		{name: "inferred default"},
		{name: "inferred enabled", directive: "// @tsPlusEnabled: true\n", enabled: true},
		{name: "inferred disabled", directive: "// @tsPlusEnabled: false\n"},
		{name: "configured default", config: `{}`},
		{name: "configured directive", directive: "// @tsPlusEnabled: true\n", config: `{}`, enabled: true},
		{name: "configured enabled", config: `{"compilerOptions":{"tsPlusEnabled":true}}`, enabled: true},
		{name: "configured disabled", directive: "// @tsPlusEnabled: true\n", config: `{"compilerOptions":{"tsPlusEnabled":false}}`},
		{name: "inherited enabled", config: `{"extends":"./base.json"}`, base: `{"compilerOptions":{"tsPlusEnabled":true}}`, enabled: true},
		{name: "inherited disabled", directive: "// @tsPlusEnabled: true\n", config: `{"extends":"./base.json"}`, base: `{"compilerOptions":{"tsPlusEnabled":false}}`},
		{name: "inherited overridden", config: `{"extends":"./base.json","compilerOptions":{"tsPlusEnabled":false}}`, base: `{"compilerOptions":{"tsPlusEnabled":true}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			defer testutil.RecoverAndFail(t, "Panic on fourslash test")
			content := test.directive
			if test.base != "" {
				content += "// @Filename: base.json\n" + test.base + "\n"
			}
			if test.config != "" {
				content += "// @Filename: tsconfig.json\n" + test.config + "\n"
			}
			content += `// @Filename: main.ts
/*values*/Number;
type T = /*types*/unknown;
`
			f, done := fourslash.NewFourslash(t, nil, content)
			defer done()
			verifyTsPlusEnvironment(t, f, test.enabled)
		})
	}
}

func TestTsPlusFourslashConfigurationEdits(t *testing.T) {
	t.Parallel()
	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	f, done := fourslash.NewFourslash(t, nil, `// @Filename: tsconfig.json
{}
// @Filename: main.ts
/*values*/Number;
type T = /*types*/unknown;
`)
	defer done()
	verifyTsPlusEnvironment(t, f, false)
	for _, test := range []struct {
		config  string
		enabled bool
	}{
		{`{"compilerOptions":{"tsPlusEnabled":true}}`, true},
		{`{}`, false},
		{`{"compilerOptions":{"tsPlusEnabled":false}}`, false},
	} {
		f.GoToFile(t, "tsconfig.json")
		f.ReplaceLine(t, 0, test.config)
		f.GoToFile(t, "main.ts")
		verifyTsPlusEnvironment(t, f, test.enabled)
	}
}
