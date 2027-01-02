package neoscript

import "testing"

func TestMappings(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ pattern, replacement, input, want string }{
		{`(a)`, `$1$1`, "aba", "aabaa"},
		{`(a)`, `$$|$&|$1|$2|$10|$01|$0`, "a", "$|a|a|$2|a0|a|$0"},
		{`(a)(b)?`, `$2$1`, "a aba", "a baa"},
		{`a`, "$`-$&-$'", "aba", "-a-babab-a-"},
		{`a`, `first`, "ba", "bfirst"},
	} {
		m, err := CompileMapping(tc.pattern, tc.replacement)
		if err != nil {
			t.Fatal(err)
		}
		result, ok := m.Apply(tc.input)
		if !ok || result != tc.want {
			t.Errorf("%s => %q want %q", tc.pattern, result, tc.want)
		}
	}
	for _, pattern := range []string{`(?=a)a`, `(?i)a`, `(a)\1`, `\p{L}`, `a*`, `a|$`, `^$`, `[`, `(a(b)?)+`, `[[:alpha:]]`, `\s`} {
		if _, err := CompileMapping(pattern, ""); err == nil {
			t.Errorf("accepted %s", pattern)
		}
	}
	a, _ := CompileMapping("a", "first")
	b, _ := CompileMapping("a", "second")
	if result, _ := ApplyMappings([]Mapping{a, b}, "a"); result != "first" {
		t.Fatal(result)
	}
}
